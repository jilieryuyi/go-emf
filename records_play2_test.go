package emf

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"math"
	"reflect"
	"testing"
)

// posDevice extends recDevice with position tracking for text output.
type posDevice struct {
	*recDevice
	xs []float64
	ys []float64
}

func (d *posDevice) drawText(x, y float64, s string, dc *deviceContext) {
	d.xs = append(d.xs, x)
	d.ys = append(d.ys, y)
	d.recDevice.drawText(x, y, s, dc)
}

func newPosHarness() (*EMF, *posDevice) {
	pd := &posDevice{recDevice: &recDevice{}}
	e := &EMF{
		dc:   *newDeviceContext(),
		plus: newPlusState(),
		dev:  pd,
		opts: ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored},
	}
	return e, pd
}

// polyErrs collects playback validation errors for fixtures with deliberately
// short or malformed records; valid-record regressions still assert nil below.
type polyErrs []error

func (p *polyErrs) add(err error) { *p = append(*p, err) }

func (p polyErrs) want(t *testing.T, n int) {
	t.Helper()
	if len(p) != n {
		t.Fatalf("got %d rejected poly records, want %d: %v", len(p), n, p)
	}
}

// ---------- record builders ----------

// polyRec builds a POLY* record: 16-byte fixed part, count at body[16:20], points after.
func polyRec(typ uint32, pts ...PointL) []byte {
	return rawRec(typ, bCat(make([]byte, 16), bU32(uint32(len(pts))), ptsL(pts...)))
}

// polyRec16 builds a 16-bit POLY* record.
func polyRec16(typ uint32, pts ...PointL) []byte {
	return rawRec(typ, bCat(make([]byte, 16), bU32(uint32(len(pts))), pts16(pts...)))
}

// polyPolyRec builds a POLY* with counts + points; short selects 16-bit points.
func polyPolyRec(typ uint32, counts []int, short bool, pts ...PointL) []byte {
	body := make([]byte, 16)
	body = bCat(body, bU32(uint32(len(counts))), bU32(uint32(len(pts))))
	for _, c := range counts {
		body = bCat(body, bU32(uint32(c)))
	}
	if short {
		body = bCat(body, pts16(pts...))
	} else {
		body = bCat(body, ptsL(pts...))
	}
	return rawRec(typ, body)
}

// polyDrawRec builds a POLYDRAW/POLYDRAW16 record.
func polyDrawRec(typ uint32, short bool, pts []PointL, types []byte) []byte {
	body := bCat(make([]byte, 16), bU32(uint32(len(pts))))
	if short {
		body = bCat(body, pts16(pts...))
	} else {
		body = bCat(body, ptsL(pts...))
	}
	body = bCat(body, types)
	return rawRec(typ, body)
}

// gradientRec builds an EMR_GRADIENTFILL record with nTri entries.
func gradientRec(typ uint32, nTri uint32, pts ...PointL) []byte {
	body := bCat(make([]byte, 16), bU32(nTri), make([]byte, 8))
	for _, p := range pts {
		body = bCat(body, bI32(p.X), bI32(p.Y), bU32(0))
	}
	return rawRec(typ, body)
}

// dibBitmapRec builds a bitmap record body containing an embedded 1x1 24bpp
// DIB located at offset 64, padded to total bytes.
func dibBitmapRec(prefixLen int) []byte {
	bmi := bih(1, 1, 24, biRGB, 0)
	bits := []byte{1, 2, 3, 0}
	rec := make([]byte, prefixLen)
	offBmi := prefixLen
	offBits := offBmi + len(bmi)
	rec = append(rec, bmi...)
	rec = append(rec, bits...)
	binary.LittleEndian.PutUint32(rec[48:], uint32(offBmi))
	binary.LittleEndian.PutUint32(rec[52:], uint32(len(bmi)))
	binary.LittleEndian.PutUint32(rec[56:], uint32(offBits))
	binary.LittleEndian.PutUint32(rec[60:], uint32(len(bits)))
	return rec
}

// ---------- polyline / bezier helpers ----------

func TestPlayPolyBezierL(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	var bad polyErrs

	// Too short and a count below the first complete curve.
	bad.add(e.playPolyBezierL(nil, false))
	bad.add(e.playPolyBezierL(polyRec(EMR_POLYBEZIER, PointL{0, 0}, PointL{1, 1}, PointL{2, 2}), false))
	// Count exceeding payload is rejected.
	rec := rawRec(EMR_POLYBEZIER, bCat(make([]byte, 16), bU32(50), ptsL(PointL{0, 0}, PointL{1, 1}, PointL{2, 2}, PointL{3, 3})))
	bad.add(e.playPolyBezierL(rec, false))
	bad.want(t, 3)
	if len(e.dev.(*recDevice).beziers) != 0 {
		t.Fatal("invalid bezier stroked")
	}

	dev := e.dev.(*recDevice)
	pts := []PointL{{0, 0}, {10, 10}, {20, 10}, {30, 0}}
	if err := e.playPolyBezierL(polyRec(EMR_POLYBEZIER, pts...), false); err != nil {
		t.Fatalf("absolute bezier: %v", err)
	}
	if len(dev.beziers) != 1 || len(dev.beziers[0]) != 4 {
		t.Fatalf("beziers=%v", dev.beziers)
	}
	if e.dc.current != pts[len(pts)-1] {
		t.Fatalf("current=%v", e.dc.current)
	}
	// Relative variant prepends the current point (four points total for one
	// complete three-point EMR_POLYBEZIERTO curve).
	e.dc.current = PointL{5, 5}
	if err := e.playPolyBezierL(polyRec(EMR_POLYBEZIERTO, pts[1:]...), true); err != nil {
		t.Fatalf("relative beziers=%v", dev.beziers)
	}
	if len(dev.beziers) != 2 || len(dev.beziers[1]) != 4 || dev.beziers[1][0] != (PointL{5, 5}) {
		t.Fatalf("relative beziers=%v", dev.beziers)
	}
}

func TestPlayBezierPtsBranches(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)

	// Fewer than four points does nothing.
	e.playBezierPts([]PointL{{0, 0}, {1, 1}, {2, 2}}, false)
	if len(dev.beziers) != 0 {
		t.Fatal("short bezier pts stroked")
	}
	// Relative with no points at all adds the current point (1 point) and returns.
	e.dc.current = PointL{4, 4}
	e.playBezierPts(nil, true)
	if len(dev.beziers) != 0 {
		t.Fatal("empty relative bezier stroked")
	}

	// In-path mode: absolute starts a new subpath at pts[0].
	e.dc.inPath = true
	pts := []PointL{{0, 0}, {10, 10}, {20, 10}, {30, 0}}
	e.playBezierPts(pts, false)
	if len(e.dc.path.pts) != 2 || !e.dc.path.pts[0].Move || !e.dc.path.pts[1].Curve {
		t.Fatalf("absolute in-path bezier pts=%v", e.dc.path.pts)
	}
	if e.dc.current != (PointL{30, 0}) {
		t.Fatalf("current=%v", e.dc.current)
	}
	// In-path relative appends without a new move.
	e.dc.path.reset()
	e.dc.inPath = true
	e.playBezierPts(pts, true)
	if len(e.dc.path.pts) == 0 || e.dc.path.pts[0].Move {
		t.Fatalf("relative in-path bezier pts=%v", e.dc.path.pts)
	}

	// Non-path relative strokes a 5-point curve.
	e.dc.inPath = false
	e.dc.current = PointL{1, 1}
	e.playBezierPts(pts, true)
	if len(dev.beziers) != 1 || len(dev.beziers[0]) != 5 {
		t.Fatalf("relative beziers=%v", dev.beziers)
	}

	// More than one cubic segment (7 points -> two curveTo calls in path mode).
	e.dc.inPath = true
	e.dc.path.reset()
	seven := []PointL{{0, 0}, {1, 1}, {2, 1}, {3, 0}, {4, 1}, {5, 1}, {6, 0}}
	e.playBezierPts(seven, false)
	if len(e.dc.path.pts) != 3 {
		t.Fatalf("multi-segment bezier pts=%v", e.dc.path.pts)
	}
}

func TestPlayPolyLineToL(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	var bad polyErrs

	bad.add(e.playPolyLineToL(nil))
	// Count 0 rejected.
	bad.add(e.playPolyLineToL(rawRec(EMR_POLYLINETO, bCat(make([]byte, 16), bU32(0)))))
	// Oversized count rejected.
	bad.add(e.playPolyLineToL(rawRec(EMR_POLYLINETO, bCat(make([]byte, 16), bU32(99), ptsL(PointL{1, 1})))))
	bad.want(t, 3)
	if len(dev.strokes) != 0 {
		t.Fatalf("invalid polylineto stroked: %v", dev.strokes)
	}

	e.dc.current = PointL{0, 0}
	if err := e.playPolyLineToL(polyRec(EMR_POLYLINETO, PointL{10, 0}, PointL{10, 10})); err != nil {
		t.Fatalf("polylineto: %v", err)
	}
	if len(dev.strokes) != 1 || len(dev.strokes[0]) != 3 {
		t.Fatalf("polylineto strokes=%v", dev.strokes)
	}
	if e.dc.current != (PointL{10, 10}) {
		t.Fatalf("current=%v", e.dc.current)
	}

	// In-path appends to the path and does not stroke.
	e.dc.inPath = true
	e.dc.path.reset()
	if err := e.playPolyLineToL(polyRec(EMR_POLYLINETO, PointL{20, 20}, PointL{30, 30})); err != nil {
		t.Fatalf("in-path polylineto: %v", err)
	}
	if len(dev.strokes) != 1 {
		t.Fatal("in-path polylineto stroked")
	}
	if len(e.dc.path.pts) != 2 {
		t.Fatalf("in-path path=%v", e.dc.path.pts)
	}
	if e.dc.current != (PointL{30, 30}) {
		t.Fatalf("in-path current=%v", e.dc.current)
	}
}

