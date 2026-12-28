package emf

import (
	"image"
	"image/color"
	"testing"
)

// newPlusRaster creates a RasterDevice backed by a 40x30 RGBA canvas with a
// fresh device context and EMF+ state.
func newPlusRaster(w, h int) *RasterDevice {
	e := &EMF{dc: *newDeviceContext(), plus: newPlusState()}
	d := &RasterDevice{
		emf: e,
		img: image.NewRGBA(image.Rect(0, 0, w, h)),
	}
	fillRectColor(d.img, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	return d
}

func TestPlusAllowAndPlotBranches(t *testing.T) {
	var nilDev RasterDevice
	if nilDev.plusAllow(0, 0, nil) {
		t.Fatal("nil image must not allow")
	}

	d := newPlusRaster(10, 10)
	if d.plusAllow(100, 100, nil) {
		t.Fatal("out of bounds must not allow")
	}
	if !d.plusAllow(5, 5, nil) {
		t.Fatal("plain allow should be true")
	}
	clip := clipShape([][]plusPt{{{0, 0}, {3, 0}, {3, 3}, {0, 3}}}, false)
	if d.plusAllow(5, 5, clip) {
		t.Fatal("outside clip must not allow")
	}
	if !d.plusAllow(1, 1, clip) {
		t.Fatal("inside clip should allow")
	}

	// GDI clip restriction
	d.emf.dc.clip = &regionObj{rects: []RectL{{0, 0, 2, 2}}}
	if d.plusAllow(5, 5, nil) {
		t.Fatal("GDI clip must reject")
	}
	if !d.plusAllow(1, 1, nil) {
		t.Fatal("inside GDI clip should allow")
	}
	d.emf.dc.clip = nil

	// plusPlot branches
	d.plusPlot(1, 1, nil, color.RGBA{A: 0})
	if got := d.img.RGBAAt(1, 1); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("alpha 0 plot changed pixel: %v", got)
	}
	d.plusPlot(50, 50, nil, color.RGBA{R: 1, A: 255})
	d.plusPlot(1, 1, clip, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	if got := d.img.RGBAAt(1, 1); got.R != 255 || got.B != 0 {
		t.Fatalf("plot inside clip = %v", got)
	}
	if got := d.img.RGBAAt(5, 5); got.R != 255 || got.B != 255 {
		t.Fatalf("plot outside clip changed pixel: %v", got)
	}
}

func TestPlusClearRaster(t *testing.T) {
	var nilDev RasterDevice
	nilDev.plusClear(nil, color.RGBA{A: 255})

	d := newPlusRaster(6, 6)
	clip := clipShape([][]plusPt{{{0, 0}, {3, 0}, {3, 3}, {0, 3}}}, false)
	d.plusClear(clip, color.RGBA{R: 0, G: 0, B: 0, A: 255})
	if got := d.img.RGBAAt(1, 1); got != (color.RGBA{0, 0, 0, 255}) {
		t.Fatalf("clear inside clip = %v", got)
	}
	if got := d.img.RGBAAt(5, 5); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("clear outside clip = %v", got)
	}
	// Semi-transparent clear goes through compositePixel.
	d.plusClear(nil, color.RGBA{R: 0, G: 0, B: 0, A: 128})
	if got := d.img.RGBAAt(1, 1); got.R >= 130 {
		t.Fatalf("blended clear = %v", got)
	}
}

func TestPlusFillPolysAndFillColor(t *testing.T) {
	var nilDev RasterDevice
	nilDev.plusFillPolys([][]plusPt{{{0, 0}, {2, 0}, {2, 2}}}, false, &plusBrush{}, nil)

	d := newPlusRaster(20, 20)
	br := &plusBrush{kind: plusBrushSolid, solid: color.RGBA{R: 0, G: 0, B: 255, A: 255}}
	d.plusFillPolys(nil, false, br, nil)
	d.plusFillPolys([][]plusPt{{{0, 0}, {5, 0}, {5, 5}}}, false, nil, nil)
	if got := d.img.RGBAAt(1, 1); got.B != 255 {
		t.Fatalf("early return filled pixel: %v", got)
	}

	d.plusFillPolys([][]plusPt{{{2, 2}, {10, 2}, {10, 10}, {2, 10}}}, false, br, nil)
	if got := d.img.RGBAAt(5, 5); got != (color.RGBA{0, 0, 255, 255}) {
		t.Fatalf("fill pixel = %v", got)
	}

	// plusFillColor early returns
	d.plusFillColor(nil, false, nil, func(x, y float64) color.RGBA { return color.RGBA{A: 255} })
	d.plusFillColor([][]plusPt{{{0, 0}, {1, 1}}}, false, nil, func(x, y float64) color.RGBA { return color.RGBA{A: 255} })
}

