package emf

import (
	"errors"
	"image"
	"math"
	"reflect"
	"testing"
)

func cpxImg(w, h int) *image.RGBA {
	return image.NewRGBA(image.Rect(0, 0, w, h))
}

func cpxDev(e *EMF, img *image.RGBA) *RasterDevice {
	return &RasterDevice{emf: e, img: img}
}

// cpxWalk visits every pixel of the rectangle, including a margin outside it.
func cpxWalk(b image.Rectangle, margin int, fn func(x, y int)) {
	b = b.Inset(-margin)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			fn(x, y)
		}
	}
}

func TestClipPathExprEffectiveNode(t *testing.T) {
	dc := newDeviceContext()
	if n := effectiveClipNode(dc); n != nil {
		t.Fatalf("no clip: effectiveClipNode=%+v, want nil", n)
	}

	band := clipCanonical(t, []RectL{{1, 2, 5, 4}})
	dc.clip = band
	n := effectiveClipNode(dc)
	if n == nil || n.op != gdiClipRects || !clipSameRects(n.rects, band.rects) {
		t.Fatalf("clip only: node=%+v, want rects %v", n, band.rects)
	}
	n.rects[0].Left = 99
	if band.rects[0].Left == 99 {
		t.Fatal("effectiveClipNode aliased the DC clip rects slice")
	}

	meta := clipCanonical(t, []RectL{{0, 0, 9, 8}})
	dc.metaSet, dc.metaClip = true, meta
	n = effectiveClipNode(dc)
	if n == nil || n.op != gdiClipAnd || n.a == nil || n.b == nil ||
		n.a.op != gdiClipRects || n.b.op != gdiClipRects ||
		!clipSameRects(n.a.rects, meta.rects) || !clipSameRects(n.b.rects, band.rects) {
		t.Fatalf("meta and clip: node=%+v", n)
	}
	n.a.rects[0].Left = 77
	if meta.rects[0].Left == 77 {
		t.Fatal("effectiveClipNode aliased the meta region rects slice")
	}

	dc.clip = nil
	n = effectiveClipNode(dc)
	if n == nil || n.op != gdiClipRects || !clipSameRects(n.rects, meta.rects) {
		t.Fatalf("meta only: node=%+v, want rects %v", n, meta.rects)
	}

	dc.metaSet, dc.metaClip = true, nil
	if n := effectiveClipNode(dc); n != nil {
		t.Fatalf("metaSet with nil metaClip and no clip: node=%+v, want nil", n)
	}
	dc.clip = clipCanonical(t, []RectL{{2, 2, 3, 3}})
	n = effectiveClipNode(dc)
	if n == nil || n.op != gdiClipRects || !clipSameRects(n.rects, dc.clip.rects) {
		t.Fatalf("metaSet with nil metaClip plus clip: node=%+v, want clip rects", n)
	}

	expr := &clipNode{op: gdiClipPath, path: &clipPathRegion{}}
	dc.metaSet, dc.metaClip = true, meta
	dc.clipExpr = expr
	if n := effectiveClipNode(dc); n != expr {
		t.Fatalf("clipExpr must take precedence, got %+v", n)
	}
}

func TestClipPathExprCombineNode(t *testing.T) {
	node := &clipNode{op: gdiClipPath, path: &clipPathRegion{evenOdd: true}}
	if got, err := combineClipNode(nil, node, uint32(RgnCopy)); err != nil || got != node {
		t.Fatalf("copy over unbounded = (%p, %v), want node", got, err)
	}
	if got, err := combineClipNode(nil, node, uint32(RgnAnd)); err != nil || got != node {
		t.Fatalf("and over unbounded = (%p, %v), want node", got, err)
	}
	for _, mode := range []uint32{uint32(RgnOr), uint32(RgnXor), uint32(RgnDiff), 0, 6, 99} {
		got, err := combineClipNode(nil, node, mode)
		if got != nil || !errors.Is(err, ErrUnsupported) {
			t.Fatalf("mode %d over unbounded = (%v, %v), want ErrUnsupported", mode, got, err)
		}
	}

	cur := clipRectsNode([]RectL{{0, 0, 4, 4}})
	for _, tc := range []struct {
		mode uint32
		op   gdiClipOp
	}{
		{uint32(RgnAnd), gdiClipAnd},
		{uint32(RgnOr), gdiClipOr},
		{uint32(RgnXor), gdiClipXor},
		{uint32(RgnDiff), gdiClipDiff},
	} {
		got, err := combineClipNode(cur, node, tc.mode)
		if err != nil || got == nil || got.op != tc.op || got.a != cur || got.b != node {
			t.Fatalf("mode %d: node=%+v err=%v, want op=%d with a=cur b=node", tc.mode, got, err, tc.op)
		}
	}
	if got, err := combineClipNode(cur, node, uint32(RgnCopy)); err != nil || got != node {
		t.Fatalf("copy over bounded = (%p, %v), want node", got, err)
	}
	for _, mode := range []uint32{0, 6, 99} {
		got, err := combineClipNode(cur, node, mode)
		if got != nil || !errors.Is(err, ErrUnsupported) {
			t.Fatalf("mode %d over bounded = (%v, %v), want ErrUnsupported", mode, got, err)
		}
	}

	dc := newDeviceContext()
	dc.clip = clipCanonical(t, []RectL{{0, 0, 3, 3}})
	dc.metaSet, dc.metaClip = true, clipCanonical(t, []RectL{{1, 1, 2, 2}})
	dc.commitClipExpr(node)
	if dc.clipExpr != node || dc.clip != nil || dc.metaSet || dc.metaClip != nil {
		t.Fatalf("commitClipExpr left clipExpr=%p clip=%v metaSet=%v metaClip=%v", dc.clipExpr, dc.clip, dc.metaSet, dc.metaClip)
	}
	dc.clip = clipCanonical(t, []RectL{{0, 0, 3, 3}})
	dc.metaSet, dc.metaClip = true, clipCanonical(t, []RectL{{1, 1, 2, 2}})
	dc.commitClipExpr(nil)
	if dc.clipExpr != nil || dc.clip != nil || dc.metaSet || dc.metaClip != nil {
		t.Fatalf("commitClipExpr(nil) left clipExpr=%p clip=%v metaSet=%v metaClip=%v", dc.clipExpr, dc.clip, dc.metaSet, dc.metaClip)
	}
}

