package emf

import (
	"errors"
	"image"
	"math"
	"reflect"
	"testing"
)

// These helpers build exact wire bytes. Unlike rawRec, they never pad an
// intentionally short, unaligned, or overlong clipping record.
func rawClipRec(typ, size uint32, payload []byte) []byte {
	return bCat(bU32(typ), bU32(size), payload)
}

func clipRecordExact(typ uint32, body []byte) []byte {
	return rawClipRec(typ, uint32(8+len(body)), body)
}

func clipRectRec(typ uint32, r RectL) []byte {
	return clipRecordExact(typ, rectBody(r))
}

func clipExtSelect(data []byte, mode, declared, extra uint32) []byte {
	return clipRecordExact(EMR_EXTSELECTCLIPRGN, bCat(bU32(declared), bU32(mode), data, make([]byte, extra)))
}

func clipHarness(opts ParseOptions) *EMF {
	return &EMF{dc: *newDeviceContext(), plus: newPlusState(), dev: &recDevice{}, opts: opts}
}

func clipRectsOf(reg *regionObj) []RectL {
	if reg == nil {
		return nil
	}
	out := make([]RectL, len(reg.rects))
	copy(out, reg.rects)
	return out
}

func clipSameRects(a, b []RectL) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func clipNeedRects(t *testing.T, got *regionObj, want []RectL) {
	t.Helper()
	if !clipSameRects(clipRectsOf(got), want) {
		t.Fatalf("region=%v, want %v", clipRectsOf(got), want)
	}
}

func clipNeedState(t *testing.T, e *EMF, clip, meta *regionObj, metaSet bool) {
	t.Helper()
	if !clipSameRects(clipRectsOf(e.dc.clip), clipRectsOf(clip)) ||
		!clipSameRects(clipRectsOf(e.dc.metaClip), clipRectsOf(meta)) || e.dc.metaSet != metaSet {
		t.Fatalf("DC clip/meta=%v/%v/set=%v, want %v/%v/set=%v",
			clipRectsOf(e.dc.clip), clipRectsOf(e.dc.metaClip), e.dc.metaSet,
			clipRectsOf(clip), clipRectsOf(meta), metaSet)
	}
}

func clipCanonical(t *testing.T, rs []RectL) *regionObj {
	t.Helper()
	reg, err := canonicalRegion(rs, 1<<16)
	if err != nil {
		t.Fatalf("canonicalRegion(%v): %v", rs, err)
	}
	return reg
}

func clipDeviceIdle(d *recDevice) bool {
	return d.rects == nil && d.fills == nil && d.strokes == nil && d.beziers == nil &&
		d.texts == nil && d.pixels == nil && d.solids == nil && d.paths == 0 &&
		d.inverts == 0 && d.xors == 0 && d.dibs == nil && d.arcs == nil &&
		len(d.plusFills)+len(d.plusStrokes)+len(d.plusImages)+len(d.plusTexts)+len(d.plusClears) == 0
}

func clipNeedParse(t *testing.T, err, kind error, idx int, off int64, typ uint32) {
	t.Helper()
	var pe *ParseError
	if !errors.As(err, &pe) || !errors.Is(err, kind) || pe.RecordIndex != idx || pe.Offset != off || pe.RecordType != typ || pe.Msg == "" {
		t.Fatalf("err=%#v, want ParseError(%v) at offset=%d index=%d type=%d", err, kind, off, idx, typ)
	}
}

func TestClipRecordsExtSelectModes(t *testing.T) {
	big := RectL{0, 0, 12, 9}
	hole := RectL{3, 2, 7, 6}
	for _, tc := range []struct {
		name               string
		mode               uint32
		start, input, want []RectL
		nilOK              bool
	}{
		{"AND", uint32(RgnAnd), []RectL{big}, []RectL{{5, 4, 10, 8}}, []RectL{{5, 4, 10, 8}}, true},
		{"AND-disjoint-empty", uint32(RgnAnd), []RectL{big}, []RectL{{20, 20, 30, 30}}, []RectL{}, true},
		{"AND-explicit-empty-input", uint32(RgnAnd), []RectL{big}, []RectL{}, []RectL{}, true},
		{"OR-islands", uint32(RgnOr), []RectL{{0, 0, 2, 2}}, []RectL{{5, 5, 8, 7}}, []RectL{{0, 0, 2, 2}, {5, 5, 8, 7}}, false},
		{"OR-empty-source", uint32(RgnOr), []RectL{big}, []RectL{}, []RectL{big}, false},
		{"OR-empty-dest", uint32(RgnOr), nil, []RectL{hole}, []RectL{hole}, false},
		{"OR-touching", uint32(RgnOr), []RectL{{0, 0, 2, 2}}, []RectL{{2, 0, 4, 2}}, []RectL{{0, 0, 4, 2}}, false},
		{"DIFF-carves-hole", uint32(RgnDiff), []RectL{big}, []RectL{hole},
			[]RectL{{0, 0, 12, 2}, {0, 2, 3, 6}, {7, 2, 12, 6}, {0, 6, 12, 9}}, false},
		{"DIFF-disjoint-identity", uint32(RgnDiff), []RectL{{1, 1, 3, 3}}, []RectL{{5, 5, 8, 9}}, []RectL{{1, 1, 3, 3}}, false},
		{"DIFF-empty-dest", uint32(RgnDiff), nil, []RectL{big}, []RectL{}, false},
		{"DIFF-erases-all", uint32(RgnDiff), []RectL{hole}, []RectL{big}, []RectL{}, false},
		{"XOR-carves-hole", uint32(RgnXor), []RectL{big}, []RectL{hole},
			[]RectL{{0, 0, 12, 2}, {0, 2, 3, 6}, {7, 2, 12, 6}, {0, 6, 12, 9}}, false},
		{"XOR-vertical-cut", uint32(RgnXor), []RectL{big}, []RectL{{3, 0, 7, 9}}, []RectL{{0, 0, 3, 9}, {7, 0, 12, 9}}, false},
		{"XOR-touch-union", uint32(RgnXor), []RectL{{0, 0, 4, 4}}, []RectL{{4, 0, 6, 4}}, []RectL{{0, 0, 6, 4}}, false},
		{"XOR-empty-source", uint32(RgnXor), []RectL{hole}, []RectL{}, []RectL{hole}, false},
		{"COPY-island", uint32(RgnCopy), []RectL{big}, []RectL{hole}, []RectL{hole}, true},
		{"COPY-empty", uint32(RgnCopy), []RectL{big}, []RectL{}, []RectL{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wire := encodeTestRegion(tc.input)
			starts := []*regionObj{clipCanonical(t, tc.start)}
			if tc.nilOK {
				starts = append(starts, nil)
			}
			for _, start := range starts {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail}, dev)
				e.dc.clip = start
				before := clipRectsOf(start)
				err := e.playRecord(EMR_EXTSELECTCLIPRGN, clipExtSelect(wire, tc.mode, uint32(len(wire)), 0))
				if start == nil {
					switch tc.mode {
					case uint32(RgnAnd), uint32(RgnCopy):
					default:
						if !errors.Is(err, ErrUnsupported) {
							t.Fatalf("unbounded mode %d err=%v", tc.mode, err)
						}
						clipNeedState(t, e, nil, nil, false)
						continue
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				if ds := e.Diagnostics(); len(ds) != 0 {
					t.Fatalf("diagnostics=%+v", ds)
				}
				want := tc.want
				if start == nil {
					want = tc.input // AND/COPY adopt the parsed finite region
				}
				clipNeedRects(t, e.dc.clip, want)
				if e.dc.metaSet || e.dc.metaClip != nil {
					t.Fatal("EXTSELECT modified metadata")
				}
				// Immutable identity fast paths may return the existing
				// canonical source. Non-identity results must be fresh, and a
				// source is never modified or later replaced by the result.
				if !reflect.DeepEqual(clipRectsOf(start), before) {
					t.Fatalf("source mutated: %v", clipRectsOf(start))
				}
				if e.dc.clip == start && tc.mode == uint32(RgnCopy) && len(tc.input) > 0 {
					t.Fatal("COPY returned the old source instead of a new snapshot")
				}
				if !clipDeviceIdle(dev) {
					t.Fatalf("clip reached device: %+v", dev)
				}
			}
		})
	}
}

