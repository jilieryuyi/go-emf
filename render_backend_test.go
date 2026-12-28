package emf

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
)

func newBackendProbe() (*RenderBackend, *renderProbe) {
	p := &renderProbe{}
	b := &RenderBackend{dev: p, pageW: 100, pageH: 80}
	b.emf = &EMF{dc: *newDeviceContext(), plus: newPlusState()}
	return b, p
}

func setBackendPen(b *RenderBackend, style uint32, width float64, c ColorRef) {
	b.emf.dc.pen = &penObj{width: width, color: c, style: style}
}

func setBackendBrush(b *RenderBackend, style uint32, c ColorRef) {
	b.emf.dc.brush = &brushObj{brush: LogBrush{Style: style, Color: c}}
}

func TestRenderBackendOptionsAndSize(t *testing.T) {
	p := &renderProbe{}
	b := NewRenderBackend(p, WithRenderMaxWidth(320), WithRenderMaxHeight(240))
	if !b.skipBeginEnd || b.own || b.maxW != 320 || b.maxH != 240 {
		t.Fatalf("NewRenderBackend state invalid: %+v", b)
	}
	if b.dev != RenderDevice(p) {
		t.Fatal("device not stored")
	}
	if b.Bytes() != nil {
		t.Fatal("initial result must be nil")
	}

	sb := NewSVGBackend(WithRenderMaxWidth(100))
	if !sb.own || sb.maxW != 100 || sb.maxH != 720 {
		t.Fatalf("NewSVGBackend overrides invalid: %+v", sb)
	}
	sb2 := NewSVGBackend(WithRenderMaxHeight(50))
	if sb2.maxW != 720 || sb2.maxH != 50 {
		t.Fatalf("NewSVGBackend height override invalid: %+v", sb2)
	}

	b.setMaxSize(0, -5)
	if b.maxW != 320 || b.maxH != 240 {
		t.Fatalf("non-positive setMaxSize must be ignored: %v %v", b.maxW, b.maxH)
	}
	b.setMaxSize(640, 480)
	if b.maxW != 640 || b.maxH != 480 {
		t.Fatalf("setMaxSize failed: %v %v", b.maxW, b.maxH)
	}
}

func TestRenderBackendBeginEndPlayback(t *testing.T) {
	p := &renderProbe{}
	b := &RenderBackend{dev: p}
	e := &EMF{header: EmrHeader{Bounds: RectL{Left: 10, Top: 20, Right: 210, Bottom: 220}}}
	b.beginPlayback(e)
	if b.pageW != 200 || b.pageH != 200 {
		t.Fatalf("page = %v x %v", b.pageW, b.pageH)
	}
	if len(p.concats) != 2 {
		t.Fatalf("expected 2 concats, got %v", p.concats)
	}
	if p.concats[0] != [6]float64{1, 0, 0, -1, 0, 200} {
		t.Fatalf("flip concat = %v", p.concats[0])
	}
	if p.concats[1] != [6]float64{1, 0, 0, 1, -10, -20} {
		t.Fatalf("offset concat = %v", p.concats[1])
	}
	if len(p.beginPages) != 0 {
		t.Fatal("non-owning backend must not call BeginPage")
	}
	b.endPlayback()
	if len(b.Bytes()) != 0 || p.endPages != 0 {
		t.Fatal("non-owning backend must not finish page")
	}

	// Zero-size bounds fall back to the output page size for bw/bh.
	p2 := &renderProbe{}
	b2 := &RenderBackend{dev: p2, maxW: 100, maxH: 50}
	e2 := &EMF{header: EmrHeader{Bounds: RectL{}}}
	e2.dc = *newDeviceContext()
	b2.beginPlayback(e2)
	if b2.pageW != 1 || b2.pageH != 1 {
		t.Fatalf("zero output must clamp to 1: %v %v", b2.pageW, b2.pageH)
	}
	if p2.concats[0] != [6]float64{1, 0, 0, -1, 0, 1} {
		t.Fatalf("fallback concat = %v", p2.concats[0])
	}

	// Owning backend creates its own SVGDevice and page.
	b4 := &RenderBackend{own: true}
	b4.beginPlayback(&EMF{header: EmrHeader{Bounds: RectL{Left: 0, Top: 0, Right: 40, Bottom: 30}}})
	if b4.dev == nil {
		t.Fatal("owning backend should create SVGDevice")
	}
	sd, ok := b4.dev.(*SVGDevice)
	if !ok {
		t.Fatalf("owning backend device type = %T", b4.dev)
	}
	if sd.width != 40 || sd.height != 30 {
		t.Fatalf("BeginPage size = %v x %v", sd.width, sd.height)
	}
	if sd.scale != 1 {
		t.Fatalf("dpi scale = %v", sd.scale)
	}
	b4.endPlayback()
	if !strings.Contains(string(b4.Bytes()), "<svg") {
		t.Fatalf("owning backend bytes = %q", b4.Bytes())
	}

	// Tiny page width relative to large bounds clamps dpi to 72.
	b6 := &RenderBackend{own: true, maxW: 1}
	b6.beginPlayback(&EMF{header: EmrHeader{Bounds: RectL{Right: 400, Bottom: 400}}})
	if sd6, ok := b6.dev.(*SVGDevice); !ok || sd6.scale != 1 {
		t.Fatalf("dpi clamp failed: %T %+v", b6.dev, b6.dev)
	}

	// Nil device short-circuits both hooks.
	b5 := &RenderBackend{}
	b5.beginPlayback(&EMF{header: EmrHeader{Bounds: RectL{Right: 10, Bottom: 10}}})
	b5.endPlayback()
	if b5.Bytes() != nil {
		t.Fatal("nil device backend must not produce bytes")
	}
}

