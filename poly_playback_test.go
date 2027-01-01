package emf

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

type polyTBadCase struct {
	name string
	typ  uint32
	rec  []byte
	kind error
	msg  string
}

func polyTMalformedCases() []polyTBadCase {
	return []polyTBadCase{
		{"polybezier32", EMR_POLYBEZIER, polyRec(EMR_POLYBEZIER, PointL{0, 0}, PointL{1, 1}), ErrInvalidEMF, RecordName(EMR_POLYBEZIER) + " Count must be 1 + 3*n for one or more Bezier curves"},
		{"polygon32", EMR_POLYGON, polyRec(EMR_POLYGON, PointL{0, 0}), ErrInvalidEMF, RecordName(EMR_POLYGON) + " requires at least two vertices"},
		{"polyline32", EMR_POLYLINE, polyRec(EMR_POLYLINE, PointL{0, 0}), ErrInvalidEMF, RecordName(EMR_POLYLINE) + " requires at least two points for line segments"},
		{"polybezierto32", EMR_POLYBEZIERTO, polyRec(EMR_POLYBEZIERTO, PointL{0, 0}, PointL{1, 1}), ErrInvalidEMF, RecordName(EMR_POLYBEZIERTO) + " requires at least one three-point Bezier curve"},
		{"polylineto32", EMR_POLYLINETO, rawRec(EMR_POLYLINETO, bCat(make([]byte, 16), bU32(0))), ErrInvalidEMF, RecordName(EMR_POLYLINETO) + " requires at least one point for a line"},
		{"polypolyline32", EMR_POLYPOLYLINE, polyPolyRec(EMR_POLYPOLYLINE, []int{2, 1}, false, PointL{0, 0}, PointL{1, 0}, PointL{2, 2}), ErrInvalidEMF, RecordName(EMR_POLYPOLYLINE) + " group point count is less than 2"},
		{"polypolygon32", EMR_POLYPOLYGON, polyPolyRec(EMR_POLYPOLYGON, []int{3, 2}, false, PointL{0, 0}, PointL{1, 0}, PointL{2, 2}, PointL{3, 3}), ErrInvalidEMF, RecordName(EMR_POLYPOLYGON) + " group point counts exceed Count"},
		{"polybezier16", EMR_POLYBEZIER16, polyRec16(EMR_POLYBEZIER16, PointL{0, 0}, PointL{1, 1}), ErrInvalidEMF, RecordName(EMR_POLYBEZIER16) + " Count must be 1 + 3*n for one or more Bezier curves"},
		{"polygon16", EMR_POLYGON16, polyRec16(EMR_POLYGON16, PointL{0, 0}), ErrInvalidEMF, RecordName(EMR_POLYGON16) + " requires at least two vertices"},
		{"polyline16", EMR_POLYLINE16, polyRec16(EMR_POLYLINE16, PointL{0, 0}), ErrInvalidEMF, RecordName(EMR_POLYLINE16) + " requires at least two points for line segments"},
		{"polybezierto16", EMR_POLYBEZIERTO16, polyRec16(EMR_POLYBEZIERTO16, PointL{0, 0}, PointL{1, 1}), ErrInvalidEMF, RecordName(EMR_POLYBEZIERTO16) + " Count must be 3*n for one or more Bezier curves"},
		{"polylineto16", EMR_POLYLINETO16, rawRec(EMR_POLYLINETO16, bCat(make([]byte, 16), bU32(0))), ErrInvalidEMF, RecordName(EMR_POLYLINETO16) + " requires at least one point for a line"},
		{"polypolyline16", EMR_POLYPOLYLINE16, polyPolyRec(EMR_POLYPOLYLINE16, []int{2, 1}, true, PointL{0, 0}, PointL{1, 0}, PointL{2, 2}), ErrInvalidEMF, RecordName(EMR_POLYPOLYLINE16) + " group point count is less than 2"},
		{"polypolygon16", EMR_POLYPOLYGON16, polyPolyRec(EMR_POLYPOLYGON16, []int{3, 2}, true, PointL{0, 0}, PointL{1, 0}, PointL{2, 2}, PointL{3, 3}), ErrInvalidEMF, RecordName(EMR_POLYPOLYGON16) + " group point counts exceed Count"},
	}
}

func polyTCheckParseError(t *testing.T, err error, off int64, idx int, typ uint32, kind error, msg string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: expected %v %q, got nil", RecordName(typ), kind, msg)
	}
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("%s: error type %T, want *ParseError: %v", RecordName(typ), err, err)
	}
	if pe.Offset != off || pe.RecordIndex != idx || pe.RecordType != typ || pe.Kind != kind || pe.Msg != msg {
		t.Fatalf("%s: ParseError=%+v, want off=%d idx=%d type=%d kind=%v msg=%q", RecordName(typ), pe, off, idx, typ, kind, msg)
	}
	if !errors.Is(err, kind) || !strings.Contains(err.Error(), msg) || !strings.Contains(err.Error(), "offset") {
		t.Fatalf("%s: error text %q does not expose kind/offset/message", RecordName(typ), err.Error())
	}
}

