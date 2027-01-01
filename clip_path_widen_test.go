package emf

import (
	"encoding/binary"
	"image"
	"testing"
)

func cpPlay(t *testing.T, e *EMF, recs ...[]byte) {
	t.Helper()
	for i, rec := range recs {
		if len(rec) < 8 {
			t.Fatalf("record[%d] length=%d, want >= 8", i, len(rec))
		}
		typ := binary.LittleEndian.Uint32(rec[0:4])
		if err := e.playRecord(typ, rec); err != nil {
			t.Fatalf("record[%d] %s: %v", i, RecordName(typ), err)
		}
	}
	if ds := e.Diagnostics(); len(ds) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", ds)
	}
}

func cpWhite(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	crdPaint(img, crdColor(255, 255, 255, 255))
	return img
}

func cpLinePath(pts ...PointL) [][]byte {
	recs := [][]byte{rawRec(EMR_BEGINPATH, nil)}
	if len(pts) == 0 {
		return recs
	}
	recs = append(recs, crdMoveTo(pts[0]))
	for _, p := range pts[1:] {
		recs = append(recs, crdLineTo(p))
	}
	return recs
}

func cpFillPathRec() []byte {
	return emfRec(EMR_FILLPATH, make([]byte, 16))
}

func cpStrokePathRec() []byte {
	return emfRec(EMR_STROKEPATH, make([]byte, 16))
}

func cpStrokeAndFillPathRec() []byte {
	return emfRec(EMR_STROKEANDFILLPATH, make([]byte, 16))
}

// cpNeedQuads checks that got is a sequence of closed quads, one per four
// oracle corners in want, each encoded as Move + 3 points + Close.
func cpNeedQuads(t *testing.T, label string, got []pathPoint, want []PointL) {
	t.Helper()
	if len(want)%4 != 0 {
		t.Fatalf("%s: oracle quads malformed: %d corners", label, len(want))
	}
	n := len(want) / 4
	if len(got) != n*5 {
		t.Fatalf("%s: path points=%d, want %d: %+v", label, len(got), n*5, got)
	}
	for q := 0; q < n; q++ {
		for c := 0; c < 4; c++ {
			gotIdx := q*5 + c
			g := got[gotIdx]
			w := want[q*4+c]
			if g.P != w {
				t.Fatalf("%s: quad[%d] corner[%d].P=%v, want %v", label, q, c, g.P, w)
			}
			if g.Move != (c == 0) || g.Close || g.Curve || g.C1 != (PointL{}) || g.C2 != (PointL{}) {
				t.Fatalf("%s: quad[%d] corner[%d]=%+v has wrong flags/controls", label, q, c, g)
			}
		}
		if cl := got[q*5+4]; !cl.Close || cl.Move || cl.Curve || cl.P != (PointL{}) {
			t.Fatalf("%s: quad[%d] closing point=%+v, want Close", label, q, cl)
		}
	}
}

func cpNeedState(t *testing.T, e *EMF, widened, inPath bool, pts int) {
	t.Helper()
	if e.dc.path.widened != widened || e.dc.inPath != inPath || len(e.dc.path.pts) != pts {
		t.Fatalf("path state widened=%v inPath=%v pts=%d, want widened=%v inPath=%v pts=%d",
			e.dc.path.widened, e.dc.inPath, len(e.dc.path.pts), widened, inPath, pts)
	}
}

// cpWidenStraight records a BEGINPATH...ENDPATH polyline and widens it with a
// legacy pen of the requested width (or the stock NULL pen).
func cpWidenStraight(t *testing.T, width int32, nullPen bool, pts ...PointL) (*RasterDevice, *EMF, *image.RGBA) {
	t.Helper()
	dev, e, img := regionHarness(t, 80, 80, 1)
	if nullPen {
		cpPlay(t, e, hxNullPen())
	} else {
		cpPlay(t, e, crdPen(42, width, 9, 9, 9), crdSelect(42))
	}
	recs := cpLinePath(pts...)
	recs = append(recs, rawRec(EMR_ENDPATH, nil), rawRec(EMR_WIDENPATH, nil))
	cpPlay(t, e, recs...)
	return dev, e, img
}

