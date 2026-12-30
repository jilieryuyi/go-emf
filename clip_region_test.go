package emf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"math"
	"math/rand"
	"reflect"
	"testing"
)

// regionMask is an independent finite point-set oracle. Its keys are integer
// lattice cells, so inverted rectangle edges are normalized explicitly here.
func regionMask(rs []RectL) map[image.Point]bool {
	out := make(map[image.Point]bool)
	for _, r := range rs {
		if r.Left > r.Right {
			r.Left, r.Right = r.Right, r.Left
		}
		if r.Top > r.Bottom {
			r.Top, r.Bottom = r.Bottom, r.Top
		}
		for y := r.Top; y < r.Bottom; y++ {
			for x := r.Left; x < r.Right; x++ {
				out[image.Pt(int(x), int(y))] = true
			}
		}
	}
	return out
}

func combineMask(a, b map[image.Point]bool, mode uint32) map[image.Point]bool {
	out := make(map[image.Point]bool)
	for p := range a {
		switch mode {
		case uint32(RgnOr), uint32(RgnXor):
			out[p] = true
		case uint32(RgnCopy):
			// Handled by copying b below.
		case uint32(RgnAnd):
			if b[p] {
				out[p] = true
			}
		case uint32(RgnDiff):
			if !b[p] {
				out[p] = true
			}
		}
	}
	if mode == uint32(RgnOr) || mode == uint32(RgnXor) || mode == uint32(RgnCopy) {
		for p := range b {
			if mode == uint32(RgnXor) && out[p] {
				delete(out, p)
			} else {
				out[p] = true
			}
		}
	}
	return out
}

func checkRegionMask(t *testing.T, r *regionObj, want map[image.Point]bool) {
	t.Helper()
	if r == nil || !r.canonical {
		t.Fatalf("region is not canonical: %#v", r)
	}
	if got := regionMask(r.rects); !reflect.DeepEqual(got, want) {
		t.Fatalf("region cell set differs: got %v, want %v (rects=%v)", got, want, r.rects)
	}
	for i, q := range r.rects {
		if q.Left >= q.Right || q.Top >= q.Bottom {
			t.Fatalf("non-positive rectangle %d: %v", i, q)
		}
		if i > 0 {
			p := r.rects[i-1]
			if p.Top > q.Top || (p.Top == q.Top && p.Left > q.Left) ||
				(p.Top == q.Top && p.Left == q.Left && p.Bottom > q.Bottom) ||
				(p.Top == q.Top && p.Left == q.Left && p.Bottom == q.Bottom && p.Right > q.Right) {
				t.Fatalf("rectangles not sorted at %d: %v then %v", i, p, q)
			}
			if maxInt32(p.Left, q.Left) < minInt32(p.Right, q.Right) &&
				maxInt32(p.Top, q.Top) < minInt32(p.Bottom, q.Bottom) {
				t.Fatalf("rectangles %d and %d overlap: %v / %v", i-1, i, p, q)
			}
		}
		// Canonical rectangles must be horizontal bands: a vertical edge of a
		// rectangle may not stop at an interior coordinate of a covering band.
		for j, o := range r.rects {
			if i == j {
				continue
			}
			if maxInt32(q.Left, o.Left) < minInt32(q.Right, o.Right) &&
				o.Top < q.Bottom && q.Top < o.Bottom {
				t.Fatalf("rectangles %d and %d share an interior row: %v / %v", i, j, q, o)
			}
		}
	}
}

