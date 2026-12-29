package emf

import (
	"errors"
	"math"
	"testing"
)

func arcBody(box RectL, start, end PointL) []byte {
	return bCat(
		bI32(box.Left), bI32(box.Top), bI32(box.Right), bI32(box.Bottom),
		bI32(start.X), bI32(start.Y), bI32(end.X), bI32(end.Y),
	)
}

func angleArcBody(c PointL, radius uint32, startDeg, sweepDeg float32) []byte {
	return bCat(bI32(c.X), bI32(c.Y), bU32(radius), bF32(startDeg), bF32(sweepDeg))
}

func TestSetArcDirectionDefaultsAndValidation(t *testing.T) {
	if got := newDeviceContext().arcDir; got != AD_COUNTERCLOCKWISE {
		t.Fatalf("default arcDir=%d, want AD_COUNTERCLOCKWISE", got)
	}
	e := playHarness(ParseOptions{Strict: true})
	if e.dc.arcDir != AD_COUNTERCLOCKWISE {
		t.Fatalf("harness default arcDir=%d", e.dc.arcDir)
	}
	if err := e.playRecord(EMR_SETARCDIRECTION, rawRec(EMR_SETARCDIRECTION, bU32(AD_CLOCKWISE))); err != nil {
		t.Fatalf("valid clockwise: %v", err)
	}
	if e.dc.arcDir != AD_CLOCKWISE {
		t.Fatalf("arcDir=%d, want AD_CLOCKWISE", e.dc.arcDir)
	}
	if err := e.playRecord(EMR_SETARCDIRECTION, rawRec(EMR_SETARCDIRECTION, bU32(AD_COUNTERCLOCKWISE))); err != nil {
		t.Fatalf("valid counterclockwise: %v", err)
	}
	if e.dc.arcDir != AD_COUNTERCLOCKWISE {
		t.Fatalf("arcDir=%d, want AD_COUNTERCLOCKWISE", e.dc.arcDir)
	}

	// SAVEDC / RESTOREDC preserve and restore the arc direction.
	e.dc.saveDC()
	if err := e.playRecord(EMR_SETARCDIRECTION, rawRec(EMR_SETARCDIRECTION, bU32(AD_CLOCKWISE))); err != nil {
		t.Fatal(err)
	}
	if !e.dc.restoreDC(-1) || e.dc.arcDir != AD_COUNTERCLOCKWISE {
		t.Fatalf("restoreDC arcDir=%d ok=%v", e.dc.arcDir, e.dc.restoreDC(-1))
	}

	// Only the two defined enumeration values are accepted.
	for _, bad := range []uint32{0, 3, 7, 0xFFFFFFFF} {
		e.dc.arcDir = AD_COUNTERCLOCKWISE
		err := e.playRecord(EMR_SETARCDIRECTION, rawRec(EMR_SETARCDIRECTION, bU32(bad)))
		if !errors.Is(err, ErrInvalidEMF) {
			t.Fatalf("invalid direction %#x err=%v, want ErrInvalidEMF", bad, err)
		}
		if e.dc.arcDir != AD_COUNTERCLOCKWISE {
			t.Fatalf("invalid direction %#x changed state to %d", bad, e.dc.arcDir)
		}
	}
	// Truncated records do not alter state.
	e.dc.arcDir = AD_CLOCKWISE
	if err := e.playRecord(EMR_SETARCDIRECTION, rawRec(EMR_SETARCDIRECTION, nil)); !errors.Is(err, ErrTruncated) {
		t.Fatalf("short direction err=%v, want ErrTruncated", err)
	}
	if e.dc.arcDir != AD_CLOCKWISE {
		t.Fatalf("short direction changed state to %d", e.dc.arcDir)
	}
}

func TestSetArcDirectionCompatDiagnostics(t *testing.T) {
	e := playHarness(ParseOptions{})
	e.dc.arcDir = AD_CLOCKWISE
	if err := e.playRecord(EMR_SETARCDIRECTION, rawRec(EMR_SETARCDIRECTION, bU32(9))); err != nil {
		t.Fatalf("compat invalid direction returned %v", err)
	}
	if err := e.playRecord(EMR_SETARCDIRECTION, rawRec(EMR_SETARCDIRECTION, nil)); err != nil {
		t.Fatalf("compat short direction returned %v", err)
	}
	diags := e.Diagnostics()
	if len(diags) != 2 {
		t.Fatalf("diagnostics=%v, want 2 entries", diags)
	}
	for i, d := range diags {
		if d.RecordType != EMR_SETARCDIRECTION || d.Message == "" {
			t.Fatalf("diagnostic[%d]=%+v", i, d)
		}
	}
	if e.dc.arcDir != AD_CLOCKWISE {
		t.Fatalf("compat invalid direction changed state to %d", e.dc.arcDir)
	}
	if err := e.playRecord(EMR_SETARCDIRECTION, rawRec(EMR_SETARCDIRECTION, bU32(AD_COUNTERCLOCKWISE))); err != nil {
		t.Fatalf("compat valid direction: %v", err)
	}
	if e.dc.arcDir != AD_COUNTERCLOCKWISE {
		t.Fatalf("compat valid direction left state %d", e.dc.arcDir)
	}
}

