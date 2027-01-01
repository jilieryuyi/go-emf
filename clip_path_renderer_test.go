package emf

import (
	"image"
	"reflect"
	"strings"
	"testing"
)

func cprRectPathDC() *deviceContext {
	dc := newDeviceContext()
	dc.path.pts = []pathPoint{
		{P: PointL{X: 10, Y: 10}, Move: true},
		{P: PointL{X: 40, Y: 10}},
		{P: PointL{X: 40, Y: 40}},
		{Close: true},
	}
	return dc
}

var cprRectPathOps = []string{"M 10,10", "L 40,10", "L 40,40", "Z"}

func cprNeedOps(t *testing.T, label string, got []string) {
	t.Helper()
	if !reflect.DeepEqual(got, cprRectPathOps) {
		t.Fatalf("%s: path ops = %v, want %v", label, got, cprRectPathOps)
	}
}

func TestClipPathRendererBackendFillStroke(t *testing.T) {
	b, p := newBackendProbe()
	setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})
	setBackendPen(b, PS_SOLID|PS_ENDCAP_SQUARE|PS_JOIN_BEVEL, 4, ColorRef{0, 255, 0, 0})

	// Default ALTERNATE, not widened: even-odd fill.
	dc := cprRectPathDC()
	b.emf.dc.polyFillMode = ALTERNATE
	b.fillPath(dc)
	if !reflect.DeepEqual(p.fills, []bool{true}) {
		t.Fatalf("ALTERNATE fill evenOdd = %v, want [true]", p.fills)
	}
	if len(p.fillRGBs) != 1 || p.fillRGBs[0] != [3]float64{1, 0, 0} {
		t.Fatalf("fillRGBs = %v, want red", p.fillRGBs)
	}
	cprNeedOps(t, "ALTERNATE fill", p.pathOps)
	if p.strokes != 0 {
		t.Fatalf("fillPath stroked %d times", p.strokes)
	}

	// WINDING switches the fill rule to nonzero.
	b.emf.dc.polyFillMode = WINDING
	p.pathOps, p.fills, p.fillRGBs = nil, nil, nil
	b.fillPath(dc)
	if !reflect.DeepEqual(p.fills, []bool{false}) {
		t.Fatalf("WINDING fill evenOdd = %v, want [false]", p.fills)
	}
	cprNeedOps(t, "WINDING fill", p.pathOps)

	// widened is read from the passed dc; evenOdd still comes from b.emf.dc.
	b.emf.dc.polyFillMode = ALTERNATE
	wideDC := cprRectPathDC()
	wideDC.path.widened = true
	p.pathOps, p.fills = nil, nil
	b.fillPath(wideDC)
	if !reflect.DeepEqual(p.fills, []bool{false}) {
		t.Fatalf("widened fill evenOdd = %v, want [false] (nonzero)", p.fills)
	}
	cprNeedOps(t, "widened fill", p.pathOps)
	if wideDC.path.widened != true {
		t.Fatal("fillPath must not clear the widened marker")
	}
	// The receiver's own empty, non-widened path still emits Fill with even-odd.
	p.pathOps, p.fills = nil, nil
	b.fillPath(&b.emf.dc)
	if len(p.pathOps) != 0 || !reflect.DeepEqual(p.fills, []bool{true}) {
		t.Fatalf("empty path fill = ops %v fills %v, want no ops and even-odd Fill", p.pathOps, p.fills)
	}

	// strokePath applies the pen and emits the same points without filling.
	p.pathOps, p.strokes, p.strokeRGBs = nil, 0, nil
	p.lineWidths, p.lineCaps, p.lineJoins, p.miterLimits, p.dashes = nil, nil, nil, nil, nil
	b.strokePath(dc)
	if p.strokes != 1 || len(p.fills) != 1 {
		t.Fatalf("strokePath strokes=%d fills=%v, want one stroke and no new fill", p.strokes, p.fills)
	}
	cprNeedOps(t, "strokePath", p.pathOps)
	if len(p.strokeRGBs) != 1 || p.strokeRGBs[0] != [3]float64{0, 1, 0} {
		t.Fatalf("strokeRGBs = %v, want green", p.strokeRGBs)
	}
	if len(p.lineWidths) != 1 || p.lineWidths[0] != 4 {
		t.Fatalf("lineWidths = %v, want [4]", p.lineWidths)
	}
	if len(p.lineCaps) != 1 || p.lineCaps[0] != 2 || len(p.lineJoins) != 1 || p.lineJoins[0] != 2 {
		t.Fatalf("caps=%v joins=%v, want square/bevel (2)", p.lineCaps, p.lineJoins)
	}
	if len(p.miterLimits) != 1 || p.miterLimits[0] != 10 {
		t.Fatalf("miterLimits = %v, want [10]", p.miterLimits)
	}
	if len(p.dashes) != 1 || len(p.dashes[0]) != 0 {
		t.Fatalf("dashes = %v, want one solid dash", p.dashes)
	}

	// NULL / HOLLOW / nil brushes and NULL / nil pens short-circuit.
	setBackendBrush(b, BS_NULL, ColorRef{255, 0, 0, 0})
	p.fills, p.strokes, p.fillRGBs, p.strokeRGBs, p.pathOps = nil, 0, nil, nil, nil
	b.fillPath(dc)
	if len(p.fills) != 0 || len(p.fillRGBs) != 0 || len(p.pathOps) != 0 {
		t.Fatalf("BS_NULL brush painted: fills=%v fillRGBs=%v ops=%v", p.fills, p.fillRGBs, p.pathOps)
	}
	setBackendBrush(b, BS_HOLLOW, ColorRef{255, 0, 0, 0})
	b.fillPath(dc)
	if len(p.fills) != 0 || len(p.pathOps) != 0 {
		t.Fatalf("BS_HOLLOW brush painted: fills=%v ops=%v", p.fills, p.pathOps)
	}
	b.emf.dc.brush = nil
	b.fillPath(dc)
	if len(p.fills) != 0 {
		t.Fatalf("nil brush painted: %v", p.fills)
	}
	setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})

	setBackendPen(b, uint32(PS_NULL), 4, ColorRef{0, 255, 0, 0})
	b.strokePath(dc)
	if p.strokes != 0 || len(p.strokeRGBs) != 0 || len(p.pathOps) != 0 {
		t.Fatalf("PS_NULL pen stroked: strokes=%d strokeRGBs=%v ops=%v", p.strokes, p.strokeRGBs, p.pathOps)
	}
	b.emf.dc.pen = nil
	b.strokePath(dc)
	if p.strokes != 0 || len(p.pathOps) != 0 {
		t.Fatalf("nil pen stroked: strokes=%d ops=%v", p.strokes, p.pathOps)
	}

	// A backend without a device records nothing.
	(&RenderBackend{emf: b.emf}).fillPath(dc)
	(&RenderBackend{emf: b.emf}).strokePath(dc)
	if len(p.fills) != 0 || p.strokes != 0 {
		t.Fatalf("nil device recorded fills=%v strokes=%d", p.fills, p.strokes)
	}
}