func TestClipPathExprPathClipRegion(t *testing.T) {
	dc := newDeviceContext()
	reg := dc.pathClipRegion(nil, true)
	if reg == nil || len(reg.rings) != 0 || !reg.evenOdd {
		t.Fatalf("empty path region=%+v, want non-nil, no rings, evenOdd preserved", reg)
	}

	// World: (x,y) -> (2x+5, 3y+7). Window (1,2)/(10,20), viewport (100,50)/(50,100):
	// X = (nx-1)*5 + 100, Y = (ny-2)*5 + 50, then pixelScale 2 doubles both.
	dc.hasWorld = true
	dc.world = XForm{M11: 2, M22: 3, Dx: 5, Dy: 7}
	dc.windowOrg = PointL{X: 1, Y: 2}
	dc.windowExt = SizeL{CX: 10, CY: 20}
	dc.viewOrg = PointL{X: 100, Y: 50}
	dc.viewExt = SizeL{CX: 50, CY: 100}
	dc.pixelScale = 2
	polys := [][]PointL{
		{{3, 4}, {7, 4}, {7, 9}},
		{{1, 1}, {2, 2}}, // fewer than 3 vertices is dropped
	}
	reg = dc.pathClipRegion(polys, false)
	if reg == nil || reg.evenOdd || len(reg.rings) != 1 {
		t.Fatalf("region=%+v, want one ring and evenOdd=false", reg)
	}
	want := []clipPoint{{300, 270}, {380, 270}, {380, 420}}
	if !reflect.DeepEqual(reg.rings[0], want) {
		t.Fatalf("ring=%v, want %v", reg.rings[0], want)
	}

	id := newDeviceContext()
	ring := id.pathClipRegion([][]PointL{{{1, 2}, {3, 2}, {3, 4}}}, true)
	if len(ring.rings) != 1 || !reflect.DeepEqual(ring.rings[0], []clipPoint{{1, 2}, {3, 2}, {3, 4}}) || !ring.evenOdd {
		t.Fatalf("identity region=%+v", ring)
	}
}