func TestPlayPolyLFillsAndStrokes(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	var bad polyErrs

	bad.add(e.playPolyL(nil, true))
	// Oversized count rejected.
	bad.add(e.playPolyL(rawRec(EMR_POLYGON, bCat(make([]byte, 16), bU32(99), ptsL(PointL{1, 1}))), true))
	// A polygon needs at least two vertices.
	bad.add(e.playPolyL(polyRec(EMR_POLYGON, PointL{1, 1}), true))
	bad.want(t, 3)
	if len(dev.fills) != 0 || len(dev.strokes) != 0 {
		t.Fatal("invalid polyL emitted output")
	}

	pts := []PointL{{0, 0}, {10, 0}, {10, 10}}
	// Filled polygon with brush and pen: both fill and closed stroke.
	if err := e.playPolyL(polyRec(EMR_POLYGON, pts...), true); err != nil {
		t.Fatalf("filled polygon: %v", err)
	}
	if len(dev.fills) != 1 || len(dev.strokes) != 1 {
		t.Fatalf("fill=%d stroke=%d", len(dev.fills), len(dev.strokes))
	}
	if len(dev.strokes[0]) != 4 || dev.strokes[0][3] != pts[0] {
		t.Fatalf("ring=%v", dev.strokes[0])
	}

	// Polyline never fills.
	if err := e.playPolyL(polyRec(EMR_POLYLINE, pts...), false); err != nil {
		t.Fatalf("polyline: %v", err)
	}
	if len(dev.fills) != 1 || len(dev.strokes) != 2 {
		t.Fatalf("polyline fill=%d stroke=%d", len(dev.fills), len(dev.strokes))
	}

	// Null brush / null pen suppression.
	e.dc.brush = stockBrush(5)
	e.dc.pen = stockPen(8)
	if err := e.playPolyL(polyRec(EMR_POLYGON, pts...), true); err != nil {
		t.Fatalf("polygon with null objects: %v", err)
	}
	if len(dev.fills) != 1 || len(dev.strokes) != 2 {
		t.Fatalf("null objects still drew: fill=%d stroke=%d", len(dev.fills), len(dev.strokes))
	}

	// The recorder logs the fill request for a valid two-vertex polygon, and
	// closes its stroke ring. This is dispatch evidence, not a real fill: the
	// RenderBackend only fills polygons with at least three vertices.
	e.dc.brush = stockBrush(0)
	e.dc.pen = stockPen(7)
	if err := e.playPolyL(polyRec(EMR_POLYGON, PointL{1, 1}, PointL{5, 5}), true); err != nil {
		t.Fatalf("two-vertex polygon: %v", err)
	}
	if len(dev.fills) != 2 || len(dev.strokes) != 3 {
		t.Fatalf("two-vertex fill=%d stroke=%d", len(dev.fills), len(dev.strokes))
	}
	if got := dev.strokes[2]; len(got) != 3 || got[0] != (PointL{1, 1}) || got[1] != (PointL{5, 5}) || got[2] != got[0] {
		t.Fatalf("two-vertex closed ring=%v", got)
	}
}

func TestPlayPolyPolyL(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	var bad polyErrs

	bad.add(e.playPolyPolyL(nil, true))
	// Offsets out of range.
	bad.add(e.playPolyPolyL(rawRec(EMR_POLYPOLYGON, bCat(make([]byte, 16), bU32(1), bU32(99), bU32(3), ptsL(PointL{1, 1}))), true))
	bad.want(t, 2)
	if len(dev.fills) != 0 {
		t.Fatal("invalid polypoly emitted")
	}

	tri := []PointL{{0, 0}, {10, 0}, {10, 10}}
	pts := append(append([]PointL(nil), tri...), tri...)
	if err := e.playPolyPolyL(polyPolyRec(EMR_POLYPOLYGON, []int{3, 3}, false, pts...), true); err != nil {
		t.Fatalf("polypolygon: %v", err)
	}
	if len(dev.fills) != 2 {
		t.Fatalf("fills=%v", dev.fills)
	}
	// The second count overflows the point list. All members are validated
	// first, so neither strict rejection nor compatibility skipping draws the
	// otherwise valid first polygon.
	badRec := polyPolyRec(EMR_POLYPOLYLINE, []int{3, 9}, false, pts...)
	strokesBefore := len(dev.strokes)
	bad.add(e.playPolyPolyL(badRec, false))
	bad.want(t, 3)
	if len(dev.strokes) != strokesBefore {
		t.Fatalf("rejected polypolyline emitted a prefix: strokes=%v", dev.strokes)
	}
	lax := playHarness(ParseOptions{Strict: false})
	if err := lax.playRecord(EMR_POLYPOLYLINE, badRec); err != nil {
		t.Fatalf("compat polypolyline: %v", err)
	}
	if len(lax.dev.(*recDevice).strokes) != 0 || len(lax.Diagnostics()) != 1 ||
		lax.Diagnostics()[0].RecordType != EMR_POLYPOLYLINE || lax.Diagnostics()[0].Message != "EMR_POLYPOLYLINE group point counts exceed Count" {
		t.Fatalf("compat polypolyline: strokes=%v diagnostics=%+v", lax.dev.(*recDevice).strokes, lax.Diagnostics())
	}
}

func TestPlayPoly16Variants(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	var bad polyErrs

	bad.add(e.playPoly16(nil, EMR_POLYLINE16))
	// Out-of-range point array.
	bad.add(e.playPoly16(rawRec(EMR_POLYLINE16, bCat(make([]byte, 16), bU32(99), pts16(PointL{1, 1}))), EMR_POLYLINE16))
	bad.want(t, 2)
	if len(dev.strokes) != 0 {
		t.Fatal("invalid poly16 stroked")
	}

	curve := []PointL{{0, 0}, {10, 10}, {20, 10}, {30, 0}}
	if err := e.playPoly16(polyRec16(EMR_POLYBEZIER16, curve...), EMR_POLYBEZIER16); err != nil {
		t.Fatalf("bezier16: %v", err)
	}
	if len(dev.beziers) != 1 {
		t.Fatalf("bezier16=%v", dev.beziers)
	}
	// Relative bezier16 carries one complete three-point curve.
	e.dc.current = PointL{2, 2}
	if err := e.playPoly16(polyRec16(EMR_POLYBEZIERTO16, curve[1:]...), EMR_POLYBEZIERTO16); err != nil {
		t.Fatalf("bezierto16: %v", err)
	}
	if len(dev.beziers) != 2 || len(dev.beziers[1]) != 4 {
		t.Fatalf("bezierto16=%v", dev.beziers)
	}

	// POLYGON16 fills (and also strokes the closed ring).
	if err := e.playPoly16(polyRec16(EMR_POLYGON16, curve[:3]...), EMR_POLYGON16); err != nil {
		t.Fatalf("polygon16: %v", err)
	}
	if len(dev.fills) != 1 {
		t.Fatalf("polygon16 fills=%v", dev.fills)
	}

	// POLYLINE16 default branch strokes.
	strokesBefore := len(dev.strokes)
	if err := e.playPoly16(polyRec16(EMR_POLYLINE16, curve[:3]...), EMR_POLYLINE16); err != nil {
		t.Fatalf("polyline16: %v", err)
	}
	if len(dev.strokes) != strokesBefore+1 {
		t.Fatalf("polyline16 strokes=%v", dev.strokes)
	}

	// POLYLINETO16 non-path strokes from the current point.
	e.dc.current = PointL{1, 1}
	strokesBefore = len(dev.strokes)
	if err := e.playPoly16(polyRec16(EMR_POLYLINETO16, PointL{5, 5}, PointL{9, 9}), EMR_POLYLINETO16); err != nil {
		t.Fatalf("polylineto16: %v", err)
	}
	if len(dev.strokes) != strokesBefore+1 {
		t.Fatalf("polylineto16 strokes=%v", dev.strokes)
	}
	if e.dc.current != (PointL{9, 9}) {
		t.Fatalf("polylineto16 current=%v", e.dc.current)
	}
	// An empty POLYLINETO16 does not describe the required "one or more lines".
	bad.add(e.playPoly16(polyRec16(EMR_POLYLINETO16), EMR_POLYLINETO16))
	bad.want(t, 3)
	if e.dc.current != (PointL{9, 9}) {
		t.Fatalf("empty polylineto16 changed current=%v", e.dc.current)
	}

	// POLYLINETO16 in path mode.
	e.dc.inPath = true
	e.dc.path.reset()
	strokesBefore = len(dev.strokes)
	if err := e.playPoly16(polyRec16(EMR_POLYLINETO16, PointL{7, 7}), EMR_POLYLINETO16); err != nil {
		t.Fatalf("in-path polylineto16: %v", err)
	}
	if len(e.dc.path.pts) != 1 || len(dev.strokes) != strokesBefore {
		t.Fatalf("in-path polylineto16 path=%d strokes=%d", len(e.dc.path.pts), len(dev.strokes))
	}
}

func TestPlayPolyPoly16(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	var bad polyErrs

	bad.add(e.playPolyPoly16(nil, true))
	bad.add(e.playPolyPoly16(rawRec(EMR_POLYPOLYGON16, bCat(make([]byte, 16), bU32(1), bU32(99), bU32(3), pts16(PointL{1, 1}))), true))
	bad.want(t, 2)
	if len(dev.fills) != 0 {
		t.Fatal("invalid polypoly16 emitted")
	}

	tri := []PointL{{0, 0}, {10, 0}, {10, 10}}
	pts := append(append([]PointL(nil), tri...), tri...)
	if err := e.playPolyPoly16(polyPolyRec(EMR_POLYPOLYGON16, []int{3, 3}, true, pts...), true); err != nil {
		t.Fatalf("polypolygon16: %v", err)
	}
	if len(dev.fills) != 2 {
		t.Fatalf("fills=%v", dev.fills)
	}
	strokesBefore := len(dev.strokes)
	if err := e.playPolyPoly16(polyPolyRec(EMR_POLYPOLYLINE16, []int{3, 3}, true, pts...), false); err != nil {
		t.Fatalf("polypolyline16: %v", err)
	}
	if len(dev.strokes) != strokesBefore+2 {
		t.Fatalf("strokes=%v", dev.strokes)
	}
}

