package emf

import (
	"encoding/binary"
	"image"
	"math"
	"unicode/utf16"
)

const emfHeaderMinSize = 88

// EMF parses and plays back Enhanced Metafiles (MS-EMF).
type EMF struct {
	data   []byte
	header EmrHeader
	dc     deviceContext
	plus   *plusState
	dev    Device
	maxW   float64
	maxH   float64
	opts   ParseOptions
	diags  []Diagnostic
	idx    int
	off    int64
}

// IsEMF reports whether data carries a MS-EMF signature at the EMR_HEADER
// offset (bytes 40..43 = " EMF").
func IsEMF(data []byte) bool {
	if len(data) < 44 {
		return false
	}
	typ := binary.LittleEndian.Uint32(data[0:4])
	if typ != EMR_HEADER {
		return false
	}
	return binary.LittleEndian.Uint32(data[40:44]) == emfSignature
}

// Parse creates an EMF playback context with strict validation and default
// resource limits.
func Parse(data []byte, dev Device) (*EMF, error) {
	return ParseWithOptions(data, dev, DefaultParseOptions())
}

// ParseWithOptions creates an EMF playback context using opts.
func ParseWithOptions(data []byte, dev Device, opts ParseOptions) (*EMF, error) {
	if !IsEMF(data) {
		return nil, ErrNotEMF
	}
	opts.Limits = opts.Limits.normalized()
	e := &EMF{
		data: data,
		dc:   *newDeviceContext(),
		plus: newPlusState(),
		dev:  dev,
		opts: opts,
	}
	if err := e.readHeader(); err != nil {
		return nil, err
	}
	if opts.Strict {
		if err := scanRecords(data, opts, nil); err != nil {
			return nil, err
		}
	}
	return e, nil
}

// Diagnostics returns non-fatal findings collected during parsing/playback.
func (e *EMF) Diagnostics() []Diagnostic {
	return append([]Diagnostic(nil), e.diags...)
}

// ensurePlus returns the EMF+ graphics state, creating it lazily.
func (e *EMF) ensurePlus() *plusState {
	if e.plus == nil {
		e.plus = newPlusState()
	}
	return e.plus
}

// Header returns the parsed EMR_HEADER record.
func (e *EMF) Header() EmrHeader { return e.header }

func (e *EMF) device() Device {
	if e.dev == nil {
		return &emptyDevice{}
	}
	return e.dev
}

// Play replays the metafile record stream onto the configured Device. Records
// without semantic support follow opts.UnsupportedPolicy.
func (e *EMF) Play() error {
	e.dev = e.device()
	dev := e.dev
	e.dc = *newDeviceContext()
	e.plus = newPlusState()
	dev.beginPlayback(e)
	err := scanRecords(e.data, e.opts, func(idx int, off int64, typ uint32, rec []byte) error {
		e.idx = idx
		e.off = off
		if typ == EMR_HEADER || typ == EMR_EOF {
			return nil
		}
		if typ != EMR_COMMENT && !e.plus.emfRecordsEnabled {
			// EMF+ only (and dual mode before EmfPlusGetDC): ignore GDI records.
			return nil
		}
		return e.playRecord(typ, rec)
	})
	dev.endPlayback()
	return err
}

func (e *EMF) addDiagnostic(typ uint32, msg string) {
	e.diags = append(e.diags, Diagnostic{
		Offset:      e.off,
		RecordIndex: e.idx,
		RecordType:  typ,
		Message:     msg,
	})
}

func (e *EMF) unsupported(typ uint32) error {
	name := RecordName(typ)
	ue := &UnsupportedError{
		Feature:     name,
		Offset:      e.off,
		RecordIndex: e.idx,
		RecordType:  typ,
	}
	switch e.opts.UnsupportedPolicy {
	case UnsupportedFail:
		return ue
	case UnsupportedWarn:
		e.addDiagnostic(typ, "unsupported record "+name)
	}
	return nil
}