func TestClipPathExprOffsetClipNode(t *testing.T) {
	if got, err := offsetClipNode(nil, 3, 4); got != nil || err != nil {
		t.Fatalf("nil node: (%v, %v), want (nil, nil)", got, err)
	}

	orig := &clipNode{op: gdiClipRects, rects: []RectL{{1, 2, 5, 6}, {-3, -4, -1, 0}}}
	before := append([]RectL(nil), orig.rects...)
	moved, err := offsetClipNode(orig, 3, -2)
	if err != nil || moved == nil || moved == orig || moved.op != gdiClipRects {
		t.Fatalf("moved=%+v err=%v", moved, err)
	}
	if !clipSameRects(moved.rects, []RectL{{4, 0, 8, 4}, {0, -6, 2, -2}}) {
		t.Fatalf("moved rects=%v", moved.rects)
	}
	if !clipSameRects(orig.rects, before) {
		t.Fatalf("original rects mutated: %v, want %v", orig.rects, before)
	}
	if &moved.rects[0] == &orig.rects[0] {
		t.Fatal("offsetClipNode shared the rects backing array")
	}
	moved.rects[0].Left = 1234
	if orig.rects[0].Left == 1234 {
		t.Fatal("mutating moved rects leaked into the original")
	}

	if got, err := offsetClipNode(clipRectsNode([]RectL{orig.rects[0]}), 0, 0); err != nil || !clipSameRects(got.rects, orig.rects[:1]) {
		t.Fatalf("zero offset: node=%+v err=%v", got, err)
	}

	// Coordinates may land exactly on the int32 limits.
	limit := RectL{Left: math.MaxInt32 - 1, Top: math.MinInt32 + 1, Right: math.MaxInt32 - 1, Bottom: math.MinInt32 + 1}
	if got, err := offsetClipNode(&clipNode{op: gdiClipRects, rects: []RectL{limit}}, 1, -1); err != nil || got == nil ||
		!clipSameRects(got.rects, []RectL{{Left: math.MaxInt32, Top: math.MinInt32, Right: math.MaxInt32, Bottom: math.MinInt32}}) {
		t.Fatalf("limit coordinates: node=%+v err=%v", got, err)
	}
	for _, tc := range []struct {
		name string
		r    RectL
		dx   int32
		dy   int32
	}{
		{"left overflow", RectL{Left: math.MaxInt32, Top: 0, Right: math.MaxInt32, Bottom: 1}, 1, 0},
		{"right overflow", RectL{Left: 0, Top: 0, Right: math.MaxInt32, Bottom: 1}, 1, 0},
		{"top overflow", RectL{Left: 0, Top: math.MaxInt32, Right: 1, Bottom: math.MaxInt32}, 0, 1},
		{"bottom overflow", RectL{Left: 0, Top: 0, Right: 1, Bottom: math.MaxInt32}, 0, 1},
		{"left underflow", RectL{Left: math.MinInt32, Top: 0, Right: 1, Bottom: 1}, -1, 0},
		{"right underflow", RectL{Left: 0, Top: 0, Right: math.MinInt32, Bottom: 1}, -1, 0},
		{"top underflow", RectL{Left: 0, Top: math.MinInt32, Right: 1, Bottom: 1}, 0, -1},
		{"bottom underflow", RectL{Left: 0, Top: 0, Right: 1, Bottom: math.MinInt32}, 0, -1},
	} {
		n := &clipNode{op: gdiClipRects, rects: []RectL{tc.r}}
		got, err := offsetClipNode(n, tc.dx, tc.dy)
		if got != nil || !errors.Is(err, ErrResourceLimit) {
			t.Fatalf("%s: (%v, %v), want ErrResourceLimit", tc.name, got, err)
		}
		if n.rects[0] != tc.r {
			t.Fatalf("%s: original rect mutated to %v", tc.name, n.rects[0])
		}
	}

	a := &clipNode{op: gdiClipRects, rects: []RectL{{0, 0, 2, 2}}}
	b := &clipNode{op: gdiClipRects, rects: []RectL{{5, 5, 7, 7}}}
	c := &clipNode{op: gdiClipRects, rects: []RectL{{10, 10, 12, 12}}}
	pn := &clipNode{op: gdiClipPath, path: &clipPathRegion{evenOdd: true}}
	tree := &clipNode{op: gdiClipAnd,
		a: &clipNode{op: gdiClipOr, a: a, b: b},
		b: &clipNode{op: gdiClipDiff, a: c, b: pn},
	}
	shifted, err := offsetClipNode(tree, 10, 20)
	if err != nil || shifted == nil {
		t.Fatalf("tree offset: %v", err)
	}
	if shifted == tree || shifted.a == tree.a || shifted.b == tree.b || shifted.a.a == a || shifted.a.b == b || shifted.b.a == c || shifted.b.b == pn {
		t.Fatalf("tree nodes not rebuilt independently: %+v", shifted)
	}
	if shifted.op != gdiClipAnd || shifted.a.op != gdiClipOr || shifted.b.op != gdiClipDiff || shifted.b.b.op != gdiClipPath || shifted.b.b.path != pn.path {
		t.Fatalf("tree shape changed or path snapshot not shared: %+v", shifted)
	}
	if !clipSameRects(shifted.a.a.rects, []RectL{{10, 20, 12, 22}}) ||
		!clipSameRects(shifted.a.b.rects, []RectL{{15, 25, 17, 27}}) ||
		!clipSameRects(shifted.b.a.rects, []RectL{{20, 30, 22, 32}}) {
		t.Fatalf("shifted leaves=%v %v %v", shifted.a.a.rects, shifted.a.b.rects, shifted.b.a.rects)
	}
	if !clipSameRects(a.rects, []RectL{{0, 0, 2, 2}}) || !clipSameRects(b.rects, []RectL{{5, 5, 7, 7}}) || !clipSameRects(c.rects, []RectL{{10, 10, 12, 12}}) {
		t.Fatalf("original leaves mutated: %v %v %v", a.rects, b.rects, c.rects)
	}
	if tree.a.a != a || tree.a.b != b || tree.b.a != c || tree.b.b != pn {
		t.Fatal("original tree topology mutated")
	}

	bad := &clipNode{op: gdiClipRects, rects: []RectL{{Left: math.MaxInt32, Right: math.MaxInt32, Top: 0, Bottom: 1}}}
	for _, root := range []*clipNode{
		{op: gdiClipAnd, a: bad, b: a},
		{op: gdiClipAnd, a: a, b: bad},
		{op: gdiClipOr, a: &clipNode{op: gdiClipDiff, a: a, b: bad}, b: c},
	} {
		if got, err := offsetClipNode(root, 1, 0); got != nil || !errors.Is(err, ErrResourceLimit) {
			t.Fatalf("error propagation: (%v, %v), want ErrResourceLimit", got, err)
		}
	}

	gotPath, err := offsetClipNode(pn, 7, 9)
	if err != nil || gotPath == pn || gotPath.op != gdiClipPath || gotPath.path != pn.path {
		t.Fatalf("path offset: node=%+v err=%v, want shallow copy sharing path", gotPath, err)
	}
}