func TestCanonicalRegionOracle(t *testing.T) {
	raw := []RectL{
		{Right: 3, Bottom: 3},                  // inverted edges are normalized
		{Left: 1, Top: 1, Right: 1, Bottom: 4}, // zero width
		{Left: 2, Top: 4, Right: 2, Bottom: 7},
		{Left: 4, Top: 0, Right: 6, Bottom: 3},
		{Left: 0, Top: 2, Right: 5, Bottom: 4}, // overlaps the first and fourth
		{Left: -2, Top: -3, Right: -1, Bottom: -1},
		{Left: 5, Top: 3, Right: 8, Bottom: 5}, // shares an edge with the fourth
		{Left: 6, Top: 1, Right: 9, Bottom: 2},
	}
	orig := append([]RectL(nil), raw...)
	want := regionMask(raw)
	r, err := canonicalRegion(raw, 100)
	if err != nil {
		t.Fatal(err)
	}
	checkRegionMask(t, r, want)
	if !reflect.DeepEqual(raw, orig) {
		t.Fatal("canonicalRegion modified its input")
	}
	raw[0] = RectL{Left: 90, Top: 90, Right: 99, Bottom: 99}
	if !reflect.DeepEqual(regionMask(r.rects), want) {
		t.Fatal("canonicalRegion retained caller-owned storage")
	}

	empty, err := canonicalRegion([]RectL{{Left: 4, Top: 4, Right: 4, Bottom: 10}, {Left: 2, Top: 2, Right: 2, Bottom: 8}}, 2)
	if err != nil || empty == nil || !empty.canonical || len(empty.rects) != 0 {
		t.Fatalf("zero-area only: r=%#v err=%v", empty, err)
	}
	if _, err := canonicalRegion([]RectL{{Left: 4, Top: 4, Right: 4, Bottom: 10}, {Left: 2, Top: 2, Right: 2, Bottom: 8}}, 0); err != ErrResourceLimit {
		t.Fatalf("zero-area input budget must count raw rectangles: %v", err)
	}
	if _, err := canonicalRegion(nil, 0); err != nil {
		t.Fatalf("empty with normalized budget: %v", err)
	}
}

func TestCanonicalAndCombineRandomOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(731))
	makeRects := func() []RectL {
		rs := make([]RectL, rng.Intn(9))
		for i := range rs {
			x0, x1 := rng.Intn(10)-3, rng.Intn(10)-3
			y0, y1 := rng.Intn(10)-3, rng.Intn(10)-3
			rs[i] = RectL{Left: int32(x0), Top: int32(y0), Right: int32(x1), Bottom: int32(y1)}
		}
		return rs
	}
	modes := []uint32{uint32(RgnAnd), uint32(RgnOr), uint32(RgnXor), uint32(RgnDiff), uint32(RgnCopy)}
	for iter := 0; iter < 120; iter++ {
		araw, braw := makeRects(), makeRects()
		a, err := canonicalRegion(araw, 64)
		if err != nil {
			t.Fatal(err)
		}
		b, err := canonicalRegion(braw, 64)
		if err != nil {
			t.Fatal(err)
		}
		aBefore, bBefore := a.clone(), b.clone()
		am, bm := regionMask(araw), regionMask(braw)
		if got := regionMask(a.rects); !reflect.DeepEqual(got, am) {
			t.Fatalf("iter %d canonical a=%v, want=%v raw=%v rects=%v", iter, got, am, araw, a.rects)
		}
		if got := regionMask(b.rects); !reflect.DeepEqual(got, bm) {
			t.Fatalf("iter %d canonical b=%v, want=%v", iter, got, bm)
		}
		for _, mode := range modes {
			leftRaw := append([]RectL(nil), a.rects...)
			// Exercise both cached canonical operands and raw (including
			// overlapping/unordered) operands through the same public operation.
			out, err := combineRegion(a, b, mode, 64)
			if err != nil {
				t.Fatalf("iter %d mode %d: %v", iter, mode, err)
			}
			checkRegionMask(t, out, combineMask(am, bm, mode))
			rawA, err := combineRegion(&regionObj{rects: leftRaw}, &regionObj{rects: append([]RectL(nil), braw...)}, mode, 64)
			if err != nil {
				t.Fatal(err)
			}
			want := combineMask(regionMask(leftRaw), regionMask(braw), mode)
			if !reflect.DeepEqual(regionMask(rawA.rects), want) {
				t.Fatalf("iter %d raw mode %d: got=%v want=%v", iter, mode, regionMask(rawA.rects), want)
			}
			if !reflect.DeepEqual(a, aBefore) || !reflect.DeepEqual(b, bBefore) {
				t.Fatalf("iter %d mode %d modified an operand", iter, mode)
			}
			if mode == uint32(RgnCopy) && len(out.rects) > 0 && &out.rects[0] == &b.rects[0] {
				t.Fatalf("iter %d COPY aliases b's rectangle storage", iter)
			}
		}
	}

	// Nil operands are the empty finite set for the internal helper API.
	a, _ := canonicalRegion([]RectL{{Left: 0, Top: 0, Right: 3, Bottom: 2}}, 8)
	for _, mode := range modes[:4] {
		got, err := combineRegion(nil, a, mode, 8)
		if err != nil {
			t.Fatal(err)
		}
		checkRegionMask(t, got, combineMask(nil, regionMask(a.rects), mode))
		got, err = combineRegion(a, nil, mode, 8)
		if err != nil {
			t.Fatal(err)
		}
		checkRegionMask(t, got, combineMask(regionMask(a.rects), nil, mode))
	}
	origA := a.clone()
	copied, err := combineRegion(a, a, uint32(RgnCopy), 8)
	if err != nil || len(copied.rects) == 0 || &copied.rects[0] == &origA.rects[0] || !reflect.DeepEqual(copied, origA) {
		t.Fatalf("COPY must deep-copy canonical identity: copied=%#v err=%v", copied, err)
	}
	copied.rects[0].Left = 99
	if !reflect.DeepEqual(a, origA) {
		t.Fatal("COPY result shares mutable storage with source")
	}
	if _, err := combineRegion(a, nil, 0, 8); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("zero mode error = %v", err)
	}
	if _, err := combineRegion(a, nil, 6, 8); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("mode 6 error = %v", err)
	}
}

