package emf

import (
	"image"
	"image/color"
	"math"
)

// RenderBackend plays EMF primitives onto a RenderDevice (SVG by default).
type RenderBackend struct {
	dev          RenderDevice
	emf          *EMF
	own          bool
	skipBeginEnd bool
	maxW, maxH   float64
	pageW, pageH float64
	result       []byte
}

// RenderOption configures a RenderBackend.
type RenderOption func(*RenderBackend)

// WithRenderMaxWidth caps the output width in device units.
func WithRenderMaxWidth(w float64) RenderOption {
	return func(b *RenderBackend) { b.maxW = w }
}

// WithRenderMaxHeight caps the output height in device units.
func WithRenderMaxHeight(h float64) RenderOption {
	return func(b *RenderBackend) { b.maxH = h }
}

// NewRenderBackend wraps an existing RenderDevice (caller owns Begin/EndPage).
func NewRenderBackend(dev RenderDevice, opts ...RenderOption) *RenderBackend {
	b := &RenderBackend{dev: dev, skipBeginEnd: true}
	for _, opt := range opts {
		opt(b)
	}
	return b
}

// NewSVGBackend creates a backend that owns a built-in SVGDevice.
func NewSVGBackend(opts ...RenderOption) *RenderBackend {
	b := &RenderBackend{own: true, maxW: 720, maxH: 720}
	for _, opt := range opts {
		opt(b)
	}
	return b
}

// Bytes returns the SVG bytes produced by the backend.
func (b *RenderBackend) Bytes() []byte { return b.result }

func (b *RenderBackend) setMaxSize(w, h float64) {
	if w > 0 {
		b.maxW = w
	}
	if h > 0 {
		b.maxH = h
	}
}

func (b *RenderBackend) beginPlayback(e *EMF) {
	b.emf = e
	w, h := e.OutputSize(b.maxW, b.maxH)
	b.pageW = float64(w)
	b.pageH = float64(h)

	// Logical bounds as page size in points; dpi scales to OutputSize pixels.
	bw := float64(e.header.Bounds.Right - e.header.Bounds.Left)
	bh := float64(e.header.Bounds.Bottom - e.header.Bounds.Top)
	if bw < 1 {
		bw = b.pageW
	}
	if bh < 1 {
		bh = b.pageH
	}
	dpi := 72.0 * b.pageW / bw
	if dpi < 1 {
		dpi = 72
	}

	if b.own && !b.skipBeginEnd {
		b.dev = NewSVGDevice()
		b.dev.BeginPage(bw, bh, dpi)
	}
	if b.dev == nil {
		return
	}
	// EMF device coords are Y-down; SVGDevice is Y-up.
	b.dev.Concat(1, 0, 0, -1, 0, bh)
	// Offset so Bounds.Left/Top maps to origin.
	b.dev.Concat(1, 0, 0, 1, -float64(e.header.Bounds.Left), -float64(e.header.Bounds.Top))
}

func (b *RenderBackend) endPlayback() {
	if b.dev == nil {
		return
	}
	if b.own && !b.skipBeginEnd {
		b.dev.EndPage()
		b.result = b.dev.Bytes()
	}
}

