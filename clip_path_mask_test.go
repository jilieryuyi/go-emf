package emf

import (
	"image"
	"math"
	"sort"
	"testing"
)

// cptPt 是独立 oracle 使用的设备空间浮点顶点，不复用生产栅格化代码。
type cptPt struct{ X, Y float64 }

type cptMask struct {
	bounds image.Rectangle
	stride int
	set    map[[2]int]bool
	ink    image.Rectangle
}

func (w *cptMask) at(x, y int) bool {
	return w != nil && w.set[[2]int{x, y}]
}

func cptBounds(minX, minY, maxX, maxY float64, img image.Rectangle) image.Rectangle {
	if img.Empty() {
		return image.Rectangle{}
	}
	cl := func(v float64, lo, hi int) int {
		if v <= float64(lo) {
			return lo
		}
		if v >= float64(hi) {
			return hi
		}
		return int(math.Ceil(v))
	}
	return image.Rect(
		cl(minX-0.5, img.Min.X, img.Max.X),
		cl(minY-0.5, img.Min.Y, img.Max.Y),
		cl(maxX-0.5, img.Min.X, img.Max.X),
		cl(maxY-0.5, img.Min.Y, img.Max.Y),
	)
}

// cptOracle 用像素中心采样独立计算路径区域覆盖的设备像素集合。
func cptOracle(rings [][]cptPt, evenOdd bool, img image.Rectangle) *cptMask {
	out := &cptMask{set: map[[2]int]bool{}}
	if len(rings) == 0 || img.Empty() {
		return out
	}
	var valid [][]cptPt
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, r := range rings {
		if len(r) < 3 {
			continue
		}
		for _, p := range r {
			if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) {
				return out
			}
			minX, maxX = math.Min(minX, p.X), math.Max(maxX, p.X)
			minY, maxY = math.Min(minY, p.Y), math.Max(maxY, p.Y)
		}
		valid = append(valid, r)
	}
	if len(valid) == 0 {
		return out
	}
	type edge struct {
		ax, ay, bx, by float64
		lo, hi         float64
		dir            int
	}
	var edges []edge
	for _, r := range valid {
		n := len(r)
		for i := 0; i < n; i++ {
			a, b := r[i], r[(i+1)%n]
			if a.Y == b.Y {
				continue
			}
			lo, hi := a.Y, b.Y
			if lo > hi {
				lo, hi = hi, lo
			}
			dir := 1
			if b.Y < a.Y {
				dir = -1
			}
			edges = append(edges, edge{ax: a.X, ay: a.Y, bx: b.X, by: b.Y, lo: lo, hi: hi, dir: dir})
		}
	}
	if len(edges) == 0 {
		return out
	}
	b := cptBounds(minX, minY, maxX, maxY, img)
	if b.Empty() {
		return out
	}
	out.bounds = b
	out.stride = (b.Dx() + 63) / 64
	type cross struct {
		x   float64
		dir int
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		yy := float64(y) + 0.5
		var cs []cross
		for _, e := range edges {
			if yy < e.lo || yy >= e.hi {
				continue
			}
			t := (yy - e.ay) / (e.by - e.ay)
			cs = append(cs, cross{x: e.ax + t*(e.bx-e.ax), dir: e.dir})
		}
		if len(cs) < 2 {
			continue
		}
		sort.SliceStable(cs, func(i, j int) bool { return cs[i].x < cs[j].x })
		var ivs [][2]float64
		if evenOdd {
			for i := 0; i+1 < len(cs); i += 2 {
				ivs = append(ivs, [2]float64{cs[i].x, cs[i+1].x})
			}
		} else {
			level := 0
			for i := 0; i+1 < len(cs); i++ {
				level += cs[i].dir
				if level != 0 {
					ivs = append(ivs, [2]float64{cs[i].x, cs[i+1].x})
				}
			}
		}
		for x := b.Min.X; x < b.Max.X; x++ {
			xc := float64(x) + 0.5
			for _, iv := range ivs {
				lo, hi := iv[0], iv[1]
				if hi < lo {
					lo, hi = hi, lo
				}
				if xc >= lo && xc < hi {
					out.set[[2]int{x, y}] = true
					break
				}
			}
		}
	}
	for k := range out.set {
		r := image.Rect(k[0], k[1], k[0]+1, k[1]+1)
		if out.ink.Empty() {
			out.ink = r
		} else {
			out.ink = out.ink.Union(r)
		}
	}
	return out
}

func cptRegion(rings [][]cptPt, evenOdd bool) *clipPathRegion {
	reg := &clipPathRegion{evenOdd: evenOdd}
	for _, r := range rings {
		row := make([]clipPoint, len(r))
		for i, p := range r {
			row[i] = clipPoint{X: p.X, Y: p.Y}
		}
		reg.rings = append(reg.rings, row)
	}
	return reg
}