func cprBackendClipNode() *clipNode {
	return &clipNode{
		op: gdiClipPath,
		path: &clipPathRegion{
			rings:   [][]clipPoint{{{X: 20, Y: 20}, {X: 40, Y: 20}, {X: 40, Y: 40}, {X: 20, Y: 40}}},
			evenOdd: true,
		},
	}
}

func cprDrawAll(b *RenderBackend) {
	square := []PointL{{10, 10}, {60, 10}, {60, 60}, {10, 60}}
	box := RectL{Left: 10, Top: 10, Right: 60, Bottom: 60}
	b.fillRect(box)
	b.strokeRect(box)
	b.fillEllipse(box)
	b.strokeEllipse(box)
	b.fillRoundRect(box, SizeL{CX: 8, CY: 8})
	b.strokeRoundRect(box, SizeL{CX: 8, CY: 8})
	b.fillPolygon(square)
	b.strokePolyline([]PointL{{10, 10}, {60, 60}})
	b.fillPath(cprRectPathDC())
	b.strokePath(cprRectPathDC())
	b.drawArc(box, PointL{X: 60, Y: 35}, PointL{X: 35, Y: 60}, arcPie)
	b.drawArc(box, PointL{X: 60, Y: 35}, PointL{X: 35, Y: 60}, arcChord)
	b.drawArc(box, PointL{X: 60, Y: 35}, PointL{X: 35, Y: 60}, arcOpen)
}

