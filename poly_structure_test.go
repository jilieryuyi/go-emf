package emf

import (
	"encoding/binary"
	"testing"
)

// polyTSimpleRaw lays out a simple POLY* record with the declared Count
// independent of the physically available points and trailing bytes.
func polyTSimpleRaw(short bool, declared uint32, available, extra int) []byte {
	ptSize := 8
	if short {
		ptSize = 4
	}
	rec := make([]byte, 28+available*ptSize+extra)
	binary.LittleEndian.PutUint32(rec[24:28], declared)
	return rec
}

// polyTPolyRaw lays out a POLYPOLY* record. counts holds the physically present
// point-count entries; declaredGroups and declaredPts are independent fields.
func polyTPolyRaw(short bool, counts []uint32, declaredGroups, declaredPts uint32, availablePts, extra int) []byte {
	ptSize := 8
	if short {
		ptSize = 4
	}
	rec := make([]byte, 32+len(counts)*4+availablePts*ptSize+extra)
	binary.LittleEndian.PutUint32(rec[24:28], declaredGroups)
	binary.LittleEndian.PutUint32(rec[28:32], declaredPts)
	for i, c := range counts {
		binary.LittleEndian.PutUint32(rec[32+i*4:], c)
	}
	return rec
}

func polyTWant(t *testing.T, typ uint32, rec []byte, limits Limits, wantKind error, wantMsg string) {
	t.Helper()
	kind, msg := polyRecordError(typ, rec, limits)
	if msg != wantMsg || kind != wantKind {
		t.Fatalf("polyRecordError(%s, len=%d): got (%v, %q), want (%v, %q)",
			RecordName(typ), len(rec), kind, msg, wantKind, wantMsg)
	}
}

func TestPolyRecordErrorUnknownAndShort(t *testing.T) {
	for _, typ := range []uint32{0, 1, 9, 84, 92, 0xffffffff} {
		polyTWant(t, typ, nil, Limits{}, nil, "")
		polyTWant(t, typ, make([]byte, 200), Limits{MaxPoints: 1}, nil, "")
	}
	shortTypes := map[uint32]int{
		EMR_POLYBEZIER: 28, EMR_POLYGON: 28, EMR_POLYLINE: 28,
		EMR_POLYBEZIERTO: 28, EMR_POLYLINETO: 28,
		EMR_POLYBEZIER16: 28, EMR_POLYGON16: 28, EMR_POLYLINE16: 28,
		EMR_POLYBEZIERTO16: 28, EMR_POLYLINETO16: 28,
		EMR_POLYPOLYLINE: 32, EMR_POLYPOLYGON: 32,
		EMR_POLYPOLYLINE16: 32, EMR_POLYPOLYGON16: 32,
	}
	if len(shortTypes) != 14 {
		t.Fatalf("short-types table covers %d types, want 14", len(shortTypes))
	}
	for typ, fixed := range shortTypes {
		for _, n := range []int{0, 1, fixed - 4, fixed - 1} {
			rec := make([]byte, n)
			// Even with resource limits and all-ones fields the fixed-size
			// check comes first and performs no reads past the slice.
			for i := range rec {
				rec[i] = 0xff
			}
			polyTWant(t, typ, rec, Limits{MaxPoints: 1}, ErrInvalidEMF, "record smaller than minimum size")
		}
	}
}

