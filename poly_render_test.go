package emf

import (
	"encoding/xml"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
)

func polyTRedBrush(id uint32) []byte {
	return rawRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(id), bU32(BS_SOLID), []byte{255, 0, 0, 0}, bU32(0)))
}

func polyTGreenPen(id uint32, width int32) []byte {
	style := uint32(PS_SOLID)
	if width != 1 {
		style |= PS_GEOMETRIC
	}
	return rawRec(EMR_CREATEPEN, bCat(bU32(id), bU32(style), bI32(width), bI32(0), []byte{0, 255, 0, 0}))
}

func polyTSelect(id uint32) []byte { return rawRec(EMR_SELECTOBJECT, bU32(id)) }

func polyTFillMode(mode uint32) []byte { return rawRec(EMR_SETPOLYFILLMODE, bU32(mode)) }

func polyTPathOps(points []PointL) []string {
	ops := make([]string, 0, len(points))
	for i, p := range points {
		prefix := "L "
		if i == 0 {
			prefix = "M "
		}
		ops = append(ops, prefix+itoaF(float64(p.X))+","+itoaF(float64(p.Y)))
	}
	return ops
}

func polyTProbe(t *testing.T, data []byte) *renderProbe {
	t.Helper()
	p := &renderProbe{}
	if err := PlayOnDevice(data, p, 200, 200); err != nil {
		t.Fatalf("PlayOnDevice: %v", err)
	}
	wantConcats := [][6]float64{{1, 0, 0, -1, 0, 200}, {1, 0, 0, 1, 0, 0}}
	if !reflect.DeepEqual(p.concats, wantConcats) {
		t.Fatalf("page transforms=%v, want %v", p.concats, wantConcats)
	}
	if len(p.beginPages) != 0 || p.endPages != 0 {
		t.Fatalf("PlayOnDevice changed page lifecycle: begin=%v end=%d", p.beginPages, p.endPages)
	}
	return p
}

func polyTWantOps(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("backend path ops=%v, want %v", got, want)
	}
}