func TestClipPathRendererBackendClipIgnored(t *testing.T) {
	// EMF clip state (expression and legacy rects) must not change the vector
	// backend's recorded output: it never reads clipExpr/clip and never calls Clip.
	clipped, pc := newBackendProbe()
	control, pk := newBackendProbe()
	for _, pair := range []struct {
		b *RenderBackend
		p *renderProbe
	}{{clipped, pc}, {control, pk}} {
		setBackendBrush(pair.b, BS_SOLID, ColorRef{255, 0, 0, 0})
		setBackendPen(pair.b, PS_SOLID|PS_ENDCAP_SQUARE|PS_JOIN_BEVEL, 2, ColorRef{0, 255, 0, 0})
	}
	clipped.emf.dc.clipExpr = cprBackendClipNode()
	clipped.emf.dc.clip = &regionObj{rects: []RectL{{Left: 20, Top: 20, Right: 40, Bottom: 40}}}
	clipped.emf.dc.metaSet = true
	clipped.emf.dc.metaClip = &regionObj{rects: []RectL{{Left: 20, Top: 20, Right: 45, Bottom: 45}}}

	// Degenerate / short primitives before the bulk comparison.
	fills := len(pc.fills)
	fillRGBs := len(pc.fillRGBs)
	strokes := pc.strokes
	pathOps := len(pc.pathOps)
	clipped.fillPolygon([]PointL{{0, 0}, {1, 1}})
	if len(pc.fills) != fills || len(pc.fillRGBs) != fillRGBs || len(pc.pathOps) != pathOps {
		t.Fatal("fillPolygon with <3 points must return before applying the brush")
	}
	clipped.fillEllipse(RectL{Left: 5, Top: 5, Right: 5, Bottom: 20})
	if len(pc.fills) != fills || len(pc.fillRGBs) != fillRGBs+1 || len(pc.pathOps) != pathOps {
		t.Fatalf("degenerate ellipse: fills=%v fillRGBs=%v ops=%v", pc.fills, pc.fillRGBs, pc.pathOps)
	}
	clipped.fillRoundRect(RectL{Left: 5, Top: 5, Right: 5, Bottom: 20}, SizeL{CX: 4, CY: 4})
	if len(pc.fills) != fills+1 || !strings.HasSuffix(pc.pathOps[len(pc.pathOps)-1], "Z") {
		t.Fatalf("degenerate round rect must still Fill a closed path: fills=%v ops=%v", pc.fills, pc.pathOps)
	}
	clipped.strokeEllipse(RectL{Left: 5, Top: 5, Right: 5, Bottom: 20})
	if pc.strokes != strokes {
		t.Fatal("degenerate ellipse must not stroke")
	}
	// Rebuild clean probes for the exhaustive comparison.
	clipped, pc = newBackendProbe()
	control, pk = newBackendProbe()
	for _, pair := range []struct {
		b *RenderBackend
		p *renderProbe
	}{{clipped, pc}, {control, pk}} {
		setBackendBrush(pair.b, BS_SOLID, ColorRef{255, 0, 0, 0})
		setBackendPen(pair.b, PS_SOLID|PS_ENDCAP_SQUARE|PS_JOIN_BEVEL, 2, ColorRef{0, 255, 0, 0})
	}
	clipped.emf.dc.clipExpr = cprBackendClipNode()
	clipped.emf.dc.clip = &regionObj{rects: []RectL{{Left: 20, Top: 20, Right: 40, Bottom: 40}}}
	clipped.emf.dc.metaSet = true
	clipped.emf.dc.metaClip = &regionObj{rects: []RectL{{Left: 20, Top: 20, Right: 45, Bottom: 45}}}

	cprDrawAll(clipped)
	cprDrawAll(control)
	if len(pc.clips) != 0 || len(pk.clips) != 0 {
		t.Fatalf("backend Clip calls: clipped=%v control=%v, want none", pc.clips, pk.clips)
	}
	if !reflect.DeepEqual(pc, pk) {
		t.Fatalf("clip state changed vector backend output:\nclipped=%+v\ncontrol=%+v", pc, pk)
	}
	if len(pc.rects) == 0 || len(pc.fills) == 0 || len(pc.fillStrokes) == 0 || pc.strokes == 0 {
		t.Fatalf("comparison draws nothing: rects=%d fills=%d fillStrokes=%d strokes=%d", len(pc.rects), len(pc.fills), len(pc.fillStrokes), pc.strokes)
	}

	// Open arcs ignore the brush even when a pen is missing.
	p := &renderProbe{}
	b := &RenderBackend{dev: p}
	b.emf = &EMF{dc: *newDeviceContext(), plus: newPlusState()}
	setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})
	setBackendPen(b, uint32(PS_NULL), 1, ColorRef{})
	b.drawArc(RectL{Left: 0, Top: 0, Right: 100, Bottom: 100}, PointL{X: 100, Y: 50}, PointL{X: 50, Y: 100}, arcOpen)
	if len(p.fillRGBs) != 0 || len(p.fills) != 0 || p.strokes != 0 || len(p.pathOps) == 0 || p.pathOps[len(p.pathOps)-1] != "end" {
		t.Fatalf("open arc without pen: fillRGBs=%v fills=%v strokes=%d ops=%v", p.fillRGBs, p.fills, p.strokes, p.pathOps)
	}
}

