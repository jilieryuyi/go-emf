package emf

import (
	"image"
	"image/color"
)

type PointL struct {
	X, Y int32
}

type SizeL struct {
	CX, CY int32
}

type RectL struct {
	Left, Top, Right, Bottom int32
}

func (r RectL) Empty() bool {
	return r.Left >= r.Right || r.Top >= r.Bottom
}

type ColorRef struct {
	Red, Green, Blue, Reserved uint8
}

func (c ColorRef) RGBA() color.RGBA {
	return color.RGBA{R: c.Red, G: c.Green, B: c.Blue, A: 255}
}

type LogBrush struct {
	Style uint32
	Color ColorRef
	Hatch uint32
}

type LogPen struct {
	Style uint32
	Width PointL
	Color ColorRef
}

type ExtLogPen struct {
	PenStyle   uint32
	Width      uint32
	BrushStyle uint32
	Color      ColorRef
	Hatch      uint32
	NumEntries uint32
}

type XForm struct {
	M11, M12, M21, M22, Dx, Dy float32
}

type EmrHeader struct {
	Bounds         RectL
	Frame          RectL
	Signature      uint32
	Version        uint32
	Bytes          uint32
	Records        uint32
	Handles        uint16
	DeviceSize     SizeL
	MillimeterSize SizeL
}

type gdiObject interface {
	gdiObject()
}

type brushObj struct {
	brush   LogBrush
	pattern image.Image // MS-EMF EMR_CREATEDIBPATTERNBRUSHPT 嵌入 DIB 图案
}

func (brushObj) gdiObject() {}

type penObj struct {
	width float64
	color ColorRef
	style uint32
}

func (penObj) gdiObject() {}

type fontObj struct {
	height int32
	weight int32
	italic uint8
	face   string
}

func (fontObj) gdiObject() {}