func TestRenderBackendApplyPen(t *testing.T) {
	b, p := newBackendProbe()
	b.emf.dc.pen = nil
	if b.applyPen() {
		t.Fatal("nil pen must not apply")
	}
	b.emf.dc.pen = &penObj{style: PS_NULL, width: 1}
	if b.applyPen() {
		t.Fatal("PS_NULL pen must not apply")
	}

	// Round cap, round join, miter limit, solid dash.
	setBackendPen(b, PS_SOLID|PS_ENDCAP_ROUND|PS_JOIN_ROUND, 2, ColorRef{255, 0, 0, 0})
	if !b.applyPen() {
		t.Fatal("applyPen returned false")
	}
	if p.strokeRGBs[0] != [3]float64{1, 0, 0} {
		t.Fatalf("stroke rgb = %v", p.strokeRGBs[0])
	}
	if p.lineWidths[0] != 2 || p.lineCaps[0] != 1 || p.lineJoins[0] != 1 {
		t.Fatalf("cap/join/width = %v %v %v", p.lineCaps, p.lineJoins, p.lineWidths)
	}
	if len(p.miterLimits) != 1 || p.miterLimits[0] != 10 {
		t.Fatalf("miter limits = %v", p.miterLimits)
	}
	if len(p.dashes) != 1 || len(p.dashes[0]) != 0 {
		t.Fatalf("solid dash = %v", p.dashes)
	}

	cases := []struct {
		style    uint32
		dashLen  int
		wantDash []float64
	}{
		{PS_DASH, 2, []float64{20, 20}},
		{PS_DOT, 2, []float64{2, 4}},
		{PS_DASHDOT, 4, []float64{20, 4, 2, 4}},
		{PS_DASHDOTDOT, 6, []float64{20, 4, 2, 4, 2, 4}},
	}
	for _, tc := range cases {
		p.dashes = nil
		setBackendPen(b, tc.style|PS_ENDCAP_SQUARE|PS_JOIN_BEVEL, 2, ColorRef{1, 2, 3, 0})
		b.applyPen()
		if len(p.dashes) != 1 || len(p.dashes[0]) != tc.dashLen {
			t.Fatalf("style %d dash = %v", tc.style, p.dashes)
		}
		for i, want := range tc.wantDash {
			if p.dashes[0][i] != want {
				t.Fatalf("style %d dash[%d] = %v want %v", tc.style, i, p.dashes[0][i], want)
			}
		}
		if p.lineCaps[len(p.lineCaps)-1] != 2 || p.lineJoins[len(p.lineJoins)-1] != 2 {
			t.Fatalf("square/bevel mapping = %v %v", p.lineCaps, p.lineJoins)
		}
	}

	// PS_ENDCAP_FLAT and PS_JOIN_MITER hit the default branches; miterLimit=0 is skipped.
	p.lineCaps, p.lineJoins, p.miterLimits = nil, nil, nil
	b.emf.dc.miterLimit = 0
	setBackendPen(b, PS_SOLID|PS_ENDCAP_FLAT|PS_JOIN_MITER, 0.5, ColorRef{0, 0, 0, 0})
	b.applyPen()
	if p.lineCaps[0] != 0 || p.lineJoins[0] != 0 {
		t.Fatalf("flat/miter default mapping = %v %v", p.lineCaps, p.lineJoins)
	}
	if len(p.miterLimits) != 0 {
		t.Fatalf("zero miterLimit should not emit SetMiterLimit: %v", p.miterLimits)
	}
}