func TestClipPathRendererVectorSVGAndRaster(t *testing.T) {
	red := crdColor(255, 0, 0, 255)
	ink := func() [][]byte {
		return append(cpsInkRecords(red), hxNullPen())
	}
	pathFill := func(mode uint32) [][]byte {
		recs := append(ink(), crdClipPolyFill(mode), rawRec(EMR_BEGINPATH, nil), crdRect(RectL{Left: 20, Top: 20, Right: 120, Bottom: 100}), rawRec(EMR_ENDPATH, nil), cpFillPathRec())
		return recs
	}
	for _, tc := range []struct {
		name string
		mode uint32
		rule string
	}{
		{"ALTERNATE", ALTERNATE, "evenodd"},
		{"WINDING", WINDING, "nonzero"},
	} {
		t.Run("recorded path fill rule/"+tc.name, func(t *testing.T) {
			recs := pathFill(tc.mode)
			svg, err := RenderToSVG(buildEMF(recs...), 200, 200)
			if err != nil {
				t.Fatalf("RenderToSVG: %v", err)
			}
			doc := polyTDecodeSVG(t, svg)
			if doc.rects != 1 || len(doc.paths) != 1 {
				t.Fatalf("SVG rects=%d paths=%d, want background rect and one fill path: %s", doc.rects, len(doc.paths), svg)
			}
			pth := doc.paths[0]
			if pth["fill"] != "rgb(255,0,0)" || pth["fill-rule"] != tc.rule || pth["stroke"] != "none" {
				t.Fatalf("fill path attrs=%v, want red %s with no stroke", pth, tc.rule)
			}
			if d := pth["d"]; !strings.HasPrefix(d, "M") || !strings.HasSuffix(d, "Z") || strings.Count(d, "L") != 3 || strings.Contains(d, "C") {
				t.Fatalf("fill d=%q, want M, three L and Z", d)
			}
			probe := polyTProbe(t, buildEMF(recs...))
			wantEvenOdd := tc.mode != WINDING
			if !reflect.DeepEqual(probe.fills, []bool{wantEvenOdd}) || probe.strokes != 0 {
				t.Fatalf("probe fills=%v strokes=%d, want [%v] and no strokes", probe.fills, probe.strokes, wantEvenOdd)
			}
		})
	}

	t.Run("WIDENPATH fills with nonzero under ALTERNATE", func(t *testing.T) {
		recs := append(cpsSolidBrush(1, red), crdPen(2, 4, 0, 0, 255), crdSelect(2))
		recs = append(recs, crdClipPolyFill(ALTERNATE), rawRec(EMR_BEGINPATH, nil), crdMoveTo(PointL{X: 20, Y: 60}), crdLineTo(PointL{X: 120, Y: 60}), rawRec(EMR_ENDPATH, nil), rawRec(EMR_WIDENPATH, nil), cpFillPathRec())
		data := buildEMF(recs...)
		svg, err := RenderToSVG(data, 200, 200)
		if err != nil {
			t.Fatalf("RenderToSVG: %v", err)
		}
		doc := polyTDecodeSVG(t, svg)
		if doc.rects != 1 || len(doc.paths) != 1 {
			t.Fatalf("SVG rects=%d paths=%d, want one fill path: %s", doc.rects, len(doc.paths), svg)
		}
		pth := doc.paths[0]
		if pth["fill"] != "rgb(255,0,0)" || pth["fill-rule"] != "nonzero" || pth["stroke"] != "none" {
			t.Fatalf("widened fill path attrs=%v, want red nonzero fill without stroke", pth)
		}
		if d := pth["d"]; strings.Count(d, "Z") != 1 || strings.Count(d, "L") != 3 || strings.Contains(d, "C") || !strings.HasSuffix(d, "Z") {
			t.Fatalf("widened d=%q, want one closed quad (M, 3 L, Z)", d)
		}
		probe := polyTProbe(t, data)
		if !reflect.DeepEqual(probe.fills, []bool{false}) || probe.strokes != 0 {
			t.Fatalf("probe fills=%v strokes=%d, want [false] (nonzero) and no strokes", probe.fills, probe.strokes)
		}
	})

	// Vector rasterizers ignore EMF clips entirely: SVG bytes and backend probe
	// records match a stream with the clip records removed.
	vecClip := append(cpsInkRecords(red), hxNullPen())
	vecClip = append(vecClip, clipRectRec(EMR_INTERSECTCLIPRECT, RectL{Left: 40, Top: 50, Right: 160, Bottom: 150}))
	vecClip = append(vecClip, rawRec(EMR_BEGINPATH, nil), crdRect(RectL{Left: 60, Top: 30, Right: 180, Bottom: 170}), rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnAnd)), cpFillPathRec())
	vecControl := append(cpsInkRecords(red), hxNullPen())
	vecControl = append(vecControl, rawRec(EMR_BEGINPATH, nil), crdRect(RectL{Left: 60, Top: 30, Right: 180, Bottom: 170}), rawRec(EMR_ENDPATH, nil), cpFillPathRec())
	vecClip = append(vecClip, crdRect(RectL{Left: 0, Top: 0, Right: 200, Bottom: 200}))
	vecControl = append(vecControl, crdRect(RectL{Left: 0, Top: 0, Right: 200, Bottom: 200}))
	t.Run("SVG ignores path clip expressions", func(t *testing.T) {
		svgClip, err := RenderToSVG(buildEMF(vecClip...), 200, 200)
		if err != nil {
			t.Fatalf("RenderToSVG clipped: %v", err)
		}
		svgControl, err := RenderToSVG(buildEMF(vecControl...), 200, 200)
		if err != nil {
			t.Fatalf("RenderToSVG control: %v", err)
		}
		for _, banned := range []string{"clipPath", "<defs", "clip-path=", "clip-rule="} {
			if strings.Contains(string(svgClip), banned) {
				t.Fatalf("vector backend emitted %q for EMF clip state: %s", banned, svgClip)
			}
		}
		if string(svgClip) != string(svgControl) {
			t.Fatalf("EMF clip changed SVG output:\nclipped=%s\ncontrol=%s", svgClip, svgControl)
		}
		doc := polyTDecodeSVG(t, svgClip)
		if len(doc.paths) != 2 || doc.rects != 1 {
			t.Fatalf("SVG clipped stream geometry: rects=%d paths=%d, want background rect plus path fill and rect fill", doc.rects, len(doc.paths))
		}
		pc := polyTProbe(t, buildEMF(vecClip...))
		pk := polyTProbe(t, buildEMF(vecControl...))
		if len(pc.clips) != 0 {
			t.Fatalf("backend received Clip calls for EMF clip state: %v", pc.clips)
		}
		if !reflect.DeepEqual(pc, pk) {
			t.Fatalf("EMF clip changed backend records:\nclipped=%+v\ncontrol=%+v", pc, pk)
		}
	})

	t.Run("raster applies rect intersect path clip", func(t *testing.T) {
		dev, e, img := crdPlay(t, crdBounds(buildEMF(vecClip...), 200, 200), 1)
		if e.dc.clipExpr == nil || e.dc.clipExpr.op != gdiClipAnd || e.dc.clipExpr.a == nil || e.dc.clipExpr.b == nil {
			t.Fatalf("clip expression = %+v, want AND of rect and path", e.dc.clipExpr)
		}
		if e.dc.clipExpr.a.op != gdiClipRects || e.dc.clipExpr.b.op != gdiClipPath {
			t.Fatalf("clip operands = %d and %d, want rects(%d) AND path(%d)", e.dc.clipExpr.a.op, e.dc.clipExpr.b.op, gdiClipRects, gdiClipPath)
		}
		// Rect {40,50,160,150} AND path {60,30,180,170} = [60,160) x [50,150).
		region := RectL{Left: 60, Top: 50, Right: 160, Bottom: 150}
		wantBounds := image.Rect(int(region.Left), int(region.Top), int(region.Right), int(region.Bottom))
		if got := dev.inClipBounds(); got != wantBounds {
			t.Fatalf("inClipBounds = %v, want %v", got, wantBounds)
		}
		white := crdColor(255, 255, 255, 255)
		want := cpsWantPainted(200, 200, red, geomClipAllow(region))
		crdCheck(t, "rect intersect path clip", img, want)
		if got := img.RGBAAt(60, 50); got != red {
			t.Fatalf("(60,50) = %v, want red", got)
		}
		if got := img.RGBAAt(159, 149); got != red {
			t.Fatalf("(159,149) = %v, want red", got)
		}
		for _, p := range [][2]int{{59, 60}, {60, 49}, {160, 60}, {100, 150}, {100, 45}} {
			if got := img.RGBAAt(p[0], p[1]); got != white {
				t.Fatalf("exterior pixel %v = %v, want white", p, got)
			}
		}
	})
}
