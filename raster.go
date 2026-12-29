package emf

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

// RasterDevice renders EMF playback into an RGBA image.
type RasterDevice struct {
	emf  *EMF
	img  *image.RGBA
	maxW float64
	maxH float64
	// ssScale：超采样倍率（RenderToImage 用 2 再下采样以减轻斜线阶梯毛刺）。
	ssScale float64

	clipSrc   *regionObj
	clipRects []image.Rectangle
}

func NewRasterDevice(maxW, maxH float64) *RasterDevice {
	if maxW <= 0 {
		maxW = 2048
	}
	if maxH <= 0 {
		maxH = 2048
	}
	return &RasterDevice{maxW: maxW, maxH: maxH, ssScale: 1}
}

func (d *RasterDevice) Image() image.Image { return d.img }

// clampLoop 把像素循环区间夹到图像边界，避免极端坐标导致遍历巨大区间。
// 返回值已保证 [x0,x1)、[y0,y1) 落在 b 内（或为空区间）。
func clampLoop(x0, y0, x1, y1 int, b image.Rectangle) (int, int, int, int) {
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	if x1 < x0 {
		x1 = x0
	}
	if y1 < y0 {
		y1 = y0
	}
	return x0, y0, x1, y1
}

func (d *RasterDevice) setMaxSize(w, h float64) {
	if w > 0 {
		d.maxW = w
	}
	if h > 0 {
		d.maxH = h
	}
}