func TestPlayPolyDraw(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)

	e.playPolyDraw(nil, false)
	// Zero points.
	e.playPolyDraw(rawRec(EMR_POLYDRAW, bCat(make([]byte, 16), bU32(0))), false)
	if len(dev.strokes) != 0 {
		t.Fatal("empty polydraw stroked")
	}
	// Missing abTypes bytes.
	e.playPolyDraw(rawRec(EMR_POLYDRAW, bCat(make([]byte, 16), bU32(2), ptsL(PointL{1, 1}, PointL{2, 2}))), false)
	if len(dev.strokes) != 0 {
		t.Fatal("truncated polydraw stroked")
	}

	// Non-path: MOVETO, LINETO and a complete three-point BEZIERTO.
	pts := []PointL{{1, 1}, {5, 5}, {7, 8}, {9, 8}, {12, 12}}
	rec := polyDrawRec(EMR_POLYDRAW, false, pts, []byte{0x06, 0x02, 0x04, 0x04, 0x04})
	e.dc.current = PointL{0, 0}
	if err := e.playPolyDraw(rec, false); err != nil {
		t.Fatal(err)
	}
	if dev.paths != 1 || len(dev.pathData) != 1 || len(dev.strokes) != 0 || len(dev.beziers) != 0 {
		t.Fatalf("non-path polydraw paths=%d data=%v strokes=%v beziers=%v", dev.paths, dev.pathData, dev.strokes, dev.beziers)
	}
	if got := dev.pathData[0]; len(got) != 3 || !got[0].Move ||
		!got[2].Curve || got[2].C1 != pts[2] || got[2].C2 != pts[3] || got[2].P != pts[4] {
		t.Fatalf("non-path polydraw path = %+v", got)
	}

	// A leading LINETO begins at the current position.
	leading := playHarness(ParseOptions{Strict: true})
	leadingDev := leading.dev.(*recDevice)
	leading.dc.current = PointL{3, 4}
	if err := leading.playPolyDraw(polyDrawRec(EMR_POLYDRAW, false,
		[]PointL{{8, 9}}, []byte{0x02}), false); err != nil {
		t.Fatal(err)
	}
	if len(leadingDev.pathData) != 1 || len(leadingDev.pathData[0]) != 2 ||
		leadingDev.pathData[0][0].P != (PointL{3, 4}) || !leadingDev.pathData[0][0].Move ||
		leadingDev.pathData[0][1].P != (PointL{8, 9}) {
		t.Fatalf("leading LINETO path = %+v", leadingDev.pathData)
	}
	if e.dc.current != (PointL{12, 12}) {
		t.Fatalf("polydraw current=%v", e.dc.current)
	}

	// 16-bit variant.
	if err := e.playPolyDraw(polyDrawRec(EMR_POLYDRAW16, true, []PointL{{2, 2}, {6, 6}}, []byte{0x06, 0x02 | 0x01}), true); err != nil {
		t.Fatal(err)
	}
	if dev.paths != 2 || len(dev.pathData) != 2 {
		t.Fatalf("polydraw16 paths=%d", dev.paths)
	}
	if got := dev.pathData[1]; len(got) != 3 || !got[0].Move || !got[2].Close {
		t.Fatalf("closed polydraw16 path = %+v", got)
	}

	// A new line after PT_CLOSEFIGURE continues from the figure's start point.
	closed := playHarness(ParseOptions{Strict: true})
	closedDev := closed.dev.(*recDevice)
	closedRec := polyDrawRec(EMR_POLYDRAW, false,
		[]PointL{{2, 2}, {6, 6}, {9, 9}}, []byte{0x06, 0x02 | 0x01, 0x02})
	if err := closed.playPolyDraw(closedRec, false); err != nil {
		t.Fatal(err)
	}
	if len(closedDev.pathData) != 1 || len(closedDev.pathData[0]) != 4 ||
		!closedDev.pathData[0][2].Close || closedDev.pathData[0][3].P != (PointL{9, 9}) ||
		closed.dc.current != (PointL{9, 9}) {
		t.Fatalf("continuation after close path=%v current=%v", closedDev.pathData, closed.dc.current)
	}

	// Closing a Bezier figure draws the closing edge after the cubic segment.
	curved := playHarness(ParseOptions{Strict: true})
	curvedDev := curved.dev.(*recDevice)
	curveRec := polyDrawRec(EMR_POLYDRAW, false,
		[]PointL{{1, 1}, {3, 1}, {5, 1}, {7, 1}}, []byte{0x06, 0x04, 0x04, 0x04 | 0x01})
	if err := curved.playPolyDraw(curveRec, false); err != nil {
		t.Fatal(err)
	}
	if len(curvedDev.pathData) != 1 || len(curvedDev.pathData[0]) != 3 ||
		!curvedDev.pathData[0][1].Curve || !curvedDev.pathData[0][2].Close ||
		curved.dc.current != (PointL{1, 1}) {
		t.Fatalf("closed Bezier path=%v current=%v", curvedDev.pathData, curved.dc.current)
	}

	// In-path: move/line/close figure.
	e.dc.inPath = true
	e.dc.path.reset()
	if err := e.playPolyDraw(polyDrawRec(EMR_POLYDRAW, false, pts[:3], []byte{0x06, 0x02, 0x02 | 0x01}), false); err != nil {
		t.Fatal(err)
	}
	if len(e.dc.path.pts) == 0 {
		t.Fatal("in-path polydraw empty path")
	}
	foundClose := false
	for _, p := range e.dc.path.pts {
		if p.Close {
			foundClose = true
		}
	}
	if !foundClose {
		t.Fatalf("expected close figure in path: %v", e.dc.path.pts)
	}
	// In-path bezier segments retain their controls and close at the endpoint.
	e.dc.path.reset()
	if err := e.playPolyDraw(polyDrawRec(EMR_POLYDRAW, false, pts, []byte{0x06, 0x02, 0x04, 0x04, 0x04 | 0x01}), false); err != nil {
		t.Fatal(err)
	}
	if len(e.dc.path.pts) != 4 || !e.dc.path.pts[2].Curve || e.dc.path.pts[2].C1 != pts[2] ||
		e.dc.path.pts[2].C2 != pts[3] || e.dc.path.pts[2].P != pts[4] || !e.dc.path.pts[3].Close {
		t.Fatalf("in-path bezier polydraw = %+v", e.dc.path.pts)
	}

	// Invalid types and incomplete Bezier groups are rejected before drawing.
	pathsBefore, strokesBefore, beziersBefore := dev.paths, len(dev.strokes), len(dev.beziers)
	currentBefore := e.dc.current
	if err := e.playPolyDraw(polyDrawRec(EMR_POLYDRAW, false, []PointL{{1, 1}}, []byte{0x00}), false); err == nil {
		t.Fatal("invalid point type accepted")
	}
	if err := e.playPolyDraw(polyDrawRec(EMR_POLYDRAW, false, []PointL{{1, 1}}, []byte{0x04}), false); err == nil {
		t.Fatal("incomplete Bezier accepted")
	}
	if err := e.playPolyDraw(polyDrawRec(EMR_POLYDRAW, false, []PointL{{1, 1}}, []byte{0x06 | 0x01}), false); err == nil {
		t.Fatal("closed MOVETO accepted")
	}
	if dev.paths != pathsBefore || len(dev.strokes) != strokesBefore ||
		len(dev.beziers) != beziersBefore || e.dc.current != currentBefore {
		t.Fatal("invalid polydraw partially changed output or current position")
	}

	// A trailing partial cubic (two BEZIERTO points, the second flagged close)
	// is emitted by GDI when a path ends mid-curve: the curve is dropped and
	// the preceding geometry is kept.
	partial := playHarness(ParseOptions{Strict: true})
	partialDev := partial.dev.(*recDevice)
	partialPts := []PointL{{110, 90}, {190, 100}, {120, 150}, {150, 80}, {185, 150}, {130, 110}, {130, 125}, {160, 125}}
	partialTypes := []byte{0x06, 0x02, 0x02, 0x02, 0x03, 0x06, 0x04, 0x05}
	if err := partial.playPolyDraw(polyDrawRec(EMR_POLYDRAW16, true, partialPts, partialTypes), true); err != nil {
		t.Fatal(err)
	}
	got := partialDev.pathData[0]
	// move (110,90) + 4 lines + close + move (130,110); no curve.
	if len(got) != 7 || !got[0].Move || got[1].P != (PointL{190, 100}) ||
		got[2].P != (PointL{120, 150}) || got[3].P != (PointL{150, 80}) ||
		got[4].P != (PointL{185, 150}) || !got[5].Close || !got[6].Move || got[6].P != (PointL{130, 110}) {
		t.Fatalf("partial Bezier polydraw path = %+v", got)
	}
	for _, p := range got {
		if p.Curve {
			t.Fatalf("partial Bezier emitted a curve: %+v", got)
		}
	}
	// A lone trailing BEZIERTO point is still malformed.
	if err := partial.playPolyDraw(polyDrawRec(EMR_POLYDRAW, false,
		[]PointL{{1, 1}, {2, 2}, {3, 3}, {4, 4}, {5, 5}, {6, 6}}, []byte{0x06, 0x02, 0x04, 0x04, 0x04, 0x04}), false); err == nil {
		t.Fatal("trailing single BEZIERTO accepted")
	}

	limited := playHarness(ParseOptions{Strict: true, Limits: Limits{MaxPoints: 1}})
	if err := limited.playPolyDraw(polyDrawRec(EMR_POLYDRAW, false,
		[]PointL{{1, 1}, {2, 2}}, []byte{0x06, 0x02}), false); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("point-limit error = %v", err)
	}

	// Compatibility playback reports malformed types without changing state.
	compat := playHarness(ParseOptions{})
	if err := compat.playPolyDraw(polyDrawRec(EMR_POLYDRAW, false, []PointL{{1, 1}}, []byte{0x00}), false); err != nil {
		t.Fatal(err)
	}
	if len(compat.Diagnostics()) != 1 || compat.dc.current != (PointL{}) {
		t.Fatalf("compat invalid type diagnostics=%v current=%v", compat.Diagnostics(), compat.dc.current)
	}
}

// ---------- bitmap / patblt ----------