func TestRenderBackendApplyBrushAndEvenOdd(t *testing.T) {
	b, p := newBackendProbe()
	b.emf.dc.brush = nil
	if b.applyBrush() {
		t.Fatal("nil brush must not apply")
	}
	setBackendBrush(b, BS_NULL, ColorRef{})
	if b.applyBrush() {
		t.Fatal("BS_NULL brush must not apply")
	}
	b.emf.dc.brush = &brushObj{pattern: image.NewRGBA(image.Rect(0, 0, 2, 2))}
	if !b.applyBrush() {
		t.Fatal("pattern brush must apply")
	}
	p.fillRGBs = nil
	setBackendBrush(b, BS_SOLID, ColorRef{255, 128, 0, 0})
	if !b.applyBrush() {
		t.Fatal("solid brush must apply")
	}
	if p.fillRGBs[0] != [3]float64{1, 128.0 / 255, 0} {
		t.Fatalf("fillRGBs = %v", p.fillRGBs)
	}
	b.emf.dc.polyFillMode = ALTERNATE
	if !b.evenOdd() {
		t.Fatal("ALTERNATE must be even-odd")
	}
	b.emf.dc.polyFillMode = WINDING
	if b.evenOdd() {
		t.Fatal("WINDING must not be even-odd")
	}
}