func TestPolySimpleRecordErrorFamilies(t *testing.T) {
	const bezierMsg = " Count must be 1 + 3*n for one or more Bezier curves"
	const bezierToMsg = " requires at least one three-point Bezier curve"
	const bezierTo16Msg = " Count must be 3*n for one or more Bezier curves"
	const polygonMsg = " requires at least two vertices"
	const polylineMsg = " requires at least two points for line segments"
	const lineToMsg = " requires at least one point for a line"
	cases := []struct {
		name       string
		typ        uint32
		short      bool
		invalid    []uint32
		invalidMsg string
		valid      []uint32
		minValid   uint32
	}{
		{"polybezier32", EMR_POLYBEZIER, false, []uint32{0, 1, 2, 3, 5, 6, 8, 9}, bezierMsg, []uint32{4, 7, 10, 13}, 4},
		{"polybezier16", EMR_POLYBEZIER16, true, []uint32{0, 1, 2, 3, 5, 6, 8, 9}, bezierMsg, []uint32{4, 7, 10, 13}, 4},
		{"polybezierto32", EMR_POLYBEZIERTO, false, []uint32{0, 1, 2}, bezierToMsg, []uint32{3, 4, 5, 6, 7, 8, 9}, 3},
		{"polybezierto16", EMR_POLYBEZIERTO16, true, []uint32{0, 1, 2, 4, 5, 7, 8, 10}, bezierTo16Msg, []uint32{3, 6, 9, 12}, 3},
		{"polygon32", EMR_POLYGON, false, []uint32{0, 1}, polygonMsg, []uint32{2, 3, 5}, 2},
		{"polygon16", EMR_POLYGON16, true, []uint32{0, 1}, polygonMsg, []uint32{2, 3, 5}, 2},
		{"polyline32", EMR_POLYLINE, false, []uint32{0, 1}, polylineMsg, []uint32{2, 3, 5}, 2},
		{"polyline16", EMR_POLYLINE16, true, []uint32{0, 1}, polylineMsg, []uint32{2, 3, 5}, 2},
		{"polylineto32", EMR_POLYLINETO, false, []uint32{0}, lineToMsg, []uint32{1, 2, 5}, 1},
		{"polylineto16", EMR_POLYLINETO16, true, []uint32{0}, lineToMsg, []uint32{1, 2, 5}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name := RecordName(tc.typ)
			for _, n := range tc.invalid {
				// No points are physically present: the count rule is reported
				// before any truncation check.
				rec := polyTSimpleRaw(tc.short, n, 0, 0)
				polyTWant(t, tc.typ, rec, Limits{}, ErrInvalidEMF, name+tc.invalidMsg)
				// Invalid structure still loses to an exceeded positive limit;
				// MaxPoints=0 would normalize to the default instead.
				if n > tc.minValid {
					polyTWant(t, tc.typ, rec, Limits{MaxPoints: int(n) - 1}, ErrResourceLimit, name+" point count exceeds MaxPoints")
				}
				// Below the structural minimum the limit is only reachable with
				// a positive value, which cannot undercut those counts.
				if tc.minValid > 1 && n > 0 && n < tc.minValid {
					polyTWant(t, tc.typ, rec, Limits{MaxPoints: int(tc.minValid) - 1}, ErrInvalidEMF, name+tc.invalidMsg)
				}
			}
			for _, n := range tc.valid {
				rec := polyTSimpleRaw(tc.short, n, int(n), 0)
				polyTWant(t, tc.typ, rec, Limits{}, nil, "")
				// Trailing alignment bytes are not part of the declared array.
				polyTWant(t, tc.typ, polyTSimpleRaw(tc.short, n, int(n), 3), Limits{}, nil, "")
				// Exact MaxPoints equality is allowed; negative/zero limits
				// normalize to the default and also accept this record.
				polyTWant(t, tc.typ, rec, Limits{MaxPoints: int(n)}, nil, "")
				polyTWant(t, tc.typ, rec, Limits{MaxPoints: -1}, nil, "")
				polyTWant(t, tc.typ, rec, Limits{MaxPoints: 0}, nil, "")
				// A structurally valid count with fewer bytes than declared is
				// a truncation, never a reason to allocate the missing points.
				polyTWant(t, tc.typ, polyTSimpleRaw(tc.short, n, int(n)-1, 0), Limits{}, ErrTruncated, name+" point array truncated")
				// One point below the limit is rejected for the declared count,
				// except for the single-point minimum where zero normalizes.
				if n > 1 {
					polyTWant(t, tc.typ, rec, Limits{MaxPoints: int(n) - 1}, ErrResourceLimit, name+" point count exceeds MaxPoints")
				}
			}
			// The declaration is one below the structural minimum: no positive
			// resource limit can be smaller, so the count rule is reported.
			// A count just above the limit is reported as a resource error first;
			// at the limit (or for a smaller count) the structural rule is seen.
			if tc.minValid > 2 {
				polyTWant(t, tc.typ, polyTSimpleRaw(tc.short, tc.minValid-1, 0, 0), Limits{MaxPoints: 1}, ErrResourceLimit, name+" point count exceeds MaxPoints")
			}
			polyTWant(t, tc.typ, polyTSimpleRaw(tc.short, tc.minValid-1, 0, 0), Limits{MaxPoints: int(tc.minValid)}, ErrInvalidEMF, name+tc.invalidMsg)
			// A positive limit below a larger Count is reported first, before
			// either the count rule or the missing point bytes.
			below := int(tc.minValid) - 1
			if below < 1 {
				below = 1
			}
			rec := polyTSimpleRaw(tc.short, tc.minValid+3, 0, 0)
			polyTWant(t, tc.typ, rec, Limits{MaxPoints: below}, ErrResourceLimit, name+" point count exceeds MaxPoints")
			polyTWant(t, tc.typ, rec, Limits{MaxPoints: int(tc.minValid)}, ErrResourceLimit, name+" point count exceeds MaxPoints")
			// Huge declarations are rejected from the Count field alone.
			huge := polyTSimpleRaw(tc.short, ^uint32(0), 0, 0)
			polyTWant(t, tc.typ, huge, Limits{}, ErrResourceLimit, name+" point count exceeds MaxPoints")
			polyTWant(t, tc.typ, huge, Limits{MaxPoints: -1}, ErrResourceLimit, name+" point count exceeds MaxPoints")
		})
	}
}

