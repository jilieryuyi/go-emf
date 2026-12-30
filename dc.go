package emf

import (
	"image/color"
	"math"
)

type deviceContext struct {
	mapMode           uint32
	bkMode            uint32
	polyFillMode      uint32
	textAlign         uint32
	rop2              uint32
	stretchMode       uint32
	arcDir            uint32 // AD_COUNTERCLOCKWISE (default GDI) or AD_CLOCKWISE
	miterLimit        float64
	mapperFlags       uint32
	textJustification uint32
	graphicsMode      uint32
	layout            uint32
	icmMode           uint32
	brushOrg          PointL
	colorAdjustment   ColorAdjustment // zero value means not set by SETCOLORADJUSTMENT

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

	palette    *paletteObj
	colorSpace *colorSpaceObj

	current PointL
	path    pathBuffer
	inPath  bool

	// 当前文本记录的临时状态：仅在单次 text 记录绘制期间有效。
	textOpts         uint32
	textRect         RectL
	textRectValid    bool
	textDx           []int32
	textGraphicsMode uint32
	textExScale      float32
	textEyScale      float32

	clip     *regionObj // nil means unbounded clip
	metaSet  bool
	metaClip *regionObj // nil while unset; when set, nil means unbounded

	// pixelScale：栅格超采样倍率（>1 时放大设备坐标与笔宽）。
	pixelScale float64

	objects    map[uint32]gdiObject
	nextHandle uint32
	stack      []deviceContext
}

func newDeviceContext() *deviceContext {
	dc := &deviceContext{
		mapMode:      MM_ANISOTROPIC,
		polyFillMode: ALTERNATE,
		// MS-EMF / GDI：DC 缺省 BinaryRasterOperation 为 R2_COPYPEN。
		rop2:       R2_COPYPEN,
		arcDir:     AD_COUNTERCLOCKWISE,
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
		cp.clip = dc.clip.clone()
	}
	if dc.metaClip != nil {
		cp.metaClip = dc.metaClip.clone()
	}
	cp.path.pts = append([]pathPoint(nil), dc.path.pts...)
	cp.textDx = append([]int32(nil), dc.textDx...)
	cp.stack = nil
	return cp
}

func (dc *deviceContext) saveDC() {
	cp := dc.clone()
	dc.stack = append(dc.stack, cp)
}

// restoreDC implements EMR_RESTOREDC. A negative index is relative to the top
// of the saved stack (-1 = most recently saved); a non-negative index is
// absolute (0-based). Entries above the restored one are discarded.
func (dc *deviceContext) restoreDC(n int32) bool {
	if len(dc.stack) == 0 {
		return false
	}
	idx := int(n)
	if n < 0 {
		idx = len(dc.stack) + int(n)
	}
	if idx < 0 || idx >= len(dc.stack) {
		return false
	}
	saved := dc.stack[idx]
	rest := append([]deviceContext(nil), dc.stack[:idx]...)
	objs := saved.objects
	next := saved.nextHandle
	*dc = saved
	dc.objects = objs
	dc.nextHandle = next
	dc.stack = rest
	return true
}