func TestClipRecordsExtSelectWireValidationAndAtomicity(t *testing.T) {
	base := RectL{1, 2, 11, 9}
	seed := clipCanonical(t, []RectL{{0, 0, 12, 10}})
	meta := clipCanonical(t, []RectL{{2, 1, 8, 7}})
	wire := encodeTestRegion([]RectL{base})
	emptyWire := encodeTestRegion(nil)
	badBounds := clipRegionData(32, 1, 1, 16, RectL{2, 2, 11, 9}, base) // Left lies outside Bounds
	nonTight := clipRegionData(32, 1, 1, 16, RectL{0, 0, 12, 10}, base)
	emptyBounds := clipRegionData(32, 1, 0, 0, RectL{0, 0, 1, 1})
	trailing4 := clipExtSelect(wire, uint32(RgnCopy), uint32(len(wire)), 4)
	trailing4[len(trailing4)-1] = 1
	shortHeader := rawClipRec(EMR_EXTSELECTCLIPRGN, 8, nil)
	mismatch := clipExtSelect(nil, uint32(RgnCopy), 0, 0)
	mismatch[4]++
	twoRows := encodeTestRegion([]RectL{{0, 0, 1, 1}, {1, 0, 2, 1}})
	tests := []struct {
		name  string
		rec   []byte
		limit int
		kind  error
	}{
		{"nil", nil, 0, ErrTruncated},
		{"header only", shortHeader, 0, ErrTruncated},
		{"prefix 12", rawClipRec(EMR_EXTSELECTCLIPRGN, 12, make([]byte, 4)), 0, ErrTruncated},
		{"short 15", rawClipRec(EMR_EXTSELECTCLIPRGN, 15, make([]byte, 7)), 0, ErrTruncated},
		{"mismatched size", mismatch, 0, ErrInvalidEMF},
		{"unaligned header", rawClipRec(EMR_EXTSELECTCLIPRGN, 17, make([]byte, 9)), 0, ErrInvalidEMF},
		{"mode 0", clipExtSelect(nil, 0, 0, 0), 0, ErrInvalidEMF},
		{"mode 6", clipExtSelect(nil, 6, 0, 0), 0, ErrInvalidEMF},
		{"maxuint mode", clipExtSelect(nil, math.MaxUint32, 0, 0), 0, ErrInvalidEMF},
		{"zero AND", clipExtSelect(nil, uint32(RgnAnd), 0, 0), 0, ErrInvalidEMF},
		{"zero DIFF", clipExtSelect(nil, uint32(RgnDiff), 0, 0), 0, ErrInvalidEMF},
		{"zero OR", clipExtSelect(nil, uint32(RgnOr), 0, 0), 0, ErrInvalidEMF},
		{"zero XOR", clipExtSelect(nil, uint32(RgnXor), 0, 0), 0, ErrInvalidEMF},
		{"zero COPY trailing4", clipExtSelect(nil, uint32(RgnCopy), 0, 4), 0, ErrInvalidEMF},
		{"zero COPY trailing1", clipExtSelect(nil, uint32(RgnCopy), 0, 1), 0, ErrInvalidEMF},
		{"zero COPY declared nonzero", clipExtSelect(nil, uint32(RgnCopy), 1, 0), 0, ErrTruncated},
		{"declared huge", clipExtSelect(wire, uint32(RgnCopy), math.MaxUint32, 0), 0, ErrTruncated},
		{"region truncated", clipExtSelect(wire[:len(wire)-4], uint32(RgnCopy), uint32(len(wire)), 0), 0, ErrTruncated},
		{"trailing zero", clipExtSelect(wire, uint32(RgnCopy), uint32(len(wire)), 4), 0, ErrInvalidEMF},
		{"trailing 1 zero byte", clipExtSelect(wire, uint32(RgnCopy), uint32(len(wire)), 1), 0, ErrInvalidEMF},
		{"trailing nonzero", trailing4, 0, ErrInvalidEMF},
		{"short declaration bytes present", clipExtSelect(wire[:28], uint32(RgnCopy), 28, 0), 0, ErrInvalidEMF},
		{"region header size", clipExtSelect(clipRegionRaw(0x24, 1, 1, 16, base), uint32(RgnCopy), 48, 0), 0, ErrInvalidEMF},
		{"region header type", clipExtSelect(clipRegionRaw(32, 2, 1, 16, base), uint32(RgnCopy), 48, 0), 0, ErrInvalidEMF},
		{"invalid bounds", clipExtSelect(badBounds, uint32(RgnCopy), 48, 0), 0, ErrInvalidEMF},
		{"non-tight bounds", clipExtSelect(nonTight, uint32(RgnCopy), 48, 0), 0, ErrInvalidEMF},
		{"empty nonzero bounds", clipExtSelect(emptyBounds, uint32(RgnCopy), 32, 0), 0, ErrInvalidEMF},
		{"count mismatch low", clipExtSelect(clipRegionData(32, 1, 0, 16, RectL{0, 0, 0, 0}, base), uint32(RgnCopy), 32, 0), 0, ErrInvalidEMF},
		{"count mismatch high", clipExtSelect(clipRegionData(32, 1, 2, 16, RectL{0, 0, 0, 0}, base), uint32(RgnCopy), 32, 0), 0, ErrInvalidEMF},
		{"zero area rect", clipExtSelect(clipRegionRaw(32, 1, 1, 16, RectL{1, 2, 1, 9}), uint32(RgnCopy), 48, 0), 0, ErrInvalidEMF},
		{"inverted rect", clipExtSelect(clipRegionRaw(32, 1, 1, 16, RectL{11, 2, 1, 9}), uint32(RgnCopy), 48, 0), 0, ErrInvalidEMF},
		{"overlap invalid", clipExtSelect(encodeTestRegion([]RectL{base, {4, 4, 14, 8}}), uint32(RgnCopy), 64, 0), 0, ErrInvalidEMF},
		{"resource raw count", clipExtSelect(twoRows, uint32(RgnCopy), 64, 0), 1, ErrResourceLimit},
		{"resource combines more bands", clipExtSelect(wire, uint32(RgnDiff), uint32(len(wire)), 0), 1, ErrResourceLimit},
		{"malformed beats budget", clipExtSelect(badBounds, uint32(RgnCopy), 48, 0), 1, ErrInvalidEMF},
		{"explicit empty within budget", clipExtSelect(emptyWire, uint32(RgnAnd), uint32(len(emptyWire)), 0), 1, nil},
		{"resource identity OR still parses input", clipExtSelect(twoRows, uint32(RgnOr), 64, 0), 1, ErrResourceLimit},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, strict := range []bool{true, false} {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: strict, UnsupportedPolicy: UnsupportedWarn, Limits: Limits{MaxRegionRects: tc.limit}}, dev)
				e.off, e.idx = 256, 9
				e.dc.clip = seed
				e.dc.metaSet, e.dc.metaClip = true, meta
				err := e.playRecord(EMR_EXTSELECTCLIPRGN, tc.rec)
				if strict {
					if tc.kind != nil {
						clipNeedParse(t, err, tc.kind, 9, 256, EMR_EXTSELECTCLIPRGN)
					} else if err != nil {
						t.Fatal(err)
					}
				} else {
					if err != nil {
						t.Fatalf("lenient returned %v", err)
					}
				}
				ds := e.Diagnostics()
				if strict || tc.kind == nil {
					if len(ds) != 0 {
						t.Fatalf("unexpected diagnostics=%+v", ds)
					}
				} else if len(ds) != 1 || ds[0].Offset != 256 || ds[0].RecordIndex != 9 || ds[0].RecordType != EMR_EXTSELECTCLIPRGN || ds[0].Message == "" {
					t.Fatalf("lenient diagnostics=%+v", ds)
				}
				if tc.kind == nil {
					// Explicit empty AND is the one success case above.
					if e.dc.clip == nil || e.dc.clip == seed || e.dc.metaClip != meta || !e.dc.metaSet {
						t.Fatal("successful empty record did not replace only clip")
					}
				} else if e.dc.clip != seed || e.dc.metaClip != meta || !e.dc.metaSet {
					t.Fatalf("failed clip mutated DC: %p/%p/%v", e.dc.clip, e.dc.metaClip, e.dc.metaSet)
				}
				if !clipDeviceIdle(dev) {
					t.Fatal("clip record reached drawing device")
				}
			}
		})
	}
}