func TestPolyRenderBackendPolygonAndPolyline(t *testing.T) {
	square := []PointL{{20, 20}, {120, 20}, {120, 100}, {20, 100}}
	ring := append(append([]PointL(nil), square...), square[0])
	wantFillOps := append(polyTPathOps(square), "Z")
	// Outlined polygons pass an explicit closing vertex; only fills close the backend path.
	wantRingOps := polyTPathOps(ring)
	wantFill := [][3]float64{{1, 0, 0}}
	wantStroke := [][3]float64{{0, 1, 0}}

	for _, tc := range []struct {
		name    string
		mode    uint32
		evenOdd bool
	}{
		{"alternate", ALTERNATE, true},
		{"winding", WINDING, false},
	} {
		t.Run("polygon fill and closed stroke/"+tc.name, func(t *testing.T) {
			p := polyTProbe(t, buildEMF(polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2), polyTFillMode(tc.mode), polyRec(EMR_POLYGON, square...)))
			if !reflect.DeepEqual(p.fillRGBs, wantFill) || !reflect.DeepEqual(p.strokeRGBs, wantStroke) || !reflect.DeepEqual(p.lineWidths, []float64{4}) {
				t.Fatalf("colors fill=%v stroke=%v widths=%v", p.fillRGBs, p.strokeRGBs, p.lineWidths)
			}
			if !reflect.DeepEqual(p.fills, []bool{tc.evenOdd}) || p.strokes != 1 || len(p.fillStrokes) != 0 {
				t.Fatalf("draws fills=%v strokes=%d fillStrokes=%v", p.fills, p.strokes, p.fillStrokes)
			}
			polyTWantOps(t, p.pathOps, append(append([]string(nil), wantFillOps...), wantRingOps...)...)
		})
	}

	t.Run("polyline open stroke", func(t *testing.T) {
		line := []PointL{{10, 90}, {100, 40}, {180, 90}}
		p := polyTProbe(t, buildEMF(polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2), polyRec(EMR_POLYLINE, line...)))
		if len(p.fills) != 0 || len(p.fillRGBs) != 0 || len(p.fillStrokes) != 0 || p.strokes != 1 {
			t.Fatalf("open polyline draws fills=%v fillRGB=%v strokes=%d", p.fills, p.fillRGBs, p.strokes)
		}
		if !reflect.DeepEqual(p.strokeRGBs, wantStroke) || !reflect.DeepEqual(p.lineWidths, []float64{4}) {
			t.Fatalf("stroke colors=%v widths=%v", p.strokeRGBs, p.lineWidths)
		}
		polyTWantOps(t, p.pathOps, polyTPathOps(line)...)
		for _, op := range p.pathOps {
			if op == "Z" || strings.HasPrefix(op, "C ") {
				t.Fatalf("open polyline emitted a close or curve: %v", p.pathOps)
			}
		}
	})

	t.Run("two-vertex polygon", func(t *testing.T) {
		// RenderBackend needs three vertices to fill, but still strokes the closed ring.
		two := []PointL{{15, 30}, {95, 60}}
		p := polyTProbe(t, buildEMF(polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2), polyRec(EMR_POLYGON, two...)))
		if len(p.fills) != 0 || len(p.fillRGBs) != 0 || p.strokes != 1 || !reflect.DeepEqual(p.strokeRGBs, wantStroke) {
			t.Fatalf("two-vertex polygon fills=%v fillRGB=%v strokes=%d strokeRGB=%v", p.fills, p.fillRGBs, p.strokes, p.strokeRGBs)
		}
		polyTWantOps(t, p.pathOps, "M 15,30", "L 95,60", "L 15,30")
	})

	t.Run("16-bit polygon signed points", func(t *testing.T) {
		pts := []PointL{{-32768, -2}, {40, -10}, {-5, 80}}
		p := polyTProbe(t, buildEMF(polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2), polyRec16(EMR_POLYGON16, pts...)))
		ring16 := append(append([]PointL(nil), pts...), pts[0])
		want := append(append(polyTPathOps(pts), "Z"), polyTPathOps(ring16)...)
		polyTWantOps(t, p.pathOps, want...)
		if !reflect.DeepEqual(p.fills, []bool{true}) || p.strokes != 1 {
			t.Fatalf("POLYGON16 fills=%v strokes=%d", p.fills, p.strokes)
		}
	})

	for _, tc := range []struct {
		name    string
		records [][]byte
		strokes bool
	}{
		{"stock null pen", [][]byte{polyTSelect(8 | stockObjectFlag)}, false},
		{"custom PS_NULL pen", [][]byte{rawRec(EMR_CREATEPEN, bCat(bU32(3), bU32(PS_NULL|PS_GEOMETRIC), bI32(4), bI32(0), []byte{0, 255, 0, 0})), polyTSelect(3)}, false},
		{"stock null brush", [][]byte{polyTSelect(5 | stockObjectFlag)}, true},
		{"custom BS_HOLLOW brush", [][]byte{rawRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(3), bU32(BS_HOLLOW), []byte{255, 0, 0, 0}, bU32(0))), polyTSelect(3)}, true},
		{"custom BS_NULL brush", [][]byte{rawRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(3), bU32(BS_NULL), []byte{255, 0, 0, 0}, bU32(0))), polyTSelect(3)}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recs := [][]byte{polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2)}
			recs = append(recs, tc.records...)
			recs = append(recs, polyRec(EMR_POLYGON, square...))
			p := polyTProbe(t, buildEMF(recs...))
			if tc.strokes {
				if len(p.fills) != 0 || len(p.fillRGBs) != 0 || p.strokes != 1 || !reflect.DeepEqual(p.strokeRGBs, wantStroke) || !reflect.DeepEqual(p.lineWidths, []float64{4}) {
					t.Fatalf("stroke-only draws fills=%v fillRGB=%v strokes=%d strokeRGB=%v widths=%v", p.fills, p.fillRGBs, p.strokes, p.strokeRGBs, p.lineWidths)
				}
				polyTWantOps(t, p.pathOps, wantRingOps...)
			} else {
				if !reflect.DeepEqual(p.fills, []bool{true}) || !reflect.DeepEqual(p.fillRGBs, wantFill) || p.strokes != 0 || len(p.strokeRGBs) != 0 || len(p.lineWidths) != 0 {
					t.Fatalf("fill-only draws fills=%v fillRGB=%v strokes=%d strokeRGB=%v widths=%v", p.fills, p.fillRGBs, p.strokes, p.strokeRGBs, p.lineWidths)
				}
				polyTWantOps(t, p.pathOps, wantFillOps...)
			}
		})
	}

	t.Run("both paint objects null", func(t *testing.T) {
		p := polyTProbe(t, buildEMF(polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2), polyTSelect(5|stockObjectFlag), polyTSelect(8|stockObjectFlag), polyRec(EMR_POLYGON, square...), polyRec(EMR_POLYLINE, square...)))
		if len(p.pathOps) != 0 || len(p.fillRGBs) != 0 || len(p.strokeRGBs) != 0 || len(p.lineWidths) != 0 || len(p.fills) != 0 || len(p.fillStrokes) != 0 || p.strokes != 0 {
			t.Fatalf("null brush+pen made drawing requests: %+v", p)
		}
	})
}