func TestRenderBackendPolygonsAndPolylines(t *testing.T) {
	b, p := newBackendProbe()
	setBackendBrush(b, BS_SOLID, ColorRef{10, 20, 30, 0})
	setBackendPen(b, PS_SOLID, 3, ColorRef{0, 255, 0, 0})

	(&RenderBackend{emf: b.emf}).fillPolygon([]PointL{{0, 0}, {1, 0}, {1, 1}})
	b.fillPolygon([]PointL{{0, 0}, {1, 0}})
	setBackendBrush(b, BS_NULL, ColorRef{})
	b.fillPolygon([]PointL{{0, 0}, {1, 0}, {1, 1}})
	setBackendBrush(b, BS_SOLID, ColorRef{10, 20, 30, 0})

	(&RenderBackend{emf: b.emf}).strokePolyline([]PointL{{0, 0}, {1, 1}})
	b.strokePolyline([]PointL{{0, 0}})
	setBackendPen(b, PS_NULL, 1, ColorRef{})
	b.strokePolyline([]PointL{{0, 0}, {5, 5}})
	setBackendPen(b, PS_SOLID, 3, ColorRef{0, 255, 0, 0})

	(&RenderBackend{emf: b.emf}).strokeBezier([]PointL{{0, 0}, {1, 1}, {2, 2}, {3, 3}})
	b.strokeBezier([]PointL{{0, 0}, {1, 1}, {2, 2}})
	setBackendPen(b, PS_NULL, 1, ColorRef{})
	b.strokeBezier([]PointL{{0, 0}, {1, 1}, {2, 2}, {3, 3}})
	setBackendPen(b, PS_SOLID, 3, ColorRef{0, 255, 0, 0})

	p.pathOps, p.fills, p.strokes = nil, nil, 0
	b.fillPolygon([]PointL{{0, 0}, {10, 0}, {10, 10}})
	if len(p.fills) != 1 || p.fills[0] != true {
		t.Fatalf("fills = %v", p.fills)
	}
	if len(p.pathOps) != 4 || p.pathOps[0] != "M 0,0" || p.pathOps[3] != "Z" {
		t.Fatalf("polygon path = %v", p.pathOps)
	}
	b.emf.dc.polyFillMode = WINDING
	b.fillPolygon([]PointL{{0, 0}, {10, 0}, {10, 10}})
	if p.fills[1] != false {
		t.Fatalf("winding fill evenOdd = %v", p.fills[1])
	}

	p.pathOps, p.strokes = nil, 0
	b.strokePolyline([]PointL{{0, 0}, {10, 0}, {20, 5}})
	if p.strokes != 1 || len(p.pathOps) != 3 || p.pathOps[2] != "L 20,5" {
		t.Fatalf("polyline = strokes %d ops %v", p.strokes, p.pathOps)
	}

	p.pathOps, p.strokes = nil, 0
	pts := make([]PointL, 0, 7)
	for i := 0; i < 7; i++ {
		pts = append(pts, PointL{X: int32(i), Y: int32(i * 2)})
	}
	b.strokeBezier(pts)
	if p.strokes != 1 || len(p.pathOps) != 3 {
		t.Fatalf("bezier = strokes %d ops %v", p.strokes, p.pathOps)
	}
	if !strings.HasPrefix(p.pathOps[1], "C ") || !strings.HasPrefix(p.pathOps[2], "C ") {
		t.Fatalf("bezier ops = %v", p.pathOps)
	}
}

func TestRenderBackendRects(t *testing.T) {
	b, p := newBackendProbe()
	setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})
	setBackendPen(b, PS_SOLID, 1, ColorRef{0, 0, 255, 0})
	r := RectL{Left: 50, Top: 30, Right: 10, Bottom: 5}

	inv := &RenderBackend{emf: b.emf}
	inv.fillRect(r)
	inv.fillRectSolid(r, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	inv.invertRect(r)
	inv.xorRect(r, color.RGBA{R: 4, G: 5, B: 6, A: 255})
	inv.strokeRect(r)

	setBackendBrush(b, BS_NULL, ColorRef{})
	b.fillRect(r)
	setBackendPen(b, PS_NULL, 1, ColorRef{})
	b.strokeRect(r)
	setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})
	setBackendPen(b, PS_SOLID, 1, ColorRef{0, 0, 255, 0})

	p.rects, p.fills, p.strokes, p.fillRGBs = nil, nil, 0, nil
	b.fillRect(r)
	if len(p.rects) != 1 || p.rects[0] != [4]float64{10, 5, 40, 25} {
		t.Fatalf("fillRect rects = %v", p.rects)
	}
	if len(p.fills) != 1 || p.fills[0] != false {
		t.Fatalf("fillRect fills = %v", p.fills)
	}

	p.rects, p.fillRGBs = nil, nil
	b.fillRectSolid(r, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	if len(p.rects) != 1 || p.fillRGBs[len(p.fillRGBs)-1] != [3]float64{10.0 / 255, 20.0 / 255, 30.0 / 255} {
		t.Fatalf("fillRectSolid rects=%v fillRGB=%v", p.rects, p.fillRGBs)
	}

	p.rects, p.fillRGBs = nil, nil
	b.invertRect(r)
	if len(p.rects) != 1 || p.fillRGBs[0] != [3]float64{0, 0, 0} {
		t.Fatalf("invertRect rects=%v fillRGB=%v", p.rects, p.fillRGBs)
	}

	p.rects, p.fillRGBs = nil, nil
	b.xorRect(r, color.RGBA{R: 7, G: 8, B: 9, A: 255})
	if len(p.rects) != 1 || len(p.fillRGBs) != 1 || p.fillRGBs[0] != [3]float64{7.0 / 255, 8.0 / 255, 9.0 / 255} {
		t.Fatalf("xorRect rects=%v fillRGB=%v", p.rects, p.fillRGBs)
	}

	p.rects, p.strokes = nil, 0
	b.strokeRect(r)
	if len(p.rects) != 1 || p.strokes != 1 {
		t.Fatalf("strokeRect rects=%v strokes=%v", p.rects, p.strokes)
	}
}