// clipRegionRaw sets the RegionData header explicitly, deriving a tight Bounds
// from the supplied rectangles just as an untrusted encoder would.
func clipRegionRaw(headerSize, typ, count, rgnSize uint32, rects ...RectL) []byte {
	b := bCat(bU32(headerSize), bU32(typ), bU32(count), bU32(rgnSize))
	var bounds RectL
	if len(rects) > 0 {
		bounds = rects[0]
		for _, r := range rects[1:] {
			if r.Left < bounds.Left {
				bounds.Left = r.Left
			}
			if r.Top < bounds.Top {
				bounds.Top = r.Top
			}
			if r.Right > bounds.Right {
				bounds.Right = r.Right
			}
			if r.Bottom > bounds.Bottom {
				bounds.Bottom = r.Bottom
			}
		}
	}
	b = append(b, bI32(bounds.Left)...)
	b = append(b, bI32(bounds.Top)...)
	b = append(b, bI32(bounds.Right)...)
	b = append(b, bI32(bounds.Bottom)...)
	for _, r := range rects {
		b = append(b, bI32(r.Left)...)
		b = append(b, bI32(r.Top)...)
		b = append(b, bI32(r.Right)...)
		b = append(b, bI32(r.Bottom)...)
	}
	return b
}

// clipRegionData writes all RegionData fields and Bounds verbatim.
func clipRegionData(headerSize, typ, count, rgnSize uint32, bounds RectL, rects ...RectL) []byte {
	b := bCat(bU32(headerSize), bU32(typ), bU32(count), bU32(rgnSize),
		bI32(bounds.Left), bI32(bounds.Top), bI32(bounds.Right), bI32(bounds.Bottom))
	for _, r := range rects {
		b = append(b, bI32(r.Left)...)
		b = append(b, bI32(r.Top)...)
		b = append(b, bI32(r.Right)...)
		b = append(b, bI32(r.Bottom)...)
	}
	return b
}

func rectBody(r RectL) []byte {
	return bCat(bI32(r.Left), bI32(r.Top), bI32(r.Right), bI32(r.Bottom))
}

func clipNeedStateExact(t *testing.T, e *EMF, clip, meta *regionObj, metaSet bool) {
	t.Helper()
	clipNeedState(t, e, clip, meta, metaSet)
	if (e.dc.clip == nil) != (clip == nil) || (e.dc.metaClip == nil) != (meta == nil) {
		t.Fatalf("DC region presence=%v/%v, want %v/%v", e.dc.clip == nil, e.dc.metaClip == nil, clip == nil, meta == nil)
	}
}

func TestClipRecordsRectModes(t *testing.T) {
	blank := clipCanonical(t, nil)
	band := clipCanonical(t, []RectL{{0, 0, 12, 9}})
	cut := RectL{3, 2, 7, 6}
	single := clipCanonical(t, []RectL{cut})
	island := RectL{30, 30, 40, 40}
	twoStrips := clipCanonical(t, []RectL{{0, 0, 3, 3}, {7, 0, 12, 3}})
	holeBands := []RectL{{0, 0, 12, 2}, {0, 2, 3, 6}, {7, 2, 12, 6}, {0, 6, 12, 9}}
	for _, tc := range []struct {
		name   string
		typ    uint32
		start  *regionObj
		rect   RectL
		want   []RectL
		denied bool
		limit  int
	}{
		{"INTERSECT unbounded tightens", EMR_INTERSECTCLIPRECT, nil, cut, []RectL{cut}, false, 0},
		{"INTERSECT trims", EMR_INTERSECTCLIPRECT, band, cut, []RectL{cut}, false, 0},
		{"INTERSECT disjoint empty", EMR_INTERSECTCLIPRECT, band, island, []RectL{}, false, 0},
		{"INTERSECT explicit empty stays empty", EMR_INTERSECTCLIPRECT, blank, island, []RectL{}, false, 0},
		{"INTERSECT identity", EMR_INTERSECTCLIPRECT, single, cut, []RectL{cut}, false, 0},
		{"INTERSECT two strips", EMR_INTERSECTCLIPRECT, twoStrips, RectL{0, 0, 12, 2}, []RectL{{0, 0, 3, 2}, {7, 0, 12, 2}}, false, 0},
		{"INTERSECT resource fail", EMR_INTERSECTCLIPRECT, twoStrips, RectL{0, 0, 12, 2}, []RectL{{0, 0, 3, 2}, {7, 0, 12, 2}}, false, 1},
		{"EXCLUDE cuts hole", EMR_EXCLUDECLIPRECT, band, cut, holeBands, false, 0},
		{"EXCLUDE disjoint identity", EMR_EXCLUDECLIPRECT, single, island, []RectL{cut}, false, 0},
		{"EXCLUDE everything", EMR_EXCLUDECLIPRECT, single, RectL{0, 0, 14, 11}, []RectL{}, false, 0},
		{"EXCLUDE explicit empty stays empty", EMR_EXCLUDECLIPRECT, blank, cut, []RectL{}, false, 0},
		{"EXCLUDE unlimited denied", EMR_EXCLUDECLIPRECT, nil, cut, nil, true, 0},
		{"EXCLUDE budget growth", EMR_EXCLUDECLIPRECT, band, cut, holeBands, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, strict := range []bool{true, false} {
				for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
					dev := &recDevice{}
					e := playHarnessWithDevice(ParseOptions{Strict: strict, UnsupportedPolicy: policy, Limits: Limits{MaxRegionRects: tc.limit}}, dev)
					e.dc.clip = tc.start
					e.dc.metaSet, e.dc.metaClip = true, band
					rec := clipRectRec(tc.typ, tc.rect)
					if tc.start == nil && tc.typ == EMR_INTERSECTCLIPRECT {
						rec[len(rec)-1] = 0
						rec[len(rec)-2] = 0
						rec[len(rec)-3] = 0
					}
					err := e.playRecord(tc.typ, rec)
					if tc.denied {
						if policy == UnsupportedFail {
							var ue *UnsupportedError
							if !errors.As(err, &ue) || ue.Feature != RecordName(tc.typ) || ue.RecordIndex != 0 || ue.Offset != 0 || ue.RecordType != tc.typ || !errors.Is(err, ErrUnsupported) {
								t.Fatalf("policy=%d err=%#v", policy, err)
							}
						} else if err != nil {
							t.Fatal(err)
						}
						wantDiag := 0
						if policy == UnsupportedWarn {
							wantDiag = 1
						}
						clipNeedExactDiagnostics(t, e.Diagnostics(), tc.typ, wantDiag)
						clipNeedStateExact(t, e, tc.start, band, true)
						if !clipDeviceIdle(dev) {
							t.Fatal("not a clipping record")
						}
						continue
					}
					if len(tc.want) > 1 && tc.limit == 1 && tc.start != nil {
						if strict {
							clipNeedParse(t, err, ErrResourceLimit, 0, 0, tc.typ)
							clipNeedExactDiagnostics(t, e.Diagnostics(), tc.typ, 0)
						} else if err != nil {
							t.Fatal(err)
						} else {
							clipNeedExactDiagnostics(t, e.Diagnostics(), tc.typ, 1)
						}
						clipNeedStateExact(t, e, tc.start, band, true)
						if !clipDeviceIdle(dev) {
							t.Fatal("not a clipping record")
						}
						continue
					}
					if err != nil {
						t.Fatal(err)
					}
					if len(e.Diagnostics()) != 0 {
						t.Fatalf("diagnostics=%+v", e.Diagnostics())
					}
					clipNeedRects(t, e.dc.clip, tc.want)
					if e.dc.clip == nil || e.dc.metaClip != band || !e.dc.metaSet {
						t.Fatal("record changed metadata or left clip nil")
					}
					if !clipSameRects(clipRectsOf(tc.start), clipRectsOf(tc.start)) || !clipDeviceIdle(dev) {
						t.Fatal("record reached drawing device")
					}
				}
			}
		})
	}
}