func TestClipPathExprBoundsAndAllows(t *testing.T) {
	e := clipHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
	dc := &e.dc
	img := cpxImg(20, 16)
	d := cpxDev(e, img)

	if got := d.exprBounds(nil, dc); got != img.Bounds() {
		t.Fatalf("nil bounds=%v, want %v", got, img.Bounds())
	}
	for _, pt := range [][2]int{{0, 0}, {19, 15}, {-1, 5}, {25, 25}} {
		if !d.exprAllows(nil, dc, pt[0], pt[1]) {
			t.Fatalf("nil node must allow (%d,%d)", pt[0], pt[1])
		}
	}

	inA := func(x, y int) bool { return x >= 2 && x < 7 && y >= 3 && y < 5 }
	inB := func(x, y int) bool { return x >= 10 && x < 14 && y >= 1 && y < 4 }
	rects := &clipNode{op: gdiClipRects, rects: []RectL{{2, 3, 7, 5}, {10, 1, 14, 4}}}
	if got, want := d.exprBounds(rects, dc), image.Rect(2, 1, 14, 5); got != want {
		t.Fatalf("rects bounds=%v, want %v", got, want)
	}
	cpxWalk(img.Bounds(), 2, func(x, y int) {
		if got, want := d.exprAllows(rects, dc, x, y), inA(x, y) || inB(x, y); got != want {
			t.Fatalf("rects allows(%d,%d)=%v, want %v", x, y, got, want)
		}
	})
	if d.clipExprRects == nil {
		t.Fatal("clipExprRects was not lazily created")
	}
	cached, ok := d.clipExprRects[rects]
	if !ok || len(cached) != 2 || cached[0] != image.Rect(2, 3, 7, 5) || cached[1] != image.Rect(10, 1, 14, 4) {
		t.Fatalf("cached rects=%v ok=%v", cached, ok)
	}
	if !d.exprAllows(rects, dc, 2, 3) || &d.clipExprRects[rects][0] != &cached[0] {
		t.Fatal("second exprAllows call rebuilt the rect cache")
	}

	empty := &clipNode{op: gdiClipRects}
	if got := d.exprBounds(empty, dc); !got.Empty() {
		t.Fatalf("empty rects bounds=%v, want empty", got)
	}
	if d.exprAllows(empty, dc, 0, 0) {
		t.Fatal("empty rects must allow nothing")
	}
	if rs, ok := d.clipExprRects[empty]; !ok || len(rs) != 0 {
		t.Fatalf("empty rects cache=%v ok=%v, want present and empty", rs, ok)
	}

	outside := clipRectsNode([]RectL{{30, 30, 40, 40}, {-20, -10, -5, -1}})
	if got := d.exprBounds(outside, dc); !got.Empty() {
		t.Fatalf("out-of-image rects bounds=%v, want empty", got)
	}
	if d.exprAllows(outside, dc, 0, 0) || d.exprAllows(outside, dc, 35, 35) {
		t.Fatal("out-of-image rects must allow nothing")
	}

	ring := cptRegion([][]cptPt{cptRect(5, 5, 15, 12)}, false)
	wantB := cptOracle([][]cptPt{cptRect(5, 5, 15, 12)}, false, img.Bounds())
	pathNode := &clipNode{op: gdiClipPath, path: ring}
	if got := d.exprBounds(pathNode, dc); got != wantB.ink {
		t.Fatalf("path bounds=%v, want ink %v", got, wantB.ink)
	}
	firstMask := d.clipMaskFor(pathNode)
	if firstMask == nil || firstMask.ink != wantB.ink {
		t.Fatalf("clipMaskFor=%+v, want ink %v", firstMask, wantB.ink)
	}
	if d.clipMasks == nil || d.clipMasks[pathNode] != firstMask {
		t.Fatal("path mask was not cached by node pointer")
	}
	cpxWalk(img.Bounds(), 2, func(x, y int) {
		if got, want := d.exprAllows(pathNode, dc, x, y), wantB.at(x, y); got != want {
			t.Fatalf("path allows(%d,%d)=%v, want %v", x, y, got, want)
		}
	})
	if again := d.clipMaskFor(pathNode); again != firstMask {
		t.Fatal("clipMaskFor rebuilt the mask for an immutable node")
	}

	emptyPath := &clipNode{op: gdiClipPath, path: &clipPathRegion{evenOdd: true}}
	if got := d.exprBounds(emptyPath, dc); !got.Empty() {
		t.Fatalf("empty path bounds=%v, want empty", got)
	}
	if m := d.clipMaskFor(emptyPath); m == nil || m.at(0, 0) {
		t.Fatalf("empty path mask=%+v, want cached empty mask", m)
	}
	if d.exprAllows(emptyPath, dc, 5, 5) {
		t.Fatal("empty path mask must allow nothing")
	}
	// Paths outside the image rasterize to an empty mask as well.
	farPath := &clipNode{op: gdiClipPath, path: cptRegion([][]cptPt{cptRect(40, 40, 50, 50)}, false)}
	if got := d.exprBounds(farPath, dc); !got.Empty() {
		t.Fatalf("far path bounds=%v, want empty", got)
	}
	if d.exprAllows(farPath, dc, 45, 45) {
		t.Fatal("far path mask must allow nothing inside the image")
	}
	// A path node without a snapshot yields no mask and no coverage.
	if m := d.clipMaskFor(&clipNode{op: gdiClipPath}); m != nil {
		t.Fatalf("nil snapshot mask=%+v, want nil", m)
	}
	if d.exprAllows(&clipNode{op: gdiClipPath}, dc, 1, 1) {
		t.Fatal("nil snapshot path must allow nothing")
	}
	if got := d.exprBounds(&clipNode{op: gdiClipPath}, dc); !got.Empty() {
		t.Fatalf("nil snapshot bounds=%v, want empty", got)
	}

	inRectA := func(x, y int) bool { return x >= 0 && x < 10 && y >= 0 && y < 10 }
	nodeA := clipRectsNode([]RectL{{0, 0, 10, 10}})
	rectA := image.Rect(0, 0, 10, 10)
	for _, tc := range []struct {
		name   string
		op     gdiClipOp
		allow  func(int, int) bool
		bounds image.Rectangle
	}{
		{"and", gdiClipAnd, func(x, y int) bool { return inRectA(x, y) && wantB.at(x, y) }, rectA.Intersect(wantB.ink)},
		{"or", gdiClipOr, func(x, y int) bool { return inRectA(x, y) || wantB.at(x, y) }, rectA.Union(wantB.ink)},
		{"xor", gdiClipXor, func(x, y int) bool { return inRectA(x, y) != wantB.at(x, y) }, rectA.Union(wantB.ink)},
		{"diff", gdiClipDiff, func(x, y int) bool { return inRectA(x, y) && !wantB.at(x, y) }, rectA},
	} {
		n := &clipNode{op: tc.op, a: nodeA, b: pathNode}
		if got := d.exprBounds(n, dc); got != tc.bounds {
			t.Fatalf("%s bounds=%v, want %v", tc.name, got, tc.bounds)
		}
		cpxWalk(img.Bounds(), 2, func(x, y int) {
			if got, want := d.exprAllows(n, dc, x, y), tc.allow(x, y); got != want {
				t.Fatalf("%s allows(%d,%d)=%v, want %v", tc.name, x, y, got, want)
			}
		})
	}

	nodeC := clipRectsNode([]RectL{{12, 1, 16, 4}})
	inC := func(x, y int) bool { return x >= 12 && x < 16 && y >= 1 && y < 4 }
	nested := &clipNode{op: gdiClipOr,
		a: &clipNode{op: gdiClipAnd, a: nodeA, b: pathNode},
		b: nodeC,
	}
	if got, want := d.exprBounds(nested, dc), image.Rect(5, 1, 16, 10); got != want {
		t.Fatalf("nested bounds=%v, want %v", got, want)
	}
	cpxWalk(img.Bounds(), 2, func(x, y int) {
		if got, want := d.exprAllows(nested, dc, x, y), (inRectA(x, y) && wantB.at(x, y)) || inC(x, y); got != want {
			t.Fatalf("nested allows(%d,%d)=%v, want %v", x, y, got, want)
		}
	})

	for _, op := range []gdiClipOp{gdiClipUnbounded, gdiClipOp(99)} {
		n := &clipNode{op: op, a: nodeA, b: pathNode}
		if got := d.exprBounds(n, dc); !got.Empty() {
			t.Fatalf("op %d bounds=%v, want empty", op, got)
		}
		if d.exprAllows(n, dc, 2, 2) {
			t.Fatalf("op %d must allow nothing", op)
		}
	}

	noImg := &RasterDevice{emf: e}
	if got := noImg.exprBounds(pathNode, dc); !got.Empty() {
		t.Fatalf("nil img path bounds=%v, want empty", got)
	}
	if noImg.exprAllows(pathNode, dc, 5, 5) {
		t.Fatal("nil img must not report path pixels as allowed")
	}
}