func TestSetArcDirectionStream(t *testing.T) {
	if _, err := Parse(buildEMF(emfRec(EMR_SETARCDIRECTION, bU32(9))), nil); err != nil {
		t.Fatalf("strict Parse is structural and should accept well-sized body: %v", err)
	}
	e, err := Parse(buildEMF(emfRec(EMR_SETARCDIRECTION, bU32(9))), &recDevice{})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Play(); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("invalid stream direction Play err=%v, want ErrInvalidEMF", err)
	}
	if _, err := ParseWithOptions(buildEMF(emfRec(EMR_SETARCDIRECTION, bU32(9))), &recDevice{}, ParseOptions{}); err != nil {
		t.Fatalf("compat Parse: %v", err)
	}
	compat, err := ParseWithOptions(buildEMF(emfRec(EMR_SETARCDIRECTION, bU32(9))), &recDevice{}, ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	compatDev := compat.dev.(*recDevice)
	if err := compat.Play(); err != nil {
		t.Fatalf("compat Play: %v", err)
	}
	if len(compat.Diagnostics()) == 0 || len(compatDev.strokes) != 0 {
		t.Fatalf("compat diagnostics=%v strokes=%d", compat.Diagnostics(), len(compatDev.strokes))
	}
	// A short SETARCDIRECTION record is structurally rejected in strict mode.
	if _, err := Parse(buildEMF(emfRec(EMR_SETARCDIRECTION, nil)), nil); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("strict short direction err=%v, want ErrInvalidEMF", err)
	}

	box := RectL{10, 10, 90, 90}
	right := PointL{90, 50}
	bottom := PointL{50, 90}
	stream := buildEMF(
		emfRec(EMR_SETARCDIRECTION, bU32(AD_CLOCKWISE)),
		emfRec(EMR_ARCTO, arcBody(box, right, bottom)),
		emfRec(EMR_SETARCDIRECTION, bU32(AD_COUNTERCLOCKWISE)),
		emfRec(EMR_ARCTO, arcBody(box, right, bottom)),
	)
	dev := &recDevice{}
	real, err := Parse(stream, dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := real.Play(); err != nil {
		t.Fatal(err)
	}
	if len(dev.strokes) != 2 {
		t.Fatalf("strokes=%d, want 2", len(dev.strokes))
	}
	cw := dev.strokes[0]
	for _, p := range cw[1:] {
		if p.X < 50 || p.Y < 50 {
			t.Fatalf("clockwise ARC TO left bottom-right quadrant: %v", p)
		}
	}
	ccw := dev.strokes[1]
	// The stroke begins at the previous current position, then the normalized arc start.
	if len(ccw) < 4 || ccw[0] != (PointL{50, 90}) || ccw[1] != right {
		t.Fatalf("counterclockwise ARC TO prefix=%v, want previous current then %v", ccw[:2], right)
	}
	if ccw[len(ccw)-2].X >= 50 {
		t.Fatalf("counterclockwise ARC TO did not finish from the left: %v", ccw)
	}
	if ccw[2].Y >= 50 {
		t.Fatalf("counterclockwise ARC TO first arc step not on top side: %v", ccw[:4])
	}
	if real.dc.current != bottom {
		t.Fatalf("final current=%v, want %v", real.dc.current, bottom)
	}
}

func TestArcDirectionSamplingQuadrants(t *testing.T) {
	box := RectL{10, 10, 90, 90}
	right := PointL{90, 50}
	bottom := PointL{50, 90}
	ccw := sampleArcPoints(box, right, bottom, AD_COUNTERCLOCKWISE)
	cw := sampleArcPoints(box, right, bottom, AD_CLOCKWISE)
	if len(ccw) < 2 || len(cw) < 2 {
		t.Fatalf("short arcs ccw=%d cw=%d", len(ccw), len(cw))
	}
	if ccw[0] != right || ccw[len(ccw)-1] != bottom {
		t.Fatalf("ccw endpoints %v .. %v", ccw[0], ccw[len(ccw)-1])
	}
	if cw[0] != right || cw[len(cw)-1] != bottom {
		t.Fatalf("cw endpoints %v .. %v", cw[0], cw[len(cw)-1])
	}
	if ccw[1].X > 90 || ccw[1].Y >= 50 {
		t.Fatalf("ccw first step should climb from the right: %v", ccw[1])
	}
	if len(cw) >= len(ccw)/2 {
		t.Fatalf("cw short arc len=%d not shorter than long ccw len=%d", len(cw), len(ccw))
	}
	var topLeft, bottomLeft bool
	for _, p := range ccw {
		if p.X < 10 || p.X > 90 || p.Y < 10 || p.Y > 90 {
			t.Fatalf("ccw point outside bounds: %v", p)
		}
		if p.X >= 70 && p.Y >= 70 {
			t.Fatalf("ccw long arc entered bottom-right quadrant: %v", p)
		}
		if p.X <= 30 && p.Y <= 30 {
			topLeft = true
		}
		if p.X <= 30 && p.Y >= 70 {
			bottomLeft = true
		}
	}
	if !topLeft || !bottomLeft {
		t.Fatalf("ccw arc missed quadrants topLeft=%v bottomLeft=%v", topLeft, bottomLeft)
	}
	for _, p := range cw {
		if p.X < 50 || p.Y < 50 {
			t.Fatalf("cw short arc left bottom-right quadrant: %v", p)
		}
	}
	if cw[1].X <= 50 || cw[1].Y <= 50 {
		t.Fatalf("cw first step should descend from the right: %v", cw[1])
	}
	// Unknown/zero direction falls back to the default counterclockwise.
	if got := sampleArcPoints(box, right, bottom, 0); len(got) != len(ccw) {
		t.Fatalf("zero direction len=%d, want ccw len=%d", len(got), len(ccw))
	} else {
		for i := range got {
			if got[i] != ccw[i] {
				t.Fatalf("zero direction differs at %d: %v vs %v", i, got[i], ccw[i])
			}
		}
	}
}

