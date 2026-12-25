package emf

import (
	"image/color"
	"math"
)

type deviceContext struct {
	mapMode      uint32
	bkMode       uint32
	polyFillMode uint32
	textAlign    uint32
	rop2         uint32
	stretchMode  uint32
	arcDir       uint32 // 1=counterclockwise (default GDI), 2=clockwise
	miterLimit   float64

	windowOrg PointL
	windowExt SizeL
	viewOrg   PointL
	viewExt   SizeL

	world    XForm
	hasWorld bool

	bkColor   ColorRef
	textColor ColorRef

	brush *brushObj
	pen   *penObj
	font  *fontObj

	current PointL
	path    pathBuffer
	inPath  bool

	clip *RectL

	// pixelScale：栅格超采样倍率（>1 时放大设备坐标与笔宽）。MS-EMF 几何本身无 AA；
	// WPS/GDI 导出位图常有柔边，RasterDevice 以整数填充时斜线呈阶梯毛刺。
	pixelScale float64

	objects map[uint32]gdiObject
	stack   []deviceContext
}

func newDeviceContext() *deviceContext {
	dc := &deviceContext{
		mapMode:      MM_ANISOTROPIC,
		polyFillMode: ALTERNATE,
		// MS-EMF / GDI：DC 缺省 BinaryRasterOperation 为 R2_COPYPEN。
		rop2:       R2_COPYPEN,
		arcDir:     1,
		miterLimit: 10,
		objects:    make(map[uint32]gdiObject),
	}
	dc.windowExt = SizeL{CX: 1, CY: 1}
	dc.viewExt = SizeL{CX: 1, CY: 1}
	dc.brush = stockBrush(0)
	dc.pen = stockPen(7)
	return dc
}

func (dc *deviceContext) clone() deviceContext {
	cp := *dc
	cp.objects = make(map[uint32]gdiObject, len(dc.objects))
	for k, v := range dc.objects {
		cp.objects[k] = v
	}
	if dc.clip != nil {
		c := *dc.clip
		cp.clip = &c
	}
	cp.path.pts = append([]pathPoint(nil), dc.path.pts...)
	cp.stack = nil
	return cp
}

func (dc *deviceContext) saveDC() {
	cp := dc.clone()
	dc.stack = append(dc.stack, cp)
}

func (dc *deviceContext) restoreDC(n int32) {
	if len(dc.stack) == 0 {
		return
	}
	idx := len(dc.stack) - 1
	if n < 0 {
		// Relative: -1 = most recent
		want := len(dc.stack) + int(n)
		if want < 0 {
			want = 0
		}
		idx = want
	} else if int(n) < len(dc.stack) {
		idx = int(n)
	}
	saved := dc.stack[idx]
	dc.stack = dc.stack[:idx]
	objs := saved.objects
	*dc = saved
	dc.objects = objs
}

func stockBrush(id uint32) *brushObj {
	colors := []color.RGBA{
		{255, 255, 255, 255}, // white
		{192, 192, 192, 255}, // ltgray
		{128, 128, 128, 255}, // gray
		{64, 64, 64, 255},    // dkgray
		{0, 0, 0, 255},       // black
		{0, 0, 0, 0},         // null (index 5)
	}
	if id == 5 {
		return &brushObj{brush: LogBrush{Style: BS_NULL}}
	}
	if int(id) >= len(colors) {
		return &brushObj{brush: LogBrush{Style: BS_NULL}}
	}
	c := colors[id]
	return &brushObj{brush: LogBrush{
		Style: BS_SOLID,
		Color: ColorRef{Red: c.R, Green: c.G, Blue: c.B, Reserved: 255},
	}}
}

func stockPen(id uint32) *penObj {
	switch id {
	case 6: // WHITE_PEN
		return &penObj{width: 1, color: ColorRef{255, 255, 255, 0}, style: PS_SOLID}
	case 7: // BLACK_PEN
		return &penObj{width: 1, color: ColorRef{0, 0, 0, 0}, style: PS_SOLID}
	case 8: // NULL_PEN
		return &penObj{width: 1, color: ColorRef{0, 0, 0, 0}, style: PS_NULL}
	default:
		return &penObj{width: 1, color: ColorRef{0, 0, 0, 0}, style: PS_SOLID}
	}
}

