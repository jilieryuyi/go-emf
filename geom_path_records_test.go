package emf

import (
	"encoding/binary"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type geomTestSpec struct {
	typ    uint32
	size   int
	valid  func() []byte
	prefix func() [][]byte
	check  func(t *testing.T, e *EMF, dev *recDevice)
}

func geomTestRectBody(l, top, r, b int32) []byte {
	return bCat(bI32(l), bI32(top), bI32(r), bI32(b))
}

// geomTestOpenPath leaves a two-point open figure and the current position at
// (9, 2). None of the prefix records draws outside the pending path.
func geomTestOpenPath() [][]byte {
	return [][]byte{
		rawRec(EMR_BEGINPATH, nil),
		rawRec(EMR_MOVETOEX, bCat(bI32(1), bI32(2))),
		rawRec(EMR_LINETO, bCat(bI32(9), bI32(2))),
	}
}

func geomTestEndedPath() [][]byte {
	return append(geomTestOpenPath(), rawRec(EMR_ENDPATH, nil))
}

func geomTestNoDraw(t *testing.T, dev *recDevice) {
	t.Helper()
	if !reflect.DeepEqual(dev, &recDevice{}) {
		t.Fatalf("unexpected device callbacks: %#v", dev)
	}
}

func geomTestSpecs() []geomTestSpec {
	box := geomTestRectBody(2, 4, 52, 44)
	boxCheck := func(wantCallbacks RectL) func(*testing.T, *EMF, *recDevice) {
		return func(t *testing.T, _ *EMF, dev *recDevice) {
			t.Helper()
			want := &recDevice{rects: []RectL{wantCallbacks, wantCallbacks}}
			if !reflect.DeepEqual(dev, want) {
				t.Fatalf("device=%#v, want independent fill and stroke callbacks", dev)
			}
		}
	}
	emptyPath := func(t *testing.T, e *EMF) {
		t.Helper()
		if len(e.dc.path.pts) != 0 {
			t.Fatalf("pending path retained: %v", e.dc.path.pts)
		}
	}
	return []geomTestSpec{
		{
			typ: EMR_SETPIXELV, size: 20,
			valid: func() []byte {
				return rawRec(EMR_SETPIXELV, bCat(bI32(12), bI32(34), []byte{0x11, 0x22, 0x33, 0}))
			},
			check: func(t *testing.T, _ *EMF, dev *recDevice) {
				t.Helper()
				want := &recDevice{pixels: []ColorRef{{Red: 0x11, Green: 0x22, Blue: 0x33}}}
				if !reflect.DeepEqual(dev, want) {
					t.Fatalf("device=%#v, want one pixel %+v", dev, want.pixels)
				}
			},
		},
		{
			typ: EMR_MOVETOEX, size: 16,
			valid: func() []byte { return rawRec(EMR_MOVETOEX, bCat(bI32(7), bI32(-8))) },
			check: func(t *testing.T, e *EMF, dev *recDevice) {
				t.Helper()
				geomTestNoDraw(t, dev)
				if e.dc.current != (PointL{7, -8}) || e.dc.inPath || len(e.dc.path.pts) != 0 {
					t.Fatalf("current=%v inPath=%v path=%v", e.dc.current, e.dc.inPath, e.dc.path.pts)
				}
			},
		},
		{
			typ: EMR_LINETO, size: 16,
			valid: func() []byte { return rawRec(EMR_LINETO, bCat(bI32(31), bI32(42))) },
			check: func(t *testing.T, e *EMF, dev *recDevice) {
				t.Helper()
				want := &recDevice{strokes: [][]PointL{{{0, 0}, {31, 42}}}}
				if !reflect.DeepEqual(dev, want) {
					t.Fatalf("device=%#v, want line from current to target", dev)
				}
				if e.dc.current != (PointL{31, 42}) || e.dc.inPath || len(e.dc.path.pts) != 0 {
					t.Fatalf("current=%v inPath=%v path=%v", e.dc.current, e.dc.inPath, e.dc.path.pts)
				}
			},
		},
		{
			typ: EMR_ELLIPSE, size: 24,
			valid: func() []byte { return rawRec(EMR_ELLIPSE, geomTestRectBody(2, 4, 52, 44)) },
			check: boxCheck(RectL{2, 4, 52, 44}),
		},
		{
			typ: EMR_RECTANGLE, size: 24,
			valid: func() []byte { return rawRec(EMR_RECTANGLE, geomTestRectBody(3, 5, 33, 25)) },
			check: boxCheck(RectL{3, 5, 33, 25}),
		},
		{
			typ: EMR_ROUNDRECT, size: 32,
			valid: func() []byte {
				return rawRec(EMR_ROUNDRECT, bCat(geomTestRectBody(2, 4, 40, 30), bI32(6), bI32(8)))
			},
			check: boxCheck(RectL{2, 4, 40, 30}),
		},
		{
			typ: EMR_FILLPATH, size: 24, prefix: geomTestEndedPath,
			valid: func() []byte { return rawRec(EMR_FILLPATH, box) },
			check: func(t *testing.T, e *EMF, dev *recDevice) {
				t.Helper()
				if !reflect.DeepEqual(dev, &recDevice{paths: 1}) || e.dc.inPath || e.dc.current != (PointL{9, 2}) {
					t.Fatalf("fillPath device=%#v inPath=%v current=%v", dev, e.dc.inPath, e.dc.current)
				}
				emptyPath(t, e)
			},
		},
		{
			typ: EMR_STROKEANDFILLPATH, size: 24, prefix: geomTestEndedPath,
			valid: func() []byte { return rawRec(EMR_STROKEANDFILLPATH, box) },
			check: func(t *testing.T, e *EMF, dev *recDevice) {
				t.Helper()
				if dev.paths != 2 || len(dev.pathData) != 1 || len(dev.pathData[0]) != 2 || e.dc.inPath {
					t.Fatalf("strokeAndFill device=%#v inPath=%v", dev, e.dc.inPath)
				}
				emptyPath(t, e)
			},
		},
		{
			typ: EMR_STROKEPATH, size: 24, prefix: geomTestEndedPath,
			valid: func() []byte { return rawRec(EMR_STROKEPATH, box) },
			check: func(t *testing.T, e *EMF, dev *recDevice) {
				t.Helper()
				if dev.paths != 1 || len(dev.pathData) != 1 || len(dev.pathData[0]) != 2 || e.dc.inPath {
					t.Fatalf("strokePath device=%#v inPath=%v", dev, e.dc.inPath)
				}
				emptyPath(t, e)
			},
		},
		{
			typ: EMR_BEGINPATH, size: 8,
			valid: func() []byte { return rawRec(EMR_BEGINPATH, nil) },
			check: func(t *testing.T, e *EMF, dev *recDevice) {
				t.Helper()
				geomTestNoDraw(t, dev)
				if !e.dc.inPath || len(e.dc.path.pts) != 0 {
					t.Fatalf("inPath=%v path=%v", e.dc.inPath, e.dc.path.pts)
				}
			},
		},
		{
			typ: EMR_ENDPATH, size: 8, prefix: geomTestOpenPath,
			valid: func() []byte { return rawRec(EMR_ENDPATH, nil) },
			check: func(t *testing.T, e *EMF, dev *recDevice) {
				t.Helper()
				geomTestNoDraw(t, dev)
				if e.dc.inPath || len(e.dc.path.pts) != 2 || e.dc.current != (PointL{9, 2}) {
					t.Fatalf("inPath=%v path=%v current=%v", e.dc.inPath, e.dc.path.pts, e.dc.current)
				}
			},
		},
		{
			typ: EMR_CLOSEFIGURE, size: 8, prefix: geomTestOpenPath,
			valid: func() []byte { return rawRec(EMR_CLOSEFIGURE, nil) },
			check: func(t *testing.T, e *EMF, dev *recDevice) {
				t.Helper()
				geomTestNoDraw(t, dev)
				if !e.dc.inPath || len(e.dc.path.pts) != 3 || !e.dc.path.pts[2].Close {
					t.Fatalf("inPath=%v path=%v", e.dc.inPath, e.dc.path.pts)
				}
			},
		},
		{
			typ: EMR_FLATTENPATH, size: 8, prefix: geomTestEndedPath,
			valid: func() []byte { return rawRec(EMR_FLATTENPATH, nil) },
			check: func(t *testing.T, e *EMF, dev *recDevice) {
				t.Helper()
				geomTestNoDraw(t, dev)
				if e.dc.inPath || len(e.dc.path.pts) != 2 || e.dc.path.pts[1].P != (PointL{9, 2}) {
					t.Fatalf("inPath=%v path=%v", e.dc.inPath, e.dc.path.pts)
				}
			},
		},
		{
			typ: EMR_WIDENPATH, size: 8, prefix: geomTestEndedPath,
			valid: func() []byte { return rawRec(EMR_WIDENPATH, nil) },
			check: func(t *testing.T, e *EMF, dev *recDevice) {
				t.Helper()
				geomTestNoDraw(t, dev)
				if e.dc.inPath || len(e.dc.path.pts) != 5 {
					t.Fatalf("inPath=%v path=%v, want the existing five-point widening", e.dc.inPath, e.dc.path.pts)
				}
			},
		},
		{
			typ: EMR_ABORTPATH, size: 8, prefix: geomTestOpenPath,
			valid: func() []byte { return rawRec(EMR_ABORTPATH, nil) },
			check: func(t *testing.T, e *EMF, dev *recDevice) {
				t.Helper()
				geomTestNoDraw(t, dev)
				if e.dc.inPath || len(e.dc.path.pts) != 0 || e.dc.current != (PointL{9, 2}) {
					t.Fatalf("inPath=%v path=%v current=%v", e.dc.inPath, e.dc.path.pts, e.dc.current)
				}
			},
		},
	}
}

func geomTestPrefix(spec geomTestSpec) [][]byte {
	if spec.prefix == nil {
		return nil
	}
	return spec.prefix()
}

func geomTestHarness(t *testing.T, opts ParseOptions, prefix ...[]byte) *EMF {
	t.Helper()
	e := playHarness(opts)
	e.dc.path.limit = e.opts.Limits.normalized().MaxPathPoints
	for _, rec := range prefix {
		if err := e.playRecord(binary.LittleEndian.Uint32(rec[:4]), rec); err != nil {
			t.Fatalf("test prefix: %v", err)
		}
	}
	if ds := e.Diagnostics(); len(ds) != 0 {
		t.Fatalf("test prefix diagnostics: %+v", ds)
	}
	return e
}

func geomTestInvoke(t *testing.T, e *EMF, typ uint32, rec []byte) error {
	t.Helper()
	e.idx, e.off = 9, 123
	return e.playRecord(typ, rec)
}

func geomTestSameState(t *testing.T, wantDC deviceContext, wantDev *recDevice, got *EMF, gotDev *recDevice) {
	t.Helper()
	if !regionDCEqual(got.dc.clone(), wantDC) {
		t.Fatalf("DC changed relative to clean playback:\n got current=%v inPath=%v path=%v\nwant current=%v inPath=%v path=%v",
			got.dc.current, got.dc.inPath, got.dc.path.pts, wantDC.current, wantDC.inPath, wantDC.path.pts)
	}
	if !reflect.DeepEqual(gotDev, wantDev) {
		t.Fatalf("device callbacks differ from clean playback:\n got %#v\nwant %#v", gotDev, wantDev)
	}
}

func geomTestReplayWire(t *testing.T, opts ParseOptions, recs ...[]byte) (*EMF, *recDevice) {
	t.Helper()
	dev := &recDevice{}
	e, err := ParseWithOptions(buildEMF(recs...), dev, opts)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("Play: %v", err)
	}
	if ds := e.Diagnostics(); len(ds) != 0 {
		t.Fatalf("diagnostics: %+v", ds)
	}
	return e, dev
}