func TestArcDirectionNormalizedEndpointsAndFullCircle(t *testing.T) {
	box := RectL{10, 10, 90, 90}
	ccw := sampleArcPoints(box, PointL{90, 50}, PointL{80, 20}, AD_COUNTERCLOCKWISE)
	cw := sampleArcPoints(box, PointL{90, 50}, PointL{78, 22}, AD_CLOCKWISE)
	wantEnd := PointL{78, 22}
	if got := ccw[len(ccw)-1]; absI32(got.X-wantEnd.X) > 1 || absI32(got.Y-wantEnd.Y) > 1 {
		t.Fatalf("normalized end=%v, want about %v", got, wantEnd)
	}
	if len(cw) < 2 || cw[1].Y <= 50 {
		t.Fatalf("clockwise long arc should descend first: %v", cw[:2])
	}
	if absI32(cw[len(cw)-1].X-wantEnd.X) > 1 || absI32(cw[len(cw)-1].Y-wantEnd.Y) > 1 {
		t.Fatalf("normalized clockwise end=%v, want about %v", cw[len(cw)-1], wantEnd)
	}
	if len(cw) < 2*len(ccw) {
		t.Fatalf("cw long arc len=%d, ccw short len=%d", len(cw), len(ccw))
	}
	if len(ccw[1:len(ccw)-1]) == 0 {
		t.Fatal("ccw short arc has no intermediate samples")
	}
	for _, p := range ccw {
		if p.X < 10 || p.X > 90 || p.Y < 10 || p.Y > 90 {
			t.Fatalf("ccw point outside box: %v", p)
		}
	}
	for _, dir := range []uint32{AD_COUNTERCLOCKWISE, AD_CLOCKWISE} {
		full := sampleArcPoints(box, PointL{90, 50}, PointL{90, 50}, dir)
		if len(full) < 49 || full[0] != full[len(full)-1] {
			t.Fatalf("dir %d full circle len=%d first=%v last=%v", dir, len(full), full[0], full[len(full)-1])
		}
		var minX, maxX, minY, maxY int32 = full[0].X, full[0].X, full[0].Y, full[0].Y
		for _, p := range full {
			if p.X < minX {
				minX = p.X
			}
			if p.X > maxX {
				maxX = p.X
			}
			if p.Y < minY {
				minY = p.Y
			}
			if p.Y > maxY {
				maxY = p.Y
			}
		}
		if minX != 10 || maxX != 90 || minY != 10 || maxY != 90 {
			t.Fatalf("dir %d full circle bounds x=%d..%d y=%d..%d", dir, minX, maxX, minY, maxY)
		}
	}

	// Full int32-range boxes must not overflow when computing center/radius.
	extreme := RectL{math.MinInt32, math.MinInt32, math.MaxInt32, math.MaxInt32}
	pts := sampleArcPoints(extreme, PointL{math.MinInt32, 0}, PointL{math.MaxInt32, 0}, AD_CLOCKWISE)
	if len(pts) < 2 || len(pts) > maxArcSegs+1 {
		t.Fatalf("extreme arc len=%d", len(pts))
	}
}