func TestPlusFillColorBranches(t *testing.T) {
	d := newPlusRaster(30, 30)
	blue := color.RGBA{R: 0, G: 0, B: 255, A: 255}
	colorAt := func(x, y float64) color.RGBA { return blue }

	// evenOdd two triangles in one polygon (bow-tie / nested squares)
	sq := [][]plusPt{{{2, 2}, {20, 2}, {20, 20}, {2, 20}}}
	d.plusFillColor(sq, true, nil, colorAt)
	if got := d.img.RGBAAt(5, 5); got.B != 255 {
		t.Fatalf("evenOdd fill pixel = %v", got)
	}

	// winding rule
	d2 := newPlusRaster(30, 30)
	d2.plusFillColor(sq, false, nil, colorAt)
	if got := d2.img.RGBAAt(5, 5); got.B != 255 {
		t.Fatalf("winding fill pixel = %v", got)
	}

	// Horizontal edges and degenerate polygon skipped
	d3 := newPlusRaster(10, 10)
	d3.plusFillColor([][]plusPt{{{0, 0}, {5, 0}, {5, 0}}}, false, nil, colorAt)

	// Clip bounds tighten scan range
	d4 := newPlusRaster(30, 30)
	clip := clipShape([][]plusPt{{{0, 0}, {5, 0}, {5, 5}, {0, 5}}}, false)
	d4.plusFillColor(sq, false, clip, colorAt)
	if got := d4.img.RGBAAt(5, 5); got.B == 255 && got.R == 0 {
		t.Fatalf("clip should limit fill: %v", got)
	}
	if got := d4.img.RGBAAt(2, 2); got.B != 255 {
		t.Fatalf("inside clip pixel = %v", got)
	}

	// Alpha-zero color callback stops before composite.
	d5 := newPlusRaster(20, 20)
	d5.plusFillColor(sq, false, nil, func(x, y float64) color.RGBA { return color.RGBA{} })
	if got := d5.img.RGBAAt(5, 5); got.R != 255 || got.G != 255 || got.B != 255 {
		t.Fatalf("alpha zero color filled pixel: %v", got)
	}

	// Winding with a hole (two polygons opposite orientation)
	d6 := newPlusRaster(30, 30)
	outer := []plusPt{{2, 2}, {20, 2}, {20, 20}, {2, 20}}
	inner := []plusPt{{5, 5}, {5, 15}, {15, 15}, {15, 5}}
	d6.plusFillColor([][]plusPt{outer, inner}, false, nil, colorAt)
	if got := d6.img.RGBAAt(10, 10); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("hole should remain unfilled: %v", got)
	}
	if got := d6.img.RGBAAt(3, 3); got.B != 255 || got.R != 0 {
		t.Fatalf("outer area should be filled: %v", got)
	}
}

func TestPlusStrokeCurvesRaster(t *testing.T) {
	var nilDev RasterDevice
	nilDev.plusStrokeCurves([]plusCurve{{start: plusPt{0, 0}, end: plusPt{5, 5}}}, &plusPen{}, nil, plusIdent())

	d := newPlusRaster(40, 40)
	pen := &plusPen{
		width: 0,
		unit:  plusUnitPixel,
		brush: plusBrush{kind: plusBrushSolid, solid: color.RGBA{R: 255, G: 0, B: 0, A: 255}},
	}
	segs := []plusCurve{
		{start: plusPt{5, 5}, end: plusPt{30, 5}},
		{start: plusPt{30, 5}, c1: plusPt{30, 10}, c2: plusPt{20, 20}, end: plusPt{5, 25}, isCurve: true},
	}
	d.plusStrokeCurves(segs, nil, nil, plusIdent())
	d.plusStrokeCurves(nil, pen, clipInfinite(), plusIdent())
	if got := d.img.RGBAAt(15, 5); got.R != 255 {
		t.Fatalf("early return drew stroke: %v", got)
	}

	d.plusStrokeCurves(segs, pen, nil, plusIdent())
	if got := d.img.RGBAAt(8, 4); got.R != 255 || got.G != 0 {
		t.Fatalf("stroke pixel = %v", got)
	}

	// Zero-length segment only => early return after flattening.
	dZero := newPlusRaster(10, 10)
	dZero.plusStrokeCurves([]plusCurve{{start: plusPt{2, 2}, end: plusPt{2, 2}}}, pen, nil, plusIdent())
	if got := dZero.img.RGBAAt(2, 2); got.R == 255 && got.G == 0 {
		t.Fatalf("zero-length segment drew: %v", got)
	}

	// Wide pen exercises round-cap polygons.
	dWide := newPlusRaster(30, 30)
	widePen := &plusPen{
		width: 4,
		unit:  plusUnitPixel,
		brush: plusBrush{kind: plusBrushSolid, solid: color.RGBA{R: 0, G: 255, B: 0, A: 255}},
	}
	dWide.plusStrokeCurves([]plusCurve{{start: plusPt{5, 15}, end: plusPt{25, 15}}}, widePen, nil, plusIdent())
	if got := dWide.img.RGBAAt(15, 15); got.G != 255 {
		t.Fatalf("wide stroke pixel = %v", got)
	}

	if got := plusCirclePoly(0, 0, 1); len(got) != 12 {
		t.Fatalf("circle poly points = %d", len(got))
	}
}