// scanRecords walks the record stream, validating structural invariants.
// When fn is nil the scan only validates. In non-strict mode structural
// problems stop iteration without returning an error.
func scanRecords(data []byte, opts ParseOptions, fn func(idx int, off int64, typ uint32, rec []byte) error) error {
	lim := opts.Limits.normalized()
	off := 0
	idx := 0
	seenEOF := false
	fail := func(kind error, off int, i int, typ uint32, msg string) error {
		if !opts.Strict {
			return nil
		}
		return malformed(kind, int64(off), i, typ, msg)
	}
	for off < len(data) {
		if off+8 > len(data) {
			if err := fail(ErrTruncated, off, idx, 0, "record header truncated"); err != nil {
				return err
			}
			break
		}
		typ := binary.LittleEndian.Uint32(data[off:])
		size := int(binary.LittleEndian.Uint32(data[off+4:]))
		if size < 8 {
			if err := fail(ErrInvalidEMF, off, idx, typ, "record size smaller than 8"); err != nil {
				return err
			}
			break
		}
		if size%4 != 0 {
			if err := fail(ErrInvalidEMF, off, idx, typ, "record size not 4-byte aligned"); err != nil {
				return err
			}
			break
		}
		if size > lim.MaxRecordBytes {
			if err := fail(ErrResourceLimit, off, idx, typ, "record exceeds MaxRecordBytes"); err != nil {
				return err
			}
			break
		}
		if off+size > len(data) {
			if err := fail(ErrTruncated, off, idx, typ, "record extends past end of data"); err != nil {
				return err
			}
			break
		}
		idx++
		if idx > lim.MaxRecords {
			if err := fail(ErrResourceLimit, off, idx, typ, "record count exceeds MaxRecords"); err != nil {
				return err
			}
			break
		}
		if min, ok := minRecordSize[typ]; ok && size < min {
			if err := fail(ErrInvalidEMF, off, idx, typ, "record smaller than minimum size"); err != nil {
				return err
			}
		}
		rec := data[off : off+size]
		if fn != nil {
			if err := fn(idx, int64(off), typ, rec); err != nil {
				return err
			}
		}
		off += size
		if typ == EMR_EOF {
			seenEOF = true
			break
		}
	}
	if !opts.Strict {
		return nil
	}
	if !seenEOF {
		return malformed(ErrInvalidEMF, int64(off), idx, 0, "missing EMR_EOF record")
	}
	if off < len(data) && !opts.AllowTrailing && !allZero(data[off:]) {
		return malformed(ErrInvalidEMF, int64(off), idx, 0, "trailing data after EMR_EOF")
	}
	return nil
}

func allZero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

// Validate checks structural validity of an EMF record stream.
func Validate(data []byte, opts ParseOptions) error {
	if !IsEMF(data) {
		return ErrNotEMF
	}
	opts.Limits = opts.Limits.normalized()
	opts.Strict = true
	e := &EMF{data: data, opts: opts}
	if err := e.readHeader(); err != nil {
		return err
	}
	return scanRecords(data, opts, nil)
}

// Inspect returns header information without playing the metafile.
func Inspect(data []byte) (Summary, error) {
	if !IsEMF(data) {
		return Summary{}, ErrNotEMF
	}
	e := &EMF{data: data, opts: DefaultParseOptions()}
	if err := e.readHeader(); err != nil {
		return Summary{}, err
	}
	h := e.header
	return Summary{
		Bounds:          h.Bounds,
		Frame:           h.Frame,
		Signature:       h.Signature,
		Version:         h.Version,
		Bytes:           h.Bytes,
		Records:         h.Records,
		Handles:         h.Handles,
		DeviceSize:      h.DeviceSize,
		MillimeterSize:  h.MillimeterSize,
		MicrometerSize:  h.MicrometerSize,
		Description:     h.Description,
		PixelFormatSize: h.PixelFormat,
		OpenGL:          h.OpenGL,
		HasEMFPlus:      ContainsEMFPlus(data),
	}, nil
}