func absI32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestArcFamilyStrictAndCompatMalformed(t *testing.T) {
	for _, typ := range []uint32{EMR_ARC, EMR_CHORD, EMR_PIE, EMR_ARCTO} {
		e := playHarness(ParseOptions{Strict: true})
		dev := e.dev.(*recDevice)
		e.dc.current = PointL{4, 5}
		if err := e.playRecord(typ, rawRec(typ, make([]byte, 8))); !errors.Is(err, ErrTruncated) {
			t.Fatalf("strict short %s err=%v, want ErrTruncated", RecordName(typ), err)
		}
		if len(dev.arcs) != 0 || len(dev.strokes) != 0 || len(e.dc.path.pts) != 0 || e.dc.current != (PointL{4, 5}) {
			t.Fatalf("strict short %s had side effects", RecordName(typ))
		}
		compat := playHarness(ParseOptions{})
		compatDev := compat.dev.(*recDevice)
		compat.dc.current = PointL{4, 5}
		if err := compat.playRecord(typ, rawRec(typ, make([]byte, 8))); err != nil {
			t.Fatalf("compat short %s err=%v", RecordName(typ), err)
		}
		diags := compat.Diagnostics()
		if len(diags) != 1 || diags[0].RecordType != typ {
			t.Fatalf("compat short %s diagnostics=%v", RecordName(typ), diags)
		}
		if len(compatDev.arcs) != 0 || len(compatDev.strokes) != 0 || len(compat.dc.path.pts) != 0 || compat.dc.current != (PointL{4, 5}) {
			t.Fatalf("compat short %s had side effects", RecordName(typ))
		}
	}

	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	e.dc.current = PointL{4, 5}
	if err := e.playRecord(EMR_ANGLEARC, rawRec(EMR_ANGLEARC, make([]byte, 8))); !errors.Is(err, ErrTruncated) {
		t.Fatalf("strict short ANGLEARC err=%v", err)
	}
	if len(dev.strokes) != 0 || len(e.dc.path.pts) != 0 || e.dc.current != (PointL{4, 5}) {
		t.Fatal("strict short ANGLEARC had side effects")
	}
	compat := playHarness(ParseOptions{})
	compatDev := compat.dev.(*recDevice)
	compat.dc.current = PointL{4, 5}
	if err := compat.playRecord(EMR_ANGLEARC, rawRec(EMR_ANGLEARC, make([]byte, 8))); err != nil {
		t.Fatalf("compat short ANGLEARC err=%v", err)
	}
	if diags := compat.Diagnostics(); len(diags) != 1 || diags[0].RecordType != EMR_ANGLEARC {
		t.Fatalf("compat short ANGLEARC diagnostics=%v", diags)
	}
	if len(compatDev.strokes) != 0 || len(compat.dc.path.pts) != 0 || compat.dc.current != (PointL{4, 5}) {
		t.Fatal("compat short ANGLEARC had side effects")
	}

	// Real stream: strict Parse rejects undersized records structurally.
	shortData := buildEMF(emfRec(EMR_ARC, make([]byte, 8)))
	if _, err := Parse(shortData, nil); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("strict Parse short ARC err=%v, want ErrInvalidEMF", err)
	}
	streamDev := &recDevice{}
	lax, err := ParseWithOptions(shortData, streamDev, ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := lax.Play(); err != nil {
		t.Fatalf("compat Play short ARC: %v", err)
	}
	if len(streamDev.arcs) != 0 || len(streamDev.strokes) != 0 {
		t.Fatalf("compat stream short ARC drew arcs=%v strokes=%v", streamDev.arcs, streamDev.strokes)
	}
	diags := lax.Diagnostics()
	if len(diags) != 1 || diags[0].RecordType != EMR_ARC {
		t.Fatalf("compat stream short ARC diagnostics=%v", diags)
	}
}

