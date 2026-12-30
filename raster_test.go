package emf

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"testing"
)

// ---------- helpers ----------

// newRasterHarness builds a RasterDevice backed by an EMF whose bounds match
// the requested size, and starts playback so img is allocated and white-filled.
func newRasterHarness(w, h int) (*RasterDevice, *EMF) {
	dev := NewRasterDevice(float64(w), float64(h))
	e := &EMF{
		dc:     *newDeviceContext(),
		plus:   newPlusState(),
		header: EmrHeader{Bounds: RectL{Left: 0, Top: 0, Right: int32(w), Bottom: int32(h)}},
		opts:   DefaultParseOptions(),
	}
	dev.beginPlayback(e)
	return dev, e
}

func rasterSolidBrush(c ColorRef) *brushObj {
	return &brushObj{brush: LogBrush{Style: BS_SOLID, Color: c}}
}

func rasterPattern(fg, bg color.RGBA) *brushObj {
	pat := image.NewRGBA(image.Rect(0, 0, 2, 2))
	pat.SetRGBA(0, 0, fg)
	pat.SetRGBA(1, 0, bg)
	pat.SetRGBA(0, 1, bg)
	pat.SetRGBA(1, 1, fg)
	return &brushObj{brush: LogBrush{Style: BS_DIBPATTERNPT}, pattern: pat}
}

func rasterHasNonWhite(img *image.RGBA, r image.Rectangle) bool {
	if img == nil {
		return false
	}
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R != 255 || c.G != 255 || c.B != 255 {
				return true
			}
		}
	}
	return false
}

// ---------- device lifecycle ----------

func TestRasterDeviceDefaultsAndSetters(t *testing.T) {
	d := NewRasterDevice(0, -5)
	if d.maxW != 2048 || d.maxH != 2048 {
		t.Fatalf("defaults = %v,%v", d.maxW, d.maxH)
	}
	if d.ssScale != 1 {
		t.Fatalf("ssScale = %v", d.ssScale)
	}
	d = NewRasterDevice(100, 50)
	if d.maxW != 100 || d.maxH != 50 {
		t.Fatalf("sizes = %v,%v", d.maxW, d.maxH)
	}
	d.setMaxSize(0, -1)
	if d.maxW != 100 || d.maxH != 50 {
		t.Fatalf("non-positive setMaxSize should be ignored: %v,%v", d.maxW, d.maxH)
	}
	d.setMaxSize(300, 0)
	if d.maxW != 300 || d.maxH != 50 {
		t.Fatalf("setMaxSize(w>0,0) = %v,%v", d.maxW, d.maxH)
	}
	d.setMaxSize(0, 60)
	if d.maxW != 300 || d.maxH != 60 {
		t.Fatalf("setMaxSize(0,h>0) = %v,%v", d.maxW, d.maxH)
	}
}

func TestRasterBeginEndPlayback(t *testing.T) {
	// ssScale < 1 is clamped to 1.
	dev := NewRasterDevice(64, 64)
	dev.ssScale = 0.25
	e := &EMF{dc: *newDeviceContext(), header: EmrHeader{Bounds: RectL{0, 0, 64, 64}}}
	dev.clipSrc = &regionObj{}
	dev.clipRects = []image.Rectangle{image.Rect(0, 0, 1, 1)}
	dev.beginPlayback(e)
	if e.dc.pixelScale != 1 {
		t.Fatalf("pixelScale = %v, want 1", e.dc.pixelScale)
	}
	if dev.clipSrc != nil || dev.clipRects != nil {
		t.Fatalf("clip cache not reset: %v %v", dev.clipSrc, dev.clipRects)
	}
	img, ok := dev.Image().(*image.RGBA)
	if !ok || img == nil {
		t.Fatalf("Image() = %T", dev.Image())
	}
	if img.Bounds() != image.Rect(0, 0, 64, 64) {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	if got := img.RGBAAt(0, 0); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("background not white: %v", got)
	}
	dev.endPlayback()

	// ssScale >= 1 scales the backing image.
	dev2 := NewRasterDevice(64, 64)
	dev2.ssScale = 2
	e2 := &EMF{dc: *newDeviceContext(), header: EmrHeader{Bounds: RectL{0, 0, 64, 64}}}
	dev2.beginPlayback(e2)
	if b := dev2.Image().Bounds(); b.Dx() != 128 || b.Dy() != 128 {
		t.Fatalf("ss bounds = %v", b)
	}
	if e2.dc.pixelScale != 2 {
		t.Fatalf("pixelScale = %v, want 2", e2.dc.pixelScale)
	}
}

// ---------- clipping ----------

func TestRasterInClip(t *testing.T) {
	if !(&RasterDevice{}).inClip(1, 1) {
		t.Fatal("nil device should not clip")
	}
	dev, e := newRasterHarness(40, 40)
	if !dev.inClip(1, 1) {
		t.Fatal("no clip should allow")
	}
	// Rect with empty device rectangle is dropped while a valid rect allows.
	e.dc.clip = &regionObj{rects: []RectL{{5, 5, 15, 15}, {20, 20, 20, 20}}}
	if !dev.inClip(10, 10) {
		t.Fatal("inside clip rect should allow")
	}
	if dev.inClip(30, 30) {
		t.Fatal("outside clip rects should reject")
	}
	// Reversed rect coordinates still form a valid device rectangle.
	e.dc.clip = &regionObj{rects: []RectL{{30, 30, 10, 10}}}
	if !dev.inClip(15, 15) {
		t.Fatal("reversed rect should allow inside")
	}
	// Empty clip list rejects everything.
	e.dc.clip = &regionObj{}
	if dev.inClip(0, 0) {
		t.Fatal("empty clip must reject")
	}
}

