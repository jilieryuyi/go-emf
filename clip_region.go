package emf

import (
	"encoding/binary"
	"errors"
	"math"
	"sort"
)

// A nil *regionObj stored in a DC denotes the unbounded implementation-default
// clip, not an empty region. Region objects are immutable after construction.

const maxRegionGridCells = 16 << 20

// regionBudget normalizes the internal rectangle budget. Production playback
// already passes Limits.normalized().MaxRegionRects; helper callers using zero
// or a negative budget get the same fail-closed minimum of one rectangle.
func regionBudget(budget int) int {
	if budget < 1 {
		return 1
	}
	return budget
}

// canonicalRegion creates a normalized representation of a raw rectangle list.
// Rectangles are half-open; zero-area rectangles have no effect. Overlapping
// and unsorted rectangles are accepted from legacy internal callers.
// Work is O(len(rects) log len(rects) + nx*ny), with nx*ny capped by
// maxRegionGridCells. The input rectangle budget limits both input and output
// (after simplification); the grid cap bounds the coordinate decomposition.
func canonicalRegion(rects []RectL, budget int) (*regionObj, error) {
	budget = regionBudget(budget)
	if len(rects) > budget {
		return nil, ErrResourceLimit
	}
	rs := make([]RectL, 0, len(rects))
	var xs, ys []int32
	for _, q := range rects {
		if q.Left > q.Right {
			q.Left, q.Right = q.Right, q.Left
		}
		if q.Top > q.Bottom {
			q.Top, q.Bottom = q.Bottom, q.Top
		}
		if q.Left == q.Right || q.Top == q.Bottom {
			continue
		}
		rs = append(rs, q)
		xs = append(xs, q.Left, q.Right)
		ys = append(ys, q.Top, q.Bottom)
	}
	if len(rs) == 0 {
		return &regionObj{canonical: true}, nil
	}
	xs, ys = uniqueInt32(xs), uniqueInt32(ys)
	nx, ny := len(xs)-1, len(ys)-1
	if nx < 1 || ny < 1 {
		return &regionObj{canonical: true}, nil
	}
	if uint64(nx)*uint64(ny) > maxRegionGridCells || uint64(len(rs)) > math.MaxInt32 {
		return nil, ErrResourceLimit
	}
	// Two-dimensional difference array over the compressed grid. Each input
	// rectangle updates four corners; two prefix sums recover overlap counts.
	// The final row of corner updates is omitted because no cell follows it.
	cols := nx + 1
	diff := make([]int32, cols*ny)
	for _, q := range rs {
		x0 := sort.Search(len(xs), func(i int) bool { return xs[i] >= q.Left })
		x1 := sort.Search(len(xs), func(i int) bool { return xs[i] >= q.Right })
		y0 := sort.Search(len(ys), func(i int) bool { return ys[i] >= q.Top })
		y1 := sort.Search(len(ys), func(i int) bool { return ys[i] >= q.Bottom })
		diff[y0*cols+x0]++
		diff[y0*cols+x1]--
		if y1 < ny {
			diff[y1*cols+x0]--
			diff[y1*cols+x1]++
		}
	}
	grid := make([]uint8, nx*ny)
	for y := 0; y < ny; y++ {
		for x := 0; x < nx; x++ {
			i := y*cols + x
			if y > 0 {
				diff[i] += diff[i-cols]
			}
			if x > 0 {
				diff[i] += diff[i-1]
			}
			if y > 0 && x > 0 {
				diff[i] -= diff[i-cols-1]
			}
			if diff[i] > 0 {
				grid[y*nx+x] = 1
			}
		}
	}
	return rasterizeGrid(grid, xs, ys, budget)
}

