package emf

import (
	"encoding/binary"
	"image"
	"math"

	"github.com/jilieryuyi/go-magic"
)

// EMF parses and plays back Enhanced Metafiles (MS-EMF).
type EMF struct {
	data   []byte
	header EmrHeader
	dc     deviceContext
	dev    Device
	maxW   float64
	maxH   float64
}

// IsEMF reports whether data looks like an EMF metafile.
func IsEMF(data []byte) bool {
	return magic.Is(data, magic.FileTypeEMF)
}

// Parse creates an EMF playback context.
func Parse(data []byte, dev Device) (*EMF, error) {
	if !IsEMF(data) {
		return nil, ErrNotEMF
	}
	e := &EMF{
		data: data,
		dc:   *newDeviceContext(),
		dev:  dev,
	}
	if err := e.readHeader(); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *EMF) Play() error {
	if e.dev != nil {
		e.dev.beginPlayback(e)
	}
	for off := 0; off+8 <= len(e.data); {
		typ := binary.LittleEndian.Uint32(e.data[off:])
		size := int(binary.LittleEndian.Uint32(e.data[off+4:]))
		if size < 8 || off+size > len(e.data) {
			break
		}
		rec := e.data[off : off+size]
		e.playRecord(typ, rec)
		off += size
	}
	if e.dev != nil {
		e.dev.endPlayback()
	}
	return nil
}

func (e *EMF) readHeader() error {
	if len(e.data) < 88 {
		return ErrInvalidEMF
	}
	e.header.Bounds = readRectL(e.data, 8)
	e.header.Frame = readRectL(e.data, 24)
	e.header.Signature = binary.LittleEndian.Uint32(e.data[40:44])
	if e.header.Signature != emfSignature {
		return ErrInvalidEMF
	}
	e.header.DeviceSize = SizeL{
		CX: int32(binary.LittleEndian.Uint32(e.data[72:76])),
		CY: int32(binary.LittleEndian.Uint32(e.data[76:80])),
	}
	e.header.MillimeterSize = SizeL{
		CX: int32(binary.LittleEndian.Uint32(e.data[80:84])),
		CY: int32(binary.LittleEndian.Uint32(e.data[84:88])),
	}
	return nil
}

// applyModifyWorld 按 MS-EMF §2.1.24 ModifyWorldTransformMode 更新世界变换：
// MWT_IDENTITY=1、MWT_LEFTMULTIPLY=2、MWT_RIGHTMULTIPLY=3、MWT_SET=4。
// 此前枚举整体错位（把 2 当成 IDENTITY），导致 Excel camera 图（如本文件表1 image2.emf）
// 中大量 iMode=2 的缩放/平移被丢弃，回放几乎白板。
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