func TestClipPathWidenPointSet(t *testing.T) {
	const width4 = int32(4)

	t.Run("horizontal width 4", func(t *testing.T) {
		_, e, _ := cpWidenStraight(t, width4, false, PointL{10, 10}, PointL{40, 10})
		if e.dc.inPath {
			t.Fatal("WIDENPATH must not leave inPath set after ENDPATH")
		}
		cpNeedState(t, e, true, false, 5)
		cpNeedQuads(t, "horizontal", e.dc.path.pts, []PointL{{10, 12}, {40, 12}, {40, 8}, {10, 8}})
	})

	t.Run("vertical width 4", func(t *testing.T) {
		_, e, _ := cpWidenStraight(t, width4, false, PointL{40, 10}, PointL{40, 40})
		cpNeedState(t, e, true, false, 5)
		cpNeedQuads(t, "vertical", e.dc.path.pts, []PointL{{38, 10}, {38, 40}, {42, 40}, {42, 10}})
	})

	t.Run("width 1 truncates toward zero", func(t *testing.T) {
		_, e, _ := cpWidenStraight(t, 1, false, PointL{10, 10}, PointL{40, 10})
		cpNeedState(t, e, true, false, 5)
		cpNeedQuads(t, "width1", e.dc.path.pts, []PointL{{10, 10}, {40, 10}, {40, 9}, {10, 9}})
	})

	t.Run("null pen widens with unit width", func(t *testing.T) {
		_, e, _ := cpWidenStraight(t, 0, true, PointL{10, 10}, PointL{40, 10})
		if e.dc.hasPen() {
			t.Fatal("harness pen should be NULL")
		}
		if w := e.dc.penWidth(); w != 1 {
			t.Fatalf("NULL pen width=%v, want 1", w)
		}
		cpNeedState(t, e, true, false, 5)
		cpNeedQuads(t, "null pen", e.dc.path.pts, []PointL{{10, 10}, {40, 10}, {40, 9}, {10, 9}})
	})

	t.Run("two segments produce two disjoint closed quads", func(t *testing.T) {
		_, e, _ := cpWidenStraight(t, width4, false, PointL{10, 10}, PointL{40, 10}, PointL{40, 40})
		cpNeedState(t, e, true, false, 10)
		cpNeedQuads(t, "two segments", e.dc.path.pts, []PointL{
			{10, 12}, {40, 12}, {40, 8}, {10, 8},
			{38, 10}, {38, 40}, {42, 40}, {42, 10},
		})
	})

	t.Run("closed figure includes closing segment", func(t *testing.T) {
		_, e, _ := regionHarness(t, 80, 80, 1)
		cpPlay(t, e,
			crdPen(42, 2, 9, 9, 9), crdSelect(42),
			rawRec(EMR_BEGINPATH, nil),
			crdMoveTo(PointL{10, 10}), crdLineTo(PointL{20, 10}), crdLineTo(PointL{20, 20}),
			rawRec(EMR_CLOSEFIGURE, nil),
			rawRec(EMR_ENDPATH, nil),
			rawRec(EMR_WIDENPATH, nil),
		)
		cpNeedState(t, e, true, false, 15)
		cpNeedQuads(t, "closed rect", e.dc.path.pts, []PointL{
			{10, 11}, {20, 11}, {20, 9}, {10, 9},
			{19, 10}, {19, 20}, {21, 20}, {21, 10},
			{20, 19}, {10, 9}, {9, 10}, {19, 20},
		})
	})

	t.Run("empty path becomes widened empty", func(t *testing.T) {
		_, e, _ := cpWidenStraight(t, width4, false)
		cpNeedState(t, e, true, false, 0)
	})

	t.Run("zero length segments are skipped", func(t *testing.T) {
		_, e, _ := cpWidenStraight(t, width4, false, PointL{10, 10}, PointL{10, 10}, PointL{40, 10})
		cpNeedState(t, e, true, false, 5)
		cpNeedQuads(t, "zero length", e.dc.path.pts, []PointL{{10, 12}, {40, 12}, {40, 8}, {10, 8}})
	})

	t.Run("MaxPathPoints truncates whole quads", func(t *testing.T) {
		_, e, _ := regionHarness(t, 80, 80, 1)
		e.opts.Limits.MaxPathPoints = 10
		cpPlay(t, e,
			crdPen(42, width4, 9, 9, 9), crdSelect(42),
			rawRec(EMR_BEGINPATH, nil),
			crdMoveTo(PointL{10, 10}), crdLineTo(PointL{40, 10}), crdLineTo(PointL{40, 40}), crdLineTo(PointL{10, 40}),
			rawRec(EMR_ENDPATH, nil),
			rawRec(EMR_WIDENPATH, nil),
		)
		cpNeedState(t, e, true, false, 10)
		cpNeedQuads(t, "truncated", e.dc.path.pts, []PointL{
			{10, 12}, {40, 12}, {40, 8}, {10, 8},
			{38, 10}, {38, 40}, {42, 40}, {42, 10},
		})
	})

	t.Run("MaxPathPoints below one quad widens to empty", func(t *testing.T) {
		_, e, _ := regionHarness(t, 80, 80, 1)
		e.opts.Limits.MaxPathPoints = 4
		cpPlay(t, e,
			crdPen(42, width4, 9, 9, 9), crdSelect(42),
			rawRec(EMR_BEGINPATH, nil),
			crdMoveTo(PointL{10, 10}), crdLineTo(PointL{40, 10}), crdLineTo(PointL{40, 40}), crdLineTo(PointL{10, 40}),
			rawRec(EMR_ENDPATH, nil),
			rawRec(EMR_WIDENPATH, nil),
		)
		cpNeedState(t, e, true, false, 0)
	})
}