func clipNeedExactDiagnostics(t *testing.T, ds []Diagnostic, typ uint32, want int) {
	t.Helper()
	if len(ds) != want {
		t.Fatalf("diagnostics=%+v, want %d", ds, want)
	}
	if want == 1 && (ds[0].Offset != 0 || ds[0].RecordIndex != 0 || ds[0].RecordType != typ || ds[0].Message == "") {
		t.Fatalf("diagnostic=%+v", ds[0])
	}
}

func clipOffsetRec(dx, dy int32) []byte {
	return clipRecordExact(EMR_OFFSETCLIPRGN, bCat(bI32(dx), bI32(dy)))
}

func clipSetMetargnRec() []byte {
	return rawClipRec(EMR_SETMETARGN, 8, nil)
}

func clipSelectPathRec(mode uint32) []byte {
	return clipRecordExact(EMR_SELECTCLIPPATH, bU32(mode))
}

func clipNeedFailure(t *testing.T, e *EMF, dev *recDevice, err error, strict bool, kind error, typ uint32) {
	t.Helper()
	if strict {
		clipNeedParse(t, err, kind, 0, 0, typ)
		clipNeedExactDiagnostics(t, e.Diagnostics(), typ, 0)
	} else if err != nil {
		t.Fatalf("lenient err=%v", err)
	} else {
		clipNeedExactDiagnostics(t, e.Diagnostics(), typ, 1)
	}
	if !clipDeviceIdle(dev) {
		t.Fatal("clipping record reached drawing device")
	}
}

func TestClipRecordsOffset(t *testing.T) {
	blank := clipCanonical(t, nil)
	emptySeed := clipCanonical(t, []RectL{})
	unitSeed := clipCanonical(t, []RectL{{1, 2, 15, 19}})
	seed := clipCanonical(t, []RectL{{-20, -10, -5, 4}, {10, -10, 35, 30}})
	for _, tc := range []struct {
		name   string
		start  *regionObj
		dx, dy int32
		want   []RectL
		nilOut bool
	}{
		{"nil stays nil", nil, 700, -900, nil, true},
		{"explicit empty shifts finite empty", emptySeed, 7, -9, []RectL{}, false},
		{"negative shift", seed, -10, 3, []RectL{{-30, -7, -15, 7}, {0, -7, 25, 33}}, false},
		{"zero produces independent snapshot", seed, 0, 0, []RectL{{-20, -10, -5, 4}, {10, -10, 35, 30}}, false},
		{"straddle int32 range", unitSeed, math.MaxInt32 - 15, math.MinInt32 + 1, []RectL{{math.MaxInt32 - 14, math.MinInt32 + 3, math.MaxInt32, math.MinInt32 + 20}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, strict := range []bool{true, false} {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: strict, UnsupportedPolicy: UnsupportedFail}, dev)
				e.dc.clip = tc.start
				e.dc.metaSet, e.dc.metaClip = true, seed
				before := clipRectsOf(tc.start)
				err := e.playRecord(EMR_OFFSETCLIPRGN, clipOffsetRec(tc.dx, tc.dy))
				if err != nil {
					t.Fatal(err)
				}
				if len(e.Diagnostics()) != 0 {
					t.Fatalf("diagnostics=%+v", e.Diagnostics())
				}
				if tc.nilOut {
					if e.dc.clip != nil {
						t.Fatalf("unbounded clip became %v", clipRectsOf(e.dc.clip))
					}
				} else {
					clipNeedRects(t, e.dc.clip, tc.want)
					if e.dc.clip == nil || e.dc.clip == tc.start {
						t.Fatal("finite clip did not get its own snapshot")
					}
				}
				if !clipSameRects(clipRectsOf(tc.start), before) {
					t.Fatal("offset modified source region")
				}
				clipNeedStateExact(t, e, e.dc.clip, seed, true)
				_ = strict
			}
		})
	}
	for _, strict := range []bool{true, false} {
		for _, tc := range []struct {
			name   string
			start  *regionObj
			dx, dy int32
			limit  int
		}{
			{"rect budget", seed, 0, 0, 1},
			{"left below int32", seed, math.MinInt32, 0, 0},
			{"right above int32", unitSeed, math.MaxInt32 - 14, 0, 0},
			{"top below int32", seed, 0, math.MinInt32, 0},
			{"bottom above int32", unitSeed, 0, math.MaxInt32 - 18, 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: strict, Limits: Limits{MaxRegionRects: tc.limit}}, dev)
				e.dc.clip = tc.start
				e.dc.metaSet, e.dc.metaClip = true, seed
				before := clipRectsOf(tc.start)
				err := e.playRecord(EMR_OFFSETCLIPRGN, clipOffsetRec(tc.dx, tc.dy))
				clipNeedFailure(t, e, dev, err, strict, ErrResourceLimit, EMR_OFFSETCLIPRGN)
				if e.dc.clip != tc.start || e.dc.metaClip != seed || !e.dc.metaSet || !clipSameRects(clipRectsOf(tc.start), before) {
					t.Fatal("failed offset mutated clipping state")
				}
			})
		}
		for _, tc := range []struct {
			name string
			rec  []byte
		}{
			{"short", rawClipRec(EMR_OFFSETCLIPRGN, 12, bCat(bI32(4)))},
			{"extra aligned", rawClipRec(EMR_OFFSETCLIPRGN, 20, bCat(bI32(4), bI32(5), bU32(0)))},
			{"unaligned extra", rawClipRec(EMR_OFFSETCLIPRGN, 13, bCat(bI32(4), bI32(5), []byte{1}))},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: strict}, dev)
				e.dc.clip = seed
				e.dc.metaSet, e.dc.metaClip = true, blank
				err := e.playRecord(EMR_OFFSETCLIPRGN, tc.rec)
				kind := ErrInvalidEMF
				if tc.name == "short" {
					kind = ErrTruncated
				}
				clipNeedFailure(t, e, dev, err, strict, kind, EMR_OFFSETCLIPRGN)
				clipNeedStateExact(t, e, seed, blank, true)
			})
		}
	}
}

