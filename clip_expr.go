package emf

import (
	"image"
	"math"
	"sort"
)

// gdiClipOp 标识裁剪表达式节点的种类。表达式不可变，作为 DC 裁剪状态的一部分
// 随 SAVEDC/RESTOREDC 一起快照；nil 节点表示无界（不裁剪）。
type gdiClipOp uint8

const (
	gdiClipUnbounded gdiClipOp = iota
	gdiClipRects
	gdiClipPath
	gdiClipAnd
	gdiClipOr
	gdiClipXor
	gdiClipDiff
)

// clipPathRegion 是 EMR_SELECTCLIPPATH 时刻把路径转为区域的设备空间快照：
// 环坐标为设备像素浮点值，已固化当时的 world/window/viewport/超采样变换，
// 之后修改 DC 变换不会改变裁剪几何。
type clipPathRegion struct {
	rings   [][]clipPoint
	evenOdd bool
}

type clipPoint struct{ X, Y float64 }

// clipNode 是裁剪表达式树。gdiClipRects 持有逻辑坐标矩形（沿用矩形裁剪随
// 当前 DC 变换映射到设备的语义）；gdiClipPath 持有设备空间路径快照。
type clipNode struct {
	op    gdiClipOp
	rects []RectL
	path  *clipPathRegion
	a, b  *clipNode
}

func (n *clipNode) clone() *clipNode {
	if n == nil {
		return nil
	}
	cp := *n
	if n.rects != nil {
		cp.rects = append([]RectL(nil), n.rects...)
	}
	// path 指向只读快照，可在快照之间共享。
	cp.a = n.a.clone()
	cp.b = n.b.clone()
	return &cp
}

func clipRectsNode(rects []RectL) *clipNode {
	return &clipNode{op: gdiClipRects, rects: append([]RectL(nil), rects...)}
}

// effectiveClipNode 返回当前 DC 有效裁剪的表达式表示。dc.clipExpr 非 nil 时
// 它是完整结果，旧字段 clip/metaClip 已被清空；否则由旧矩形状态派生：
// 未设置元区域时取 clip，已设置元区域时取 meta∩clip（nil 表示无界）。
func effectiveClipNode(dc *deviceContext) *clipNode {
	if dc.clipExpr != nil {
		return dc.clipExpr
	}
	metaActive := dc.metaSet && dc.metaClip != nil
	switch {
	case metaActive && dc.clip != nil:
		return &clipNode{op: gdiClipAnd, a: clipRectsNode(dc.metaClip.rects), b: clipRectsNode(dc.clip.rects)}
	case metaActive:
		return clipRectsNode(dc.metaClip.rects)
	case dc.clip != nil:
		return clipRectsNode(dc.clip.rects)
	}
	return nil
}

// pathClipRegion 把路径的逻辑环经当前 DC 变换映射为设备空间浮点环。
func (dc *deviceContext) pathClipRegion(polys [][]PointL, evenOdd bool) *clipPathRegion {
	reg := &clipPathRegion{evenOdd: evenOdd}
	for _, poly := range polys {
		if len(poly) < 3 {
			continue
		}
		ring := make([]clipPoint, len(poly))
		for i, p := range poly {
			x, y := dc.toDevice(float64(p.X), float64(p.Y))
			ring[i] = clipPoint{X: x, Y: y}
		}
		reg.rings = append(reg.rings, ring)
	}
	return reg
}

// clipMask 是设备像素位图：像素 (x,y) 在掩码内当且仅当像素中心
// (x+0.5, y+0.5) 落在路径区域内。ink 是置位像素的紧包围盒。
type clipMask struct {
	bounds image.Rectangle
	stride int
	bits   []uint64
	ink    image.Rectangle
}

func (m *clipMask) at(x, y int) bool {
	if m == nil || m.stride == 0 || !image.Pt(x, y).In(m.bounds) {
		return false
	}
	row := y - m.bounds.Min.Y
	col := x - m.bounds.Min.X
	return m.bits[row*m.stride+(col>>6)]&(uint64(1)<<uint(col&63)) != 0
}

// fillRowSpan 置位第 y 行的半开区间 [x0,x1)，调用方保证其落在 bounds 内。
func (m *clipMask) fillRowSpan(y, x0, x1 int) {
	if x0 >= x1 {
		return
	}
	if m.ink.Empty() {
		m.ink = image.Rect(x0, y, x1, y+1)
	} else {
		if x0 < m.ink.Min.X {
			m.ink.Min.X = x0
		}
		if x1 > m.ink.Max.X {
			m.ink.Max.X = x1
		}
		if y < m.ink.Min.Y {
			m.ink.Min.Y = y
		}
		if y+1 > m.ink.Max.Y {
			m.ink.Max.Y = y + 1
		}
	}
	row := y - m.bounds.Min.Y
	for x := x0; x < x1; x++ {
		col := x - m.bounds.Min.X
		m.bits[row*m.stride+(col>>6)] |= uint64(1) << uint(col&63)
	}
}