func TestPlayBitmapRecordBranches(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)

	// Image nil and non-BITBLT record: nothing happens.
	e.playBitmapRecord(EMR_MASKBLT, make([]byte, 16))
	if len(dev.dibs) != 0 {
		t.Fatal("nil image drew")
	}
	// Image nil and BITBLT: falls back to PatBlt when long enough.
	pat := make([]byte, 44)
	binary.LittleEndian.PutUint32(pat[24:], 5)
	binary.LittleEndian.PutUint32(pat[28:], 6)
	binary.LittleEndian.PutUint32(pat[32:], 10)
	binary.LittleEndian.PutUint32(pat[36:], 20)
	binary.LittleEndian.PutUint32(pat[40:], ropBLACKNESS)
	e.playBitmapRecord(EMR_BITBLT, pat)
	if len(dev.solids) != 1 {
		t.Fatalf("bitblt fallback solids=%v", dev.solids)
	}
	// STRETCHBLT fallback as well.
	e.playBitmapRecord(EMR_STRETCHBLT, pat)
	if len(dev.solids) != 2 {
		t.Fatalf("stretchblt fallback solids=%v", dev.solids)
	}

	// Short STRETCHDIBITS with valid image: len < 80 returns early.
	shortDib := dibBitmapRec(32)
	if len(shortDib) >= 80 {
		t.Fatalf("short DIB unexpectedly long: %d", len(shortDib))
	}
	e.playBitmapRecord(EMR_STRETCHDIBITS, shortDib)
	if len(dev.dibs) != 0 {
		t.Fatal("short stretchdibits drew")
	}
	// Embedded BMP inside a 64..79-byte record: image is found via the scan
	// fallback but the STRETCHDIBITS length guard still rejects it.
	bmp := makeBMP(bih(1, 1, 24, biRGB, 0), []byte{1, 2, 3, 0})
	shortRec := append(make([]byte, 16), bmp...)
	if len(shortRec) < 64 || len(shortRec) >= 80 {
		t.Fatalf("shortRec len = %d", len(shortRec))
	}
	if extractRecordDIB(shortRec) == nil {
		t.Fatal("embedded BMP not detected")
	}
	e.playBitmapRecord(EMR_STRETCHDIBITS, shortRec)
	if len(dev.dibs) != 0 {
		t.Fatal("short embedded stretchdibits drew")
	}

	// Long STRETCHDIBITS: dest from offset 24, size from offset 72. The DIB
	// offsets at 48/52/56/60 must stay intact, so only widths/heights are set.
	bmi := bih(1, 1, 24, biRGB, 0)
	bits := []byte{1, 2, 3, 0}
	long := make([]byte, 96)
	offBmi := 96
	offBits := offBmi + len(bmi)
	long = append(long, bmi...)
	long = append(long, bits...)
	binary.LittleEndian.PutUint32(long[24:], 11)
	binary.LittleEndian.PutUint32(long[28:], 22)
	binary.LittleEndian.PutUint32(long[48:], uint32(offBmi))
	binary.LittleEndian.PutUint32(long[52:], uint32(len(bmi)))
	binary.LittleEndian.PutUint32(long[56:], uint32(offBits))
	binary.LittleEndian.PutUint32(long[60:], uint32(len(bits)))
	binary.LittleEndian.PutUint32(long[72:], 33)
	binary.LittleEndian.PutUint32(long[76:], 44)
	before := len(dev.dibs)
	e.playBitmapRecord(EMR_STRETCHDIBITS, long)
	if len(dev.dibs) != before+1 {
		t.Fatalf("stretchdibits dibs=%d", len(dev.dibs))
	}
	// SETDIBITSTODEVICE has its own layout: the rows land at rclBounds.Left/Top
	// (MS-EMF §2.3.31), so a record built like a STRETCHDIBITS (zero bounds and
	// zero source extents) paints nothing through the scanline decoder.
	e.playBitmapRecord(EMR_SETDIBITSTODEVICE, long)
	if len(dev.dibs) != before+1 || dev.dibScanCalls != 0 {
		t.Fatalf("setdibitstodevice dibs=%d scans=%d", len(dev.dibs), dev.dibScanCalls)
	}
	// A well-formed 5x3 bottom-up 24bpp SETDIBITSTODEVICE record: bounds at
	// offset 8, source extents at 32..44, one scan starting at row 0.
	setRec := make([]byte, 80)
	setBmi := bih(5, 3, 24, biRGB, 0)
	binary.LittleEndian.PutUint32(setRec[8:], 3)
	binary.LittleEndian.PutUint32(setRec[12:], 4)
	binary.LittleEndian.PutUint32(setRec[16:], 8)
	binary.LittleEndian.PutUint32(setRec[20:], 7)
	binary.LittleEndian.PutUint32(setRec[24:], 11)
	binary.LittleEndian.PutUint32(setRec[28:], 22)
	binary.LittleEndian.PutUint32(setRec[32:], 0)
	binary.LittleEndian.PutUint32(setRec[36:], 0)
	binary.LittleEndian.PutUint32(setRec[40:], 5)
	binary.LittleEndian.PutUint32(setRec[44:], 3)
	binary.LittleEndian.PutUint32(setRec[48:], 80)
	binary.LittleEndian.PutUint32(setRec[52:], uint32(len(setBmi)))
	binary.LittleEndian.PutUint32(setRec[56:], uint32(80+len(setBmi)))
	binary.LittleEndian.PutUint32(setRec[60:], 3*16)
	binary.LittleEndian.PutUint32(setRec[68:], 0)
	binary.LittleEndian.PutUint32(setRec[72:], 3)
	setRec = append(setRec, setBmi...)
	setRec = append(setRec, make([]byte, 3*16)...)
	e.playBitmapRecord(EMR_SETDIBITSTODEVICE, setRec)
	if dev.dibScanCalls != 1 || dev.dibScanRows != 3 {
		t.Fatalf("setdibitstodevice scan calls=%d rows=%d", dev.dibScanCalls, dev.dibScanRows)
	}
}

func TestPlayPatBltFromRecord(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)

	e.playPatBltFromRecord(nil)
	if len(dev.solids) != 0 {
		t.Fatal("short patblt drew")
	}

	rec := make([]byte, 44)
	binary.LittleEndian.PutUint32(rec[24:], 1)
	binary.LittleEndian.PutUint32(rec[28:], 2)
	binary.LittleEndian.PutUint32(rec[32:], 15)
	binary.LittleEndian.PutUint32(rec[36:], 25)
	binary.LittleEndian.PutUint32(rec[40:], ropWHITENESS)
	e.playPatBltFromRecord(rec)
	if len(dev.solids) != 1 || dev.solids[0] != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("patblt solids=%v", dev.solids)
	}
}

func TestPlayPlgBlt(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)

	e.playPlgBlt(nil)
	if len(dev.dibs) != 0 {
		t.Fatal("short plgblt drew")
	}
	// No embedded image.
	e.playPlgBlt(make([]byte, 64))
	if len(dev.dibs) != 0 {
		t.Fatal("plgblt without image drew")
	}

	// Record with embedded DIB plus three source points forming a bounding box.
	rec := make([]byte, 64)
	bmi := bih(1, 1, 24, biRGB, 0)
	bits := []byte{1, 2, 3, 0}
	offBmi := 64
	offBits := offBmi + len(bmi)
	rec = bCat(rec, bmi, bits)
	binary.LittleEndian.PutUint32(rec[48:], uint32(offBmi))
	binary.LittleEndian.PutUint32(rec[52:], uint32(len(bmi)))
	binary.LittleEndian.PutUint32(rec[56:], uint32(offBits))
	binary.LittleEndian.PutUint32(rec[60:], uint32(len(bits)))
	copy(rec[8:], ptsL(PointL{30, 40}, PointL{10, 20}, PointL{50, 60}))
	e.playPlgBlt(rec)
	if len(dev.dibs) != 1 {
		t.Fatalf("plgblt dibs=%v", dev.dibs)
	}
}

func TestPlayPatBltROPs(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)

	// Zero dimensions are ignored.
	e.playPatBlt(0, 0, 0, 10, ropBLACKNESS)
	e.playPatBlt(0, 0, 10, 0, ropBLACKNESS)
	if len(dev.solids) != 0 {
		t.Fatal("zero size patblt drew")
	}

	// Negative extents are normalized.
	e.playPatBlt(10, 10, -5, -5, ropBLACKNESS)
	if len(dev.solids) != 1 {
		t.Fatalf("blackness solids=%v", dev.solids)
	}

	// Whitening.
	e.playPatBlt(0, 0, 5, 5, ropWHITENESS)
	if len(dev.solids) != 2 || dev.solids[1] != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("whiteness solids=%v", dev.solids)
	}

	// DSTINVERT.
	e.playPatBlt(0, 0, 5, 5, ropDSTINVERT)
	if dev.inverts != 1 {
		t.Fatalf("inverts=%d", dev.inverts)
	}

	// PATINVERT with a brush.
	e.playPatBlt(0, 0, 5, 5, ropPATINVERT)
	if dev.xors != 1 {
		t.Fatalf("xors=%d", dev.xors)
	}
	// PATINVERT with a null brush does nothing.
	e.dc.brush = stockBrush(5)
	e.playPatBlt(0, 0, 5, 5, ropPATINVERT)
	if dev.xors != 1 {
		t.Fatalf("null brush xor=%d", dev.xors)
	}

	// PATCOPY fills when a brush is selected.
	e.dc.brush = stockBrush(2)
	before := len(dev.rects)
	beforeRects := before + 1
	e.playPatBlt(0, 0, 5, 5, ropPATCOPY)
	if len(dev.rects) != before+1 {
		t.Fatal("patcopy did not fill")
	}
	// An unrecognised ROP3 is executed through its truth-table high byte
	// (0x34 here), not treated as PATCOPY: it needs the pattern and lands in
	// the generic ROP3 log with the original 32-bit code.
	before = len(dev.rops)
	e.playPatBlt(0, 0, 5, 5, 0x12345678)
	if len(dev.rects) != beforeRects || len(dev.rops) != before+1 || dev.rops[before].Rop != 0x12345678 || dev.rops[before].Rect != (RectL{Left: 0, Top: 0, Right: 5, Bottom: 5}) {
		t.Fatalf("unknown rop rects=%d rops=%+v", len(dev.rects), dev.rops)
	}
	// PATCOPY with a null brush does nothing.
	e.dc.brush = stockBrush(5)
	e.playPatBlt(0, 0, 5, 5, ropPATCOPY)
	if len(dev.rects) != beforeRects {
		t.Fatal("null brush patcopy filled")
	}
	// ROP_D is a no-op.
	e.dc.brush = stockBrush(0)
	e.playPatBlt(0, 0, 5, 5, ropD)
	if len(dev.rects) != beforeRects {
		t.Fatal("ropD filled")
	}
}