// cpClosedFigureLen mirrors appendFigure's trailing-duplicate removal for a
// closed polygon that starts and ends at the same corner.
func cpClosedFigureLen(poly []PointL) int {
	for len(poly) > 1 && poly[len(poly)-1] == poly[0] {
		poly = poly[:len(poly)-1]
	}
	return len(poly) + 1
}

// cpWidenedInPath returns a DC with inPath still active and a widened quad
// already installed, so appended records must drop the widened marker.
func cpWidenedInPath(t *testing.T) (*RasterDevice, *EMF, *image.RGBA) {
	t.Helper()
	dev, e, img := regionHarness(t, 80, 80, 1)
	cpPlay(t, e,
		crdPen(42, 4, 9, 9, 9), crdSelect(42), crdClipPolyFill(ALTERNATE),
		rawRec(EMR_BEGINPATH, nil),
		crdMoveTo(PointL{10, 10}), crdLineTo(PointL{40, 10}),
		rawRec(EMR_WIDENPATH, nil),
	)
	if e.dc.polyFillMode != ALTERNATE {
		t.Fatalf("polyFillMode=%d, want ALTERNATE", e.dc.polyFillMode)
	}
	cpNeedState(t, e, true, true, 5)
	cpNeedQuads(t, "initial", e.dc.path.pts, []PointL{{10, 12}, {40, 12}, {40, 8}, {10, 8}})
	if e.dc.current != (PointL{40, 10}) {
		t.Fatalf("current=%v, want {40,10}", e.dc.current)
	}
	return dev, e, img
}

