package emf

import (
	"encoding/binary"
	"image"
	"math"
	"unicode/utf16"
)

const (
	emfHeaderMinSize = 88
	emfHeaderExt1    = 100
	emfHeaderExt2    = 108
	emfVersion       = 0x00010000

	// Fixed EMR_HEADER field offsets (MS-EMF §2.2.9, §2.2.10, §2.2.11).
	hdrOffBounds        = 8
	hdrOffFrame         = 24
	hdrOffSignature     = 40
	hdrOffVersion       = 44
	hdrOffBytes         = 48
	hdrOffRecords       = 52
	hdrOffHandles       = 56
	hdrOffReserved      = 58
	hdrOffDescription   = 60
	hdrOffDescOffset    = 64
	hdrOffPalEntries    = 68
	hdrOffDevice        = 72
	hdrOffMillimeters   = 80
	hdrOffPixelFormat   = 88
	hdrOffPixelFmtOff   = 92
	hdrOffOpenGL        = 96
	hdrOffMicrometersX  = 100
	hdrOffMicrometersY  = 104
	eofFixedSize        = 16 // Type(4) + Size(4) + nPalEntries(4) + offPalEntries(4)
	eofSizeLastWidth    = 4
	logPaletteEntrySize = 4
)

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
	// commentGroupDepth counts open EMR_COMMENT_BEGINGROUP markers and
	// commentGroupFirst remembers the outermost unclosed one.
	commentGroupDepth int
	commentGroupFirst commentGroupMark
}