func geomTestPadded(valid []byte, required int) []byte {
	padded := append(append([]byte(nil), valid...), 0xDE, 0xAD, 0xBE, 0xEF)
	binary.LittleEndian.PutUint32(padded[4:8], uint32(required+4))
	return padded
}

func geomTestBadDeclarations(required int) []struct {
	declared uint32
	kind     error
} {
	var bad []struct {
		declared uint32
		kind     error
	}
	seen := make(map[uint32]bool)
	add := func(declared uint32, kind error) {
		if !seen[declared] {
			seen[declared] = true
			bad = append(bad, struct {
				declared uint32
				kind     error
			}{declared, kind})
		}
	}
	for _, v := range []uint32{0, 4, 8, uint32(required - 4)} {
		if v < uint32(required) {
			add(v, ErrInvalidEMF)
		}
	}
	for _, v := range []uint32{uint32(required + 1), uint32(required + 2), uint32(required + 3), 0xFFFFFFFF} {
		add(v, ErrInvalidEMF)
	}
	for _, v := range []uint32{uint32(required + 8), uint32(required + 100), 0xFFFFFFFC} {
		add(v, ErrTruncated)
	}
	return bad
}

func geomTestExpectAtomicReject(t *testing.T, e *EMF, before deviceContext, typ uint32, err error) {
	t.Helper()
	stateTestExpectError(t, err, ErrInvalidEMF, 123, 9, typ)
	if !regionDCEqual(e.dc.clone(), before) || len(e.Diagnostics()) != 0 {
		t.Fatal("strict rejection mutated DC or emitted diagnostics")
	}
	geomTestNoDraw(t, e.dev.(*recDevice))
}