func cptNeedEmptyMask(t *testing.T, label string, m *clipMask) {
	t.Helper()
	if m == nil {
		t.Fatalf("%s: mask is nil", label)
	}
	if !m.bounds.Empty() {
		t.Fatalf("%s: bounds=%v, want empty", label, m.bounds)
	}
	if m.stride != 0 {
		t.Fatalf("%s: stride=%d, want 0", label, m.stride)
	}
	if !m.ink.Empty() {
		t.Fatalf("%s: ink=%v, want empty", label, m.ink)
	}
	if len(m.bits) != 0 {
		t.Fatalf("%s: len(bits)=%d, want 0", label, len(m.bits))
	}
	for y := -2; y < 42; y++ {
		for x := -2; x < 175; x++ {
			if m.at(x, y) {
				t.Fatalf("%s: at(%d,%d)=true, want false", label, x, y)
			}
		}
	}
}

func cptCheckMask(t *testing.T, label string, rings [][]cptPt, evenOdd bool, imgBounds image.Rectangle) *cptMask {
	t.Helper()
	want := cptOracle(rings, evenOdd, imgBounds)
	m := rasterizeClipPath(cptRegion(rings, evenOdd), imgBounds)
	if len(want.set) == 0 {
		cptNeedEmptyMask(t, label, m)
		return want
	}
	if m.bounds != want.bounds {
		t.Fatalf("%s: bounds=%v, want %v", label, m.bounds, want.bounds)
	}
	if m.stride != want.stride {
		t.Fatalf("%s: stride=%d, want %d", label, m.stride, want.stride)
	}
	if m.ink != want.ink {
		t.Fatalf("%s: ink=%v, want %v", label, m.ink, want.ink)
	}
	if len(m.bits) != m.stride*m.bounds.Dy() {
		t.Fatalf("%s: len(bits)=%d, want %d", label, len(m.bits), m.stride*m.bounds.Dy())
	}
	b := m.bounds.Inset(-2)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if got, want := m.at(x, y), want.at(x, y); got != want {
				t.Fatalf("%s: at(%d,%d)=%v, want %v (bounds=%v ink=%v)", label, x, y, got, want, m.bounds, m.ink)
			}
		}
	}
	return want
}

func cptRect(x0, y0, x1, y1 float64) []cptPt {
	return []cptPt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
}

func TestClipPathMaskBitIndexing(t *testing.T) {
	m := &clipMask{bounds: image.Rect(0, 0, 130, 2), stride: 3, bits: make([]uint64, 6)}
	m.bits[0] = 1<<0 | 1<<63 // (0,0) (63,0)
	m.bits[1] = 1<<0 | 1<<1  // (64,0) (65,0)
	m.bits[2] = 1<<0 | 1<<1  // (128,0) (129,0)
	m.bits[3] = 1 << 0       // (0,1)
	m.bits[4] = 1 << 0       // (64,1)
	m.bits[5] = 1 << 1       // (129,1)
	set := map[[2]int]bool{
		{0, 0}: true, {63, 0}: true, {64, 0}: true, {65, 0}: true, {128, 0}: true, {129, 0}: true,
		{0, 1}: true, {64, 1}: true, {129, 1}: true,
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 130; x++ {
			if got, want := m.at(x, y), set[[2]int{x, y}]; got != want {
				t.Fatalf("at(%d,%d)=%v, want %v", x, y, got, want)
			}
		}
	}
	for _, p := range [][2]int{{-1, 0}, {130, 0}, {0, -1}, {0, 2}, {129, 2}, {130, 1}, {63, 1}} {
		if m.at(p[0], p[1]) {
			t.Fatalf("out-of-range at(%d,%d)=true", p[0], p[1])
		}
	}
	if (*clipMask)(nil).at(0, 0) {
		t.Fatal("nil mask accepted a pixel")
	}
	if (&clipMask{}).at(0, 0) {
		t.Fatal("empty mask accepted a pixel")
	}

	// 非零 Min 的 bounds：列号必须相对 bounds.Min.X 计算，而不是直接用 x。
	// 宽度 64 恰好一个 word，行号直接决定 word 下标。
	off := &clipMask{bounds: image.Rect(10, 5, 74, 7), stride: 1, bits: make([]uint64, 2)}
	off.bits[0] = 1<<0 | 1<<63 // (10,5) (73,5)
	off.bits[1] = 1<<0 | 1<<63 // (10,6) (73,6)
	for y := 4; y < 8; y++ {
		for x := 9; x < 77; x++ {
			want := (x == 10 || x == 73) && (y == 5 || y == 6)
			if got := off.at(x, y); got != want {
				t.Fatalf("offset at(%d,%d)=%v, want %v", x, y, got, want)
			}
		}
	}
}