func TestArcToPathAndNormalizedEndpoint(t *testing.T) {
	box := RectL{10, 10, 90, 90}
	rawEnd := PointL{80, 20}
	rec := rawRec(EMR_ARCTO, arcBody(box, PointL{90, 50}, rawEnd))
	want := sampleArcPoints(box, PointL{90, 50}, PointL{78, 22}, AD_COUNTERCLOCKWISE)
	if len(want) < 3 || want[0] != (PointL{90, 50}) || want[1] == (PointL{90, 50}) {
		t.Fatalf("unexpected ccw oracle samples: %v", want)
	}

	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	e.dc.current = PointL{5, 5}
	if err := e.playArcTo(rec); err != nil {
		t.Fatal(err)
	}
	if len(dev.strokes) != 1 {
		t.Fatalf("strokes=%d, want 1", len(dev.strokes))
	}
	got := dev.strokes[0]
	if len(got) != len(want)+1 || got[0] != (PointL{5, 5}) {
		t.Fatalf("stroke len=%d prefix=%v, want len %d starting at current", len(got), got[0], len(want)+1)
	}
	for i, p := range want {
		if got[i+1] != p {
			t.Fatalf("stroke point %d=%v, want %v", i+1, got[i+1], p)
		}
	}
	last := want[len(want)-1]
	if e.dc.current != last {
		t.Fatalf("current=%v, want actual sampled endpoint %v", e.dc.current, last)
	}
	if e.dc.current == rawEnd {
		t.Fatal("current must be normalized to the arc endpoint, not raw End")
	}

	// In-path from an already open figure: connect current to normalized start,
	// then trace the arc as line segments without emitting a stroke.
	e.dc.inPath = true
	e.dc.path.reset()
	e.dc.path.moveTo(PointL{5, 5})
	e.dc.current = PointL{5, 5}
	if err := e.playArcTo(rec); err != nil {
		t.Fatal(err)
	}
	if len(dev.strokes) != 1 {
		t.Fatalf("in-path arc stroked: %d", len(dev.strokes))
	}
	path := e.dc.path.pts
	if len(path) != len(want)+1 {
		t.Fatalf("path len=%d, want %d", len(path), len(want)+1)
	}
	if !path[0].Move || path[0].P != (PointL{5, 5}) {
		t.Fatalf("path[0]=%+v, want Move(5,5)", path[0])
	}
	if path[1].Move || path[1].P != want[0] {
		t.Fatalf("path[1]=%+v, want Line to normalized start %v", path[1], want[0])
	}
	for i, p := range want[1:] {
		pp := path[i+2]
		if pp.Move || pp.Curve || pp.Close || pp.P != p {
			t.Fatalf("path[%d]=%+v, want line %v", i+2, pp, p)
		}
	}
	if e.dc.current != last {
		t.Fatalf("in-path current=%v, want %v", e.dc.current, last)
	}

	// In-path into an empty path: begin a figure at the current position.
	e.dc.path.reset()
	e.dc.current = PointL{7, 9}
	if err := e.playArcTo(rec); err != nil {
		t.Fatal(err)
	}
	path = e.dc.path.pts
	if len(path) != len(want)+1 {
		t.Fatalf("empty-path len=%d, want %d", len(path), len(want)+1)
	}
	if !path[0].Move || path[0].P != (PointL{7, 9}) || path[1].Move || path[1].P != want[0] {
		t.Fatalf("empty-path prefix=%+v %+v", path[0], path[1])
	}
	for i, p := range want[1:] {
		if pp := path[i+2]; pp.Move || pp.Curve || pp.Close || pp.P != p {
			t.Fatalf("empty-path[%d]=%+v, want line %v", i+2, pp, p)
		}
	}
}

func TestArcToDirectionAndSubsequentPath(t *testing.T) {
	box := RectL{10, 10, 90, 90}
	ccwWant := sampleArcPoints(box, PointL{90, 50}, PointL{50, 90}, AD_COUNTERCLOCKWISE)
	cwWant := sampleArcPoints(box, PointL{90, 50}, PointL{50, 90}, AD_CLOCKWISE)
	rec := rawRec(EMR_ARCTO, arcBody(box, PointL{90, 50}, PointL{50, 90}))
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	e.dc.current = PointL{20, 20}
	if err := e.playRecord(EMR_ARCTO, rec); err != nil {
		t.Fatal(err)
	}
	e.dc.arcDir = AD_CLOCKWISE
	if err := e.playRecord(EMR_ARCTO, rec); err != nil {
		t.Fatal(err)
	}
	if len(dev.strokes) != 2 {
		t.Fatalf("strokes=%d, want 2", len(dev.strokes))
	}
	first, second := dev.strokes[0], dev.strokes[1]
	if len(first) != len(ccwWant)+1 || first[0] != (PointL{20, 20}) {
		t.Fatalf("first stroke len=%d first=%v", len(first), first[0])
	}
	for i, p := range ccwWant {
		if first[i+1] != p {
			t.Fatalf("first stroke point %d=%v want %v", i+1, first[i+1], p)
		}
	}
	if len(second) != len(cwWant)+1 || second[0] != (PointL{50, 90}) {
		t.Fatalf("second stroke should start from previous endpoint: len=%d first=%v", len(second), second[0])
	}
	for i, p := range cwWant {
		if second[i+1] != p {
			t.Fatalf("second stroke point %d=%v want %v", i+1, second[i+1], p)
		}
	}

	// A new arc after CLOSEFIGURE starts a fresh figure at current in the path.
	e2 := playHarness(ParseOptions{Strict: true})
	dev2 := e2.dev.(*recDevice)
	e2.dc.inPath = true
	e2.dc.path.moveTo(PointL{1, 1})
	e2.dc.path.lineTo(PointL{3, 1})
	e2.dc.path.closeFigure()
	e2.dc.current = PointL{6, 7}
	if err := e2.playRecord(EMR_ARCTO, rec); err != nil {
		t.Fatal(err)
	}
	if len(dev2.strokes) != 0 {
		t.Fatal("in-path continued figure stroked")
	}
	path := e2.dc.path.pts
	if len(path) != len(ccwWant)+4 {
		t.Fatalf("continued path len=%d, want %d", len(path), len(ccwWant)+4)
	}
	if !path[3].Move || path[3].P != (PointL{6, 7}) || path[4].Move || path[4].P != ccwWant[0] {
		t.Fatalf("continued path prefix=%+v %+v", path[3], path[4])
	}
	if path[2].Close != true {
		t.Fatalf("previous figure close marker lost: %+v", path[2])
	}
}