func TestRasterClipBounds(t *testing.T) {
	// Nil emf returns image bounds.
	dev := &RasterDevice{img: image.NewRGBA(image.Rect(0, 0, 10, 10))}
	if b := dev.clipBounds(); b != image.Rect(0, 0, 10, 10) {
		t.Fatalf("nil emf bounds = %v", b)
	}
	dev2, e := newRasterHarness(20, 20)
	if b := dev2.clipBounds(); b != image.Rect(0, 0, 20, 20) {
		t.Fatalf("no clip bounds = %v", b)
	}
	// Empty clip rect list yields the empty rectangle.
	e.dc.clip = &regionObj{}
	if b := dev2.clipBounds(); !b.Empty() {
		t.Fatalf("empty clip bounds = %v", b)
	}
	// Centre-sampling maps the fractional bounds {10/3,40/3} to integer
	// pixels {3,...,12}. clipBounds is the tight enclosure of inClip's mask.
	e.dc.windowExt = SizeL{CX: 3, CY: 3}
	e.dc.viewExt = SizeL{CX: 10, CY: 10}
	e.dc.clip = &regionObj{rects: []RectL{{1, 1, 4, 4}}}
	if got := dev2.clipBounds(); got != image.Rect(3, 3, 13, 13) {
		t.Fatalf("fractional clip bounds = %v", got)
	}
	// Device coverage is centre-sampled, and clipBounds must agree with inClip.
	e.dc.viewExt = SizeL{CX: 20, CY: 20}
	e.dc.clip = &regionObj{rects: []RectL{{1, 1, 4, 4}}}
	want := image.Rect(7, 7, 27, 27).Intersect(dev2.img.Bounds())
	if got := dev2.clipBounds(); got != want {
		t.Fatalf("fractional clip bounds = %v, want %v", got, want)
	}
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			wantIn := image.Pt(x, y).In(want)
			if got := dev2.inClip(x, y); got != wantIn {
				t.Fatalf("fractional inClip(%d,%d) = %v, bounds membership = %v", x, y, got, wantIn)
			}
		}
	}
	// Multiple rects union, then intersect with image bounds.
	e.dc.windowExt = SizeL{CX: 1, CY: 1}
	e.dc.viewExt = SizeL{CX: 1, CY: 1}
	e.dc.clip = &regionObj{rects: []RectL{{2, 2, 6, 6}, {-4, -4, 3, 3}}}
	if b := dev2.clipBounds(); b != image.Rect(0, 0, 6, 6) {
		t.Fatalf("union clip bounds = %v", b)
	}
}

// ---------- pixel primitives ----------

func TestRasterSetPixelAndPlot(t *testing.T) {
	nilDev := &RasterDevice{}
	nilDev.setPixel(0, 0, color.RGBA{R: 1})
	nilDev.plot(0, 0, color.RGBA{R: 1})

	dev, e := newRasterHarness(10, 10)
	dev.setPixel(-1, 0, color.RGBA{R: 10}) // out of bounds
	dev.setPixel(1, 1, color.RGBA{R: 10})  // alpha 0 becomes 255
	if got := dev.img.RGBAAt(1, 1); got != (color.RGBA{R: 10, A: 255}) {
		t.Fatalf("setPixel = %v", got)
	}
	e.dc.clip = &regionObj{rects: []RectL{{0, 0, 5, 5}}}
	dev.setPixel(8, 8, color.RGBA{R: 1, A: 255})
	if got := dev.img.RGBAAt(8, 8); got.R != 255 {
		t.Fatalf("clipped setPixel wrote %v", got)
	}
	e.dc.clip = nil

	// Out-of-bounds plot call leaves the pixel untouched.
	dev.plot(-1, 0, color.RGBA{R: 1}) // out of bounds
	_ = dev
	e.dc.rop2 = 0
	dev.plot(2, 2, color.RGBA{R: 1, G: 2, B: 3})
	if got := dev.img.RGBAAt(2, 2); got != (color.RGBA{R: 1, G: 2, B: 3, A: 255}) {
		t.Fatalf("plot rop0 = %v", got)
	}
	e.dc.rop2 = R2_COPYPEN
	dev.plot(3, 3, color.RGBA{R: 4, G: 5, B: 6})
	if got := dev.img.RGBAAt(3, 3); got != (color.RGBA{R: 4, G: 5, B: 6, A: 255}) {
		t.Fatalf("plot COPYPEN = %v", got)
	}
	e.dc.rop2 = R2_NOT
	dev.plot(3, 3, color.RGBA{R: 4, G: 5, B: 6})
	if got := dev.img.RGBAAt(3, 3); got != (color.RGBA{R: 251, G: 250, B: 249, A: 255}) {
		t.Fatalf("plot NOT = %v", got)
	}
	e.dc.clip = &regionObj{rects: []RectL{{0, 0, 1, 1}}}
	dev.plot(3, 3, color.RGBA{R: 4, G: 5, B: 6})
	if got := dev.img.RGBAAt(3, 3); got != (color.RGBA{R: 251, G: 250, B: 249, A: 255}) {
		t.Fatalf("clipped plot changed pixel: %v", got)
	}
}

// ---------- polygon scanline fill ----------