// combineRegion evaluates the set operation on half-open integer rectangles.
// Both operands are finite canonical regions (nil is the empty set, as in the
// internal helper API). RgnCopy replaces a with a copy of b. Operands and
// previously returned regions are never modified.
func combineRegion(a, b *regionObj, mode uint32, budget int) (*regionObj, error) {
	if mode < uint32(RgnAnd) || mode > uint32(RgnCopy) {
		return nil, ErrUnsupported
	}
	budget = regionBudget(budget)
	if a == nil {
		a = &regionObj{}
	}
	if b == nil {
		b = &regionObj{}
	}
	if mode == uint32(RgnCopy) {
		if len(b.rects) > budget {
			return nil, ErrResourceLimit
		}
		if b.canonical {
			rs := make([]RectL, len(b.rects))
			copy(rs, b.rects)
			return &regionObj{rects: rs, canonical: true}, nil
		}
		return canonicalRegion(b.rects, budget)
	}
	sortedA, err := simplifyRects(a, budget)
	if err != nil {
		return nil, err
	}
	sortedB, err := simplifyRects(b, budget)
	if err != nil {
		return nil, err
	}
	// Returned region objects are immutable, so sharing them on identity paths
	// cannot leak mutations between independent results.
	empty := &regionObj{canonical: true}
	switch mode {
	case uint32(RgnAnd):
		if len(sortedA.rects) == 0 || len(sortedB.rects) == 0 {
			return empty, nil
		}
	case uint32(RgnOr), uint32(RgnXor):
		if len(sortedA.rects) == 0 {
			return sortedB, nil
		}
		if len(sortedB.rects) == 0 {
			return sortedA, nil
		}
	case uint32(RgnDiff):
		if len(sortedA.rects) == 0 {
			return empty, nil
		}
		if len(sortedB.rects) == 0 {
			return sortedA, nil
		}
	}
	var xs, ys []int32
	for _, r := range sortedA.rects {
		xs, ys = append(xs, r.Left, r.Right), append(ys, r.Top, r.Bottom)
	}
	for _, r := range sortedB.rects {
		xs, ys = append(xs, r.Left, r.Right), append(ys, r.Top, r.Bottom)
	}
	xs, ys = uniqueInt32(xs), uniqueInt32(ys)
	nx, ny := len(xs)-1, len(ys)-1
	if nx < 1 || ny < 1 {
		return empty, nil
	}
	if uint64(nx)*uint64(ny) > maxRegionGridCells {
		return nil, ErrResourceLimit
	}
	// Coverage is recovered for each canonical operand with a two-dimensional
	// difference array, then combined cellwise. This is O((nA+nB) log coords +
	// nx*ny) regardless of how much grid area individual rectangles span.
	cols := nx + 1
	coverage := func(src []RectL) []uint8 {
		diff := make([]int32, cols*ny)
		for _, q := range src {
			x0 := sort.Search(len(xs), func(i int) bool { return xs[i] >= q.Left })
			x1 := sort.Search(len(xs), func(i int) bool { return xs[i] >= q.Right })
			y0 := sort.Search(len(ys), func(i int) bool { return ys[i] >= q.Top })
			y1 := sort.Search(len(ys), func(i int) bool { return ys[i] >= q.Bottom })
			diff[y0*cols+x0]++
			diff[y0*cols+x1]--
			if y1 < ny {
				diff[y1*cols+x0]--
				diff[y1*cols+x1]++
			}
		}
		grid := make([]uint8, nx*ny)
		for y := 0; y < ny; y++ {
			for x := 0; x < nx; x++ {
				i := y*cols + x
				if y > 0 {
					diff[i] += diff[i-cols]
				}
				if x > 0 {
					diff[i] += diff[i-1]
				}
				if y > 0 && x > 0 {
					diff[i] -= diff[i-cols-1]
				}
				if diff[i] > 0 {
					grid[y*nx+x] = 1
				}
			}
		}
		return grid
	}
	grid := coverage(sortedA.rects)
	bGrid := coverage(sortedB.rects)
	switch mode {
	case uint32(RgnAnd):
		for i := range grid {
			grid[i] &= bGrid[i]
		}
	case uint32(RgnOr):
		for i := range grid {
			grid[i] |= bGrid[i]
		}
	case uint32(RgnXor):
		for i := range grid {
			grid[i] ^= bGrid[i]
		}
	case uint32(RgnDiff):
		for i := range grid {
			grid[i] &^= bGrid[i]
		}
	}
	return rasterizeGrid(grid, xs, ys, budget)
}