func TestPlusDrawImageRaster(t *testing.T) {
	var nilDev RasterDevice
	nilDev.plusDrawImage(image.NewRGBA(image.Rect(0, 0, 2, 2)), [4]plusPt{}, plusRectF{}, nil, nil)

	d := newPlusRaster(40, 40)
	red := image.NewRGBA(image.Rect(0, 0, 4, 4))
	fillRectColor(red, color.RGBA{R: 255, G: 0, B: 0, A: 255})

	d.plusDrawImage(nil, [4]plusPt{{0, 0}, {10, 0}, {10, 10}, {0, 10}}, plusRectF{}, nil, nil)
	d.plusDrawImage(red, [4]plusPt{{0, 0}, {0, 0}, {0, 0}, {0, 0}}, plusRectF{}, nil, nil)
	d.plusDrawImage(image.NewRGBA(image.Rect(0, 0, 0, 0)), [4]plusPt{{0, 0}, {10, 0}, {10, 10}, {0, 10}}, plusRectF{}, nil, nil)
	if got := d.img.RGBAAt(5, 5); got.R != 255 || got.G != 255 {
		t.Fatalf("early return drew image: %v", got)
	}

	// Standard mapping with explicit src rect.
	dst := [4]plusPt{{2, 2}, {10, 2}, {10, 10}, {2, 10}}
	d.plusDrawImage(red, dst, plusRectF{X: 0, Y: 0, W: 4, H: 4}, nil, nil)
	if got := d.img.RGBAAt(5, 5); got.R != 255 || got.G != 0 {
		t.Fatalf("image pixel = %v", got)
	}

	// Zero src size defaults to image size.
	d2 := newPlusRaster(40, 40)
	d2.plusDrawImage(red, dst, plusRectF{}, nil, nil)
	if got := d2.img.RGBAAt(5, 5); got.R != 255 {
		t.Fatalf("default src size pixel = %v", got)
	}

	// Upscale -> 2x2 supersampling (aa=2).
	d3 := newPlusRaster(40, 40)
	big := [4]plusPt{{0, 0}, {20, 0}, {20, 20}, {0, 20}}
	d3.plusDrawImage(red, big, plusRectF{W: 2, H: 2}, nil, nil)
	if got := d3.img.RGBAAt(10, 10); got.R != 255 {
		t.Fatalf("supersampled pixel = %v", got)
	}

	// Clamp wrap mode with src rect outside image.
	d4 := newPlusRaster(20, 20)
	attrs := &plusImageAttrs{wrapMode: 4, clampColor: color.RGBA{R: 0, G: 255, B: 0, A: 255}}
	d4.plusDrawImage(red, [4]plusPt{{2, 2}, {6, 2}, {6, 6}, {2, 6}}, plusRectF{X: -2, Y: -2, W: 4, H: 4}, attrs, nil)

	// Wrap mode repeat.
	d5 := newPlusRaster(20, 20)
	attrsRepeat := &plusImageAttrs{wrapMode: 0}
	d5.plusDrawImage(red, [4]plusPt{{2, 2}, {6, 2}, {6, 6}, {2, 6}}, plusRectF{X: -2, Y: -2, W: 4, H: 4}, attrsRepeat, nil)

	// Clip restricts drawing area.
	d6 := newPlusRaster(20, 20)
	clip := clipShape([][]plusPt{{{0, 0}, {4, 0}, {4, 4}, {0, 4}}}, false)
	d6.plusDrawImage(red, [4]plusPt{{2, 2}, {12, 2}, {12, 12}, {2, 12}}, plusRectF{}, nil, clip)
	if got := d6.img.RGBAAt(3, 3); got.R != 255 {
		t.Fatalf("inside clip image pixel = %v", got)
	}
	if got := d6.img.RGBAAt(8, 8); got.R != 255 || got.G != 255 {
		t.Fatalf("outside clip image changed: %v", got)
	}

	// Alpha zero image renders nothing.
	d7 := newPlusRaster(20, 20)
	clearImg := image.NewRGBA(image.Rect(0, 0, 2, 2))
	d7.plusDrawImage(clearImg, [4]plusPt{{0, 0}, {10, 0}, {10, 10}, {0, 10}}, plusRectF{}, nil, nil)
	if got := d7.img.RGBAAt(5, 5); got.R != 255 || got.G != 255 {
		t.Fatalf("transparent image altered pixel: %v", got)
	}
}