func TestPolyRenderBackendPolyPolyGroups(t *testing.T) {
	ink := [][]byte{polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2)}
	t.Run("polypolygon independent fills and closed outlines", func(t *testing.T) {
		g1 := []PointL{{20, 20}, {80, 20}, {50, 70}}
		g2 := []PointL{{110, 20}, {180, 20}, {180, 90}, {110, 90}}
		all := append(append([]PointL(nil), g1...), g2...)
		p := polyTProbe(t, buildEMF(append(append([][]byte(nil), ink...), polyPolyRec(EMR_POLYPOLYGON, []int{len(g1), len(g2)}, false, all...))...))
		if !reflect.DeepEqual(p.fills, []bool{true, true}) || p.strokes != 2 || len(p.fillStrokes) != 0 {
			t.Fatalf("fills=%v strokes=%d fillStrokes=%v", p.fills, p.strokes, p.fillStrokes)
		}
		wantFillRGB := [][3]float64{{1, 0, 0}, {1, 0, 0}}
		wantStrokeRGB := [][3]float64{{0, 1, 0}, {0, 1, 0}}
		if !reflect.DeepEqual(p.fillRGBs, wantFillRGB) || !reflect.DeepEqual(p.strokeRGBs, wantStrokeRGB) || !reflect.DeepEqual(p.lineWidths, []float64{4, 4}) {
			t.Fatalf("paint fill=%v stroke=%v widths=%v", p.fillRGBs, p.strokeRGBs, p.lineWidths)
		}
		var want []string
		for _, g := range [][]PointL{g1, g2} {
			ring := append(append([]PointL(nil), g...), g[0])
			want = append(want, polyTPathOps(g)...)
			want = append(want, "Z")
			want = append(want, polyTPathOps(ring)...)
		}
		polyTWantOps(t, p.pathOps, want...)
	})

	t.Run("polypolyline open groups", func(t *testing.T) {
		g1 := []PointL{{20, 40}, {80, 40}}
		g2 := []PointL{{100, 120}, {140, 150}, {180, 120}, {190, 180}}
		all := append(append([]PointL(nil), g1...), g2...)
		p := polyTProbe(t, buildEMF(append(append([][]byte(nil), ink...), polyPolyRec(EMR_POLYPOLYLINE, []int{len(g1), len(g2)}, false, all...))...))
		if len(p.fills) != 0 || len(p.fillRGBs) != 0 || len(p.fillStrokes) != 0 || p.strokes != 2 {
			t.Fatalf("polyline groups fills=%v fillRGB=%v strokes=%d", p.fills, p.fillRGBs, p.strokes)
		}
		if !reflect.DeepEqual(p.strokeRGBs, [][3]float64{{0, 1, 0}, {0, 1, 0}}) || !reflect.DeepEqual(p.lineWidths, []float64{4, 4}) {
			t.Fatalf("polyline colors=%v widths=%v", p.strokeRGBs, p.lineWidths)
		}
		var want []string
		want = append(want, polyTPathOps(g1)...)
		want = append(want, polyTPathOps(g2)...)
		polyTWantOps(t, p.pathOps, want...)
	})

	t.Run("16-bit polygon groups and unreferenced tail", func(t *testing.T) {
		g1 := []PointL{{-32768, 20}, {-40, 20}, {-20, 70}}
		g2 := []PointL{{-100, -20}, {-50, -20}, {-75, -80}}
		tail := []PointL{{5, 5}, {10, 10}}
		all := append(append(append([]PointL(nil), g1...), g2...), tail...)
		p := polyTProbe(t, buildEMF(append(append([][]byte(nil), ink...), polyPolyRec(EMR_POLYPOLYGON16, []int{len(g1), len(g2)}, true, all...))...))
		if !reflect.DeepEqual(p.fills, []bool{true, true}) || p.strokes != 2 {
			t.Fatalf("POLYPOLYGON16 fills=%v strokes=%d", p.fills, p.strokes)
		}
		var want []string
		for _, g := range [][]PointL{g1, g2} {
			ring := append(append([]PointL(nil), g...), g[0])
			want = append(want, polyTPathOps(g)...)
			want = append(want, "Z")
			want = append(want, polyTPathOps(ring)...)
		}
		polyTWantOps(t, p.pathOps, want...)
	})

	t.Run("no groups is a no-op", func(t *testing.T) {
		data := buildEMF(append(append([][]byte(nil), ink...), polyPolyRec(EMR_POLYPOLYLINE, nil, false), polyPolyRec(EMR_POLYPOLYGON16, nil, true))...)
		p := polyTProbe(t, data)
		if len(p.pathOps) != 0 || len(p.fillRGBs) != 0 || len(p.strokeRGBs) != 0 || len(p.lineWidths) != 0 || len(p.fills) != 0 || len(p.fillStrokes) != 0 || p.strokes != 0 {
			t.Fatalf("empty PolyPoly records made drawing requests: %+v", p)
		}
	})
}

