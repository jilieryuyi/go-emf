package emf

import (
	"image"
	"image/color"
	"math"
	"sort"
	"testing"
)

type geomBrush struct {
	kind  string
	color color.RGBA
	tile  [][][3]byte
	org   PointL
}

// geomFillOracle scans integer logical rings in device pixels at identity.
// Crossings use pixel-centre rows, half-open edges and conservative integer
// spans. Even-odd pairs crossings; nonzero accumulates directed winding.
func geomFillOracle(dst *image.RGBA, rings [][]PointL, winding bool, b geomBrush, rop2 uint32, allow func(x, y int) bool) {
	if b.kind == "" || dst == nil {
		return
	}
	if rop2 == 0 {
		rop2 = R2_COPYPEN
	}
	type crossing struct {
		x float64
		w int
	}
	minY, maxY := int32(1<<31-1), int32(-1<<31)
	closed := make([][]PointL, 0, len(rings))
	for _, ring := range rings {
		if len(ring) < 3 {
			continue
		}
		r := append([]PointL(nil), ring...)
		if r[0] != r[len(r)-1] {
			r = append(r, r[0])
		}
		for _, p := range r {
			if p.Y < minY {
				minY = p.Y
			}
			if p.Y > maxY {
				maxY = p.Y
			}
		}
		closed = append(closed, r)
	}
	if len(closed) == 0 {
		return
	}
	bounds := dst.Bounds()
	yStart, yStop := maxGeom(int(minY), bounds.Min.Y), minGeom(int(maxY), bounds.Max.Y)
	for y := yStart; y < yStop; y++ {
		yy := float64(y) + 0.5
		var cs []crossing
		for _, r := range closed {
			for i := 0; i+1 < len(r); i++ {
				a, c := r[i], r[i+1]
				if a.Y == c.Y {
					continue
				}
				lo, hi := a.Y, c.Y
				if lo > hi {
					lo, hi = hi, lo
				}
				if yy < float64(lo) || yy >= float64(hi) {
					continue
				}
				x := float64(a.X) + (yy-float64(a.Y))*float64(c.X-a.X)/float64(c.Y-a.Y)
				w := 1
				if c.Y < a.Y {
					w = -1
				}
				cs = append(cs, crossing{x: x, w: w})
			}
		}
		sort.SliceStable(cs, func(i, j int) bool { return cs[i].x < cs[j].x })
		fill := func(x0, x1 float64) {
			lo, hi := int(math.Floor(x0)), int(math.Ceil(x1))
			if lo < bounds.Min.X {
				lo = bounds.Min.X
			}
			if hi > bounds.Max.X {
				hi = bounds.Max.X
			}
			for x := lo; x < hi; x++ {
				if allow != nil && !allow(x, y) {
					continue
				}
				var c color.RGBA
				if b.kind == "pattern" {
					rows, cols := len(b.tile), len(b.tile[0])
					u := ((x-int(b.org.X))%cols + cols) % cols
					v := ((y-int(b.org.Y))%rows + rows) % rows
					t := b.tile[v][u]
					c = crdColor(t[0], t[1], t[2], 255)
				} else {
					c = crdColor(b.color.R, b.color.G, b.color.B, 255)
				}
				if rop2 == R2_COPYPEN {
					dst.SetRGBA(x, y, c)
				} else {
					dst.SetRGBA(x, y, crdRop2Oracle(rop2, c, dst.RGBAAt(x, y)))
				}
			}
		}
		if !winding {
			for i := 0; i+1 < len(cs); i += 2 {
				fill(cs[i].x, cs[i+1].x)
			}
			continue
		}
		level := 0
		for i := 0; i+1 < len(cs); i++ {
			level += cs[i].w
			if level != 0 {
				fill(cs[i].x, cs[i+1].x)
			}
		}
	}
}