func (d *RasterDevice) beginPlayback(e *EMF) {
	d.emf = e
	w, h := e.OutputSize(d.maxW, d.maxH)
	ss := d.ssScale
	if ss < 1 {
		ss = 1
	}
	// 与 dc.pixelScale 同步：逻辑→设备坐标放大，位图亦放大（再由 RenderToImage 收缩）。
	e.dc.pixelScale = ss
	d.img = image.NewRGBA(image.Rect(0, 0, int(math.Round(float64(w)*ss)), int(math.Round(float64(h)*ss))))
	draw.Draw(d.img, d.img.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	d.clipSrc = nil
	d.clipRects = nil
}

func (d *RasterDevice) endPlayback() {}

// inClip 报告设备像素 (x,y) 是否落在当前裁剪区域内。
func (d *RasterDevice) inClip(x, y int) bool {
	if d.emf == nil || d.emf.dc.clip == nil {
		return true
	}
	if d.clipSrc != d.emf.dc.clip {
		d.clipSrc = d.emf.dc.clip
		d.clipRects = d.clipRects[:0]
		for _, rc := range d.emf.dc.clip.rects {
			x1, y1 := d.emf.dc.toDevice(float64(rc.Left), float64(rc.Top))
			x2, y2 := d.emf.dc.toDevice(float64(rc.Right), float64(rc.Bottom))
			r := image.Rect(int(math.Min(x1, x2)), int(math.Min(y1, y2)),
				int(math.Max(x1, x2)), int(math.Max(y1, y2)))
			if !r.Empty() {
				d.clipRects = append(d.clipRects, r)
			}
		}
	}
	for _, r := range d.clipRects {
		if x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y {
			return true
		}
	}
	return false
}

// clipBounds 返回设备空间的裁剪包围盒（无裁剪时返回 img 边界）。
func (d *RasterDevice) clipBounds() image.Rectangle {
	b := d.img.Bounds()
	if d.emf == nil || d.emf.dc.clip == nil {
		return b
	}
	r := image.Rectangle{}
	first := true
	for _, rc := range d.emf.dc.clip.rects {
		x1, y1 := d.emf.dc.toDevice(float64(rc.Left), float64(rc.Top))
		x2, y2 := d.emf.dc.toDevice(float64(rc.Right), float64(rc.Bottom))
		cur := image.Rect(int(math.Floor(math.Min(x1, x2))), int(math.Floor(math.Min(y1, y2))),
			int(math.Ceil(math.Max(x1, x2))), int(math.Ceil(math.Max(y1, y2))))
		if first {
			r = cur
			first = false
		} else {
			r = r.Union(cur)
		}
	}
	if first {
		return image.Rectangle{}
	}
	return r.Intersect(b)
}

func (d *RasterDevice) setPixel(x, y int, c color.RGBA) {
	if d.img == nil {
		return
	}
	if !image.Pt(x, y).In(d.img.Bounds()) || !d.inClip(x, y) {
		return
	}
	if c.A == 0 {
		c.A = 255
	}
	d.img.SetRGBA(x, y, c)
}

// plot 按当前 ROP2 写入画笔/画刷颜色（尊重裁剪）。
func (d *RasterDevice) plot(x, y int, c color.RGBA) {
	if d.img == nil || !image.Pt(x, y).In(d.img.Bounds()) || !d.inClip(x, y) {
		return
	}
	rop := d.emf.dc.rop2
	if rop == 0 {
		rop = R2_COPYPEN
	}
	if rop == R2_COPYPEN {
		d.img.SetRGBA(x, y, color.RGBA{R: c.R, G: c.G, B: c.B, A: 255})
		return
	}
	d.img.SetRGBA(x, y, applyROP2(rop, c, d.img.RGBAAt(x, y)))
}

func (d *RasterDevice) mapPoints(pts []PointL) []PointL {
	out := make([]PointL, len(pts))
	for i, p := range pts {
		x, y := d.emf.dc.toDevicePoint(p)
		out[i] = PointL{X: int32(x), Y: int32(y)}
	}
	return out
}

func (d *RasterDevice) fillPolygon(points []PointL) {
	if d.img == nil || len(points) < 3 {
		return
	}
	pts := d.mapPoints(points)
	// MS-EMF EMR_POLYGON / FillPath：按 PolyFillMode（ALTERNATE/WINDING）填充任意多边形。
	d.fillPolygonScan(pts)
}

// fillPolygonScan 扫描线填充：交点配对遵循 dc.polyFillMode（MS-EMF EMR_SETPOLYFILLMODE）。
func (d *RasterDevice) fillPolygonScan(pts []PointL) {
	if len(pts) < 3 {
		return
	}
	// 显式闭合，避免末边缺失。
	if pts[0].X != pts[len(pts)-1].X || pts[0].Y != pts[len(pts)-1].Y {
		pts = append(pts, pts[0])
	}
	minY, maxY := pts[0].Y, pts[0].Y
	for _, p := range pts[1:] {
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	b := d.img.Bounds()
	y0 := int(math.Floor(float64(minY)))
	y1 := int(math.Ceil(float64(maxY)))
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	winding := d.emf.dc.polyFillMode == WINDING
	rop := d.emf.dc.rop2
	if rop == 0 {
		rop = R2_COPYPEN
	}
	n := len(pts)
	for y := y0; y < y1; y++ {
		yy := float64(y) + 0.5
		var xs []float64
		var winds []int // 边方向：+1 向下，-1 向上（WINDING）
		for i := 0; i < n-1; i++ {
			yA := float64(pts[i].Y)
			yB := float64(pts[i+1].Y)
			if yA == yB {
				continue // 水平边不产生扫描交点
			}
			lo, hi := yA, yB
			if lo > hi {
				lo, hi = hi, lo
			}
			// 半开区间 [lo, hi)，避免顶点重复计入
			if yy < lo || yy >= hi {
				continue
			}
			t := (yy - yA) / (yB - yA)
			x := float64(pts[i].X) + t*(float64(pts[i+1].X)-float64(pts[i].X))
			xs = append(xs, x)
			if yB > yA {
				winds = append(winds, 1)
			} else {
				winds = append(winds, -1)
			}
		}
		// 按 x 排序，同步 winds
		for i := 0; i < len(xs); i++ {
			for j := i + 1; j < len(xs); j++ {
				if xs[j] < xs[i] {
					xs[i], xs[j] = xs[j], xs[i]
					winds[i], winds[j] = winds[j], winds[i]
				}
			}
		}
		if winding {
			w := 0
			for i := 0; i < len(xs)-1; i++ {
				w += winds[i]
				if w == 0 {
					continue
				}
				d.fillSpanROP(xs[i], xs[i+1], y, rop)
			}
		} else {
			// ALTERNATE：奇偶配对
			for i := 0; i+1 < len(xs); i += 2 {
				d.fillSpanROP(xs[i], xs[i+1], y, rop)
			}
		}
	}
}

func (d *RasterDevice) fillSpanROP(x0, x1 float64, y int, rop uint32) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	ix0 := int(math.Floor(x0))
	ix1 := int(math.Ceil(x1))
	b := d.img.Bounds()
	if y < b.Min.Y || y >= b.Max.Y {
		return
	}
	if ix0 < b.Min.X {
		ix0 = b.Min.X
	}
	if ix1 > b.Max.X {
		ix1 = b.Max.X
	}
	for x := ix0; x < ix1; x++ {
		if !d.inClip(x, y) {
			continue
		}
		brush := d.emf.dc.brushColorAt(x, y)
		if rop == R2_COPYPEN && d.emf.dc.brush != nil && d.emf.dc.brush.pattern == nil {
			d.img.SetRGBA(x, y, brush)
			continue
		}
		dest := d.img.RGBAAt(x, y)
		d.img.SetRGBA(x, y, applyROP2(rop, brush, dest))
	}
}

func (d *RasterDevice) strokeLine(x1, y1, x2, y2 float64, c color.RGBA, width float64) {
	if d.img == nil {
		return
	}
	if width < 1 {
		width = 1
	}
	dx := x2 - x1
	dy := y2 - y1
	length := math.Hypot(dx, dy)
	if length < 1e-6 {
		hw := width / 2
		d.fillRectF(x1-hw, y1-hw, x1+hw, y1+hw, c)
		return
	}
	// MS-EMF 几何笔描边：线宽沿法向展开。
	nx := -dy / length
	ny := dx / length
	hw := width / 2
	qx1, qy1 := x1+nx*hw, y1+ny*hw
	qx2, qy2 := x1-nx*hw, y1-ny*hw
	qx3, qy3 := x2-nx*hw, y2-ny*hw
	qx4, qy4 := x2+nx*hw, y2+ny*hw
	d.plotTriangle(qx1, qy1, qx2, qy2, qx3, qy3, c)
	d.plotTriangle(qx1, qy1, qx3, qy3, qx4, qy4, c)
	// 端点方帽（线宽通常≤数像素；避免节段接缝缺口）
	d.fillRectF(x1-hw, y1-hw, x1+hw, y1+hw, c)
	d.fillRectF(x2-hw, y2-hw, x2+hw, y2+hw, c)
}

func (d *RasterDevice) strokePolyline(points []PointL) {
	if d.img == nil || len(points) < 2 || d.emf == nil || !d.emf.dc.hasPen() {
		return
	}
	pts := d.mapPoints(points)
	pc := d.emf.dc.penColor()
	pw := d.emf.dc.penWidth()
	for i := 1; i < len(pts); i++ {
		d.strokeLine(
			float64(pts[i-1].X), float64(pts[i-1].Y),
			float64(pts[i].X), float64(pts[i].Y),
			pc, pw,
		)
	}
}

func (d *RasterDevice) fillRect(r RectL) {
	x1, y1 := d.emf.dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := d.emf.dc.toDevice(float64(r.Right), float64(r.Bottom))
	// MS-EMF EMR_BITBLT/PATCOPY（无源 PatBlt）：当前画刷为 EMR_CREATEDIBPATTERNBRUSHPT
	// 时须按图案平铺，不能只用 LogBrush.Color。
	if d.emf.dc.brush != nil && d.emf.dc.brush.pattern != nil {
		d.fillRectPattern(x1, y1, x2, y2)
		return
	}
	d.fillRectBrushROP(x1, y1, x2, y2)
}

// fillRectBrushROP 按当前 ROP2 用画刷色填充矩形。
func (d *RasterDevice) fillRectBrushROP(x1, y1, x2, y2 float64) {
	if d.img == nil {
		return
	}
	c := d.emf.dc.brushColor()
	rop := d.emf.dc.rop2
	if rop == 0 {
		rop = R2_COPYPEN
	}
	if rop == R2_COPYPEN {
		d.fillRectF(x1, y1, x2, y2, c)
		return
	}
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	ix1, iy1 := int(math.Floor(x1)), int(math.Floor(y1))
	ix2, iy2 := int(math.Ceil(x2)), int(math.Ceil(y2))
	b := d.img.Bounds()
	ix1, iy1, ix2, iy2 = clampLoop(ix1, iy1, ix2, iy2, b)
	for y := iy1; y < iy2; y++ {
		for x := ix1; x < ix2; x++ {
			if !d.inClip(x, y) {
				continue
			}
			d.img.SetRGBA(x, y, applyROP2(rop, c, d.img.RGBAAt(x, y)))
		}
	}
}

func (d *RasterDevice) fillRectPattern(x1, y1, x2, y2 float64) {
	if d.img == nil {
		return
	}
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	ix1, iy1 := int(math.Floor(x1)), int(math.Floor(y1))
	ix2, iy2 := int(math.Ceil(x2)), int(math.Ceil(y2))
	b := d.img.Bounds()
	rop := d.emf.dc.rop2
	if rop == 0 {
		rop = R2_COPYPEN
	}
	ix1, iy1, ix2, iy2 = clampLoop(ix1, iy1, ix2, iy2, b)
	for y := iy1; y < iy2; y++ {
		for x := ix1; x < ix2; x++ {
			if !d.inClip(x, y) {
				continue
			}
			c := d.emf.dc.brushColorAt(x, y)
			if rop == R2_COPYPEN {
				d.img.SetRGBA(x, y, c)
				continue
			}
			d.img.SetRGBA(x, y, applyROP2(rop, c, d.img.RGBAAt(x, y)))
		}
	}
}

func (d *RasterDevice) fillRectSolid(r RectL, c color.RGBA) {
	x1, y1 := d.emf.dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := d.emf.dc.toDevice(float64(r.Right), float64(r.Bottom))
	d.fillRectF(x1, y1, x2, y2, c)
}

func (d *RasterDevice) invertRect(r RectL) {
	d.mapRectPixels(r, func(px color.RGBA) color.RGBA {
		return color.RGBA{R: 255 - px.R, G: 255 - px.G, B: 255 - px.B, A: px.A}
	})
}

func (d *RasterDevice) xorRect(r RectL, c color.RGBA) {
	d.mapRectPixels(r, func(px color.RGBA) color.RGBA {
		return color.RGBA{R: px.R ^ c.R, G: px.G ^ c.G, B: px.B ^ c.B, A: px.A}
	})
}

func (d *RasterDevice) mapRectPixels(r RectL, fn func(color.RGBA) color.RGBA) {
	if d.img == nil || fn == nil {
		return
	}
	x1, y1 := d.emf.dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := d.emf.dc.toDevice(float64(r.Right), float64(r.Bottom))
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	ix1, iy1 := int(math.Floor(x1)), int(math.Floor(y1))
	ix2, iy2 := int(math.Ceil(x2)), int(math.Ceil(y2))
	b := d.img.Bounds()
	ix1, iy1, ix2, iy2 = clampLoop(ix1, iy1, ix2, iy2, b)
	for y := iy1; y < iy2; y++ {
		for x := ix1; x < ix2; x++ {
			if !d.inClip(x, y) {
				continue
			}
			d.img.SetRGBA(x, y, fn(d.img.RGBAAt(x, y)))
		}
	}
}

func (d *RasterDevice) strokeRect(r RectL) {
	if d.img == nil || d.emf == nil || !d.emf.dc.hasPen() {
		return
	}
	x1, y1 := d.emf.dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := d.emf.dc.toDevice(float64(r.Right), float64(r.Bottom))
	pc := d.emf.dc.penColor()
	pw := d.emf.dc.penWidth()
	d.strokeLine(x1, y1, x2, y1, pc, pw)
	d.strokeLine(x2, y1, x2, y2, pc, pw)
	d.strokeLine(x2, y2, x1, y2, pc, pw)
	d.strokeLine(x1, y2, x1, y1, pc, pw)
}

// ellipsePolygon 用多边形逼近椭圆（逻辑坐标）。
func ellipsePolygon(r RectL, segs int) []PointL {
	if segs < 8 {
		segs = 8
	}
	return ellipseArc(r, 0, 2*math.Pi, segs)
}

// maxArcSegs 限制圆弧/椭圆离散化段数，防止恶意参数导致超大分配。
const maxArcSegs = 4096

func ellipseArc(r RectL, a0, a1 float64, segs int) []PointL {
	if segs < 1 {
		segs = 1
	}
	if segs > maxArcSegs {
		segs = maxArcSegs
	}
	cx := (float64(r.Left) + float64(r.Right)) / 2
	cy := (float64(r.Top) + float64(r.Bottom)) / 2
	rx := math.Abs(float64(r.Right)-float64(r.Left)) / 2
	ry := math.Abs(float64(r.Bottom)-float64(r.Top)) / 2
	out := make([]PointL, 0, segs+1)
	for i := 0; i <= segs; i++ {
		t := a0 + (a1-a0)*float64(i)/float64(segs)
		out = append(out, PointL{
			X: roundClamp(cx + rx*math.Cos(t)),
			Y: roundClamp(cy + ry*math.Sin(t)),
		})
	}
	return out
}

func (d *RasterDevice) fillEllipse(r RectL) {
	if d.img == nil || r.Empty() {
		return
	}
	d.fillPolygon(ellipsePolygon(r, 72))
}

func (d *RasterDevice) strokeEllipse(r RectL) {
	if d.img == nil || r.Empty() {
		return
	}
	d.strokePolyline(ellipsePolygon(r, 72))
}

// roundRectPolygon 生成圆角矩形多边形（逻辑坐标）。
func roundRectPolygon(r RectL, corner SizeL) []PointL {
	x := float64(r.Left)
	y := float64(r.Top)
	w := float64(r.Right - r.Left)
	h := float64(r.Bottom - r.Top)
	rx := math.Abs(float64(corner.CX)) / 2
	ry := math.Abs(float64(corner.CY)) / 2
	if rx > w/2 {
		rx = w / 2
	}
	if ry > h/2 {
		ry = h / 2
	}
	if rx <= 0 || ry <= 0 {
		return []PointL{
			{X: r.Left, Y: r.Top},
			{X: r.Right, Y: r.Top},
			{X: r.Right, Y: r.Bottom},
			{X: r.Left, Y: r.Bottom},
		}
	}
	const segs = 12
	var out []PointL
	cornerArc := func(cx, cy, a0, a1 float64) {
		for i := 0; i <= segs; i++ {
			t := a0 + (a1-a0)*float64(i)/float64(segs)
			out = append(out, PointL{
				X: int32(math.Round(cx + rx*math.Cos(t))),
				Y: int32(math.Round(cy + ry*math.Sin(t))),
			})
		}
	}
	// 顺时针（Y 向下）：左上 → 右上 → 右下 → 左下
	cornerArc(x+w-rx, y+ry, -math.Pi/2, 0)
	cornerArc(x+w-rx, y+h-ry, 0, math.Pi/2)
	cornerArc(x+rx, y+h-ry, math.Pi/2, math.Pi)
	cornerArc(x+rx, y+ry, math.Pi, 3*math.Pi/2)
	out = append(out, out[0])
	return out
}

func (d *RasterDevice) fillRoundRect(r RectL, corner SizeL) {
	if d.img == nil || r.Empty() {
		return
	}
	d.fillPolygon(roundRectPolygon(r, corner))
}

func (d *RasterDevice) strokeRoundRect(r RectL, corner SizeL) {
	if d.img == nil || r.Empty() {
		return
	}
	d.strokePolyline(roundRectPolygon(r, corner))
}

func (d *RasterDevice) drawArc(r RectL, start, end PointL, kind int) {
	if d == nil || d.emf == nil || d.img == nil {
		return
	}
	dc := &d.emf.dc
	pts := sampleArcPoints(r, start, end, dc.arcDir)
	switch kind {
	case arcPie:
		c := PointL{X: roundClamp((float64(r.Left) + float64(r.Right)) / 2), Y: roundClamp((float64(r.Top) + float64(r.Bottom)) / 2)}
		ring := make([]PointL, 0, len(pts)+2)
		ring = append(ring, c)
		ring = append(ring, pts...)
		ring = append(ring, c)
		if dc.hasBrush() {
			d.fillPolygon(ring)
		}
		if dc.hasPen() {
			d.strokePolyline(ring)
		}
	case arcChord:
		if dc.hasBrush() {
			d.fillPolygon(pts)
		}
		if dc.hasPen() && len(pts) > 1 {
			ring := append(append([]PointL(nil), pts...), pts[0])
			d.strokePolyline(ring)
		}
	default:
		if dc.hasPen() {
			d.strokePolyline(pts)
		}
	}
}

func (d *RasterDevice) strokeBezier(points []PointL) {
	if len(points) < 4 {
		return
	}
	flat := []PointL{points[0]}
	cur := points[0]
	for i := 1; i+2 < len(points); i += 3 {
		flat = append(flat, flattenCubic(cur, points[i], points[i+1], points[i+2])...)
		cur = points[i+2]
	}
	d.strokePolyline(flat)
}

// floodFill paints the connected region containing start using the current
// brush, brush origin and ROP2, without altering them. areaColor selects the
// region according to mode (BORDER surrounds it; SURFACE is its interior).
//
// This is a raster approximation, not a Windows GDI compatibility oracle:
//   - connectivity is four-directional; matching compares all RGBA channels
//     against the opaque area color. start is floored to a pixel and must be
//     visible inside both the image and clip; pixels outside either are never
//     filled. Region discovery uses the pre-fill image regardless of clip;
//     clip only masks writes, so a hidden boundary is still a barrier.
//   - region discovery uses the pre-fill image; BS_NULL/BS_HOLLOW paint
//     nothing. Pattern brushes tile by brush origin with their alpha (COPYPEN)
//     or RGB through ROP2 for other modes. Non-COPYPEN ROP2 rewrites each
//     discovered pixel once; it never expands the region.
func (d *RasterDevice) floodFill(start PointL, areaColor ColorRef, mode uint32) {
	if d.img == nil || d.emf == nil || !d.emf.dc.hasBrush() {
		return
	}
	dc := d.emf.dc
	dx, dy := dc.toDevicePoint(start)
	b := d.img.Bounds()
	if b.Empty() || math.IsNaN(dx) || math.IsNaN(dy) || math.IsInf(dx, 0) || math.IsInf(dy, 0) {
		return
	}
	// Bound floating-point coordinates before converting to int.
	if dx < -1 || dy < -1 || dx > float64(b.Max.X)+1 || dy > float64(b.Max.Y)+1 {
		return
	}
	sx, sy := int(math.Floor(dx)), int(math.Floor(dy))
	if !image.Pt(sx, sy).In(b) || !d.inClip(sx, sy) {
		return
	}
	area := areaColor.RGBA()
	area.A = 255
	match := func(x, y int) bool {
		c := d.img.RGBAAt(x, y)
		if c.A == 0 {
			c.A = 255
		}
		if mode == FLOODFILLSURFACE {
			return c == area
		}
		return c != area
	}
	if !match(sx, sy) {
		return
	}

	// Find the region using the original pixels, then paint from that snapshot.
	// The stack holds disjoint spans; memory is O(width * height) in the worst
	// case and bounded by the image, not by recursion depth.
	visited := make([]bool, b.Dx()*b.Dy())
	type span struct{ y, x0, x1 int }
	spans := []span{}
	idx := func(x, y int) int { return (y-b.Min.Y)*b.Dx() + (x - b.Min.X) }
	spans = append(spans, span{sy, sx, sx})
	visited[idx(sx, sy)] = true
	for i := 0; i < len(spans); i++ {
		cur := spans[i]
		for _, vert := range [][2]int{{cur.y - 1, cur.x0}, {cur.y + 1, cur.x0}} {
			y := vert[0]
			if y < b.Min.Y || y >= b.Max.Y {
				continue
			}
			for x := cur.x0; x <= cur.x1; {
				for x <= cur.x1 && (!match(x, y) || visited[idx(x, y)]) {
					x++
				}
				if x > cur.x1 {
					break
				}
				left, right := x, x
				for right+1 <= cur.x1 && match(right+1, y) && !visited[idx(right+1, y)] {
					right++
				}
				for k := left; k <= right; k++ {
					visited[idx(k, y)] = true
				}
				spans = append(spans, span{y, left, right})
				x = right + 1
			}
		}
		for _, horiz := range [][2]int{{cur.x0 - 1, cur.y}, {cur.x1 + 1, cur.y}} {
			x := horiz[0]
			y := horiz[1]
			if x < b.Min.X || x >= b.Max.X || !match(x, y) || visited[idx(x, y)] {
				continue
			}
			left, right := x, x
			for left-1 >= b.Min.X && match(left-1, y) && !visited[idx(left-1, y)] {
				left--
			}
			for right+1 < b.Max.X && match(right+1, y) && !visited[idx(right+1, y)] {
				right++
			}
			for k := left; k <= right; k++ {
				visited[idx(k, y)] = true
			}
			spans = append(spans, span{y, left, right})
		}
	}
	rop := dc.rop2
	if rop == 0 {
		rop = R2_COPYPEN
	}
	for _, s := range spans {
		for x := s.x0; x <= s.x1; x++ {
			if !d.inClip(x, s.y) {
				continue
			}
			c := dc.brushColorAt(x, s.y)
			if rop != R2_COPYPEN {
				c = applyROP2(rop, c, d.img.RGBAAt(x, s.y))
			}
			d.img.SetRGBA(x, s.y, c)
		}
	}
}

func (d *RasterDevice) drawPixel(x, y float64, c ColorRef) {
	d.setPixel(int(math.Floor(x)), int(math.Floor(y)), c.RGBA())
}

func (d *RasterDevice) fillPath(dc *deviceContext) {
	for _, poly := range dc.path.polygons() {
		d.fillPolygon(poly)
	}
}

func (d *RasterDevice) strokePath(dc *deviceContext) {
	if dc == nil || !dc.hasPen() {
		return
	}
	for _, seg := range dc.path.lineSegments() {
		d.strokePolyline([]PointL{seg[0], seg[1]})
	}
}

func (d *RasterDevice) drawDIB(dest PointL, destSize SizeL, src image.Image) {
	if d.img == nil || src == nil {
		return
	}
	x, y := d.emf.dc.toDevicePoint(dest)
	w := float64(destSize.CX)
	h := float64(destSize.CY)
	if destSize.CX == 0 {
		w = float64(src.Bounds().Dx())
	}
	if destSize.CY == 0 {
		h = float64(src.Bounds().Dy())
	}
	if w < 0 {
		x += w
		w = -w
	}
	if h < 0 {
		y += h
		h = -h
	}
	x1, y1 := d.emf.dc.toDevice(float64(dest.X), float64(dest.Y))
	x2, y2 := d.emf.dc.toDevice(float64(dest.X)+float64(destSize.CX), float64(dest.Y)+float64(destSize.CY))
	dst := image.Rect(int(math.Min(x1, x2)), int(math.Min(y1, y2)), int(math.Max(x1, x2)), int(math.Max(y1, y2)))
	if int(x) != int(x1) || int(y) != int(y1) {
		dst = image.Rect(int(x), int(y), int(x)+int(w), int(y)+int(h))
	}
	dst = dst.Intersect(d.clipBounds())
	if dst.Empty() {
		return
	}
	scaleBilinearOver(d.img, dst, src, src.Bounds())
}

func (d *RasterDevice) drawText(x, y float64, text string, dc *deviceContext) {
	if d.img == nil || text == "" {
		return
	}
	tc := dc.textColor.RGBA()
	// MS-EMF EMR_EXTTEXTOUTW：字形在逻辑坐标中计量，须经世界/视口变换到设备像素。
	fhLog := 12.0
	if dc.font != nil {
		if dc.font.height != 0 {
			fhLog = math.Abs(float64(dc.font.height))
		}
	}
	_, y0 := dc.toDevice(0, 0)
	_, y1 := dc.toDevice(0, fhLog)
	fh := math.Abs(y1 - y0)
	if fh < 1 {
		fh = 1
	}
	ascent, descent := textAscentDescent(fh)
	// MS-EMF TextAlignmentMode：Reference 相对字格的位置。
	baseline := y
	vAlign := dc.textAlign & 0x18
	switch {
	case vAlign == TA_BASELINE:
	case vAlign == TA_BOTTOM:
		baseline = y - descent
	default: // TA_TOP
		baseline = y + ascent
	}
	// 水平对齐：TA_CENTER / TA_RIGHT 按估算宽度调整起点。
	tx := x
	adv := textWidth(text, fh)
	horiz := dc.textAlign & 0x06
	switch horiz {
	case TA_CENTER:
		tx -= adv / 2
	case TA_RIGHT:
		tx -= adv
	}
	// ETO_CLIPPED：绘制期间临时把 DC 裁剪区与文本矩形求交。
	if dc.textOpts&ETO_CLIPPED != 0 && dc.textRectValid {
		prev := dc.clip
		dc.clip = intersectRegionRect(prev, textDeviceRect(dc, dc.textRect))
		d.clipSrc = nil
		defer func() {
			dc.clip = prev
			d.clipSrc = nil
		}()
	}
	if len(dc.textDx) == 0 && dc.textOpts&(ETO_PDY|ETO_RTLREADING) == 0 {
		drawStringRGBA(d, tx, baseline, text, fh, tc)
		return
	}
	d.drawStringSpaced(tx, baseline, text, fh, tc, dc)
}

// drawStringSpaced 按 OutputDx 间距 / ETO_PDY / ETO_RTLREADING 逐字符绘制。
func (d *RasterDevice) drawStringSpaced(x, baseline float64, text string, fh float64, c color.RGBA, dc *deviceContext) {
	scx, scy := textLogicalToDeviceDelta(dc, 1, 1)
	if scx == 0 {
		scx = 1
	}
	if scy == 0 {
		scy = 1
	}
	tl := textGlyphOffsets([]rune(text), dc.textDx, dc.textOpts, scx, scy, textDefaultStep(fh))
	for i, r := range []rune(text) {
		drawStringRGBA(d, x+tl.xs[i], baseline+tl.ys[i], string(r), fh, c)
	}
}

// textDeviceRect 把逻辑矩形换算为设备坐标矩形（向外取整）。
func textDeviceRect(dc *deviceContext, r RectL) RectL {
	x0, y0 := dc.toDevice(float64(r.Left), float64(r.Top))
	x1, y1 := dc.toDevice(float64(r.Right), float64(r.Bottom))
	return RectL{
		Left:   int32(math.Floor(math.Min(x0, x1))),
		Top:    int32(math.Floor(math.Min(y0, y1))),
		Right:  int32(math.Ceil(math.Max(x0, x1))),
		Bottom: int32(math.Ceil(math.Max(y0, y1))),
	}
}

// fillRectF 用纯色把 [x1,x2]×[y1,y2] 区域填充到 RGBA 图（含裁剪）。
func (d *RasterDevice) fillRectF(x1, y1, x2, y2 float64, c color.RGBA) {
	if d.img == nil {
		return
	}
	bounds := d.img.Bounds()
	for _, v := range []float64{x1, y1, x2, y2} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return
		}
	}
	// 宽笔（尤其是饱和后的极大线宽）会把端点推出 int 可表示范围；
	// 转换前夹到图像边界外一格，既保持交集不变也避免极端值溢出成 MinInt。
	clampF := func(v, lo, hi float64) float64 {
		return math.Min(math.Max(v, lo), hi)
	}
	x1 = clampF(x1, float64(bounds.Min.X)-1, float64(bounds.Max.X)+1)
	x2 = clampF(x2, float64(bounds.Min.X)-1, float64(bounds.Max.X)+1)
	y1 = clampF(y1, float64(bounds.Min.Y)-1, float64(bounds.Max.Y)+1)
	y2 = clampF(y2, float64(bounds.Min.Y)-1, float64(bounds.Max.Y)+1)
	x0, x3 := int(math.Min(x1, x2)), int(math.Max(x1, x2))
	y0, y3 := int(math.Min(y1, y2)), int(math.Max(y1, y2))
	if x0 == x3 {
		x3++
	}
	if y0 == y3 {
		y3++
	}
	r := image.Rect(x0, y0, x3, y3).Intersect(d.img.Bounds())
	if r.Empty() {
		return
	}
	if d.emf != nil && d.emf.dc.clip != nil {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if !d.inClip(x, y) {
					continue
				}
				d.compositePixel(x, y, c)
			}
		}
		return
	}
	if c.A == 255 {
		draw.Draw(d.img, r, &image.Uniform{C: c}, image.Point{}, draw.Src)
		return
	}
	draw.Draw(d.img, r, &image.Uniform{C: c}, image.Point{}, draw.Over)
}