func TestPolyRenderBackendBezier(t *testing.T) {
	ink := [][]byte{polyTGreenPen(2, 4), polyTSelect(2)}
	wantStroke := [][3]float64{{0, 1, 0}}
	check := func(t *testing.T, p *renderProbe, wantOps []string) {
		t.Helper()
		if len(p.fills) != 0 || len(p.fillRGBs) != 0 || len(p.fillStrokes) != 0 || p.strokes != 1 {
			t.Fatalf("Bezier draws fills=%v fillRGB=%v fillStrokes=%v strokes=%d", p.fills, p.fillRGBs, p.fillStrokes, p.strokes)
		}
		if !reflect.DeepEqual(p.strokeRGBs, wantStroke) || !reflect.DeepEqual(p.lineWidths, []float64{4}) {
			t.Fatalf("Bezier stroke colors=%v widths=%v", p.strokeRGBs, p.lineWidths)
		}
		polyTWantOps(t, p.pathOps, wantOps...)
		for _, op := range p.pathOps {
			if op == "Z" || op == "end" || strings.HasPrefix(op, "L ") {
				t.Fatalf("Bezier emitted non-curve op %q: %v", op, p.pathOps)
			}
		}
	}
	curve := func(p0, c1, c2, end PointL) string {
		return fmt.Sprintf("C %s,%s %s,%s %s,%s", itoaF(float64(c1.X)), itoaF(float64(c1.Y)), itoaF(float64(c2.X)), itoaF(float64(c2.Y)), itoaF(float64(end.X)), itoaF(float64(end.Y)))
	}

	abs := []PointL{{10, 20}, {30, 0}, {70, 100}, {110, 30}, {130, 40}, {160, 80}, {190, 10}}
	t.Run("polybezier32 multiple curves", func(t *testing.T) {
		p := polyTProbe(t, buildEMF(append(append([][]byte(nil), ink...), polyRec(EMR_POLYBEZIER, abs...))...))
		check(t, p, append(polyTPathOps(abs[:1]), curve(abs[0], abs[1], abs[2], abs[3]), curve(abs[3], abs[4], abs[5], abs[6])))
	})

	t.Run("polybezier16 signed controls", func(t *testing.T) {
		pts := []PointL{{-32768, 20}, {-30, -4}, {70, -100}, {-110, -30}}
		p := polyTProbe(t, buildEMF(append(append([][]byte(nil), ink...), polyRec16(EMR_POLYBEZIER16, pts...))...))
		check(t, p, append(polyTPathOps(pts[:1]), curve(pts[0], pts[1], pts[2], pts[3])))
	})

	start := PointL{5, 6}
	for _, n := range []int{3, 4, 5, 6, 7, 8, 9} {
		t.Run(fmt.Sprintf("polybezierto32 count %d", n), func(t *testing.T) {
			pts := make([]PointL, n)
			for i := range pts {
				pts[i] = PointL{int32(10 + i), int32(20 + 2*i)}
			}
			complete := n - (n-3)%3
			p := polyTProbe(t, buildEMF(append(append([][]byte(nil), ink...), rawRec(EMR_MOVETOEX, bCat(bI32(start.X), bI32(start.Y))), polyRec(EMR_POLYBEZIERTO, pts...))...))
			want := polyTPathOps([]PointL{start})
			for i := 0; i+2 < complete; i += 3 {
				want = append(want, curve(start, pts[i], pts[i+1], pts[i+2]))
			}
			check(t, p, want)
		})
	}

	t.Run("polybezierto16 signed controls", func(t *testing.T) {
		rel := []PointL{{-2, -3}, {-40, 10}, {-60, -20}, {7, 8}, {90, -100}, {120, 30}}
		p := polyTProbe(t, buildEMF(append(append([][]byte(nil), ink...), rawRec(EMR_MOVETOEX, bCat(bI32(-7), bI32(9))), polyRec16(EMR_POLYBEZIERTO16, rel...))...))
		check(t, p, append(polyTPathOps([]PointL{{-7, 9}}), curve(start, rel[0], rel[1], rel[2]), curve(rel[2], rel[3], rel[4], rel[5])))
	})
}