func TestPolyStreamStrictMalformedAllFamilies(t *testing.T) {
	cases := polyTMalformedCases()
	if len(cases) != 14 {
		t.Fatalf("malformed table covers %d types, want 14", len(cases))
	}
	prefix := rawRec(EMR_MOVETOEX, bCat(bI32(7), bI32(8)))
	suffix := polyRec(EMR_POLYLINE, PointL{1, 1}, PointL{2, 2})
	off, idx := int64(88+len(prefix)), 3
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := buildEMF(prefix, tc.rec, suffix)

			parseDev := &recDevice{}
			if got, err := Parse(data, parseDev); got != nil || err == nil {
				t.Fatalf("strict Parse returned (%v, %v), want (nil, error)", got, err)
			} else {
				polyTCheckParseError(t, err, off, idx, tc.typ, tc.kind, tc.msg)
			}
			if !reflect.DeepEqual(parseDev, &recDevice{}) {
				t.Fatalf("strict Parse touched the playback device: %+v", parseDev)
			}
			polyTCheckParseError(t, Validate(data, ParseOptions{Strict: false}), off, idx, tc.typ, tc.kind, tc.msg)

			// Play on a context parsed leniently but switched to strict mode
			// still validates before any backend callback.
			playDev := &recDevice{}
			e, err := ParseWithOptions(data, playDev, ParseOptions{UnsupportedPolicy: UnsupportedIgnored})
			if err != nil {
				t.Fatalf("lenient Parse: %v", err)
			}
			e.opts.Strict = true
			polyTCheckParseError(t, e.Play(), off, idx, tc.typ, tc.kind, tc.msg)
			if playDev.beginCalls != 1 || playDev.endCalls != 1 {
				t.Fatalf("strict Play begin/end = %d/%d, want 1/1", playDev.beginCalls, playDev.endCalls)
			}
			if len(playDev.fills) != 0 || len(playDev.strokes) != 0 || len(playDev.beziers) != 0 || playDev.paths != 0 || len(playDev.pathData) != 0 {
				t.Fatalf("strict Play drew before rejecting record: %+v", playDev)
			}
			if e.dc.current != (PointL{}) || len(e.dc.path.pts) != 0 || e.dc.inPath || len(e.diags) != 0 {
				t.Fatalf("strict Play reached record playback: current=%v path=%d inPath=%v diags=%d", e.dc.current, len(e.dc.path.pts), e.dc.inPath, len(e.diags))
			}

			probe := &renderProbe{}
			polyTCheckParseError(t, PlayOnDevice(data, probe, 200, 200), off, idx, tc.typ, tc.kind, tc.msg)
			if len(probe.pathOps) != 0 || len(probe.fillRGBs) != 0 || len(probe.strokeRGBs) != 0 || len(probe.fillStrokes) != 0 || len(probe.fills) != 0 || probe.strokes != 0 || len(probe.concats) != 0 || len(probe.beginPages) != 0 || probe.endPages != 0 {
				t.Fatalf("PlayOnDevice reached probe for malformed input: %+v", probe)
			}
			if svg, err := RenderToSVG(data, 200, 200); svg != nil || err == nil {
				t.Fatalf("RenderToSVG returned (%d bytes, %v), want (nil, error)", len(svg), err)
			} else {
				polyTCheckParseError(t, err, off, idx, tc.typ, tc.kind, tc.msg)
			}
			if img, err := RenderToImage(data, 200, 200); img != nil || err == nil {
				t.Fatalf("RenderToImage returned (%v, %v), want (nil, error)", img, err)
			} else {
				polyTCheckParseError(t, err, off, idx, tc.typ, tc.kind, tc.msg)
			}
			// Strict Parse checks structure before starting playback: an existing raster image is left untouched.
			baseline := NewRasterDevice(200, 200)
			he := &EMF{header: EmrHeader{Bounds: RectL{Right: 200, Bottom: 200}}}
			baseline.beginPlayback(he)
			before := append([]byte(nil), baseline.img.Pix...)
			if got, err := Parse(data, baseline); got != nil || err == nil {
				t.Fatalf("strict raster Parse returned (%v, %v)", got, err)
			} else {
				polyTCheckParseError(t, err, off, idx, tc.typ, tc.kind, tc.msg)
			}
			if !reflect.DeepEqual(baseline.img.Pix, before) {
				t.Fatal("strict Parse modified the existing raster image while rejecting input")
			}
			probeDev := &recDevice{}
			if emb, perr := Parse(data, probeDev); emb != nil || perr == nil {
				t.Fatalf("probe Parse returned (%v,%v), want (nil,error)", emb, perr)
			} else {
				polyTCheckParseError(t, perr, off, idx, tc.typ, tc.kind, tc.msg)
			}
			if !reflect.DeepEqual(probeDev, &recDevice{}) {
				t.Fatalf("strict Parse drew onto probe: %+v", probeDev)
			}
		})
	}
}

func TestPolyStreamShortRecords(t *testing.T) {
	prefix := rawRec(EMR_MOVETOEX, bCat(bI32(3), bI32(4)))
	off, idx := int64(88+len(prefix)), 3
	for _, tc := range polyTMalformedCases() {
		t.Run(tc.name, func(t *testing.T) {
			data := buildEMF(prefix, emfRec(tc.typ, make([]byte, 8)), polyRec(EMR_POLYLINE, PointL{0, 0}, PointL{1, 1}))
			const msg = "record smaller than minimum size"
			_, err := Parse(data, &recDevice{})
			polyTCheckParseError(t, err, off, idx, tc.typ, ErrInvalidEMF, msg)
			polyTCheckParseError(t, Validate(data, ParseOptions{}), off, idx, tc.typ, ErrInvalidEMF, msg)

			dev := &recDevice{}
			e, err := ParseWithOptions(data, dev, ParseOptions{UnsupportedPolicy: UnsupportedIgnored})
			if err != nil {
				t.Fatalf("lenient Parse: %v", err)
			}
			if err := e.Play(); err != nil {
				t.Fatalf("lenient Play: %v", err)
			}
			diags := e.Diagnostics()
			if len(diags) != 1 || diags[0] != (Diagnostic{Offset: off, RecordIndex: idx, RecordType: tc.typ, Message: msg}) {
				t.Fatalf("short record diagnostics=%+v", diags)
			}
			// The following valid POLYLINE is still played exactly once.
			if len(dev.fills) != 0 || len(dev.strokes) != 1 || len(dev.strokes[0]) != 2 || len(dev.beziers) != 0 || dev.paths != 0 {
				t.Fatalf("short record compat playback=%+v", dev)
			}
			if e.dc.current != (PointL{3, 4}) {
				t.Fatalf("short record changed current to %v", e.dc.current)
			}
		})
	}
}

func TestPolyStreamTruncatedArrays(t *testing.T) {
	twoL := ptsL(PointL{0, 0}, PointL{10, 10})
	two16 := pts16(PointL{0, 0}, PointL{10, 10})
	cases := []struct {
		name string
		typ  uint32
		rec  []byte
		msg  string
	}{
		{"polygon points", EMR_POLYGON, rawRec(EMR_POLYGON, bCat(make([]byte, 16), bU32(4), twoL)), " point array truncated"},
		{"polyline16 points", EMR_POLYLINE16, rawRec(EMR_POLYLINE16, bCat(make([]byte, 16), bU32(3), two16)), " point array truncated"},
		{"polybezier points", EMR_POLYBEZIER, rawRec(EMR_POLYBEZIER, bCat(make([]byte, 16), bU32(7), ptsL(PointL{0, 0}, PointL{1, 1}, PointL{2, 2}, PointL{3, 3}))), " point array truncated"},
		{"polypolyline counts", EMR_POLYPOLYLINE, rawRec(EMR_POLYPOLYLINE, bCat(make([]byte, 16), bU32(2), bU32(0), bU32(2))), " point-count array truncated"},
		{"polypolygon16 points", EMR_POLYPOLYGON16, rawRec(EMR_POLYPOLYGON16, bCat(make([]byte, 16), bU32(1), bU32(3), bU32(3), two16)), " point array truncated"},
	}
	prefix := rawRec(EMR_MOVETOEX, bCat(bI32(-1), bI32(2)))
	suffix := polyRec(EMR_POLYGON, PointL{0, 0}, PointL{2, 0}, PointL{1, 1})
	off, idx := int64(88+len(prefix)), 3
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := RecordName(tc.typ) + tc.msg
			data := buildEMF(prefix, tc.rec, suffix)
			_, err := Parse(data, &recDevice{})
			polyTCheckParseError(t, err, off, idx, tc.typ, ErrTruncated, msg)
			polyTCheckParseError(t, Validate(data, ParseOptions{}), off, idx, tc.typ, ErrTruncated, msg)

			dev := &recDevice{}
			e, err := ParseWithOptions(data, dev, ParseOptions{UnsupportedPolicy: UnsupportedIgnored})
			if err != nil {
				t.Fatalf("lenient Parse: %v", err)
			}
			if err := e.Play(); err != nil {
				t.Fatalf("lenient Play: %v", err)
			}
			diags := e.Diagnostics()
			if len(diags) != 1 || diags[0] != (Diagnostic{Offset: off, RecordIndex: idx, RecordType: tc.typ, Message: msg}) {
				t.Fatalf("diagnostics=%+v, want one %s diagnostic", diags, RecordName(tc.typ))
			}
			if len(dev.fills) != 1 || len(dev.strokes) != 1 || len(dev.beziers) != 0 || dev.paths != 0 {
				t.Fatalf("malformed record left output or prefix/suffix missing: fills=%d strokes=%d beziers=%d paths=%d", len(dev.fills), len(dev.strokes), len(dev.beziers), dev.paths)
			}
			if !reflect.DeepEqual(dev.fills[0], []PointL{{0, 0}, {2, 0}, {1, 1}}) || !reflect.DeepEqual(dev.strokes[0], []PointL{{0, 0}, {2, 0}, {1, 1}, {0, 0}}) {
				t.Fatalf("suffix geometry corrupted: fills=%v strokes=%v", dev.fills, dev.strokes)
			}
			if e.dc.current != (PointL{-1, 2}) || len(e.dc.path.pts) != 0 {
				t.Fatalf("state after malformed record current=%v path=%d", e.dc.current, len(e.dc.path.pts))
			}
		})
	}
}