func TestRegionBudgetsAtomicAndExtremeCoordinates(t *testing.T) {
	if _, err := canonicalRegion([]RectL{{0, 0, 1, 1}, {2, 0, 3, 1}}, 1); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("canonical over input budget = %v", err)
	}
	if r, err := canonicalRegion([]RectL{{0, 0, 1, 1}}, -5); err != nil || len(r.rects) != 1 {
		t.Fatalf("negative internal budget clamps to one: r=%v err=%v", r, err)
	}
	if _, err := canonicalRegion([]RectL{{0, 0, 1, 1}, {2, 0, 3, 1}}, -5); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("negative internal budget over one raw rect = %v", err)
	}
	// Two overlapping input rectangles make one connected area, but their
	// horizontal-band decomposition has three output rectangles.
	if r, err := canonicalRegion([]RectL{{0, 0, 2, 2}, {1, 1, 3, 3}}, 3); err != nil || len(r.rects) != 3 {
		t.Fatalf("overlap decomposition: r=%v err=%v", r, err)
	} else if _, err := canonicalRegion([]RectL{{0, 0, 2, 2}, {1, 1, 3, 3}}, 2); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("overlap decomposition over output budget = %v", err)
	}
	a, _ := canonicalRegion([]RectL{{0, 0, 3, 3}}, 8)
	b, _ := canonicalRegion([]RectL{{5, 0, 8, 3}}, 8)
	aBefore, bBefore := a.clone(), b.clone()
	// OR of two separated rectangles exceeds the output budget and must not
	// return a partially rasterized region.
	if _, err := combineRegion(a, b, uint32(RgnOr), 1); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("OR output budget error = %v", err)
	}
	if !reflect.DeepEqual(a, aBefore) || !reflect.DeepEqual(b, bBefore) {
		t.Fatal("failed combine mutated operands")
	}
	// XOR removes the middle column [1,2) from [0,3) × [0,3), splitting one
	// rectangle into two.
	cross := &regionObj{rects: []RectL{{1, 0, 2, 3}}}
	if out, err := combineRegion(a, cross, uint32(RgnXor), 2); err != nil || len(out.rects) != 2 {
		t.Fatalf("XOR split budget two: out=%v err=%v", out, err)
	} else if _, err := combineRegion(a, cross, uint32(RgnXor), 1); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("XOR split output budget one = %v", err)
	}
	if _, err := combineRegion(&regionObj{rects: []RectL{{0, 0, 1, 1}, {2, 0, 3, 1}}}, &regionObj{}, uint32(RgnOr), 1); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("raw input over budget = %v", err)
	}
	if _, err := combineRegion(&regionObj{canonical: true, rects: []RectL{{0, 0, 1, 1}, {3, 0, 4, 1}}}, &regionObj{}, uint32(RgnOr), 1); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("cached input over budget = %v", err)
	}

	// A diagonal chain has only ~n input rectangles but ~3n distinct x/y
	// edges. It must be rejected by the compressed-grid cap before allocating
	// the quadratic coverage arrays.
	const n = 4097
	diag := make([]RectL, n)
	for i := range diag {
		x := int32(i * 3)
		diag[i] = RectL{Left: x, Top: x, Right: x + 1, Bottom: x + 1}
	}
	if uint64(3*n)*uint64(3*n) <= maxRegionGridCells {
		t.Fatal("test geometry no longer exceeds grid cap")
	}
	if _, err := canonicalRegion(diag, n+1); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("diagonal grid cap error = %v", err)
	}
	if _, err := parseRegionData(encodeTestRegion(diag), n+1); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("parsed disjoint diagonal grid cap error = %v", err)
	}

	// Coordinate compression and arithmetic also work at both int32 extrema.
	min, max := int32(math.MinInt32), int32(math.MaxInt32)
	edge := []RectL{{Left: min, Top: min, Right: min + 1, Bottom: max}, {Left: max - 1, Top: min, Right: max, Bottom: max}}
	r, err := canonicalRegion(edge, 8)
	if err != nil || len(r.rects) != 2 {
		t.Fatalf("int32 extreme region=%v err=%v", r, err)
	}
	// At the upper edge, the first rectangle can move right while the second
	// overflows; shrinking offsets are representable.
	shifted, err := offsetRegion(&regionObj{rects: edge[:1], canonical: true}, 1, 0, 8)
	if err != nil || len(shifted.rects) != 1 || shifted.rects[0].Left != min+1 || shifted.rects[0].Right != min+2 {
		t.Fatalf("positive extreme offset=%v err=%v", shifted, err)
	}
	if _, err := offsetRegion(r, 1, 0, 8); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("positive offset with one overflowing rect = %v", err)
	}
	before := r.clone()
	if _, err := offsetRegion(r, -1, 0, 8); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("negative coordinate overflow error = %v", err)
	}
	if _, err := offsetRegion(r, 0, 1, 8); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("positive coordinate overflow error = %v", err)
	}
	if !reflect.DeepEqual(r, before) {
		t.Fatal("failed offset mutated its source")
	}
	// A single full-range rectangle can shrink to [min+1,max) without overflow.
	full := []RectL{{Left: min, Top: min, Right: max - 1, Bottom: max}}
	shrunk, err := offsetRegion(&regionObj{rects: full, canonical: true}, 1, 0, 2)
	if err != nil || shrunk.rects[0].Left != min+1 || shrunk.rects[0].Right != max {
		t.Fatalf("offset to exclusive max edge=%v err=%v", shrunk, err)
	}
	if _, err := offsetRegion(&regionObj{rects: []RectL{{Left: min, Top: min, Right: max, Bottom: max}}, canonical: true}, 1, 0, 2); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("offset of max edge must overflow = %v", err)
	}
	// The positive offset above overflows max only for the rightmost rectangle.
	if _, err := offsetRegion(r, 1, 0, 8); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("positive coordinate overflow error = %v", err)
	}
	if _, err := offsetRegion(r, -1, 0, 1); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("offset over input budget error = %v", err)
	}
	if shiftedAgain, err := offsetRegion(r, 0, 0, 8); err != nil || shiftedAgain == r || !reflect.DeepEqual(shiftedAgain, r) {
		t.Fatalf("zero offset must be independent copy: out=%v err=%v", shiftedAgain, err)
	} else {
		shiftedAgain.rects[0].Left = 7
		if !reflect.DeepEqual(r, before) {
			t.Fatal("offset result aliases source")
		}
	}

	empty := &regionObj{canonical: true}
	out, err := offsetRegion(empty, 4, 5, 8)
	if err != nil || out == nil || out == empty || !out.canonical || len(out.rects) != 0 {
		t.Fatalf("offset empty=%#v err=%v", out, err)
	}
	if nilOut, err := offsetRegion(nil, 4, 5, 8); err != nil || nilOut != nil {
		t.Fatalf("offset nil=%v err=%v", nilOut, err)
	}
}

