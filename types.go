package emf

import (
	"image"
	"image/color"
	"math"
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
	PenStyle     uint32
	Width        uint32
	BrushStyle   uint32
	Color        ColorRef
	Hatch        uint32
	NumEntries   uint32
	StyleEntries []uint32
}

type XForm struct {
	M11, M12, M21, M22, Dx, Dy float32
}

// ColorAdjustment represents the 24-byte MS-EMF §2.2.2 ColorAdjustment object.
// The zero value is an unset adjustment (Size is 0, not 0x0018). Fields are
// stored as received; SHOULD-level value ranges are not enforced on playback.
type ColorAdjustment struct {
	Size                            uint16
	Values                          uint16
	IlluminantIndex                 uint16
	RedGamma, GreenGamma, BlueGamma uint16
	ReferenceBlack, ReferenceWhite  uint16
	Contrast, Brightness            int16
	Colorfulness, RedGreenTint      int16
}

type EmrHeader struct {
	Bounds            RectL
	Frame             RectL
	Signature         uint32
	Version           uint32
	Bytes             uint32
	Records           uint32
	Handles           uint16
	Reserved          uint16
	DeviceSize        SizeL
	MillimeterSize    SizeL
	MicrometerSize    SizeL
	Description       string
	DescriptionLen    uint32
	DescriptionOffset uint32
	PaletteEntries    uint32
	PixelFormat       uint32 // cbPixelFormat
	PixelFormatOffset uint32
	OpenGL            bool
	Size              uint32
	HeaderSize        uint32 // Figure 3 计算出的头部类型判定长度（MS-EMF §2.3.4.2）
}

type gdiObject interface {
	gdiObject()
}

type brushObj struct {
	brush   LogBrush
	pattern image.Image  // MS-EMF EMR_CREATEDIBPATTERNBRUSHPT 嵌入 DIB 图案
	mono    *monoPattern // MS-EMF EMR_CREATEMONOBRUSH 解码后的 1bpp 位图
}

func (brushObj) gdiObject() {}

type penObj struct {
	width float64
	color ColorRef
	style uint32
	// EMR_EXTCREATEPEN 的附加状态；传统 CREATEPEN/库存笔不设置 extended。
	extended     bool
	brushStyle   uint32
	hatch        uint32
	styleEntries []uint32
	pattern      image.Image
}

func (penObj) gdiObject() {}

type fontObj struct {
	height         int32
	lfWidth        int32
	weight         int32
	italic         uint8
	underline      uint8
	strikeOut      uint8
	face           string
	charset        uint8
	outPrecision   uint8
	clipPrecision  uint8
	escapement     int32
	orientation    int32
	quality        uint8
	pitchAndFamily uint8
}

func (fontObj) gdiObject() {}

type paletteObj struct {
	entries []color.RGBA
}

func (paletteObj) gdiObject() {}

type regionObj struct {
	rects     []RectL
	canonical bool // rects are sorted, disjoint horizontal bands
}

func (regionObj) gdiObject() {}

func (r *regionObj) clone() *regionObj {
	if r == nil {
		return nil
	}
	return &regionObj{rects: append([]RectL(nil), r.rects...), canonical: r.canonical}
}

// bounds returns the bounding rectangle of the region's rectangles.
func (r *regionObj) bounds() RectL {
	if r == nil || len(r.rects) == 0 {
		return RectL{}
	}
	out := r.rects[0]
	for _, rc := range r.rects[1:] {
		if rc.Left < out.Left {
			out.Left = rc.Left
		}
		if rc.Top < out.Top {
			out.Top = rc.Top
		}
		if rc.Right > out.Right {
			out.Right = rc.Right
		}
		if rc.Bottom > out.Bottom {
			out.Bottom = rc.Bottom
		}
	}
	return out
}

// intersectRect intersects two axis-aligned rectangles.
func intersectRegionRect(r *regionObj, rc RectL) *regionObj {
	if r == nil {
		if rc.Empty() {
			return &regionObj{}
		}
		return &regionObj{rects: []RectL{rc}}
	}
	out := &regionObj{}
	for _, a := range r.rects {
		ir := intersectRect(&a, &rc)
		if !ir.Empty() {
			out.rects = append(out.rects, *ir)
		}
	}
	return out
}

// intersectRect returns the intersection of two rectangles.
func intersectRect(a, b *RectL) *RectL {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	left := a.Left
	if b.Left > left {
		left = b.Left
	}
	top := a.Top
	if b.Top > top {
		top = b.Top
	}
	right := a.Right
	if b.Right < right {
		right = b.Right
	}
	bottom := a.Bottom
	if b.Bottom < bottom {
		bottom = b.Bottom
	}
	if left >= right || top >= bottom {
		return &RectL{}
	}
	return &RectL{Left: left, Top: top, Right: right, Bottom: bottom}
}

type colorSpaceObj struct {
	kind uint32
	data []byte
}

func (colorSpaceObj) gdiObject() {}

// DIBColors enumerates the DIBColors enumeration (MS-EMF §2.1.6).
type DIBColors uint32

const (
	DibRGBColors  DIBColors = 0
	DibPalColors  DIBColors = 1
	DibPalIndices DIBColors = 2
)

// RegionCombineMode enumerates the RegionCombineMode enumeration (MS-EMF §2.1.23).
type RegionCombineMode uint32

const (
	RgnAnd  RegionCombineMode = 1
	RgnOr   RegionCombineMode = 2
	RgnXor  RegionCombineMode = 3
	RgnDiff RegionCombineMode = 4
	RgnCopy RegionCombineMode = 5
)

func maskWidth(mask uint32) int {
	if mask == 0 {
		return 0
	}
	n := 0
	for m := mask; m&1 == 0; m >>= 1 {
		n++
	}
	w := 0
	for m := mask >> n; m&1 == 1; m >>= 1 {
		w++
	}
	return w
}

func clampFloat(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
