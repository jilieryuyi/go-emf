package emf

import (
	"image/color"
	"math"
	"sort"
)

// PS_INSIDEFRAME（以及带此样式的几何/扩展笔）把闭合图形的笔迹画在边界内侧：
// 外轮廓仍贴合原边界，可见笔环厚度等于笔宽，画刷填充区每侧内缩一个笔宽。
// 实现方式：把轮廓 G 先按半个笔宽 hw 内缩，再用半径 hw 的圆头胶囊沿 G 描边；
// 这样 G 外扩 hw 得到原边界，G 内缩 hw 得到可见填充区。
// 参考实现只对椭圆、圆角矩形、弧/弦/扇形呈内描边语义，RECTANGLE/POLYGON16 仍为居中描边。
type insideFramePt struct{ X, Y float64 }

func (dc *deviceContext) insideFramePen() bool {
	p := dc.pen
	return p != nil && (p.style&PS_STYLE_MASK) == PS_INSIDEFRAME && dc.hasPen()
}

func (d *RasterDevice) insideFrameEnabled() bool {
	return d != nil && d.emf != nil && d.img != nil && d.emf.dc.insideFramePen()
}

func (d *RasterDevice) insideFramePenParams() (pc color.RGBA, hw float64) {
	dc := &d.emf.dc
	pc = dc.penColor()
	pw := dc.penWidth()
	if math.IsNaN(pw) || pw < 1 {
		pw = 1
	}
	return pc, pw / 2
}

// insideFrameEllipseGeom 把逻辑椭圆映射到设备坐标并返回中心与半轴（设备单位）。
// 设备映射按等比缩放/平移处理（世界变换旋转/斜切不作展开）。
func (d *RasterDevice) insideFrameEllipseGeom(r RectL) (cx, cy, rx, ry float64) {
	dc := &d.emf.dc
	l, t := float64(r.Left), float64(r.Top)
	rr, bb := float64(r.Right), float64(r.Bottom)
	cxL, cyL := (l+rr)/2, (t+bb)/2
	rxL, ryL := math.Abs(rr-l)/2, math.Abs(bb-t)/2
	cx, cy = dc.toDevice(cxL, cyL)
	ex, ey := dc.toDevice(cxL+rxL, cyL)
	fx, fy := dc.toDevice(cxL, cyL+ryL)
	rx = math.Hypot(ex-cx, ey-cy)
	ry = math.Hypot(fx-cx, fy-cy)
	return cx, cy, rx, ry
}

// insideFrameArcSweep 依据原包围盒中心与起止射线方向求逆时针/顺时针扫角。
func insideFrameArcSweep(r RectL, start, end PointL, arcDir uint32) (a0, sweep, dir float64, ok bool) {
	cxL := (float64(r.Left) + float64(r.Right)) / 2
	cyL := (float64(r.Top) + float64(r.Bottom)) / 2
	rxL := math.Abs(float64(r.Right)-float64(r.Left)) / 2
	ryL := math.Abs(float64(r.Bottom)-float64(r.Top)) / 2
	if rxL < 1e-9 || ryL < 1e-9 {
		return 0, 0, 0, false
	}
	a0 = math.Atan2((float64(start.Y)-cyL)/ryL, (float64(start.X)-cxL)/rxL)
	a1 := math.Atan2((float64(end.Y)-cyL)/ryL, (float64(end.X)-cxL)/rxL)
	if arcDir == AD_CLOCKWISE {
		dir = 1
		sweep = a1 - a0
	} else {
		dir = -1
		sweep = a0 - a1
	}
	for sweep <= 0 {
		sweep += 2 * math.Pi
	}
	if sweep > 2*math.Pi {
		sweep = 2 * math.Pi
	}
	return a0, sweep, dir, true
}

// insideFrameArcSegs 按弧长自适应采样，保证胶囊折线逼近误差远小于一个像素。
func insideFrameArcSegs(sweep, radius float64) int {
	if math.IsNaN(sweep) || math.IsNaN(radius) || sweep <= 0 {
		return 1
	}
	if radius < 0 {
		radius = 0
	}
	n := int(math.Ceil(sweep * radius / 0.35))
	if n < 8 {
		n = 8
	}
	if n > 8192 {
		n = 8192
	}
	return n
}

func insideFrameEllipsePoints(cx, cy, rx, ry, a0, sweep, dir float64, n int) []insideFramePt {
	if n < 1 {
		n = 1
	}
	pts := make([]insideFramePt, 0, n+1)
	for i := 0; i <= n; i++ {
		t := a0 + dir*sweep*float64(i)/float64(n)
		pts = append(pts, insideFramePt{X: cx + rx*math.Cos(t), Y: cy + ry*math.Sin(t)})
	}
	return pts
}

