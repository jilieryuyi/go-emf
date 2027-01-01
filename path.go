package emf

type pathPoint struct {
	P     PointL
	C1    PointL // cubic control 1 (when Curve)
	C2    PointL // cubic control 2 (when Curve)
	Move  bool
	Close bool
	Curve bool
}

type pathBuffer struct {
	pts []pathPoint
	// limit 为最大点数（0 表示不限制）。超出后追加操作会被忽略。
	limit int
	// widened 标记当前点集由 EMR_WIDENPATH 生成：每段是独立重叠的闭合四边形，
	// 它们并集的填充必须按非零环绕规则求并，不能按 ALTERNATE 的全局奇偶配对。
	widened bool
}

func (p *pathBuffer) reset() {
	p.pts = p.pts[:0]
	p.widened = false
}

func (p *pathBuffer) full() bool {
	return p.limit > 0 && len(p.pts) >= p.limit
}

// clearWidened 在向路径追加新的绘制操作时撤销加宽点集标记。
func (p *pathBuffer) clearWidened() {
	p.widened = false
}

func (p *pathBuffer) moveTo(pt PointL) {
	p.widened = false
	if p.full() {
		return
	}
	p.pts = append(p.pts, pathPoint{P: pt, Move: true})
}

func (p *pathBuffer) lineTo(pt PointL) {
	p.widened = false
	if p.full() {
		return
	}
	p.pts = append(p.pts, pathPoint{P: pt})
}

func (p *pathBuffer) curveTo(c1, c2, end PointL) {
	p.widened = false
	if p.full() {
		return
	}
	p.pts = append(p.pts, pathPoint{P: end, C1: c1, C2: c2, Curve: true})
}

func (p *pathBuffer) closeFigure() {
	if len(p.pts) == 0 {
		return
	}
	p.widened = false
	if p.full() {
		return
	}
	p.pts = append(p.pts, pathPoint{Close: true})
}

// appendFigure 追加一个由点列组成的 GDI 路径 figure：首个点开启新子路径，
// 其余点依次连线，closed 为真时闭合。首尾重复的末点会被去重。
func (p *pathBuffer) appendFigure(pts []PointL, closed bool) {
	if len(pts) == 0 {
		return
	}
	if closed {
		for len(pts) > 1 && pts[len(pts)-1] == pts[0] {
			pts = pts[:len(pts)-1]
		}
	}
	p.moveTo(pts[0])
	for _, q := range pts[1:] {
		p.lineTo(q)
	}
	if closed {
		p.closeFigure()
	}
}

func (p *pathBuffer) polygons() [][]PointL {
	if len(p.pts) == 0 {
		return nil
	}
	var polys [][]PointL
	var cur []PointL
	for _, pt := range p.pts {
		if pt.Close {
			if len(cur) >= 3 {
				polys = append(polys, cur)
			}
			cur = nil
			continue
		}
		if pt.Move && len(cur) > 0 {
			if len(cur) >= 3 {
				polys = append(polys, cur)
			}
			cur = nil
		}
		if pt.Curve {
			// Flatten cubic for polygon fill approximation.
			if len(cur) == 0 {
				cur = append(cur, pt.C1) // shouldn't happen often
			}
			start := cur[len(cur)-1]
			cur = append(cur, flattenCubic(start, pt.C1, pt.C2, pt.P)...)
			continue
		}
		cur = append(cur, pt.P)
	}
	if len(cur) >= 3 {
		polys = append(polys, cur)
	}
	return polys
}

func flattenCubic(p0, p1, p2, p3 PointL) []PointL {
	const n = 8
	out := make([]PointL, 0, n)
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		x := u*u*u*float64(p0.X) + 3*u*u*t*float64(p1.X) + 3*u*t*t*float64(p2.X) + t*t*t*float64(p3.X)
		y := u*u*u*float64(p0.Y) + 3*u*u*t*float64(p1.Y) + 3*u*t*t*float64(p2.Y) + t*t*t*float64(p3.Y)
		out = append(out, PointL{X: int32(x + 0.5), Y: int32(y + 0.5)})
	}
	return out
}

func (p *pathBuffer) lineSegments() [][2]PointL {
	if len(p.pts) < 2 {
		return nil
	}
	var segs [][2]PointL
	var cur, start PointL
	started := false
	for _, pt := range p.pts {
		if pt.Close {
			if started && cur != start {
				segs = append(segs, [2]PointL{cur, start})
			}
			cur = start
			continue
		}
		if pt.Move || !started {
			cur = pt.P
			start = pt.P
			started = true
			continue
		}
		if pt.Curve {
			flat := flattenCubic(cur, pt.C1, pt.C2, pt.P)
			prev := cur
			for _, q := range flat {
				segs = append(segs, [2]PointL{prev, q})
				prev = q
			}
			cur = pt.P
			continue
		}
		segs = append(segs, [2]PointL{cur, pt.P})
		cur = pt.P
	}
	return segs
}