func uniqueInt32(v []int32) []int32 {
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	n := 0
	for _, x := range v {
		if n == 0 || v[n-1] != x {
			v[n] = x
			n++
		}
	}
	return v[:n]
}

// rasterizeGrid emits disjoint horizontal bands and merges identical spans
// across consecutive rows of the compressed coordinate grid.
func rasterizeGrid(grid []uint8, xs, ys []int32, budget int) (*regionObj, error) {
	budget = regionBudget(budget)
	nx := len(xs) - 1
	type span struct{ x0, x1 int32 }
	active := make(map[span]int32)
	out := &regionObj{canonical: true}
	emit := func(sp span, y0, y1 int32) error {
		if len(out.rects) >= budget {
			return ErrResourceLimit
		}
		out.rects = append(out.rects, RectL{Left: sp.x0, Top: y0, Right: sp.x1, Bottom: y1})
		return nil
	}
	for y := 0; y < len(ys)-1; y++ {
		current := make(map[span]int32)
		for x := 0; x < nx; {
			if grid[y*nx+x] == 0 {
				x++
				continue
			}
			start := x
			for x < nx && grid[y*nx+x] != 0 {
				x++
			}
			sp := span{xs[start], xs[x]}
			if y0, ok := active[sp]; ok {
				current[sp] = y0
				delete(active, sp)
			} else {
				current[sp] = ys[y]
			}
		}
		for sp, y0 := range active {
			if err := emit(sp, y0, ys[y]); err != nil {
				return nil, err
			}
		}
		active = current
	}
	last := ys[len(ys)-1]
	for sp, y0 := range active {
		if err := emit(sp, y0, last); err != nil {
			return nil, err
		}
	}
	sortRects(out.rects)
	return out, nil
}

func sortRects(rs []RectL) {
	sort.Slice(rs, func(i, j int) bool {
		if rs[i].Top != rs[j].Top {
			return rs[i].Top < rs[j].Top
		}
		if rs[i].Left != rs[j].Left {
			return rs[i].Left < rs[j].Left
		}
		if rs[i].Bottom != rs[j].Bottom {
			return rs[i].Bottom < rs[j].Bottom
		}
		return rs[i].Right < rs[j].Right
	})
}

// simplifyRects returns an immutable canonical region. Already canonical
// regions are reused without recomputing the cell decomposition.
func simplifyRects(r *regionObj, budget int) (*regionObj, error) {
	if r == nil {
		return &regionObj{canonical: true}, nil
	}
	if r.canonical {
		if len(r.rects) > budget {
			return nil, ErrResourceLimit
		}
		return r, nil
	}
	return canonicalRegion(r.rects, budget)
}

func regionBounds(rs []RectL) RectL {
	if len(rs) == 0 {
		return RectL{}
	}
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
	return b
}