func TestRenderBackendEllipseRoundRect(t *testing.T) {
	b, p := newBackendProbe()
	setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})
	setBackendPen(b, PS_SOLID, 1, ColorRef{0, 0, 255, 0})

	inv := &RenderBackend{emf: b.emf}
	inv.fillEllipse(RectL{Left: 0, Top: 0, Right: 10, Bottom: 10})
	inv.strokeEllipse(RectL{Left: 0, Top: 0, Right: 10, Bottom: 10})
	inv.fillRoundRect(RectL{Left: 0, Top: 0, Right: 10, Bottom: 10}, SizeL{CX: 4, CY: 4})
	inv.strokeRoundRect(RectL{Left: 0, Top: 0, Right: 10, Bottom: 10}, SizeL{CX: 4, CY: 4})

	setBackendBrush(b, BS_NULL, ColorRef{})
	b.fillEllipse(RectL{Left: 0, Top: 0, Right: 10, Bottom: 10})
	b.fillRoundRect(RectL{Left: 0, Top: 0, Right: 10, Bottom: 10}, SizeL{CX: 4, CY: 4})
	setBackendPen(b, PS_NULL, 1, ColorRef{})
	b.strokeEllipse(RectL{Left: 0, Top: 0, Right: 10, Bottom: 10})
	b.strokeRoundRect(RectL{Left: 0, Top: 0, Right: 10, Bottom: 10}, SizeL{CX: 4, CY: 4})
	setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})
	setBackendPen(b, PS_SOLID, 1, ColorRef{0, 0, 255, 0})

	if b.ellipsePath(RectL{Left: 0, Top: 0, Right: 0, Bottom: 10}) {
		t.Fatal("zero width ellipse must be rejected")
	}
	if b.ellipsePath(RectL{Left: 0, Top: 0, Right: 10, Bottom: 0}) {
		t.Fatal("zero height ellipse must be rejected")
	}
	p.pathOps, p.fills, p.strokes = nil, nil, 0
	b.fillEllipse(RectL{Left: 0, Top: 0, Right: 0, Bottom: 10})
	b.strokeEllipse(RectL{Left: 0, Top: 0, Right: 0, Bottom: 10})
	if len(p.pathOps) != 0 || len(p.fills) != 0 || p.strokes != 0 {
		t.Fatal("degenerate ellipse must not emit path ops")
	}

	p.pathOps, p.fills, p.strokes = nil, nil, 0
	b.fillEllipse(RectL{Left: 0, Top: 0, Right: 20, Bottom: 10})
	if len(p.pathOps) != 6 || p.pathOps[0] != "M 20,5" || p.pathOps[5] != "Z" {
		t.Fatalf("ellipse path = %v", p.pathOps)
	}
	if len(p.fills) != 1 || p.fills[0] != false {
		t.Fatalf("ellipse fills = %v", p.fills)
	}

	p.pathOps, p.strokes = nil, 0
	b.strokeEllipse(RectL{Left: 0, Top: 0, Right: 20, Bottom: 10})
	if len(p.pathOps) != 6 || p.strokes != 1 {
		t.Fatalf("strokeEllipse ops=%v strokes=%d", p.pathOps, p.strokes)
	}

	p.pathOps, p.fills, p.strokes = nil, nil, 0
	b.fillRoundRect(RectL{Left: 0, Top: 0, Right: 20, Bottom: 10}, SizeL{CX: 100, CY: 100})
	if len(p.pathOps) != 10 || p.pathOps[0] != "M 10,0" {
		t.Fatalf("round rect path = %v", p.pathOps)
	}
	if len(p.fills) != 1 {
		t.Fatalf("round rect fills = %v", p.fills)
	}

	p.pathOps, p.strokes = nil, 0
	b.strokeRoundRect(RectL{Left: 0, Top: 0, Right: 40, Bottom: 40}, SizeL{CX: 8, CY: 8})
	if len(p.pathOps) != 10 || p.pathOps[0] != "M 4,0" || p.strokes != 1 {
		t.Fatalf("strokeRoundRect ops=%v strokes=%d", p.pathOps, p.strokes)
	}
}

