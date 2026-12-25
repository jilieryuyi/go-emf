package emf

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"

	"penpilot/render"
)

// RasterDevice renders EMF playback into an RGBA image.
type RasterDevice struct {
	emf  *EMF
	img  *image.RGBA
	maxW float64
	maxH float64
	// ssScale：超采样倍率（RenderToImage 用 2 再下采样以减轻斜线阶梯毛刺）。
	ssScale float64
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
}

func (d *RasterDevice) endPlayback() {}

func (d *RasterDevice) setPixel(x, y int, c color.RGBA) {
	if d.img == nil {
		return
	}
	if image.Pt(x, y).In(d.img.Bounds()) {
		d.img.SetRGBA(x, y, c)
	}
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
	// 旧实现以 pts[0] 做扇形三角剖分，仅对凸/星形多边形正确；图例 image9「图25」折线是
	// STROKEANDFILL 的往返闭合色带（凹），扇形会切出错误三角、右侧缺角与块状伪影。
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
		if len(xs) < 2 {
			continue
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
	// MS-EMF 几何笔描边：线宽沿法向展开。旧实现用轴对齐方块沿中线盖印，
	// 斜线呈「方块串」（图例 image9 折线色带描边锯齿）。
	nx := -dy / length
	ny := dx / length
	hw := width / 2
	qx1, qy1 := x1+nx*hw, y1+ny*hw
	qx2, qy2 := x1-nx*hw, y1-ny*hw
	qx3, qy3 := x2-nx*hw, y2-ny*hw
	qx4, qy4 := x2+nx*hw, y2+ny*hw
	d.fillTriangle(qx1, qy1, qx2, qy2, qx3, qy3, c)
	d.fillTriangle(qx1, qy1, qx3, qy3, qx4, qy4, c)
	// 端点方帽（线宽通常≤数像素；避免节段接缝缺口）
	d.fillRectF(x1-hw, y1-hw, x1+hw, y1+hw, c)
	d.fillRectF(x2-hw, y2-hw, x2+hw, y2+hw, c)
}

func (d *RasterDevice) strokePolyline(points []PointL) {
	if d.img == nil || len(points) < 2 {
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
	// 时须按图案平铺，不能只用 LogBrush.Color（表1 image1 表体网点 #f2f2f2/#ffffff
	// 若走实心色会整表落成表头青绿 #3891a7）。
	if d.emf.dc.brush != nil && d.emf.dc.brush.pattern != nil {
		d.fillRectPattern(x1, y1, x2, y2)
		return
	}
	d.fillRectF(x1, y1, x2, y2, d.emf.dc.brushColor())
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
	for y := iy1; y < iy2; y++ {
		for x := ix1; x < ix2; x++ {
			if !image.Pt(x, y).In(b) {
				continue
			}
			d.img.SetRGBA(x, y, d.emf.dc.brushColorAt(x, y))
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
	for y := iy1; y < iy2; y++ {
		for x := ix1; x < ix2; x++ {
			if !image.Pt(x, y).In(b) {
				continue
			}
			d.img.SetRGBA(x, y, fn(d.img.RGBAAt(x, y)))
		}
	}
}

func (d *RasterDevice) strokeRect(r RectL) {
	x1, y1 := d.emf.dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := d.emf.dc.toDevice(float64(r.Right), float64(r.Bottom))
	pc := d.emf.dc.penColor()
	pw := d.emf.dc.penWidth()
	d.strokeLine(x1, y1, x2, y1, pc, pw)
	d.strokeLine(x2, y1, x2, y2, pc, pw)
	d.strokeLine(x2, y2, x1, y2, pc, pw)
	d.strokeLine(x1, y2, x1, y1, pc, pw)
}

func (d *RasterDevice) fillEllipse(r RectL) {
	// Approximate with bounding rect fill.
	d.fillRect(r)
}

func (d *RasterDevice) strokeEllipse(r RectL) {
	d.strokeRect(r)
}

func (d *RasterDevice) fillRoundRect(r RectL, corner SizeL) {
	d.fillRect(r)
}

func (d *RasterDevice) strokeRoundRect(r RectL, corner SizeL) {
	d.strokeRect(r)
}

func (d *RasterDevice) drawArc(r RectL, start, end PointL, kind int) {
	pts := sampleArcPoints(r, start, end, d.emf.dc.arcDir)
	if kind == arcPie {
		c := PointL{X: (r.Left + r.Right) / 2, Y: (r.Top + r.Bottom) / 2}
		poly := append([]PointL{c}, pts...)
		poly = append(poly, c)
		if d.emf.dc.hasBrush() {
			d.fillPolygon(poly)
		}
	} else if kind == arcChord {
		if d.emf.dc.hasBrush() {
			d.fillPolygon(pts)
		}
	}
	if d.emf.dc.hasPen() {
		d.strokePolyline(pts)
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

func (d *RasterDevice) drawPixel(x, y float64, c ColorRef) {
	d.setPixel(int(x), int(y), c.RGBA())
}

func (d *RasterDevice) fillPath(dc *deviceContext) {
	for _, poly := range dc.path.polygons() {
		d.fillPolygon(poly)
	}
}

func (d *RasterDevice) strokePath(dc *deviceContext) {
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
	x1, y1 := d.emf.dc.toDevice(float64(dest.X), float64(dest.Y))
	x2, y2 := d.emf.dc.toDevice(float64(dest.X)+w, float64(dest.Y)+h)
	dst := image.Rect(int(math.Min(x1, x2)), int(math.Min(y1, y2)), int(math.Max(x1, x2)), int(math.Max(y1, y2)))
	if int(x) != int(x1) || int(y) != int(y1) {
		dst = image.Rect(int(x), int(y), int(x)+int(w), int(y)+int(h))
	}
	xdraw.BiLinear.Scale(d.img, dst, src, src.Bounds(), xdraw.Over, nil)
}

func (d *RasterDevice) drawText(x, y float64, text string, dc *deviceContext) {
	if d.img == nil || text == "" {
		return
	}
	tc := dc.textColor.RGBA()
	// MS-EMF EMR_EXTTEXTOUTW：字形在逻辑坐标中计量，须经世界/视口变换到设备像素。
	// 此前直接用 lfHeight 当像素并填实心矩形，camera 图表（表1 image2）标题/轴标变成黑块。
	fhLog := 12.0
	name := "Microsoft YaHei"
	if dc.font != nil {
		if dc.font.height != 0 {
			fhLog = math.Abs(float64(dc.font.height))
		}
		if dc.font.face != "" {
			name = dc.font.face
		}
	}
	_, y0 := dc.toDevice(0, 0)
	_, y1 := dc.toDevice(0, fhLog)
	fh := math.Abs(y1 - y0)
	if fh < 1 {
		fh = 1
	}
	sizePt := fh * 72 / 96
	ascent, descent := render.StringAscentDescentPx(name, sizePt)
	// MS-EMF LOGFONT.lfHeight（负值）对应 GDI tmHeight（字格高）。
	// FreeType 同标称字号的 ascent+descent 常大于 |lfHeight|；若不按 fh 收敛，
	// TA_TOP 顶齐后字脚画出 bounds（表1 image2「单位：万元」ref y=144、底=154）。
	if sum := ascent + descent; sum > fh+0.5 && sum > 0 {
		sizePt *= fh / sum
		ascent, descent = render.StringAscentDescentPx(name, sizePt)
	}
	// MS-EMF TextAlignmentMode：Reference 相对字格的位置。
	// TA_TOP：参考点=字格顶 → 基线=y+ascent；旧实现误用 y+fh，descent 画出图底，
	// 表1 camera「单位：万元」(ref y=144, bounds 底=154) 被截成半截字。
	baseline := y
	vAlign := dc.textAlign & 0x18
	switch {
	case vAlign == TA_BASELINE:
		// Reference 即基线
	case vAlign == TA_BOTTOM:
		baseline = y - descent
	default: // TA_TOP
		baseline = y + ascent
	}
	render.DrawStringRGBA(d.img, x, baseline, text, name, sizePt, tc)
}

func (d *RasterDevice) fillRectF(x1, y1, x2, y2 float64, c color.RGBA) {
	if d.img == nil {
		return
	}
	x0, x3 := int(math.Min(x1, x2)), int(math.Max(x1, x2))
	y0, y3 := int(math.Min(y1, y2)), int(math.Max(y1, y2))
	r := image.Rect(x0, y0, x3, y3).Intersect(d.img.Bounds())
	if r.Empty() {
		return
	}
	draw.Draw(d.img, r, &image.Uniform{C: c}, image.Point{}, draw.Over)
}

func (d *RasterDevice) fillTriangle(x1, y1, x2, y2, x3, y3 float64, c color.RGBA) {
	minX := int(math.Min(x1, math.Min(x2, x3)))
	maxX := int(math.Max(x1, math.Max(x2, x3)))
	minY := int(math.Min(y1, math.Min(y2, y3)))
	maxY := int(math.Max(y1, math.Max(y2, y3)))
	b := d.img.Bounds()
	for y := minY; y <= maxY; y++ {
		if y < b.Min.Y || y >= b.Max.Y {
			continue
		}
		for x := minX; x <= maxX; x++ {
			if x < b.Min.X || x >= b.Max.X {
				continue
			}
			if pointInTriangle(float64(x)+0.5, float64(y)+0.5, x1, y1, x2, y2, x3, y3) {
				d.img.SetRGBA(x, y, c)
			}
		}
	}
}

// fillTriangleROP 按当前画刷（含 DIB 图案平铺）与 EMR_SETROP2 写入像素。
// MS-EMF：折线阴影依赖 R2_MASKPEN + CREATEDIBPATTERNBRUSHPT，不可再无条件 COPYPEN 实心覆盖。
func (d *RasterDevice) fillTriangleROP(x1, y1, x2, y2, x3, y3 float64) {
	minX := int(math.Min(x1, math.Min(x2, x3)))
	maxX := int(math.Max(x1, math.Max(x2, x3)))
	minY := int(math.Min(y1, math.Min(y2, y3)))
	maxY := int(math.Max(y1, math.Max(y2, y3)))
	b := d.img.Bounds()
	rop := d.emf.dc.rop2
	if rop == 0 {
		rop = R2_COPYPEN
	}
	for y := minY; y <= maxY; y++ {
		if y < b.Min.Y || y >= b.Max.Y {
			continue
		}
		for x := minX; x <= maxX; x++ {
			if x < b.Min.X || x >= b.Max.X {
				continue
			}
			if !pointInTriangle(float64(x)+0.5, float64(y)+0.5, x1, y1, x2, y2, x3, y3) {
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
// MS-EMF 记录定义几何，不规定抗锯齿；WPS/GDI 将 camera EMF 栅格化时常带柔边。
// 本 RasterDevice 为离散填充，斜向 STROKEANDFILL/POLYLINE（如图例 image9「图25」）
// 呈明显阶梯毛刺。对面积不太大的图做 2× 超采样回放，再双线性缩到目标尺寸。
func RenderToImage(data []byte, maxW, maxH float64) (image.Image, error) {
	const ss = 2.0
	probe := &emptyDevice{}
	eProbe, err := Parse(data, probe)
	if err != nil {
		return nil, err
	}
	tw, th := eProbe.OutputSize(maxW, maxH)
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	useSS := tw*th <= 1024*1024
	dev := NewRasterDevice(maxW, maxH)
	if useSS {
		dev.ssScale = ss
	}
	e, err := Parse(data, dev)
	if err != nil {
		return nil, err
	}
	if err := e.Play(); err != nil {
		return nil, err
	}
	if dev.img == nil {
		return nil, nil
	}
	if !useSS || (dev.img.Bounds().Dx() == tw && dev.img.Bounds().Dy() == th) {
		return dev.img, nil
	}
	out := image.NewRGBA(image.Rect(0, 0, tw, th))
	xdraw.BiLinear.Scale(out, out.Bounds(), dev.img, dev.img.Bounds(), xdraw.Src, nil)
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
// 若矢量结果近似白底且含 EMF+（MS-EMFPLUS via EMR_COMMENT），在 Windows 上再经
// GDI PlayEnhMetaFile 回退，避免 ECMA-376 a:blip 被丢弃。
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