// parseRegionData decodes a complete MS-EMF RegionData (2.2.24/2.2.25).
// MS-EMF specifies non-overlapping rectangles whose objects are merged into
// the region. This decoder deliberately applies stricter untrusted-input
// validation: rectangles must be positive-area, non-overlapping, within the
// declared Bounds, and CountRects*16 must equal both RgnSize and the payload.
// Empty regions require zero Bounds. These are implementation policy, not
// additional MUST requirements claimed from the specification. Rectangles may
// appear in any order; horizontal bands that touch are merged canonically.
func parseRegionData(data []byte, budget int) (*regionObj, error) {
	if len(data) < 32 {
		return nil, errors.New("truncated RegionData header")
	}
	if binary.LittleEndian.Uint32(data[0:4]) != 0x20 || binary.LittleEndian.Uint32(data[4:8]) != 1 {
		return nil, errors.New("invalid RegionData header size or type")
	}
	count := binary.LittleEndian.Uint32(data[8:12])
	rgnSize := binary.LittleEndian.Uint32(data[12:16])
	if uint64(count)*16 != uint64(rgnSize) || uint64(len(data)-32) != uint64(rgnSize) || rgnSize%16 != 0 {
		return nil, errors.New("RegionData rectangle count/size mismatch")
	}
	budget = regionBudget(budget)
	if uint64(count) > uint64(budget) {
		return nil, ErrResourceLimit
	}
	rec := RectL{
		Left: int32(binary.LittleEndian.Uint32(data[16:20])), Top: int32(binary.LittleEndian.Uint32(data[20:24])),
		Right: int32(binary.LittleEndian.Uint32(data[24:28])), Bottom: int32(binary.LittleEndian.Uint32(data[28:32])),
	}
	rs := make([]RectL, count)
	for i := range rs {
		o := 32 + i*16
		r := RectL{
			Left: int32(binary.LittleEndian.Uint32(data[o : o+4])), Top: int32(binary.LittleEndian.Uint32(data[o+4 : o+8])),
			Right: int32(binary.LittleEndian.Uint32(data[o+8 : o+12])), Bottom: int32(binary.LittleEndian.Uint32(data[o+12 : o+16])),
		}
		if r.Left >= r.Right || r.Top >= r.Bottom {
			return nil, errors.New("RegionData contains an empty or inverted rectangle")
		}
		if r.Left < rec.Left || r.Right > rec.Right || r.Top < rec.Top || r.Bottom > rec.Bottom {
			return nil, errors.New("RegionData rectangle lies outside Bounds")
		}
		rs[i] = r
	}
	if count == 0 {
		if rec != (RectL{}) {
			return nil, errors.New("empty RegionData has non-zero bounds")
		}
		return &regionObj{canonical: true}, nil
	}
	if rec != regionBounds(rs) {
		return nil, errors.New("RegionData bounds do not match rectangles")
	}
	// Validate non-overlap with an x sweep. Active rectangle intervals are
	// maintained in a segment tree over compressed y edges; removing a rectangle
	// at x=Right before adding rectangles at the same x permits shared borders.
	// Querying the interval maximum before insertion detects a positive-area
	// intersection, including between rectangles with equal Left. This is
	// O(n log n) time and O(n) memory, independent of coordinate magnitude.
	// Touching horizontal or vertical edges are legal. Accepted input is then
	// canonicalized under the same rectangle and grid budgets as other regions.
	if rectsOverlap(rs) {
		return nil, errors.New("RegionData rectangles overlap")
	}
	return canonicalRegion(rs, budget)
}

// rectsOverlap reports whether any two positive-area half-open rectangles have
// a positive-area intersection. It expects non-empty rectangles.
func rectsOverlap(rs []RectL) bool {
	if len(rs) < 2 {
		return false
	}
	type sweepEvent struct {
		x, top, bottom int32
		delta          int8
	}
	ys := make([]int32, 0, 2*len(rs))
	events := make([]sweepEvent, 0, 2*len(rs))
	for _, r := range rs {
		ys = append(ys, r.Top, r.Bottom)
		events = append(events,
			sweepEvent{x: r.Left, top: r.Top, bottom: r.Bottom, delta: 1},
			sweepEvent{x: r.Right, top: r.Top, bottom: r.Bottom, delta: -1},
		)
	}
	ys = uniqueInt32(ys)
	intervals := len(ys) - 1
	if intervals < 1 {
		return false
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].x != events[j].x {
			return events[i].x < events[j].x
		}
		// End its coverage before rectangles starting on the same edge.
		return events[i].delta < events[j].delta
	})
	tree := intervalCover{max: make([]int32, 4*intervals), lazy: make([]int32, 4*intervals), n: intervals}
	idx := func(y int32) int {
		return sort.Search(len(ys), func(i int) bool { return ys[i] >= y })
	}
	for _, ev := range events {
		lo, hi := idx(ev.top), idx(ev.bottom)
		if lo >= hi {
			continue
		}
		if ev.delta > 0 {
			if tree.query(1, 0, intervals, lo, hi) > 0 {
				return true
			}
			tree.add(1, 0, intervals, lo, hi, 1)
		} else {
			tree.add(1, 0, intervals, lo, hi, -1)
		}
	}
	return false
}

