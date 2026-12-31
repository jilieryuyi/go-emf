package emf

import (
	"image"
	"image/color"
	"math"
)

// patBltROP3 在逻辑矩形 r 内逐像素执行完整 ROP3：P 为当前画刷的不透明采样
// （hatch/单色/DIB 图案均忽略 BK_TRANSPARENT），S 为不透明纯白，D 为目标像素。
// 结果恒不透明；不修改 DC 状态（画笔颜色、ROP2、背景模式均不影响）。
// 无画刷（BS_NULL/hollow/nil）时：真值表不依赖 P 的 ROP（BLACKNESS、WHITENESS、
// DSTINVERT、DSTCOPY 等）照常执行；依赖 P 的 ROP 整块跳过。
func (d *RasterDevice) patBltROP3(r RectL, rop uint32) {
	if d.img == nil || d.emf == nil {
		return
	}
	op := rop3Op(rop)
	needP := rop3NeedsP(op)
	dc := &d.emf.dc
	x1, y1 := dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := dc.toDevice(float64(r.Right), float64(r.Bottom))
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	ix1, iy1 := int(math.Floor(x1)), int(math.Floor(y1))
	ix2, iy2 := int(math.Ceil(x2)), int(math.Ceil(y2))
	ix1, iy1, ix2, iy2 = clampLoop(ix1, iy1, ix2, iy2, d.img.Bounds())
	if ix1 >= ix2 || iy1 >= iy2 {
		return
	}
	if needP && !dc.hasBrush() {
		return
	}
	// S 恒为不透明白；把逐像素的 S 通道运算折叠为常量，仅依赖 D 的位平面可直接
	// 按 D 求值，依赖 P 的再取画刷采样。
	src := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for y := iy1; y < iy2; y++ {
		for x := ix1; x < ix2; x++ {
			if !d.inClip(x, y) {
				continue
			}
			var p color.RGBA
			if needP {
				var ok bool
				p, ok = dc.brushOpaqueAt(x, y)
				if !ok {
					continue
				}
			}
			dst := d.img.RGBAAt(x, y)
			d.img.SetRGBA(x, y, rop3RGB(op, p, src, dst))
		}
	}
}

// stretchROP 把 img 的 src/srcSize 源矩形双线性拉伸到目标 dest/destSize，再以
// 拉伸后的像素为 S、当前画刷为 P（整数值直接取整/取模，不经文字背景模式）、
// 目标像素为 D 逐字节执行 ROP3。destSize 为负表示翻转目标角点（不镜像源）。
// rop==0 或真值表为 SRCCOPY(0xCC) 时退回旧 drawDIB 的双线性覆盖路径。
func (d *RasterDevice) stretchROP(dest PointL, destSize SizeL, src PointL, srcSize SizeL, rop uint32, img image.Image) {
	if d.img == nil || d.emf == nil || img == nil {
		return
	}
	op := rop3Op(rop)
	if rop == 0 || op == 0xCC {
		d.drawDIB(dest, destSize, img)
		return
	}
	if destSize.CX == 0 || destSize.CY == 0 {
		return
	}
	dc := &d.emf.dc
	x, y := dc.toDevicePoint(dest)
	w := float64(destSize.CX)
	h := float64(destSize.CY)
	x1, y1 := dc.toDevice(float64(dest.X), float64(dest.Y))
	x2, y2 := dc.toDevice(float64(dest.X)+w, float64(dest.Y)+h)
	dx, dy := x2-x1, y2-y1
	dst := devicePixelBounds(math.Min(x, x+dx), math.Min(y, y+dy), math.Max(x, x+dx), math.Max(y, y+dy), d.img.Bounds())
	if dst.Empty() {
		return
	}
	needP := rop3NeedsP(op)
	needS := rop3NeedsS(op)
	if needP && !dc.hasBrush() {
		return
	}
	srcRGBA := toRGBA(img)
	srcRect := srcRGBA.Bounds()
	if srcSize.CX != 0 && srcSize.CY != 0 {
		sr := image.Rect(int(src.X), int(src.Y), int(src.X+srcSize.CX), int(src.Y+srcSize.CY)).Canon()
		srcRect = sr.Intersect(srcRect)
	}
	if needS && srcRect.Empty() {
		return
	}
	dw, dh := dst.Dx(), dst.Dy()
	for py := dst.Min.Y; py < dst.Max.Y; py++ {
		v := (float64(py-dst.Min.Y) + 0.5) / float64(dh)
		for px := dst.Min.X; px < dst.Max.X; px++ {
			if !d.inClip(px, py) {
				continue
			}
			var s color.RGBA
			if needS {
				u := (float64(px-dst.Min.X) + 0.5) / float64(dw)
				s = sampleBilinear(srcRGBA, srcRect, u, v)
				s.A = 255
			}
			var p color.RGBA
			if needP {
				var ok bool
				p, ok = dc.brushOpaqueAt(px, py)
				if !ok {
					continue
				}
			}
			d.img.SetRGBA(px, py, rop3RGB(op, p, s, d.img.RGBAAt(px, py)))
		}
	}
}

// drawDIBScanlines 把 SETDIBITSTODEVICE 解码出的逻辑扫描线写入设备。坐标经
// 当前映射（含超采样 pixelScale）变换；x 用 Floor、y 用 Round，超采样时每个
// 采样点覆盖一个 ss×ss 设备块，超出逻辑像素的尾巴不重复写入。
func (d *RasterDevice) drawDIBScanlines(rows []dibScanRow) {
	if d.img == nil || d.emf == nil || len(rows) == 0 {
		return
	}
	dc := &d.emf.dc
	ss := dc.pixelScale
	if ss < 1 {
		ss = 1
	}
	cell := int(math.Floor(ss + 0.5))
	write := func(x, y int, c color.RGBA) {
		if !image.Pt(x, y).In(d.img.Bounds()) || !d.inClip(x, y) {
			return
		}
		d.img.SetRGBA(x, y, c)
	}
	for _, row := range rows {
		for i, c := range row.Pix {
			dx, dy := dc.toDevice(float64(row.X)+float64(i), float64(row.Y))
			if math.IsNaN(dx) || math.IsNaN(dy) || math.IsInf(dx, 0) || math.IsInf(dy, 0) {
				continue
			}
			px := int(math.Floor(dx))
			py := int(math.Round(dy))
			for oy := 0; oy < cell; oy++ {
				for ox := 0; ox < cell; ox++ {
					write(px+ox, py+oy, c)
				}
			}
		}
	}
}