func TestRenderBackendDrawArc(t *testing.T) {
	b, p := newBackendProbe()
	r := RectL{Left: 0, Top: 0, Right: 100, Bottom: 100}
	start := PointL{X: 100, Y: 50}
	end := PointL{X: 50, Y: 100}

	(&RenderBackend{emf: b.emf}).drawArc(r, start, end, arcPie)

	setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})
	setBackendPen(b, PS_SOLID, 1, ColorRef{0, 0, 255, 0})

	for _, kind := range []int{arcPie, arcChord} {
		p.pathOps, p.fills, p.fillStrokes, p.strokes = nil, nil, nil, 0
		b.drawArc(r, start, end, kind)
		if len(p.fills) != 0 || len(p.fillStrokes) == 0 || p.strokes != 0 {
			t.Fatalf("kind %d fill+stroke = fills %v fillStrokes %v strokes %d", kind, p.fills, p.fillStrokes, p.strokes)
		}
		if kind == arcPie && len(p.pathOps) < 2 {
			t.Fatalf("pie path too short: %v", p.pathOps)
		}

		setBackendPen(b, PS_NULL, 1, ColorRef{})
		p.fills, p.fillStrokes, p.strokes = nil, nil, 0
		b.drawArc(r, start, end, kind)
		if len(p.fills) != 1 || len(p.fillStrokes) != 0 {
			t.Fatalf("kind %d fill only = fills %v fillStrokes %v", kind, p.fills, p.fillStrokes)
		}

		setBackendBrush(b, BS_NULL, ColorRef{})
		setBackendPen(b, PS_SOLID, 1, ColorRef{0, 0, 255, 0})
		p.fills, p.fillStrokes, p.strokes = nil, nil, 0
		b.drawArc(r, start, end, kind)
		if len(p.fills) != 0 || p.strokes != 1 {
			t.Fatalf("kind %d stroke only = fills %v strokes %d", kind, p.fills, p.strokes)
		}

		setBackendBrush(b, BS_NULL, ColorRef{})
		setBackendPen(b, PS_NULL, 1, ColorRef{})
		p.pathOps, p.fills, p.fillStrokes, p.strokes = nil, nil, nil, 0
		b.drawArc(r, start, end, kind)
		if len(p.pathOps) == 0 || p.pathOps[len(p.pathOps)-1] != "end" {
			t.Fatalf("kind %d neither = ops %v", kind, p.pathOps)
		}

		setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})
		setBackendPen(b, PS_SOLID, 1, ColorRef{0, 0, 255, 0})
	}

	// Plain arc only strokes when a pen is available.
	p.pathOps, p.strokes = nil, 0
	b.drawArc(r, start, end, 0)
	if p.strokes != 1 || p.pathOps[len(p.pathOps)-1] == "end" {
		t.Fatalf("open arc with pen = strokes %d ops %v", p.strokes, p.pathOps)
	}
	setBackendPen(b, PS_NULL, 1, ColorRef{})
	p.pathOps, p.strokes = nil, 0
	b.drawArc(r, start, end, 0)
	if p.strokes != 0 || p.pathOps[len(p.pathOps)-1] != "end" {
		t.Fatalf("open arc without pen = strokes %d ops %v", p.strokes, p.pathOps)
	}
}