func TestPolyStreamLimitsStrictAndCompat(t *testing.T) {
	six := []PointL{{0, 0}, {1, 0}, {2, 1}, {3, 0}, {4, 1}, {5, 2}}
	cases := []struct {
		name   string
		typ    uint32
		rec    []byte
		limits Limits
		msg    string
	}{
		{"polyline declared count", EMR_POLYLINE, polyRec(EMR_POLYLINE, six...), Limits{MaxPoints: 2}, RecordName(EMR_POLYLINE) + " point count exceeds MaxPoints"},
		{"polygon16 declared count", EMR_POLYGON16, polyRec16(EMR_POLYGON16, six[:3]...), Limits{MaxPoints: 2}, RecordName(EMR_POLYGON16) + " point count exceeds MaxPoints"},
		{"polypolygon groups", EMR_POLYPOLYGON, polyPolyRec(EMR_POLYPOLYGON, []int{2, 2, 2}, false, six...), Limits{MaxPoints: 2}, RecordName(EMR_POLYPOLYGON) + " group count exceeds MaxPoints"},
		{"polypolyline16 points", EMR_POLYPOLYLINE16, polyPolyRec(EMR_POLYPOLYLINE16, []int{3}, true, six[:3]...), Limits{MaxPoints: 2}, RecordName(EMR_POLYPOLYLINE16) + " point count exceeds MaxPoints"},
	}
	prefix := rawRec(EMR_MOVETOEX, bCat(bI32(7), bI32(8)))
	suffix := polyRec(EMR_POLYGON, PointL{1, 1}, PointL{2, 2})
	off, idx := int64(88+len(prefix)), 3
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := buildEMF(prefix, tc.rec, suffix)
			opts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored, Limits: tc.limits}
			parseDev := &recDevice{}
			got, err := ParseWithOptions(data, parseDev, opts)
			if got != nil {
				t.Fatalf("strict Parse returned EMF %v with error %v", got, err)
			}
			polyTCheckParseError(t, err, off, idx, tc.typ, ErrResourceLimit, tc.msg)
			if !reflect.DeepEqual(parseDev, &recDevice{}) {
				t.Fatalf("strict Parse reached device: %+v", parseDev)
			}
			opts.Strict = false
			polyTCheckParseError(t, Validate(data, opts), off, idx, tc.typ, ErrResourceLimit, tc.msg)

			playDev := &recDevice{}
			e, err := ParseWithOptions(data, playDev, opts)
			if err != nil {
				t.Fatalf("lenient Parse: %v", err)
			}
			if err := e.Play(); err != nil {
				t.Fatalf("lenient Play: %v", err)
			}
			diags := e.Diagnostics()
			if len(diags) != 1 || diags[0] != (Diagnostic{Offset: off, RecordIndex: idx, RecordType: tc.typ, Message: tc.msg}) {
				t.Fatalf("diagnostics=%+v", diags)
			}
			if len(playDev.fills) != 1 || len(playDev.strokes) != 1 || len(playDev.beziers) != 0 || playDev.paths != 0 {
				t.Fatalf("compat output fills=%d strokes=%d beziers=%d paths=%d", len(playDev.fills), len(playDev.strokes), len(playDev.beziers), playDev.paths)
			}
			if e.dc.current != (PointL{7, 8}) {
				t.Fatalf("current=%v, want unchanged {7 8}", e.dc.current)
			}

			// Resource-limit diagnostics also apply when a lenient context is
			// switched to strict mode before Play.
			strictDev := &recDevice{}
			strict, err := ParseWithOptions(data, strictDev, opts)
			if err != nil {
				t.Fatalf("lenient Parse strict Play setup: %v", err)
			}
			strict.opts.Strict = true
			polyTCheckParseError(t, strict.Play(), off, idx, tc.typ, ErrResourceLimit, tc.msg)
			if strictDev.beginCalls != 1 || strictDev.endCalls != 1 || len(strictDev.fills) != 0 || len(strictDev.strokes) != 0 || strictDev.paths != 0 {
				t.Fatalf("strict limit Play device=%+v", strictDev)
			}
		})
	}
}

