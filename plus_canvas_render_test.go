package emf

import (
	"image"
	"image/color"
	"strconv"
	"testing"
)

// renderProbe embeds SVGDevice and records the vector calls made by RenderBackend.
type renderProbe struct {
	SVGDevice
	fillRGBs        [][3]float64
	fillOpacities   []float64
	strokeRGBs      [][3]float64
	strokeOpacities []float64
	lineWidths      []float64
	dashes          [][]float64
	dashPhases      []float64
	rects           [][4]float64
	clips           []bool
	fills           []bool
	strips          int
	strokes         int
	pathOps         []string
	images          []image.Image
	imageArgs       [][6]float64
	texts           []string
	textFonts       []string
	textBold        []bool
	textItalic      []bool
	pushes          int
	pops            int

	lineCaps    []int
	lineJoins   []int
	miterLimits []float64
	fillStrokes []bool
	beginPages  [][3]float64
	endPages    int
	concats     [][6]float64
	textArgs    [][3]float64
}

func (p *renderProbe) Push() { p.pushes++ }
func (p *renderProbe) Pop()  { p.pops++ }

func (p *renderProbe) SetFillRGB(r, g, b float64) {
	p.fillRGBs = append(p.fillRGBs, [3]float64{r, g, b})
}

func (p *renderProbe) SetFillOpacity(a float64) {
	p.fillOpacities = append(p.fillOpacities, a)
}

func (p *renderProbe) SetStrokeRGB(r, g, b float64) {
	p.strokeRGBs = append(p.strokeRGBs, [3]float64{r, g, b})
}

func (p *renderProbe) SetStrokeOpacity(a float64) {
	p.strokeOpacities = append(p.strokeOpacities, a)
}

func (p *renderProbe) SetLineWidth(w float64) {
	p.lineWidths = append(p.lineWidths, w)
}

func (p *renderProbe) SetDash(d []float64, phase float64) {
	p.dashes = append(p.dashes, append([]float64(nil), d...))
	p.dashPhases = append(p.dashPhases, phase)
}

func (p *renderProbe) Rect(x, y, w, h float64) {
	p.rects = append(p.rects, [4]float64{x, y, w, h})
}

func (p *renderProbe) Clip(evenOdd bool) {
	p.clips = append(p.clips, evenOdd)
}

func (p *renderProbe) Fill(evenOdd bool) {
	p.fills = append(p.fills, evenOdd)
}

func (p *renderProbe) Stroke() { p.strokes++ }

func (p *renderProbe) EndPath() { p.pathOps = append(p.pathOps, "end") }

func (p *renderProbe) MoveTo(x, y float64) {
	p.pathOps = append(p.pathOps, "M "+itoaF(x)+","+itoaF(y))
}

func (p *renderProbe) LineTo(x, y float64) {
	p.pathOps = append(p.pathOps, "L "+itoaF(x)+","+itoaF(y))
}

func (p *renderProbe) CurveTo(x1, y1, x2, y2, x3, y3 float64) {
	p.pathOps = append(p.pathOps, "C "+itoaF(x1)+","+itoaF(y1)+" "+itoaF(x2)+","+itoaF(y2)+" "+itoaF(x3)+","+itoaF(y3))
}

func (p *renderProbe) ClosePath() {
	p.pathOps = append(p.pathOps, "Z")
}

func (p *renderProbe) DrawImage(img image.Image, a, b, c, d, e, f float64) {
	p.images = append(p.images, img)
	p.imageArgs = append(p.imageArgs, [6]float64{a, b, c, d, e, f})
}

func (p *renderProbe) DrawTextStyled(s string, fh float64, _ color.RGBA, fontName string, bold, italic bool, _, _, _, _, x, y float64) {
	p.texts = append(p.texts, s)
	p.textFonts = append(p.textFonts, fontName)
	p.textBold = append(p.textBold, bold)
	p.textItalic = append(p.textItalic, italic)
	p.textArgs = append(p.textArgs, [3]float64{x, y, fh})
}