// ---------- text ----------

func TestDecodeEMFString(t *testing.T) {
	rec := bCat(make([]byte, 8), []byte("ABCD"), bU16('x'), bU16('y'))
	if got := decodeEMFString(rec, 8, 4, false); got != "ABCD" {
		t.Fatalf("ansi=%q", got)
	}
	// ANSI clamps to the record end.
	if got := decodeEMFString(rec, 8, 99, false); got != "ABCDx\x00y\x00" {
		t.Fatalf("ansi clamp=%q", got)
	}
	// Wide string.
	if got := decodeEMFString(rec, 12, 2, true); got != "xy" {
		t.Fatalf("wide=%q", got)
	}
	// Wide clamps to the record end.
	if got := decodeEMFString(rec, 12, 99, true); got != "xy" {
		t.Fatalf("wide clamp=%q", got)
	}
	// 非法偏移/长度直接返回空串，不做任何分配。
	if got := decodeEMFString(rec, -1, 4, false); got != "" {
		t.Fatalf("negative offset=%q", got)
	}
	if got := decodeEMFString(rec, len(rec), 4, true); got != "" {
		t.Fatalf("offset at end=%q", got)
	}
	if got := decodeEMFString(rec, 8, 0, true); got != "" {
		t.Fatalf("zero chars=%q", got)
	}
}

// ---------- regions / palettes / gradients ----------

func TestPlayRegionOp(t *testing.T) {
	data := encodeTestRegion([]RectL{{1, 2, 3, 4}})
	for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
		t.Run(RecordName(typ)+"/non-raster Fail", func(t *testing.T) {
			e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
			dev := e.dev.(*recDevice)
			e.off, e.idx = 96, 7
			before := e.dc.clone()
			rec := regionRecordAuto(typ, stockObjectFlag|4, 1, 1, data)
			if err := e.playRecord(typ, rec); err == nil {
				t.Fatal("expected unsupported error")
			} else {
				regionNeedUnsupported(t, err, e.off, e.idx, typ)
			}
			if len(dev.rects) != 0 || dev.inverts != 0 || len(e.Diagnostics()) != 0 {
				t.Fatalf("unsupported region drew or diagnosed: rects=%d inverts=%d diags=%v", len(dev.rects), dev.inverts, e.Diagnostics())
			}
			if !regionDCEqual(e.dc, before) {
				t.Fatal("unsupported region changed DC")
			}
		})

		t.Run(RecordName(typ)+"/non-raster Ignored", func(t *testing.T) {
			e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
			dev := e.dev.(*recDevice)
			rec := regionRecordAuto(typ, stockObjectFlag|4, 1, 1, data)
			if err := e.playRecord(typ, rec); err != nil {
				t.Fatal(err)
			}
			if len(dev.rects) != 0 || dev.inverts != 0 || len(e.Diagnostics()) != 0 {
				t.Fatalf("skipped region used rectangular fallback: rects=%d inverts=%d diags=%v", len(dev.rects), dev.inverts, e.Diagnostics())
			}
		})
	}

	// Malformed geometry is an error even for an ignored unsupported device.
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	e.off, e.idx = 31, 4
	bad := regionRecord(EMR_FILLRGN, RectL{0, 0, 3, 3}, stockObjectFlag|4, 0, 0, encodeTestRegion([]RectL{{0, 0, 2, 2}, {1, 1, 3, 3}}))
	regionNeedParseError(t, e.playRecord(EMR_FILLRGN, bad), ErrInvalidEMF, e.off, e.idx, EMR_FILLRGN)
}

func TestPlaySetPaletteEntries(t *testing.T) {
	strict := playHarness(ParseOptions{Strict: true})
	strict.off, strict.idx = 11, 3

	// Missing handle, zero handle and wrong object type are rejected strictly.
	if err := strict.playSetPaletteEntries(nil); !errors.Is(err, ErrTruncated) {
		t.Fatalf("nil err=%v", err)
	}
	strict.dc.objects[2] = &penObj{}
	for _, rec := range [][]byte{
		rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(0), bU32(0), bU32(1), []byte{1, 2, 3, 0})),
		rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(9), bU32(0), bU32(1), []byte{1, 2, 3, 0})),
		rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(2), bU32(0), bU32(1), []byte{1, 2, 3, 0})),
	} {
		err := strict.playSetPaletteEntries(rec)
		var pe *ParseError
		if !errors.As(err, &pe) || pe.Kind != ErrInvalidEMF || pe.Offset != 11 || pe.RecordIndex != 3 || pe.RecordType != EMR_SETPALETTEENTRIES || pe.Msg == "" {
			t.Fatalf("err=%#v, want located invalid error", err)
		}
	}

	pal := &paletteObj{}
	strict.dc.objects[1] = pal
	// Range limits are rejected before touching the palette.
	for _, rec := range [][]byte{
		rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(maxPaletteEntries+1), bU32(1))),
		rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(0), bU32(maxPaletteEntries+1))),
		rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(maxPaletteEntries), bU32(2))),
	} {
		err := strict.playSetPaletteEntries(rec)
		var pe *ParseError
		if !errors.As(err, &pe) || pe.Kind != ErrResourceLimit {
			t.Fatalf("range err=%v", err)
		}
	}
	if len(pal.entries) != 0 {
		t.Fatalf("rejected range changed palette: %v", pal.entries)
	}

	// Write two entries starting at index 1; the slice is extended with opaque entries.
	// LogPaletteEntry 字节序为 Red, Green, Blue, Flags；Flags 字节被忽略。
	rec := rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(1), bU32(2), []byte{10, 20, 30, 40}, []byte{40, 50, 60, 70}))
	if err := strict.playSetPaletteEntries(rec); err != nil {
		t.Fatalf("set entries: %v", err)
	}
	if len(pal.entries) != 3 {
		t.Fatalf("palette len=%d", len(pal.entries))
	}
	if pal.entries[0] != (color.RGBA{A: 255}) {
		t.Fatalf("prepended entry=%v", pal.entries[0])
	}
	if pal.entries[1] != (color.RGBA{R: 10, G: 20, B: 30, A: 255}) ||
		pal.entries[2] != (color.RGBA{R: 40, G: 50, B: 60, A: 255}) {
		t.Fatalf("entries=%v", pal.entries)
	}
	// The Flags/Reserved byte is ignored rather than validated as zero.
	rec = rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(0), bU32(1), []byte{1, 2, 3, 0xFF}))
	if err := strict.playSetPaletteEntries(rec); err != nil {
		t.Fatalf("nonzero Reserved: %v", err)
	}
	if pal.entries[0] != (color.RGBA{R: 1, G: 2, B: 3, A: 255}) {
		t.Fatalf("entries[0]=%v", pal.entries[0])
	}

	// Fewer bytes than declared entries is rejected atomically.
	before := append([]color.RGBA(nil), pal.entries...)
	rec = rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(0), bU32(3), []byte{7, 8, 9, 0}))
	if err := strict.playSetPaletteEntries(rec); !errors.Is(err, ErrTruncated) {
		t.Fatalf("short payload err=%v", err)
	}
	if !reflect.DeepEqual(pal.entries, before) {
		t.Fatalf("short payload partially wrote palette: %v", pal.entries)
	}
	// Size smaller than the fixed fields is invalid.
	badSize := rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(0), bU32(0)))
	binary.LittleEndian.PutUint32(badSize[4:8], 16)
	if err := strict.playSetPaletteEntries(badSize); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("bad size err=%v", err)
	}
	// A zero entry count is a no-op at any in-range Start, including beyond
	// the current length; it must not extend the palette or emit a diagnostic.
	zeroBefore := append([]color.RGBA(nil), pal.entries...)
	for _, start := range []uint32{0, 100} {
		rec = rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(start), bU32(0)))
		if err := strict.playSetPaletteEntries(rec); err != nil {
			t.Fatalf("zero count at %d: %v", start, err)
		}
	}
	if !reflect.DeepEqual(pal.entries, zeroBefore) || len(strict.Diagnostics()) != 0 {
		t.Fatalf("zero count changed palette or diagnosed: entries=%v diags=%v", pal.entries, strict.Diagnostics())
	}
	if err := strict.playSetPaletteEntries(rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(maxPaletteEntries+1), bU32(0)))); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("zero count out of local range err=%v", err)
	}

	// Non-strict mode diagnoses and leaves the palette untouched.
	compat := playHarness(ParseOptions{Strict: false})
	cpal := &paletteObj{entries: []color.RGBA{{R: 9, A: 255}}}
	compat.dc.objects[1] = cpal
	if err := compat.playSetPaletteEntries(rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(100), bU32(0)))); err != nil {
		t.Fatalf("compat zero count err=%v", err)
	}
	if len(compat.Diagnostics()) != 0 || len(cpal.entries) != 1 {
		t.Fatalf("compat zero count diags=%+v entries=%v", compat.Diagnostics(), cpal.entries)
	}
	if err := compat.playSetPaletteEntries(rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(0), bU32(2), []byte{1, 2, 3, 0}))); err != nil {
		t.Fatalf("compat err=%v", err)
	}
	if len(compat.Diagnostics()) != 1 || cpal.entries[0] != (color.RGBA{R: 9, A: 255}) {
		t.Fatalf("compat diags=%+v entries=%v", compat.Diagnostics(), cpal.entries)
	}
}