func stockBrush(id uint32) *brushObj {
	colors := []color.RGBA{
		{255, 255, 255, 255}, // 0 WHITE_BRUSH
		{192, 192, 192, 255}, // 1 LTGRAY_BRUSH
		{128, 128, 128, 255}, // 2 GRAY_BRUSH
		{64, 64, 64, 255},    // 3 DKGRAY_BRUSH
		{0, 0, 0, 255},       // 4 BLACK_BRUSH
		{0, 0, 0, 0},         // 5 NULL_BRUSH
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

// createObject stores a handle object, enforcing the object-count limit.
func (dc *deviceContext) createObject(ih uint32, obj gdiObject, maxObjects int) error {
	if maxObjects > 0 && len(dc.objects) >= maxObjects {
		if _, exists := dc.objects[ih]; !exists {
			return ErrResourceLimit
		}
	}
	dc.objects[ih] = obj
	if ih > dc.nextHandle {
		dc.nextHandle = ih
	}
	return nil
}

func (dc *deviceContext) deleteObject(ih uint32) bool {
	obj, ok := dc.objects[ih]
	if !ok {
		return false
	}
	// GDI does not allow deleting an object that is currently selected.
	if dc.brush != nil && obj == gdiObject(dc.brush) {
		return false
	}
	if dc.pen != nil && obj == gdiObject(dc.pen) {
		return false
	}
	if dc.font != nil && obj == gdiObject(dc.font) {
		return false
	}
	if dc.palette != nil && obj == gdiObject(dc.palette) {
		return false
	}
	delete(dc.objects, ih)
	return true
}

func (dc *deviceContext) selectObject(ih uint32) bool {
	if ih&stockObjectFlag != 0 {
		stockID := ih &^ stockObjectFlag
		switch stockID {
		case 0, 1, 2, 3, 4, 5:
			dc.brush = stockBrush(stockID)
			return true
		case 6, 7, 8:
			dc.pen = stockPen(stockID)
			return true
		case 10: // SYSTEM_FONT approx
			dc.font = &fontObj{height: 12, weight: 400, face: "Microsoft YaHei"}
			return true
		}
		return false
	}
	obj, ok := dc.objects[ih]
	if !ok {
		return false
	}
	switch v := obj.(type) {
	case *brushObj:
		dc.brush = v
	case *penObj:
		dc.pen = v
	case *fontObj:
		dc.font = v
	case *paletteObj:
		dc.palette = v
	case *colorSpaceObj:
		dc.colorSpace = v
	default:
		return false
	}
	return true
}

func (dc *deviceContext) brushColor() color.RGBA {
	if dc.brush == nil || dc.brush.brush.Style == BS_NULL || dc.brush.brush.Style == BS_HOLLOW {
		return dc.bkColor.RGBA()
	}
	return dc.brush.brush.Color.RGBA()
}

// brushColorAt 取设备坐标 (x,y) 处画刷颜色；DIB 图案画刷按图案尺寸平铺。
func (dc *deviceContext) brushColorAt(x, y int) color.RGBA {
	if dc.brush != nil && dc.brush.pattern != nil {
		pb := dc.brush.pattern.Bounds()
		w, h := pb.Dx(), pb.Dy()
		if w > 0 && h > 0 {
			px := pb.Min.X + modPositive(x-int(dc.brushOrg.X), w)
			py := pb.Min.Y + modPositive(y-int(dc.brushOrg.Y), h)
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
	if dc.pen == nil || (dc.pen.style&PS_STYLE_MASK) == PS_NULL {
		return false
	}
	return !dc.pen.extended || dc.pen.brushStyle != BS_NULL
}

func (dc *deviceContext) penColor() color.RGBA {
	if !dc.hasPen() {
		return color.RGBA{A: 255}
	}
	return dc.pen.color.RGBA()
}

// extendedPenLength converts a LogPenEx logical/device length to the units
// consumed by render backends. Geometric lengths follow the DC transform;
// cosmetic lengths are device units and only gain raster supersampling. SVG
// output DPI scaling is applied later, once, by SVGDevice.
func (dc *deviceContext) extendedPenLength(v float64, geometric bool) float64 {
	var w float64
	if geometric {
		x0, y0 := dc.toDevice(0, 0)
		x1, y1 := dc.toDevice(v, 0)
		w = math.Hypot(x1-x0, y1-y0)
	} else {
		w = v
		if dc.pixelScale > 1 {
			w *= dc.pixelScale
		}
	}
	if math.IsInf(w, 0) || math.IsNaN(w) || w > math.MaxFloat32 {
		return math.MaxFloat32
	}
	if w < 0 {
		return 0
	}
	return w
}

// extendedPenDash returns PS_USERSTYLE dash/gap lengths in backend units.
// Entries stay in their declared order (odd counts repeat, as specified by
// both LogPenEx and SVG); lengths are not rounded to integral pen widths.
// Empty or all-zero arrays fall back to a solid stroke.
func (dc *deviceContext) extendedPenDash() []float64 {
	p := dc.pen
	if p == nil || !p.extended || (p.style&PS_STYLE_MASK) != PS_USERSTYLE || len(p.styleEntries) == 0 {
		return nil
	}
	geometric := p.style&PS_GEOMETRIC != 0
	dash := make([]float64, len(p.styleEntries))
	nonZero := false
	for i, entry := range p.styleEntries {
		dash[i] = dc.extendedPenLength(float64(entry), geometric)
		if dash[i] != 0 {
			nonZero = true
		}
	}
	if !nonZero {
		return nil
	}
	return dash
}

func (dc *deviceContext) penWidth() float64 {
	if dc.pen != nil && dc.pen.extended {
		w := dc.extendedPenLength(dc.pen.width, dc.pen.style&PS_GEOMETRIC != 0)
		if w < 1 {
			return 1
		}
		return w
	}
	logical := 1.0
	if dc.pen != nil && dc.pen.width >= 1 {
		logical = dc.pen.width
	}
	// 传统 CREATEPEN 笔宽为逻辑单位，须随世界/视口变换。
	x0, y0 := dc.toDevice(0, 0)
	x1, y1 := dc.toDevice(logical, 0)
	dx, dy := x1-x0, y1-y0
	w := math.Hypot(dx, dy)
	if math.IsInf(w, 0) || math.IsNaN(w) || w > math.MaxFloat32 {
		return math.MaxFloat32
	}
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