func TestClipPathInPathAppendsClearWidened(t *testing.T) {
	wantQuads := []PointL{{10, 12}, {40, 12}, {40, 8}, {10, 8}}

	t.Run("MOVETOEX", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, crdMoveTo(PointL{5, 6}))
		cpNeedState(t, e, false, true, 6)
		if last := e.dc.path.pts[5]; !last.Move || last.P != (PointL{5, 6}) {
			t.Fatalf("appended point=%+v", last)
		}
	})

	t.Run("LINETO", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, crdLineTo(PointL{45, 20}))
		cpNeedState(t, e, false, true, 6)
		if last := e.dc.path.pts[5]; last.Move || last.Close || last.Curve || last.P != (PointL{45, 20}) {
			t.Fatalf("appended point=%+v", last)
		}
	})

	t.Run("CLOSEFIGURE", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, rawRec(EMR_CLOSEFIGURE, nil))
		cpNeedState(t, e, false, true, 6)
		if last := e.dc.path.pts[5]; !last.Close {
			t.Fatalf("appended point=%+v", last)
		}
	})

	t.Run("relative POLYBEZIERTO", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, polyRec(EMR_POLYBEZIERTO, PointL{45, 5}, PointL{50, 10}, PointL{45, 20}))
		cpNeedState(t, e, false, true, 6)
		last := e.dc.path.pts[5]
		if !last.Curve || last.C1 != (PointL{45, 5}) || last.C2 != (PointL{50, 10}) || last.P != (PointL{45, 20}) {
			t.Fatalf("curve point=%+v", last)
		}
		if e.dc.current != (PointL{45, 20}) {
			t.Fatalf("current=%v, want {45,20}", e.dc.current)
		}
	})

	t.Run("RECTANGLE", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		r := RectL{50, 50, 70, 60}
		cpPlay(t, e, crdRect(r))
		cpNeedState(t, e, false, true, 10)
		want := []pathPoint{
			{Move: true, P: PointL{50, 50}},
			{P: PointL{70, 50}},
			{P: PointL{70, 60}},
			{P: PointL{50, 60}},
			{Close: true},
		}
		for i, w := range want {
			got := e.dc.path.pts[5+i]
			if got.Move != w.Move || got.Close != w.Close || got.Curve || got.P != w.P {
				t.Fatalf("rectangle point[%d]=%+v, want %+v", i, got, w)
			}
		}
	})

	t.Run("ELLIPSE", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		r := RectL{50, 50, 70, 60}
		cpPlay(t, e, emfRec(EMR_ELLIPSE, rectBody(r)))
		poly := ellipsePolygon(r, 72)
		cpNeedState(t, e, false, true, 5+cpClosedFigureLen(poly))
		if first := e.dc.path.pts[5]; !first.Move || first.P != poly[0] {
			t.Fatalf("ellipse first point=%+v, want Move %v", first, poly[0])
		}
		if last := e.dc.path.pts[len(e.dc.path.pts)-1]; !last.Close {
			t.Fatalf("ellipse last point=%+v, want Close", last)
		}
	})

	t.Run("ROUNDRECT", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		r := RectL{50, 50, 70, 60}
		c := SizeL{CX: 8, CY: 6}
		cpPlay(t, e, emfRec(EMR_ROUNDRECT, bCat(rectBody(r), bI32(c.CX), bI32(c.CY))))
		poly := roundRectPolygon(r, c)
		cpNeedState(t, e, false, true, 5+cpClosedFigureLen(poly))
		if first := e.dc.path.pts[5]; !first.Move || first.P != poly[0] {
			t.Fatalf("roundrect first point=%+v, want Move %v", first, poly[0])
		}
		if last := e.dc.path.pts[len(e.dc.path.pts)-1]; !last.Close {
			t.Fatalf("roundrect last point=%+v, want Close", last)
		}
	})

	box := RectL{50, 50, 80, 80}
	start := PointL{80, 65}
	end := PointL{65, 80}

	t.Run("PIE", func(t *testing.T) {
		_, e, img := cpWidenedInPath(t)
		cpPlay(t, e, emfRec(EMR_PIE, arcBody(box, start, end)))
		if e.dc.path.widened || !e.dc.inPath || len(e.dc.path.pts) <= 6 {
			t.Fatalf("widened=%v inPath=%v pts=%d", e.dc.path.widened, e.dc.inPath, len(e.dc.path.pts))
		}
		if first := e.dc.path.pts[5]; !first.Move || first.P != (PointL{65, 65}) {
			t.Fatalf("pie first point=%+v, want Move {65,65}", first)
		}
		if last := e.dc.path.pts[len(e.dc.path.pts)-1]; !last.Close {
			t.Fatalf("pie last point=%+v, want Close", last)
		}
		crdCheck(t, "PIE in path drew pixels", img, cpWhite(80, 80))
	})

	t.Run("CHORD", func(t *testing.T) {
		_, e, img := cpWidenedInPath(t)
		cpPlay(t, e, emfRec(EMR_CHORD, arcBody(box, start, end)))
		if e.dc.path.widened || !e.dc.inPath || len(e.dc.path.pts) <= 6 {
			t.Fatalf("widened=%v inPath=%v pts=%d", e.dc.path.widened, e.dc.inPath, len(e.dc.path.pts))
		}
		if first := e.dc.path.pts[5]; !first.Move || first.P != start {
			t.Fatalf("chord first point=%+v, want Move %v", first, start)
		}
		if last := e.dc.path.pts[len(e.dc.path.pts)-1]; !last.Close {
			t.Fatalf("chord last point=%+v, want Close", last)
		}
		crdCheck(t, "CHORD in path drew pixels", img, cpWhite(80, 80))
	})

	t.Run("ARC", func(t *testing.T) {
		_, e, img := cpWidenedInPath(t)
		cpPlay(t, e, emfRec(EMR_ARC, arcBody(box, start, end)))
		if e.dc.path.widened || !e.dc.inPath || len(e.dc.path.pts) <= 6 {
			t.Fatalf("widened=%v inPath=%v pts=%d", e.dc.path.widened, e.dc.inPath, len(e.dc.path.pts))
		}
		if first := e.dc.path.pts[5]; !first.Move || first.P != start {
			t.Fatalf("arc first point=%+v, want Move %v", first, start)
		}
		if last := e.dc.path.pts[len(e.dc.path.pts)-1]; last.Close {
			t.Fatalf("arc last point=%+v must stay open", last)
		}
		crdCheck(t, "ARC in path drew pixels", img, cpWhite(80, 80))
	})

	t.Run("ARCTO starts from current position", func(t *testing.T) {
		_, e, img := cpWidenedInPath(t)
		cpPlay(t, e, emfRec(EMR_ARCTO, arcBody(box, start, end)))
		if e.dc.path.widened || !e.dc.inPath || len(e.dc.path.pts) <= 7 {
			t.Fatalf("widened=%v inPath=%v pts=%d", e.dc.path.widened, e.dc.inPath, len(e.dc.path.pts))
		}
		if p := e.dc.path.pts[5]; !p.Move || p.P != (PointL{40, 10}) {
			t.Fatalf("arcto move=%+v, want Move {40,10}", p)
		}
		if p := e.dc.path.pts[6]; p.Move || p.Close || p.P != start {
			t.Fatalf("arcto first arc point=%+v, want %v", p, start)
		}
		if last := e.dc.path.pts[len(e.dc.path.pts)-1]; last.Close {
			t.Fatalf("arcto last point=%+v must stay open", last)
		}
		crdCheck(t, "ARCTO in path drew pixels", img, cpWhite(80, 80))
	})

	t.Run("ANGLEARC starts from current position", func(t *testing.T) {
		_, e, img := cpWidenedInPath(t)
		cpPlay(t, e, emfRec(EMR_ANGLEARC, angleArcBody(PointL{65, 65}, 15, 0, 90)))
		if e.dc.path.widened || !e.dc.inPath || len(e.dc.path.pts) <= 7 {
			t.Fatalf("widened=%v inPath=%v pts=%d", e.dc.path.widened, e.dc.inPath, len(e.dc.path.pts))
		}
		if p := e.dc.path.pts[5]; !p.Move || p.P != (PointL{40, 10}) {
			t.Fatalf("anglearc move=%+v, want Move {40,10}", p)
		}
		if p := e.dc.path.pts[6]; p.Move || p.Close || p.P != (PointL{80, 65}) {
			t.Fatalf("anglearc first arc point=%+v, want {80,65}", p)
		}
		if last := e.dc.path.pts[len(e.dc.path.pts)-1]; last.Close {
			t.Fatalf("anglearc last point=%+v must stay open", last)
		}
		crdCheck(t, "ANGLEARC in path drew pixels", img, cpWhite(80, 80))
	})

	tri := []PointL{{50, 50}, {70, 50}, {60, 70}}

	t.Run("POLYGON", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, polyRec(EMR_POLYGON, tri...))
		cpNeedState(t, e, false, true, 9)
		if p := e.dc.path.pts[5]; !p.Move || p.P != tri[0] {
			t.Fatalf("polygon first=%+v", p)
		}
		if p := e.dc.path.pts[6]; p.Move || p.Close || p.P != tri[1] {
			t.Fatalf("polygon second=%+v", p)
		}
		if p := e.dc.path.pts[7]; p.Move || p.Close || p.P != tri[2] {
			t.Fatalf("polygon third=%+v", p)
		}
		if p := e.dc.path.pts[8]; !p.Close {
			t.Fatalf("polygon last=%+v, want Close", p)
		}
	})

	t.Run("POLYLINE", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, polyRec(EMR_POLYLINE, tri...))
		cpNeedState(t, e, false, true, 8)
		if p := e.dc.path.pts[5]; !p.Move || p.P != tri[0] {
			t.Fatalf("polyline first=%+v", p)
		}
		if p := e.dc.path.pts[7]; p.Move || p.Close || p.P != tri[2] {
			t.Fatalf("polyline last=%+v", p)
		}
	})

	t.Run("POLYGON16", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, polyRec16(EMR_POLYGON16, tri...))
		cpNeedState(t, e, false, true, 9)
		if p := e.dc.path.pts[5]; !p.Move || p.P != tri[0] {
			t.Fatalf("polygon16 first=%+v", p)
		}
		if p := e.dc.path.pts[8]; !p.Close {
			t.Fatalf("polygon16 last=%+v, want Close", p)
		}
	})

	t.Run("POLYLINE16", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, polyRec16(EMR_POLYLINE16, tri...))
		cpNeedState(t, e, false, true, 8)
		if p := e.dc.path.pts[5]; !p.Move || p.P != tri[0] {
			t.Fatalf("polyline16 first=%+v", p)
		}
		if p := e.dc.path.pts[7]; p.Move || p.Close || p.P != tri[2] {
			t.Fatalf("polyline16 last=%+v", p)
		}
	})

	tri2 := []PointL{{5, 5}, {20, 5}, {10, 20}}
	all := append(append([]PointL(nil), tri...), tri2...)

	t.Run("POLYPOLYGON", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, polyPolyRec(EMR_POLYPOLYGON, []int{3, 3}, false, all...))
		cpNeedState(t, e, false, true, 13)
		if p := e.dc.path.pts[5]; !p.Move || p.P != tri[0] {
			t.Fatalf("group1 first=%+v", p)
		}
		if p := e.dc.path.pts[8]; !p.Close {
			t.Fatalf("group1 last=%+v, want Close", p)
		}
		if p := e.dc.path.pts[9]; !p.Move || p.P != tri2[0] {
			t.Fatalf("group2 first=%+v", p)
		}
		if p := e.dc.path.pts[12]; !p.Close {
			t.Fatalf("group2 last=%+v, want Close", p)
		}
	})

	t.Run("POLYPOLYLINE", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, polyPolyRec(EMR_POLYPOLYLINE, []int{3, 3}, false, all...))
		cpNeedState(t, e, false, true, 11)
		if p := e.dc.path.pts[5]; !p.Move || p.P != tri[0] {
			t.Fatalf("group1 first=%+v", p)
		}
		if p := e.dc.path.pts[7]; p.Move || p.Close || p.P != tri[2] {
			t.Fatalf("group1 last=%+v", p)
		}
		if p := e.dc.path.pts[8]; !p.Move || p.P != tri2[0] {
			t.Fatalf("group2 first=%+v", p)
		}
		if p := e.dc.path.pts[10]; p.Move || p.Close || p.P != tri2[2] {
			t.Fatalf("group2 last=%+v", p)
		}
	})

	for _, tc := range []struct {
		name  string
		short bool
		typ   uint32
	}{
		{"POLYDRAW MOVETO", false, EMR_POLYDRAW},
		{"POLYDRAW16 MOVETO", true, EMR_POLYDRAW16},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, e, img := cpWidenedInPath(t)
			cpPlay(t, e, polyDrawRec(tc.typ, tc.short, []PointL{{3, 4}}, []byte{0x06}))
			cpNeedState(t, e, false, true, 6)
			if p := e.dc.path.pts[5]; !p.Move || p.Close || p.Curve || p.P != (PointL{3, 4}) {
				t.Fatalf("appended point=%+v", p)
			}
			if e.dc.current != (PointL{3, 4}) {
				t.Fatalf("current=%v, want {3,4}", e.dc.current)
			}
			crdCheck(t, "POLYDRAW MOVETO drew pixels", img, cpWhite(80, 80))
		})
	}

	t.Run("drawing records on a full path still drop widened marker", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		e.dc.path.limit = len(e.dc.path.pts)
		cpPlay(t, e, crdMoveTo(PointL{5, 6}), crdLineTo(PointL{7, 8}), rawRec(EMR_CLOSEFIGURE, nil))
		cpNeedState(t, e, false, true, 5)
		cpNeedQuads(t, "full path geometry unchanged", e.dc.path.pts, wantQuads)
	})

	t.Run("FLATTENPATH drops widened marker", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, rawRec(EMR_FLATTENPATH, nil))
		cpNeedState(t, e, false, true, 5)
		cpNeedQuads(t, "flattened", e.dc.path.pts, wantQuads)
	})

	t.Run("SETPIXELV draws immediately and keeps widened path", func(t *testing.T) {
		_, e, img := cpWidenedInPath(t)
		cpPlay(t, e, emfRec(EMR_SETPIXELV, bCat(bI32(5), bI32(6), []byte{200, 30, 40, 0})))
		cpNeedState(t, e, true, true, 5)
		cpNeedQuads(t, "after SETPIXELV", e.dc.path.pts, wantQuads)
		if got, want := img.RGBAAt(5, 6), crdColor(200, 30, 40, 255); got != want {
			t.Fatalf("pixel(5,6)=%v, want %v", got, want)
		}
	})
}