func TestRasterFillPolygonScan(t *testing.T) {
	nilDev := &RasterDevice{}
	nilDev.fillPolygon([]PointL{{0, 0}, {5, 0}, {5, 5}})

	dev, e := newRasterHarness(40, 40)
	if len(dev.mapPoints([]PointL{{1, 2}})) != 1 {
		t.Fatal("mapPoints length")
	}
	e.dc.brush = rasterSolidBrush(ColorRef{Red: 255, Reserved: 255})
	dev.fillPolygon([]PointL{{0, 0}, {1, 1}}) // fewer than 3 points
	dev.fillPolygonScan([]PointL{{0, 0}, {1, 1}})

	// U-shape exercises WINDING winding-count dropping to zero.
	e.dc.polyFillMode = WINDING
	u := []PointL{{2, 2}, {20, 2}, {20, 20}, {14, 20}, {14, 8}, {6, 8}, {6, 20}, {2, 20}, {2, 2}}
	dev.fillPolygonScan(u)
	if got := dev.img.RGBAAt(3, 15); got.R != 255 || got.G != 0 {
		t.Fatalf("U left bar = %v", got)
	}
	if got := dev.img.RGBAAt(10, 15); got.R != 255 || got.G != 255 {
		t.Fatalf("U gap = %v", got)
	}

	// ALTERNATE mode pairs crossings.
	e.dc.polyFillMode = ALTERNATE
	dev.fillPolygonScan(u)
	if got := dev.img.RGBAAt(3, 15); got.R != 255 || got.G != 0 {
		t.Fatalf("alternate left bar = %v", got)
	}
	if got := dev.img.RGBAAt(10, 15); got.G != 255 {
		t.Fatalf("alternate gap = %v", got)
	}

	// Implicit closing and horizontal edges.
	dev.fillPolygonScan([]PointL{{2, 22}, {20, 22}, {10, 36}})
	if got := dev.img.RGBAAt(10, 30); got.R != 255 || got.G != 0 {
		t.Fatalf("triangle = %v", got)
	}

	// Degenerate horizontal-only polygon has no scanlines.
	dev.fillPolygonScan([]PointL{{0, 0}, {10, 0}, {20, 0}})

	// Polygon extending beyond image bounds clamps scanlines.
	e.dc.rop2 = 0
	dev.fillPolygonScan([]PointL{{-20, -20}, {60, -20}, {60, 60}, {-20, 60}})
	if got := dev.img.RGBAAt(0, 0); got.R != 255 || got.G != 0 {
		t.Fatalf("clamped fill = %v", got)
	}
	// Already-closed polygon does not append a duplicate point.
	closed := []PointL{{5, 5}, {30, 5}, {30, 30}, {5, 30}, {5, 5}}
	dev.fillPolygonScan(closed)
}

func TestRasterFillSpanROP(t *testing.T) {
	dev, e := newRasterHarness(10, 10)
	e.dc.brush = rasterSolidBrush(ColorRef{Red: 255, Reserved: 255})
	// y out of bounds
	dev.fillSpanROP(0, 3, -1, R2_COPYPEN)
	dev.fillSpanROP(0, 3, 10, R2_COPYPEN)
	// reversed x and out-of-range clamping
	dev.fillSpanROP(5, 2, 1, R2_COPYPEN)
	if got := dev.img.RGBAAt(3, 1); got != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("solid span = %v", got)
	}
	dev.fillSpanROP(-5, 20, 2, R2_COPYPEN)
	if got := dev.img.RGBAAt(0, 2); got.R != 255 {
		t.Fatalf("clamped span left = %v", got)
	}
	if got := dev.img.RGBAAt(9, 2); got.R != 255 {
		t.Fatalf("clamped span right = %v", got)
	}
	// COPYPEN with nil brush falls back to applyROP2 with background colour.
	e.dc.brush = nil
	e.dc.bkColor = ColorRef{Blue: 200, Reserved: 255}
	dev.fillSpanROP(0, 2, 3, R2_COPYPEN)
	if got := dev.img.RGBAAt(0, 3); got.B != 200 {
		t.Fatalf("nil brush COPYPEN span = %v", got)
	}
	// COPYPEN with patterned brush uses applyROP2 too.
	e.dc.brush = rasterPattern(color.RGBA{G: 255, A: 255}, color.RGBA{B: 255, A: 255})
	dev.fillSpanROP(0, 2, 4, R2_COPYPEN)
	if got := dev.img.RGBAAt(0, 4); got.G != 255 {
		t.Fatalf("pattern COPYPEN span = %v", got)
	}
	// Non-COPYPEN ROP.
	dev.fillSpanROP(0, 2, 5, R2_XORPEN)
	// Clip rejection inside a span.
	e.dc.clip = &regionObj{rects: []RectL{{0, 0, 1, 1}}}
	dev.fillSpanROP(0, 10, 6, R2_COPYPEN)
}

// ---------- stroking ----------

func TestRasterStrokeClampedAndEndpoints(t *testing.T) {
	dev, e := newRasterHarness(30, 30)
	e.dc.pen = &penObj{width: 2, color: ColorRef{Red: 255, Reserved: 255}, style: PS_SOLID}

	dev.strokePolyline([]PointL{{2, 2}}) // fewer than 2 points
	// Zero-length line becomes a cap rectangle; width < 1 clamps to 1.
	dev.strokeLine(5, 5, 5, 5, color.RGBA{R: 255, A: 255}, 0)
	if got := dev.img.RGBAAt(4, 4); got.R != 255 || got.G != 0 {
		t.Fatalf("zero-length stroke = %v", got)
	}
	// Diagonal line.
	dev.strokeLine(2, 2, 20, 12, color.RGBA{B: 255, A: 255}, 2)
	if got := dev.img.RGBAAt(11, 7); got.B != 255 {
		t.Fatalf("diagonal stroke = %v", got)
	}
	// Lines fully outside the image hit plotTriangle bounds checks.
	dev.strokeLine(-5, -5, -2, -2, color.RGBA{R: 255, A: 255}, 1)
	dev.strokeLine(40, 40, 50, 50, color.RGBA{R: 255, A: 255}, 1)
	// Diagonal line whose triangles leave the image horizontal bounds.
	dev.strokeLine(-2, 10, 6, 10, color.RGBA{R: 255, A: 255}, 1)
	// Near-vertical line exercises triangle y-bounds skipping.
	dev.strokeLine(3, 3, 3.0000001, 3.0000001, color.RGBA{R: 255, A: 255}, 1)
	// Polyline with multiple segments.
	dev.strokePolyline([]PointL{{2, 22}, {15, 22}, {20, 26}})
	if !rasterHasNonWhite(dev.img, image.Rect(14, 22, 21, 28)) {
		t.Fatal("strokePolyline drew nothing")
	}
	// strokeRect with a real pen and with a null pen.
	dev.strokeRect(RectL{3, 3, 20, 18})
	if !rasterHasNonWhite(dev.img, image.Rect(3, 3, 21, 19)) {
		t.Fatal("strokeRect drew nothing")
	}
	before := dev.img.RGBAAt(3, 3)
	e.dc.pen = stockPen(8) // PS_NULL: neither polyline nor rect may paint
	dev.strokePolyline([]PointL{{0, 0}, {25, 25}})
	dev.strokeRect(RectL{3, 3, 20, 18})
	if got := dev.img.RGBAAt(3, 3); got != before {
		t.Fatalf("PS_NULL pen painted: before=%v after=%v", before, got)
	}
	// Nil pen paints nothing and must not panic.
	e.dc.pen = nil
	dev.strokePolyline([]PointL{{1, 1}, {5, 5}})
	dev.strokeRect(RectL{3, 3, 20, 18})
}