func TestFixedGeomRecordsFraming(t *testing.T) {
	strictOpts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail}
	laxOpts := ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedIgnored}
	oracle := map[uint32]int{
		EMR_SETPIXELV: 20, EMR_MOVETOEX: 16, EMR_LINETO: 16,
		EMR_ELLIPSE: 24, EMR_RECTANGLE: 24, EMR_ROUNDRECT: 32,
		EMR_FILLPATH: 24, EMR_STROKEANDFILLPATH: 24, EMR_STROKEPATH: 24,
		EMR_BEGINPATH: 8, EMR_ENDPATH: 8, EMR_CLOSEFIGURE: 8,
		EMR_FLATTENPATH: 8, EMR_WIDENPATH: 8, EMR_ABORTPATH: 8,
	}
	specs := geomTestSpecs()
	if len(specs) != len(oracle) {
		t.Fatalf("spec count=%d oracle count=%d", len(specs), len(oracle))
	}
	seen := make(map[uint32]bool)
	for _, spec := range specs {
		seen[spec.typ] = true
		required := oracle[spec.typ]
		t.Run(RecordName(spec.typ), func(t *testing.T) {
			if required == 0 || spec.size != required || fixedGeomRecordSize(spec.typ) != required || minRecordSize[spec.typ] != required {
				t.Fatalf("size oracle=%d spec=%d helper=%d scanner=%d", required, spec.size,
					fixedGeomRecordSize(spec.typ), minRecordSize[spec.typ])
			}
			valid := spec.valid()
			if len(valid) != required || binary.LittleEndian.Uint32(valid[0:4]) != spec.typ || binary.LittleEndian.Uint32(valid[4:8]) != uint32(required) {
				t.Fatalf("invalid test fixture: len=%d header=%x", len(valid), valid[:8])
			}

			// Minimum records: a clean direct replay checks the observable callback
			// or state commit. The real wire and padded variants must reproduce it.
			clean := geomTestHarness(t, strictOpts, geomTestPrefix(spec)...)
			if err := geomTestInvoke(t, clean, spec.typ, valid); err != nil {
				t.Fatalf("strict minimum record: %v", err)
			}
			if ds := clean.Diagnostics(); len(ds) != 0 {
				t.Fatalf("strict diagnostics: %+v", ds)
			}
			cleanDev := clean.dev.(*recDevice)
			spec.check(t, clean, cleanDev)
			wantDC := clean.dc.clone()

			for _, opts := range []ParseOptions{strictOpts, laxOpts} {
				direct := geomTestHarness(t, opts, geomTestPrefix(spec)...)
				if err := geomTestInvoke(t, direct, spec.typ, valid); err != nil {
					t.Fatalf("direct clean strict=%v: %v", opts.Strict, err)
				}
				if ds := direct.Diagnostics(); len(ds) != 0 {
					t.Fatalf("clean diagnostics: %+v", ds)
				}
				geomTestSameState(t, wantDC, cleanDev, direct, direct.dev.(*recDevice))

				padded := geomTestPadded(valid, required)
				dp := geomTestHarness(t, opts, geomTestPrefix(spec)...)
				if err := geomTestInvoke(t, dp, spec.typ, padded); err != nil {
					t.Fatalf("declared alignment padding: %v", err)
				}
				if ds := dp.Diagnostics(); len(ds) != 0 {
					t.Fatalf("padded diagnostics: %+v", ds)
				}
				geomTestSameState(t, wantDC, cleanDev, dp, dp.dev.(*recDevice))

				// Caller-owned bytes after the declared record are not part of it.
				trailing := append(append([]byte(nil), valid...), 1, 2, 3, 4)
				dt := geomTestHarness(t, opts, geomTestPrefix(spec)...)
				if err := geomTestInvoke(t, dt, spec.typ, trailing); err != nil {
					t.Fatalf("undeclared trailing bytes: %v", err)
				}
				if ds := dt.Diagnostics(); len(ds) != 0 {
					t.Fatalf("trailing diagnostics: %+v", ds)
				}
				geomTestSameState(t, wantDC, cleanDev, dt, dt.dev.(*recDevice))
			}

			wantWireDev := *cleanDev
			wantWireDev.beginCalls, wantWireDev.endCalls = 1, 1
			wireClean, wireDev := geomTestReplayWire(t, strictOpts, append(geomTestPrefix(spec), valid)...)
			geomTestSameState(t, wantDC, &wantWireDev, wireClean, wireDev)
			wirePaddedRec := geomTestPadded(valid, required)
			wirePadded, wirePaddedDev := geomTestReplayWire(t, strictOpts, append(geomTestPrefix(spec), wirePaddedRec)...)
			geomTestSameState(t, wantDC, &wantWireDev, wirePadded, wirePaddedDev)
			wireCompat, wireCompatDev := geomTestReplayWire(t, laxOpts, append(geomTestPrefix(spec), wirePaddedRec)...)
			geomTestSameState(t, wantDC, &wantWireDev, wireCompat, wireCompatDev)

			// Fewer bytes than the handler's fixed fields are always truncated,
			// regardless of what the incomplete Size header happens to contain.
			open := geomTestOpenPath()
			for n := 0; n < required; n++ {
				e := geomTestHarness(t, strictOpts, open...)
				before := e.dc.clone()
				err := geomTestInvoke(t, e, spec.typ, append([]byte(nil), valid[:n]...))
				stateTestExpectError(t, err, ErrTruncated, 123, 9, spec.typ)
				if !regionDCEqual(e.dc.clone(), before) || len(e.Diagnostics()) != 0 {
					t.Fatalf("strict truncation len=%d mutated DC or emitted diagnostics", n)
				}
				geomTestNoDraw(t, e.dev.(*recDevice))

				le := geomTestHarness(t, laxOpts, open...)
				before = le.dc.clone()
				if err := geomTestInvoke(t, le, spec.typ, append([]byte(nil), valid[:n]...)); err != nil {
					t.Fatalf("compat truncation len=%d returned error: %v", n, err)
				}
				ds := le.Diagnostics()
				if len(ds) != 1 || ds[0].Offset != 123 || ds[0].RecordIndex != 9 || ds[0].RecordType != spec.typ || ds[0].Message == "" {
					t.Fatalf("compat truncation len=%d diagnostics=%+v", n, ds)
				}
				if !regionDCEqual(le.dc.clone(), before) {
					t.Fatalf("compat truncation len=%d mutated DC", n)
				}
				geomTestNoDraw(t, le.dev.(*recDevice))
			}

			// Declared sizes are checked against the fixed fields and the actual
			// backing bytes even when that backing could hold a larger record.
			backing := append(append([]byte(nil), valid...), 0, 0, 0, 0)
			for _, tc := range geomTestBadDeclarations(required) {
				bad := append([]byte(nil), backing...)
				binary.LittleEndian.PutUint32(bad[4:8], tc.declared)
				e := geomTestHarness(t, strictOpts, open...)
				before := e.dc.clone()
				err := geomTestInvoke(t, e, spec.typ, bad)
				stateTestExpectError(t, err, tc.kind, 123, 9, spec.typ)
				if !regionDCEqual(e.dc.clone(), before) || len(e.Diagnostics()) != 0 {
					t.Fatalf("strict declared=%d mutated DC or emitted diagnostics", tc.declared)
				}
				geomTestNoDraw(t, e.dev.(*recDevice))

				le := geomTestHarness(t, laxOpts, open...)
				before = le.dc.clone()
				if err := geomTestInvoke(t, le, spec.typ, bad); err != nil {
					t.Fatalf("compat declared=%d returned error: %v", tc.declared, err)
				}
				ds := le.Diagnostics()
				if len(ds) != 1 || ds[0].Offset != 123 || ds[0].RecordIndex != 9 || ds[0].RecordType != spec.typ || ds[0].Message == "" {
					t.Fatalf("compat declared=%d diagnostics=%+v", tc.declared, ds)
				}
				if !regionDCEqual(le.dc.clone(), before) {
					t.Fatalf("compat declared=%d mutated DC", tc.declared)
				}
				geomTestNoDraw(t, le.dev.(*recDevice))
			}

			// A rejected attempt must not consume the pending path or poison the
			// DC/device for a following valid record. Compare that continuation
			// with an untouched harness executing the same two records.
			bad := geomTestPadded(valid, required)
			binary.LittleEndian.PutUint32(bad[4:8], uint32(required-4))
			for _, opts := range []ParseOptions{strictOpts, laxOpts} {
				recovery := geomTestHarness(t, opts, open...)
				if opts.Strict {
					err := geomTestInvoke(t, recovery, spec.typ, bad)
					stateTestExpectError(t, err, ErrInvalidEMF, 123, 9, spec.typ)
				} else {
					if err := geomTestInvoke(t, recovery, spec.typ, bad); err != nil {
						t.Fatalf("compat malformed before recovery: %v", err)
					}
					if ds := recovery.Diagnostics(); len(ds) != 1 {
						t.Fatalf("compat malformed diagnostics=%+v", ds)
					}
				}
				if err := recovery.playRecord(spec.typ, valid); err != nil {
					t.Fatalf("valid record after rejection: %v", err)
				}
				expected := geomTestHarness(t, opts, open...)
				if err := geomTestInvoke(t, expected, spec.typ, valid); err != nil {
					t.Fatalf("clean recovery baseline: %v", err)
				}
				geomTestSameState(t, expected.dc.clone(), expected.dev.(*recDevice), recovery, recovery.dev.(*recDevice))
				if ds := recovery.Diagnostics(); len(ds) != map[bool]int{true: 0, false: 1}[opts.Strict] {
					t.Fatalf("recovery diagnostics=%+v", ds)
				}
			}

			// A malformed wire record is rejected by the strict scanner before
			// playback and stops non-strict scanning without executing a later
			// drawing record. The handler-level compatible diagnostic is covered
			// by the direct matrix above, where the scanner does not intercept it.
			sentinel := rawRec(EMR_RECTANGLE, geomTestRectBody(10, 11, 40, 41))
			sentinelDev := &recDevice{rects: []RectL{{10, 11, 40, 41}, {10, 11, 40, 41}}, beginCalls: 1, endCalls: 1}
			for _, tc := range geomTestBadDeclarations(required) {
				if tc.kind != ErrInvalidEMF {
					continue // Extents beyond the wire are tested as truncation below.
				}
				corrupt := make([]byte, required+4)
				binary.LittleEndian.PutUint32(corrupt[0:4], spec.typ)
				binary.LittleEndian.PutUint32(corrupt[4:8], tc.declared)

				strictDev := &recDevice{}
				se, err := ParseWithOptions(buildEMF(corrupt, sentinel), strictDev, strictOpts)
				if err == nil || se != nil {
					t.Fatalf("strict scanner accepted declared=%d (e=%v err=%v)", tc.declared, se != nil, err)
				}
				var pe *ParseError
				// Sizes below 8 or unaligned fail before the scanner counts the
				// record. An aligned size of at least 8 is counted, then rejected
				// below the minimum fixed layout for its type.
				undersizedAligned := tc.declared >= 8 && tc.declared%4 == 0
				wantIndex := 1
				if undersizedAligned {
					wantIndex = 2
				}
				if !errors.As(err, &pe) || !errors.Is(err, ErrInvalidEMF) || pe.Offset != 88 || pe.RecordIndex != wantIndex || pe.RecordType != spec.typ || pe.Msg == "" {
					t.Fatalf("strict scanner declared=%d error=%#v", tc.declared, err)
				}
				if !reflect.DeepEqual(strictDev, &recDevice{}) {
					t.Fatalf("strict scanner invoked device callbacks: %#v", strictDev)
				}

				// Non-strict scanning draws the valid sentinel before the fault
				// and never reaches the one after it. A header that violates a
				// basic structural rule stops the scan silently. An aligned but
				// undersized record instead reaches the handler, whose framing
				// emits one compatible diagnostic; the following zero Size ends
				// the scan.
				laxDev := &recDevice{}
				le, err := ParseWithOptions(buildEMF(sentinel, corrupt, sentinel), laxDev, laxOpts)
				if err != nil || le == nil {
					t.Fatalf("compat Parse declared=%d: e=%v err=%v", tc.declared, le != nil, err)
				}
				if err := le.Play(); err != nil {
					t.Fatalf("compat Play declared=%d: %v", tc.declared, err)
				}
				ds := le.Diagnostics()
				if undersizedAligned {
					if len(ds) != 1 || ds[0].Offset != 112 || ds[0].RecordIndex != 3 || ds[0].RecordType != spec.typ || ds[0].Message == "" {
						t.Fatalf("compat handler declared=%d diagnostics=%+v", tc.declared, ds)
					}
				} else if len(ds) != 0 {
					t.Fatalf("compat scanner declared=%d diagnostics=%+v", tc.declared, ds)
				}
				if !reflect.DeepEqual(laxDev, sentinelDev) {
					t.Fatalf("compat declared=%d drew %#v, want only the preceding sentinel", tc.declared, laxDev)
				}
			}
		})
	}
	for typ := range oracle {
		if !seen[typ] {
			t.Fatalf("oracle type %d (%s) has no fixture", typ, RecordName(typ))
		}
	}
}