func insideFrameClampBox(minX, minY, maxX, maxY float64, w, h int) (int, int, int, int, bool) {
	for _, v := range []float64{minX, minY, maxX, maxY} {
		if math.IsNaN(v) {
			return 0, 0, 0, 0, false
		}
	}
	clamp := func(v, hi float64) float64 {
		if v < 0 {
			return 0
		}
		if v > hi {
			return hi
		}
		return v
	}
	ix0 := int(math.Floor(clamp(minX, float64(w))))
	iy0 := int(math.Floor(clamp(minY, float64(h))))
	ix1 := int(math.Ceil(clamp(maxX, float64(w))))
	iy1 := int(math.Ceil(clamp(maxY, float64(h))))
	if ix0 < 0 {
		ix0 = 0
	}
	if iy0 < 0 {
		iy0 = 0
	}
	if ix1 > w {
		ix1 = w
	}
	if iy1 > h {
		iy1 = h
	}
	if ix0 >= ix1 || iy0 >= iy1 {
		return 0, 0, 0, 0, false
	}
	return ix0, iy0, ix1, iy1, true
}

// fillInsideFramePred 用当前画刷/ROP2 填充满足 inside 的像素，语义与 fillSpanROP 一致。
func (d *RasterDevice) fillInsideFramePred(minX, minY, maxX, maxY float64, rop uint32, inside func(px, py float64) bool) {
	if d.img == nil || d.emf == nil || inside == nil {
		return
	}
	b := d.img.Bounds()
	ix0, iy0, ix1, iy1, ok := insideFrameClampBox(minX-float64(b.Min.X), minY-float64(b.Min.Y), maxX-float64(b.Min.X), maxY-float64(b.Min.Y), b.Dx(), b.Dy())
	if !ok {
		return
	}
	ix0 += b.Min.X
	ix1 += b.Min.X
	iy0 += b.Min.Y
	iy1 += b.Min.Y
	dc := &d.emf.dc
	for y := iy0; y < iy1; y++ {
		py := float64(y) + 0.5
		for x := ix0; x < ix1; x++ {
			if !inside(float64(x)+0.5, py) {
				continue
			}
			if !d.inClip(x, y) {
				continue
			}
			if patternBrush(dc.brush) {
				s := dc.brushSampleAt(x, y)
				if s.skip {
					continue
				}
				d.img.SetRGBA(x, y, paintBrushPixel(s, rop, d.img.RGBAAt(x, y)))
				continue
			}
			brush := dc.brushColorAt(x, y)
			if rop == R2_COPYPEN && dc.brush != nil {
				d.img.SetRGBA(x, y, brush)
				continue
			}
			dest := d.img.RGBAAt(x, y)
			d.img.SetRGBA(x, y, applyROP2(rop, brush, dest))
		}
	}
}

// fillInsideFramePolygon 以浮点顶点做扫描线填充（弦/扇形轮廓）。
func (d *RasterDevice) fillInsideFramePolygon(ring []insideFramePt, rop uint32) {
	if d.img == nil || d.emf == nil || len(ring) < 3 {
		return
	}
	type edge struct {
		xA, xB, yA, yB, lo, hi float64
		dir                    int
	}
	edges := make([]edge, 0, len(ring))
	minY, maxY := ring[0].Y, ring[0].Y
	for i, p := range ring {
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
		q := ring[(i+1)%len(ring)]
		if p.Y == q.Y {
			continue
		}
		lo, hi := p.Y, q.Y
		dir := 1
		if hi < lo {
			lo, hi = hi, lo
			dir = -1
		}
		edges = append(edges, edge{xA: p.X, xB: q.X, yA: p.Y, yB: q.Y, lo: lo, hi: hi, dir: dir})
	}
	if len(edges) == 0 {
		return
	}
	b := d.img.Bounds()
	y0 := int(math.Floor(math.Max(minY, float64(b.Min.Y))))
	y1 := int(math.Ceil(math.Min(maxY, float64(b.Max.Y))))
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	winding := d.emf.dc.polyFillMode == WINDING
	type crossing struct {
		x   float64
		dir int
	}
	crossings := make([]crossing, 0, len(edges))
	for y := y0; y < y1; y++ {
		yy := float64(y) + 0.5
		crossings = crossings[:0]
		for _, e := range edges {
			if yy < e.lo || yy >= e.hi {
				continue
			}
			t := (yy - e.yA) / (e.yB - e.yA)
			crossings = append(crossings, crossing{x: e.xA + t*(e.xB-e.xA), dir: e.dir})
		}
		sort.SliceStable(crossings, func(i, j int) bool { return crossings[i].x < crossings[j].x })
		if winding {
			w := 0
			for i := 0; i+1 < len(crossings); i++ {
				w += crossings[i].dir
				if w == 0 {
					continue
				}
				d.fillSpanROP(crossings[i].x, crossings[i+1].x, y, rop)
			}
		} else {
			for i := 0; i+1 < len(crossings); i += 2 {
				d.fillSpanROP(crossings[i].x, crossings[i+1].x, y, rop)
			}
		}
	}
}