func TestPolyPolyRecordErrorFamilies(t *testing.T) {
	cases := []struct {
		name  string
		typ   uint32
		short bool
	}{
		{"polypolyline32", EMR_POLYPOLYLINE, false},
		{"polypolygon32", EMR_POLYPOLYGON, false},
		{"polypolyline16", EMR_POLYPOLYLINE16, true},
		{"polypolygon16", EMR_POLYPOLYGON16, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name := RecordName(tc.typ)
			valid := []struct {
				label string
				rec   []byte
				lim   Limits
			}{
				{"empty", polyTPolyRaw(tc.short, nil, 0, 0, 0, 0), Limits{}},
				{"one minimum group", polyTPolyRaw(tc.short, []uint32{2}, 1, 2, 2, 0), Limits{}},
				{"multiple groups", polyTPolyRaw(tc.short, []uint32{3, 2, 4}, 3, 9, 9, 0), Limits{}},
				{"fewer points than Count", polyTPolyRaw(tc.short, []uint32{3}, 1, 4, 4, 0), Limits{}},
				{"alignment bytes", polyTPolyRaw(tc.short, []uint32{3}, 1, 3, 3, 8), Limits{}},
				{"no groups with points", polyTPolyRaw(tc.short, nil, 0, 3, 3, 0), Limits{}},
				{"point limit equality", polyTPolyRaw(tc.short, []uint32{2, 3}, 2, 5, 5, 0), Limits{MaxPoints: 5}},
				{"negative limits normalize", polyTPolyRaw(tc.short, []uint32{3}, 1, 3, 3, 0), Limits{MaxPoints: -1}},
			}
			for _, v := range valid {
				if kind, msg := polyRecordError(tc.typ, v.rec, v.lim); msg != "" || kind != nil {
					t.Fatalf("%s: got (%v, %q), want valid", v.label, kind, msg)
				}
			}

			// Array truncation is checked on the physically present entries.
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{3}, 2, 0, 0, 0), Limits{}, ErrTruncated, name+" point-count array truncated")
			// Raw bytes following the physically listed entries still count as
			// available count-array bytes: here the zero bytes of the first
			// point satisfy the second count slot (value 0), so the point array
			// is reported truncated instead of the count array.
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{3}, 2, 3, 2, 0), Limits{}, ErrTruncated, name+" point array truncated")
			// More complete counts exposing a short point array.
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{3, 2}, 2, 5, 3, 0), Limits{}, ErrTruncated, name+" point array truncated")
			// Complete counts, short points.
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{3}, 1, 3, 2, 0), Limits{}, ErrTruncated, name+" point array truncated")
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{2}, 1, 5, 2, 0), Limits{}, ErrTruncated, name+" point array truncated")
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{2}, 1, 2, 0, 0), Limits{}, ErrTruncated, name+" point array truncated")
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, nil, 0, 2, 1, 0), Limits{}, ErrTruncated, name+" point array truncated")

			// Semantic count checks run only after both arrays are complete.
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{0}, 1, 0, 0, 0), Limits{}, ErrInvalidEMF, name+" group point count is less than 2")
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{1}, 1, 1, 1, 0), Limits{}, ErrInvalidEMF, name+" group point count is less than 2")
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{3, 1}, 2, 4, 4, 0), Limits{}, ErrInvalidEMF, name+" group point count is less than 2")
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{3, 2}, 2, 4, 4, 0), Limits{}, ErrInvalidEMF, name+" group point counts exceed Count")
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{3, 4}, 2, 6, 6, 0), Limits{}, ErrInvalidEMF, name+" group point counts exceed Count")
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{0xffffffff}, 1, 0, 0, 0), Limits{}, ErrInvalidEMF, name+" group point counts exceed Count")
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{3, 0xffffffff}, 2, 4, 4, 0), Limits{}, ErrInvalidEMF, name+" group point counts exceed Count")
			// Semantic errors do not preempt truncated arrays.
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{1}, 1, 3, 2, 0), Limits{}, ErrTruncated, name+" point array truncated")
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{0}, 1, 2, 1, 0), Limits{}, ErrTruncated, name+" point array truncated")
			// Extra trailing bytes after the arrays are not an error.
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{3}, 1, 3, 3, 4), Limits{}, nil, "")
			polyTWant(t, tc.typ, polyTPolyRaw(tc.short, []uint32{3}, 1, 3, 3, 4), Limits{MaxPoints: 3}, nil, "")

			// Group limit first, then point limit; both precede physical checks.
			rec := polyTPolyRaw(tc.short, nil, 3, 3, 0, 0)
			polyTWant(t, tc.typ, rec, Limits{MaxPoints: 2}, ErrResourceLimit, name+" group count exceeds MaxPoints")
			rec = polyTPolyRaw(tc.short, []uint32{2, 1, 1}, 3, 3, 4, 0)
			polyTWant(t, tc.typ, rec, Limits{MaxPoints: 2}, ErrResourceLimit, name+" group count exceeds MaxPoints")
			rec = polyTPolyRaw(tc.short, []uint32{2, 2}, 2, 3, 0, 0)
			polyTWant(t, tc.typ, rec, Limits{MaxPoints: 2}, ErrResourceLimit, name+" point count exceeds MaxPoints")
			// The point limit is still tested when the count array is truncated.
			rec = polyTPolyRaw(tc.short, []uint32{2}, 2, 3, 1, 0)
			polyTWant(t, tc.typ, rec, Limits{MaxPoints: 2}, ErrResourceLimit, name+" point count exceeds MaxPoints")
			huge := polyTPolyRaw(tc.short, nil, ^uint32(0), ^uint32(0), 0, 0)
			polyTWant(t, tc.typ, huge, Limits{}, ErrResourceLimit, name+" group count exceeds MaxPoints")
			polyTWant(t, tc.typ, huge, Limits{MaxPoints: -1}, ErrResourceLimit, name+" group count exceeds MaxPoints")
			hugePts := polyTPolyRaw(tc.short, nil, 0, ^uint32(0), 0, 0)
			polyTWant(t, tc.typ, hugePts, Limits{}, ErrResourceLimit, name+" point count exceeds MaxPoints")
			polyTWant(t, tc.typ, hugePts, Limits{MaxPoints: -1}, ErrResourceLimit, name+" point count exceeds MaxPoints")
		})
	}
}