func (b *RenderBackend) applyPen() bool {
	dc := &b.emf.dc
	if !dc.hasPen() {
		return false
	}
	c := dc.resolveColor(dc.pen.color)
	b.dev.SetStrokeRGB(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
	lw := dc.penWidth()
	b.dev.SetLineWidth(lw)
	switch dc.pen.style & PS_ENDCAP_MASK {
	case PS_ENDCAP_ROUND:
		b.dev.SetLineCap(1)
	case PS_ENDCAP_SQUARE:
		b.dev.SetLineCap(2)
	default:
		b.dev.SetLineCap(0)
	}
	switch dc.pen.style & PS_JOIN_MASK {
	case PS_JOIN_ROUND:
		b.dev.SetLineJoin(1)
	case PS_JOIN_BEVEL:
		b.dev.SetLineJoin(2)
	default:
		b.dev.SetLineJoin(0)
	}
	if dc.miterLimit > 0 {
		b.dev.SetMiterLimit(dc.miterLimit)
	}
	// penWidth() never returns less than 1.
	lineStyle := dc.pen.style & PS_STYLE_MASK
	if dc.pen.extended && lineStyle == PS_USERSTYLE {
		b.dev.SetDash(dc.extendedPenDash(), 0)
		return true
	}
	pw := int(lw)
	switch lineStyle {
	case PS_DASH:
		b.dev.SetDash([]float64{float64(pw * 10), float64(pw * 10)}, 0)
	case PS_DOT:
		b.dev.SetDash([]float64{float64(pw), float64(pw * 2)}, 0)
	case PS_DASHDOT:
		b.dev.SetDash([]float64{float64(pw * 10), float64(pw * 2), float64(pw), float64(pw * 2)}, 0)
	case PS_DASHDOTDOT:
		b.dev.SetDash([]float64{float64(pw * 10), float64(pw * 2), float64(pw), float64(pw * 2), float64(pw), float64(pw * 2)}, 0)
	default:
		b.dev.SetDash(nil, 0)
	}
	return true
}

func (b *RenderBackend) applyBrush() bool {
	dc := &b.emf.dc
	if !dc.hasBrush() {
		return false
	}
	c := dc.resolveColor(dc.brush.brush.Color)
	b.dev.SetFillRGB(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
	return true
}

func (b *RenderBackend) evenOdd() bool {
	return b.emf.dc.polyFillMode != WINDING
}

func (b *RenderBackend) mapPt(p PointL) (float64, float64) {
	return b.emf.dc.toDevicePoint(p)
}

func (b *RenderBackend) fillPolygon(points []PointL) {
	if b.dev == nil || len(points) < 3 || !b.applyBrush() {
		return
	}
	x0, y0 := b.mapPt(points[0])
	b.dev.MoveTo(x0, y0)
	for i := 1; i < len(points); i++ {
		x, y := b.mapPt(points[i])
		b.dev.LineTo(x, y)
	}
	b.dev.ClosePath()
	b.dev.Fill(b.evenOdd())
}

func (b *RenderBackend) strokePolyline(points []PointL) {
	if b.dev == nil || len(points) < 2 || !b.applyPen() {
		return
	}
	x0, y0 := b.mapPt(points[0])
	b.dev.MoveTo(x0, y0)
	for i := 1; i < len(points); i++ {
		x, y := b.mapPt(points[i])
		b.dev.LineTo(x, y)
	}
	b.dev.Stroke()
}

func (b *RenderBackend) strokeBezier(points []PointL) {
	if b.dev == nil || len(points) < 4 || !b.applyPen() {
		return
	}
	x0, y0 := b.mapPt(points[0])
	b.dev.MoveTo(x0, y0)
	for i := 1; i+2 < len(points); i += 3 {
		x1, y1 := b.mapPt(points[i])
		x2, y2 := b.mapPt(points[i+1])
		x3, y3 := b.mapPt(points[i+2])
		b.dev.CurveTo(x1, y1, x2, y2, x3, y3)
	}
	b.dev.Stroke()
}

func (b *RenderBackend) fillRect(r RectL) {
	if b.dev == nil || !b.applyBrush() {
		return
	}
	x1, y1 := b.emf.dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := b.emf.dc.toDevice(float64(r.Right), float64(r.Bottom))
	b.dev.Rect(math.Min(x1, x2), math.Min(y1, y2), math.Abs(x2-x1), math.Abs(y2-y1))
	b.dev.Fill(false)
}

func (b *RenderBackend) fillRectSolid(r RectL, c color.RGBA) {
	if b.dev == nil {
		return
	}
	x1, y1 := b.emf.dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := b.emf.dc.toDevice(float64(r.Right), float64(r.Bottom))
	b.dev.SetFillRGB(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
	b.dev.Rect(math.Min(x1, x2), math.Min(y1, y2), math.Abs(x2-x1), math.Abs(y2-y1))
	b.dev.Fill(false)
}

// invertRect：矢量后端无像素异或，按黑色常量近似 GDI DSTINVERT 的可见效果。
func (b *RenderBackend) invertRect(r RectL) {
	if b.dev == nil {
		return
	}
	x1, y1 := b.emf.dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := b.emf.dc.toDevice(float64(r.Right), float64(r.Bottom))
	b.dev.SetFillRGB(0, 0, 0)
	b.dev.Rect(math.Min(x1, x2), math.Min(y1, y2), math.Abs(x2-x1), math.Abs(y2-y1))
	b.dev.Fill(false)
}

func (b *RenderBackend) xorRect(r RectL, c color.RGBA) {
	if b.dev == nil {
		return
	}
	b.fillRectSolid(r, c)
}

func (b *RenderBackend) strokeRect(r RectL) {
	if b.dev == nil || !b.applyPen() {
		return
	}
	x1, y1 := b.emf.dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := b.emf.dc.toDevice(float64(r.Right), float64(r.Bottom))
	b.dev.Rect(math.Min(x1, x2), math.Min(y1, y2), math.Abs(x2-x1), math.Abs(y2-y1))
	b.dev.Stroke()
}

func (b *RenderBackend) ellipsePath(r RectL) (ok bool) {
	x1, y1 := b.emf.dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := b.emf.dc.toDevice(float64(r.Right), float64(r.Bottom))
	x, y := math.Min(x1, x2), math.Min(y1, y2)
	w, h := math.Abs(x2-x1), math.Abs(y2-y1)
	if w < 1 || h < 1 {
		return false
	}
	cx, cy := x+w/2, y+h/2
	rx, ry := w/2, h/2
	const k = 0.5522847498
	b.dev.MoveTo(cx+rx, cy)
	b.dev.CurveTo(cx+rx, cy+ry*k, cx+rx*k, cy+ry, cx, cy+ry)
	b.dev.CurveTo(cx-rx*k, cy+ry, cx-rx, cy+ry*k, cx-rx, cy)
	b.dev.CurveTo(cx-rx, cy-ry*k, cx-rx*k, cy-ry, cx, cy-ry)
	b.dev.CurveTo(cx+rx*k, cy-ry, cx+rx, cy-ry*k, cx+rx, cy)
	b.dev.ClosePath()
	return true
}

func (b *RenderBackend) fillEllipse(r RectL) {
	if b.dev == nil || !b.applyBrush() {
		return
	}
	if b.ellipsePath(r) {
		b.dev.Fill(false)
	}
}

func (b *RenderBackend) strokeEllipse(r RectL) {
	if b.dev == nil || !b.applyPen() {
		return
	}
	if b.ellipsePath(r) {
		b.dev.Stroke()
	}
}

func (b *RenderBackend) roundRectPath(r RectL, corner SizeL) {
	x1, y1 := b.emf.dc.toDevice(float64(r.Left), float64(r.Top))
	x2, y2 := b.emf.dc.toDevice(float64(r.Right), float64(r.Bottom))
	x, y := math.Min(x1, x2), math.Min(y1, y2)
	w, h := math.Abs(x2-x1), math.Abs(y2-y1)
	cx0, cy0 := b.emf.dc.toDevice(0, 0)
	cx1, cy1 := b.emf.dc.toDevice(float64(corner.CX), float64(corner.CY))
	rx := math.Abs(cx1-cx0) / 2
	ry := math.Abs(cy1-cy0) / 2
	if rx > w/2 {
		rx = w / 2
	}
	if ry > h/2 {
		ry = h / 2
	}
	const k = 0.5522847498
	b.dev.MoveTo(x+rx, y)
	b.dev.LineTo(x+w-rx, y)
	b.dev.CurveTo(x+w-rx+rx*k, y, x+w, y+ry-ry*k, x+w, y+ry)
	b.dev.LineTo(x+w, y+h-ry)
	b.dev.CurveTo(x+w, y+h-ry+ry*k, x+w-rx+rx*k, y+h, x+w-rx, y+h)
	b.dev.LineTo(x+rx, y+h)
	b.dev.CurveTo(x+rx-rx*k, y+h, x, y+h-ry+ry*k, x, y+h-ry)
	b.dev.LineTo(x, y+ry)
	b.dev.CurveTo(x, y+ry-ry*k, x+rx-rx*k, y, x+rx, y)
	b.dev.ClosePath()
}

func (b *RenderBackend) fillRoundRect(r RectL, corner SizeL) {
	if b.dev == nil || !b.applyBrush() {
		return
	}
	b.roundRectPath(r, corner)
	b.dev.Fill(false)
}

func (b *RenderBackend) strokeRoundRect(r RectL, corner SizeL) {
	if b.dev == nil || !b.applyPen() {
		return
	}
	b.roundRectPath(r, corner)
	b.dev.Stroke()
}

func (b *RenderBackend) drawArc(r RectL, start, end PointL, kind int) {
	if b == nil || b.dev == nil || b.emf == nil {
		return
	}
	// sampleArcPoints always yields at least two points.
	pts := sampleArcPoints(r, start, end, b.emf.dc.arcDir)
	if len(pts) == 0 {
		return
	}
	x0, y0 := b.mapPt(pts[0])
	b.dev.MoveTo(x0, y0)
	for i := 1; i < len(pts); i++ {
		x, y := b.mapPt(pts[i])
		b.dev.LineTo(x, y)
	}
	cx := (float64(r.Left) + float64(r.Right)) / 2
	cy := (float64(r.Top) + float64(r.Bottom)) / 2
	mx, my := b.emf.dc.toDevice(cx, cy)
	switch kind {
	case arcPie:
		b.dev.LineTo(mx, my)
		b.dev.ClosePath()
		doFill := b.applyBrush()
		doStroke := b.applyPen()
		switch {
		case doFill && doStroke:
			b.dev.FillStroke(b.evenOdd())
		case doFill:
			b.dev.Fill(b.evenOdd())
		case doStroke:
			b.dev.Stroke()
		default:
			b.dev.EndPath()
		}
	case arcChord:
		b.dev.ClosePath()
		doFill := b.applyBrush()
		doStroke := b.applyPen()
		switch {
		case doFill && doStroke:
			b.dev.FillStroke(b.evenOdd())
		case doFill:
			b.dev.Fill(b.evenOdd())
		case doStroke:
			b.dev.Stroke()
		default:
			b.dev.EndPath()
		}
	default:
		if b.applyPen() {
			b.dev.Stroke()
		} else {
			b.dev.EndPath()
		}
	}
}

func (b *RenderBackend) fillPath(dc *deviceContext) {
	if b.dev == nil || !b.applyBrush() {
		return
	}
	b.emitPath(dc)
	// WIDENPATH 的点集是各段加宽四边形的并集，按非零环绕求并。
	b.dev.Fill(!dc.path.widened && b.evenOdd())
}

func (b *RenderBackend) strokePath(dc *deviceContext) {
	if b.dev == nil || !b.applyPen() {
		return
	}
	b.emitPath(dc)
	b.dev.Stroke()
}

func (b *RenderBackend) emitPath(dc *deviceContext) {
	started := false
	for _, pt := range dc.path.pts {
		if pt.Close {
			if started {
				b.dev.ClosePath()
			}
			continue
		}
		if pt.Move || !started {
			x, y := b.mapPt(pt.P)
			b.dev.MoveTo(x, y)
			started = true
			continue
		}
		if pt.Curve {
			x1, y1 := b.mapPt(pt.C1)
			x2, y2 := b.mapPt(pt.C2)
			x3, y3 := b.mapPt(pt.P)
			b.dev.CurveTo(x1, y1, x2, y2, x3, y3)
			continue
		}
		x, y := b.mapPt(pt.P)
		b.dev.LineTo(x, y)
	}
}

func (b *RenderBackend) drawDIB(dest PointL, destSize SizeL, src image.Image) {
	if b.dev == nil || src == nil {
		return
	}
	w := float64(destSize.CX)
	h := float64(destSize.CY)
	if destSize.CX == 0 {
		w = float64(src.Bounds().Dx())
	}
	if destSize.CY == 0 {
		h = float64(src.Bounds().Dy())
	}
	x1, y1 := b.emf.dc.toDevice(float64(dest.X), float64(dest.Y))
	x2, y2 := b.emf.dc.toDevice(float64(dest.X)+w, float64(dest.Y)+h)
	x, y := math.Min(x1, x2), math.Min(y1, y2)
	ww, hh := math.Abs(x2-x1), math.Abs(y2-y1)
	b.dev.DrawImage(src, ww, 0, 0, hh, x, y)
}

// drawDIBScanlines 是 SETDIBITSTODEVICE 的矢量近似：RenderDevice 无逐扫描线
// 原语，忽略零散扫描线写入。
func (b *RenderBackend) drawDIBScanlines(_ []dibScanRow) {}

// patBltROP3 是矢量后端的近似：像素运算不可用，只保留可表达的常量结果与
// 图案填充（PATCOPY 类按当前画刷实心近似）。
func (b *RenderBackend) patBltROP3(r RectL, rop uint32) {
	if b.dev == nil || b.emf == nil {
		return
	}
	switch rop3Op(rop) {
	case 0x00:
		b.fillRectSolid(r, color.RGBA{A: 255})
	case 0xFF:
		b.fillRectSolid(r, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	case 0x55:
		b.invertRect(r)
	case 0xAA:
		// DSTCOPY: nothing to draw.
	default:
		if b.emf.dc.hasBrush() {
			b.fillRect(r)
		}
	}
}

// stretchROP 是矢量后端的近似：忽略 ROP3 组合与负尺寸翻转，按 SRCCOPY 覆盖
// 目标矩形。
func (b *RenderBackend) stretchROP(dest PointL, destSize SizeL, _ PointL, _ SizeL, _ uint32, img image.Image) {
	b.drawDIB(dest, destSize, img)
}

func (b *RenderBackend) drawText(x, y float64, text string, dc *deviceContext) {
	if b.dev == nil || text == "" {
		return
	}
	fh := 12.0
	name := "Microsoft YaHei"
	bold := false
	italic := false
	if dc.font != nil {
		if dc.font.height != 0 {
			fh = math.Abs(float64(dc.font.height))
		}
		if dc.font.face != "" {
			name = dc.font.face
		}
		bold = dc.font.weight >= 600
		italic = dc.font.italic != 0
	}
	fill := dc.resolveColor(dc.textColor)
	// MS-EMF TextAlignmentMode：TA_TOP 基线=y+ascent（非整字高）。
	ascent, descent := textAscentDescent(fh)
	ty := y
	vAlign := dc.textAlign & 0x18
	switch {
	case vAlign == TA_BASELINE:
	case vAlign == TA_BOTTOM:
		ty = y - descent
	default:
		ty = y + ascent
	}
	// 水平对齐：TA_CENTER / TA_RIGHT 按估算宽度调整起点。
	tx := x
	horiz := dc.textAlign & 0x06
	switch horiz {
	case TA_CENTER:
		tx -= textWidth(text, fh) / 2
	case TA_RIGHT:
		tx -= textWidth(text, fh)
	}
	// ETO_CLIPPED：绘制期间把裁剪区与文本矩形求交。
	if dc.textOpts&ETO_CLIPPED != 0 && dc.textRectValid {
		clip := textDeviceRect(dc, dc.textRect)
		b.dev.Push()
		b.dev.Rect(float64(clip.Left), float64(clip.Top),
			float64(clip.Right-clip.Left), float64(clip.Bottom-clip.Top))
		b.dev.Clip(false)
		b.dev.EndPath()
		defer b.dev.Pop()
	}
	if len(dc.textDx) == 0 && dc.textOpts&(ETO_PDY|ETO_RTLREADING) == 0 {
		b.dev.DrawTextStyled(text, fh, fill, name, bold, italic, fh, 0, 0, -fh, tx, ty)
		return
	}
	scx, scy := textLogicalToDeviceDelta(dc, 1, 1)
	if scx == 0 {
		scx = 1
	}
	if scy == 0 {
		scy = 1
	}
	runes := []rune(text)
	tl := textGlyphOffsets(runes, dc.textDx, dc.textOpts, scx, scy, textDefaultStep(fh)*scx)
	for i, r := range runes {
		b.dev.DrawTextStyled(string(r), fh, fill, name, bold, italic, fh, 0, 0, -fh, tx+tl.xs[i], ty+tl.ys[i])
	}
}

func (b *RenderBackend) drawPixel(x, y float64, c ColorRef) {
	if b.dev == nil {
		return
	}
	rgba := b.emf.dc.resolveColor(c)
	b.dev.SetFillRGB(float64(rgba.R)/255, float64(rgba.G)/255, float64(rgba.B)/255)
	b.dev.Rect(x, y, 1, 1)
	b.dev.Fill(false)
}

// RenderToSVG plays an EMF onto a built-in SVGDevice and returns SVG bytes.
func RenderToSVG(data []byte, maxW, maxH float64) ([]byte, error) {
	b := NewSVGBackend(WithRenderMaxWidth(maxW), WithRenderMaxHeight(maxH))
	e, err := Parse(data, b)
	if err != nil {
		return nil, err
	}
	if err := e.Play(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// PlayOnDevice plays an EMF onto an already-open RenderDevice page.
func PlayOnDevice(data []byte, dev RenderDevice, maxW, maxH float64) error {
	b := NewRenderBackend(dev, WithRenderMaxWidth(maxW), WithRenderMaxHeight(maxH))
	e, err := Parse(data, b)
	if err != nil {
		return err
	}
	return e.Play()
}

var _ Device = (*RenderBackend)(nil)