func TestClipRecordsSetMetaRegion(t *testing.T) {
	band := clipCanonical(t, []RectL{{0, 0, 12, 9}})
	blank := clipCanonical(t, []RectL{})
	meta := clipCanonical(t, []RectL{{2, 1, 8, 7}})
	for _, strict := range []bool{true, false} {
		for _, initial := range []*regionObj{nil, blank, band} {
			for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: strict, UnsupportedPolicy: policy}, dev)
				e.dc.clip = initial
				if err := e.playRecord(EMR_SETMETARGN, clipSetMetargnRec()); err != nil {
					t.Fatal(err)
				}
				if !e.dc.metaSet || e.dc.metaClip != initial || e.dc.clip != nil || len(e.Diagnostics()) != 0 || !clipDeviceIdle(dev) {
					t.Fatalf("first SETMETARGN did not save initial clip: clip=%p meta=%p set=%v diags=%+v", e.dc.clip, e.dc.metaClip, e.dc.metaSet, e.Diagnostics())
				}
			}
		}
	}
	for _, strict := range []bool{true, false} {
		for _, tc := range []struct {
			name        string
			meta, clip  *regionObj
			wantMeta    *regionObj
			wantMetaNil bool
			limit       int
			resErr      bool
		}{
			{"both unbounded", nil, nil, nil, true, 0, false},
			{"unbounded meta adopts finite clip", nil, band, band, false, 0, false},
			{"unbounded meta adopts explicit empty", nil, blank, blank, false, 0, false},
			{"finite meta survives unbounded clip", band, nil, band, false, 0, false},
			{"explicit empty meta survives", blank, nil, blank, false, 0, false},
			{"intersection commits finite meta", band, meta, meta, false, 0, false},
			{"intersection erases all", band, blank, blank, false, 0, false},
			{"intersection resource fail", clipCanonical(t, []RectL{{0, 0, 3, 3}, {7, 0, 12, 3}}), RectLRegion(t, RectL{0, 0, 12, 3}), nil, false, 1, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: strict, Limits: Limits{MaxRegionRects: tc.limit}}, dev)
				e.dc.metaSet, e.dc.metaClip, e.dc.clip = true, tc.meta, tc.clip
				metaBefore, clipBefore := clipRectsOf(tc.meta), clipRectsOf(tc.clip)
				err := e.playRecord(EMR_SETMETARGN, clipSetMetargnRec())
				if tc.resErr {
					clipNeedFailure(t, e, dev, err, strict, ErrResourceLimit, EMR_SETMETARGN)
					clipNeedStateExact(t, e, tc.clip, tc.meta, true)
				} else {
					if err != nil {
						t.Fatal(err)
					}
					if len(e.Diagnostics()) != 0 || !clipDeviceIdle(dev) {
						t.Fatal("unexpected diagnostics or device call")
					}
					clipNeedStateExact(t, e, nil, tc.wantMeta, true)
					if tc.wantMeta == nil && !tc.wantMetaNil {
						t.Fatal("invalid expectation")
					}
				}
				if !clipSameRects(clipRectsOf(tc.meta), metaBefore) || !clipSameRects(clipRectsOf(tc.clip), clipBefore) {
					t.Fatal("SETMETARGN mutated input region")
				}
			})
		}
		for _, tc := range []struct {
			name string
			rec  []byte
			kind error
		}{
			{"nil", nil, ErrTruncated},
			{"prefix4", []byte{byte(EMR_SETMETARGN), 4, 0, 0}, ErrTruncated},
			{"unaligned9", rawClipRec(EMR_SETMETARGN, 9, []byte{1}), ErrInvalidEMF},
			{"extra12", rawClipRec(EMR_SETMETARGN, 12, bU32(0)), ErrInvalidEMF},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: strict}, dev)
				e.dc.clip, e.dc.metaSet, e.dc.metaClip = band, true, meta
				err := e.playRecord(EMR_SETMETARGN, tc.rec)
				clipNeedFailure(t, e, dev, err, strict, tc.kind, EMR_SETMETARGN)
				clipNeedStateExact(t, e, band, meta, true)
				if len(e.Diagnostics()) != 0 && strict {
					t.Fatalf("strict diagnostics=%+v", e.Diagnostics())
				}
			})
		}
	}
}

func RectLRegion(t *testing.T, r RectL) *regionObj {
	t.Helper()
	return clipCanonical(t, []RectL{r})
}