// compositePixel 以 Over 语义把 c 写入 (x,y)。
func (d *RasterDevice) compositePixel(x, y int, c color.RGBA) {
	if c.A == 255 {
		d.img.SetRGBA(x, y, c)
		return
	}
	if c.A == 0 {
		return
	}
	dx := d.img.RGBAAt(x, y)
	r, g, b, a := blendOver(c, dx)
	d.img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: a})
}

// plotTriangle 按当前 ROP2 用 c 填充三角形。
func (d *RasterDevice) plotTriangle(x1, y1, x2, y2, x3, y3 float64, c color.RGBA) {
	if d.img == nil {
		return
	}
	// 逐像素内积判定不需要严格包围盒：先把坐标系平移到像素原点附近，
	// 再夹到图像范围，避免极端坐标下遍历巨大区间（也防止浮点→int 溢出）。
	b := d.img.Bounds()
	minX := math.Max(math.Min(x1, math.Min(x2, x3)), float64(b.Min.X))
	maxX := math.Min(math.Max(x1, math.Max(x2, x3)), float64(b.Max.X))
	minY := math.Max(math.Min(y1, math.Min(y2, y3)), float64(b.Min.Y))
	maxY := math.Min(math.Max(y1, math.Max(y2, y3)), float64(b.Max.Y))
	if minX > maxX || minY > maxY {
		return
	}
	ix0, ix1 := int(math.Floor(minX)), int(math.Ceil(maxX))
	iy0, iy1 := int(math.Floor(minY)), int(math.Ceil(maxY))
	ix0, iy0, ix1, iy1 = clampLoop(ix0, iy0, ix1, iy1, b)
	for y := iy0; y < iy1; y++ {
		py := float64(y) + 0.5
		for x := ix0; x < ix1; x++ {
			if pointInTriangle(float64(x)+0.5, py, x1, y1, x2, y2, x3, y3) {
				d.plot(x, y, c)
			}
		}
	}
}