func TestPlayResizePalette(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	e.off, e.idx = 17, 2

	e.dc.objects[1] = &paletteObj{entries: []color.RGBA{{R: 1, A: 255}, {R: 2, A: 255}, {R: 3, A: 255}}}
	// Zero and above 0x400 are rejected and leave the palette unchanged.
	for _, n := range []uint32{0, maxResizePaletteEntries + 1, math.MaxUint32} {
		err := e.playResizePalette(rawRec(EMR_RESIZEPALETTE, bCat(bU32(1), bU32(n))))
		var pe *ParseError
		if !errors.As(err, &pe) || pe.Kind != ErrInvalidEMF || pe.Offset != 17 || pe.RecordIndex != 2 || pe.RecordType != EMR_RESIZEPALETTE || pe.Msg == "" {
			t.Fatalf("resize n=%d err=%#v", n, err)
		}
	}
	if len(e.dc.objects[1].(*paletteObj).entries) != 3 {
		t.Fatal("invalid resize changed palette")
	}
	// Missing handle / wrong type.
	if err := e.playResizePalette(rawRec(EMR_RESIZEPALETTE, bCat(bU32(7), bU32(1)))); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("missing handle err=%v", err)
	}
	e.dc.objects[2] = &penObj{}
	if err := e.playResizePalette(rawRec(EMR_RESIZEPALETTE, bCat(bU32(2), bU32(1)))); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("wrong type err=%v", err)
	}

	// Shrink keeps the leading entries.
	if err := e.playResizePalette(rawRec(EMR_RESIZEPALETTE, bCat(bU32(1), bU32(2)))); err != nil {
		t.Fatal(err)
	}
	pal := e.dc.objects[1].(*paletteObj)
	if len(pal.entries) != 2 || pal.entries[0].R != 1 || pal.entries[1].R != 2 {
		t.Fatalf("shrink entries=%v", pal.entries)
	}
	// Equal size is a no-op resize.
	if err := e.playResizePalette(rawRec(EMR_RESIZEPALETTE, bCat(bU32(1), bU32(2)))); err != nil {
		t.Fatal(err)
	}
	if len(pal.entries) != 2 {
		t.Fatal("equal resize changed palette")
	}
	// Grow pads opaque entries.
	if err := e.playResizePalette(rawRec(EMR_RESIZEPALETTE, bCat(bU32(1), bU32(5)))); err != nil {
		t.Fatal(err)
	}
	if len(pal.entries) != 5 || pal.entries[4] != (color.RGBA{A: 255}) {
		t.Fatalf("grow entries=%v", pal.entries)
	}
	// Maximum accepted size.
	if err := e.playResizePalette(rawRec(EMR_RESIZEPALETTE, bCat(bU32(1), bU32(maxResizePaletteEntries)))); err != nil {
		t.Fatalf("max resize: %v", err)
	}
	if len(pal.entries) != maxResizePaletteEntries {
		t.Fatalf("max resize len=%d", len(pal.entries))
	}

	// Non-strict mode diagnoses and leaves the palette unchanged.
	compat := playHarness(ParseOptions{Strict: false})
	cpal := &paletteObj{entries: make([]color.RGBA, 2)}
	compat.dc.objects[1] = cpal
	if err := compat.playResizePalette(rawRec(EMR_RESIZEPALETTE, bCat(bU32(1), bU32(0)))); err != nil {
		t.Fatalf("compat err=%v", err)
	}
	if len(compat.Diagnostics()) != 1 || len(cpal.entries) != 2 {
		t.Fatalf("compat diags=%+v entries=%d", compat.Diagnostics(), len(cpal.entries))
	}
}

func TestPlayGradientFill(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)

	e.playGradientFill(nil)
	// nTri == 0 / negative.
	e.playGradientFill(gradientRec(EMR_GRADIENTFILL, 0))
	zeroBody := rawRec(EMR_GRADIENTFILL, bCat(make([]byte, 16), bU32(0), make([]byte, 16)))
	e.playGradientFill(zeroBody)
	if len(dev.fills) != 0 {
		t.Fatal("zero gradient drew")
	}

	// Three vertices produce a polygon fill.
	pts := []PointL{{0, 0}, {10, 0}, {0, 10}}
	e.playGradientFill(gradientRec(EMR_GRADIENTFILL, 3, pts...))
	if len(dev.fills) != 1 || len(dev.fills[0]) != 3 {
		t.Fatalf("gradient fills=%v", dev.fills)
	}

	// Declared count larger than bytes: loop breaks early.
	rec := gradientRec(EMR_GRADIENTFILL, 5, pts...)
	e.playGradientFill(rec)
	if len(dev.fills) != 2 {
		t.Fatalf("truncated gradient fills=%d", len(dev.fills))
	}

	// Fewer than 3 collected vertices: no fill.
	e.playGradientFill(gradientRec(EMR_GRADIENTFILL, 2, PointL{0, 0}, PointL{5, 5}))
	if len(dev.fills) != 2 {
		t.Fatal("two-vertex gradient filled")
	}
}

// ---------- playRecord dispatch branches ----------

func TestPlayRecordClipAndState(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})

	// SAVEDC then RESTOREDC.
	if err := e.playRecord(EMR_SETBKCOLOR, rawRec(EMR_SETBKCOLOR, []byte{1, 2, 3, 0})); err != nil {
		t.Fatalf("bkcolor: %v", err)
	}
	if err := e.playRecord(EMR_SAVEDC, []byte{33, 0, 0, 0, 8, 0, 0, 0}); err != nil {
		t.Fatalf("savedc: %v", err)
	}
	if err := e.playRecord(EMR_SETBKCOLOR, rawRec(EMR_SETBKCOLOR, []byte{9, 9, 9, 0})); err != nil {
		t.Fatalf("bkcolor2: %v", err)
	}
	if err := e.playRecord(EMR_RESTOREDC, rawRec(EMR_RESTOREDC, bI32(-1))); err != nil {
		t.Fatalf("restoredc: %v", err)
	}
	if e.dc.bkColor.Red != 1 {
		t.Fatalf("restore did not revert bkColor: %v", e.dc.bkColor)
	}

	// Clip rectangles: intersect, exclude, offset.
	if err := e.playRecord(EMR_INTERSECTCLIPRECT, rawRec(EMR_INTERSECTCLIPRECT, bCat(bI32(0), bI32(0), bI32(100), bI32(100)))); err != nil {
		t.Fatalf("intersect: %v", err)
	}
	if e.dc.clip == nil || len(e.dc.clip.rects) != 1 {
		t.Fatalf("clip after intersect=%v", e.dc.clip)
	}
	if err := e.playRecord(EMR_EXCLUDECLIPRECT, rawRec(EMR_EXCLUDECLIPRECT, bCat(bI32(10), bI32(10), bI32(20), bI32(20)))); err != nil {
		t.Fatalf("exclude: %v", err)
	}
	if len(e.dc.clip.rects) != 4 {
		t.Fatalf("clip after exclude=%v", e.dc.clip.rects)
	}
	if err := e.playRecord(EMR_OFFSETCLIPRGN, rawRec(EMR_OFFSETCLIPRGN, bCat(bI32(5), bI32(7)))); err != nil {
		t.Fatalf("offset: %v", err)
	}
	if e.dc.clip.rects[0].Left < 5 {
		t.Fatalf("offset clip=%v", e.dc.clip.rects)
	}
	// Offset with no clip is a no-op.
	e.dc.clip = nil
	if err := e.playRecord(EMR_OFFSETCLIPRGN, rawRec(EMR_OFFSETCLIPRGN, bCat(bI32(5), bI32(7)))); err != nil {
		t.Fatalf("offset nil: %v", err)
	}
	if e.dc.clip != nil {
		t.Fatal("offset created clip")
	}

	// SELECTCLIPPATH and EXTSELECTCLIPRGN dispatch.
	e.dc.clip = nil
	e.dc.path.moveTo(PointL{0, 0})
	e.dc.path.lineTo(PointL{10, 0})
	e.dc.path.lineTo(PointL{10, 10})
	e.dc.path.closeFigure()
	// SELECTCLIPPATH converts the current path into a device-space clip;
	// RGN_COPY replaces the unbounded default with that path region.
	if err := e.playRecord(EMR_SELECTCLIPPATH, rawRec(EMR_SELECTCLIPPATH, bU32(uint32(RgnCopy)))); err != nil {
		t.Fatalf("selectclippath: %v", err)
	}
	if e.dc.clipExpr == nil || e.dc.clipExpr.op != gdiClipPath || e.dc.metaSet || e.dc.clip != nil {
		t.Fatalf("SELECTCLIPPATH did not install path clip: clip=%v meta=%v/%v", e.dc.clip, e.dc.metaSet, e.dc.metaClip)
	}
	raster := &RasterDevice{emf: e, img: image.NewRGBA(image.Rect(0, 0, 16, 16))}
	if !raster.inClip(8, 2) || raster.inClip(2, 8) || raster.inClip(14, 14) {
		t.Fatal("triangular path clip mask is wrong")
	}
	// EXTSELECTCLIPRGN body order is [RgnDataSize, RegionMode, RgnData].
	if err := e.playRecord(EMR_EXTSELECTCLIPRGN, rawRec(EMR_EXTSELECTCLIPRGN, bCat(bU32(0), bU32(uint32(RgnCopy))))); err != nil {
		t.Fatalf("extselectcliprgn: %v", err)
	}
	if e.dc.clip != nil || e.dc.clipExpr != nil {
		t.Fatal("extselectcliprgn copy omitted data did not restore unbounded default")
	}
	if !raster.inClip(2, 8) || !raster.inClip(14, 14) {
		t.Fatal("reset clip is not unbounded")
	}
}