func TestPolyStreamCompatDiagnosticsAndContinue(t *testing.T) {
	prefix := rawRec(EMR_MOVETOEX, bCat(bI32(7), bI32(8)))
	first := polyRec(EMR_POLYLINE, PointL{1, 1}, PointL{20, 10}, PointL{30, 0})
	badPolygon := polyRec(EMR_POLYGON, PointL{9, 9})
	middle := polyRec(EMR_POLYGON, PointL{0, 0}, PointL{2, 0}, PointL{1, 1})
	badTruncated := rawRec(EMR_POLYLINE16, bCat(make([]byte, 16), bU32(3), pts16(PointL{0, 0}, PointL{5, 5})))
	last := polyPolyRec(EMR_POLYPOLYGON, []int{3, 2}, false, PointL{0, 0}, PointL{2, 0}, PointL{1, 1}, PointL{5, 5}, PointL{6, 6})
	data := buildEMF(prefix, first, badPolygon, middle, badTruncated, last)
	off1 := int64(88 + len(prefix) + len(first))
	off2 := off1 + int64(len(badPolygon)+len(middle))
	msg1 := RecordName(EMR_POLYGON) + " requires at least two vertices"
	msg2 := RecordName(EMR_POLYLINE16) + " point array truncated"
	_, err := Parse(data, &recDevice{})
	polyTCheckParseError(t, err, off1, 4, EMR_POLYGON, ErrInvalidEMF, msg1)

	dev := &recDevice{}
	e, err := ParseWithOptions(data, dev, ParseOptions{UnsupportedPolicy: UnsupportedIgnored})
	if err != nil {
		t.Fatalf("lenient Parse: %v", err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("lenient Play: %v", err)
	}
	wantDiags := []Diagnostic{
		{Offset: off1, RecordIndex: 4, RecordType: EMR_POLYGON, Message: msg1},
		{Offset: off2, RecordIndex: 6, RecordType: EMR_POLYLINE16, Message: msg2},
	}
	if !reflect.DeepEqual(e.Diagnostics(), wantDiags) {
		t.Fatalf("diagnostics=%+v, want %+v", e.Diagnostics(), wantDiags)
	}
	if len(dev.beziers) != 0 || dev.paths != 0 || len(dev.pathData) != 0 {
		t.Fatalf("unexpected bezier/path output: %+v", dev)
	}
	// first open polyline; middle polygon fill+closed ring; last PolyPolygon two fills+two rings.
	if len(dev.strokes) != 4 || len(dev.fills) != 3 {
		t.Fatalf("fills=%d strokes=%d, want 3/4", len(dev.fills), len(dev.strokes))
	}
	if !reflect.DeepEqual(dev.strokes[0], []PointL{{1, 1}, {20, 10}, {30, 0}}) {
		t.Fatalf("prefix stroke=%v", dev.strokes[0])
	}
	if !reflect.DeepEqual(dev.fills[0], []PointL{{0, 0}, {2, 0}, {1, 1}}) || !reflect.DeepEqual(dev.fills[1], []PointL{{0, 0}, {2, 0}, {1, 1}}) || !reflect.DeepEqual(dev.fills[2], []PointL{{5, 5}, {6, 6}}) {
		t.Fatalf("fills=%v", dev.fills)
	}
	if e.dc.current != (PointL{7, 8}) || len(e.dc.path.pts) != 0 || e.dc.inPath {
		t.Fatalf("compat final state current=%v path=%d inPath=%v", e.dc.current, len(e.dc.path.pts), e.dc.inPath)
	}
}

func polyTSeedHarness(strict bool) (*EMF, *recDevice, deviceContext, []Diagnostic) {
	e := playHarness(ParseOptions{Strict: strict, UnsupportedPolicy: UnsupportedIgnored})
	e.off, e.idx = 321, 17
	e.dc.current = PointL{11, -22}
	e.dc.inPath = true
	e.dc.path.limit = 64
	e.dc.path.pts = []pathPoint{
		{P: PointL{1, 2}, Move: true},
		{P: PointL{3, 4}},
		{P: PointL{7, 8}, C1: PointL{5, 6}, C2: PointL{7, 8}, Curve: true},
		{Close: true},
	}
	e.dc.brush = &brushObj{brush: LogBrush{Style: BS_SOLID, Color: ColorRef{Red: 12, Green: 34, Blue: 56, Reserved: 78}}}
	e.dc.pen = &penObj{width: 3, color: ColorRef{Red: 90, Green: 80, Blue: 70}, style: PS_SOLID}
	_ = e.dc.createObject(9, &brushObj{brush: LogBrush{Style: BS_SOLID}}, 0)
	e.diags = []Diagnostic{{Offset: 5, RecordIndex: 6, RecordType: EMR_MOVETOEX, Message: "existing"}}
	return e, e.dev.(*recDevice), e.dc.clone(), e.Diagnostics()
}

func TestPolyPlaybackMalformedHasNoSideEffects(t *testing.T) {
	check := func(t *testing.T, strict bool, typ uint32, rec []byte, kind error, msg string) {
		t.Helper()
		if strict {
			e, dev, wantDC, wantDiags := polyTSeedHarness(true)
			err := e.playRecord(typ, rec)
			polyTCheckParseError(t, err, 321, 17, typ, kind, msg)
			if !reflect.DeepEqual(e.dc, wantDC) {
				t.Fatalf("strict %s changed DC/path/objects", RecordName(typ))
			}
			if !reflect.DeepEqual(e.diags, wantDiags) {
				t.Fatalf("strict %s changed diagnostics: %+v", RecordName(typ), e.diags)
			}
			if !reflect.DeepEqual(dev, &recDevice{}) {
				t.Fatalf("strict %s drew on device: %+v", RecordName(typ), dev)
			}
			return
		}
		e, dev, wantDC, wantDiags := polyTSeedHarness(false)
		if err := e.playRecord(typ, rec); err != nil {
			t.Fatalf("compat %s returned %v", RecordName(typ), err)
		}
		if !reflect.DeepEqual(e.dc, wantDC) {
			t.Fatalf("compat %s changed DC/path/objects", RecordName(typ))
		}
		wantDiags = append(wantDiags, Diagnostic{Offset: 321, RecordIndex: 17, RecordType: typ, Message: msg})
		if !reflect.DeepEqual(e.diags, wantDiags) {
			t.Fatalf("compat %s diagnostics=%+v, want %+v", RecordName(typ), e.diags, wantDiags)
		}
		if !reflect.DeepEqual(dev, &recDevice{}) {
			t.Fatalf("compat %s drew on device: %+v", RecordName(typ), dev)
		}
	}
	for _, tc := range polyTMalformedCases() {
		t.Run(tc.name, func(t *testing.T) {
			check(t, true, tc.typ, tc.rec, tc.kind, tc.msg)
			check(t, false, tc.typ, tc.rec, tc.kind, tc.msg)
			// Undersized records (including nil) are rejected by the same guard.
			check(t, true, tc.typ, nil, ErrInvalidEMF, "record smaller than minimum size")
			check(t, false, tc.typ, nil, ErrInvalidEMF, "record smaller than minimum size")
		})
	}
}

func TestPolyEmitPolyPolygonsDefensive(t *testing.T) {
	// emitPolygon/emitPolyPolygons 的即时绘制语义只在非路径模式生效；
	// 路径录制期间它们只写 DC 路径（见 TestPolyInPathAppendsFiguresWithoutDrawing）。
	newImmediate := func() (*EMF, *recDevice, deviceContext, []Diagnostic) {
		e, dev, wantDC, diags := polyTSeedHarness(true)
		e.dc.inPath = false
		wantDC.inPath = false
		return e, dev, wantDC, diags
	}
	all := []PointL{{10, 10}, {20, 10}, {30, 20}, {40, 30}, {50, 40}}
	maxInt := int(^uint(0) >> 1)
	badCounts := []struct {
		name   string
		counts []int
		total  int
	}{
		{"later short group", []int{2, 1}, 3},
		{"zero group", []int{0}, 2},
		{"negative group", []int{-1}, 3},
		{"negative after valid", []int{2, -2}, 4},
		{"later oversized group", []int{2, 4}, 5},
		{"first oversized group", []int{6}, 5},
		{"max int group", []int{maxInt}, 5},
		{"max int after valid", []int{2, maxInt}, 4},
		{"max int trailing", []int{maxInt, 2}, 4},
		{"overflow prevention", []int{maxInt - 1, maxInt}, 5},
		{"sum exactly one over", []int{3, 3}, 5},
	}
	for _, fill := range []bool{false, true} {
		for _, tc := range badCounts {
			e, dev, wantDC, wantDiags := newImmediate()
			e.emitPolyPolygons(tc.counts, all[:tc.total], fill)
			if !reflect.DeepEqual(dev, &recDevice{}) {
				t.Fatalf("fill=%v %s emitted partial output: fills=%v strokes=%v beziers=%v", fill, tc.name, dev.fills, dev.strokes, dev.beziers)
			}
			if !reflect.DeepEqual(e.dc, wantDC) || !reflect.DeepEqual(e.diags, wantDiags) {
				t.Fatalf("fill=%v %s changed DC/path/diagnostics", fill, tc.name)
			}
		}
		// No groups is a valid no-op regardless of unreferenced points.
		for _, counts := range [][]int{nil, {}, {3}} {
			e, dev, wantDC, wantDiags := newImmediate()
			pts := all
			if counts == nil {
				pts = nil
			}
			e.emitPolyPolygons(counts, pts, fill)
			if len(counts) == 0 {
				if !reflect.DeepEqual(dev, &recDevice{}) {
					t.Fatalf("fill=%v empty counts drew: %+v", fill, dev)
				}
			} else if fill {
				if len(dev.fills) != 1 || len(dev.strokes) != 1 || !reflect.DeepEqual(dev.fills[0], all[:3]) || !reflect.DeepEqual(dev.strokes[0], []PointL{{10, 10}, {20, 10}, {30, 20}, {10, 10}}) {
					t.Fatalf("fill tail-unused draws fills=%v strokes=%v", dev.fills, dev.strokes)
				}
			} else if len(dev.fills) != 0 || len(dev.strokes) != 1 || !reflect.DeepEqual(dev.strokes[0], all[:3]) {
				t.Fatalf("line tail-unused draws fills=%v strokes=%v", dev.fills, dev.strokes)
			}
			if fill && len(counts) > 0 || !fill && len(counts) > 0 {
				// Valid records still never alter the current position, path or diagnostics.
				if !reflect.DeepEqual(e.dc.current, wantDC.current) || !reflect.DeepEqual(e.dc.path, wantDC.path) || !reflect.DeepEqual(e.dc.inPath, wantDC.inPath) || !reflect.DeepEqual(e.diags, wantDiags) {
					t.Fatal("emitPolyPolygons changed DC/path state")
				}
			}
		}
	}

	e, dev, _, _ := newImmediate()
	e.emitPolyPolygons([]int{2, 3}, all, false)
	if len(dev.strokes) != 2 || len(dev.fills) != 0 || !reflect.DeepEqual(dev.strokes[0], all[:2]) || !reflect.DeepEqual(dev.strokes[1], all[2:]) {
		t.Fatalf("line groups strokes=%v fills=%v", dev.strokes, dev.fills)
	}
	e, dev, _, _ = newImmediate()
	e.emitPolyPolygons([]int{2, 3}, all, true)
	if len(dev.fills) != 2 || len(dev.strokes) != 2 ||
		!reflect.DeepEqual(dev.fills[0], all[:2]) || !reflect.DeepEqual(dev.fills[1], all[2:]) ||
		!reflect.DeepEqual(dev.strokes[0], []PointL{all[0], all[1], all[0]}) ||
		!reflect.DeepEqual(dev.strokes[1], []PointL{all[2], all[3], all[4], all[2]}) {
		t.Fatalf("fill groups fills=%v strokes=%v", dev.fills, dev.strokes)
	}
}

func polyTPlayStrict(t *testing.T, recs ...[]byte) (*EMF, *recDevice) {
	t.Helper()
	dev := &recDevice{}
	e, err := Parse(buildEMF(recs...), dev)
	if err != nil {
		t.Fatalf("strict Parse: %v", err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("strict Play: %v", err)
	}
	return e, dev
}

func TestPolyValidStreamAllFourteen(t *testing.T) {
	pts4 := []PointL{{0, 0}, {10, 10}, {20, 10}, {30, 0}}
	pts3 := []PointL{{0, 0}, {20, 0}, {10, 15}}
	pts2 := []PointL{{5, 5}, {15, 15}}
	five := []PointL{{0, 0}, {10, 0}, {5, 10}, {30, 20}, {40, 25}}
	cases := []struct {
		name                           string
		rec                            []byte
		fills, strokes, beziers, paths int
	}{
		{"polybezier32", polyRec(EMR_POLYBEZIER, pts4...), 0, 0, 1, 0},
		{"polygon32", polyRec(EMR_POLYGON, pts3...), 1, 1, 0, 0},
		{"polyline32", polyRec(EMR_POLYLINE, pts3...), 0, 1, 0, 0},
		{"polybezierto32", polyRec(EMR_POLYBEZIERTO, pts4[:3]...), 0, 0, 1, 0},
		{"polylineto32", polyRec(EMR_POLYLINETO, pts2...), 0, 1, 0, 0},
		{"polypolyline32", polyPolyRec(EMR_POLYPOLYLINE, []int{2, 3}, false, five...), 0, 2, 0, 0},
		{"polypolygon32", polyPolyRec(EMR_POLYPOLYGON, []int{2, 3}, false, five...), 2, 2, 0, 0},
		{"polybezier16", polyRec16(EMR_POLYBEZIER16, pts4...), 0, 0, 1, 0},
		{"polygon16", polyRec16(EMR_POLYGON16, pts3...), 1, 1, 0, 0},
		{"polyline16", polyRec16(EMR_POLYLINE16, pts3...), 0, 1, 0, 0},
		{"polybezierto16", polyRec16(EMR_POLYBEZIERTO16, pts4[:3]...), 0, 0, 1, 0},
		{"polylineto16", polyRec16(EMR_POLYLINETO16, pts2[:1]...), 0, 1, 0, 0},
		{"polypolyline16", polyPolyRec(EMR_POLYPOLYLINE16, []int{2, 3}, true, five...), 0, 2, 0, 0},
		{"polypolygon16", polyPolyRec(EMR_POLYPOLYGON16, []int{2, 3}, true, five...), 2, 2, 0, 0},
	}
	if len(cases) != 14 {
		t.Fatalf("valid table covers %d types, want 14", len(cases))
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, dev := polyTPlayStrict(t, tc.rec)
			if len(dev.fills) != tc.fills || len(dev.strokes) != tc.strokes || len(dev.beziers) != tc.beziers || dev.paths != tc.paths || len(dev.pathData) != 0 {
				t.Fatalf("got fills=%d strokes=%d beziers=%d paths=%d pathData=%d, want %d/%d/%d/%d", len(dev.fills), len(dev.strokes), len(dev.beziers), dev.paths, len(dev.pathData), tc.fills, tc.strokes, tc.beziers, tc.paths)
			}
			if len(e.Diagnostics()) != 0 {
				t.Fatalf("valid record produced diagnostics: %+v", e.Diagnostics())
			}
		})
	}
}