func TestRenderBackendPaths(t *testing.T) {
	b, p := newBackendProbe()
	setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})
	setBackendPen(b, PS_SOLID, 2, ColorRef{0, 0, 255, 0})

	inv := &RenderBackend{emf: b.emf}
	inv.fillPath(&b.emf.dc)
	inv.strokePath(&b.emf.dc)
	setBackendBrush(b, BS_NULL, ColorRef{})
	b.fillPath(&b.emf.dc)
	setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})
	setBackendPen(b, PS_NULL, 1, ColorRef{})
	b.strokePath(&b.emf.dc)
	setBackendPen(b, PS_SOLID, 2, ColorRef{0, 0, 255, 0})

	dc := newDeviceContext()
	dc.path.pts = []pathPoint{
		{P: PointL{X: 1, Y: 1}, Close: true},
		{P: PointL{X: 2, Y: 2}, Move: true},
		{P: PointL{X: 3, Y: 3}},
		{P: PointL{X: 4, Y: 4}, C1: PointL{X: 5, Y: 5}, C2: PointL{X: 6, Y: 6}, Curve: true},
		{Close: true},
		{P: PointL{X: 7, Y: 7}},
		{P: PointL{X: 8, Y: 8}},
	}
	p.pathOps, p.fills, p.strokes = nil, nil, 0
	b.fillPath(dc)
	want := []string{
		"M 2,2", "L 3,3", "C 5,5 6,6 4,4", "Z", "M 7,7", "L 8,8",
	}
	if len(p.pathOps) != len(want) {
		t.Fatalf("emitPath ops = %v", p.pathOps)
	}
	for i, w := range want {
		if p.pathOps[i] != w {
			t.Fatalf("emitPath[%d] = %q want %q", i, p.pathOps[i], w)
		}
	}
	if len(p.fills) != 1 || p.fills[0] != true {
		t.Fatalf("fillPath fills = %v", p.fills)
	}

	p.pathOps, p.strokes = nil, 0
	b.strokePath(dc)
	if p.strokes != 1 || len(p.pathOps) != len(want) {
		t.Fatalf("strokePath strokes=%d ops=%v", p.strokes, p.pathOps)
	}
}

func TestRenderBackendDrawDIB(t *testing.T) {
	b, p := newBackendProbe()
	src := image.NewRGBA(image.Rect(0, 0, 20, 10))

	(&RenderBackend{emf: b.emf}).drawDIB(PointL{X: 1, Y: 1}, SizeL{CX: 5, CY: 5}, src)
	b.drawDIB(PointL{X: 1, Y: 1}, SizeL{CX: 5, CY: 5}, nil)

	b.drawDIB(PointL{X: 10, Y: 20}, SizeL{}, src)
	if len(p.images) != 1 {
		t.Fatalf("images = %v", p.images)
	}
	if p.imageArgs[0] != [6]float64{20, 0, 0, 10, 10, 20} {
		t.Fatalf("auto-size args = %v", p.imageArgs[0])
	}

	b.drawDIB(PointL{X: 30, Y: 40}, SizeL{CX: 8, CY: 4}, src)
	if p.imageArgs[1] != [6]float64{8, 0, 0, 4, 30, 40} {
		t.Fatalf("explicit size args = %v", p.imageArgs[1])
	}

	// Negative viewport extents flip the destination rect through min/abs.
	b.emf.dc.viewExt = SizeL{CX: -1, CY: -1}
	b.drawDIB(PointL{X: 10, Y: 20}, SizeL{CX: 8, CY: 4}, src)
	if p.imageArgs[2] != [6]float64{8, 0, 0, 4, -18, -24} {
		t.Fatalf("flipped args = %v", p.imageArgs[2])
	}
}