func TestFixedGeomRecordsWireTruncation(t *testing.T) {
	strictOpts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored}
	laxOpts := ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedIgnored}
	// buildEMF always appends EMR_EOF. For a wire that stops inside a record,
	// keep only its header and the supplied tail, and declare the shortened
	// stream length. A complete header count is never reached on these paths.
	rawWire := func(tail []byte) []byte {
		data := append(append([]byte(nil), buildEMF()[:88]...), tail...)
		binary.LittleEndian.PutUint32(data[48:52], uint32(len(data)))
		return data
	}
	for _, spec := range geomTestSpecs() {
		t.Run(RecordName(spec.typ), func(t *testing.T) {
			valid := spec.valid()
			required := spec.size
			backing := append(append([]byte(nil), valid...), 0, 0, 0, 0)
			short := append([]byte(nil), valid[:required-1]...)
			overdeclared := append([]byte(nil), backing...)
			binary.LittleEndian.PutUint32(overdeclared[4:8], uint32(required+8))
			for _, tc := range []struct {
				name          string
				tail          []byte
				truncatedType uint32
			}{
				{"one byte short", short, spec.typ},
				{"declared eight bytes beyond wire", overdeclared, spec.typ},
			} {
				if len(tc.tail) < 8 {
					// Seven remaining bytes cannot even hold the common header.
					tc.truncatedType = 0
				}
				se, err := ParseWithOptions(rawWire(tc.tail), &recDevice{}, strictOpts)
				if err == nil || se != nil {
					t.Fatalf("%s: strict Parse accepted truncated wire (e=%v err=%v)", tc.name, se != nil, err)
				}
				var pe *ParseError
				if !errors.As(err, &pe) || !errors.Is(err, ErrTruncated) || pe.Offset != 88 || pe.RecordIndex != 1 || pe.RecordType != tc.truncatedType || pe.Msg == "" {
					t.Fatalf("%s: strict truncation error=%#v", tc.name, err)
				}

				// Non-strict scanning draws the valid prefix and then stops at
				// the truncated wire before reaching the handler or diagnostics.
				// No following record is appended: these bytes are a genuinely
				// incomplete final record, not an overdeclared complete one.
				prefix := rawRec(EMR_RECTANGLE, geomTestRectBody(10, 11, 40, 41))
				dev := &recDevice{}
				data := rawWire(append(append([]byte(nil), prefix...), tc.tail...))
				e, err := ParseWithOptions(data, dev, laxOpts)
				if err != nil || e == nil {
					t.Fatalf("%s compat Parse: e=%v err=%v", tc.name, e != nil, err)
				}
				if err := e.Play(); err != nil {
					t.Fatalf("%s compat Play: %v", tc.name, err)
				}
				if len(e.Diagnostics()) != 0 {
					t.Fatalf("%s compat scanner diagnostics: %+v", tc.name, e.Diagnostics())
				}
				want := &recDevice{rects: []RectL{{10, 11, 40, 41}, {10, 11, 40, 41}}, beginCalls: 1, endCalls: 1}
				if !reflect.DeepEqual(dev, want) {
					t.Fatalf("%s compat stopped at wrong point: %#v", tc.name, dev)
				}
			}
		})
	}
}