// commentGroupMark locates an EMR_COMMENT_BEGINGROUP record for diagnostics.
type commentGroupMark struct {
	off int64
	idx int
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
// without semantic support follow opts.UnsupportedPolicy. In strict mode the
// record structure is rescanned and the first structural error is returned
// with its offset and record index, including on malformed EMF+ payloads.
func (e *EMF) Play() error {
	e.dev = e.device()
	dev := e.dev
	e.dc = *newDeviceContext()
	e.dc.path.limit = e.opts.Limits.normalized().MaxPathPoints
	e.plus = newPlusState()
	e.commentGroupDepth = 0
	e.commentGroupFirst = commentGroupMark{}
	dev.beginPlayback(e)
	defer dev.endPlayback()
	if e.opts.Strict {
		if err := scanRecords(e.data, e.opts, nil); err != nil {
			return err
		}
	}
	if err := scanRecords(e.data, e.opts, func(idx int, off int64, typ uint32, rec []byte) error {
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
	}); err != nil {
		return err
	}
	if e.commentGroupDepth != 0 {
		// §2.3.3.4.1: BEGINGROUP MUST be followed by a corresponding ENDGROUP.
		// Playback stops at EMR_EOF or the first failing record without having
		// played the rest of the stream, so only a completed pass can tell that
		// a group was left open. The report points at the outermost unclosed
		// BEGINGROUP rather than at the end of the stream.
		const msg = "EMR_COMMENT_BEGINGROUP is not closed by EMR_COMMENT_ENDGROUP"
		first := e.commentGroupFirst
		e.commentGroupDepth = 0
		e.commentGroupFirst = commentGroupMark{}
		if e.opts.Strict {
			return malformed(ErrInvalidEMF, first.off, first.idx, EMR_COMMENT, msg)
		}
		e.diags = append(e.diags, Diagnostic{
			Offset:      first.off,
			RecordIndex: first.idx,
			RecordType:  EMR_COMMENT,
			Message:     msg,
		})
	}
	return nil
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
	hasHeader := len(data) >= hdrOffPalEntries+4 &&
		binary.LittleEndian.Uint32(data[0:4]) == EMR_HEADER
	var headerBytes, headerRecords, headerPalEntries uint32
	if hasHeader {
		headerBytes = binary.LittleEndian.Uint32(data[hdrOffBytes:])
		headerRecords = binary.LittleEndian.Uint32(data[hdrOffRecords:])
		headerPalEntries = binary.LittleEndian.Uint32(data[hdrOffPalEntries:])
	}
	fail := func(kind error, off int, i int, typ uint32, msg string) error {
		if !opts.Strict {
			return nil
		}
		return malformed(kind, int64(off), i, typ, msg)
	}
	for off < len(data) {
		if uint64(off)+8 > uint64(len(data)) {
			if err := fail(ErrTruncated, off, idx, 0, "record header truncated"); err != nil {
				return err
			}
			break
		}
		typ := binary.LittleEndian.Uint32(data[off:])
		rawSize := uint64(binary.LittleEndian.Uint32(data[off+4:]))
		if rawSize < 8 {
			if err := fail(ErrInvalidEMF, off, idx, typ, "record size smaller than 8"); err != nil {
				return err
			}
			break
		}
		if rawSize%4 != 0 {
			if err := fail(ErrInvalidEMF, off, idx, typ, "record size not 4-byte aligned"); err != nil {
				return err
			}
			break
		}
		if rawSize > uint64(lim.MaxRecordBytes) {
			if err := fail(ErrResourceLimit, off, idx, typ, "record exceeds MaxRecordBytes"); err != nil {
				return err
			}
			break
		}
		if rawSize > uint64(len(data)-off) {
			if err := fail(ErrTruncated, off, idx, typ, "record extends past end of data"); err != nil {
				return err
			}
			break
		}
		size := int(rawSize)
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
		if typ == EMR_HEADER && off > 0 {
			if err := fail(ErrInvalidEMF, off, idx, typ, "unexpected EMR_HEADER record"); err != nil {
				return err
			}
		}
		if kind, msg := recordVariableDataError(typ, rec, lim); msg != "" {
			if err := fail(kind, off, idx, typ, msg); err != nil {
				return err
			}
		}
		if typ == EMR_EOF && len(rec) >= eofFixedSize+eofSizeLastWidth {
			if msg := eofError(rec, hasHeader, headerPalEntries); msg != "" {
				if err := fail(ErrInvalidEMF, off, idx, typ, msg); err != nil {
					return err
				}
			}
		}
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
	if hasHeader {
		if uint64(headerBytes) != uint64(off) {
			return malformed(ErrInvalidEMF, hdrOffBytes, 0, EMR_HEADER, "EMR_HEADER nBytes does not match record stream length")
		}
		if uint64(headerRecords) != uint64(idx) {
			return malformed(ErrInvalidEMF, hdrOffRecords, 0, EMR_HEADER, "EMR_HEADER nRecords does not match record count")
		}
	}
	return nil
}

func recordVariableDataError(typ uint32, rec []byte, lim Limits) (error, string) {
	if kind, msg := commentRecordError(typ, rec); msg != "" {
		return kind, msg
	}
	if kind, msg := polyRecordError(typ, rec, lim); msg != "" {
		return kind, msg
	}
	if kind, msg := regionRecordError(typ, rec, lim); msg != "" {
		return kind, msg
	}
	return ErrInvalidEMF, dibRecordVariableDataError(typ, rec)
}

func dibRecordVariableDataError(typ uint32, rec []byte) string {
	var offBmiAt, cbBmiAt, offBitsAt, cbBitsAt int
	dataStart := uint64(0)
	switch typ {
	case EMR_CREATEDIBPATTERNBRUSHPT, EMR_CREATEMONOBRUSH:
		if len(rec) < 32 {
			return ""
		}
		offBmiAt, cbBmiAt, offBitsAt, cbBitsAt = 16, 20, 24, 28
		dataStart = 32
	case EMR_EXTCREATEPEN:
		if len(rec) < 52 {
			return ""
		}
		nStyleEntries := uint64(binary.LittleEndian.Uint32(rec[48:52]))
		if nStyleEntries > (uint64(len(rec))-52)/4 {
			return "EMR_EXTCREATEPEN style entries exceed record size"
		}
		dataStart = 52 + nStyleEntries*4
		offBmiAt, cbBmiAt, offBitsAt, cbBitsAt = 12, 16, 20, 24
	default:
		return ""
	}

	offBmi, cbBmi, msg := recordDataRange(rec, offBmiAt, cbBmiAt, dataStart, "DIB header")
	if msg != "" {
		return msg
	}
	offBits, cbBits, msg := recordDataRange(rec, offBitsAt, cbBitsAt, dataStart, "DIB bits")
	if msg != "" {
		return msg
	}
	if cbBmi != 0 && cbBits != 0 && offBmi < offBits+cbBits && offBits < offBmi+cbBmi {
		return "DIB header overlaps DIB bits"
	}
	return ""
}

func recordDataRange(rec []byte, offAt, sizeAt int, dataStart uint64, name string) (uint64, uint64, string) {
	off := uint64(binary.LittleEndian.Uint32(rec[offAt : offAt+4]))
	size := uint64(binary.LittleEndian.Uint32(rec[sizeAt : sizeAt+4]))
	// 空缺的可选 DIB 块有两种常见写法：offset 与 size 全 0；或 size 为 0 且
	// offset 指向记录末尾（空区间）。两者都表示"未提供该块"；其余一零一非零
	// 的组合仍视为不成对。
	if (off == 0) != (size == 0) && !(size == 0 && off == uint64(len(rec))) {
		return 0, 0, name + " offset and size must both be zero or nonzero"
	}
	if size == 0 {
		return 0, 0, ""
	}
	if off < dataStart || off%4 != 0 || off+size > uint64(len(rec)) {
		return 0, 0, name + " range out of bounds or misaligned"
	}
	return off, size, ""
}

func eofError(rec []byte, hasHeader bool, headerPalEntries uint32) string {
	size := len(rec)
	if binary.LittleEndian.Uint32(rec[size-eofSizeLastWidth:]) != uint32(size) {
		return "EMR_EOF SizeLast does not match Size"
	}
	nPal := binary.LittleEndian.Uint32(rec[8:12])
	offPal := binary.LittleEndian.Uint32(rec[12:16])
	if nPal == 0 {
		if offPal != 0 && (offPal < eofFixedSize || offPal%4 != 0 || uint64(offPal) > uint64(size-eofSizeLastWidth)) {
			return "EMR_EOF offPalEntries out of range"
		}
	} else if offPal < eofFixedSize || offPal%4 != 0 ||
		uint64(offPal)+uint64(nPal)*logPaletteEntrySize > uint64(size-eofSizeLastWidth) {
		return "EMR_EOF palette entries out of range"
	}
	if hasHeader && headerPalEntries != nPal {
		return "EMR_EOF nPalEntries does not match EMR_HEADER nPalEntries"
	}
	return ""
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
	data := e.data
	if len(data) < emfHeaderMinSize {
		return malformed(ErrTruncated, 0, 0, 0, "data shorter than EMR_HEADER")
	}
	typ := binary.LittleEndian.Uint32(data[0:4])
	size := int(binary.LittleEndian.Uint32(data[4:8]))
	if typ != EMR_HEADER {
		return malformed(ErrInvalidEMF, 0, 0, typ, "first record is not EMR_HEADER")
	}
	if size < emfHeaderMinSize || size%4 != 0 || size > len(data) {
		return malformed(ErrInvalidEMF, 0, 0, typ, "invalid EMR_HEADER size")
	}
	h := &e.header
	h.Size = uint32(size)
	h.Bounds = readRectL(data, hdrOffBounds)
	h.Frame = readRectL(data, hdrOffFrame)
	h.Signature = binary.LittleEndian.Uint32(data[hdrOffSignature:])
	if h.Signature != emfSignature {
		return malformed(ErrInvalidEMF, 0, 0, typ, "bad EMF signature")
	}
	h.Version = binary.LittleEndian.Uint32(data[hdrOffVersion:])
	h.Bytes = binary.LittleEndian.Uint32(data[hdrOffBytes:])
	h.Records = binary.LittleEndian.Uint32(data[hdrOffRecords:])
	h.Handles = binary.LittleEndian.Uint16(data[hdrOffHandles:])
	h.Reserved = binary.LittleEndian.Uint16(data[hdrOffReserved:])
	h.DescriptionLen = binary.LittleEndian.Uint32(data[hdrOffDescription:])
	h.DescriptionOffset = binary.LittleEndian.Uint32(data[hdrOffDescOffset:])
	h.PaletteEntries = binary.LittleEndian.Uint32(data[hdrOffPalEntries:])
	h.DeviceSize = readSizeL(data, hdrOffDevice)
	h.MillimeterSize = readSizeL(data, hdrOffMillimeters)
	var cbPixel, offPixel uint32
	if size >= emfHeaderExt1 {
		cbPixel = binary.LittleEndian.Uint32(data[hdrOffPixelFormat:])
		offPixel = binary.LittleEndian.Uint32(data[hdrOffPixelFmtOff:])
	}
	h.HeaderSize = computeHeaderSize(uint32(size), h.DescriptionLen, h.DescriptionOffset, cbPixel, offPixel)
	var rawOpenGL uint32
	if h.HeaderSize >= emfHeaderExt1 {
		h.PixelFormat = cbPixel
		h.PixelFormatOffset = offPixel
		rawOpenGL = binary.LittleEndian.Uint32(data[hdrOffOpenGL:])
		h.OpenGL = rawOpenGL != 0
	}
	if h.HeaderSize >= emfHeaderExt2 {
		h.MicrometerSize = readSizeL(data, hdrOffMicrometersX)
	}
	if h.Bytes > uint32(len(data)) {
		return malformed(ErrTruncated, 0, 0, typ, "EMR_HEADER nBytes exceeds data length")
	}
	if e.opts.Strict {
		if err := e.validateHeader(rawOpenGL); err != nil {
			return err
		}
	}
	e.readDescription(int(h.DescriptionLen), int(h.DescriptionOffset))
	return nil
}

func computeHeaderSize(size, nDesc, offDesc, cbPixel, offPixel uint32) uint32 {
	hs := size
	if offDesc >= emfHeaderMinSize && uint64(offDesc)+uint64(nDesc)*2 <= uint64(size) {
		hs = offDesc
	}
	if hs >= emfHeaderExt1 && offPixel >= emfHeaderExt1 &&
		uint64(offPixel)+uint64(cbPixel) <= uint64(size) && offPixel < hs {
		hs = offPixel
	}
	return hs
}

func (e *EMF) validateHeader(rawOpenGL uint32) error {
	h := &e.header
	if h.Version != emfVersion {
		return malformed(ErrInvalidEMF, 0, 0, EMR_HEADER, "unsupported EMF version")
	}
	if h.Reserved != 0 {
		return malformed(ErrInvalidEMF, 0, 0, EMR_HEADER, "EMR_HEADER reserved field is not zero")
	}
	if h.HeaderSize >= emfHeaderExt1 {
		if rawOpenGL > 1 {
			return malformed(ErrInvalidEMF, 0, 0, EMR_HEADER, "invalid bOpenGL value")
		}
		if h.PixelFormat != 0 || h.PixelFormatOffset != 0 {
			if h.PixelFormat == 0 || h.PixelFormatOffset == 0 {
				return malformed(ErrInvalidEMF, 0, 0, EMR_HEADER, "incomplete pixel format descriptor")
			}
			if h.PixelFormatOffset < emfHeaderExt1 ||
				uint64(h.PixelFormatOffset)+uint64(h.PixelFormat) > uint64(h.Size) {
				return malformed(ErrInvalidEMF, 0, 0, EMR_HEADER, "pixel format descriptor out of range")
			}
		}
	}
	if h.DescriptionLen != 0 || h.DescriptionOffset != 0 {
		if h.DescriptionLen == 0 || h.DescriptionOffset == 0 {
			return malformed(ErrInvalidEMF, 0, 0, EMR_HEADER, "incomplete description")
		}
		if h.DescriptionOffset < emfHeaderMinSize ||
			uint64(h.DescriptionOffset)+uint64(h.DescriptionLen)*2 > uint64(h.Size) {
			return malformed(ErrInvalidEMF, 0, 0, EMR_HEADER, "description out of range")
		}
	}
	if h.PixelFormat != 0 && h.DescriptionLen != 0 &&
		uint64(h.PixelFormatOffset) < uint64(h.DescriptionOffset)+uint64(h.DescriptionLen)*2 &&
		uint64(h.DescriptionOffset) < uint64(h.PixelFormatOffset)+uint64(h.PixelFormat) {
		return malformed(ErrInvalidEMF, 0, 0, EMR_HEADER, "description overlaps pixel format descriptor")
	}
	if int(h.Handles) > e.opts.Limits.normalized().MaxObjects {
		return malformed(ErrResourceLimit, 0, 0, EMR_HEADER, "EMR_HEADER nHandles exceeds MaxObjects")
	}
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
	if remaining := (len(e.data) - offDesc) / 2; nDesc > remaining {
		nDesc = remaining
	}
	byteLen := nDesc * 2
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
// 未定义模式不修改状态并返回 false。
func (e *EMF) applyModifyWorld(xf XForm, mode uint32) bool {
	identity := XForm{M11: 1, M12: 0, M21: 0, M22: 1, Dx: 0, Dy: 0}
	switch mode {
	case 1: // MWT_IDENTITY：忽略 XForm，复位为单位阵
		e.dc.world = identity
		e.dc.hasWorld = false
	case 2: // MWT_LEFTMULTIPLY：先应用指定变换，再应用当前变换
		current := e.dc.world
		if !e.dc.hasWorld {
			current = identity
		}
		e.dc.world = multiplyXForm(current, xf)
		e.dc.hasWorld = true
	case 3: // MWT_RIGHTMULTIPLY：先应用当前变换，再应用指定变换
		current := e.dc.world
		if !e.dc.hasWorld {
			current = identity
		}
		e.dc.world = multiplyXForm(xf, current)
		e.dc.hasWorld = true
	case 4: // MWT_SET：等同 SETWORLDTRANSFORM
		e.dc.world = xf
		e.dc.hasWorld = true
	default:
		return false
	}
	return true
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
	// toDevice evaluates X' = M11*X + M21*Y + Dx and
	// Y' = M12*X + M22*Y + Dy. The returned product applies b first, then a.
	// These operand orders are pinned by Windows GDI GetWorldTransform
	// measurements. With A={1,2,3,4,5,6}, B={7,8,9,10,11,12}:
	// MWT_LEFTMULTIPLY(A, B) stores {31,46,39,58,52,76}; RIGHT stores
	// {25,28,57,64,100,112}. See TestStateRecordsModifyWorldAffine.
	return XForm{
		M11: a.M11*b.M11 + a.M21*b.M12,
		M12: a.M12*b.M11 + a.M22*b.M12,
		M21: a.M11*b.M21 + a.M21*b.M22,
		M22: a.M12*b.M21 + a.M22*b.M22,
		Dx:  a.M11*b.Dx + a.M21*b.Dy + a.Dx,
		Dy:  a.M12*b.Dx + a.M22*b.Dy + a.Dy,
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