func TestClipPathMaskGeometry(t *testing.T) {
	images := []struct {
		name string
		b    image.Rectangle
	}{
		{"wide", image.Rect(0, 0, 150, 40)},
		{"offset", image.Rect(10, 5, 170, 45)},
		{"tall", image.Rect(0, 0, 130, 130)},
	}
	cases := []struct {
		name  string
		rings [][]cptPt
	}{
		{"integer rect", [][]cptPt{cptRect(10, 8, 40, 12)}},
		{"fractional rect", [][]cptPt{cptRect(10.3, 8.2, 40.7, 12.6)}},
		{"triangle", [][]cptPt{{{5, 5}, {70, 5}, {35, 30}}}},
		{"star", [][]cptPt{{{13, 3}, {17, 19}, {5, 9}, {21, 9}, {9, 19}}}},
		{"word boundary 62..67", [][]cptPt{cptRect(62.2, 3.2, 67.8, 9.4)}},
		{"word boundary 127..131", [][]cptPt{cptRect(127.2, 3.2, 131.8, 9.4)}},
		{"row 61..66", [][]cptPt{cptRect(20.2, 61.2, 70.8, 66.7)}},
		{"ring plus hole", [][]cptPt{cptRect(15, 10, 80, 35), cptRect(25.5, 15.5, 60.5, 28.5)}},
		{"two disjoint rings", [][]cptPt{cptRect(15, 10, 40, 35), cptRect(50, 10, 80, 35)}},
		{"ring plus short ring", [][]cptPt{cptRect(15, 10, 80, 35), {{20, 20}, {30, 20}}}},
		{"concave L", [][]cptPt{{{10, 10}, {80, 10}, {80, 20}, {20, 20}, {20, 35}, {10, 35}}}},
		{"clipped by image", [][]cptPt{cptRect(-20, -10, 300, 200)}},
		{"partly outside image", [][]cptPt{cptRect(-15.5, 20.5, 30.25, 60.75)}},
		{"diamond", [][]cptPt{{{75, 2}, {140, 20.5}, {75, 38}, {11, 20.5}}}},
	}
	for _, im := range images {
		for _, tc := range cases {
			for _, evenOdd := range []bool{true, false} {
				label := tc.name
				if evenOdd {
					label += "/evenodd"
				} else {
					label += "/winding"
				}
				t.Run(im.name+"/"+label, func(t *testing.T) {
					cptCheckMask(t, label, tc.rings, evenOdd, im.b)
				})
			}
		}
	}

	// 五角星中心：奇偶规则挖空，非零环绕填实。
	star := [][]cptPt{{{13, 3}, {17, 19}, {5, 9}, {21, 9}, {9, 19}}}
	img := image.Rect(0, 0, 30, 25)
	eo := cptCheckMask(t, "star evenodd", star, true, img)
	wo := cptCheckMask(t, "star winding", star, false, img)
	if eo.at(12, 9) || !wo.at(12, 9) {
		t.Fatalf("star centre evenodd=%v winding=%v, want false/true", eo.at(12, 9), wo.at(12, 9))
	}
}