func expectedAnglePoint(c PointL, radius uint32, deg float64) PointL {
	rad := deg * math.Pi / 180
	return PointL{
		X: roundClamp(float64(c.X) + float64(radius)*math.Cos(rad)),
		Y: roundClamp(float64(c.Y) - float64(radius)*math.Sin(rad)),
	}
}

func TestAngleArcCompassAndSweep(t *testing.T) {
	c := PointL{50, 50}
	const r = 30
	cases := []struct {
		name              string
		radius            uint32
		start, sweep      float32
		dir               uint32
		want              PointL
		checkWinding      bool
		wantPositiveSweep bool
	}{
		{"ccw90", r, 0, 90, AD_COUNTERCLOCKWISE, PointL{50, 20}, true, true},
		{"cwDirectionIgnored", r, 0, 90, AD_CLOCKWISE, PointL{50, 20}, true, true},
		{"neg90", r, 0, -90, AD_COUNTERCLOCKWISE, PointL{50, 80}, true, false},
		{"zeroSweep", r, 0, 0, AD_COUNTERCLOCKWISE, PointL{80, 50}, false, false},
		{"start90", r, 90, 90, AD_COUNTERCLOCKWISE, PointL{20, 50}, true, true},
		{"start90cwDirection", r, 90, 90, AD_CLOCKWISE, PointL{20, 50}, true, true},
		{"multiTurn450", r, 0, 450, AD_COUNTERCLOCKWISE, PointL{50, 20}, true, true},
		{"multiTurnNeg450", r, 0, -450, AD_COUNTERCLOCKWISE, PointL{50, 80}, true, false},
		{"fullCircle", r, 15, 360, AD_CLOCKWISE, PointL{79, 42}, true, true},
		{"fractionalStart", r, 45, 45, AD_COUNTERCLOCKWISE, PointL{50, 20}, true, true},
		{"radiusZero", 0, 0, 90, AD_COUNTERCLOCKWISE, PointL{50, 50}, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := playHarness(ParseOptions{Strict: true})
			dev := e.dev.(*recDevice)
			e.dc.arcDir = tc.dir
			e.dc.current = PointL{5, 5}
			rec := rawRec(EMR_ANGLEARC, angleArcBody(c, tc.radius, tc.start, tc.sweep))
			if err := e.playRecord(EMR_ANGLEARC, rec); err != nil {
				t.Fatalf("play: %v", err)
			}
			if len(dev.strokes) != 1 {
				t.Fatalf("strokes=%d, want 1", len(dev.strokes))
			}
			line := dev.strokes[0]
			if len(line) < 2 || line[0] != (PointL{5, 5}) {
				t.Fatalf("stroke=%v, want prefix current (5,5)", line)
			}
			wantStart := expectedAnglePoint(c, tc.radius, float64(tc.start))
			if line[1] != wantStart {
				t.Fatalf("arc start=%v, want %v", line[1], wantStart)
			}
			if e.dc.current != tc.want {
				t.Fatalf("current=%v, want %v", e.dc.current, tc.want)
			}
			if line[len(line)-1] != tc.want {
				t.Fatalf("stroke end=%v, want current %v", line[len(line)-1], tc.want)
			}
			if tc.checkWinding {
				a := line[1]
				b := line[2]
				// Cross product in Y-down coordinates: positive sweep goes upward.
				cross := (float64(a.X)-float64(c.X))*(float64(b.Y)-float64(c.Y)) - (float64(a.Y)-float64(c.Y))*(float64(b.X)-float64(c.X))
				if tc.wantPositiveSweep && !(cross < 0) {
					t.Fatalf("positive sweep did not move upward: start=%v next=%v cross=%v", a, b, cross)
				}
				if !tc.wantPositiveSweep && !(cross > 0) {
					t.Fatalf("negative sweep did not move downward: start=%v next=%v cross=%v", a, b, cross)
				}
			}
		})
	}
}