func (dc *deviceContext) selectObject(ih uint32) {
	if ih&stockObjectFlag != 0 {
		stockID := ih &^ stockObjectFlag
		switch stockID {
		case 0, 1, 2, 3, 4, 5:
			dc.brush = stockBrush(stockID)
		case 6, 7, 8:
			dc.pen = stockPen(stockID)
		case 10: // SYSTEM_FONT approx
			dc.font = &fontObj{height: 12, weight: 400, face: "Microsoft YaHei"}
		}
		return
	}
	obj, ok := dc.objects[ih]
	if !ok {
		return
	}
	switch v := obj.(type) {
	case *brushObj:
		dc.brush = v
	case *penObj:
		dc.pen = v
	case *fontObj:
		dc.font = v
	}
}

func (dc *deviceContext) brushColor() color.RGBA {
	if dc.brush == nil || dc.brush.brush.Style == BS_NULL || dc.brush.brush.Style == BS_HOLLOW {
		return dc.bkColor.RGBA()
	}
	return dc.brush.brush.Color.RGBA()
}

// brushColorAt 取设备坐标 (x,y) 处画刷颜色；DIB 图案画刷按图案尺寸平铺。
// MS-EMF EMR_CREATEDIBPATTERNBRUSHPT：图案由嵌入 DIB 定义，供后续填充/PatBlt 使用。
func (dc *deviceContext) brushColorAt(x, y int) color.RGBA {
	if dc.brush != nil && dc.brush.pattern != nil {
		b := dc.brush.pattern.Bounds()
		w, h := b.Dx(), b.Dy()
		if w > 0 && h > 0 {
			px := b.Min.X + modPositive(x, w)
			py := b.Min.Y + modPositive(y, h)
			r, g, bl, a := dc.brush.pattern.At(px, py).RGBA()
			return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(bl >> 8), A: uint8(a >> 8)}
		}
	}
	return dc.brushColor()
}

func modPositive(a, m int) int {
	if m <= 0 {
		return 0
	}
	a %= m
	if a < 0 {
		a += m
	}
	return a
}

// applyROP2 按 EMR_SETROP2 的 BinaryRasterOperation 合成画笔/画刷色与目标色。
// 表1 camera 图折线阴影：PATINVERT 后以 R2_MASKPEN + 1bpp 图案画刷填充，再 PATINVERT 得浅灰网点。
func applyROP2(mode uint32, brush, dest color.RGBA) color.RGBA {
	switch mode {
	case R2_BLACK:
		return color.RGBA{A: 255}
	case R2_WHITE:
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}
	case R2_NOP:
		return dest
	case R2_NOT:
		return color.RGBA{R: 255 - dest.R, G: 255 - dest.G, B: 255 - dest.B, A: dest.A}
	case R2_COPYPEN:
		return color.RGBA{R: brush.R, G: brush.G, B: brush.B, A: 255}
	case R2_NOTCOPYPEN:
		return color.RGBA{R: 255 - brush.R, G: 255 - brush.G, B: 255 - brush.B, A: 255}
	case R2_MASKPEN:
		return color.RGBA{R: brush.R & dest.R, G: brush.G & dest.G, B: brush.B & dest.B, A: 255}
	case R2_MASKNOTPEN:
		return color.RGBA{R: (^brush.R) & dest.R, G: (^brush.G) & dest.G, B: (^brush.B) & dest.B, A: 255}
	case R2_MASKPENNOT:
		return color.RGBA{R: brush.R & (^dest.R), G: brush.G & (^dest.G), B: brush.B & (^dest.B), A: 255}
	case R2_NOTMASKPEN:
		return color.RGBA{R: ^(brush.R & dest.R), G: ^(brush.G & dest.G), B: ^(brush.B & dest.B), A: 255}
	case R2_MERGEPEN:
		return color.RGBA{R: brush.R | dest.R, G: brush.G | dest.G, B: brush.B | dest.B, A: 255}
	case R2_MERGENOTPEN:
		return color.RGBA{R: (^brush.R) | dest.R, G: (^brush.G) | dest.G, B: (^brush.B) | dest.B, A: 255}
	case R2_MERGEPENNOT:
		return color.RGBA{R: brush.R | (^dest.R), G: brush.G | (^dest.G), B: brush.B | (^dest.B), A: 255}
	case R2_NOTMERGEPEN:
		return color.RGBA{R: ^(brush.R | dest.R), G: ^(brush.G | dest.G), B: ^(brush.B | dest.B), A: 255}
	case R2_XORPEN:
		return color.RGBA{R: brush.R ^ dest.R, G: brush.G ^ dest.G, B: brush.B ^ dest.B, A: 255}
	case R2_NOTXORPEN:
		return color.RGBA{R: ^(brush.R ^ dest.R), G: ^(brush.G ^ dest.G), B: ^(brush.B ^ dest.B), A: 255}
	default:
		return color.RGBA{R: brush.R, G: brush.G, B: brush.B, A: 255}
	}
}