// strokeInsideFramePolyline 以半径 hw 的圆头胶囊描边折线（closed 时闭合），
// 所有像素先汇总再按 ROP2 写入一次，避免重叠处被 XOR 等 ROP 重复作用。
func (d *RasterDevice) strokeInsideFramePolyline(pts []insideFramePt, closed bool, c color.RGBA, hw float64) {
	if d.img == nil || len(pts) == 0 || math.IsNaN(hw) || hw <= 0 {
		return
	}
	for _, p := range pts {
		if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) {
			return
		}
	}
	b := d.img.Bounds()
	minX, maxX := pts[0].X, pts[0].X
	minY, maxY := pts[0].Y, pts[0].Y
	for _, p := range pts[1:] {
		minX = math.Min(minX, p.X)
		maxX = math.Max(maxX, p.X)
		minY = math.Min(minY, p.Y)
		maxY = math.Max(maxY, p.Y)
	}
	minX -= hw
	maxX += hw
	minY -= hw
	maxY += hw
	ix0, iy0, ix1, iy1, ok := insideFrameClampBox(minX-float64(b.Min.X), minY-float64(b.Min.Y), maxX-float64(b.Min.X), maxY-float64(b.Min.Y), b.Dx(), b.Dy())
	if !ok {
		return
	}
	ix0 += b.Min.X
	ix1 += b.Min.X
	iy0 += b.Min.Y
	iy1 += b.Min.Y
	w, h := ix1-ix0, iy1-iy0
	mask := make([]bool, w*h)
	hw2 := hw * hw
	segs := len(pts) - 1
	if closed {
		segs = len(pts)
	}
	for i := 0; i < segs; i++ {
		a := pts[i]
		bb := pts[(i+1)%len(pts)]
		dx, dy := bb.X-a.X, bb.Y-a.Y
		l2 := dx*dx + dy*dy
		sMinX := math.Min(a.X, bb.X) - hw
		sMaxX := math.Max(a.X, bb.X) + hw
		sMinY := math.Min(a.Y, bb.Y) - hw
		sMaxY := math.Max(a.Y, bb.Y) + hw
		sx0 := int(math.Floor(math.Max(sMinX, float64(ix0))))
		sx1 := int(math.Ceil(math.Min(sMaxX, float64(ix1))))
		sy0 := int(math.Floor(math.Max(sMinY, float64(iy0))))
		sy1 := int(math.Ceil(math.Min(sMaxY, float64(iy1))))
		if sx0 < ix0 {
			sx0 = ix0
		}
		if sy0 < iy0 {
			sy0 = iy0
		}
		if sx1 > ix1 {
			sx1 = ix1
		}
		if sy1 > iy1 {
			sy1 = iy1
		}
		for y := sy0; y < sy1; y++ {
			py := float64(y) + 0.5
			row := (y - iy0) * w
			for x := sx0; x < sx1; x++ {
				if mask[row+x-ix0] {
					continue
				}
				px := float64(x) + 0.5
				t := 0.0
				if l2 > 0 && !math.IsInf(l2, 0) {
					t = ((px-a.X)*dx + (py-a.Y)*dy) / l2
					if t < 0 {
						t = 0
					} else if t > 1 {
						t = 1
					}
				}
				ddx := px - (a.X + t*dx)
				ddy := py - (a.Y + t*dy)
				if ddx*ddx+ddy*ddy <= hw2 {
					mask[row+x-ix0] = true
				}
			}
		}
	}
	for y := iy0; y < iy1; y++ {
		row := (y - iy0) * w
		for x := ix0; x < ix1; x++ {
			if mask[row+x-ix0] {
				d.plot(x, y, c)
			}
		}
	}
}