func TestClipPathExprCacheInvalidation(t *testing.T) {
	_, e, _ := regionHarness(t, 40, 30, 1)
	dc := &e.dc
	dev := e.dev.(*RasterDevice)

	rects := clipRectsNode([]RectL{{2, 2, 8, 8}})
	dc.clipExpr = rects
	if !dev.inClip(3, 3) || dev.inClip(12, 3) {
		t.Fatal("identity world: unexpected coverage")
	}
	firstPtr := &dev.clipExprRects[rects][0]
	if dev.inClip(4, 4); &dev.clipExprRects[rects][0] != firstPtr {
		t.Fatal("unchanged DC rebuilt clipExprRects")
	}

	// Translating the world transform moves the logical rect node.
	dc.hasWorld = true
	dc.world = XForm{M11: 1, M12: 0, M21: 0, M22: 1, Dx: 10, Dy: 0}
	if dev.inClip(3, 3) || !dev.inClip(13, 3) {
		t.Fatalf("translated world: inClip(3,3)=%v inClip(13,3)=%v", dev.inClip(3, 3), dev.inClip(13, 3))
	}
	secondPtr := &dev.clipExprRects[rects][0]
	if secondPtr == firstPtr {
		t.Fatal("world change reused the stale clipExprRects backing array")
	}
	if got := dev.clipExprRects[rects]; len(got) != 1 || got[0] != image.Rect(12, 2, 18, 8) {
		t.Fatalf("translated cached rects=%v", got)
	}
	if got := dev.inClipBounds(); got != image.Rect(12, 2, 18, 8) {
		t.Fatalf("translated inClipBounds=%v", got)
	}

	// Changing only the camera-style fields invalidates as well.
	dc.world = XForm{M11: 1, M22: 1}
	if !dev.inClip(3, 3) || dev.inClip(13, 3) {
		t.Fatal("restored world: unexpected coverage")
	}
	thirdPtr := &dev.clipExprRects[rects][0]
	if thirdPtr == secondPtr {
		t.Fatal("world reset reused the stale clipExprRects backing array")
	}
	dc.windowOrg = PointL{X: 2, Y: 2}
	if !dev.inClip(1, 1) || !dev.inClip(3, 3) || dev.inClip(0-1, 1) || dev.inClip(6, 3) || dev.inClip(7, 7) {
		t.Fatalf("windowOrg shift: inClip(1,1)=%v (3,3)=%v (-1,1)=%v (6,3)=%v (7,7)=%v",
			dev.inClip(1, 1), dev.inClip(3, 3), dev.inClip(-1, 1), dev.inClip(6, 3), dev.inClip(7, 7))
	}
	if got := dev.clipExprRects[rects]; len(got) != 1 || got[0] != image.Rect(0, 0, 6, 6) {
		t.Fatalf("windowOrg cached rects=%v", got)
	}
	dc.windowOrg = PointL{}
	dc.viewExt = SizeL{CX: 2, CY: 2}
	if dev.inClip(3, 3) || !dev.inClip(5, 5) || dev.inClip(16, 5) {
		t.Fatalf("viewExt scale: inClip(3,3)=%v (5,5)=%v (16,5)=%v", dev.inClip(3, 3), dev.inClip(5, 5), dev.inClip(16, 5))
	}
	if got := dev.clipExprRects[rects]; len(got) != 1 || got[0] != image.Rect(4, 4, 16, 16) {
		t.Fatalf("viewExt cached rects=%v", got)
	}
	dc.viewExt = SizeL{CX: 1, CY: 1}
	dc.windowExt = SizeL{CX: 2, CY: 2}
	if !dev.inClip(1, 1) || !dev.inClip(3, 3) || dev.inClip(0, 0) || dev.inClip(4, 4) || dev.inClip(5, 5) {
		t.Fatalf("windowExt scale: inClip(0,0)=%v (1,1)=%v (3,3)=%v (4,4)=%v (5,5)=%v",
			dev.inClip(0, 0), dev.inClip(1, 1), dev.inClip(3, 3), dev.inClip(4, 4), dev.inClip(5, 5))
	}
	if got := dev.clipExprRects[rects]; len(got) != 1 || got[0] != image.Rect(1, 1, 4, 4) {
		t.Fatalf("windowExt cached rects=%v", got)
	}
	dc.windowExt = SizeL{CX: 1, CY: 1}
	dc.pixelScale = 2
	if dev.inClip(3, 3) || !dev.inClip(5, 5) || dev.inClip(16, 5) {
		t.Fatalf("pixelScale: inClip(3,3)=%v (5,5)=%v (16,5)=%v", dev.inClip(3, 3), dev.inClip(5, 5), dev.inClip(16, 5))
	}
	if got := dev.clipExprRects[rects]; len(got) != 1 || got[0] != image.Rect(4, 4, 16, 16) {
		t.Fatalf("pixelScale cached rects=%v", got)
	}
	dc.pixelScale = 1

	// Replacing the expression pointer must not reuse another node's entry.
	other := clipRectsNode([]RectL{{20, 10, 26, 14}})
	dc.clipExpr = other
	if dev.inClip(3, 3) || !dev.inClip(21, 11) {
		t.Fatalf("replaced expr: inClip(3,3)=%v inClip(21,11)=%v", dev.inClip(3, 3), dev.inClip(21, 11))
	}
	if len(dev.clipExprRects) != 1 {
		t.Fatalf("clipExprRects entries=%d, want 1 after replacement", len(dev.clipExprRects))
	}
	if got := dev.clipExprRects[other]; len(got) != 1 || got[0] != image.Rect(20, 10, 26, 14) {
		t.Fatalf("replacement cached rects=%v", got)
	}

	// Path masks are keyed by immutable node pointer and survive DC changes.
	pathNode := &clipNode{op: gdiClipPath, path: cptRegion([][]cptPt{cptRect(2, 2, 8, 8)}, false)}
	dc.clipExpr = pathNode
	if !dev.inClip(3, 3) || dev.inClip(9, 3) {
		t.Fatal("path snapshot: unexpected coverage")
	}
	mask := dev.clipMasks[pathNode]
	if mask == nil {
		t.Fatal("path mask not cached")
	}
	dc.hasWorld = true
	dc.world = XForm{M11: 1, M22: 1, Dx: 12, Dy: 5}
	if !dev.inClip(3, 3) || dev.inClip(15, 8) {
		t.Fatal("installed path snapshot must ignore later world changes")
	}
	if dev.clipMasks[pathNode] != mask {
		t.Fatal("path mask was rebuilt or dropped on a transform-only change")
	}
}