func TestPlayRecordObjectsAndPaths(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})

	// CREATEBRUSHINDIRECT, SELECTOBJECT, DELETEOBJECT.
	brush := rawRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(1), bU32(BS_SOLID), []byte{10, 20, 30, 0}, bU32(0)))
	if err := e.playRecord(EMR_CREATEBRUSHINDIRECT, brush); err != nil {
		t.Fatalf("createbrush: %v", err)
	}
	if _, ok := e.dc.objects[1].(*brushObj); !ok {
		t.Fatalf("brush not created: %v", e.dc.objects)
	}
	if err := e.playRecord(EMR_SELECTOBJECT, rawRec(EMR_SELECTOBJECT, bU32(1))); err != nil {
		t.Fatalf("select: %v", err)
	}
	if e.dc.brush != e.dc.objects[1].(*brushObj) {
		t.Fatal("brush not selected")
	}
	// Deleting the selected brush restores the default white stock brush and
	// removes the handle (MS-EMF §2.3.8.3).
	if err := e.playRecord(EMR_DELETEOBJECT, rawRec(EMR_DELETEOBJECT, bU32(1))); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, still := e.dc.objects[1]; still {
		t.Fatal("selected brush was not deleted")
	}
	if e.dc.brush == nil || e.dc.brush.brush.Style != BS_SOLID || e.dc.brush.brush.Color != (ColorRef{Red: 255, Green: 255, Blue: 255, Reserved: 255}) {
		t.Fatalf("default white brush not restored: %+v", e.dc.brush)
	}

	// MOVETOEX / LINETO in and out of path. Fixed-width geometry and path
	// records need a minimally sized record even without drawing.
	mustPlay := func(typ uint32, rec []byte) {
		t.Helper()
		if err := e.playRecord(typ, rec); err != nil {
			t.Fatalf("%s: %v", RecordName(typ), err)
		}
	}
	bare := func(typ uint32) []byte { return rawRec(typ, nil) }
	ptRec := func(typ uint32, x, y int32) []byte { return rawRec(typ, bCat(bI32(x), bI32(y))) }
	bounds := make([]byte, 16)
	mustPlay(EMR_MOVETOEX, ptRec(EMR_MOVETOEX, 3, 4))
	if e.dc.current != (PointL{3, 4}) {
		t.Fatalf("moveto current=%v", e.dc.current)
	}
	mustPlay(EMR_LINETO, ptRec(EMR_LINETO, 9, 9))
	if e.dc.current != (PointL{9, 9}) || len(e.dev.(*recDevice).strokes) != 1 {
		t.Fatalf("lineto current=%v strokes=%v", e.dc.current, e.dev.(*recDevice).strokes)
	}

	// Path lifecycle.
	mustPlay(EMR_BEGINPATH, bare(EMR_BEGINPATH))
	if !e.dc.inPath {
		t.Fatal("beginpath did not enter path mode")
	}
	mustPlay(EMR_MOVETOEX, ptRec(EMR_MOVETOEX, 0, 0))
	mustPlay(EMR_LINETO, ptRec(EMR_LINETO, 5, 0))
	if len(e.dc.path.pts) != 2 {
		t.Fatalf("path pts=%v", e.dc.path.pts)
	}
	mustPlay(EMR_CLOSEFIGURE, bare(EMR_CLOSEFIGURE))
	mustPlay(EMR_ENDPATH, bare(EMR_ENDPATH))
	if e.dc.inPath {
		t.Fatal("endpath left inPath set")
	}
	// ABORTPATH clears the path.
	mustPlay(EMR_ABORTPATH, bare(EMR_ABORTPATH))
	if len(e.dc.path.pts) != 0 || e.dc.inPath {
		t.Fatalf("abortpath path=%v inPath=%v", e.dc.path.pts, e.dc.inPath)
	}
	mustPlay(EMR_BEGINPATH, bare(EMR_BEGINPATH))
	mustPlay(EMR_MOVETOEX, ptRec(EMR_MOVETOEX, 0, 0))
	mustPlay(EMR_LINETO, ptRec(EMR_LINETO, 5, 0))
	mustPlay(EMR_ENDPATH, bare(EMR_ENDPATH))

	// FLATTENPATH / WIDENPATH.
	mustPlay(EMR_FLATTENPATH, bare(EMR_FLATTENPATH))
	mustPlay(EMR_WIDENPATH, bare(EMR_WIDENPATH))

	// FILLPATH / STROKEANDFILLPATH / STROKEPATH.
	dev := e.dev.(*recDevice)
	mustPlay(EMR_BEGINPATH, bare(EMR_BEGINPATH))
	mustPlay(EMR_MOVETOEX, ptRec(EMR_MOVETOEX, 0, 0))
	mustPlay(EMR_LINETO, ptRec(EMR_LINETO, 5, 0))
	mustPlay(EMR_FILLPATH, rawRec(EMR_FILLPATH, bounds))
	if dev.paths != 1 || len(e.dc.path.pts) != 0 || e.dc.inPath {
		t.Fatalf("fillpath paths=%d pts=%d inPath=%v", dev.paths, len(e.dc.path.pts), e.dc.inPath)
	}
	mustPlay(EMR_BEGINPATH, bare(EMR_BEGINPATH))
	mustPlay(EMR_MOVETOEX, ptRec(EMR_MOVETOEX, 0, 0))
	mustPlay(EMR_LINETO, ptRec(EMR_LINETO, 5, 0))
	mustPlay(EMR_STROKEANDFILLPATH, rawRec(EMR_STROKEANDFILLPATH, bounds))
	if dev.paths != 3 || len(e.dc.path.pts) != 0 || e.dc.inPath {
		t.Fatalf("strokeandfill paths=%d", dev.paths)
	}
	mustPlay(EMR_BEGINPATH, bare(EMR_BEGINPATH))
	mustPlay(EMR_MOVETOEX, ptRec(EMR_MOVETOEX, 0, 0))
	mustPlay(EMR_LINETO, ptRec(EMR_LINETO, 5, 0))
	mustPlay(EMR_STROKEPATH, rawRec(EMR_STROKEPATH, bounds))
	if dev.paths != 4 || len(e.dc.path.pts) != 0 || e.dc.inPath {
		t.Fatalf("strokepath paths=%d", dev.paths)
	}

	// EXTCREATEFONTINDIRECTW creates a font object.
	lf := make([]byte, 92)
	binary.LittleEndian.PutUint32(lf[0:], 24)
	binary.LittleEndian.PutUint32(lf[16:], 700)
	face := bCat(bU16('A'), bU16('r'), bU16('i'), bU16('a'), bU16(0))
	copy(lf[28:], face)
	fontBody := bCat(bU32(5), lf, face)
	if err := e.playRecord(EMR_EXTCREATEFONTINDIRECTW, rawRec(EMR_EXTCREATEFONTINDIRECTW, fontBody)); err != nil {
		t.Fatalf("extcreatefont: %v", err)
	}
	fo, ok := e.dc.objects[5].(*fontObj)
	if !ok || fo.face != "Aria" || fo.weight != 700 {
		t.Fatalf("font object = %#v", e.dc.objects[5])
	}
}

func TestPlayRecordObjectLimits(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, Limits: Limits{MaxObjects: 1}, UnsupportedPolicy: UnsupportedIgnored})
	e.dc.objects[9] = &penObj{}

	extBody := make([]byte, 44)
	binary.LittleEndian.PutUint32(extBody[24:], 1)
	// Each create record must report a resource limit error once the object
	// map is full.
	cases := []struct {
		typ  uint32
		body []byte
	}{
		{EMR_CREATEBRUSHINDIRECT, bCat(bU32(1), bU32(BS_SOLID), []byte{0, 0, 0, 0}, bU32(0))},
		{EMR_CREATEPEN, bCat(bU32(1), bU32(PS_SOLID), bI32(1), bI32(0), []byte{0, 0, 0, 0})},
		{EMR_EXTCREATEPEN, extBody},
		{EMR_CREATEDIBPATTERNBRUSHPT, make([]byte, 32)},
		{EMR_CREATEMONOBRUSH, make([]byte, 32)},
		// LogPalette Version 0x0300, one opaque entry at handle 1.
		{EMR_CREATEPALETTE, bCat(bU32(1), bU16(logPaletteVersion), bU16(1), []byte{0, 1, 2, 3})},
		{EMR_CREATECOLORSPACE, make([]byte, 12)},
		{EMR_CREATECOLORSPACEW, make([]byte, 12)},
	}
	for _, c := range cases {
		body := append([]byte(nil), c.body...)
		binary.LittleEndian.PutUint32(body[0:], 1)
		rec := rawRec(c.typ, body)
		err := e.playRecord(c.typ, rec)
		if err == nil {
			t.Fatalf("%s: expected limit error", RecordName(c.typ))
		}
		var pe *ParseError
		if !errors.As(err, &pe) || pe.Kind != ErrResourceLimit {
			t.Fatalf("%s: unexpected error %v", RecordName(c.typ), err)
		}
	}

	// In non-strict mode limit errors are swallowed.
	lax := playHarness(ParseOptions{Strict: false, Limits: Limits{MaxObjects: 1}})
	lax.dc.objects[9] = &penObj{}
	for _, c := range cases {
		body := append([]byte(nil), c.body...)
		binary.LittleEndian.PutUint32(body[0:], 1)
		beforeNext := lax.dc.nextHandle
		if err := lax.playRecord(c.typ, rawRec(c.typ, body)); err != nil {
			t.Fatalf("lax %s: %v", RecordName(c.typ), err)
		}
		if _, ok := lax.dc.objects[1].(*penObj); ok || len(lax.dc.objects) != 1 || lax.dc.nextHandle != beforeNext {
			t.Fatalf("lax %s modified table on rejected create", RecordName(c.typ))
		}
		if len(lax.Diagnostics()) != 0 {
			t.Fatalf("lax %s emitted limit diagnostic: %+v", RecordName(c.typ), lax.Diagnostics())
		}
	}
}