// insideFrameEllipse 处理内描边椭圆；fill 为 true 时只填画刷区，否则只画笔环。
func (d *RasterDevice) insideFrameEllipse(r RectL, fill, stroke bool) {
	if r.Empty() {
		return
	}
	dc := &d.emf.dc
	pc, hw := d.insideFramePenParams()
	cx, cy, rx, ry := d.insideFrameEllipseGeom(r)
	gx, gy := rx-hw, ry-hw
	if gx < 0 {
		gx = 0
	}
	if gy < 0 {
		gy = 0
	}
	if fill && dc.hasBrush() && gx > 0 && gy > 0 {
		rop := dc.rop2
		if rop == 0 {
			rop = R2_COPYPEN
		}
		igx, igy := 1/gx, 1/gy
		d.fillInsideFramePred(cx-gx, cy-gy, cx+gx, cy+gy, rop, func(px, py float64) bool {
			dx := (px - cx) * igx
			dy := (py - cy) * igy
			return dx*dx+dy*dy <= 1
		})
	}
	if stroke {
		n := insideFrameArcSegs(2*math.Pi, math.Max(gx, gy))
		pts := make([]insideFramePt, 0, n)
		for i := 0; i < n; i++ {
			t := 2 * math.Pi * float64(i) / float64(n)
			pts = append(pts, insideFramePt{X: cx + gx*math.Cos(t), Y: cy + gy*math.Sin(t)})
		}
		if n < 12 {
			n = 12
			pts = pts[:0]
			for i := 0; i < n; i++ {
				t := 2 * math.Pi * float64(i) / float64(n)
				pts = append(pts, insideFramePt{X: cx + gx*math.Cos(t), Y: cy + gy*math.Sin(t)})
			}
		}
		d.strokeInsideFramePolyline(pts, true, pc, hw)
	}
}

type insideFrameRR struct {
	x0, y0, x1, y1 float64
	rx, ry         float64
}

func (d *RasterDevice) insideFrameRoundRectGeom(r RectL, corner SizeL) insideFrameRR {
	dc := &d.emf.dc
	l, t := float64(r.Left), float64(r.Top)
	rr, bb := float64(r.Right), float64(r.Bottom)
	wL, hL := rr-l, bb-t
	rxL := math.Abs(float64(corner.CX)) / 2
	ryL := math.Abs(float64(corner.CY)) / 2
	if wL > 0 && rxL > wL/2 {
		rxL = wL / 2
	}
	if hL > 0 && ryL > hL/2 {
		ryL = hL / 2
	}
	ax, ay := dc.toDevice(l, t)
	bx, by := dc.toDevice(rr, bb)
	g := insideFrameRR{x0: math.Min(ax, bx), y0: math.Min(ay, by), x1: math.Max(ax, bx), y1: math.Max(ay, by)}
	cx, cy := dc.toDevice(l+wL/2, t+hL/2)
	ex, ey := dc.toDevice(l+wL/2+rxL, t+hL/2)
	fx, fy := dc.toDevice(l+wL/2, t+hL/2+ryL)
	g.rx = math.Hypot(ex-cx, ey-cy)
	g.ry = math.Hypot(fx-cx, fy-cy)
	return g
}

// inset 返回向四周内缩 hw 后的圆角矩形；半径同比收缩，退化时不小于 0。
func (g insideFrameRR) inset(hw float64) (insideFrameRR, bool) {
	out := insideFrameRR{x0: g.x0 + hw, y0: g.y0 + hw, x1: g.x1 - hw, y1: g.y1 - hw}
	if out.x1 <= out.x0 || out.y1 <= out.y0 {
		return out, false
	}
	out.rx = math.Max(g.rx-hw, 0)
	out.ry = math.Max(g.ry-hw, 0)
	if out.rx > (out.x1-out.x0)/2 {
		out.rx = (out.x1 - out.x0) / 2
	}
	if out.ry > (out.y1-out.y0)/2 {
		out.ry = (out.y1 - out.y0) / 2
	}
	return out, true
}

func insideFrameRRContains(g insideFrameRR, px, py float64) bool {
	if px < g.x0 || px > g.x1 || py < g.y0 || py > g.y1 {
		return false
	}
	rx, ry := g.rx, g.ry
	if rx <= 0 || ry <= 0 {
		return true
	}
	cx, cy := px, py
	if px < g.x0+rx {
		cx = g.x0 + rx
	} else if px > g.x1-rx {
		cx = g.x1 - rx
	} else {
		return true
	}
	if py < g.y0+ry {
		cy = g.y0 + ry
	} else if py > g.y1-ry {
		cy = g.y1 - ry
	} else {
		return true
	}
	dx := (px - cx) / rx
	dy := (py - cy) / ry
	return dx*dx+dy*dy <= 1
}