func TestPolyRenderBackendPolyLineTo(t *testing.T) {
	ink := [][]byte{polyTGreenPen(2, 4), polyTSelect(2)}
	wantStroke := [][3]float64{{0, 1, 0}}
	start := PointL{4, -7}
	for _, tc := range []struct {
		name string
		typ  uint32
		pts  []PointL
		rec  []byte
	}{
		{"32 one point", EMR_POLYLINETO, []PointL{{10, 0}}, polyRec(EMR_POLYLINETO, PointL{10, 0})},
		{"32 many points", EMR_POLYLINETO, []PointL{{10, 0}, {20, 5}, {30, -4}}, polyRec(EMR_POLYLINETO, PointL{10, 0}, PointL{20, 5}, PointL{30, -4})},
		{"16 one signed point", EMR_POLYLINETO16, []PointL{{-2, -3}}, polyRec16(EMR_POLYLINETO16, PointL{-2, -3})},
		{"16 many signed points", EMR_POLYLINETO16, []PointL{{-2, -3}, {-32768, 50}, {300, -400}}, polyRec16(EMR_POLYLINETO16, PointL{-2, -3}, PointL{-32768, 50}, PointL{300, -400})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recs := append(append([][]byte(nil), ink...), rawRec(EMR_MOVETOEX, bCat(bI32(start.X), bI32(start.Y))), tc.rec)
			p := polyTProbe(t, buildEMF(recs...))
			if len(p.fills) != 0 || len(p.fillRGBs) != 0 || len(p.fillStrokes) != 0 || p.strokes != 1 {
				t.Fatalf("POLYLINETO fills=%v fillRGB=%v strokes=%d", p.fills, p.fillRGBs, p.strokes)
			}
			if !reflect.DeepEqual(p.strokeRGBs, wantStroke) || !reflect.DeepEqual(p.lineWidths, []float64{4}) {
				t.Fatalf("POLYLINETO colors=%v widths=%v", p.strokeRGBs, p.lineWidths)
			}
			line := append([]PointL{start}, tc.pts...)
			polyTWantOps(t, p.pathOps, polyTPathOps(line)...)
			for _, op := range p.pathOps {
				if op == "Z" || strings.HasPrefix(op, "C ") {
					t.Fatalf("POLYLINETO emitted %q: %v", op, p.pathOps)
				}
			}
		})
	}
}