func TestClipPathMaskDegenerate(t *testing.T) {
	img := image.Rect(0, 0, 150, 40)
	valid := cptRect(10, 8, 40, 12)
	nan := math.NaN()
	inf := math.Inf(1)

	cases := []struct {
		name  string
		rings [][]cptPt
		img   image.Rectangle
	}{
		{"nil rings", nil, img},
		{"empty rings", [][]cptPt{}, img},
		{"empty image bounds", [][]cptPt{valid}, image.Rect(0, 0, 0, 10)},
		{"zero image bounds", [][]cptPt{valid}, image.Rectangle{}},
		{"only short rings", [][]cptPt{{{1, 1}, {5, 5}}, {{2, 2}}}, img},
		{"only two-point ring", [][]cptPt{{{1, 1}, {2, 2}}}, img},
		{"horizontal only", [][]cptPt{{{5, 5}, {30, 5}, {60, 5}}}, img},
		{"out of image", [][]cptPt{cptRect(200, 100, 260, 140)}, img},
		{"out of image negative", [][]cptPt{cptRect(-60, -50, -10, -5)}, img},
		{"single point ring out of image", [][]cptPt{{{200, 10}, {210, 10}, {220, 10}}}, img},
		{"nan x", [][]cptPt{{{nan, 8}, {40, 8}, {40, 12}, {10, 12}}}, img},
		{"nan y", [][]cptPt{{{10, 8}, {nan, 8}, {40, 12}, {10, 12}}}, img},
		{"positive inf", [][]cptPt{{{10, 8}, {inf, 8}, {40, 12}, {10, 12}}}, img},
		{"negative inf", [][]cptPt{{{10, 8}, {40, 8}, {40, 12}, {10, -inf}}}, img},
		{"valid ring then nan ring", [][]cptPt{valid, {{nan, 20}, {40, 20}, {40, 30}, {10, 30}}}, img},
		{"cancelling rings", [][]cptPt{cptRect(10, 8, 40, 12), {{10, 8}, {10, 12}, {40, 12}, {40, 8}}}, img},
	}
	for _, tc := range cases {
		for _, evenOdd := range []bool{true, false} {
			name := tc.name + "/winding"
			if evenOdd {
				name = tc.name + "/evenodd"
			}
			t.Run(name, func(t *testing.T) {
				// oracle 与实现都不应 panic，且结果一致：异常/退化输入均为空掩码。
				_ = cptCheckMask(t, name, tc.rings, evenOdd, tc.img)
				m := rasterizeClipPath(cptRegion(tc.rings, evenOdd), tc.img)
				cptNeedEmptyMask(t, name, m)
			})
		}
	}
	m := rasterizeClipPath(nil, img)
	cptNeedEmptyMask(t, "nil region", m)

	// 退化环（<3 点）不参与构建边，其中的非有限坐标被忽略，不影响有效环。
	shortNaN := cptRegion([][]cptPt{{{nan, 20}, {40, 20}}}, true)
	if len(shortNaN.rings) != 1 {
		t.Fatalf("region rings=%d", len(shortNaN.rings))
	}
	shortMask := rasterizeClipPath(shortNaN, img)
	cptNeedEmptyMask(t, "short nan ring only", shortMask)
	_ = cptCheckMask(t, "valid plus short nan", [][]cptPt{valid, {{nan, 20}, {40, 20}}}, true, img)
}

func TestClipPathMaskCache(t *testing.T) {
	// clipMaskFor 的早退：无图像、空节点、无路径快照。
	if m := (&RasterDevice{}).clipMaskFor(&clipNode{op: gdiClipPath, path: &clipPathRegion{}}); m != nil {
		t.Fatal("nil image returned a mask")
	}
	d := &RasterDevice{img: image.NewRGBA(image.Rect(0, 0, 10, 10))}
	if m := d.clipMaskFor(nil); m != nil {
		t.Fatal("nil node returned a mask")
	}
	if m := d.clipMaskFor(&clipNode{op: gdiClipPath}); m != nil {
		t.Fatal("nil path returned a mask")
	}
	if len(d.clipMasks) != 0 {
		t.Fatalf("nil inputs populated cache: %d entries", len(d.clipMasks))
	}
	if m := d.clipMaskFor(&clipNode{op: gdiClipRects, rects: []RectL{{0, 0, 5, 5}}}); m != nil {
		t.Fatal("non-path node returned a mask")
	}

	dev, e, _ := regionHarness(t, 40, 40, 1)
	node := &clipNode{op: gdiClipPath, path: e.dc.pathClipRegion([][]PointL{{{2, 2}, {20, 2}, {20, 20}, {2, 20}}}, true)}
	if dev.clipMasks != nil {
		t.Fatal("harness should start with a lazy, nil mask cache")
	}
	m1 := dev.clipMaskFor(node)
	m2 := dev.clipMaskFor(node)
	if m1 == nil || m1 != m2 {
		t.Fatalf("same node returned different masks: %p vs %p", m1, m2)
	}
	if len(dev.clipMasks) != 1 {
		t.Fatalf("mask cache entries=%d, want 1", len(dev.clipMasks))
	}
	if !m1.at(10, 10) || m1.at(1, 1) {
		t.Fatalf("mask values wrong: at(10,10)=%v at(1,1)=%v", m1.at(10, 10), m1.at(1, 1))
	}
	// 不同节点（即使几何相同）各占一条缓存。
	other := &clipNode{op: gdiClipPath, path: node.path}
	_ = dev.clipMaskFor(other)
	if len(dev.clipMasks) != 2 {
		t.Fatalf("mask cache entries=%d, want 2", len(dev.clipMasks))
	}

	// beginPlayback 必须清空所有设备裁剪缓存。
	dev.clipRects = []image.Rectangle{image.Rect(0, 0, 1, 1)}
	dev.clipExprRects = map[*clipNode][]image.Rectangle{node: {image.Rect(0, 0, 1, 1)}}
	dev.beginPlayback(e)
	if dev.clipMasks != nil || dev.clipExprRects != nil || dev.clipRects != nil {
		t.Fatalf("beginPlayback left caches: masks=%d exprRects=%d rects=%d", len(dev.clipMasks), len(dev.clipExprRects), len(dev.clipRects))
	}
}