func TestClipPathEndAndAbortState(t *testing.T) {
	wantQuads := []PointL{{10, 12}, {40, 12}, {40, 8}, {10, 8}}

	t.Run("ENDPATH keeps widened path pending", func(t *testing.T) {
		_, e, img := cpWidenedInPath(t)
		cpPlay(t, e, rawRec(EMR_ENDPATH, nil))
		cpNeedState(t, e, true, false, 5)
		cpNeedQuads(t, "pending", e.dc.path.pts, wantQuads)
		if e.dc.polyFillMode != ALTERNATE {
			t.Fatalf("polyFillMode=%d, want ALTERNATE", e.dc.polyFillMode)
		}
		if e.dc.pathFillEvenOdd() {
			t.Fatal("widened path must be filled nonzero even under ALTERNATE")
		}
		crdCheck(t, "ENDPATH alone drew pixels", img, cpWhite(80, 80))
	})

	t.Run("ABORTPATH clears widened path", func(t *testing.T) {
		_, e, img := cpWidenedInPath(t)
		cpPlay(t, e, rawRec(EMR_ABORTPATH, nil))
		cpNeedState(t, e, false, false, 0)
		crdCheck(t, "ABORTPATH drew pixels", img, cpWhite(80, 80))
	})

	t.Run("pathFillEvenOdd only treats non-widened ALTERNATE as even-odd", func(t *testing.T) {
		_, e, _ := regionHarness(t, 80, 80, 1)
		cpPlay(t, e,
			crdPen(42, 4, 9, 9, 9), crdSelect(42), crdClipPolyFill(ALTERNATE),
			rawRec(EMR_BEGINPATH, nil), crdMoveTo(PointL{10, 10}), crdLineTo(PointL{40, 10}),
			rawRec(EMR_ENDPATH, nil),
		)
		if !e.dc.pathFillEvenOdd() {
			t.Fatal("non-widened ALTERNATE must use even-odd")
		}
		cpPlay(t, e, rawRec(EMR_WIDENPATH, nil))
		if e.dc.pathFillEvenOdd() {
			t.Fatal("widened ALTERNATE must use nonzero")
		}
		cpPlay(t, e, crdClipPolyFill(WINDING))
		if e.dc.pathFillEvenOdd() {
			t.Fatal("WINDING must never use even-odd")
		}
	})
}