func TestClipPathExprDeviceClipQueries(t *testing.T) {
	e := clipHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
	dc := &e.dc
	img := cpxImg(20, 16)
	d := cpxDev(e, img)

	if !d.inClip(0, 0) || !d.inClip(19, 15) {
		t.Fatal("unbounded clip must allow all pixels")
	}
	if got := d.inClipBounds(); got != img.Bounds() {
		t.Fatalf("unbounded inClipBounds=%v", got)
	}
	if got := d.clipBounds(); got != img.Bounds() {
		t.Fatalf("unbounded clipBounds=%v", got)
	}

	rects := clipRectsNode([]RectL{{2, 3, 7, 5}, {10, 1, 14, 4}})
	dc.clipExpr = rects
	if got, want := d.inClipBounds(), image.Rect(2, 1, 14, 5); got != want {
		t.Fatalf("rects inClipBounds=%v, want %v", got, want)
	}
	if got := d.clipBounds(); got != image.Rect(2, 1, 14, 5) {
		t.Fatalf("rects clipBounds=%v", got)
	}
	if d.inClip(1, 1) || !d.inClip(2, 3) || d.inClip(7, 3) || !d.inClip(13, 3) {
		t.Fatal("rects inClip mismatch")
	}

	dc.clipExpr = &clipNode{op: gdiClipPath, path: cptRegion([][]cptPt{cptRect(4, 4, 12, 10)}, true)}
	want := cptOracle([][]cptPt{cptRect(4, 4, 12, 10)}, true, img.Bounds())
	cpxWalk(img.Bounds(), 1, func(x, y int) {
		if d.inClip(x, y) != want.at(x, y) {
			t.Fatalf("path inClip(%d,%d)=%v, want %v", x, y, d.inClip(x, y), want.at(x, y))
		}
	})
	if got := d.inClipBounds(); got != want.ink {
		t.Fatalf("path inClipBounds=%v, want %v", got, want.ink)
	}
	if got := d.clipBounds(); got != want.ink {
		t.Fatalf("path clipBounds=%v, want %v", got, want.ink)
	}

	dc.clipExpr = &clipNode{op: gdiClipPath, path: &clipPathRegion{evenOdd: true}}
	if d.inClip(8, 8) || !d.inClipBounds().Empty() || !d.clipBounds().Empty() {
		t.Fatalf("empty mask: inClip=%v bounds=%v clipBounds=%v", d.inClip(8, 8), d.inClipBounds(), d.clipBounds())
	}

	dc.clipExpr = rects
	d.clipOverride = []image.Rectangle{image.Rect(1, 1, 6, 6), image.Rect(12, 2, 18, 12)}
	for _, pt := range [][2]int{{0, 0}, {1, 1}, {2, 3}, {5, 4}, {6, 3}, {13, 3}, {17, 11}, {18, 3}, {13, 12}} {
		x, y := pt[0], pt[1]
		inOverride := (x >= 1 && x < 6 && y >= 1 && y < 6) || (x >= 12 && x < 18 && y >= 2 && y < 12)
		wantAllow := inOverride && d.exprAllows(rects, dc, x, y)
		if got := d.inClip(x, y); got != wantAllow {
			t.Fatalf("override inClip(%d,%d)=%v, want %v", x, y, got, wantAllow)
		}
	}
	// Override union is [1,1..18,12]; the bounded expression enclosure is [2,1..14,5].
	if got, want := d.clipBounds(), image.Rect(2, 1, 14, 5); got != want {
		t.Fatalf("override clipBounds=%v, want %v", got, want)
	}

	dc.clipExpr = nil
	if got, want := d.clipBounds(), image.Rect(1, 1, 18, 12); got != want {
		t.Fatalf("unbounded override clipBounds=%v, want %v", got, want)
	}
	if d.inClip(0, 0) || !d.inClip(3, 3) || !d.inClip(15, 5) {
		t.Fatal("unbounded override inClip mismatch")
	}
	d.clipOverride = []image.Rectangle{image.Rect(-5, -5, 3, 3), image.Rect(18, 14, 40, 40)}
	if got, want := d.clipBounds(), image.Rect(0, 0, 20, 16); got != want {
		t.Fatalf("clamped override clipBounds=%v, want %v", got, want)
	}

	noEMF := &RasterDevice{img: img}
	if !noEMF.inClip(0, 0) || noEMF.clipBounds() != img.Bounds() || noEMF.inClipBounds() != img.Bounds() {
		t.Fatal("nil emf must behave as unbounded over the image")
	}
	noImg := &RasterDevice{emf: e}
	if noImg.inClip(0, 0) || !noImg.clipBounds().Empty() || !noImg.inClipBounds().Empty() {
		t.Fatal("nil image must reject every pixel and return empty bounds")
	}
}