func TestAngleArcExtraTurnsAndPath(t *testing.T) {
	c := PointL{50, 50}
	const r = 30
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	e.dc.current = PointL{5, 5}
	rec := rawRec(EMR_ANGLEARC, angleArcBody(c, r, 0, 450))
	if err := e.playRecord(EMR_ANGLEARC, rec); err != nil {
		t.Fatal(err)
	}
	if len(dev.strokes) != 1 {
		t.Fatalf("strokes=%d", len(dev.strokes))
	}
	line := dev.strokes[0]
	quarter := sampleAngleArc(c, r, 0, 90)
	if len(line) >= 2*50 {
		t.Fatalf("multi-turn arc has only %d points, expected more than one revolution", len(line))
	}
	if len(line) <= len(quarter)+1 {
		t.Fatalf("multi-turn arc len=%d not longer than quarter turn len=%d", len(line), len(quarter)+1)
	}
	if len(line) > maxArcSegs+2 {
		t.Fatalf("multi-turn arc len=%d exceeds cap", len(line))
	}
	var top, right, bottom, left bool
	for _, p := range line[1:] {
		d := math.Hypot(float64(p.X)-float64(c.X), float64(p.Y)-float64(c.Y))
		if math.Abs(d-r) > 1.5 {
			t.Fatalf("point %v is not on radius %d (dist=%v)", p, r, d)
		}
		if p.X >= 45 && p.X <= 55 && p.Y <= 21 {
			top = true
		}
		if p.X >= 79 && p.Y >= 45 && p.Y <= 55 {
			right = true
		}
		if p.X >= 45 && p.X <= 55 && p.Y >= 79 {
			bottom = true
		}
		if p.X <= 21 && p.Y >= 45 && p.Y <= 55 {
			left = true
		}
	}
	if !top || !right || !bottom || !left {
		t.Fatalf("450-degree sweep missed quadrants top=%v right=%v bottom=%v left=%v", top, right, bottom, left)
	}

	// In-path: current connects to arc start; arc is represented by line segments.
	e.dc.inPath = true
	e.dc.path.reset()
	e.dc.current = PointL{5, 5}
	rec90 := rawRec(EMR_ANGLEARC, angleArcBody(c, r, 0, 90))
	beforeStrokes := len(dev.strokes)
	if err := e.playRecord(EMR_ANGLEARC, rec90); err != nil {
		t.Fatal(err)
	}
	if len(dev.strokes) != beforeStrokes {
		t.Fatal("in-path ANGLEARC emitted a stroke")
	}
	path := e.dc.path.pts
	if len(path) < 3 {
		t.Fatalf("in-path ANGLEARC path too short: %+v", path)
	}
	if !path[0].Move || path[0].P != (PointL{5, 5}) {
		t.Fatalf("path[0]=%+v, want Move(5,5)", path[0])
	}
	if path[1].Move || path[1].P != (PointL{80, 50}) {
		t.Fatalf("path[1]=%+v, want Line to arc start (80,50)", path[1])
	}
	if path[2].P.Y >= 50 {
		t.Fatalf("path[2]=%+v, want upward from right start", path[2])
	}
	for i, p := range path[2:] {
		if p.Move || p.Curve || p.Close {
			t.Fatalf("path[%d]=%+v, want plain line segment", i+2, p)
		}
	}
	if last := path[len(path)-1].P; last != (PointL{50, 20}) {
		t.Fatalf("path last point=%v, want (50,20)", last)
	}
	if e.dc.current != (PointL{50, 20}) {
		t.Fatalf("in-path current=%v, want (50,20)", e.dc.current)
	}

	// A second arc in the same open figure continues without inserting Move.
	n := len(path)
	if err := e.playRecord(EMR_ANGLEARC, rec90); err != nil {
		t.Fatal(err)
	}
	path = e.dc.path.pts
	if len(path) <= n {
		t.Fatalf("second in-path arc appended nothing: len=%d", len(path))
	}
	for i, p := range path[n:] {
		if p.Move || p.Curve || p.Close {
			t.Fatalf("continued path[%d]=%+v, want line only", n+i, p)
		}
	}
	if path[n].P != (PointL{80, 50}) {
		t.Fatalf("continued arc first point=%v, want (80,50)", path[n].P)
	}
	if e.dc.current != (PointL{50, 20}) {
		t.Fatalf("continued current=%v", e.dc.current)
	}

	// Negative sweep in a fresh path after reset starts at current and goes down.
	e.dc.path.reset()
	e.dc.current = PointL{50, 20}
	if err := e.playRecord(EMR_ANGLEARC, rawRec(EMR_ANGLEARC, angleArcBody(c, r, 0, -90))); err != nil {
		t.Fatal(err)
	}
	path = e.dc.path.pts
	if len(path) < 3 || !path[0].Move || path[0].P != (PointL{50, 20}) {
		t.Fatalf("negative reset path prefix=%+v", path[:1])
	}
	if path[1].Move || path[1].P != (PointL{80, 50}) || path[2].P.Y <= 50 {
		t.Fatalf("negative reset path start=%+v %+v", path[1], path[2])
	}
	if last := path[len(path)-1].P; last != (PointL{50, 80}) || e.dc.current != (PointL{50, 80}) {
		t.Fatalf("negative reset last=%v current=%v", last, e.dc.current)
	}
}