func maxGeom(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minGeom(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// geomStrokeAxisOracle covers opaque solid, width-two, axis-aligned square-cap
// strokes at identity. These are the supported polygon/path stroke cases here,
// not a general GDI join or geometric-pen reference.
func geomStrokeAxisOracle(t *testing.T, dst *image.RGBA, edges [][2]PointL, c color.RGBA, allow func(x, y int) bool) {
	t.Helper()
	for _, e := range edges {
		a, b := e[0], e[1]
		if a == b || a.X != b.X && a.Y != b.Y {
			t.Fatalf("stroke oracle only covers non-degenerate axis-aligned edges: %v -> %v", a, b)
		}
		var box image.Rectangle
		if a.Y == b.Y {
			box = image.Rect(int(maskMin(a.X, b.X))-1, int(a.Y)-1, int(maskMax(a.X, b.X))+1, int(a.Y)+1)
		} else {
			box = image.Rect(int(a.X)-1, int(maskMin(a.Y, b.Y))-1, int(a.X)+1, int(maskMax(a.Y, b.Y))+1)
		}
		box = box.Intersect(dst.Bounds())
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				if allow(x, y) {
					dst.SetRGBA(x, y, crdColor(c.R, c.G, c.B, 255))
				}
			}
		}
	}
}

func maskMin(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}
func maskMax(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func geomPlay(t *testing.T, w, h int, records ...[]byte) *image.RGBA {
	t.Helper()
	_, _, got := crdPlay(t, crdBounds(buildEMF(records...), int32(w), int32(h)), 1)
	return got
}

func geomFigure(pts []PointL, closeIt bool) [][]byte {
	recs := [][]byte{crdMoveTo(pts[0])}
	for _, p := range pts[1:] {
		recs = append(recs, crdLineTo(p))
	}
	if closeIt {
		recs = append(recs, rawRec(EMR_CLOSEFIGURE, nil))
	}
	return recs
}

func geomClipAllow(clip RectL) func(x, y int) bool {
	return func(x, y int) bool {
		return float64(x)+0.5 >= float64(clip.Left) && float64(x)+0.5 < float64(clip.Right) &&
			float64(y)+0.5 >= float64(clip.Top) && float64(y)+0.5 < float64(clip.Bottom)
	}
}

func geomAppend(base [][]byte, more ...[]byte) [][]byte {
	return append(append([][]byte{}, base...), more...)
}

func TestClipRasterDIRECTWirePolygonFill(t *testing.T) {
	const w, h = 26, 22
	tile := [][][3]byte{
		{{17, 227, 117}, {39, 43, 173}, {227, 13, 61}},
		{{111, 37, 209}, {63, 173, 19}, {29, 117, 211}},
	}
	ground, _ := wireGridSeed(w, h, 1)
	star := []PointL{{13, 3}, {17, 19}, {5, 9}, {21, 9}, {9, 19}}
	rectRing := []PointL{{6, 5}, {20, 5}, {20, 17}, {6, 17}}
	solid := crdColor(67, 181, 211, 255)
	penBlue := crdColor(29, 117, 211, 255)

	t.Run("alternate self-crossing star", func(t *testing.T) {
		_, want := wireGridSeed(w, h, 1)
		geomFillOracle(want, [][]PointL{star}, false, geomBrush{kind: "solid", color: solid}, 0, nil)
		recs := geomAppend(ground, crdSolidBrush(41, solid.R, solid.G, solid.B), crdSelect(41), crdSelect(stockObjectFlag|8))
		got := geomPlay(t, w, h, append(recs, crdClipPolyFill(ALTERNATE), polyRec(EMR_POLYGON, star...))...)
		if got.RGBAAt(13, 10) != want.RGBAAt(13, 10) {
			t.Errorf("alternate star centre = %v, want hollow ground %v", got.RGBAAt(13, 10), want.RGBAAt(13, 10))
		}
		crdCheck(t, "alternate star", got, want)
	})
	t.Run("winding self-crossing star", func(t *testing.T) {
		_, want := wireGridSeed(w, h, 1)
		geomFillOracle(want, [][]PointL{star}, true, geomBrush{kind: "solid", color: solid}, 0, nil)
		recs := geomAppend(ground, crdSolidBrush(41, solid.R, solid.G, solid.B), crdSelect(41), crdSelect(stockObjectFlag|8))
		got := geomPlay(t, w, h, append(recs, crdClipPolyFill(WINDING), polyRec(EMR_POLYGON, star...))...)
		if got.RGBAAt(13, 10) != solid {
			t.Errorf("winding star centre = %v, want filled %v", got.RGBAAt(13, 10), solid)
		}
		crdCheck(t, "winding star", got, want)
	})
	t.Run("solid polygon follows MASKPENNOT", func(t *testing.T) {
		_, want := wireGridSeed(w, h, 1)
		geomFillOracle(want, [][]PointL{rectRing}, false, geomBrush{kind: "solid", color: solid}, R2_MASKPENNOT, nil)
		recs := geomAppend(ground, crdSolidBrush(41, solid.R, solid.G, solid.B), crdSelect(41), crdSelect(stockObjectFlag|8), crdROP2(R2_MASKPENNOT))
		got := geomPlay(t, w, h, append(recs, polyRec(EMR_POLYGON, rectRing...))...)
		crdCheck(t, "solid MASKPENNOT polygon", got, want)
	})
	t.Run("pattern polygon XOR origin clip", func(t *testing.T) {
		clip := RectL{7, 6, 22, 19}
		org := PointL{X: -2, Y: 3}
		_, want := wireGridSeed(w, h, 1)
		geomFillOracle(want, [][]PointL{rectRing}, false, geomBrush{kind: "pattern", tile: tile, org: org}, R2_XORPEN, geomClipAllow(clip))
		recs := geomAppend(ground, crdBrushPatternRecord(42, tile, false), crdSelect(42), crdSelect(stockObjectFlag|8), crdBrushOrg(org.X, org.Y), clipRectRec(EMR_INTERSECTCLIPRECT, clip), crdROP2(R2_XORPEN))
		got := geomPlay(t, w, h, append(recs, polyRec(EMR_POLYGON, rectRing...))...)
		crdCheck(t, "pattern XOR clipped polygon", got, want)
	})
	t.Run("null brush guard leaves ground untouched", func(t *testing.T) {
		_, want := wireGridSeed(w, h, 1)
		recs := geomAppend(ground, wireNullBrush(45), crdSelect(45), crdSelect(stockObjectFlag|8))
		got := geomPlay(t, w, h, append(recs, polyRec(EMR_POLYGON, star...))...)
		crdCheck(t, "null brush and pen", got, want)
	})
	t.Run("null brush still strokes outline", func(t *testing.T) {
		_, want := wireGridSeed(w, h, 1)
		ring := append(append([]PointL(nil), rectRing...), rectRing[0])
		edges := make([][2]PointL, len(ring)-1)
		for i := range edges {
			edges[i] = [2]PointL{ring[i], ring[i+1]}
		}
		geomStrokeAxisOracle(t, want, edges, penBlue, func(int, int) bool { return true })
		recs := geomAppend(ground, wireNullBrush(45), crdSelect(45), crdPen(46, 2, penBlue.R, penBlue.G, penBlue.B), crdSelect(46))
		got := geomPlay(t, w, h, append(recs, polyRec(EMR_POLYGON, rectRing...))...)
		crdCheck(t, "outlined polygon with null brush", got, want)
	})
}

func TestClipRasterDIRECTWirePathFillAndStroke(t *testing.T) {
	const w, h = 26, 22
	ground, _ := wireGridSeed(w, h, 1)
	fillGreen := crdColor(63, 173, 19, 255)
	penBlue := crdColor(29, 117, 211, 255)
	outer := []PointL{{4, 3}, {21, 3}, {21, 19}, {4, 19}}
	innerSame := []PointL{{8, 7}, {16, 7}, {16, 15}, {8, 15}}
	innerReverse := []PointL{{8, 7}, {8, 15}, {16, 15}, {16, 7}}
	triangleOpen := []PointL{{3, 3}, {19, 3}, {3, 17}}
	rectPath := []PointL{{6, 5}, {20, 5}, {20, 17}, {6, 17}}

	for _, tc := range []struct {
		name    string
		mode    uint32
		inner   []PointL
		winding bool
	}{
		{"winding nested same direction solid", WINDING, innerSame, true},
		{"winding reverse inner leaves hole", WINDING, innerReverse, true},
		{"alternate nested same direction leaves hole", ALTERNATE, innerSame, false},
		{"alternate reverse inner also leaves hole", ALTERNATE, innerReverse, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, want := wireGridSeed(w, h, 1)
			geomFillOracle(want, [][]PointL{outer, tc.inner}, tc.winding, geomBrush{kind: "solid", color: fillGreen}, 0, nil)
			recs := geomAppend(ground, crdSolidBrush(41, fillGreen.R, fillGreen.G, fillGreen.B), crdSelect(41), crdSelect(stockObjectFlag|8), crdClipPolyFill(tc.mode), rawRec(EMR_BEGINPATH, nil))
			recs = append(recs, geomFigure(outer, true)...)
			recs = append(recs, geomFigure(tc.inner, true)...)
			recs = append(recs, rawRec(EMR_ENDPATH, nil), emfRec(EMR_FILLPATH, make([]byte, 16)))
			got := geomPlay(t, w, h, recs...)
			crdCheck(t, tc.name, got, want)
		})
	}

	t.Run("pattern XOR clipped winding hole", func(t *testing.T) {
		clip := RectL{6, 4, 19, 20}
		org := PointL{X: -2, Y: 3}
		tile := [][][3]byte{
			{{17, 227, 117}, {39, 43, 173}, {227, 13, 61}},
			{{111, 37, 209}, {63, 173, 19}, {29, 117, 211}},
		}
		_, want := wireGridSeed(w, h, 1)
		geomFillOracle(want, [][]PointL{outer, innerReverse}, true, geomBrush{kind: "pattern", tile: tile, org: org}, R2_XORPEN, geomClipAllow(clip))
		recs := geomAppend(ground, crdBrushPatternRecord(42, tile, false), crdSelect(42), crdSelect(stockObjectFlag|8), crdBrushOrg(org.X, org.Y), clipRectRec(EMR_INTERSECTCLIPRECT, clip), crdROP2(R2_XORPEN), crdClipPolyFill(WINDING), rawRec(EMR_BEGINPATH, nil))
		recs = append(recs, geomFigure(outer, true)...)
		recs = append(recs, geomFigure(innerReverse, true)...)
		recs = append(recs, rawRec(EMR_ENDPATH, nil), emfRec(EMR_FILLPATH, make([]byte, 16)))
		got := geomPlay(t, w, h, recs...)
		crdCheck(t, "pattern XOR winding hole", got, want)
	})

	t.Run("null brush leaves nested path untouched", func(t *testing.T) {
		_, want := wireGridSeed(w, h, 1)
		recs := geomAppend(ground, wireNullBrush(45), crdSelect(45), crdSelect(stockObjectFlag|8), crdClipPolyFill(WINDING), rawRec(EMR_BEGINPATH, nil))
		recs = append(recs, geomFigure(outer, true)...)
		recs = append(recs, geomFigure(innerReverse, true)...)
		recs = append(recs, rawRec(EMR_ENDPATH, nil), emfRec(EMR_FILLPATH, make([]byte, 16)))
		got := geomPlay(t, w, h, recs...)
		crdCheck(t, "null brush path fill", got, want)
	})

	t.Run("null brush still strokes stroke-and-fill path", func(t *testing.T) {
		_, want := wireGridSeed(w, h, 1)
		ring := append(append([]PointL(nil), rectPath...), rectPath[0])
		outline := make([][2]PointL, len(ring)-1)
		for i := range outline {
			outline[i] = [2]PointL{ring[i], ring[i+1]}
		}
		geomStrokeAxisOracle(t, want, outline, penBlue, func(int, int) bool { return true })
		recs := geomAppend(ground, wireNullBrush(45), crdSelect(45), crdPen(46, 2, penBlue.R, penBlue.G, penBlue.B), crdSelect(46), rawRec(EMR_BEGINPATH, nil))
		recs = append(recs, geomFigure(rectPath, true)...)
		recs = append(recs, rawRec(EMR_ENDPATH, nil), emfRec(EMR_STROKEANDFILLPATH, make([]byte, 16)))
		got := geomPlay(t, w, h, recs...)
		crdCheck(t, "null brush outline only", got, want)
	})

	t.Run("unclosed filled figure and cleared pending", func(t *testing.T) {
		_, want := wireGridSeed(w, h, 1)
		geomFillOracle(want, [][]PointL{triangleOpen}, false, geomBrush{kind: "solid", color: fillGreen}, 0, nil)
		recs := geomAppend(ground, crdSolidBrush(41, fillGreen.R, fillGreen.G, fillGreen.B), crdSelect(41), crdSelect(stockObjectFlag|8), rawRec(EMR_BEGINPATH, nil))
		recs = append(recs, geomFigure(triangleOpen, false)...)
		// ENDPATH keeps the path pending; FILLPATH consumes it. The second
		// fill has no pending geometry and must leave the image unchanged.
		recs = append(recs, rawRec(EMR_ENDPATH, nil), emfRec(EMR_FILLPATH, make([]byte, 16)), emfRec(EMR_FILLPATH, make([]byte, 16)))
		got := geomPlay(t, w, h, recs...)
		crdCheck(t, "unclosed triangle fill once", got, want)
	})

	t.Run("abort clears pending path", func(t *testing.T) {
		_, want := wireGridSeed(w, h, 1)
		recs := geomAppend(ground, crdSolidBrush(41, fillGreen.R, fillGreen.G, fillGreen.B), crdSelect(41), crdSelect(stockObjectFlag|8), rawRec(EMR_BEGINPATH, nil))
		recs = append(recs, geomFigure(triangleOpen, true)...)
		recs = append(recs, rawRec(EMR_ABORTPATH, nil), emfRec(EMR_FILLPATH, make([]byte, 16)), emfRec(EMR_STROKEPATH, make([]byte, 16)))
		got := geomPlay(t, w, h, recs...)
		crdCheck(t, "aborted fill and stroke", got, want)
	})

	ring := append(append([]PointL(nil), rectPath...), rectPath[0])
	edges := make([][2]PointL, len(ring)-1)
	for i := range edges {
		edges[i] = [2]PointL{ring[i], ring[i+1]}
	}
	for _, tc := range []struct {
		name    string
		record  uint32
		fill    bool
		stroke  bool
		address string
	}{
		{"fill path does not stroke selected pen", EMR_FILLPATH, true, false, "fill only"},
		{"stroke path does not fill selected brush", EMR_STROKEPATH, false, true, "stroke only"},
		{"stroke and fill uses fill then stroke order", EMR_STROKEANDFILLPATH, true, true, "fill then stroke"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, want := wireGridSeed(w, h, 1)
			if tc.fill {
				geomFillOracle(want, [][]PointL{rectPath}, false, geomBrush{kind: "solid", color: fillGreen}, 0, nil)
			}
			if tc.stroke {
				geomStrokeAxisOracle(t, want, edges, penBlue, func(int, int) bool { return true })
			}
			recs := geomAppend(ground, crdSolidBrush(41, fillGreen.R, fillGreen.G, fillGreen.B), crdSelect(41), crdPen(46, 2, penBlue.R, penBlue.G, penBlue.B), crdSelect(46), rawRec(EMR_BEGINPATH, nil))
			recs = append(recs, geomFigure(rectPath, true)...)
			recs = append(recs, rawRec(EMR_ENDPATH, nil), emfRec(tc.record, make([]byte, 16)))
			got := geomPlay(t, w, h, recs...)
			crdCheck(t, tc.address, got, want)
		})
	}

	t.Run("stroke path does not close unclosed tail", func(t *testing.T) {
		_, want := wireGridSeed(w, h, 1)
		a, b, c := PointL{X: 6, Y: 5}, PointL{X: 18, Y: 5}, PointL{X: 18, Y: 17}
		geomStrokeAxisOracle(t, want, [][2]PointL{{a, b}, {b, c}}, penBlue, func(int, int) bool { return true })
		recs := geomAppend(ground, crdSolidBrush(41, fillGreen.R, fillGreen.G, fillGreen.B), crdSelect(41), crdPen(46, 2, penBlue.R, penBlue.G, penBlue.B), crdSelect(46), rawRec(EMR_BEGINPATH, nil))
		recs = append(recs, geomFigure([]PointL{a, b, c}, false)...)
		recs = append(recs, rawRec(EMR_ENDPATH, nil), emfRec(EMR_STROKEPATH, make([]byte, 16)))
		got := geomPlay(t, w, h, recs...)
		crdCheck(t, "unclosed right-angle outline", got, want)
	})

	t.Run("line to outside path inks immediately and abort discards pending leg", func(t *testing.T) {
		_, want := wireGridSeed(w, h, 1)
		geomStrokeAxisOracle(t, want, [][2]PointL{{{4, 4}, {19, 4}}}, penBlue, func(int, int) bool { return true })
		recs := geomAppend(ground, crdPen(46, 2, penBlue.R, penBlue.G, penBlue.B), crdSelect(46), crdMoveTo(PointL{X: 4, Y: 4}), crdLineTo(PointL{X: 19, Y: 4}), rawRec(EMR_BEGINPATH, nil), crdMoveTo(PointL{X: 6, Y: 12}), crdLineTo(PointL{X: 21, Y: 12}), rawRec(EMR_ABORTPATH, nil), emfRec(EMR_STROKEPATH, make([]byte, 16)))
		got := geomPlay(t, w, h, recs...)
		crdCheck(t, "immediate line only", got, want)
	})
}