func TestClipRecordsSelectClipPathPolicy(t *testing.T) {
	band := clipCanonical(t, []RectL{{0, 0, 12, 9}})
	meta := clipCanonical(t, []RectL{{2, 1, 8, 7}})
	square := []pathPoint{
		{P: PointL{X: 0, Y: 0}, Move: true},
		{P: PointL{X: 8, Y: 0}},
		{P: PointL{X: 8, Y: 8}},
		{P: PointL{X: 0, Y: 8}},
		{Close: true},
	}
	inSquare := func(x, y int) bool { return x >= 0 && x < 8 && y >= 0 && y < 8 }
	inMeta := func(x, y int) bool { return x >= 2 && x < 8 && y >= 1 && y < 7 }
	for _, strict := range []bool{true, false} {
		for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
			for _, start := range []*regionObj{nil, clipCanonical(t, nil), band} {
				for _, mode := range []uint32{uint32(RgnAnd), uint32(RgnOr), uint32(RgnXor), uint32(RgnDiff), uint32(RgnCopy)} {
					dev := &recDevice{}
					e := playHarnessWithDevice(ParseOptions{Strict: strict, UnsupportedPolicy: policy}, dev)
					e.dc.clip, e.dc.metaSet, e.dc.metaClip = start, true, meta
					e.dc.path.pts = append([]pathPoint(nil), square...)
					e.dc.inPath = true
					pathBefore := append([]pathPoint(nil), e.dc.path.pts...)
					err := e.playRecord(EMR_SELECTCLIPPATH, clipSelectPathRec(mode))
					if err != nil {
						t.Fatalf("strict=%v policy=%d mode=%d err=%v", strict, policy, mode, err)
					}
					clipNeedExactDiagnostics(t, e.Diagnostics(), EMR_SELECTCLIPPATH, 0)
					if e.dc.clipExpr == nil || e.dc.clip != nil || e.dc.metaClip != nil || e.dc.metaSet {
						t.Fatalf("clip expression not committed exclusively: expr=%v clip=%v meta=%v/%v", e.dc.clipExpr != nil, e.dc.clip, e.dc.metaSet, e.dc.metaClip)
					}
					if !reflect.DeepEqual(e.dc.path.pts, pathBefore) || !e.dc.inPath || !clipDeviceIdle(dev) {
						t.Fatal("SELECTCLIPPATH mutated path state or drew")
					}
					raster := &RasterDevice{emf: e, img: image.NewRGBA(image.Rect(0, 0, 16, 16))}
					for y := 0; y < 16; y++ {
						for x := 0; x < 16; x++ {
							// start == nil 表示无界；空区域与 band 都是有限裁剪。
							cur := inMeta(x, y)
							if start != nil {
								cur = cur && len(start.rects) > 0 && x >= 0 && x < 12 && y >= 0 && y < 9
							}
							var want bool
							switch mode {
							case uint32(RgnAnd):
								want = cur && inSquare(x, y)
							case uint32(RgnOr):
								want = cur || inSquare(x, y)
							case uint32(RgnXor):
								want = cur != inSquare(x, y)
							case uint32(RgnDiff):
								want = cur && !inSquare(x, y)
							case uint32(RgnCopy):
								want = inSquare(x, y)
							}
							if got := raster.inClip(x, y); got != want {
								t.Fatalf("strict=%v policy=%d mode=%d start=%v inClip(%d,%d)=%v, want %v", strict, policy, mode, start != nil, x, y, got, want)
							}
						}
					}
				}
			}
		}
	}
	// Against the unbounded default clip only AND/COPY are representable;
	// OR/XOR/DIFF follow UnsupportedPolicy and never change state.
	for _, strict := range []bool{true, false} {
		for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
			for _, mode := range []uint32{uint32(RgnAnd), uint32(RgnOr), uint32(RgnXor), uint32(RgnDiff), uint32(RgnCopy)} {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: strict, UnsupportedPolicy: policy}, dev)
				e.dc.path.pts = append([]pathPoint(nil), square...)
				e.dc.inPath = true
				pathBefore := append([]pathPoint(nil), e.dc.path.pts...)
				err := e.playRecord(EMR_SELECTCLIPPATH, clipSelectPathRec(mode))
				if mode == uint32(RgnOr) || mode == uint32(RgnXor) || mode == uint32(RgnDiff) {
					if policy == UnsupportedFail {
						var ue *UnsupportedError
						if !errors.As(err, &ue) || !errors.Is(err, ErrUnsupported) || ue.Feature != RecordName(EMR_SELECTCLIPPATH) || ue.RecordType != EMR_SELECTCLIPPATH || ue.RecordIndex != 0 || ue.Offset != 0 {
							t.Fatalf("policy=fail mode=%d err=%#v", mode, err)
						}
					} else if err != nil {
						t.Fatal(err)
					}
					wantDiag := 0
					if policy == UnsupportedWarn {
						wantDiag = 1
					}
					clipNeedExactDiagnostics(t, e.Diagnostics(), EMR_SELECTCLIPPATH, wantDiag)
					if e.dc.clipExpr != nil || e.dc.clip != nil || e.dc.metaSet || e.dc.metaClip != nil {
						t.Fatalf("rejected mode=%d changed clip state", mode)
					}
				} else {
					if err != nil {
						t.Fatalf("mode=%d err=%v", mode, err)
					}
					clipNeedExactDiagnostics(t, e.Diagnostics(), EMR_SELECTCLIPPATH, 0)
					if e.dc.clipExpr == nil || e.dc.clipExpr.op != gdiClipPath {
						t.Fatalf("mode=%d did not install a path clip: %+v", mode, e.dc.clipExpr)
					}
					raster := &RasterDevice{emf: e, img: image.NewRGBA(image.Rect(0, 0, 16, 16))}
					for y := 0; y < 16; y++ {
						for x := 0; x < 16; x++ {
							if got, want := raster.inClip(x, y), inSquare(x, y); got != want {
								t.Fatalf("mode=%d inClip(%d,%d)=%v, want %v", mode, x, y, got, want)
							}
						}
					}
				}
				if !reflect.DeepEqual(e.dc.path.pts, pathBefore) || !e.dc.inPath || !clipDeviceIdle(dev) {
					t.Fatal("SELECTCLIPPATH mutated path state or drew")
				}
			}
		}
	}
	for _, typ := range []uint32{EMR_SELECTCLIPPATH} {
		for _, strict := range []bool{true, false} {
			for _, tc := range []struct {
				name string
				rec  []byte
				kind error
			}{
				{"nil", nil, ErrTruncated},
				{"header only", rawClipRec(typ, 8, nil), ErrTruncated},
				{"prefix11", rawClipRec(typ, 8, []byte{1, 0, 0}), ErrTruncated},
				{"short size8", clipRecordExact(typ, nil)[:8], ErrTruncated},
				{"extra16", clipRecordExact(typ, bCat(bU32(1), bU32(0))), ErrInvalidEMF},
			} {
				t.Run(tc.name, func(t *testing.T) {
					dev := &recDevice{}
					e := playHarnessWithDevice(ParseOptions{Strict: strict, UnsupportedPolicy: UnsupportedFail}, dev)
					e.dc.clip, e.dc.metaSet, e.dc.metaClip = band, true, meta
					before := e.dc.clone()
					err := e.playRecord(typ, tc.rec)
					clipNeedFailure(t, e, dev, err, strict, tc.kind, typ)
					if !reflect.DeepEqual(e.dc, before) {
						t.Fatal("malformed SELECTCLIPPATH mutated DC")
					}
				})
			}
			for _, mode := range []uint32{0, 6, math.MaxUint32} {
				t.Run("badmode", func(t *testing.T) {
					dev := &recDevice{}
					e := playHarnessWithDevice(ParseOptions{Strict: strict, UnsupportedPolicy: UnsupportedFail}, dev)
					e.dc.clip, e.dc.metaSet, e.dc.metaClip = band, true, meta
					before := e.dc.clone()
					err := e.playRecord(typ, clipSelectPathRec(mode))
					clipNeedFailure(t, e, dev, err, strict, ErrInvalidEMF, typ)
					if !reflect.DeepEqual(e.dc, before) {
						t.Fatal("invalid mode mutated DC")
					}
				})
			}
			rec := clipSelectPathRec(uint32(RgnCopy))
			rec[4] = 16
			t.Run("header mismatch", func(t *testing.T) {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: strict}, dev)
				e.dc.clip = band
				before := e.dc.clone()
				err := e.playRecord(EMR_SELECTCLIPPATH, rec)
				clipNeedFailure(t, e, dev, err, strict, ErrInvalidEMF, EMR_SELECTCLIPPATH)
				if !reflect.DeepEqual(e.dc, before) {
					t.Fatal("bad header mutated DC")
				}
			})
		}
	}
}

func clipRestoreRec(n int32) []byte {
	return clipRecordExact(EMR_RESTOREDC, bI32(n))
}