func TestPolyPolygonPolylineGeometryAndNegative16(t *testing.T) {
	neg32 := []PointL{{-32768, -2}, {40, -10}, {-5, 80}}
	neg16 := []PointL{{-32768, -2}, {40, -10}, {-5, 80}}
	for _, tc := range []struct {
		name string
		typ  uint32
		pts  []PointL
		rec  []byte
	}{
		{"polygon32", EMR_POLYGON, neg32, polyRec(EMR_POLYGON, neg32...)},
		{"polygon16", EMR_POLYGON16, neg16, polyRec16(EMR_POLYGON16, neg16...)},
		{"polyline32", EMR_POLYLINE, neg32, polyRec(EMR_POLYLINE, neg32...)},
		{"polyline16", EMR_POLYLINE16, neg16, polyRec16(EMR_POLYLINE16, neg16...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, dev := polyTPlayStrict(t, rawRec(EMR_MOVETOEX, bCat(bI32(9), bI32(-11))), tc.rec)
			fill := tc.typ == EMR_POLYGON || tc.typ == EMR_POLYGON16
			if fill {
				if len(dev.fills) != 1 || len(dev.strokes) != 1 || len(dev.beziers) != 0 {
					t.Fatalf("polygon draws fills=%d strokes=%d beziers=%d", len(dev.fills), len(dev.strokes), len(dev.beziers))
				}
				if !reflect.DeepEqual(dev.fills[0], tc.pts) {
					t.Fatalf("fill points=%v, want %v", dev.fills[0], tc.pts)
				}
				ring := append(append([]PointL(nil), tc.pts...), tc.pts[0])
				if !reflect.DeepEqual(dev.strokes[0], ring) {
					t.Fatalf("stroke ring=%v, want %v", dev.strokes[0], ring)
				}
			} else {
				if len(dev.fills) != 0 || len(dev.strokes) != 1 || len(dev.beziers) != 0 {
					t.Fatalf("polyline draws fills=%d strokes=%d beziers=%d", len(dev.fills), len(dev.strokes), len(dev.beziers))
				}
				if !reflect.DeepEqual(dev.strokes[0], tc.pts) {
					t.Fatalf("open stroke=%v, want %v", dev.strokes[0], tc.pts)
				}
			}
			if e.dc.current != (PointL{9, -11}) || len(e.dc.path.pts) != 0 || e.dc.inPath || dev.paths != 0 {
				t.Fatalf("geometry changed current/path: current=%v path=%d inPath=%v paths=%d", e.dc.current, len(e.dc.path.pts), e.dc.inPath, dev.paths)
			}
		})
	}

	// POLYGON/POLYLINE recorded while a path is open only append figures to the
	// DC path: a closed polygon figure and an open polyline figure. They do not
	// draw on the device and do not change CurrentPosition.
	tri := []PointL{{1, 2}, {30, 2}, {15, 20}}
	line := []PointL{{4, 5}, {6, 7}}
	e, dev := polyTPlayStrict(t,
		rawRec(EMR_BEGINPATH, nil),
		rawRec(EMR_MOVETOEX, bCat(bI32(9), bI32(-11))),
		polyRec(EMR_POLYGON, tri...),
		polyRec(EMR_POLYLINE, line...),
		rawRec(EMR_ENDPATH, nil),
	)
	if len(dev.fills) != 0 || len(dev.strokes) != 0 || len(dev.beziers) != 0 || dev.paths != 0 {
		t.Fatalf("in-path draws fills=%d strokes=%d beziers=%d paths=%d", len(dev.fills), len(dev.strokes), len(dev.beziers), dev.paths)
	}
	wantPath := []pathPoint{
		{P: PointL{9, -11}, Move: true},
		{P: PointL{1, 2}, Move: true},
		{P: PointL{30, 2}},
		{P: PointL{15, 20}},
		{Close: true},
		{P: PointL{4, 5}, Move: true},
		{P: PointL{6, 7}},
	}
	if !reflect.DeepEqual(e.dc.path.pts, wantPath) {
		t.Fatalf("in-path POLYGON/POLYLINE path=%+v, want %+v", e.dc.path.pts, wantPath)
	}
	if e.dc.current != (PointL{9, -11}) || e.dc.inPath {
		t.Fatalf("in-path state current=%v inPath=%v", e.dc.current, e.dc.inPath)
	}
}