func TestClipPathWidenFillUnion(t *testing.T) {
	fill := crdColor(20, 60, 200, 255)
	// Two width-4 quads: horizontal (10,10)-(40,10) and vertical (40,10)-(40,40).
	// Horizontal rows: y=8..9 x=10..39, y=10..11 x=10..41 (overlap widens the
	// union), vertical rows: y=12..39 x=38..41.
	quads := [][]PointL{
		{{10, 12}, {40, 12}, {40, 8}, {10, 8}},
		{{38, 10}, {38, 40}, {42, 40}, {42, 10}},
	}
	widenRecords := func(mode uint32) [][]byte {
		return [][]byte{
			crdSolidBrush(41, fill.R, fill.G, fill.B), crdSelect(41),
			crdPen(42, 4, 9, 9, 9), crdSelect(42),
			crdClipPolyFill(mode),
			rawRec(EMR_BEGINPATH, nil),
			crdMoveTo(PointL{10, 10}), crdLineTo(PointL{40, 10}), crdLineTo(PointL{40, 40}),
			rawRec(EMR_ENDPATH, nil), rawRec(EMR_WIDENPATH, nil),
		}
	}

	for _, tc := range []struct {
		name string
		mode uint32
	}{
		{"ALTERNATE", ALTERNATE},
		{"WINDING", WINDING},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, e, img := regionHarness(t, 60, 60, 1)
			cpPlay(t, e, widenRecords(tc.mode)...)
			cpPlay(t, e, hxNullPen(), cpFillPathRec())
			cpNeedState(t, e, false, false, 0)

			want := cpWhite(60, 60)
			geomFillOracle(want, quads, true, geomBrush{kind: "solid", color: fill}, R2_COPYPEN, nil)
			crdCheck(t, tc.name, img, want)

			for _, p := range []struct {
				x, y int
				ink  bool
			}{
				{11, 9, true}, {39, 11, true}, {40, 10, true}, {41, 20, true},
				{40, 8, false}, {41, 9, false}, {10, 12, false}, {37, 20, false},
				{42, 20, false}, {9, 8, false},
			} {
				got := img.RGBAAt(p.x, p.y)
				if p.ink && got != fill {
					t.Fatalf("pixel(%d,%d)=%v, want fill %v", p.x, p.y, got, fill)
				}
				if !p.ink && got != (crdColor(255, 255, 255, 255)) {
					t.Fatalf("pixel(%d,%d)=%v, want white", p.x, p.y, got)
				}
			}
		})
	}

	// Same two quads without the widened marker under ALTERNATE: even-odd
	// pairing hollows the overlap (39,11), proving the marker changes filling.
	t.Run("ALTERNATE without marker hollows overlap", func(t *testing.T) {
		_, e, img := regionHarness(t, 60, 60, 1)
		cpPlay(t, e, widenRecords(ALTERNATE)...)
		e.dc.path.widened = false
		cpPlay(t, e, hxNullPen(), cpFillPathRec())

		want := cpWhite(60, 60)
		geomFillOracle(want, quads, false, geomBrush{kind: "solid", color: fill}, R2_COPYPEN, nil)
		crdCheck(t, "even-odd contrast", img, want)
		if got := img.RGBAAt(39, 11); got != (crdColor(255, 255, 255, 255)) {
			t.Fatalf("overlap pixel(39,11)=%v, want hollow white under even-odd", got)
		}
		if got := img.RGBAAt(11, 11); got != fill {
			t.Fatalf("pixel(11,11)=%v, want fill %v", got, fill)
		}
		if got := img.RGBAAt(41, 11); got != fill {
			t.Fatalf("pixel(41,11)=%v, want fill %v", got, fill)
		}
	})

	t.Run("NULL brush fill leaves image untouched", func(t *testing.T) {
		_, e, img := regionHarness(t, 60, 60, 1)
		cpPlay(t, e, widenRecords(ALTERNATE)...)
		cpPlay(t, e, wireNullBrush(45), crdSelect(45), cpFillPathRec())
		cpNeedState(t, e, false, false, 0)
		crdCheck(t, "NULL brush", img, cpWhite(60, 60))
	})
}