func TestPlayRecordPolyDispatch(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	dev := e.dev.(*recDevice)

	curve := []PointL{{0, 0}, {10, 10}, {20, 10}, {30, 0}}
	tri := []PointL{{0, 0}, {10, 0}, {10, 10}}
	bodies := []struct {
		typ  uint32
		body []byte
	}{
		{EMR_POLYGON, bCat(make([]byte, 16), bU32(3), ptsL(tri...))},
		{EMR_POLYLINE, bCat(make([]byte, 16), bU32(3), ptsL(tri...))},
		{EMR_POLYBEZIER, bCat(make([]byte, 16), bU32(4), ptsL(curve...))},
		{EMR_POLYBEZIERTO, bCat(make([]byte, 16), bU32(3), ptsL(curve[1:]...))},
		{EMR_POLYLINETO, bCat(make([]byte, 16), bU32(2), ptsL(PointL{1, 2}, PointL{3, 4}))},
		{EMR_POLYPOLYGON, bCat(make([]byte, 16), bU32(1), bU32(3), bU32(3), ptsL(tri...))},
		{EMR_POLYPOLYLINE, bCat(make([]byte, 16), bU32(1), bU32(3), bU32(3), ptsL(tri...))},
		{EMR_POLYGON16, bCat(make([]byte, 16), bU32(3), pts16(tri...))},
		{EMR_POLYLINE16, bCat(make([]byte, 16), bU32(3), pts16(tri...))},
		{EMR_POLYBEZIER16, bCat(make([]byte, 16), bU32(4), pts16(curve...))},
		{EMR_POLYBEZIERTO16, bCat(make([]byte, 16), bU32(3), pts16(curve[1:]...))},
		{EMR_POLYLINETO16, bCat(make([]byte, 16), bU32(2), pts16(PointL{1, 2}, PointL{3, 4}))},
		{EMR_POLYPOLYGON16, bCat(make([]byte, 16), bU32(1), bU32(3), bU32(3), pts16(tri...))},
		{EMR_POLYPOLYLINE16, bCat(make([]byte, 16), bU32(1), bU32(3), bU32(3), pts16(tri...))},
		{EMR_POLYDRAW, bCat(make([]byte, 16), bU32(2), ptsL(PointL{1, 1}, PointL{2, 2}), []byte{0x06, 0x02})},
		{EMR_POLYDRAW16, bCat(make([]byte, 16), bU32(2), pts16(PointL{1, 1}, PointL{2, 2}), []byte{0x06, 0x02})},
	}
	for _, c := range bodies {
		if err := e.playRecord(c.typ, rawRec(c.typ, c.body)); err != nil {
			t.Fatalf("%s: %v", RecordName(c.typ), err)
		}
	}
	if len(dev.fills) == 0 || len(dev.strokes) == 0 || len(dev.beziers) == 0 {
		t.Fatalf("dispatch produced fills=%d strokes=%d beziers=%d", len(dev.fills), len(dev.strokes), len(dev.beziers))
	}
}

func TestPlayRecordDrawingDispatch(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	dev := e.dev.(*recDevice)

	// SetPixelV.
	e.playRecord(EMR_SETPIXELV, rawRec(EMR_SETPIXELV, bCat(bI32(1), bI32(2), []byte{3, 4, 5, 0})))
	if len(dev.pixels) != 1 {
		t.Fatalf("pixels=%v", dev.pixels)
	}
	// ExtFloodFill validates its mode before requiring raster flood capability.
	if err := e.playRecord(EMR_EXTFLOODFILL, rawRec(EMR_EXTFLOODFILL, bCat(bI32(0), bI32(1), []byte{3, 4, 5, 0}, bU32(2)))); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("invalid flood fill mode err=%v", err)
	}
	if err := e.playRecord(EMR_EXTFLOODFILL, rawRec(EMR_EXTFLOODFILL, bCat(bI32(0), bI32(1), []byte{3, 4, 5, 0}, bU32(FLOODFILLSURFACE)))); err != nil {
		t.Fatalf("valid flood fill on non-raster Ignored policy: %v", err)
	}
	if len(dev.pixels) != 1 {
		t.Fatalf("flood fill must not use drawPixel: %v", dev.pixels)
	}

	// Region ops require real canonical geometry and a region-capable Raster
	// backend. A generic device must not substitute bounding-box callbacks.
	regionBefore := len(dev.rects)
	for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
		rec := regionRecordAuto(typ, stockObjectFlag|4, 1, 1, encodeTestRegion([]RectL{{0, 0, 10, 10}}))
		if err := e.playRecord(typ, rec); err != nil {
			t.Fatalf("%s on non-raster Ignored policy: %v", RecordName(typ), err)
		}
	}
	if dev.inverts != 0 || len(dev.rects) != regionBefore || len(e.Diagnostics()) != 0 {
		t.Fatalf("region dispatch inverts=%d addedRects=%d diags=%v", dev.inverts, len(dev.rects)-regionBefore, e.Diagnostics())
	}

	// Gradient fill.
	e.playRecord(EMR_GRADIENTFILL, gradientRec(EMR_GRADIENTFILL, 3, PointL{0, 0}, PointL{5, 0}, PointL{0, 5}))

	// Palettes: create, select, entries, resize. Check every dispatched result
	// and the stored values rather than only the presence of an object.
	if err := e.playRecord(EMR_CREATEPALETTE, rawRec(EMR_CREATEPALETTE, bCat(bU32(1), bU16(logPaletteVersion), bU16(1), []byte{10, 20, 30, 40}))); err != nil {
		t.Fatalf("create palette: %v", err)
	}
	pal, ok := e.dc.objects[1].(*paletteObj)
	if !ok || len(pal.entries) != 1 || pal.entries[0] != (color.RGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("palette not created with decoded Red/Green/Blue/Flags entries: %#v", e.dc.objects[1])
	}
	if err := e.playRecord(EMR_SELECTPALETTE, rawRec(EMR_SELECTPALETTE, bU32(1))); err != nil || e.dc.palette != pal {
		t.Fatalf("palette not selected: %v", err)
	}
	if err := e.playRecord(EMR_SETPALETTEENTRIES, rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(0), bU32(1), []byte{1, 2, 3, 4}))); err != nil {
		t.Fatalf("set palette entries: %v", err)
	}
	if len(pal.entries) != 1 || pal.entries[0] != (color.RGBA{R: 1, G: 2, B: 3, A: 255}) {
		t.Fatalf("palette entries not updated: %v", pal.entries)
	}
	if err := e.playRecord(EMR_RESIZEPALETTE, rawRec(EMR_RESIZEPALETTE, bCat(bU32(1), bU32(3)))); err != nil {
		t.Fatalf("resize palette: %v", err)
	}
	if len(pal.entries) != 3 || pal.entries[0] != (color.RGBA{R: 1, G: 2, B: 3, A: 255}) || pal.entries[2] != (color.RGBA{A: 255}) {
		t.Fatalf("palette not resized: %v", pal.entries)
	}

	// Color spaces: create, select, delete.
	e.playRecord(EMR_CREATECOLORSPACE, rawRec(EMR_CREATECOLORSPACE, bCat(bU32(2), make([]byte, 12))))
	if _, ok := e.dc.objects[2].(*colorSpaceObj); !ok {
		t.Fatalf("colorspace not created: %v", e.dc.objects)
	}
	e.playRecord(EMR_SETCOLORSPACE, rawRec(EMR_SETCOLORSPACE, bU32(2)))
	if e.dc.colorSpace == nil {
		t.Fatal("colorspace not selected")
	}
	e.playRecord(EMR_DELETECOLORSPACE, rawRec(EMR_DELETECOLORSPACE, bU32(2)))
	if _, ok := e.dc.objects[2]; ok {
		t.Fatal("colorspace not deleted")
	}

	// Text records.
	e.playExtTextOut(nil, false)
	e.playPolyTextOut(nil, false)
	e.playSmallTextOut(nil)
	if err := e.playRecord(EMR_EXTTEXTOUTW, rawRec(EMR_EXTTEXTOUTW, make([]byte, 48))); err != nil {
		t.Fatalf("exttextout: %v", err)
	}
	if err := e.playRecord(EMR_EXTTEXTOUTA, rawRec(EMR_EXTTEXTOUTA, make([]byte, 48))); err != nil {
		t.Fatalf("exttextouta: %v", err)
	}
	if err := e.playRecord(EMR_POLYTEXTOUTA, rawRec(EMR_POLYTEXTOUTA, make([]byte, 44))); err != nil {
		t.Fatalf("polytextouta: %v", err)
	}
	if err := e.playRecord(EMR_POLYTEXTOUTW, rawRec(EMR_POLYTEXTOUTW, make([]byte, 44))); err != nil {
		t.Fatalf("polytextoutw: %v", err)
	}
	if err := e.playRecord(EMR_SMALLTEXTOUT, rawRec(EMR_SMALLTEXTOUT, make([]byte, 28))); err != nil {
		t.Fatalf("smalltextout: %v", err)
	}

	// Bitmaps: dispatch through the record switch.
	dib := dibBitmapRec(64)
	for len(dib) < 88 {
		dib = append(dib, 0)
	}
	for _, typ := range []uint32{EMR_STRETCHDIBITS, EMR_SETDIBITSTODEVICE, EMR_STRETCHBLT, EMR_BITBLT, EMR_MASKBLT, EMR_ALPHABLEND, EMR_TRANSPARENTBLT} {
		if err := e.playRecord(typ, rawRec(typ, dib)); err != nil {
			t.Fatalf("%s: %v", RecordName(typ), err)
		}
	}
	if len(dev.dibs) == 0 {
		t.Fatal("bitmap dispatch drew nothing")
	}

	// PLGBLT.
	if err := e.playRecord(EMR_PLGBLT, rawRec(EMR_PLGBLT, dib)); err != nil {
		t.Fatalf("plgblt: %v", err)
	}

	// Arc dispatch.
	arcBody := bCat(bI32(0), bI32(0), bI32(100), bI32(100), bI32(0), bI32(50), bI32(100), bI32(50))
	for _, typ := range []uint32{EMR_ARC, EMR_CHORD, EMR_PIE, EMR_ARCTO} {
		if err := e.playRecord(typ, rawRec(typ, arcBody)); err != nil {
			t.Fatalf("%s: %v", RecordName(typ), err)
		}
	}
	if err := e.playRecord(EMR_ANGLEARC, rawRec(EMR_ANGLEARC, bCat(bI32(50), bI32(50), bU32(20), bF32(0), bF32(90)))); err != nil {
		t.Fatalf("anglearc: %v", err)
	}
	// RoundRect needs 32 bytes and must independently contribute draw callbacks.
	beforeRound := len(dev.rects)
	if err := e.playRecord(EMR_ROUNDRECT, rawRec(EMR_ROUNDRECT, bCat(bI32(0), bI32(0), bI32(20), bI32(20), bI32(5), bI32(5)))); err != nil {
		t.Fatalf("roundrect: %v", err)
	}
	if len(dev.rects) <= beforeRound {
		t.Fatalf("roundrect not drawn: %v", dev.rects)
	}
}