// encodeTestRegion lays out a RegionData directly from the rectangles so the
// parser tests do not depend on encodeRegionData, the implementation under test.
func encodeTestRegion(rs []RectL) []byte {
	var hdr [32]byte
	binary.LittleEndian.PutUint32(hdr[0:4], 0x20)
	binary.LittleEndian.PutUint32(hdr[4:8], 1)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(len(rs)))
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(len(rs)*16))
	if len(rs) > 0 {
		b := rs[0]
		for _, r := range rs[1:] {
			if r.Left < b.Left {
				b.Left = r.Left
			}
			if r.Top < b.Top {
				b.Top = r.Top
			}
			if r.Right > b.Right {
				b.Right = r.Right
			}
			if r.Bottom > b.Bottom {
				b.Bottom = r.Bottom
			}
		}
		putTestRect(hdr[16:32], b)
	}
	out := append([]byte(nil), hdr[:]...)
	for _, r := range rs {
		var raw [16]byte
		putTestRect(raw[:], r)
		out = append(out, raw[:]...)
	}
	return out
}

func TestParseRegionDataWireAndOracle(t *testing.T) {
	// Unsorted, non-overlapping cells with shared horizontal/vertical edges.
	// The noncanonical order is deliberately different from canonical output.
	rs := []RectL{{Left: 4, Top: 0, Right: 8, Bottom: 2}, {Left: 0, Top: 2, Right: 3, Bottom: 5}, {Left: 3, Top: 2, Right: 6, Bottom: 4}, {Left: 0, Top: 0, Right: 4, Bottom: 2}}
	wire := encodeTestRegion(rs)
	got, err := parseRegionData(wire, 16)
	if err != nil {
		t.Fatal(err)
	}
	want := regionMask(rs)
	checkRegionMask(t, got, want)
	if len(got.rects) != 3 {
		t.Fatalf("expected three canonical horizontal bands, got %v", got.rects)
	}
	if !bytes.Equal(wire, encodeTestRegion(rs)) {
		t.Fatal("parser modified its input")
	}
	// Encoding round-trips canonical data with a tight independently computed
	// bounds and does not alias the region's rectangle slice.
	enc := encodeRegionData(got)
	round, err := parseRegionData(enc, 16)
	if err != nil || !reflect.DeepEqual(round, got) {
		t.Fatalf("roundtrip=%v err=%v want=%v", round, err, got)
	}
	got.rects[0].Left = 77
	if !reflect.DeepEqual(regionMask(rs), want) {
		t.Fatal("parsed region aliases input or expected map mutated")
	}

	for _, tc := range []struct {
		name string
		rs   []RectL
	}{
		{"shared vertical edge only", []RectL{{0, 0, 2, 4}, {2, 0, 4, 4}}},
		{"shared horizontal edge only", []RectL{{0, 0, 4, 2}, {0, 2, 4, 4}}},
		{"disjoint corner only", []RectL{{0, 0, 2, 2}, {2, 2, 4, 4}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := parseRegionData(encodeTestRegion(tc.rs), 16)
			if err != nil {
				t.Fatalf("unexpected parse error: %v", err)
			}
			checkRegionMask(t, out, regionMask(tc.rs))
		})
	}

	// A nil encoder input produces the empty wire RegionData; explicit empty
	// region data must have zero Bounds, and parse returns a canonical empty.
	if enc := encodeRegionData(nil); !bytes.Equal(enc, encodeTestRegion(nil)) {
		t.Fatalf("nil encode=% x want=% x", enc, encodeTestRegion(nil))
	}
	parsedEmpty, err := parseRegionData(encodeTestRegion(nil), 1)
	if err != nil || parsedEmpty == nil || !parsedEmpty.canonical || len(parsedEmpty.rects) != 0 {
		t.Fatalf("empty parse=%#v err=%v", parsedEmpty, err)
	}
	extreme := []RectL{{Left: math.MinInt32, Top: math.MinInt32, Right: math.MaxInt32, Bottom: math.MaxInt32}}
	if r, err := parseRegionData(encodeTestRegion(extreme), 1); err != nil || len(r.rects) != 1 || r.rects[0] != extreme[0] {
		t.Fatalf("extreme bounds parse=%v err=%v", r, err)
	}
	if r, err := canonicalRegion(extreme, 1); err != nil || len(r.rects) != 1 || r.rects[0] != extreme[0] || regionBounds(r.rects) != extreme[0] {
		t.Fatalf("extreme canonical=%v err=%v", r, err)
	}

	// Random overlap oracle additionally checks shared x events at equal Left
	// and exact edge touching for the sweep used by RegionData validation.
	rng := rand.New(rand.NewSource(1907))
	for iter := 0; iter < 150; iter++ {
		n := 2 + rng.Intn(10)
		r := make([]RectL, n)
		for i := range r {
			x, y := int32(rng.Intn(12)-4), int32(rng.Intn(12)-4)
			w, h := int32(1+rng.Intn(6)), int32(1+rng.Intn(6))
			r[i] = RectL{x, y, x + w, y + h}
		}
		wantOverlap := false
		for i := 0; i < len(r) && !wantOverlap; i++ {
			for j := i + 1; j < len(r); j++ {
				if maxInt32(r[i].Left, r[j].Left) < minInt32(r[i].Right, r[j].Right) &&
					maxInt32(r[i].Top, r[j].Top) < minInt32(r[i].Bottom, r[j].Bottom) {
					wantOverlap = true
					break
				}
			}
		}
		if rectsOverlap(r) != wantOverlap {
			t.Fatalf("iter %d rectsOverlap=%v want=%v rs=%v", iter, !wantOverlap, wantOverlap, r)
		}
		_, err := parseRegionData(encodeTestRegion(r), 1<<16)
		if wantOverlap && err == nil {
			t.Fatalf("iter %d accepted overlap: %v", iter, r)
		}
		if !wantOverlap && err != nil {
			t.Fatalf("iter %d rejected disjoint: err=%v rs=%v", iter, err, r)
		}
	}
}