func TestClipPathWidenConsumingRecordsResetState(t *testing.T) {
	wantQuads := []PointL{{10, 12}, {40, 12}, {40, 8}, {10, 8}}
	for _, tc := range []struct {
		name     string
		rec      []byte
		paths    int
		pathData int
	}{
		{"FILLPATH", cpFillPathRec(), 1, 0},
		{"STROKEPATH", cpStrokePathRec(), 1, 1},
		{"STROKEANDFILLPATH", cpStrokeAndFillPathRec(), 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dev := &recDevice{}
			e := playHarnessWithDevice(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail}, dev)
			cpPlay(t, e,
				crdPen(42, 4, 9, 9, 9), crdSelect(42),
				rawRec(EMR_BEGINPATH, nil),
				crdMoveTo(PointL{10, 10}), crdLineTo(PointL{40, 10}),
				rawRec(EMR_ENDPATH, nil), rawRec(EMR_WIDENPATH, nil),
			)
			cpNeedState(t, e, true, false, 5)
			cpPlay(t, e, tc.rec)
			cpNeedState(t, e, false, false, 0)
			if dev.paths != tc.paths {
				t.Fatalf("device path calls=%d, want %d", dev.paths, tc.paths)
			}
			if len(dev.pathData) != tc.pathData {
				t.Fatalf("device pathData calls=%d, want %d", len(dev.pathData), tc.pathData)
			}
			if tc.pathData == 1 {
				cpNeedQuads(t, "stroked widened path", dev.pathData[0], wantQuads)
			}
		})
	}

	t.Run("FILLPATH paints and clears raster state", func(t *testing.T) {
		_, e, img := cpWidenedInPath(t)
		fill := crdColor(20, 60, 200, 255)
		cpPlay(t, e, crdSolidBrush(41, fill.R, fill.G, fill.B), crdSelect(41), rawRec(EMR_ENDPATH, nil), cpFillPathRec())
		cpNeedState(t, e, false, false, 0)
		if got := img.RGBAAt(39, 11); got != fill {
			t.Fatalf("overlap pixel(39,11)=%v, want %v", got, fill)
		}
		if got := img.RGBAAt(40, 8); got != (crdColor(255, 255, 255, 255)) {
			t.Fatalf("pixel(40,8)=%v, want white", got)
		}
	})
}