// Records lists every record in the stream.
func Records(data []byte) ([]RecordInfo, error) {
	if !IsEMF(data) {
		return nil, ErrNotEMF
	}
	var out []RecordInfo
	err := scanRecords(data, DefaultParseOptions(), func(idx int, off int64, typ uint32, rec []byte) error {
		out = append(out, RecordInfo{
			Index:  idx,
			Offset: off,
			Type:   typ,
			Size:   len(rec),
			Name:   RecordName(typ),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Iterate calls fn for every record in the stream.
func Iterate(data []byte, fn func(RecordInfo, []byte) error) error {
	if !IsEMF(data) {
		return ErrNotEMF
	}
	return scanRecords(data, DefaultParseOptions(), func(idx int, off int64, typ uint32, rec []byte) error {
		return fn(RecordInfo{
			Index:  idx,
			Offset: off,
			Type:   typ,
			Size:   len(rec),
			Name:   RecordName(typ),
		}, rec)
	})
}

func (e *EMF) readHeader() error {
	if len(e.data) < emfHeaderMinSize {
		return malformed(ErrTruncated, 0, 0, 0, "data shorter than EMR_HEADER")
	}
	typ := binary.LittleEndian.Uint32(e.data[0:4])
	size := int(binary.LittleEndian.Uint32(e.data[4:8]))
	if typ != EMR_HEADER {
		return malformed(ErrInvalidEMF, 0, 0, typ, "first record is not EMR_HEADER")
	}
	if size < emfHeaderMinSize || size > len(e.data) {
		return malformed(ErrInvalidEMF, 0, 0, typ, "invalid EMR_HEADER size")
	}
	h := &e.header
	h.Size = uint32(size)
	h.Bounds = readRectL(e.data, 8)
	h.Frame = readRectL(e.data, 24)
	h.Signature = binary.LittleEndian.Uint32(e.data[40:44])
	if h.Signature != emfSignature {
		return malformed(ErrInvalidEMF, 0, 0, typ, "bad EMF signature")
	}
	h.Version = binary.LittleEndian.Uint32(e.data[44:48])
	h.Bytes = binary.LittleEndian.Uint32(e.data[48:52])
	h.Records = binary.LittleEndian.Uint32(e.data[52:56])
	h.Handles = binary.LittleEndian.Uint16(e.data[56:58])
	nDesc := int(binary.LittleEndian.Uint32(e.data[60:64]))
	offDesc := int(binary.LittleEndian.Uint32(e.data[64:68]))
	h.DeviceSize = readSizeL(e.data, 72)
	h.MillimeterSize = readSizeL(e.data, 80)
	if size >= 108 {
		h.PixelFormat = binary.LittleEndian.Uint32(e.data[88:92])
		h.OpenGL = binary.LittleEndian.Uint32(e.data[96:100]) != 0
		h.MicrometerSize = readSizeL(e.data, 100)
	}
	if h.Bytes > uint32(len(e.data)) {
		return malformed(ErrTruncated, 0, 0, typ, "EMR_HEADER nBytes exceeds data length")
	}
	e.readDescription(nDesc, offDesc)
	return nil
}

func (e *EMF) readDescription(nDesc, offDesc int) {
	if nDesc <= 0 || offDesc <= 0 || offDesc >= len(e.data) {
		return
	}
	lim := e.opts.Limits.normalized()
	if nDesc > lim.MaxDescriptionLen {
		nDesc = lim.MaxDescriptionLen
	}
	byteLen := nDesc * 2
	if offDesc+byteLen > len(e.data) {
		byteLen = len(e.data) - offDesc
	}
	u := make([]uint16, 0, byteLen/2)
	for i := 0; i+1 < byteLen; i += 2 {
		ch := binary.LittleEndian.Uint16(e.data[offDesc+i:])
		if ch == 0 {
			break
		}
		u = append(u, ch)
	}
	e.header.Description = string(utf16.Decode(u))
}

// applyModifyWorld 按 MS-EMF §2.1.24 ModifyWorldTransformMode 更新世界变换：
// MWT_IDENTITY=1、MWT_LEFTMULTIPLY=2、MWT_RIGHTMULTIPLY=3、MWT_SET=4。
func (e *EMF) applyModifyWorld(xf XForm, mode uint32) {
	switch mode {
	case 1: // MWT_IDENTITY：忽略 XForm，复位为单位阵
		e.dc.world = XForm{M11: 1, M12: 0, M21: 0, M22: 1, Dx: 0, Dy: 0}
		e.dc.hasWorld = false
	case 2: // MWT_LEFTMULTIPLY：新矩阵左乘当前变换
		if !e.dc.hasWorld {
			e.dc.world = XForm{M11: 1, M12: 0, M21: 0, M22: 1, Dx: 0, Dy: 0}
		}
		e.dc.world = multiplyXForm(xf, e.dc.world)
		e.dc.hasWorld = true
	case 3: // MWT_RIGHTMULTIPLY：新矩阵右乘当前变换
		if !e.dc.hasWorld {
			e.dc.world = XForm{M11: 1, M12: 0, M21: 0, M22: 1, Dx: 0, Dy: 0}
		}
		e.dc.world = multiplyXForm(e.dc.world, xf)
		e.dc.hasWorld = true
	case 4: // MWT_SET：等同 SETWORLDTRANSFORM
		e.dc.world = xf
		e.dc.hasWorld = true
	default:
		e.dc.world = xf
		e.dc.hasWorld = true
	}
}

func readRectL(b []byte, off int) RectL {
	return RectL{
		Left:   int32(binary.LittleEndian.Uint32(b[off:])),
		Top:    int32(binary.LittleEndian.Uint32(b[off+4:])),
		Right:  int32(binary.LittleEndian.Uint32(b[off+8:])),
		Bottom: int32(binary.LittleEndian.Uint32(b[off+12:])),
	}
}

func readPointL(b []byte, off int) PointL {
	return PointL{
		X: int32(binary.LittleEndian.Uint32(b[off:])),
		Y: int32(binary.LittleEndian.Uint32(b[off+4:])),
	}
}

func readSizeL(b []byte, off int) SizeL {
	return SizeL{
		CX: int32(binary.LittleEndian.Uint32(b[off:])),
		CY: int32(binary.LittleEndian.Uint32(b[off+4:])),
	}
}

func readColorRef(b []byte, off int) ColorRef {
	return ColorRef{
		Red:      b[off],
		Green:    b[off+1],
		Blue:     b[off+2],
		Reserved: b[off+3],
	}
}

func readXForm(b []byte, off int) XForm {
	return XForm{
		M11: math.Float32frombits(binary.LittleEndian.Uint32(b[off:])),
		M12: math.Float32frombits(binary.LittleEndian.Uint32(b[off+4:])),
		M21: math.Float32frombits(binary.LittleEndian.Uint32(b[off+8:])),
		M22: math.Float32frombits(binary.LittleEndian.Uint32(b[off+12:])),
		Dx:  math.Float32frombits(binary.LittleEndian.Uint32(b[off+16:])),
		Dy:  math.Float32frombits(binary.LittleEndian.Uint32(b[off+20:])),
	}
}

func readPointsL(b []byte, off, n int) []PointL {
	pts := make([]PointL, n)
	for i := 0; i < n; i++ {
		pts[i] = readPointL(b, off+i*8)
	}
	return pts
}

func readPoints16(b []byte, off, n int) []PointL {
	pts := make([]PointL, n)
	for i := 0; i < n; i++ {
		pts[i] = PointL{
			X: int32(int16(binary.LittleEndian.Uint16(b[off+i*4:]))),
			Y: int32(int16(binary.LittleEndian.Uint16(b[off+i*4+2:]))),
		}
	}
	return pts
}

func multiplyXForm(a, b XForm) XForm {
	return XForm{
		M11: a.M11*b.M11 + a.M12*b.M21,
		M12: a.M11*b.M12 + a.M12*b.M22,
		M21: a.M21*b.M11 + a.M22*b.M21,
		M22: a.M21*b.M12 + a.M22*b.M22,
		Dx:  a.M11*b.Dx + a.M12*b.Dy + a.Dx,
		Dy:  a.M21*b.Dx + a.M22*b.Dy + a.Dy,
	}
}

// OutputSize returns the target pixel size from the header bounds/viewport.
func (e *EMF) OutputSize(maxW, maxH float64) (int, int) {
	w := int(e.header.Bounds.Right - e.header.Bounds.Left)
	h := int(e.header.Bounds.Bottom - e.header.Bounds.Top)
	if w < 1 {
		w = int(e.dc.viewExt.CX)
	}
	if h < 1 {
		h = int(e.dc.viewExt.CY)
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if maxW > 0 && float64(w) > maxW {
		h = int(float64(h) * maxW / float64(w))
		w = int(maxW)
	}
	if maxH > 0 && float64(h) > maxH {
		w = int(float64(w) * maxH / float64(h))
		h = int(maxH)
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

// Bounds returns the metafile bounding rectangle in device units.
func (e *EMF) Bounds() RectL { return e.header.Bounds }

// SetMaxSize limits raster output dimensions.
func (e *EMF) SetMaxSize(w, h float64) {
	e.maxW, e.maxH = w, h
	if e.dev != nil {
		e.dev.setMaxSize(w, h)
	}
}

// DeviceContext returns playback DC (for raster device callbacks).
func (e *EMF) DeviceContext() *deviceContext { return &e.dc }

// TransformPoint maps a logical point to device coordinates.
func (e *EMF) TransformPoint(p PointL) (float64, float64) {
	return e.dc.toDevicePoint(p)
}

// HeaderDeviceSize returns szlDevice from EMR_HEADER.
func (e *EMF) HeaderDeviceSize() SizeL { return e.header.DeviceSize }

// DIBImage extracts the largest bitmap from records without full playback.
func DIBImage(data []byte) image.Image {
	return ExtractLargestBitmap(data)
}