func TestClipRecordsSaveRestoreAtomicity(t *testing.T) {
	band := clipCanonical(t, []RectL{{0, 0, 12, 9}})
	meta := clipCanonical(t, []RectL{{2, 1, 8, 7}})
	oldPath := []pathPoint{{P: PointL{X: 1, Y: 2}, Move: true}, {P: PointL{X: 4, Y: 2}}}
	brush := &brushObj{brush: LogBrush{Style: BS_SOLID, Color: ColorRef{Red: 11, Green: 22, Blue: 33}}}
	for _, strict := range []bool{true, false} {
		dev := &recDevice{}
		e := playHarnessWithDevice(ParseOptions{Strict: strict, UnsupportedPolicy: UnsupportedFail}, dev)
		e.dc.clip, e.dc.metaSet, e.dc.metaClip = band, true, meta
		e.dc.world = XForm{M11: 2, M22: 3, Dx: 4, Dy: -5}
		e.dc.hasWorld = true
		e.dc.windowExt, e.dc.viewExt = SizeL{CX: 3, CY: 4}, SizeL{CX: 5, CY: 6}
		e.dc.textDx = []int32{-1, 0, 2}
		e.dc.path.pts = append([]pathPoint(nil), oldPath...)
		e.dc.inPath = true
		if err := e.dc.createObject(17, brush, 0); err != nil {
			t.Fatal(err)
		}
		if !e.dc.selectObject(17) {
			t.Fatal("select seed brush")
		}
		if err := e.playRecord(EMR_SAVEDC, clipRecordExact(EMR_SAVEDC, nil)); err != nil || len(e.dc.stack) != 1 {
			t.Fatalf("first SAVEDC err=%v depth=%d", err, len(e.dc.stack))
		}
		if err := e.playRecord(EMR_INTERSECTCLIPRECT, clipRectRec(EMR_INTERSECTCLIPRECT, RectL{1, 1, 4, 4})); err != nil {
			t.Fatal(err)
		}
		// metaSet is already seeded above. First reset the clip to unbounded:
		// the active finite meta would otherwise intersect with the clip.
		if err := e.playRecord(EMR_EXTSELECTCLIPRGN, clipExtSelect(nil, uint32(RgnCopy), 0, 0)); err != nil {
			t.Fatal(err)
		}
		savedPen := e.dc.pen
		e.dc.windowExt.CX = 7
		if err := e.playRecord(EMR_SAVEDC, clipRecordExact(EMR_SAVEDC, nil)); err != nil || len(e.dc.stack) != 2 {
			t.Fatalf("second SAVEDC err=%v depth=%d", err, len(e.dc.stack))
		}
		if e.dc.stack[1].clip != nil {
			t.Fatalf("second saved clip is %v, want unbounded", clipRectsOf(e.dc.stack[1].clip))
		}
		e.dc.world.M11, e.dc.hasWorld = 99, false
		e.dc.windowExt.CX = 8
		e.dc.textDx[2] = 77
		e.dc.path.pts[1].P.X = 88
		if !e.dc.selectObject(0x80000000) {
			t.Fatal("select stock white")
		}
		if !e.dc.deleteObject(17) {
			t.Fatal("delete deselected seed brush")
		}
		if err := e.dc.createObject(33, &brushObj{}, 0); err != nil {
			t.Fatal(err)
		}
		// 删除选中对象的默认恢复由专门测试覆盖；这里删除已取消选择的
		// seed brush，仅改变实时 map，保留快照中的对象图作为对照。
		if err := e.playRecord(EMR_OFFSETCLIPRGN, clipOffsetRec(30, 0)); err != nil {
			t.Fatal(err)
		}
		// Extend without overwriting the saved backing array; path cloning must
		// protect the older snapshot from this new allocation and from mutations.
		e.dc.path.pts = append(e.dc.path.pts[:1], pathPoint{P: PointL{X: 9, Y: 9}})
		e.dc.path.pts[0].P = PointL{X: 999, Y: 999}
		e.dc.textDx[2] = 888
		if err := e.playRecord(EMR_RESTOREDC, clipRestoreRec(-1)); err != nil {
			t.Fatal(err)
		}
		clipNeedStateExact(t, e, nil, meta, true)
		if len(e.dc.stack) != 1 || e.dc.world != (XForm{M11: 2, M22: 3, Dx: 4, Dy: -5}) || !e.dc.hasWorld {
			t.Fatalf("first restore world=%+v stack=%d", e.dc.world, len(e.dc.stack))
		}
		if e.dc.windowExt.CX != 7 || !e.dc.inPath || len(e.dc.path.pts) != 2 || e.dc.path.pts[0].P != (PointL{X: 1, Y: 2}) || e.dc.path.pts[1].P != (PointL{X: 4, Y: 2}) || e.dc.textDx[2] != 2 {
			t.Fatalf("second snapshot not restored or shared with later mutation: window=%+v path=%+v dx=%v", e.dc.windowExt, e.dc.path.pts, e.dc.textDx)
		}
		restoredBrush, ok := e.dc.objects[17].(*brushObj)
		if !ok || e.dc.brush != restoredBrush || restoredBrush == brush || !reflect.DeepEqual(restoredBrush, brush) {
			t.Fatal("second snapshot brush is not an independent copy linked to the restored table")
		}
		if e.dc.pen == nil || e.dc.pen == savedPen || !reflect.DeepEqual(e.dc.pen, savedPen) {
			t.Fatal("second snapshot did not independently restore the default selected pen")
		}
		// Restoring discards later handle-table changes, including newly
		// created objects, rather than reverting object mutation by handle.
		if _, ok := e.dc.objects[33]; ok || e.dc.nextHandle != 17 {
			t.Fatalf("second snapshot kept post-save handles: next=%d objects=%d", e.dc.nextHandle, len(e.dc.objects))
		}
		if _, ok := e.dc.objects[17]; !ok {
			t.Fatal("second snapshot lost its saved table entry")
		}
		if err := e.playRecord(EMR_RESTOREDC, clipRestoreRec(-1)); err != nil {
			t.Fatal(err)
		}
		clipNeedStateExact(t, e, band, meta, true)
		if e.dc.clip == band || e.dc.metaClip == meta {
			t.Fatal("saved snapshot shares its region pointer instead of a deep clone")
		}
		if len(e.dc.stack) != 0 || e.dc.world != (XForm{M11: 2, M22: 3, Dx: 4, Dy: -5}) || !e.dc.hasWorld || e.dc.windowExt.CX != 3 || e.dc.viewExt.CX != 5 {
			t.Fatalf("first snapshot transform/world not restored: %+v / %+v / %+v / %d", e.dc.world, e.dc.windowExt, e.dc.viewExt, len(e.dc.stack))
		}
		if e.dc.brush == nil || e.dc.brush == brush || e.dc.nextHandle != 17 || len(e.dc.objects) != 1 || e.dc.path.pts[1].P != (PointL{X: 4, Y: 2}) || e.dc.textDx[2] != 2 {
			t.Fatalf("first snapshot drawing state not restored: brush=%p next=%d objects=%d path=%+v dx=%v", e.dc.brush, e.dc.nextHandle, len(e.dc.objects), e.dc.path.pts, e.dc.textDx)
		}
		if e.dc.pen == nil || e.dc.pen == savedPen || !reflect.DeepEqual(e.dc.pen, savedPen) {
			t.Fatal("first snapshot did not independently restore the default pen")
		}
		if _, ok := e.dc.objects[17]; !ok {
			t.Fatal("restored snapshot lost its objects map entry")
		}
		if e.dc.brush != e.dc.objects[17] {
			t.Fatal("restored selected object is not linked to the restored map")
		}
		firstBrush := e.dc.objects[17].(*brushObj)
		if firstBrush == restoredBrush || !reflect.DeepEqual(firstBrush, brush) {
			t.Fatal("restored brush was not cloned from its own snapshot")
		}
		// Mutating a restored slice/map must not leak into the remaining stack.
		e.dc.path.pts[1].P.X = 1234
		e.dc.textDx[2] = 1234
		e.dc.objects[99] = &brushObj{}
		if len(e.dc.stack) != 0 || !clipDeviceIdle(dev) || len(e.Diagnostics()) != 0 {
			t.Fatal("successful save/restore produced diagnostics or drew")
		}
	}
}