// intervalCover supports half-open range addition and range maximum queries.
type intervalCover struct {
	max  []int32
	lazy []int32
	n    int
}

func (t *intervalCover) add(node, l, r, ql, qr int, delta int32) {
	if ql <= l && r <= qr {
		t.max[node] += delta
		t.lazy[node] += delta
		return
	}
	mid := (l + r) / 2
	if ql < mid {
		t.add(node*2, l, mid, ql, qr, delta)
	}
	if qr > mid {
		t.add(node*2+1, mid, r, ql, qr, delta)
	}
	best := t.max[node*2]
	if t.max[node*2+1] > best {
		best = t.max[node*2+1]
	}
	t.max[node] = t.lazy[node] + best
}

func (t *intervalCover) query(node, l, r, ql, qr int) int32 {
	if ql <= l && r <= qr {
		return t.max[node]
	}
	mid := (l + r) / 2
	var best int32
	if ql < mid {
		best = t.query(node*2, l, mid, ql, qr)
	}
	if qr > mid {
		if v := t.query(node*2+1, mid, r, ql, qr); v > best {
			best = v
		}
	}
	return t.lazy[node] + best
}

func encodeRegionData(r *regionObj) []byte {
	if r == nil {
		r = &regionObj{}
	}
	data := make([]byte, 32+16*len(r.rects))
	binary.LittleEndian.PutUint32(data[0:4], 0x20)
	binary.LittleEndian.PutUint32(data[4:8], 1)
	binary.LittleEndian.PutUint32(data[8:12], uint32(len(r.rects)))
	binary.LittleEndian.PutUint32(data[12:16], uint32(16*len(r.rects)))
	putRect := func(o int, q RectL) {
		binary.LittleEndian.PutUint32(data[o:], uint32(q.Left))
		binary.LittleEndian.PutUint32(data[o+4:], uint32(q.Top))
		binary.LittleEndian.PutUint32(data[o+8:], uint32(q.Right))
		binary.LittleEndian.PutUint32(data[o+12:], uint32(q.Bottom))
	}
	putRect(16, regionBounds(r.rects))
	for i, q := range r.rects {
		putRect(32+i*16, q)
	}
	return data
}

func offsetRegion(r *regionObj, dx, dy int32, budget int) (*regionObj, error) {
	if r == nil {
		return nil, nil
	}
	budget = regionBudget(budget)
	if len(r.rects) > budget {
		return nil, ErrResourceLimit
	}
	out := &regionObj{rects: make([]RectL, len(r.rects)), canonical: r.canonical}
	for i, q := range r.rects {
		l, t := int64(q.Left)+int64(dx), int64(q.Top)+int64(dy)
		rr, bb := int64(q.Right)+int64(dx), int64(q.Bottom)+int64(dy)
		if l < math.MinInt32 || l > math.MaxInt32 || rr < math.MinInt32 || rr > math.MaxInt32 ||
			t < math.MinInt32 || t > math.MaxInt32 || bb < math.MinInt32 || bb > math.MaxInt32 {
			return nil, ErrResourceLimit
		}
		out.rects[i] = RectL{int32(l), int32(t), int32(rr), int32(bb)}
	}
	return out, nil
}