func (dc *deviceContext) hasBrush() bool {
	if dc.brush == nil {
		return false
	}
	if dc.brush.pattern != nil {
		return true
	}
	return dc.brush.brush.Style != BS_NULL && dc.brush.brush.Style != BS_HOLLOW
}

func (dc *deviceContext) hasPen() bool {
	return dc.pen != nil && (dc.pen.style&PS_STYLE_MASK) != PS_NULL
}

func (dc *deviceContext) penColor() color.RGBA {
	if dc.pen == nil || (dc.pen.style&PS_STYLE_MASK) == PS_NULL {
		return color.RGBA{A: 255}
	}
	return dc.pen.color.RGBA()
}

func (dc *deviceContext) penWidth() float64 {
	logical := 1.0
	if dc.pen != nil && dc.pen.width >= 1 {
		logical = dc.pen.width
	}
	// MS-EMF 笔宽为逻辑单位，须随世界/视口变换；否则 camera 图（表1 image2）
	// 在 MWT 缩放后网格线/坐标轴会粗成色带。
	x0, y0 := dc.toDevice(0, 0)
	x1, y1 := dc.toDevice(logical, 0)
	dx, dy := x1-x0, y1-y0
	w := math.Hypot(dx, dy)
	if w < 1 {
		return 1
	}
	return w
}

func (dc *deviceContext) toDevice(x, y float64) (float64, float64) {
	if dc.hasWorld {
		nx := float64(dc.world.M11)*x + float64(dc.world.M21)*y + float64(dc.world.Dx)
		ny := float64(dc.world.M12)*x + float64(dc.world.M22)*y + float64(dc.world.Dy)
		x, y = nx, ny
	}
	weX := float64(dc.windowExt.CX)
	weY := float64(dc.windowExt.CY)
	if weX == 0 {
		weX = 1
	}
	if weY == 0 {
		weY = 1
	}
	veX := float64(dc.viewExt.CX)
	veY := float64(dc.viewExt.CY)
	if veX == 0 {
		veX = 1
	}
	if veY == 0 {
		veY = 1
	}
	dx := (x-float64(dc.windowOrg.X))*veX/weX + float64(dc.viewOrg.X)
	dy := (y-float64(dc.windowOrg.Y))*veY/weY + float64(dc.viewOrg.Y)
	if dc.pixelScale > 1 {
		dx *= dc.pixelScale
		dy *= dc.pixelScale
	}
	return dx, dy
}

func (dc *deviceContext) toDevicePoint(p PointL) (float64, float64) {
	return dc.toDevice(float64(p.X), float64(p.Y))
}

func intersectRectL(a, b *RectL) *RectL {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	left := a.Left
	if b.Left > left {
		left = b.Left
	}
	top := a.Top
	if b.Top > top {
		top = b.Top
	}
	right := a.Right
	if b.Right < right {
		right = b.Right
	}
	bottom := a.Bottom
	if b.Bottom < bottom {
		bottom = b.Bottom
	}
	if left >= right || top >= bottom {
		return &RectL{}
	}
	return &RectL{Left: left, Top: top, Right: right, Bottom: bottom}
}