func (p *renderProbe) SetLineCap(style int) { p.lineCaps = append(p.lineCaps, style) }

func (p *renderProbe) SetLineJoin(style int) { p.lineJoins = append(p.lineJoins, style) }

func (p *renderProbe) SetMiterLimit(m float64) { p.miterLimits = append(p.miterLimits, m) }

func (p *renderProbe) FillStroke(evenOdd bool) {
	p.fillStrokes = append(p.fillStrokes, evenOdd)
}

func (p *renderProbe) BeginPage(w, h, dpi float64) {
	p.beginPages = append(p.beginPages, [3]float64{w, h, dpi})
}

func (p *renderProbe) EndPage() { p.endPages++ }

func (p *renderProbe) Concat(a, b, c, d, e, f float64) {
	p.concats = append(p.concats, [6]float64{a, b, c, d, e, f})
}

func itoaF(v float64) string {
	return strconv.FormatFloat(v, 'g', 6, 64)
}

func newPlusRenderProbe() (*RenderBackend, *renderProbe) {
	p := &renderProbe{}
	b := &RenderBackend{dev: p, pageW: 100, pageH: 80}
	b.emf = &EMF{dc: *newDeviceContext(), plus: newPlusState()}
	return b, p
}

func TestPlusRenderSetColorAndPushClip(t *testing.T) {
	b, p := newPlusRenderProbe()
	b.plusSetColor(color.RGBA{R: 255, G: 128, B: 0, A: 255})
	if len(p.fillRGBs) != 1 || p.fillRGBs[0][0] != 1 || p.fillOpacities[0] != 1 {
		t.Fatalf("plusSetColor recorded %v %v", p.fillRGBs, p.fillOpacities)
	}

	nilDev := &RenderBackend{}
	if nilDev.plusPushClip(nil) {
		t.Fatal("nil device should not push")
	}
	if !b.plusPushClip(nil) {
		t.Fatal("plusPushClip should succeed")
	}
	if p.pushes != 1 {
		t.Fatalf("pushes = %d", p.pushes)
	}
}

func TestPlusApplyClipBranches(t *testing.T) {
	b, p := newPlusRenderProbe()

	b.plusApplyClip(p, nil)
	if len(p.clips) != 0 {
		t.Fatal("nil clip must not emit clip")
	}

	b.plusApplyClip(p, clipInfinite())
	if len(p.clips) != 0 {
		t.Fatal("infinite clip must not emit clip")
	}

	b.plusApplyClip(p, &plusClip{op: clipOpEmpty})
	if len(p.clips) != 1 || len(p.rects) != 1 || p.rects[0] != [4]float64{0, 0, 0, 0} {
		t.Fatalf("empty clip recorded rects=%v clips=%v", p.rects, p.clips)
	}

	sq := [][]plusPt{{{0, 0}, {10, 0}, {10, 10}, {0, 10}}}
	shape := clipShape(sq, false)
	b.plusApplyClip(p, shape)
	if len(p.clips) != 2 || p.clips[1] {
		t.Fatalf("shape clip clips=%v", p.clips)
	}

	other := clipShape([][]plusPt{{{5, 5}, {20, 5}, {20, 20}, {5, 20}}}, true)
	inter := &plusClip{op: clipOpIntersect, a: shape, b: other}
	b.plusApplyClip(p, inter)
	if len(p.clips) != 4 {
		t.Fatalf("intersect should emit twice, clips=%v", p.clips)
	}

	// default branch with bounds available
	union := &plusClip{op: clipOpUnion, a: shape, b: other}
	beforeRects := len(p.rects)
	b.plusApplyClip(p, union)
	if len(p.rects) != beforeRects+1 {
		t.Fatalf("union should emit bbox rect, rects=%v", p.rects)
	}

	// default branch without bounds (both infinite -> false)
	excl := &plusClip{op: clipOpExclude, a: clipInfinite(), b: clipInfinite()}
	beforeRects = len(p.rects)
	b.plusApplyClip(p, excl)
	if len(p.rects) != beforeRects {
		t.Fatal("unbounded clip should not emit rect")
	}
}