// rasterizeClipPath 以像素中心采样把设备空间路径快照栅格化为掩码。
// 填充规则与 fillRingsScanMode 一致：ALTERNATE 全局两两配对交点，
// WINDING 累计有向环绕数非零处填充；边的 y 区间为半开 [lo,hi)。
func rasterizeClipPath(p *clipPathRegion, imgBounds image.Rectangle) *clipMask {
	empty := &clipMask{}
	if p == nil || imgBounds.Empty() || len(p.rings) == 0 {
		return empty
	}
	type pathEdge struct {
		xA, yA, xB, yB float64
		lo, hi         float64
		dir            int
	}
	var edges []pathEdge
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, ring := range p.rings {
		n := len(ring)
		if n < 3 {
			continue
		}
		for _, pt := range ring {
			if math.IsNaN(pt.X) || math.IsNaN(pt.Y) || math.IsInf(pt.X, 0) || math.IsInf(pt.Y, 0) {
				return empty
			}
			minX, maxX = math.Min(minX, pt.X), math.Max(maxX, pt.X)
			minY, maxY = math.Min(minY, pt.Y), math.Max(maxY, pt.Y)
		}
		for i := 0; i < n; i++ {
			a, b := ring[i], ring[(i+1)%n]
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
			edges = append(edges, pathEdge{xA: a.X, yA: a.Y, xB: b.X, yB: b.Y, lo: lo, hi: hi, dir: dir})
		}
	}
	if len(edges) == 0 {
		return empty
	}
	bounds := devicePixelBounds(minX, minY, maxX, maxY, imgBounds)
	if bounds.Empty() {
		return empty
	}
	m := &clipMask{bounds: bounds, stride: (bounds.Dx() + 63) / 64}
	m.bits = make([]uint64, m.stride*bounds.Dy())
	type crossing struct {
		x   float64
		dir int
	}
	crossings := make([]crossing, 0, len(edges))
	// pixelCeil 返回满足像素中心 x+0.5 >= v 的最小 x 并夹到 bounds。
	pixelCeil := func(v float64) int {
		v -= 0.5
		if v <= float64(bounds.Min.X) {
			return bounds.Min.X
		}
		if v >= float64(bounds.Max.X) {
			return bounds.Max.X
		}
		return int(math.Ceil(v))
	}
	emit := func(xa, xb float64, y int) {
		if xb < xa {
			xa, xb = xb, xa
		}
		if math.IsNaN(xa) || math.IsNaN(xb) {
			return
		}
		x0, x1 := pixelCeil(xa), pixelCeil(xb)
		if x0 < x1 {
			m.fillRowSpan(y, x0, x1)
		}
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		yy := float64(y) + 0.5
		crossings = crossings[:0]
		for _, e := range edges {
			if yy < e.lo || yy >= e.hi {
				continue
			}
			t := (yy - e.yA) / (e.yB - e.yA)
			crossings = append(crossings, crossing{x: e.xA + t*(e.xB-e.xA), dir: e.dir})
		}
		if len(crossings) < 2 {
			continue
		}
		sort.SliceStable(crossings, func(i, j int) bool { return crossings[i].x < crossings[j].x })
		if p.evenOdd {
			for i := 0; i+1 < len(crossings); i += 2 {
				emit(crossings[i].x, crossings[i+1].x, y)
			}
			continue
		}
		winding := 0
		for i := 0; i+1 < len(crossings); i++ {
			winding += crossings[i].dir
			if winding == 0 {
				continue
			}
			emit(crossings[i].x, crossings[i+1].x, y)
		}
	}
	if m.ink.Empty() {
		return empty
	}
	return m
}

// clipMaskFor 返回路径裁剪节点的设备掩码；节点不可变，同一指针只栅格化一次。
func (d *RasterDevice) clipMaskFor(n *clipNode) *clipMask {
	if d.img == nil || n == nil || n.path == nil {
		return nil
	}
	if m, ok := d.clipMasks[n]; ok {
		return m
	}
	m := rasterizeClipPath(n.path, d.img.Bounds())
	if d.clipMasks == nil {
		d.clipMasks = make(map[*clipNode]*clipMask)
	}
	d.clipMasks[n] = m
	return m
}