func TestPolyInPathAppendsFiguresWithoutDrawing(t *testing.T) {
	// Every polygon/polyline family appends to the DC path while recording.
	tri := []PointL{{1, 2}, {30, 2}, {15, 20}}
	line := []PointL{{4, 5}, {6, 7}}
	// All four families append figures while recording and draw nothing.
	e, dev := polyTPlayStrict(t,
		rawRec(EMR_BEGINPATH, nil),
		polyRec(EMR_POLYGON, tri...),
		polyRec(EMR_POLYLINE, line...),
		rawRec(EMR_ENDPATH, nil),
	)
	if len(dev.fills) != 0 || len(dev.strokes) != 0 || len(dev.beziers) != 0 || dev.paths != 0 {
		t.Fatalf("in-path polygons drew: fills=%d strokes=%d beziers=%d paths=%d", len(dev.fills), len(dev.strokes), len(dev.beziers), dev.paths)
	}
	want := []pathPoint{
		{P: tri[0], Move: true}, {P: tri[1]}, {P: tri[2]}, {Close: true},
		{P: line[0], Move: true}, {P: line[1]},
	}
	if !reflect.DeepEqual(e.dc.path.pts, want) {
		t.Fatalf("in-path polygon/polyline path=%+v, want %+v", e.dc.path.pts, want)
	}
	if e.dc.inPath {
		t.Fatal("ENDPATH left inPath set")
	}

	// The 16-bit variants produce the same figures.
	e, dev = polyTPlayStrict(t,
		rawRec(EMR_BEGINPATH, nil),
		polyRec16(EMR_POLYGON16, tri...),
		polyRec16(EMR_POLYLINE16, line...),
		rawRec(EMR_ENDPATH, nil),
	)
	if len(dev.fills) != 0 || len(dev.strokes) != 0 || len(dev.beziers) != 0 || dev.paths != 0 {
		t.Fatalf("in-path polygon16 drew: fills=%d strokes=%d beziers=%d paths=%d", len(dev.fills), len(dev.strokes), len(dev.beziers), dev.paths)
	}
	if !reflect.DeepEqual(e.dc.path.pts, want) {
		t.Fatalf("in-path polygon16/polyline16 path=%+v, want %+v", e.dc.path.pts, want)
	}

	// Multi-group records produce one figure per group: open for POLYPOLYLINE.
	e, dev = polyTPlayStrict(t,
		rawRec(EMR_BEGINPATH, nil),
		polyPolyRec(EMR_POLYPOLYLINE, []int{2, 3}, false, append(append([]PointL(nil), line...), tri...)...),
		rawRec(EMR_ENDPATH, nil),
	)
	if len(dev.fills) != 0 || len(dev.strokes) != 0 || dev.paths != 0 {
		t.Fatalf("in-path polypolyline drew: fills=%d strokes=%d paths=%d", len(dev.fills), len(dev.strokes), dev.paths)
	}
	wantPP := []pathPoint{
		{P: line[0], Move: true}, {P: line[1]},
		{P: tri[0], Move: true}, {P: tri[1]}, {P: tri[2]},
	}
	if !reflect.DeepEqual(e.dc.path.pts, wantPP) {
		t.Fatalf("in-path polypolyline path=%+v, want %+v", e.dc.path.pts, wantPP)
	}

	// ENDPATH + STROKEPATH consumes the recorded path.
	e, dev = polyTPlayStrict(t,
		rawRec(EMR_BEGINPATH, nil),
		polyRec16(EMR_POLYGON16, tri...),
		rawRec(EMR_ENDPATH, nil),
		rawRec(EMR_STROKEPATH, make([]byte, 16)),
	)
	if len(dev.fills) != 0 || len(dev.beziers) != 0 || dev.paths != 1 {
		t.Fatalf("STROKEPATH after in-path POLYGON16: fills=%d paths=%d beziers=%d", len(dev.fills), dev.paths, len(dev.beziers))
	}
	if len(dev.pathData) != 1 || len(dev.pathData[0]) < 4 {
		t.Fatalf("STROKEPATH pathData=%+v", dev.pathData)
	}
	if len(e.dc.path.pts) != 0 || e.dc.inPath {
		t.Fatalf("STROKEPATH did not consume path: pts=%d inPath=%v", len(e.dc.path.pts), e.dc.inPath)
	}
}