func TestPlusSampleImageAt(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	src.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	src.SetRGBA(1, 0, color.RGBA{G: 255, A: 255})
	src.SetRGBA(0, 1, color.RGBA{B: 255, A: 255})
	src.SetRGBA(1, 1, color.RGBA{R: 255, G: 255, A: 255})
	sb := src.Bounds()
	srcRect := plusRectF{X: 0, Y: 0, W: 2, H: 2}

	// Normal (repeat) wrap, u=v=0.25 -> fx=-0.25 -> wraps.
	c := plusSampleImageAt(src, sb, srcRect, plusPt{}, plusPt{2, 0}, plusPt{0, 2}, 0.25, 0.25, 0, color.RGBA{A: 255})
	if c.A != 255 {
		t.Fatalf("sample alpha = %v", c)
	}

	// Clamp wrap with out-of-range samples returns clampCol.
	clampCol := color.RGBA{R: 1, G: 2, B: 3, A: 4}
	c2 := plusSampleImageAt(src, sb, plusRectF{X: -4, Y: -4, W: 2, H: 2}, plusPt{}, plusPt{2, 0}, plusPt{0, 2}, 0.1, 0.1, 4, clampCol)
	if c2 != clampCol {
		t.Fatalf("clamp sample = %v", c2)
	}

	// Clamp wrap with in-range samples.
	c3 := plusSampleImageAt(src, sb, srcRect, plusPt{}, plusPt{2, 0}, plusPt{0, 2}, 0.5, 0.5, 4, clampCol)
	if c3.A != 255 {
		t.Fatalf("clamp in-range sample = %v", c3)
	}
}

func TestPlusDrawStringRaster(t *testing.T) {
	var nilDev RasterDevice
	nilDev.plusDrawString("A", nil, nil, plusRectF{}, nil, nil)

	d := newPlusRaster(80, 60)
	br := &plusBrush{kind: plusBrushSolid, solid: color.RGBA{R: 255, A: 255}}
	d.plusDrawString("", nil, br, plusRectF{W: 50, H: 20}, nil, nil)

	layout := plusRectF{X: 2, Y: 2, W: 60, H: 30}
	d.plusDrawString("A", nil, br, layout, nil, nil)
	found := false
	for _, p := range d.img.Pix {
		if p == 0 {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected text pixels to be drawn")
	}

	// Empty lines skipped and formatting applied.
	d2 := newPlusRaster(80, 80)
	fmtSpec := &plusStringFormat{leading: 2, align: 1, lineAlign: 1}
	d2.plusDrawString("A\n\nB", &plusFont{emSize: 10, unit: plusUnitPixel}, br, layout, fmtSpec, clipInfinite())

	// Clip rejects all glyph cells.
	d3 := newPlusRaster(80, 60)
	emptyClip := &plusClip{op: clipOpEmpty}
	d3.plusDrawString("A", nil, br, layout, nil, emptyClip)
	for _, p := range d3.img.Pix {
		if p == 0 {
			t.Fatal("clipped string must not draw")
		}
	}
}

func TestPlusWrapText(t *testing.T) {
	if got := plusWrapText("a\r\nb\rc", 12, 0, nil); len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Fatalf("newline split = %v", got)
	}
	noWrap := &plusStringFormat{flags: 0x1000}
	if got := plusWrapText("hello world", 12, 10, noWrap); len(got) != 1 {
		t.Fatalf("noWrap = %v", got)
	}
	if got := plusWrapText("hello", 12, -1, nil); len(got) != 1 {
		t.Fatalf("negative width = %v", got)
	}
	if got := plusWrapText("hello", 12, 2e8, nil); len(got) != 1 {
		t.Fatalf("huge width = %v", got)
	}
	if got := plusWrapText("", 12, 10, nil); len(got) != 1 || got[0] != "" {
		t.Fatalf("empty para = %v", got)
	}
	// Wrapping: force narrow width so words split.
	words := plusWrapText("aaa bbb ccc", 12, 30, nil)
	if len(words) < 2 {
		t.Fatalf("expected wrapping, got %v", words)
	}
	// Single word exceeding width still emitted.
	single := plusWrapText("abcdefghij", 12, 10, nil)
	if len(single) != 1 || single[0] != "abcdefghij" {
		t.Fatalf("single long word = %v", single)
	}
	// Whitespace-only paragraph narrower than its raw width yields an empty line.
	if got := plusWrapText("   ", 12, 10, nil); len(got) != 1 || got[0] != "" {
		t.Fatalf("whitespace wrap = %v", got)
	}
	// Words merge while the combined width fits.
	merged := plusWrapText("aa bb cc", 12, 40, nil)
	if len(merged) != 2 || merged[0] != "aa bb" || merged[1] != "cc" {
		t.Fatalf("merged wrap = %v", merged)
	}
}