func TestClipRecordsSaveRestoreValidation(t *testing.T) {
	band := clipCanonical(t, []RectL{{0, 0, 12, 9}})
	for _, strict := range []bool{true, false} {
		for _, tc := range []struct {
			name string
			typ  uint32
			rec  []byte
			kind error
		}{
			{"SAVEDC nil", EMR_SAVEDC, nil, ErrInvalidEMF},
			{"SAVEDC header4", EMR_SAVEDC, []byte{108, 0, 0, 0}, ErrInvalidEMF},
			{"SAVEDC extra9", EMR_SAVEDC, rawClipRec(EMR_SAVEDC, 9, []byte{0}), ErrInvalidEMF},
			{"SAVEDC extra12", EMR_SAVEDC, clipRecordExact(EMR_SAVEDC, bU32(0)), ErrInvalidEMF},
			{"RESTOREDC nil", EMR_RESTOREDC, nil, ErrTruncated},
			{"RESTOREDC header8", EMR_RESTOREDC, rawClipRec(EMR_RESTOREDC, 8, nil), ErrTruncated},
			{"RESTOREDC prefix11", EMR_RESTOREDC, rawClipRec(EMR_RESTOREDC, 8, []byte{255, 255, 255}), ErrTruncated},
			{"RESTOREDC extra13", EMR_RESTOREDC, rawClipRec(EMR_RESTOREDC, 13, bCat(bI32(-1), []byte{0})), ErrInvalidEMF},
			{"RESTOREDC extra16", EMR_RESTOREDC, clipRecordExact(EMR_RESTOREDC, bCat(bI32(-1), bU32(0))), ErrInvalidEMF},
			{"RESTOREDC zero selector", EMR_RESTOREDC, clipRestoreRec(0), ErrInvalidEMF},
			{"RESTOREDC positive selector", EMR_RESTOREDC, clipRestoreRec(1), ErrInvalidEMF},
			{"RESTOREDC max selector", EMR_RESTOREDC, clipRestoreRec(math.MaxInt32), ErrInvalidEMF},
			{"RESTOREDC min selector", EMR_RESTOREDC, clipRestoreRec(math.MinInt32), ErrInvalidEMF},
			{"RESTOREDC empty stack", EMR_RESTOREDC, clipRestoreRec(-1), ErrInvalidEMF},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: strict, UnsupportedPolicy: UnsupportedFail}, dev)
				e.dc.clip = band
				e.dc.nextHandle = 13
				e.dc.path.pts = []pathPoint{{P: PointL{X: 3, Y: 4}, Move: true}}
				before := e.dc.clone()
				err := e.playRecord(tc.typ, tc.rec)
				clipNeedFailure(t, e, dev, err, strict, tc.kind, tc.typ)
				if len(e.dc.stack) != 0 || e.dc.clip != band || e.dc.nextHandle != 13 || e.dc.current != before.current || !reflect.DeepEqual(e.dc.path.pts, before.path.pts) || !reflect.DeepEqual(e.dc.objects, before.objects) {
					t.Fatal("failed SAVE/RESTORE mutated DC or stack")
				}
			})
		}
		for _, n := range []int32{-1, -2, -3, math.MinInt32} {
			dev := &recDevice{}
			e := playHarnessWithDevice(ParseOptions{Strict: strict}, dev)
			e.dc.clip = band
			if err := e.playRecord(EMR_SAVEDC, clipRecordExact(EMR_SAVEDC, nil)); err != nil {
				t.Fatal(err)
			}
			err := e.playRecord(EMR_RESTOREDC, clipRestoreRec(n))
			if n == -1 {
				if err != nil || len(e.dc.stack) != 0 {
					t.Fatalf("restore -1: %v depth=%d", err, len(e.dc.stack))
				}
				continue
			}
			clipNeedFailure(t, e, dev, err, strict, ErrInvalidEMF, EMR_RESTOREDC)
			if len(e.dc.stack) != 1 || e.dc.clip != band {
				t.Fatal("out-of-range RESTOREDC changed stack or DC")
			}
		}
	}
}

func TestClipRecordsFullStream(t *testing.T) {
	band := RectL{0, 0, 12, 9}
	wire := encodeTestRegion([]RectL{band})
	offset := clipOffsetRec(10, 20)
	setMeta := clipSetMetargnRec()
	records := [][]byte{
		clipExtSelect(wire, uint32(RgnCopy), uint32(len(wire)), 0),
		clipRectRec(EMR_INTERSECTCLIPRECT, RectL{2, 2, 10, 8}),
		offset,
		clipRectRec(EMR_EXCLUDECLIPRECT, RectL{5, 3, 8, 6}),
		setMeta,
		clipSelectPathRec(uint32(RgnCopy)),
		clipExtSelect(wire, uint32(RgnCopy), uint32(len(wire)), 0),
		clipRecordExact(EMR_SAVEDC, nil),
		clipOffsetRec(1, 2),
		clipRestoreRec(-1),
	}
	data := buildEMF(records...)
	dev := &recDevice{}
	opts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedWarn, Limits: Limits{MaxRegionRects: 16}}
	e, err := ParseWithOptions(data, dev, opts)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("play: %v", err)
	}
	// The first SETMETARGN saves the current offset/hole region as metaregion.
	clipNeedRects(t, e.dc.clip, []RectL{band})
	clipNeedRects(t, e.dc.metaClip, []RectL{{12, 22, 20, 28}})
	if !e.dc.metaSet || dev.beginCalls != 1 || dev.endCalls != 1 || !clipDeviceIdle(dev) {
		t.Fatalf("play lifecycle or device calls wrong: begin=%d end=%d", dev.beginCalls, dev.endCalls)
	}
	ds := e.Diagnostics()
	// The stream contains no path records, so SELECTCLIPPATH sees an empty
	// path and is a silent no-op; the later EXTSELECTCLIPRGN RGN_COPY sets
	// the final clip to the region.
	if len(ds) != 0 {
		t.Fatalf("unexpected stream diagnostics: %+v", ds)
	}
	// Replay must reset DC state and stay deterministic.
	before := append([]RectL(nil), clipRectsOf(e.dc.clip)...)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	// Play resets state; an empty-path SELECTCLIPPATH keeps producing no diagnostics.
	if !clipSameRects(clipRectsOf(e.dc.clip), before) || len(e.Diagnostics()) != 0 {
		t.Fatalf("second play final clip=%v diagnostics=%+v", clipRectsOf(e.dc.clip), e.Diagnostics())
	}

	// A semantic selector error is reported at the exact stream position.
	bad := append(append([][]byte(nil), records...), clipRestoreRec(-1))
	data = buildEMF(bad...)
	e, err = ParseWithOptions(data, &recDevice{}, opts)
	if err != nil {
		t.Fatal(err)
	}
	err = e.Play()
	lastOff := int64(88)
	for _, rec := range bad {
		lastOff += int64(len(rec))
	}
	lastOff -= int64(len(bad[len(bad)-1]))
	clipNeedParse(t, err, ErrInvalidEMF, len(bad)+1, lastOff, EMR_RESTOREDC)
}