func TestClipPathExprDCCloneAndSaveRestore(t *testing.T) {
	e := clipHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
	dc := &e.dc
	pn := &clipNode{op: gdiClipPath, path: cptRegion([][]cptPt{cptRect(4, 4, 12, 10)}, true)}
	dc.clipExpr = &clipNode{op: gdiClipAnd,
		a: clipRectsNode([]RectL{{1, 1, 9, 9}}),
		b: pn,
	}
	dc.path.pts = []pathPoint{{P: PointL{10, 10}, Move: true}, {P: PointL{30, 10}}, {Close: true}}
	dc.path.widened = true
	dc.path.limit = 77
	dc.inPath = true

	cp := dc.clone()
	if cp.clipExpr == dc.clipExpr || cp.clipExpr.a == dc.clipExpr.a || cp.clipExpr.b == pn {
		t.Fatal("clone must deep-copy expression nodes")
	}
	if cp.clipExpr.b.op != gdiClipPath || cp.clipExpr.b.path != pn.path {
		t.Fatal("clone duplicated or dropped the immutable path snapshot")
	}
	if !cp.path.widened || cp.path.limit != 77 || len(cp.path.pts) != 3 || !cp.inPath {
		t.Fatalf("clone path state=%+v inPath=%v", cp.path, cp.inPath)
	}
	if &cp.path.pts[0] == &dc.path.pts[0] {
		t.Fatal("clone shared the path points backing array")
	}
	cp.path.pts[0].P.X = 999
	cp.path.widened = false
	cp.clipExpr.a.rects[0].Left = 888
	if dc.path.pts[0].P.X != 10 || !dc.path.widened || dc.clipExpr.a.rects[0].Left != 1 {
		t.Fatal("mutating the clone leaked into the original DC")
	}
	if cp.clipExpr.a.rects[0].Left != 888 || cp.clipExpr.op != gdiClipAnd || cp.clipExpr.a.op != gdiClipRects {
		t.Fatalf("clone expression corrupted: %+v", cp.clipExpr)
	}

	// SAVEDC/RESTOREDC round-trips the expression tree through playRecord.
	dev, e2, _ := regionHarness(t, 40, 30, 1)
	cpPlay(t, e2,
		rawRec(EMR_BEGINPATH, nil),
		crdMoveTo(PointL{6, 6}), crdLineTo(PointL{26, 6}), crdLineTo(PointL{26, 20}), crdLineTo(PointL{6, 20}),
		rawRec(EMR_ENDPATH, nil),
		clipSelectPathRec(uint32(RgnCopy)),
	)
	if e2.dc.clipExpr == nil || !dev.inClip(10, 10) || dev.inClip(2, 2) || dev.inClip(30, 10) {
		t.Fatalf("path clip not installed: expr=%+v", e2.dc.clipExpr)
	}
	savedExpr := e2.dc.clipExpr
	if savedMask := dev.clipMaskFor(savedExpr); savedMask == nil {
		t.Fatal("expected cached path mask")
	}
	cpPlay(t, e2,
		rawRec(EMR_SAVEDC, nil),
		clipRectRec(EMR_INTERSECTCLIPRECT, RectL{0, 0, 8, 8}),
	)
	if e2.dc.clipExpr == nil || e2.dc.clipExpr.op != gdiClipAnd || e2.dc.clipExpr.a != savedExpr {
		t.Fatalf("intersect did not wrap the path snapshot: %+v", e2.dc.clipExpr)
	}
	if dev.inClip(10, 10) || !dev.inClip(7, 7) || dev.inClip(12, 12) {
		t.Fatalf("intersected clip: (10,10)=%v (7,7)=%v (12,12)=%v", dev.inClip(10, 10), dev.inClip(7, 7), dev.inClip(12, 12))
	}
	cpPlay(t, e2, rawRec(EMR_RESTOREDC, bI32(-1)))
	if e2.dc.clipExpr == nil || e2.dc.clipExpr.op != gdiClipPath || !dev.inClip(20, 15) || dev.inClip(2, 2) {
		t.Fatalf("restore did not bring back the path clip: expr=%+v (20,15)=%v (2,2)=%v",
			e2.dc.clipExpr, dev.inClip(20, 15), dev.inClip(2, 2))
	}
	if e2.dc.clipExpr == savedExpr {
		t.Fatal("restored snapshot must own cloned expression nodes")
	}
	if len(e2.dc.stack) != 0 {
		t.Fatalf("stack depth=%d, want 0", len(e2.dc.stack))
	}
	cpPlay(t, e2, clipRectRec(EMR_INTERSECTCLIPRECT, RectL{0, 0, 30, 30}))
	if e2.dc.clipExpr == nil || e2.dc.clipExpr.op != gdiClipAnd || e2.dc.clipExpr.b.op != gdiClipRects {
		t.Fatalf("post-restore edit did not build on the restored tree: %+v", e2.dc.clipExpr)
	}
}