func TestParseRegionDataRejectsMalformedWire(t *testing.T) {
	valid := encodeTestRegion([]RectL{{0, 0, 10, 10}, {20, 20, 30, 30}})
	mut := func(fn func([]byte)) []byte {
		b := append([]byte(nil), valid...)
		fn(b)
		return b
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"nil", nil},
		{"empty", []byte{}},
		{"header one short", valid[:31]},
		{"one trailing byte", append(append([]byte(nil), valid...), 0)},
		{"one trailing rect payload without header", append(append([]byte(nil), valid[:32]...), make([]byte, 15)...)},
		{"truncated second rect", valid[:len(valid)-1]},
		{"wrong header size", mut(func(b []byte) { binary.LittleEndian.PutUint32(b[0:], 24) })},
		{"wrong type", mut(func(b []byte) { binary.LittleEndian.PutUint32(b[4:], 2) })},
		{"count too low", mut(func(b []byte) { binary.LittleEndian.PutUint32(b[8:], 1) })},
		{"count too high", mut(func(b []byte) { binary.LittleEndian.PutUint32(b[8:], 3) })},
		{"rgn size inconsistent with count", mut(func(b []byte) { binary.LittleEndian.PutUint32(b[12:], 48) })},
		{"count multiply wraps", mut(func(b []byte) { binary.LittleEndian.PutUint32(b[8:], 0x10000001) })},
		{"huge declared count and size with tiny payload", mut(func(b []byte) {
			binary.LittleEndian.PutUint32(b[8:], 0xFFFFFFFF)
			binary.LittleEndian.PutUint32(b[12:], 0xFFFFFFF0)
		})},
		{"zero area rect", encodeTestRegion([]RectL{{0, 0, 0, 3}})},
		{"zero width rect", encodeTestRegion([]RectL{{2, 0, 2, 3}})},
		{"zero height rect", encodeTestRegion([]RectL{{0, 2, 3, 2}})},
		{"inverted left right", encodeTestRegion([]RectL{{3, 0, 1, 3}})},
		{"inverted top bottom", encodeTestRegion([]RectL{{0, 3, 3, 1}})},
		{"rect exceeds bounds left", encodeTestRegion([]RectL{{0, 0, 3, 3}, {-1, 0, 1, 1}})},
		{"rect exceeds bounds right", encodeTestRegion([]RectL{{0, 0, 3, 3}, {2, 0, 4, 1}})},
		{"rect exceeds bounds top", encodeTestRegion([]RectL{{0, 0, 3, 3}, {0, -1, 1, 1}})},
		{"rect exceeds bounds bottom", encodeTestRegion([]RectL{{0, 0, 3, 3}, {0, 2, 1, 4}})},
		{"overlapping through middle", encodeTestRegion([]RectL{{0, 0, 4, 4}, {2, 0, 6, 4}, {0, 2, 6, 3}})},
		{"duplicate coincident rects", encodeTestRegion([]RectL{{0, 0, 4, 4}, {0, 0, 4, 4}})},
		{"empty region nonzero left", testRegionHeader(0, 0, RectL{Left: 1})},
		{"empty region nonzero top", testRegionHeader(0, 0, RectL{Top: 1})},
		{"empty region nonzero right", testRegionHeader(0, 0, RectL{Right: 1})},
		{"empty region nonzero bottom", testRegionHeader(0, 0, RectL{Bottom: 1})},
		{"empty region negative bounds", testRegionHeader(0, 0, RectL{Left: -1})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := parseRegionData(tc.data, 32)
			if err == nil || out != nil {
				t.Fatalf("malformed data accepted: out=%v err=%v", out, err)
			}
			if errors.Is(err, ErrResourceLimit) {
				t.Fatalf("malformed wire classified as resource error: %v", err)
			}
		})
	}
	rs := []RectL{{0, 0, 3, 3}, {10, 10, 12, 12}}
	for _, bounds := range []RectL{{0, 0, 10, 10}, {0, 0, 13, 12}, {0, 0, 12, 13}, {1, 0, 12, 12}, {0, 1, 12, 12}, {0, 0, 11, 12}, {0, 0, 12, 11}} {
		wire := encodeTestRegion(rs)
		binary.LittleEndian.PutUint32(wire[16:], uint32(bounds.Left))
		binary.LittleEndian.PutUint32(wire[20:], uint32(bounds.Top))
		binary.LittleEndian.PutUint32(wire[24:], uint32(bounds.Right))
		binary.LittleEndian.PutUint32(wire[28:], uint32(bounds.Bottom))
		if got, err := parseRegionData(wire, 8); err == nil || got != nil {
			t.Fatalf("non-tight bounds %v accepted: %v / %v", bounds, got, err)
		}
	}
	// Resource limits apply after well-formed count/size fields; no partial
	// result is returned by the decoder.
	if out, err := parseRegionData(valid, 1); !errors.Is(err, ErrResourceLimit) || out != nil {
		t.Fatalf("count over budget: out=%v err=%v", out, err)
	}
	one := encodeTestRegion([]RectL{{0, 0, 1, 1}, {3, 0, 4, 1}})
	if out, err := parseRegionData(one, 0); !errors.Is(err, ErrResourceLimit) || out != nil {
		t.Fatalf("zero budget gets minimum one: out=%v err=%v", out, err)
	}
	if r, err := parseRegionData(encodeTestRegion([]RectL{{0, 0, 1, 1}}), 0); err != nil || len(r.rects) != 1 {
		t.Fatalf("single rect with zero budget helper=%v err=%v", r, err)
	}
}