func TestPlusRasterCoverageEdges(t *testing.T) {
	blue := color.RGBA{R: 0, G: 0, B: 255, A: 255}
	colorAt := func(x, y float64) color.RGBA { return blue }

	// Polygon extending beyond the image clamps scanline spans.
	d := newPlusRaster(20, 20)
	d.plusFillColor([][]plusPt{{{-10, 5}, {30, 5}, {30, 15}, {-10, 15}}}, false, nil, colorAt)
	if got := d.img.RGBAAt(10, 10); got.B != 255 {
		t.Fatalf("clamped fill pixel = %v", got)
	}

	// Non-rectangular clip rejects pixels inside the tightened scan range.
	d2 := newPlusRaster(20, 20)
	tri := clipShape([][]plusPt{{{0, 0}, {10, 0}, {0, 10}}}, false)
	d2.plusFillColor([][]plusPt{{{0, 0}, {10, 0}, {10, 10}, {0, 10}}}, false, tri, colorAt)
	if got := d2.img.RGBAAt(1, 1); got.B != 255 {
		t.Fatalf("inside triangle clip = %v", got)
	}
	if got := d2.img.RGBAAt(9, 9); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("outside triangle clip = %v", got)
	}

	// Sub-pixel pen width is promoted to 1.
	d3 := newPlusRaster(20, 20)
	thin := &plusPen{
		width: 0.5,
		unit:  plusUnitPixel,
		brush: plusBrush{kind: plusBrushSolid, solid: color.RGBA{R: 255, A: 255}},
	}
	d3.plusStrokeCurves([]plusCurve{{start: plusPt{2, 10}, end: plusPt{18, 10}}}, thin, nil, plusIdent())
	if got := d3.img.RGBAAt(10, 9); got.R != 255 || got.G != 0 {
		t.Fatalf("thin stroke pixel = %v", got)
	}

	// Image draw skipped where the shape clip excludes a pixel.
	red := image.NewRGBA(image.Rect(0, 0, 4, 4))
	fillRectColor(red, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	d4 := newPlusRaster(20, 20)
	d4.plusDrawImage(red, [4]plusPt{{0, 0}, {10, 0}, {10, 10}, {0, 10}}, plusRectF{}, nil, tri)
	if got := d4.img.RGBAAt(9, 9); got.R != 255 || got.G != 255 {
		t.Fatalf("clipped image pixel = %v", got)
	}

	// Sheared destination maps bbox corners outside the unit square.
	d5 := newPlusRaster(30, 30)
	shear := [4]plusPt{{2, 2}, {10, 6}, {14, 14}, {6, 10}}
	d5.plusDrawImage(red, shear, plusRectF{W: 4, H: 4}, nil, nil)
	if got := d5.img.RGBAAt(6, 6); got.R != 255 || got.G != 0 {
		t.Fatalf("shear interior pixel = %v", got)
	}
	if got := d5.img.RGBAAt(12, 3); got.R != 255 || got.G != 255 {
		t.Fatalf("shear corner pixel = %v", got)
	}

	// Clamp wrap clamps samples above the maximum bounds.
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	fillRectColor(src, color.RGBA{R: 255, A: 255})
	clampCol := color.RGBA{R: 1, G: 2, B: 3, A: 4}
	if got := plusSampleImageAt(src, src.Bounds(), plusRectF{X: 2, Y: 2, W: 2, H: 2}, plusPt{}, plusPt{2, 0}, plusPt{0, 2}, 0.9, 0.9, 4, clampCol); got != clampCol {
		t.Fatalf("clamp above max = %v", got)
	}
}