func TestClipPathExprLegacyCompatRecords(t *testing.T) {
	t.Run("empty copy clears expression and falls back to stale meta fields", func(t *testing.T) {
		e := clipHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
		meta := clipCanonical(t, []RectL{{1, 1, 6, 6}})
		e.dc.metaSet = true
		e.dc.metaClip = meta
		e.dc.clipExpr = clipRectsNode([]RectL{{0, 0, 4, 4}})
		if err := e.playRecord(EMR_EXTSELECTCLIPRGN, clipExtSelect(nil, uint32(RgnCopy), 0, 0)); err != nil {
			t.Fatalf("empty copy: %v", err)
		}
		if e.dc.clipExpr != nil || e.dc.clip != nil {
			t.Fatalf("empty copy left clipExpr=%p clip=%v", e.dc.clipExpr, e.dc.clip)
		}
		if !e.dc.metaSet || e.dc.metaClip != meta {
			t.Fatal("empty copy must leave legacy metaSet/metaClip untouched")
		}
		eff := effectiveClipNode(&e.dc)
		if eff == nil || eff.op != gdiClipRects || !clipSameRects(eff.rects, meta.rects) {
			t.Fatalf("effective clip after empty copy=%+v, want legacy meta rects %v", eff, meta.rects)
		}
		d := cpxDev(e, cpxImg(20, 20))
		if !d.inClip(3, 3) || d.inClip(10, 10) || d.inClip(0, 0) {
			t.Fatalf("post-copy coverage: (3,3)=%v (10,10)=%v (0,0)=%v", d.inClip(3, 3), d.inClip(10, 10), d.inClip(0, 0))
		}
		if got := d.inClipBounds(); got != image.Rect(1, 1, 6, 6) {
			t.Fatalf("post-copy inClipBounds=%v, want meta rect", got)
		}
		if got := d.clipBounds(); got != image.Rect(1, 1, 6, 6) {
			t.Fatalf("post-copy clipBounds=%v, want meta rect", got)
		}
	})

	t.Run("empty copy without meta restores unbounded clip", func(t *testing.T) {
		dev, e, img := regionHarness(t, 20, 20, 1)
		cpPlay(t, e,
			rawRec(EMR_BEGINPATH, nil),
			crdMoveTo(PointL{4, 4}), crdLineTo(PointL{12, 4}), crdLineTo(PointL{12, 12}), crdLineTo(PointL{4, 12}),
			rawRec(EMR_ENDPATH, nil),
			clipSelectPathRec(uint32(RgnCopy)),
		)
		if dev.inClip(2, 2) || !dev.inClip(6, 6) {
			t.Fatal("path clip not active before reset")
		}
		cpPlay(t, e, clipExtSelect(nil, uint32(RgnCopy), 0, 0))
		if e.dc.clipExpr != nil || e.dc.clip != nil || e.dc.metaSet || e.dc.metaClip != nil {
			t.Fatalf("reset left clipExpr=%p clip=%v metaSet=%v metaClip=%v", e.dc.clipExpr, e.dc.clip, e.dc.metaSet, e.dc.metaClip)
		}
		if !dev.inClip(2, 2) || !dev.inClip(18, 18) {
			t.Fatal("empty copy should restore the unbounded clip")
		}
		if dev.inClipBounds() != img.Bounds() || dev.clipBounds() != img.Bounds() {
			t.Fatalf("unbounded bounds: inClipBounds=%v clipBounds=%v", dev.inClipBounds(), dev.clipBounds())
		}
	})

	t.Run("setmetargn is a no-op under an expression", func(t *testing.T) {
		for _, withMeta := range []bool{false, true} {
			e := clipHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
			expr := &clipNode{op: gdiClipAnd, a: clipRectsNode([]RectL{{1, 1, 8, 8}}), b: &clipNode{op: gdiClipPath, path: cptRegion([][]cptPt{cptRect(2, 2, 6, 6)}, false)}}
			e.dc.clipExpr = expr
			if withMeta {
				e.dc.metaSet = true
				e.dc.metaClip = clipCanonical(t, []RectL{{0, 0, 15, 15}})
			}
			before := e.dc.clone()
			if err := e.playRecord(EMR_SETMETARGN, clipSetMetargnRec()); err != nil {
				t.Fatalf("meta=%v: SETMETARGN: %v", withMeta, err)
			}
			if e.dc.clipExpr != expr {
				t.Fatalf("meta=%v: clipExpr pointer changed", withMeta)
			}
			if !regionDCEqual(e.dc, before) {
				t.Fatalf("meta=%v: SETMETARGN changed DC state", withMeta)
			}
		}
	})

	t.Run("legacy setmetargn still moves clip into meta without an expression", func(t *testing.T) {
		e := clipHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
		clip := clipCanonical(t, []RectL{{2, 2, 10, 10}})
		e.dc.clip = clip
		if err := e.playRecord(EMR_SETMETARGN, clipSetMetargnRec()); err != nil {
			t.Fatalf("SETMETARGN: %v", err)
		}
		if e.dc.clipExpr != nil || e.dc.clip != nil || !e.dc.metaSet || e.dc.metaClip != clip {
			t.Fatalf("legacy SETMETARGN state: clipExpr=%p clip=%v metaSet=%v metaClip=%p", e.dc.clipExpr, e.dc.clip, e.dc.metaSet, e.dc.metaClip)
		}
	})
}