func insideFrameRRContour(g insideFrameRR) []insideFramePt {
	const minSegs = 8
	if g.x1 <= g.x0 || g.y1 <= g.y0 {
		return nil
	}
	rx, ry := g.rx, g.ry
	if rx > (g.x1-g.x0)/2 {
		rx = (g.x1 - g.x0) / 2
	}
	if ry > (g.y1-g.y0)/2 {
		ry = (g.y1 - g.y0) / 2
	}
	if rx <= 0 || ry <= 0 {
		return []insideFramePt{{X: g.x0, Y: g.y0}, {X: g.x1, Y: g.y0}, {X: g.x1, Y: g.y1}, {X: g.x0, Y: g.y1}}
	}
	segs := int(math.Ceil(math.Pi / 2 * math.Max(rx, ry) / 0.35))
	if segs < minSegs {
		segs = minSegs
	}
	if segs > 2048 {
		segs = 2048
	}
	out := make([]insideFramePt, 0, 4*segs)
	arc := func(cx, cy, a0, a1 float64) {
		for i := 0; i <= segs; i++ {
			t := a0 + (a1-a0)*float64(i)/float64(segs)
			out = append(out, insideFramePt{X: cx + rx*math.Cos(t), Y: cy + ry*math.Sin(t)})
		}
	}
	// 顺时针（Y 向下）：左上 → 右上 → 右下 → 左下
	arc(g.x1-rx, g.y0+ry, -math.Pi/2, 0)
	arc(g.x1-rx, g.y1-ry, 0, math.Pi/2)
	arc(g.x0+rx, g.y1-ry, math.Pi/2, math.Pi)
	arc(g.x0+rx, g.y0+ry, math.Pi, 3*math.Pi/2)
	return out
}

func (d *RasterDevice) insideFrameRoundRect(r RectL, corner SizeL, fill, stroke bool) {
	if r.Empty() {
		return
	}
	dc := &d.emf.dc
	pc, hw := d.insideFramePenParams()
	geom := d.insideFrameRoundRectGeom(r, corner)
	if fill && dc.hasBrush() {
		if g, ok := geom.inset(hw); ok {
			rop := dc.rop2
			if rop == 0 {
				rop = R2_COPYPEN
			}
			d.fillInsideFramePred(g.x0, g.y0, g.x1, g.y1, rop, func(px, py float64) bool {
				return insideFrameRRContains(g, px, py)
			})
		}
	}
	if stroke {
		g, ok := geom.inset(hw)
		if !ok {
			// 退化：沿原包围盒中心线描边（宽笔团块）。
			mx, my := (geom.x0+geom.x1)/2, (geom.y0+geom.y1)/2
			g = insideFrameRR{x0: mx, y0: my, x1: mx, y1: my}
		}
		if pts := insideFrameRRContour(g); len(pts) > 0 {
			d.strokeInsideFramePolyline(pts, true, pc, hw)
		}
	}
}

func (d *RasterDevice) drawArcInsideFrame(r RectL, start, end PointL, kind int) {
	dc := &d.emf.dc
	pc, hw := d.insideFramePenParams()
	cx, cy, rx, ry := d.insideFrameEllipseGeom(r)
	a0, sweep, dir, ok := insideFrameArcSweep(r, start, end, dc.arcDir)
	if !ok {
		return
	}
	gx, gy := rx-hw, ry-hw
	if gx < 0 {
		gx = 0
	}
	if gy < 0 {
		gy = 0
	}
	n := insideFrameArcSegs(sweep, math.Max(gx, gy))
	pts := insideFrameEllipsePoints(cx, cy, gx, gy, a0, sweep, dir, n)
	switch kind {
	case arcPie:
		ring := make([]insideFramePt, 0, len(pts)+1)
		ring = append(ring, insideFramePt{X: cx, Y: cy})
		ring = append(ring, pts...)
		ring = append(ring, insideFramePt{X: cx, Y: cy})
		if dc.hasBrush() {
			rop := dc.rop2
			if rop == 0 {
				rop = R2_COPYPEN
			}
			d.fillInsideFramePolygon(ring, rop)
		}
		d.strokeInsideFramePolyline(ring, false, pc, hw)
	case arcChord:
		if dc.hasBrush() {
			rop := dc.rop2
			if rop == 0 {
				rop = R2_COPYPEN
			}
			d.fillInsideFramePolygon(pts, rop)
		}
		d.strokeInsideFramePolyline(pts, true, pc, hw)
	default:
		d.strokeInsideFramePolyline(pts, false, pc, hw)
	}
}