func TestPolyBezierAbsoluteRelativeAndPartialTail(t *testing.T) {
	abs7 := []PointL{{10, 20}, {30, 0}, {70, 100}, {110, 30}, {130, 40}, {160, 90}, {190, 10}}
	e, dev := polyTPlayStrict(t, rawRec(EMR_MOVETOEX, bCat(bI32(9), bI32(-11))), polyRec(EMR_POLYBEZIER, abs7...))
	if len(dev.beziers) != 1 || !reflect.DeepEqual(dev.beziers[0], abs7) || len(dev.fills) != 0 || len(dev.strokes) != 0 {
		t.Fatalf("absolute POLYBEZIER draws=%+v", dev)
	}
	if e.dc.current != abs7[len(abs7)-1] || len(e.dc.path.pts) != 0 || e.dc.inPath {
		t.Fatalf("absolute POLYBEZIER current=%v path=%d inPath=%v", e.dc.current, len(e.dc.path.pts), e.dc.inPath)
	}

	signed16 := []PointL{{-32768, 20}, {-30, -4}, {70, -100}, {-110, -30}}
	e, dev = polyTPlayStrict(t, polyRec16(EMR_POLYBEZIER16, signed16...))
	if len(dev.beziers) != 1 || !reflect.DeepEqual(dev.beziers[0], signed16) || e.dc.current != signed16[len(signed16)-1] {
		t.Fatalf("POLYBEZIER16 beziers=%v current=%v", dev.beziers, e.dc.current)
	}

	current := PointL{5, 6}
	for _, n := range []int{3, 4, 5, 6, 7, 8, 9} {
		pts := make([]PointL, n)
		for i := range pts {
			pts[i] = PointL{int32(10 + i), int32(20 + 2*i)}
		}
		complete := n - (n-3)%3
		t.Run(RecordName(EMR_POLYBEZIERTO)+"/count", func(t *testing.T) {
			e, dev := polyTPlayStrict(t, rawRec(EMR_MOVETOEX, bCat(bI32(current.X), bI32(current.Y))), polyRec(EMR_POLYBEZIERTO, pts...))
			want := append([]PointL{current}, pts[:complete]...)
			if len(dev.beziers) != 1 || !reflect.DeepEqual(dev.beziers[0], want) || len(dev.fills) != 0 || len(dev.strokes) != 0 {
				t.Fatalf("count=%d beziers=%v, want one call with %v", n, dev.beziers, want)
			}
			if e.dc.current != pts[complete-1] || len(e.dc.path.pts) != 0 || e.dc.inPath {
				t.Fatalf("count=%d current=%v want %v path=%d", n, e.dc.current, pts[complete-1], len(e.dc.path.pts))
			}
		})
	}
	// POLYBEZIERTO16 requires complete groups; signed coordinates are preserved.
	rel16 := []PointL{{-2, -3}, {-40, 10}, {-60, -20}}
	e, dev = polyTPlayStrict(t, rawRec(EMR_MOVETOEX, bCat(bI32(current.X), bI32(current.Y))), polyRec16(EMR_POLYBEZIERTO16, rel16...))
	want16 := append([]PointL{current}, rel16...)
	if len(dev.beziers) != 1 || !reflect.DeepEqual(dev.beziers[0], want16) || e.dc.current != rel16[2] {
		t.Fatalf("POLYBEZIERTO16 beziers=%v current=%v", dev.beziers, e.dc.current)
	}

	// Absolute Beziers inside a path start a new figure at their first point.
	pathAbs := []PointL{{10, 20}, {30, 0}, {70, 100}, {110, 30}}
	e, dev = polyTPlayStrict(t, rawRec(EMR_BEGINPATH, nil), polyRec(EMR_POLYBEZIER, pathAbs...), rawRec(EMR_ENDPATH, nil))
	wantPath := []pathPoint{
		{P: pathAbs[0], Move: true},
		{P: pathAbs[3], C1: pathAbs[1], C2: pathAbs[2], Curve: true},
	}
	if !reflect.DeepEqual(e.dc.path.pts, wantPath) || len(dev.beziers) != 0 || len(dev.strokes) != 0 || dev.paths != 0 {
		t.Fatalf("absolute Bezier path=%+v draws=%+v", e.dc.path.pts, dev)
	}
	if e.dc.current != pathAbs[3] || e.dc.inPath {
		t.Fatalf("absolute Bezier path current=%v inPath=%v", e.dc.current, e.dc.inPath)
	}

	// Specialized 16-bit absolute variant records signed control points too.
	path16 := []PointL{{-32768, 20}, {-30, -4}, {70, -100}, {-110, -30}}
	e, dev = polyTPlayStrict(t, rawRec(EMR_BEGINPATH, nil), polyRec16(EMR_POLYBEZIER16, path16...), rawRec(EMR_ENDPATH, nil))
	want16Path := []pathPoint{
		{P: path16[0], Move: true},
		{P: path16[3], C1: path16[1], C2: path16[2], Curve: true},
	}
	if !reflect.DeepEqual(e.dc.path.pts, want16Path) || len(dev.beziers) != 0 || e.dc.current != path16[3] {
		t.Fatalf("POLYBEZIER16 path=%+v draws=%+v current=%v", e.dc.path.pts, dev, e.dc.current)
	}

	// Relative Beziers continue the existing figure; a 32-bit partial group is
	// ignored and does not move CurrentPosition.
	relPts := []PointL{{-2, -3}, {40, 10}, {60, 20}, {999, 999}}
	e, dev = polyTPlayStrict(t, rawRec(EMR_BEGINPATH, nil), rawRec(EMR_MOVETOEX, bCat(bI32(current.X), bI32(current.Y))), polyRec(EMR_POLYBEZIERTO, relPts...), rawRec(EMR_ENDPATH, nil))
	wantRelPath := []pathPoint{
		{P: current, Move: true},
		{P: relPts[2], C1: relPts[0], C2: relPts[1], Curve: true},
	}
	if !reflect.DeepEqual(e.dc.path.pts, wantRelPath) || len(dev.beziers) != 0 || len(dev.strokes) != 0 || dev.paths != 0 {
		t.Fatalf("relative Bezier path=%+v draws=%+v", e.dc.path.pts, dev)
	}
	if e.dc.current != relPts[2] || e.dc.inPath {
		t.Fatalf("relative Bezier current=%v inPath=%v", e.dc.current, e.dc.inPath)
	}
	e, dev = polyTPlayStrict(t, rawRec(EMR_BEGINPATH, nil), rawRec(EMR_MOVETOEX, bCat(bI32(current.X), bI32(current.Y))), polyRec16(EMR_POLYBEZIERTO16, rel16...), rawRec(EMR_ENDPATH, nil))
	wantRel16Path := []pathPoint{
		{P: current, Move: true},
		{P: rel16[2], C1: rel16[0], C2: rel16[1], Curve: true},
	}
	if !reflect.DeepEqual(e.dc.path.pts, wantRel16Path) || len(dev.beziers) != 0 || len(dev.strokes) != 0 || dev.paths != 0 || e.dc.current != rel16[2] {
		t.Fatalf("relative16 Bezier path=%+v draws=%+v current=%v", e.dc.path.pts, dev, e.dc.current)
	}
}