func TestPolyRenderBackendRecordedPathRequests(t *testing.T) {
	start := PointL{20, 100}
	line1 := []PointL{{60, 100}, {60, 140}}
	c1, c2, end := PointL{80, 140}, PointL{100, 100}, PointL{120, 120}
	line2 := []PointL{{140, 120}}
	data := buildEMF(
		polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2),
		rawRec(EMR_BEGINPATH, nil),
		rawRec(EMR_MOVETOEX, bCat(bI32(start.X), bI32(start.Y))),
		polyRec(EMR_POLYLINETO, line1...),
		polyRec(EMR_POLYBEZIERTO, c1, c2, end),
		polyRec16(EMR_POLYLINETO16, line2...),
		rawRec(EMR_ENDPATH, nil),
		rawRec(EMR_STROKEANDFILLPATH, make([]byte, 16)),
	)
	p := polyTProbe(t, data)
	geometry := []string{
		"M 20,100", "L 60,100", "L 60,140",
		fmt.Sprintf("C %s,%s %s,%s %s,%s", itoaF(80), itoaF(140), itoaF(100), itoaF(100), itoaF(120), itoaF(120)),
		"L 140,120",
	}
	want := append(append([]string(nil), geometry...), geometry...)
	polyTWantOps(t, p.pathOps, want...)
	if !reflect.DeepEqual(p.fillRGBs, [][3]float64{{1, 0, 0}}) || !reflect.DeepEqual(p.strokeRGBs, [][3]float64{{0, 1, 0}}) || !reflect.DeepEqual(p.lineWidths, []float64{4}) {
		t.Fatalf("path paint fill=%v stroke=%v widths=%v", p.fillRGBs, p.strokeRGBs, p.lineWidths)
	}
	if !reflect.DeepEqual(p.fills, []bool{true}) || p.strokes != 1 || len(p.fillStrokes) != 0 {
		t.Fatalf("STROKEANDFILLPATH fills=%v strokes=%d fillStrokes=%v", p.fills, p.strokes, p.fillStrokes)
	}
}

type polyTSVG struct {
	root  map[string]string
	paths []map[string]string
	rects int
}

func polyTDecodeSVG(t *testing.T, data []byte) polyTSVG {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	var out polyTSVG
	roots := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("SVG is not well-formed XML: %v\n%s", err, data)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attrs := make(map[string]string, len(se.Attr))
		for _, a := range se.Attr {
			if _, dup := attrs[a.Name.Local]; !dup {
				attrs[a.Name.Local] = a.Value
			}
		}
		switch se.Name.Local {
		case "svg":
			roots++
			out.root = attrs
		case "path":
			out.paths = append(out.paths, attrs)
		case "rect":
			out.rects++
		}
	}
	if roots != 1 || out.root == nil {
		t.Fatalf("SVG roots=%d, want one <svg>", roots)
	}
	return out
}