func pointInTriangle(px, py, x1, y1, x2, y2, x3, y3 float64) bool {
	sign := func(ax, ay, bx, by, cx, cy float64) float64 {
		return (px-cx)*(by-cy) - (bx-cx)*(py-cy)
	}
	b1 := sign(px, py, x1, y1, x2, y2) < 0
	b2 := sign(px, py, x2, y2, x3, y3) < 0
	b3 := sign(px, py, x3, y3, x1, y1) < 0
	return b1 == b2 && b2 == b3
}

// RenderToImage plays back an EMF and returns a rasterized image.
// 对面积不太大的图做 2× 超采样回放，再双线性缩到目标尺寸以减轻阶梯毛刺。
func RenderToImage(data []byte, maxW, maxH float64) (image.Image, error) {
	const ss = 2.0
	dev := NewRasterDevice(maxW, maxH)
	e, err := Parse(data, dev)
	if err != nil {
		return nil, err
	}
	tw, th := e.OutputSize(maxW, maxH)
	useSS := tw*th <= 1024*1024
	if useSS {
		dev.ssScale = ss
	}
	if err := e.Play(); err != nil {
		return nil, err
	}
	if !useSS {
		return dev.img, nil
	}
	out := image.NewRGBA(image.Rect(0, 0, tw, th))
	scaleBilinearCopy(out, out.Bounds(), dev.img, dev.img.Bounds())
	return out, nil
}

func isFlatWhite(img image.Image) bool {
	b := img.Bounds()
	if b.Dx() < 2 || b.Dy() < 2 {
		return true
	}
	// 采样须相对 Bounds.Min；否则非原点图会误判。
	c := img.At(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2)
	r, g, bl, _ := c.RGBA()
	return r>>8 > 250 && g>>8 > 250 && bl>>8 > 250
}

// Decode renders an EMF to image, preferring vector playback then embedded DIB.
// 若矢量结果近似白底且含 EMF+（MS-EMFPLUS via EMR_COMMENT），再经纯 Go EMF+
// 回放或 GDI 回退，避免 ECMA-376 a:blip 被丢弃。
func Decode(data []byte, maxW, maxH float64) image.Image {
	if img, err := RenderToImage(data, maxW, maxH); err == nil && img != nil {
		if !isFlatWhite(img) {
			return img
		}
	}
	if img := ExtractLargestBitmap(data); img != nil {
		return img
	}
	if img := decodeEMFPlusFallback(data, maxW, maxH); img != nil && !isFlatWhite(img) {
		return img
	}
	if img, err := RenderToImage(data, maxW, maxH); err == nil {
		return img
	}
	return nil
}