func TestAngleArcDegenerateAndExtremeInputs(t *testing.T) {
	nan := float32(math.NaN())
	inf := float32(math.Inf(1))
	ninf := float32(math.Inf(-1))
	const maxF = float32(math.MaxFloat32)
	cases := []struct {
		name         string
		c            PointL
		radius       uint32
		start, sweep float32
	}{
		{"nanSweep", PointL{50, 50}, 30, 0, nan},
		{"posInfSweep", PointL{50, 50}, 30, 0, inf},
		{"negInfSweep", PointL{50, 50}, 30, 0, ninf},
		{"nanStart", PointL{50, 50}, 30, nan, 90},
		{"posInfStart", PointL{50, 50}, 30, inf, 90},
		{"hugePositive", PointL{50, 50}, 30, 0, 3.0e38},
		{"hugeNegative", PointL{50, 50}, 30, 0, -3.0e38},
		{"maxFloat", PointL{50, 50}, 30, 0, maxF},
		{"hugeStartAndSweep", PointL{50, 50}, 30, 1e30, 1e30},
		{"centerMaxRadiusMax", PointL{math.MaxInt32, math.MaxInt32}, math.MaxUint32, 0, 90},
		{"centerMinRadiusMax", PointL{math.MinInt32, math.MinInt32}, math.MaxUint32, 0, 90},
		{"mixedExtreme", PointL{math.MaxInt32, math.MinInt32}, math.MaxUint32, 45, -135},
		{"hugeRadiusZeroSweep", PointL{0, 0}, math.MaxUint32, 0, 0},
		{"tinyBoxRadius", PointL{50, 50}, 1, 0, 90},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := playHarness(ParseOptions{Strict: true})
			dev := e.dev.(*recDevice)
			e.dc.current = PointL{3, 4}
			rec := rawRec(EMR_ANGLEARC, angleArcBody(tc.c, tc.radius, tc.start, tc.sweep))
			if err := e.playRecord(EMR_ANGLEARC, rec); err != nil {
				t.Fatalf("play: %v", err)
			}
			if len(dev.strokes) != 1 {
				t.Fatalf("strokes=%d, want 1", len(dev.strokes))
			}
			line := dev.strokes[0]
			if len(line) < 2 || len(line) > maxArcSegs+2 {
				t.Fatalf("stroke len=%d out of [2,%d]", len(line), maxArcSegs+2)
			}
			if line[0] != (PointL{3, 4}) {
				t.Fatalf("stroke prefix=%v, want current", line[0])
			}
			if line[len(line)-1] != e.dc.current {
				t.Fatalf("current=%v, last stroke point=%v", e.dc.current, line[len(line)-1])
			}
		})
	}

	// Same extreme record through the public RasterDevice playback path.
	data := buildEMF(emfRec(EMR_ANGLEARC, angleArcBody(PointL{50, 50}, 30, 0, 3.0e38)))
	dev := NewRasterDevice(32, 32)
	e, err := Parse(data, dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	if dev.Image() == nil {
		t.Fatal("raster device produced no image")
	}
}

func TestAngleArcDispatchAndRecordOrder(t *testing.T) {
	c := PointL{50, 50}
	box := RectL{10, 10, 90, 90}
	stream := buildEMF(
		emfRec(EMR_SETARCDIRECTION, bU32(AD_CLOCKWISE)),
		emfRec(EMR_ANGLEARC, angleArcBody(c, 20, 0, 90)),
		emfRec(EMR_ARCTO, arcBody(box, PointL{90, 50}, PointL{50, 90})),
		emfRec(EMR_ANGLEARC, angleArcBody(c, 20, 0, 90)),
	)
	dev := &recDevice{}
	real, err := Parse(stream, dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := real.Play(); err != nil {
		t.Fatal(err)
	}
	if len(dev.strokes) != 3 {
		t.Fatalf("strokes=%d, want 3 (two ANGLEARC and one ARCTO)", len(dev.strokes))
	}
	first, arcTo, second := dev.strokes[0], dev.strokes[1], dev.strokes[2]
	if len(first) < 2 || first[len(first)-1] != (PointL{50, 30}) || real.dc.current != (PointL{50, 30}) {
		t.Fatalf("first ANGLEARC end=%v current=%v, want (50,30)", first[len(first)-1], real.dc.current)
	}
	if arcTo[0] != (PointL{50, 30}) {
		t.Fatalf("ARCTO should begin at prior current (50,30), got %v", arcTo[0])
	}
	if arcTo[1] != (PointL{90, 50}) {
		t.Fatalf("ARCTO normalized start=%v, want (90,50)", arcTo[1])
	}
	if len(arcTo) < 3 || arcTo[2].X < 50 || arcTo[2].Y < 50 {
		t.Fatalf("ARCTO did not follow clockwise direction after SETARCDIRECTION: %v", arcTo)
	}
	if arcTo[len(arcTo)-1] != (PointL{50, 90}) {
		t.Fatalf("ARCTO end=%v, want (50,90)", arcTo[len(arcTo)-1])
	}
	if second[0] != (PointL{50, 90}) {
		t.Fatalf("second ANGLEARC should begin at ARCTO endpoint (50,90), got %v", second[0])
	}
	if second[1] != (PointL{70, 50}) {
		t.Fatalf("second ANGLEARC start point=%v, want (70,50)", second[1])
	}
	if len(second) < 2 || second[len(second)-1] != (PointL{50, 30}) {
		t.Fatalf("second ANGLEARC end=%v, want (50,30)", second[len(second)-1])
	}
}