func TestPolyLineToPlaybackAndPathRecording(t *testing.T) {
	current := PointL{4, -7}
	neg16 := []PointL{{-2, -3}, {-100, 50}, {300, -400}}
	cases := []struct {
		name string
		typ  uint32
		pts  []PointL
		rec  []byte
	}{
		{"line32 one", EMR_POLYLINETO, []PointL{{10, 0}}, polyRec(EMR_POLYLINETO, PointL{10, 0})},
		{"line32 many", EMR_POLYLINETO, []PointL{{10, 0}, {20, 5}, {30, -4}}, polyRec(EMR_POLYLINETO, PointL{10, 0}, PointL{20, 5}, PointL{30, -4})},
		{"line16 one", EMR_POLYLINETO16, []PointL{{-2, -3}}, polyRec16(EMR_POLYLINETO16, PointL{-2, -3})},
		{"line16 many", EMR_POLYLINETO16, neg16, polyRec16(EMR_POLYLINETO16, neg16...)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, dev := polyTPlayStrict(t, rawRec(EMR_MOVETOEX, bCat(bI32(current.X), bI32(current.Y))), tc.rec)
			want := append([]PointL{current}, tc.pts...)
			if len(dev.strokes) != 1 || !reflect.DeepEqual(dev.strokes[0], want) || len(dev.fills) != 0 || len(dev.beziers) != 0 || dev.paths != 0 {
				t.Fatalf("strokes=%v fills=%d beziers=%d paths=%d, want one %v", dev.strokes, len(dev.fills), len(dev.beziers), dev.paths, want)
			}
			if e.dc.current != tc.pts[len(tc.pts)-1] || len(e.dc.path.pts) != 0 || e.dc.inPath {
				t.Fatalf("current=%v want %v path=%d inPath=%v", e.dc.current, tc.pts[len(tc.pts)-1], len(e.dc.path.pts), e.dc.inPath)
			}
		})
	}

	// Both POLYLINETO variants append line vertices to a recording path and
	// advance CurrentPosition without issuing an immediate stroke.
	first := []PointL{{10, 0}, {20, 3}}
	e, dev := polyTPlayStrict(t,
		rawRec(EMR_BEGINPATH, nil),
		rawRec(EMR_MOVETOEX, bCat(bI32(current.X), bI32(current.Y))),
		polyRec(EMR_POLYLINETO, first...),
		polyRec16(EMR_POLYLINETO16, neg16...),
		rawRec(EMR_ENDPATH, nil),
	)
	wantPath := []pathPoint{{P: current, Move: true}, {P: first[0]}, {P: first[1]}, {P: neg16[0]}, {P: neg16[1]}, {P: neg16[2]}}
	if !reflect.DeepEqual(e.dc.path.pts, wantPath) {
		t.Fatalf("recorded path=%+v, want %+v", e.dc.path.pts, wantPath)
	}
	if len(dev.strokes) != 0 || len(dev.fills) != 0 || len(dev.beziers) != 0 || dev.paths != 0 {
		t.Fatalf("in-path POLYLINETO drew immediately: %+v", dev)
	}
	if e.dc.current != neg16[2] || e.dc.inPath {
		t.Fatalf("in-path current=%v want %v inPath=%v", e.dc.current, neg16[2], e.dc.inPath)
	}
}

func TestPolyPolyGroupsTailAndEmpty(t *testing.T) {
	pts32 := []PointL{{10, 10}, {40, 10}, {25, 30}, {60, 40}, {90, 40}}
	pts16Signed := []PointL{{-32768, 10}, {-40, 10}, {-25, 30}, {-60, 40}, {-90, 40}}
	for _, tc := range []struct {
		name   string
		typ    uint32
		rec    []byte
		pts    []PointL
		counts []int
		fill   bool
	}{
		{"polypolygon32", EMR_POLYPOLYGON, polyPolyRec(EMR_POLYPOLYGON, []int{2, 3}, false, pts32...), pts32, []int{2, 3}, true},
		{"polypolyline32", EMR_POLYPOLYLINE, polyPolyRec(EMR_POLYPOLYLINE, []int{2, 3}, false, pts32...), pts32, []int{2, 3}, false},
		{"polypolygon16", EMR_POLYPOLYGON16, polyPolyRec(EMR_POLYPOLYGON16, []int{2, 3}, true, pts16Signed...), pts16Signed, []int{2, 3}, true},
		{"polypolyline16", EMR_POLYPOLYLINE16, polyPolyRec(EMR_POLYPOLYLINE16, []int{2, 3}, true, pts16Signed...), pts16Signed, []int{2, 3}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := PointL{9, -11}
			e, dev := polyTPlayStrict(t, rawRec(EMR_MOVETOEX, bCat(bI32(start.X), bI32(start.Y))), tc.rec)
			first, second := tc.pts[:tc.counts[0]], tc.pts[tc.counts[0]:tc.counts[0]+tc.counts[1]]
			if tc.fill {
				wantFills := [][]PointL{first, second}
				wantStrokes := [][]PointL{
					append(append([]PointL(nil), first...), first[0]),
					append(append([]PointL(nil), second...), second[0]),
				}
				if !reflect.DeepEqual(dev.fills, wantFills) || !reflect.DeepEqual(dev.strokes, wantStrokes) || len(dev.beziers) != 0 {
					t.Fatalf("fills=%v strokes=%v, want %v / %v", dev.fills, dev.strokes, wantFills, wantStrokes)
				}
			} else {
				wantStrokes := [][]PointL{first, second}
				if len(dev.fills) != 0 || !reflect.DeepEqual(dev.strokes, wantStrokes) || len(dev.beziers) != 0 {
					t.Fatalf("fills=%v strokes=%v, want none / %v", dev.fills, dev.strokes, wantStrokes)
				}
			}
			if e.dc.current != start || len(e.dc.path.pts) != 0 || e.dc.inPath || dev.paths != 0 {
				t.Fatalf("PolyPoly changed state current=%v path=%d inPath=%v paths=%d", e.dc.current, len(e.dc.path.pts), e.dc.inPath, dev.paths)
			}
		})
	}

	// Unreferenced points after the last group are accepted but never drawn.
	tail := append(append([]PointL(nil), pts32...), PointL{150, 150}, PointL{180, 180})
	e, dev := polyTPlayStrict(t, rawRec(EMR_MOVETOEX, bCat(bI32(9), bI32(-11))), polyPolyRec(EMR_POLYPOLYGON, []int{3}, false, tail...))
	if len(dev.fills) != 1 || len(dev.strokes) != 1 || !reflect.DeepEqual(dev.fills[0], pts32[:3]) || !reflect.DeepEqual(dev.strokes[0], []PointL{pts32[0], pts32[1], pts32[2], pts32[0]}) {
		t.Fatalf("unreferenced tail drawn: fills=%v strokes=%v", dev.fills, dev.strokes)
	}
	if e.dc.current != (PointL{9, -11}) || len(e.dc.path.pts) != 0 || len(dev.beziers) != 0 {
		t.Fatalf("tail PolyPolygon changed state current=%v path=%d", e.dc.current, len(e.dc.path.pts))
	}

	// Zero groups and points, or zero groups with unreferenced points, are no-ops.
	_, dev = polyTPlayStrict(t, polyPolyRec(EMR_POLYPOLYLINE, nil, false), polyPolyRec(EMR_POLYPOLYGON16, nil, true), rawRec(EMR_POLYPOLYLINE16, bCat(make([]byte, 16), bU32(0), bU32(2), pts16(PointL{-2, -3}, PointL{100, 100}))))
	if len(dev.fills) != 0 || len(dev.strokes) != 0 || len(dev.beziers) != 0 || dev.paths != 0 {
		t.Fatalf("empty PolyPoly records drew: %+v", dev)
	}
}