func TestFixedGeomRecordUnknownAndMalformedDeclaredBounds(t *testing.T) {
	const unknown = uint32(0xF0F0)
	strict := playHarness(ParseOptions{Strict: true})
	before := strict.dc.clone()
	strict.idx, strict.off = 4, 56
	err := strict.playFixedGeomRecord(unknown, rawRec(unknown, nil))
	stateTestExpectError(t, err, ErrInvalidEMF, 56, 4, unknown)
	if !regionDCEqual(strict.dc.clone(), before) || len(strict.Diagnostics()) != 0 {
		t.Fatal("unknown fixed geometry record changed state strictly")
	}
	geomTestNoDraw(t, strict.dev.(*recDevice))

	lax := playHarness(ParseOptions{Strict: false})
	before = lax.dc.clone()
	lax.idx, lax.off = 4, 56
	if err := lax.playFixedGeomRecord(unknown, rawRec(unknown, nil)); err != nil {
		t.Fatalf("compat unknown fixed geometry record: %v", err)
	}
	ds := lax.Diagnostics()
	if len(ds) != 1 || ds[0].Offset != 56 || ds[0].RecordIndex != 4 || ds[0].RecordType != unknown || ds[0].Message == "" {
		t.Fatalf("compat unknown diagnostics=%+v", ds)
	}
	if !regionDCEqual(lax.dc.clone(), before) {
		t.Fatal("unknown fixed geometry record changed state in compat mode")
	}
	geomTestNoDraw(t, lax.dev.(*recDevice))
}