// exprAllows 按表达式递归判定设备像素是否在裁剪内。
func (d *RasterDevice) exprAllows(n *clipNode, dc *deviceContext, x, y int) bool {
	if n == nil {
		return true
	}
	switch n.op {
	case gdiClipRects:
		rs, ok := d.clipExprRects[n]
		if !ok {
			rs = make([]image.Rectangle, 0, len(n.rects))
			for _, rc := range n.rects {
				if b := deviceCoverBounds(dc, rc, d.img.Bounds()); !b.Empty() {
					rs = append(rs, b)
				}
			}
			if d.clipExprRects == nil {
				d.clipExprRects = make(map[*clipNode][]image.Rectangle)
			}
			d.clipExprRects[n] = rs
		}
		for _, r := range rs {
			if x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y {
				return true
			}
		}
		return false
	case gdiClipPath:
		return d.clipMaskFor(n).at(x, y)
	case gdiClipAnd:
		return d.exprAllows(n.a, dc, x, y) && d.exprAllows(n.b, dc, x, y)
	case gdiClipOr:
		return d.exprAllows(n.a, dc, x, y) || d.exprAllows(n.b, dc, x, y)
	case gdiClipXor:
		return d.exprAllows(n.a, dc, x, y) != d.exprAllows(n.b, dc, x, y)
	case gdiClipDiff:
		return d.exprAllows(n.a, dc, x, y) && !d.exprAllows(n.b, dc, x, y)
	}
	return false
}

// offsetClipNode 平移表达式裁剪所持有的逻辑矩形（INTERSECT/EXCLUDE/EXTSELECT
// 存入的矩形），与旧矩形模型一样偏移量作用于逻辑坐标，随后仍随当前 DC 变换
// 映射到设备。设备空间路径快照按 GDI 语义不随 OFFSETCLIPRGN 移动。
// 坐标溢出 int32 时报错且不修改原树。
func offsetClipNode(n *clipNode, dx, dy int32) (*clipNode, error) {
	if n == nil {
		return nil, nil
	}
	cp := *n
	cp.a, cp.b = nil, nil
	if n.op == gdiClipRects {
		cp.rects = make([]RectL, len(n.rects))
		for i, r := range n.rects {
			nx0, ny0 := int64(r.Left)+int64(dx), int64(r.Top)+int64(dy)
			nx1, ny1 := int64(r.Right)+int64(dx), int64(r.Bottom)+int64(dy)
			if nx0 < math.MinInt32 || nx0 > math.MaxInt32 || nx1 < math.MinInt32 || nx1 > math.MaxInt32 ||
				ny0 < math.MinInt32 || ny0 > math.MaxInt32 || ny1 < math.MinInt32 || ny1 > math.MaxInt32 {
				return nil, ErrResourceLimit
			}
			cp.rects[i] = RectL{Left: int32(nx0), Top: int32(ny0), Right: int32(nx1), Bottom: int32(ny1)}
		}
		return &cp, nil
	}
	if n.a != nil {
		a, err := offsetClipNode(n.a, dx, dy)
		if err != nil {
			return nil, err
		}
		cp.a = a
	}
	if n.b != nil {
		b, err := offsetClipNode(n.b, dx, dy)
		if err != nil {
			return nil, err
		}
		cp.b = b
	}
	return &cp, nil
}

// exprBounds 返回表达式裁剪的整数包围盒估计（夹在图像范围内）。
func (d *RasterDevice) exprBounds(n *clipNode, dc *deviceContext) image.Rectangle {
	if n == nil {
		return d.img.Bounds()
	}
	switch n.op {
	case gdiClipRects:
		var r image.Rectangle
		first := true
		for _, rc := range n.rects {
			cur := deviceCoverBounds(dc, rc, d.img.Bounds())
			if cur.Empty() {
				continue
			}
			if first {
				r, first = cur, false
			} else {
				r = r.Union(cur)
			}
		}
		return r
	case gdiClipPath:
		m := d.clipMaskFor(n)
		if m == nil {
			return image.Rectangle{}
		}
		return m.ink
	case gdiClipAnd:
		return d.exprBounds(n.a, dc).Intersect(d.exprBounds(n.b, dc))
	case gdiClipOr, gdiClipXor:
		return d.exprBounds(n.a, dc).Union(d.exprBounds(n.b, dc))
	case gdiClipDiff:
		return d.exprBounds(n.a, dc)
	}
	return image.Rectangle{}
}