func TestPolyRenderToSVGGeometryAndPaint(t *testing.T) {
	ink := [][]byte{polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2)}
	for _, tc := range []struct {
		name string
		mode uint32
		rule string
	}{
		{"alternate", ALTERNATE, "evenodd"},
		{"winding", WINDING, "nonzero"},
	} {
		t.Run("polygon/"+tc.name, func(t *testing.T) {
			square := []PointL{{20, 20}, {120, 20}, {120, 100}, {20, 100}}
			recs := append(append([][]byte(nil), ink...), polyTFillMode(tc.mode), polyRec(EMR_POLYGON, square...))
			svg, err := RenderToSVG(buildEMF(recs...), 200, 200)
			if err != nil {
				t.Fatalf("RenderToSVG: %v", err)
			}
			doc := polyTDecodeSVG(t, svg)
			if doc.root["width"] != "200" || doc.root["height"] != "200" || doc.root["viewBox"] != "0 0 200 200" || doc.rects != 1 {
				t.Fatalf("SVG page root=%v rects=%d", doc.root, doc.rects)
			}
			if len(doc.paths) != 2 {
				t.Fatalf("SVG polygon paths=%d, want fill+outline: %s", len(doc.paths), svg)
			}
			fill, outline := doc.paths[0], doc.paths[1]
			if fill["fill"] != "rgb(255,0,0)" || fill["fill-rule"] != tc.rule || fill["stroke"] != "none" {
				t.Fatalf("fill path attrs=%v, want red %s with no stroke", fill, tc.rule)
			}
			if d := fill["d"]; !strings.HasPrefix(d, "M") || !strings.HasSuffix(d, "Z") || strings.Count(d, "L") != 3 || strings.Contains(d, "C") {
				t.Fatalf("fill d=%q, want M, three L and Z", d)
			}
			if outline["fill"] != "none" || outline["stroke"] != "rgb(0,255,0)" || outline["stroke-width"] != "4" || outline["stroke-linecap"] != "round" || outline["stroke-linejoin"] != "round" {
				t.Fatalf("outline path attrs=%v, want green width 4 without fill", outline)
			}
			if d := outline["d"]; !strings.HasPrefix(d, "M") || !strings.HasSuffix(d, "L20 20") || strings.Count(d, "L") != 4 || strings.Contains(d, "C") || strings.Contains(d, "Z") || outline["fill-rule"] != "" {
				t.Fatalf("outline d=%q, want M and four L ending at the explicit closing vertex", d)
			}
		})
	}

	t.Run("polyline open stroke", func(t *testing.T) {
		line := []PointL{{20, 30}, {90, 80}, {180, 40}}
		recs := append(append([][]byte(nil), ink...), polyRec(EMR_POLYLINE, line...))
		svg, err := RenderToSVG(buildEMF(recs...), 200, 200)
		if err != nil {
			t.Fatalf("RenderToSVG: %v", err)
		}
		doc := polyTDecodeSVG(t, svg)
		if len(doc.paths) != 1 {
			t.Fatalf("SVG polyline paths=%d, want one stroke: %s", len(doc.paths), svg)
		}
		p := doc.paths[0]
		if p["fill"] != "none" || p["stroke"] != "rgb(0,255,0)" || p["stroke-width"] != "4" || p["fill-rule"] != "" {
			t.Fatalf("polyline path attrs=%v", p)
		}
		if d := p["d"]; !strings.HasPrefix(d, "M") || strings.Count(d, "L") != 2 || strings.Contains(d, "Z") || strings.Contains(d, "C") {
			t.Fatalf("polyline d=%q, want open M+2L", d)
		}
	})

	t.Run("bezier curves only", func(t *testing.T) {
		pts := []PointL{{10, 20}, {30, 0}, {70, 100}, {110, 30}, {130, 40}, {160, 80}, {190, 10}}
		recs := append(append([][]byte(nil), ink...), polyRec(EMR_POLYBEZIER, pts...))
		svg, err := RenderToSVG(buildEMF(recs...), 200, 200)
		if err != nil {
			t.Fatalf("RenderToSVG: %v", err)
		}
		doc := polyTDecodeSVG(t, svg)
		if len(doc.paths) != 1 {
			t.Fatalf("SVG bezier paths=%d, want one stroke: %s", len(doc.paths), svg)
		}
		p := doc.paths[0]
		if p["fill"] != "none" || p["stroke"] != "rgb(0,255,0)" || p["stroke-width"] != "4" || p["fill-rule"] != "" {
			t.Fatalf("bezier path attrs=%v", p)
		}
		if d := p["d"]; !strings.HasPrefix(d, "M") || strings.Count(d, "C") != 2 || strings.Contains(d, "L") || strings.Contains(d, "Z") {
			t.Fatalf("bezier d=%q, want M and two C", d)
		}
	})

	t.Run("recorded path filled then stroked", func(t *testing.T) {
		recs := append(append([][]byte(nil), ink...),
			rawRec(EMR_BEGINPATH, nil),
			rawRec(EMR_MOVETOEX, bCat(bI32(20), bI32(100))),
			polyRec(EMR_POLYLINETO, PointL{60, 100}, PointL{60, 140}),
			polyRec(EMR_POLYBEZIERTO, PointL{80, 140}, PointL{100, 100}, PointL{120, 120}),
			polyRec16(EMR_POLYLINETO16, PointL{140, 120}),
			rawRec(EMR_CLOSEFIGURE, nil),
			rawRec(EMR_ENDPATH, nil),
			rawRec(EMR_STROKEANDFILLPATH, make([]byte, 16)),
		)
		svg, err := RenderToSVG(buildEMF(recs...), 200, 200)
		if err != nil {
			t.Fatalf("RenderToSVG: %v", err)
		}
		doc := polyTDecodeSVG(t, svg)
		if len(doc.paths) != 2 {
			t.Fatalf("SVG path fill+stroke emitted %d paths, want fill then outline: %s", len(doc.paths), svg)
		}
		for i, p := range doc.paths {
			d := p["d"]
			if !strings.HasPrefix(d, "M") || strings.Count(d, "L") != 3 || strings.Count(d, "C") != 1 || !strings.HasSuffix(d, "Z") {
				t.Fatalf("recorded path[%d] d=%q, want M, three L, one C, Z", i, d)
			}
		}
		fill, outline := doc.paths[0], doc.paths[1]
		if fill["fill"] != "rgb(255,0,0)" || fill["fill-rule"] != "evenodd" || fill["stroke"] != "none" {
			t.Fatalf("recorded path fill attrs=%v", fill)
		}
		if outline["fill"] != "none" || outline["stroke"] != "rgb(0,255,0)" || outline["stroke-width"] != "4" {
			t.Fatalf("recorded path stroke attrs=%v", outline)
		}
	})
}

func TestPolyRenderToImageValid(t *testing.T) {
	square := []PointL{{20, 20}, {180, 20}, {180, 180}, {20, 180}}
	data := buildEMF(polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2), polyRec(EMR_POLYGON, square...))
	img, err := RenderToImage(data, 200, 200)
	if err != nil || img == nil {
		t.Fatalf("RenderToImage returned (%v, %v)", img, err)
	}
	b := img.Bounds()
	if b.Dx() != 200 || b.Dy() != 200 {
		t.Fatalf("RenderToImage bounds=%v, want 200x200", b)
	}
	if got := rasterColorAt(img, 100, 100); got != (ColorRef{Red: 255}) {
		t.Fatalf("RenderToImage interior color=%v, want opaque red", got)
	}
	if got := rasterColorAt(img, 5, 5); got != (ColorRef{Red: 255, Green: 255, Blue: 255}) {
		t.Fatalf("RenderToImage outside color=%v, want white", got)
	}
	if got := rasterColorAt(img, 100, 20); got != (ColorRef{Green: 255}) {
		t.Fatalf("RenderToImage outline color=%v, want opaque green", got)
	}
}
