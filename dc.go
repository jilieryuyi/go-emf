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
	textBreakExtra    int32 // SETTEXTJUSTIFICATION nBreakExtra, logical units
	textJustification int32 // SETTEXTJUSTIFICATION nBreakCount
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
	// clipExpr 非 nil 时是完整有效裁剪的表达式表示（含任意路径裁剪）。
	// 此时 clip/metaClip 均为 nil 且 metaSet 为 false，避免两套状态并存。
	clipExpr *clipNode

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
		// GDI 默认 DC：背景色白、文字色黑。bkMode 零值表示尚未 SETBKMODE，
		// 语义等同 OPAQUE（仅 BK_TRANSPARENT 抑制纹理/文字的背景像素）。
		bkColor:   ColorRef{Red: 0xFF, Green: 0xFF, Blue: 0xFF},
		textColor: ColorRef{},
	}
	dc.windowExt = SizeL{CX: 1, CY: 1}
	dc.viewExt = SizeL{CX: 1, CY: 1}
	dc.brush = stockBrush(0)
	dc.pen = stockPen(7)
	return dc
}

// clone 创建共享同一对象图规则的独立快照：同一旧对象的所有引用（对象表
// 别名及当前选中字段）都映射到同一个克隆，快照内部链接保持一致。
// 图案画刷/画笔的只读解码像素可共享；其余可变对象字段和切片均独立存储。
func (dc *deviceContext) clone() deviceContext {
	cp := *dc
	cp.objects = make(map[uint32]gdiObject, len(dc.objects))
	clones := make(map[gdiObject]gdiObject, len(dc.objects)+5)
	clone := func(obj gdiObject) gdiObject {
		if obj == nil {
			return nil
		}
		if c, ok := clones[obj]; ok {
			return c
		}
		c := cloneGDIObject(obj)
		clones[obj] = c
		return c
	}
	for k, v := range dc.objects {
		cp.objects[k] = clone(v)
	}
	if dc.brush != nil {
		cp.brush = clone(dc.brush).(*brushObj)
	} else {
		cp.brush = nil
	}
	if dc.pen != nil {
		cp.pen = clone(dc.pen).(*penObj)
	} else {
		cp.pen = nil
	}
	if dc.font != nil {
		cp.font = clone(dc.font).(*fontObj)
	} else {
		cp.font = nil
	}
	if dc.palette != nil {
		cp.palette = clone(dc.palette).(*paletteObj)
	} else {
		cp.palette = nil
	}
	if dc.colorSpace != nil {
		cp.colorSpace = clone(dc.colorSpace).(*colorSpaceObj)
	} else {
		cp.colorSpace = nil
	}
	if dc.clip != nil {
		cp.clip = dc.clip.clone()
	}
	if dc.metaClip != nil {
		cp.metaClip = dc.metaClip.clone()
	}
	cp.clipExpr = dc.clipExpr.clone()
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
	case 8: // NULL_PEN: colour is irrelevant for a null pen.
		return &penObj{width: 1, color: ColorRef{0, 0, 0, 0}, style: PS_NULL}
	default:
		return &penObj{width: 1, color: ColorRef{0, 0, 0, 0}, style: PS_SOLID}
	}
}

// stockDefaultPalette 提供设备默认调色板（MS-EMF §2.1.31 DEFAULT_PALETTE）
// 的确定性本地近似：前 20 项为 Windows 默认静态系统调色板，其余槽位补
// 不透明黑。参考渲染器（emf-converter）即按该 20 色映射 PALETTEINDEX。
func stockDefaultPalette() *paletteObj {
	entries := make([]color.RGBA, 256)
	for i := range entries {
		entries[i] = color.RGBA{A: 255}
	}
	static := []color.RGBA{
		{0, 0, 0, 255},       // 0  BLACK
		{128, 0, 0, 255},     // 1  DARK_RED
		{0, 128, 0, 255},     // 2  DARK_GREEN
		{128, 128, 0, 255},   // 3  DARK_YELLOW
		{0, 0, 128, 255},     // 4  DARK_BLUE
		{128, 0, 128, 255},   // 5  DARK_MAGENTA
		{0, 128, 128, 255},   // 6  DARK_CYAN
		{192, 192, 192, 255}, // 7  LIGHT_GRAY
		{192, 220, 192, 255}, // 8  MONEY_GREEN
		{166, 202, 240, 255}, // 9  SKY_BLUE
		{255, 251, 240, 255}, // 10 CREAM
		{160, 160, 164, 255}, // 11 MEDIUM_GRAY
		{128, 128, 128, 255}, // 12 GRAY
		{255, 0, 0, 255},     // 13 RED
		{0, 255, 0, 255},     // 14 GREEN
		{255, 255, 0, 255},   // 15 YELLOW
		{0, 0, 255, 255},     // 16 BLUE
		{255, 0, 255, 255},   // 17 MAGENTA
		{0, 255, 255, 255},   // 18 CYAN
		{255, 255, 255, 255}, // 19 WHITE
	}
	copy(entries, static)
	return &paletteObj{entries: entries}
}