func TestRasterStrokeNilImage(t *testing.T) {
	nilDev := &RasterDevice{}
	nilDev.strokeLine(0, 0, 1, 1, color.RGBA{A: 255}, 1)
	nilDev.strokePolyline([]PointL{{0, 0}, {1, 1}})
	nilDev.strokeRect(RectL{0, 0, 5, 5})
}

// ---------- rectangles ----------

func TestRasterFillRectBranches(t *testing.T) {
	nilDev := &RasterDevice{emf: &EMF{dc: *newDeviceContext()}}
	nilDev.fillRect(RectL{0, 0, 5, 5})
	nilDev.fillRectBrushROP(0, 0, 1, 1)
	nilDev.fillRectPattern(0, 0, 1, 1)
	nilDev.fillRectSolid(RectL{0, 0, 5, 5}, color.RGBA{A: 255})

	dev, e := newRasterHarness(20, 20)
	e.dc.brush = rasterSolidBrush(ColorRef{Red: 255, Reserved: 255})

	// rop2 == 0 behaves as COPYPEN and uses fillRectF.
	e.dc.rop2 = 0
	dev.fillRect(RectL{2, 2, 5, 5})
	if got := dev.img.RGBAAt(3, 3); got.R != 255 || got.G != 0 {
		t.Fatalf("copypen rect = %v", got)
	}

	// Non-COPYPEN ROP with reversed coordinates.
	e.dc.rop2 = R2_NOT
	dev.fillRectBrushROP(8, 8, 1, 1)
	if got := dev.img.RGBAAt(2, 2); got != (color.RGBA{G: 255, B: 255, A: 255}) {
		t.Fatalf("NOT rect = %v", got)
	}

	// Out-of-bounds rows/columns are skipped.
	e.dc.rop2 = R2_XORPEN
	dev.fillRectBrushROP(-5, -5, 3, 3)
	dev.fillRectBrushROP(18, 18, 30, 30)
	// Clip rejects pixels.
	e.dc.clip = &regionObj{rects: []RectL{{0, 0, 1, 1}}}
	dev.fillRectBrushROP(0, 0, 15, 15)
	e.dc.clip = nil

	// Patterned brush path through fillRect.
	e.dc.brush = rasterPattern(color.RGBA{G: 255, A: 255}, color.RGBA{B: 255, A: 255})
	e.dc.rop2 = 0
	dev.fillRect(RectL{0, 0, 4, 4})
	if got := dev.img.RGBAAt(0, 0); got.G != 255 {
		t.Fatalf("pattern (0,0) = %v", got)
	}
	if got := dev.img.RGBAAt(1, 0); got.B != 255 {
		t.Fatalf("pattern (1,0) = %v", got)
	}
	e.dc.rop2 = R2_COPYPEN
	dev.fillRectPattern(0, 0, 4, 4)
	e.dc.rop2 = R2_XORPEN
	dev.fillRectPattern(4, 4, 0, 0) // reversed coords
	dev.fillRectPattern(-4, -4, 2, 2)
	dev.fillRectPattern(18, 18, 30, 30)
	e.dc.rop2 = 0
	dev.fillRectPattern(0, 0, 2, 2)
	e.dc.rop2 = R2_COPYPEN
	e.dc.clip = &regionObj{rects: []RectL{{0, 0, 1, 1}}}
	dev.fillRectPattern(0, 0, 4, 4)
	e.dc.clip = nil

	// fillRectSolid through copypen and translucent paths.
	dev.fillRectSolid(RectL{10, 10, 14, 14}, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	if got := dev.img.RGBAAt(11, 11); got != (color.RGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("solid rect = %v", got)
	}
	dev.fillRectSolid(RectL{10, 10, 14, 14}, color.RGBA{R: 255, A: 128})
}

func TestRasterInvertXorMapRect(t *testing.T) {
	nilDev := &RasterDevice{}
	nilDev.invertRect(RectL{0, 0, 5, 5})
	nilDev.xorRect(RectL{0, 0, 5, 5}, color.RGBA{R: 255})
	nilDev.mapRectPixels(RectL{0, 0, 5, 5}, func(c color.RGBA) color.RGBA { return c })

	dev, e := newRasterHarness(10, 10)
	dev.mapRectPixels(RectL{0, 0, 5, 5}, nil)
	dev.fillRectSolid(RectL{2, 2, 4, 4}, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	// Reversed coordinates still map the same rectangle.
	dev.invertRect(RectL{4, 4, 2, 2})
	if got := dev.img.RGBAAt(2, 2); got != (color.RGBA{R: 245, G: 235, B: 225, A: 255}) {
		t.Fatalf("inverted = %v", got)
	}
	dev.xorRect(RectL{2, 2, 4, 4}, color.RGBA{R: 255, G: 255, B: 255, A: 0})
	if got := dev.img.RGBAAt(2, 2); got != (color.RGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("xored = %v", got)
	}
	// Out-of-bounds rows and columns.
	dev.invertRect(RectL{-5, -5, 2, 2})
	dev.invertRect(RectL{8, 8, 20, 20})
	// Clip rejects pixels.
	e.dc.clip = &regionObj{rects: []RectL{{0, 0, 1, 1}}}
	before := dev.img.RGBAAt(3, 3)
	dev.xorRect(RectL{0, 0, 5, 5}, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	if got := dev.img.RGBAAt(3, 3); got != before {
		t.Fatalf("clipped xor changed pixel: %v != %v", got, before)
	}
}

// ---------- ellipses, round rects, arcs ----------

func TestRasterEllipseAndRoundRect(t *testing.T) {
	nilDev := &RasterDevice{}
	nilDev.fillEllipse(RectL{0, 0, 10, 10})
	nilDev.strokeEllipse(RectL{0, 0, 10, 10})
	nilDev.fillRoundRect(RectL{0, 0, 10, 10}, SizeL{CX: 2, CY: 2})
	nilDev.strokeRoundRect(RectL{0, 0, 10, 10}, SizeL{CX: 2, CY: 2})

	dev, e := newRasterHarness(60, 60)
	e.dc.brush = rasterSolidBrush(ColorRef{Red: 255, Reserved: 255})
	e.dc.pen = &penObj{width: 1, color: ColorRef{Blue: 255, Reserved: 255}, style: PS_SOLID}

	// Empty rectangles are ignored.
	dev.fillEllipse(RectL{10, 10, 5, 5})
	dev.strokeEllipse(RectL{10, 10, 5, 5})
	dev.fillRoundRect(RectL{10, 10, 5, 5}, SizeL{CX: 2, CY: 2})
	dev.strokeRoundRect(RectL{10, 10, 5, 5}, SizeL{CX: 2, CY: 2})

	dev.fillEllipse(RectL{5, 5, 35, 35})
	if got := dev.img.RGBAAt(20, 20); got.R != 255 || got.G != 0 {
		t.Fatalf("filled ellipse centre = %v", got)
	}
	dev.strokeEllipse(RectL{5, 5, 35, 35})
	if !rasterHasNonWhite(dev.img, image.Rect(5, 5, 36, 36)) {
		t.Fatal("strokeEllipse drew nothing")
	}

	// Polygon generation branches: segs < 8 clamped.
	if got := ellipsePolygon(RectL{0, 0, 10, 10}, 3); len(got) != 9 {
		t.Fatalf("ellipsePolygon segs clamp len = %d", len(got))
	}
	// Zero radius falls back to four corner points.
	if got := roundRectPolygon(RectL{0, 0, 20, 10}, SizeL{CX: 0, CY: 0}); len(got) != 4 {
		t.Fatalf("zero corner polygon len = %d", len(got))
	}
	// Radius clamped to half width/height.
	if got := roundRectPolygon(RectL{0, 0, 20, 10}, SizeL{CX: 100, CY: 100}); len(got) == 0 {
		t.Fatal("clamped corner polygon empty")
	}
	dev.fillRoundRect(RectL{5, 5, 40, 30}, SizeL{CX: 8, CY: 8})
	if got := dev.img.RGBAAt(22, 17); got.R != 255 || got.G != 0 {
		t.Fatalf("filled round rect centre = %v", got)
	}
	dev.strokeRoundRect(RectL{5, 5, 40, 30}, SizeL{CX: 8, CY: 8})
}

func TestRasterDrawArc(t *testing.T) {
	dev, e := newRasterHarness(60, 60)
	e.dc.brush = rasterSolidBrush(ColorRef{Red: 255, Reserved: 255})
	e.dc.pen = &penObj{width: 1, color: ColorRef{Blue: 255, Reserved: 255}, style: PS_SOLID}
	box := RectL{10, 10, 50, 50}
	start := PointL{X: 50, Y: 30}
	end := PointL{X: 30, Y: 50}

	dev.drawArc(box, start, end, arcPie)
	if !rasterHasNonWhite(dev.img, image.Rect(10, 10, 51, 51)) {
		t.Fatal("pie drew nothing")
	}
	dev.drawArc(box, start, end, arcChord)
	dev.drawArc(box, start, end, arcOpen)

	// Null brush and null pen skip filling and stroking.
	e.dc.brush = stockBrush(5)
	e.dc.pen = stockPen(8)
	dev.drawArc(box, start, end, arcPie)
	dev.drawArc(box, start, end, arcChord)

	// Pen only, open arc.
	e.dc.pen = &penObj{width: 1, color: ColorRef{Blue: 255, Reserved: 255}, style: PS_SOLID}
	dev.drawArc(box, start, end, arcOpen)

	// Clockwise direction reaches the arcDir==2 sampling loop.
	e.dc.arcDir = 2
	dev.drawArc(box, start, end, arcPie)
}

// ---------- beziers, pixels, paths ----------

func TestRasterStrokeBezierAndPixelPath(t *testing.T) {
	dev, e := newRasterHarness(80, 60)
	e.dc.brush = rasterSolidBrush(ColorRef{Red: 255, Reserved: 255})
	e.dc.pen = &penObj{width: 1, color: ColorRef{Blue: 255, Reserved: 255}, style: PS_SOLID}

	dev.strokeBezier([]PointL{{0, 0}, {5, 5}, {10, 5}}) // fewer than 4 points
	dev.strokeBezier([]PointL{{5, 5}, {15, 5}, {25, 25}, {35, 10}, {45, 10}, {50, 30}, {55, 20}})
	if !rasterHasNonWhite(dev.img, image.Rect(5, 5, 60, 35)) {
		t.Fatal("strokeBezier drew nothing")
	}

	dev.drawPixel(3.9, 4.1, ColorRef{Green: 200})
	if got := dev.img.RGBAAt(3, 4); got.G != 200 {
		t.Fatalf("drawPixel = %v", got)
	}

	var path pathBuffer
	path.moveTo(PointL{X: 5, Y: 5})
	path.lineTo(PointL{X: 25, Y: 5})
	path.lineTo(PointL{X: 25, Y: 25})
	path.closeFigure()
	path.moveTo(PointL{X: 5, Y: 25})
	path.lineTo(PointL{X: 10, Y: 30})
	path.curveTo(PointL{X: 15, Y: 30}, PointL{X: 20, Y: 30}, PointL{X: 22, Y: 26})
	e.dc.path = path
	dev.fillPath(&e.dc)
	if got := dev.img.RGBAAt(20, 10); got.R != 255 || got.G != 0 {
		t.Fatalf("fillPath = %v", got)
	}
	dev.strokePath(&e.dc)
	if !rasterHasNonWhite(dev.img, image.Rect(5, 5, 26, 31)) {
		t.Fatal("strokePath drew nothing")
	}
}

// ---------- DIB drawing ----------

func TestRasterDrawDIB(t *testing.T) {
	nilDev := &RasterDevice{}
	nilDev.drawDIB(PointL{}, SizeL{}, image.NewRGBA(image.Rect(0, 0, 1, 1)))

	dev, e := newRasterHarness(40, 40)
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	fillRectColor(src, color.RGBA{R: 255, G: 100, B: 50, A: 255})
	dev.drawDIB(PointL{X: 5, Y: 5}, SizeL{CX: 10, CY: 10}, nil) // nil source
	dev.drawDIB(PointL{X: 5, Y: 5}, SizeL{CX: 10, CY: 10}, src)
	if got := dev.img.RGBAAt(8, 8); got.R != 255 || got.G != 100 {
		t.Fatalf("drawDIB = %v", got)
	}
	// Zero destination size with an untransformed device yields an empty rect.
	dev.drawDIB(PointL{X: 20, Y: 20}, SizeL{CX: 0, CY: 0}, src)
	if got := dev.img.RGBAAt(20, 20); got.G != 255 {
		t.Fatalf("drawDIB zero size should skip: %v", got)
	}
	// Zero size with a scaled device still resolves the source dimensions.
	scaled, scaledEMF := newRasterHarness(40, 40)
	scaled.ssScale = 1
	scaledEMF.dc.pixelScale = 2
	scaled.drawDIB(PointL{X: 5, Y: 5}, SizeL{CX: 0, CY: 0}, src)
	// A fractional pixel-scale position triggers the coordinate-mismatch path.
	scaled.drawDIB(PointL{X: 7, Y: 7}, SizeL{CX: 0, CY: 0}, src)
	// Negative destination sizes flip the destination rect.
	dev.drawDIB(PointL{X: 30, Y: 5}, SizeL{CX: -6, CY: 10}, src)
	if got := dev.img.RGBAAt(27, 8); got.R != 255 || got.G != 100 {
		t.Fatalf("drawDIB negative width = %v", got)
	}
	dev.drawDIB(PointL{X: 5, Y: 30}, SizeL{CX: 10, CY: -6}, src)
	if got := dev.img.RGBAAt(8, 27); got.R != 255 || got.G != 100 {
		t.Fatalf("drawDIB negative height = %v", got)
	}
	// Empty clip bounds produce an empty destination.
	e.dc.clip = &regionObj{}
	dev.drawDIB(PointL{X: 0, Y: 0}, SizeL{CX: 10, CY: 10}, src)
	// Non-empty clip bounds restrict the destination.
	e.dc.clip = &regionObj{rects: []RectL{{0, 0, 10, 10}}}
	dev.drawDIB(PointL{X: 0, Y: 0}, SizeL{CX: 10, CY: 10}, src)
	if got := dev.img.RGBAAt(5, 5); got.R != 255 || got.G != 100 {
		t.Fatalf("drawDIB clipped = %v", got)
	}
}

// ---------- text ----------

func TestRasterDrawText(t *testing.T) {
	nilDev := &RasterDevice{}
	nilDev.drawText(0, 0, "A", newDeviceContext())

	dev, e := newRasterHarness(80, 40)
	e.dc.textColor = ColorRef{Red: 255, Reserved: 255}
	dev.drawText(5, 5, "", &e.dc) // empty text
	dev.drawText(5, 5, "A", &e.dc)
	if !rasterHasNonWhite(dev.img, image.Rect(0, 0, 80, 40)) {
		t.Fatal("drawText drew nothing")
	}
	// Font with zero height falls back to the default logical height.
	e.dc.font = &fontObj{height: 0}
	dev.drawText(5, 5, "B", &e.dc)
	// Negative font height uses its absolute value.
	e.dc.font = &fontObj{height: -20}
	dev.drawText(30, 25, "C", &e.dc)
	// Tiny device font size clamps to one pixel.
	e.dc.windowExt = SizeL{CX: 1000, CY: 1000}
	e.dc.viewExt = SizeL{CX: 1, CY: 1}
	dev.drawText(5, 5, "D", &e.dc)
	e.dc.windowExt = SizeL{CX: 1, CY: 1}
	e.dc.viewExt = SizeL{CX: 1, CY: 1}
	// Alignment variants.
	e.dc.textAlign = TA_BASELINE
	dev.drawText(20, 15, "E", &e.dc)
	e.dc.textAlign = TA_BOTTOM
	dev.drawText(20, 15, "F", &e.dc)
	e.dc.textAlign = TA_CENTER
	dev.drawText(40, 15, "G", &e.dc)
	e.dc.textAlign = TA_RIGHT
	dev.drawText(60, 15, "H", &e.dc)
	// Fully off-canvas text exercises empty fillRect intersections.
	dev.drawText(-500, -500, "Z", &e.dc)
}

// ---------- fillRectF & composite ----------

func TestRasterFillRectFAndComposite(t *testing.T) {
	nilDev := &RasterDevice{}
	nilDev.fillRectF(0, 0, 5, 5, color.RGBA{A: 255})

	dev, e := newRasterHarness(20, 20)
	// Degenerate zero-size rect expands to one pixel.
	dev.fillRectF(5, 5, 5, 5, color.RGBA{R: 255, A: 255})
	if got := dev.img.RGBAAt(5, 5); got.R != 255 || got.G != 0 {
		t.Fatalf("zero-size fillRectF = %v", got)
	}
	// Swapped coordinates.
	dev.fillRectF(7.8, 7.8, 7.2, 7.2, color.RGBA{G: 255, A: 255})
	if got := dev.img.RGBAAt(7, 7); got.G != 255 {
		t.Fatalf("swapped fillRectF = %v", got)
	}
	// Completely outside the image.
	dev.fillRectF(30, 30, 40, 40, color.RGBA{G: 255, A: 255})
	// Translucent colour without clip uses draw.Over.
	dev.fillRectF(10, 10, 14, 14, color.RGBA{R: 255, A: 128})

	// With a clip, pixels go through compositePixel per pixel.
	e.dc.clip = &regionObj{rects: []RectL{{0, 0, 10, 10}}}
	beforeClip := dev.img.RGBAAt(11, 11)
	dev.fillRectF(0, 0, 12, 12, color.RGBA{B: 255, A: 255})
	if got := dev.img.RGBAAt(11, 11); got != beforeClip {
		t.Fatalf("clipped fillRectF outside clip = %v, want %v", got, beforeClip)
	}
	if got := dev.img.RGBAAt(1, 1); got != (color.RGBA{B: 255, A: 255}) {
		t.Fatalf("clipped fillRectF inside clip = %v", got)
	}
	dev.fillRectF(0, 0, 4, 4, color.RGBA{B: 255, A: 0}) // alpha 0: composite skips
	dev.fillRectF(0, 0, 4, 4, color.RGBA{R: 255, A: 128})

	// Direct compositePixel branches.
	dev.compositePixel(15, 15, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	dev.compositePixel(15, 15, color.RGBA{A: 0})
	dev.compositePixel(15, 15, color.RGBA{R: 255, A: 128})
	dev.compositePixel(15, 15, color.RGBA{G: 255, A: 64})
}

// ---------- triangles ----------

func TestRasterPlotTriangle(t *testing.T) {
	nilDev := &RasterDevice{}
	nilDev.plotTriangle(0, 0, 1, 1, 2, 0, color.RGBA{A: 255})

	dev, e := newRasterHarness(10, 10)
	// Triangles partly outside the image exercise bounds checks.
	dev.plotTriangle(-5, -5, 5, -5, -5, 5, color.RGBA{R: 255, A: 255})
	dev.plotTriangle(15, 15, 5, 15, 15, 5, color.RGBA{R: 255, A: 255})
	dev.plotTriangle(2, 2, 8, 2, 5, 8, color.RGBA{B: 255, A: 255})
	if got := dev.img.RGBAAt(5, 4); got.B != 255 {
		t.Fatalf("plotTriangle = %v", got)
	}
	// ROP2 other than COPYPEN.
	e.dc.rop2 = R2_XORPEN
	dev.plotTriangle(2, 2, 8, 2, 5, 8, color.RGBA{R: 255, A: 255})
	if !pointInTriangle(1, 1, 0, 0, 4, 0, 0, 4) {
		t.Fatal("pointInTriangle inside")
	}
	if pointInTriangle(3, 3, 0, 0, 4, 0, 0, 4) {
		t.Fatal("pointInTriangle outside")
	}
}

// ---------- RenderToImage / Decode ----------

func TestRenderToImageBranches(t *testing.T) {
	if _, err := RenderToImage([]byte{1, 2, 3}, 0, 0); err == nil {
		t.Fatal("non-EMF should error")
	}
	// A malformed EMF+ record fails during playback.
	bad := buildEMFPlus(plusRecRaw(0x4001, 0, 8, 0, nil))
	if _, err := RenderToImage(bad, 0, 0); err == nil {
		t.Fatal("malformed EMF+ should fail playback")
	}
	// Normal 2x supersampled path.
	img, err := RenderToImage(buildMinimalEMF(), 200, 200)
	if err != nil {
		t.Fatalf("RenderToImage: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 200 || b.Dy() != 200 {
		t.Fatalf("bounds = %v", b)
	}
	rgb := toRGBA(img)
	if !rasterHasNonWhite(rgb, rgb.Bounds()) {
		t.Fatal("RenderToImage blank")
	}
	// >1M pixels skips supersampling and returns the device image directly.
	big := append([]byte(nil), buildMinimalEMF()...)
	binary.LittleEndian.PutUint32(big[16:], 1025) // bounds right
	binary.LittleEndian.PutUint32(big[20:], 1025) // bounds bottom
	img, err = RenderToImage(big, 0, 0)
	if err != nil {
		t.Fatalf("RenderToImage big: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 1025 || b.Dy() != 1025 {
		t.Fatalf("big bounds = %v", b)
	}
}

func TestIsFlatWhite(t *testing.T) {
	if !isFlatWhite(image.NewRGBA(image.Rect(0, 0, 1, 5))) {
		t.Fatal("1px wide should count as flat white")
	}
	if !isFlatWhite(image.NewRGBA(image.Rect(0, 0, 5, 1))) {
		t.Fatal("1px tall should count as flat white")
	}
	white := image.NewRGBA(image.Rect(0, 0, 4, 4))
	fillRectColor(white, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	if !isFlatWhite(white) {
		t.Fatal("white image should be flat white")
	}
	// Non-origin bounds are sampled relative to Bounds.Min.
	offset := image.NewRGBA(image.Rect(8, 8, 12, 12))
	fillRectColor(offset, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	if !isFlatWhite(offset) {
		t.Fatal("offset white image should be flat white")
	}
	red := image.NewRGBA(image.Rect(0, 0, 4, 4))
	fillRectColor(red, color.RGBA{R: 255, A: 255})
	if isFlatWhite(red) {
		t.Fatal("red image should not be flat white")
	}
}

func centreRectEMF() []byte {
	p := make([]byte, 16)
	binary.LittleEndian.PutUint32(p[0:], 100)
	binary.LittleEndian.PutUint32(p[4:], 100)
	return buildEMF(emfRec(EMR_SETPIXELV, p))
}

func TestDecodeBranches(t *testing.T) {
	if img := Decode([]byte{1, 2, 3}, 0, 0); img != nil {
		t.Fatalf("non-EMF decode = %v", img)
	}
	// Non-white vector output returns from the first render attempt.
	vec := Decode(buildMinimalEMF(), 200, 200)
	if vec == nil || vec.Bounds().Dx() != 200 {
		t.Fatalf("vector decode = %v", vec)
	}
	// Non-EMF path returns nil when the final render also fails.
	if img := Decode([]byte("not an emf"), 0, 0); img != nil {
		t.Fatalf("invalid decode = %v", img)
	}
	// Flat white output without bitmaps exercises the final render fallback:
	// a valid EMF whose only drawing is a white pixel.
	whiteRec := emfRec(EMR_SETPIXELV, func() []byte {
		p := make([]byte, 16)
		binary.LittleEndian.PutUint32(p[0:], 10)
		binary.LittleEndian.PutUint32(p[4:], 10)
		p[8], p[9], p[10] = 255, 255, 255
		return p
	}())
	blank := buildEMF(whiteRec)
	img := Decode(blank, 0, 0)
	if img == nil || !isFlatWhite(toRGBA(img)) {
		t.Fatalf("blank decode = %v", img)
	}
	// A centre pixel that is not white returns directly from the first render.
	centre := Decode(centreRectEMF(), 0, 0)
	if centre == nil || isFlatWhite(toRGBA(centre)) {
		t.Fatalf("centre decode failed, nil=%v", centre == nil)
	}
	// Embedded bitmap is preferred when vector output is flat white.
	bmi := bih(1, 1, 24, biRGB, 0)
	bits := []byte{1, 2, 3, 0}
	recBody := make([]byte, 64)
	offBmi := 64
	recBody = append(recBody, bmi...)
	recBody = append(recBody, bits...)
	binary.LittleEndian.PutUint32(recBody[48:], uint32(offBmi))
	binary.LittleEndian.PutUint32(recBody[52:], uint32(len(bmi)))
	binary.LittleEndian.PutUint32(recBody[56:], uint32(offBmi+len(bmi)))
	binary.LittleEndian.PutUint32(recBody[60:], uint32(len(bits)))
	data := buildEMF(emfRec(EMR_STRETCHDIBITS, recBody))
	bmpImg := Decode(data, 0, 0)
	if bmpImg == nil || bmpImg.Bounds().Dx() != 1 || bmpImg.Bounds().Dy() != 1 {
		t.Fatalf("bitmap decode = %v", bmpImg)
	}
}

func TestArcSegsClamped(t *testing.T) {
	// segs 非法/过大时必须被夹紧，不能产生巨额分配。
	if got := len(ellipseArc(RectL{Left: 0, Top: 0, Right: 10, Bottom: 10}, 0, math.Pi, 0)); got != 2 {
		t.Fatalf("segs=0 points = %d, want 2", got)
	}
	if got := len(ellipseArc(RectL{Left: 0, Top: 0, Right: 10, Bottom: 10}, 0, math.Pi, 1<<40)); got != maxArcSegs+1 {
		t.Fatalf("huge segs points = %d, want %d", got, maxArcSegs+1)
	}
	if got := arcSteps(-1, 1); got != 1 {
		t.Fatalf("arcSteps(-1) = %d, want 1", got)
	}
	if got := arcSteps(1, 0); got != 1 {
		t.Fatalf("arcSteps/perStep=0 = %d, want 1", got)
	}
	if got := arcSteps(1e18, 1); got != maxArcSegs {
		t.Fatalf("arcSteps(huge) = %d, want %d", got, maxArcSegs)
	}
	if got := arcSteps(1, 1); got != 2 {
		t.Fatalf("arcSteps(1,1) = %d, want 2", got)
	}
	// EMR_ANGLEARC 的 sweep 为极大 float32 时也不得 panic。
	body := make([]byte, 20)
	binary.LittleEndian.PutUint32(body[8:], math.Float32bits(0))
	binary.LittleEndian.PutUint32(body[12:], math.Float32bits(3.0e38))
	dev := NewRasterDevice(32, 32)
	e, err := Parse(buildEMF(emfRec(EMR_ANGLEARC, body)), dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
}

func TestClampLoop(t *testing.T) {
	b := image.Rect(10, 10, 20, 20)
	if x0, y0, x1, y1 := clampLoop(-100, -100, -50, -50, b); x0 != 10 || y0 != 10 || x1 != 10 || y1 != 10 {
		t.Fatalf("negative loop = %d,%d,%d,%d", x0, y0, x1, y1)
	}
	if x0, y0, x1, y1 := clampLoop(0, 0, 1000, 1000, b); x0 != 10 || y0 != 10 || x1 != 20 || y1 != 20 {
		t.Fatalf("oversized loop = %d,%d,%d,%d", x0, y0, x1, y1)
	}
	// 极端坐标（远超 int 范围）不得触发越界转换或长循环。
	dev := NewRasterDevice(16, 16)
	e, err := Parse(buildEMF(), dev)
	if err != nil {
		t.Fatal(err)
	}
	dev.beginPlayback(e)
	dev.fillRectBrushROP(-1e30, -1e30, 1e30, 1e30)
	dev.invertRect(RectL{Left: -1 << 30, Top: -1 << 30, Right: 1 << 30, Bottom: 1 << 30})
	dev.plotTriangle(-1e30, -1e30, 1e30, -1e30, 0, 1e30, color.RGBA{A: 255})
}