func TestPlusEmitClipShapeBranches(t *testing.T) {
	b, p := newPlusRenderProbe()

	b.plusEmitClipShape(&plusClip{op: clipOpShape})
	if len(p.clips) != 0 || len(p.pathOps) != 0 {
		t.Fatal("empty polys must not emit clip")
	}

	c := &plusClip{
		op:      clipOpShape,
		evenOdd: true,
		polys: [][]plusPt{
			{{0, 0}, {1, 1}},
			{{0, 0}, {5, 0}, {5, 5}},
			{{2, 2}, {6, 2}, {6, 6}, {2, 6}},
		},
	}
	b.plusEmitClipShape(c)
	if len(p.clips) != 1 || !p.clips[0] {
		t.Fatalf("clips = %v", p.clips)
	}
	if len(p.pathOps) == 0 || p.pathOps[len(p.pathOps)-1] != "Z" {
		t.Fatalf("path ops = %v", p.pathOps)
	}
}

func TestPlusClearBranches(t *testing.T) {
	nilDev := &RenderBackend{}
	nilDev.plusClear(nil, color.RGBA{A: 255})

	b, p := newPlusRenderProbe()
	b.plusClear(nil, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	if len(p.fills) != 1 || len(p.rects) != 1 || p.rects[0] != [4]float64{0, 0, 100, 80} {
		t.Fatalf("clear nil clip rects=%v fills=%v", p.rects, p.fills)
	}
	if p.pushes != 1 || p.pops != 1 {
		t.Fatalf("push/pop = %d/%d", p.pushes, p.pops)
	}

	b.plusClear(clipInfinite(), color.RGBA{R: 255, A: 128})
	if len(p.fills) != 2 {
		t.Fatalf("clear infinite clip fills=%v", p.fills)
	}
	if len(p.rects) != 2 {
		t.Fatalf("infinite clip adds only page rect: %v", p.rects)
	}

	shape := clipShape([][]plusPt{{{10, 10}, {50, 10}, {50, 40}, {10, 40}}}, false)
	b.plusClear(shape, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	if len(p.rects) != 4 || p.rects[2] != [4]float64{10, 10, 40, 30} {
		t.Fatalf("clear shape rects=%v", p.rects)
	}

	unbounded := &plusClip{op: clipOpUnion, a: clipInfinite(), b: clipInfinite()}
	b.plusClear(unbounded, color.RGBA{A: 255})
	if len(p.rects) != 5 {
		t.Fatalf("unbounded clip must not add rect: %v", p.rects)
	}
	if len(p.fills) != 4 || len(p.fillOpacities) == 0 {
		t.Fatalf("fills=%v opacities=%v", p.fills, p.fillOpacities)
	}
}

func TestPlusFillPolysBranches(t *testing.T) {
	nilDev := &RenderBackend{}
	nilDev.plusFillPolys([][]plusPt{{{0, 0}, {1, 0}, {1, 1}}}, false, &plusBrush{}, nil)

	b, p := newPlusRenderProbe()
	b.plusFillPolys([][]plusPt{{{0, 0}, {1, 0}, {1, 1}}}, false, nil, nil)
	if len(p.fills) != 0 {
		t.Fatal("nil brush must not fill")
	}
	b.plusFillPolys(nil, false, &plusBrush{}, nil)
	if len(p.fills) != 0 {
		t.Fatal("empty polys must not fill")
	}

	// All polygons degenerate: no Fill emitted, but clip push/pop still happens.
	b.plusFillPolys([][]plusPt{{{0, 0}, {1, 1}}}, false, &plusBrush{kind: plusBrushSolid, solid: color.RGBA{R: 255, A: 255}}, nil)
	if len(p.fills) != 0 {
		t.Fatalf("degenerate polys must not fill: %v", p.fills)
	}
	if p.pushes != 1 || p.pops != 1 {
		t.Fatalf("push/pop = %d/%d", p.pushes, p.pops)
	}

	polys := [][]plusPt{
		{{0, 0}, {10, 0}, {10, 10}},
		{{1, 1}, {2, 2}},
	}
	b.plusFillPolys(polys, true, &plusBrush{kind: plusBrushSolid, solid: color.RGBA{R: 255, G: 0, B: 0, A: 255}}, clipShape(polys, false))
	if len(p.fills) != 1 || !p.fills[0] {
		t.Fatalf("fills = %v", p.fills)
	}
	if p.pushes != 2 || p.pops != 2 {
		t.Fatalf("push/pop = %d/%d", p.pushes, p.pops)
	}
}

func TestPlusStrokeCurvesBranches(t *testing.T) {
	nilDev := &RenderBackend{}
	nilDev.plusStrokeCurves([]plusCurve{{start: plusPt{0, 0}, end: plusPt{1, 1}}}, &plusPen{}, nil, plusIdent())

	b, p := newPlusRenderProbe()
	segs := []plusCurve{{start: plusPt{0, 0}, end: plusPt{1, 1}}}
	b.plusStrokeCurves(segs, nil, nil, plusIdent())
	b.plusStrokeCurves(nil, &plusPen{}, nil, plusIdent())
	if p.strokes != 0 {
		t.Fatal("early returns must not stroke")
	}

	pen := &plusPen{
		width:      0.2,
		unit:       plusUnitPixel,
		dash:       []float64{2, 3},
		dashOffset: 1.5,
		brush:      plusBrush{kind: plusBrushSolid, solid: color.RGBA{R: 0, G: 0, B: 255, A: 128}},
	}
	mixed := []plusCurve{
		{start: plusPt{0, 0}, end: plusPt{10, 0}},
		{start: plusPt{10, 0}, c1: plusPt{12, 0}, c2: plusPt{14, 5}, end: plusPt{16, 10}, isCurve: true},
	}
	b.plusStrokeCurves(mixed, pen, nil, plusIdent())
	if p.strokes != 1 {
		t.Fatalf("strokes = %d", p.strokes)
	}
	if len(p.lineWidths) != 1 || p.lineWidths[0] != 1 {
		t.Fatalf("width clamp = %v", p.lineWidths)
	}
	if len(p.dashes) != 1 || len(p.dashes[0]) != 2 || p.dashPhases[0] != 1.5 {
		t.Fatalf("dash = %v phase=%v", p.dashes, p.dashPhases)
	}
	if len(p.strokeOpacities) != 1 || p.strokeOpacities[0] != float64(128)/255 {
		t.Fatalf("stroke opacity = %v", p.strokeOpacities)
	}
	foundCurve := false
	for _, op := range p.pathOps {
		if len(op) > 2 && op[0] == 'C' {
			foundCurve = true
		}
	}
	if !foundCurve {
		t.Fatalf("expected curve op, got %v", p.pathOps)
	}

	// No dash: SetDash(nil, 0)
	pen2 := &plusPen{width: 3, unit: plusUnitPixel}
	b.plusStrokeCurves(segs, pen2, clipInfinite(), plusIdent())
	if len(p.dashes) != 2 || len(p.dashes[1]) != 0 || p.dashPhases[1] != 0 {
		t.Fatalf("expected nil dash, got %v", p.dashes)
	}
	last := p.lineWidths[len(p.lineWidths)-1]
	if last < 3 {
		t.Fatalf("expected width >= 3, got %v", last)
	}
}

func TestPlusDrawImageBranches(t *testing.T) {
	nilDev := &RenderBackend{}
	nilDev.plusDrawImage(image.NewRGBA(image.Rect(0, 0, 2, 2)), [4]plusPt{{0, 0}, {1, 0}, {1, 1}, {0, 1}}, plusRectF{}, nil, nil)

	b, p := newPlusRenderProbe()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	b.plusDrawImage(nil, [4]plusPt{{0, 0}, {1, 0}, {1, 1}, {0, 1}}, plusRectF{}, nil, nil)
	b.plusDrawImage(img, [4]plusPt{{0, 0}, {0, 0}, {0, 0}, {0, 0}}, plusRectF{}, nil, nil)
	if len(p.images) != 0 {
		t.Fatal("early returns must not draw")
	}

	dst := [4]plusPt{{10, 20}, {20, 20}, {20, 30}, {10, 30}}
	b.plusDrawImage(img, dst, plusRectF{X: 1, Y: 1, W: 2, H: 2}, nil, nil)
	if len(p.images) != 1 {
		t.Fatalf("images = %v", p.images)
	}
	if p.imageArgs[0] != [6]float64{10, 0, 0, 10, 10, 20} {
		t.Fatalf("image args = %v", p.imageArgs[0])
	}
	if p.pushes != 1 || p.pops != 1 {
		t.Fatalf("push/pop = %d/%d", p.pushes, p.pops)
	}
}

func TestPlusCropImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	if got := plusCropImage(img, plusRectF{X: 0, Y: 0, W: 0, H: 0}); got != img {
		t.Fatal("zero-size crop must return original")
	}
	if got := plusCropImage(img, plusRectF{X: 0, Y: 0, W: 4, H: 0}); got != img {
		t.Fatal("zero-height crop must return original")
	}
	if got := plusCropImage(img, plusRectF{X: 0, Y: 0, W: 4, H: 4}); got != img {
		t.Fatal("full crop must return original")
	}
	if got := plusCropImage(img, plusRectF{X: -1, Y: -1, W: 10, H: 10}); got != img {
		t.Fatal("oversized crop must return original")
	}
	if got := plusCropImage(img, plusRectF{X: 100, Y: 100, W: 2, H: 2}); got != img {
		t.Fatal("out-of-range crop must return original")
	}
	cropped := plusCropImage(img, plusRectF{X: 1, Y: 1, W: 2, H: 2})
	cb := cropped.Bounds()
	if cb.Dx() != 2 || cb.Dy() != 2 {
		t.Fatalf("cropped bounds = %v", cb)
	}
	if cropped == image.Image(img) {
		t.Fatal("cropped image should be a copy")
	}
}

func TestPlusDrawStringBranches(t *testing.T) {
	nilDev := &RenderBackend{}
	nilDev.plusDrawString("A", nil, nil, plusRectF{}, nil, nil)

	b, p := newPlusRenderProbe()
	b.plusDrawString("", nil, nil, plusRectF{}, nil, nil)
	if len(p.texts) != 0 {
		t.Fatal("empty text must not draw")
	}

	br := &plusBrush{kind: plusBrushSolid, solid: color.RGBA{R: 255, A: 255}}
	layout := plusRectF{X: 1, Y: 2, W: 100, H: 50}
	b.plusDrawString("A\nB", nil, br, layout, nil, nil)
	if len(p.texts) != 2 {
		t.Fatalf("texts = %v", p.texts)
	}

	// empty line skipped
	p.texts = nil
	b.plusDrawString("A\n\nB", nil, br, layout, nil, nil)
	if len(p.texts) != 2 {
		t.Fatalf("empty line not skipped: %v", p.texts)
	}

	font := &plusFont{emSize: 12, unit: plusUnitPixel, style: 3, family: "Mono"}
	fmt2 := &plusStringFormat{leading: 4}
	p.texts = nil
	b.plusDrawString("A", font, br, layout, fmt2, clipInfinite())
	if len(p.texts) != 1 {
		t.Fatalf("styled text missing: %v", p.texts)
	}
	if p.pushes != 3 || p.pops != 3 {
		t.Fatalf("push/pop = %d/%d", p.pushes, p.pops)
	}

	// font with empty family falls back to default
	p.texts = nil
	b.plusDrawString("Z", &plusFont{emSize: 10, unit: plusUnitPixel}, br, layout, nil, nil)
	if len(p.texts) != 1 {
		t.Fatalf("default family text missing: %v", p.texts)
	}
}