func TestSetPixelVReservedRejectedAtomically(t *testing.T) {
	strictOpts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail}
	laxOpts := ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedIgnored}
	colorBytes := []byte{0x11, 0x22, 0x33, 0}
	valid := rawRec(EMR_SETPIXELV, bCat(bI32(12), bI32(34), colorBytes))
	wantPixels := &recDevice{pixels: []ColorRef{{Red: 0x11, Green: 0x22, Blue: 0x33}}}
	if len(valid) != 20 || valid[19] != 0 {
		t.Fatalf("fixture len=%d reserved=%d", len(valid), valid[19])
	}
	for _, reserved := range []byte{0x03, 0x11, 0x7F, 0x80, 0xFF} {
		bad := append([]byte(nil), valid...)
		bad[19] = reserved

		e := geomTestHarness(t, strictOpts)
		before := e.dc.clone()
		err := geomTestInvoke(t, e, EMR_SETPIXELV, bad)
		stateTestExpectError(t, err, ErrInvalidEMF, 123, 9, EMR_SETPIXELV)
		if !strings.Contains(err.Error(), "Reserved") {
			t.Fatalf("reserved=0x%02X error lacks Reserved context: %v", reserved, err)
		}
		geomTestExpectAtomicReject(t, e, before, EMR_SETPIXELV, err)
		if err := e.playRecord(EMR_SETPIXELV, valid); err != nil {
			t.Fatalf("strict valid pixel after reject: %v", err)
		}
		if !reflect.DeepEqual(e.dev, wantPixels) || len(e.Diagnostics()) != 0 {
			t.Fatalf("strict continuation device=%#v diagnostics=%+v", e.dev, e.Diagnostics())
		}

		le := geomTestHarness(t, laxOpts)
		before = le.dc.clone()
		if err := geomTestInvoke(t, le, EMR_SETPIXELV, bad); err != nil {
			t.Fatalf("compat reserved=0x%02X returned error: %v", reserved, err)
		}
		ds := le.Diagnostics()
		if len(ds) != 1 || ds[0].Offset != 123 || ds[0].RecordIndex != 9 || ds[0].RecordType != EMR_SETPIXELV ||
			!strings.Contains(ds[0].Message, "Reserved") {
			t.Fatalf("compat reserved=0x%02X diagnostics=%+v", reserved, ds)
		}
		if !regionDCEqual(le.dc.clone(), before) {
			t.Fatalf("compat reserved=0x%02X changed DC", reserved)
		}
		geomTestNoDraw(t, le.dev.(*recDevice))
		if err := le.playRecord(EMR_SETPIXELV, valid); err != nil {
			t.Fatalf("compat valid pixel after reject: %v", err)
		}
		if len(le.Diagnostics()) != 1 || !reflect.DeepEqual(le.dev, wantPixels) {
			t.Fatalf("compat continuation diagnostics=%+v device=%#v", le.Diagnostics(), le.dev)
		}

		// Parsing only scans framing; the strict playback error is positioned at
		// the first pixel and prevents the following valid pixel from drawing.
		data := buildEMF(bad, valid)
		dev := &recDevice{}
		var perr error
		e, perr = ParseWithOptions(data, dev, strictOpts)
		if perr != nil || e == nil {
			t.Fatalf("strict Parse reserved=0x%02X: e=%v err=%v", reserved, e != nil, perr)
		}
		err = e.Play()
		stateTestExpectError(t, err, ErrInvalidEMF, 88, 2, EMR_SETPIXELV)
		if !strings.Contains(err.Error(), "Reserved") {
			t.Fatalf("strict wire reserved=0x%02X error lacks Reserved context: %v", reserved, err)
		}
		if len(e.Diagnostics()) != 0 || len(dev.pixels) != 0 {
			t.Fatalf("strict wire reserved=0x%02X diagnostics=%+v pixels=%v", reserved, e.Diagnostics(), dev.pixels)
		}

		// Compatible playback diagnoses the invalid pixel, keeps pixels intact,
		// and can draw the following valid pixel from the same wire stream.
		cdev := &recDevice{}
		ce, err := ParseWithOptions(data, cdev, laxOpts)
		if err != nil || ce == nil {
			t.Fatalf("compat Parse reserved=0x%02X: e=%v err=%v", reserved, ce != nil, err)
		}
		if err := ce.Play(); err != nil {
			t.Fatalf("compat Play reserved=0x%02X: %v", reserved, err)
		}
		ds = ce.Diagnostics()
		if len(ds) != 1 || ds[0].Offset != 88 || ds[0].RecordIndex != 2 || ds[0].RecordType != EMR_SETPIXELV || !strings.Contains(ds[0].Message, "Reserved") {
			t.Fatalf("compat wire reserved=0x%02X diagnostics=%+v", reserved, ds)
		}
		if !reflect.DeepEqual(cdev.pixels, wantPixels.pixels) {
			t.Fatalf("compat wire reserved=0x%02X pixels=%+v", reserved, cdev.pixels)
		}
	}
}

func TestSetPixelVPaletteEncodingsAccepted(t *testing.T) {
	// Reserved 0x01/0x02/0x10 被接受并原样传给设备，由 DC 的调色板解析颜色。
	strictOpts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail}
	laxOpts := ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedIgnored}
	for _, reserved := range []byte{0x01, 0x02, 0x10} {
		for _, opts := range []ParseOptions{strictOpts, laxOpts} {
			rec := rawRec(EMR_SETPIXELV, bCat(bI32(12), bI32(34), []byte{0x11, 0x22, 0x33, reserved}))
			e := geomTestHarness(t, opts)
			if err := e.playRecord(EMR_SETPIXELV, rec); err != nil {
				t.Fatalf("reserved=0x%02X strict=%v err=%v", reserved, opts.Strict, err)
			}
			want := &recDevice{pixels: []ColorRef{{Red: 0x11, Green: 0x22, Blue: 0x33, Reserved: reserved}}}
			if !reflect.DeepEqual(e.dev, want) || len(e.Diagnostics()) != 0 {
				t.Fatalf("reserved=0x%02X strict=%v device=%#v diagnostics=%+v", reserved, opts.Strict, e.dev, e.Diagnostics())
			}
		}
	}
}