func TestRenderBackendDrawText(t *testing.T) {
	b, p := newBackendProbe()

	(&RenderBackend{emf: b.emf}).drawText(1, 2, "hi", &b.emf.dc)
	b.drawText(1, 2, "", &b.emf.dc)

	dc := &b.emf.dc
	dc.textColor = ColorRef{255, 0, 0, 0}
	b.drawText(10, 20, "default", dc)
	if len(p.texts) != 1 || p.textFonts[0] != "Microsoft YaHei" || p.textBold[0] || p.textItalic[0] {
		t.Fatalf("default font = %q bold=%v italic=%v", p.textFonts[0], p.textBold[0], p.textItalic[0])
	}
	if p.textArgs[0] != [3]float64{10, 30, 12} {
		t.Fatalf("default text args = %v", p.textArgs[0])
	}

	dc.font = &fontObj{height: -28, weight: 700, italic: 1, face: "Arial"}
	dc.textAlign = TA_BASELINE
	b.drawText(30, 40, "baseline", dc)
	if p.textFonts[1] != "Arial" || !p.textBold[1] || !p.textItalic[1] {
		t.Fatalf("custom font = %q bold=%v italic=%v", p.textFonts[1], p.textBold[1], p.textItalic[1])
	}
	if p.textArgs[1] != [3]float64{30, 40, 28} {
		t.Fatalf("baseline text args = %v", p.textArgs[1])
	}

	dc.textAlign = TA_BOTTOM
	b.drawText(50, 60, "bottom", dc)
	ascent, descent := textAscentDescent(28)
	if ascent != 22 || descent != 6 {
		t.Fatalf("ascent/descent = %v %v", ascent, descent)
	}
	if p.textArgs[2] != [3]float64{50, 60 - descent, 28} {
		t.Fatalf("bottom text args = %v", p.textArgs[2])
	}

	dc.font = &fontObj{height: 0, weight: 400, italic: 0}
	dc.textAlign = 0
	b.drawText(70, 80, "zero", dc)
	if p.textFonts[3] != "Microsoft YaHei" || p.textArgs[3][2] != 12 {
		t.Fatalf("zero-height font = %q size=%v", p.textFonts[3], p.textArgs[3][2])
	}
	if p.textArgs[3] != [3]float64{70, 90, 12} {
		t.Fatalf("zero-height text args = %v", p.textArgs[3])
	}
}

func TestRenderBackendDrawPixel(t *testing.T) {
	b, p := newBackendProbe()
	(&RenderBackend{emf: b.emf}).drawPixel(1, 2, ColorRef{255, 0, 0, 0})
	b.drawPixel(3, 4, ColorRef{Red: 255, Green: 128, Blue: 64})
	if len(p.rects) != 1 || p.rects[0] != [4]float64{3, 4, 1, 1} {
		t.Fatalf("pixel rect = %v", p.rects)
	}
	fill := p.fillRGBs[len(p.fillRGBs)-1]
	if math.Abs(fill[0]-1) > 1e-9 || math.Abs(fill[1]-128.0/255) > 1e-9 || math.Abs(fill[2]-64.0/255) > 1e-9 {
		t.Fatalf("pixel rgb = %v", fill)
	}
	if len(p.fills) != 1 || p.fills[0] != false {
		t.Fatalf("pixel fills = %v", p.fills)
	}
}

func TestRenderToSVGErrorsAndPlayOnDevice(t *testing.T) {
	if _, err := RenderToSVG([]byte("not-an-emf"), 100, 100); err != ErrNotEMF {
		t.Fatalf("parse error = %v", err)
	}

	bad := buildEMF(commentRec(bCat(bU32(emfPlusCommentID), plusRecRaw(EmfPlusRecordTypeHeader, 0, 8, 0, nil))))
	if _, err := RenderToSVG(bad, 100, 100); err == nil {
		t.Fatal("expected playback error for malformed EMF+ record")
	}

	svg, err := RenderToSVG(buildMinimalEMF(), 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svg), "<svg") {
		t.Fatalf("svg = %q", svg)
	}

	if err := PlayOnDevice([]byte("nope"), &renderProbe{}, 0, 0); err != ErrNotEMF {
		t.Fatalf("PlayOnDevice parse error = %v", err)
	}

	p := &renderProbe{}
	if err := PlayOnDevice(buildMinimalEMF(), p, 100, 100); err != nil {
		t.Fatal(err)
	}
	if len(p.rects) == 0 || p.strokes == 0 || len(p.fills) == 0 {
		t.Fatalf("PlayOnDevice did not draw: rects=%v strokes=%d fills=%v", p.rects, p.strokes, p.fills)
	}
}