// validColorRefReserved 判断 ColorRef.Reserved 高字节是否属于已接受的
// 编码：0x00 为 RGB 直色；0x01 为 PALETTEINDEX；0x02 为 PALETTERGB；
// 0x10 见于部分生成器的直色画刷（参考渲染器按直色处理）。其余值仍拒绝。
func validColorRefReserved(v uint8) bool {
	switch v {
	case 0x00, 0x01, 0x02, 0x10:
		return true
	}
	return false
}

// resolveColor 把 ColorRef 解析为不透明 RGBA。Reserved==0x01 表示低字节
// （Red 字段）为调色板索引：使用当前选中调色板，未选中时回退系统默认
// 调色板，索引越界返回黑色。其余合法高字节一律按 RGB 直色解释。
func (dc *deviceContext) resolveColor(c ColorRef) color.RGBA {
	if c.Reserved == 0x01 {
		pal := dc.palette
		if pal == nil {
			pal = stockDefaultPalette()
		}
		idx := int(c.Red)
		if idx < 0 || idx >= len(pal.entries) {
			return color.RGBA{A: 255}
		}
		out := pal.entries[idx]
		out.A = 255
		return out
	}
	return color.RGBA{R: c.Red, G: c.Green, B: c.Blue, A: 255}
}

// cloneGDIObject 复制需要隔离的可变对象字段。brushObj/penObj 的 pattern
// 仅作为只读的已解码像素读取，因此不复制其 backing。
func cloneGDIObject(obj gdiObject) gdiObject {
	switch v := obj.(type) {
	case *regionObj:
		return v.clone()
	case *paletteObj:
		if v == nil {
			return v
		}
		return &paletteObj{entries: append([]color.RGBA(nil), v.entries...)}
	case *colorSpaceObj:
		if v == nil {
			return v
		}
		return &colorSpaceObj{kind: v.kind, data: append([]byte(nil), v.data...)}
	case *penObj:
		if v == nil {
			return v
		}
		cp := *v
		cp.styleEntries = append([]uint32(nil), v.styleEntries...)
		return &cp
	case *brushObj:
		if v == nil {
			return v
		}
		cp := *v
		return &cp
	case *fontObj:
		if v == nil {
			return v
		}
		cp := *v
		return &cp
	default:
		return obj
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
	// MS-EMF §3.1.1.1 / §2.3.8.3: deleting the selected object restores the
	// default stock object of that type instead of rejecting the deletion.
	if dc.brush != nil && obj == gdiObject(dc.brush) {
		dc.brush = stockBrush(0)
	}
	if dc.pen != nil && obj == gdiObject(dc.pen) {
		dc.pen = stockPen(7)
	}
	if dc.font != nil && obj == gdiObject(dc.font) {
		dc.font = nil
	}
	if dc.palette != nil && obj == gdiObject(dc.palette) {
		dc.palette = nil
	}
	if dc.colorSpace != nil && obj == gdiObject(dc.colorSpace) {
		dc.colorSpace = nil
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
		case 10: // 私有 helper 的旧近似；线格式 SELECTOBJECT 入口不会把 0xA 当作 SYSTEM_FONT。
			dc.font = &fontObj{height: 12, weight: 400, face: "Microsoft YaHei"}
			return true
		case 0x0D: // SYSTEM_FONT 的确定性本地近似。
			dc.font = &fontObj{height: 12, weight: 400, face: "Microsoft YaHei"}
			return true
		case defaultPaletteStockID:
			pal := stockDefaultPalette()
			dc.palette = pal
			return true
		case stockDCBrushID:
			// DC_BRUSH 是独立于背景/文字颜色的纯色画刷；当前没有独立的
			// DC 画刷颜色状态，默认值取 WHITE_BRUSH（§2.1.31）。
			dc.brush = stockBrush(0)
			return true
		case stockDCPenID:
			// DC_PEN 的默认值取 BLACK_PEN，不借用文字颜色。
			dc.pen = stockPen(7)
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
		return dc.resolveColor(dc.bkColor)
	}
	return dc.resolveColor(dc.brush.brush.Color)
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
	return dc.resolveColor(dc.pen.color)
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