func TestClipPathWidenSaveRestore(t *testing.T) {
	wantQuads := []PointL{{10, 12}, {40, 12}, {40, 8}, {10, 8}}

	t.Run("restore reverts appended geometry and widened flag", func(t *testing.T) {
		_, e, _ := cpWidenedInPath(t)
		cpPlay(t, e, rawRec(EMR_SAVEDC, nil), crdLineTo(PointL{45, 20}))
		cpNeedState(t, e, false, true, 6)
		cpPlay(t, e, rawRec(EMR_RESTOREDC, bI32(-1)))
		cpNeedState(t, e, true, true, 5)
		cpNeedQuads(t, "restored widened path", e.dc.path.pts, wantQuads)
		if len(e.dc.stack) != 0 {
			t.Fatalf("dc stack depth=%d, want 0", len(e.dc.stack))
		}
	})

	t.Run("restore before widen removes widening", func(t *testing.T) {
		_, e, _ := regionHarness(t, 80, 80, 1)
		cpPlay(t, e,
			crdPen(42, 4, 9, 9, 9), crdSelect(42),
			rawRec(EMR_BEGINPATH, nil),
			crdMoveTo(PointL{10, 10}), crdLineTo(PointL{40, 10}),
			rawRec(EMR_ENDPATH, nil),
			rawRec(EMR_SAVEDC, nil),
			rawRec(EMR_WIDENPATH, nil),
		)
		cpNeedState(t, e, true, false, 5)
		cpPlay(t, e, rawRec(EMR_RESTOREDC, bI32(-1)))
		cpNeedState(t, e, false, false, 2)
		if p := e.dc.path.pts[0]; !p.Move || p.P != (PointL{10, 10}) {
			t.Fatalf("restored point[0]=%+v", p)
		}
		if p := e.dc.path.pts[1]; p.Move || p.Close || p.P != (PointL{40, 10}) {
			t.Fatalf("restored point[1]=%+v", p)
		}
		if e.dc.pathFillEvenOdd() != true {
			t.Fatal("restored non-widened ALTERNATE path should be even-odd again")
		}
	})

	t.Run("restore brings back consumed widened path", func(t *testing.T) {
		_, e, img := regionHarness(t, 60, 60, 1)
		first := crdColor(20, 60, 200, 255)
		second := crdColor(240, 180, 20, 255)
		cpPlay(t, e,
			crdSolidBrush(41, first.R, first.G, first.B), crdSolidBrush(43, second.R, second.G, second.B),
			crdSelect(41),
			crdPen(42, 4, 9, 9, 9), crdSelect(42), crdClipPolyFill(ALTERNATE),
			rawRec(EMR_BEGINPATH, nil),
			crdMoveTo(PointL{10, 10}), crdLineTo(PointL{40, 10}), crdLineTo(PointL{40, 40}),
			rawRec(EMR_ENDPATH, nil), rawRec(EMR_WIDENPATH, nil),
			rawRec(EMR_SAVEDC, nil),
			cpFillPathRec(),
		)
		cpNeedState(t, e, false, false, 0)
		if got := img.RGBAAt(39, 11); got != first {
			t.Fatalf("first fill pixel(39,11)=%v, want %v", got, first)
		}
		cpPlay(t, e, rawRec(EMR_RESTOREDC, bI32(-1)))
		cpNeedState(t, e, true, false, 10)
		if got := e.dc.brushColor(); got != first {
			t.Fatalf("restored brush color=%v, want %v", got, first)
		}
		cpPlay(t, e, crdSelect(43), cpFillPathRec())
		cpNeedState(t, e, false, false, 0)
		if got := img.RGBAAt(39, 11); got != second {
			t.Fatalf("second fill pixel(39,11)=%v, want %v", got, second)
		}
		if got := img.RGBAAt(40, 8); got != (crdColor(255, 255, 255, 255)) {
			t.Fatalf("pixel(40,8)=%v, want white", got)
		}
	})
}
