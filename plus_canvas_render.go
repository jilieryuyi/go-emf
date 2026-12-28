package emf

import (
	"image"
	"image/color"
	"math"
)

// RenderBackend 的 EMF+ 画布实现：把 EMF+ 图元输出为矢量指令。

var _ plusCanvas = (*RenderBackend)(nil)

// plusSetColor 设定填充或描边颜色与透明度。
func (b *RenderBackend) plusSetColor(c color.RGBA) {
	b.dev.SetFillRGB(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
	b.dev.SetFillOpacity(float64(c.A) / 255)
}

func (b *RenderBackend) plusPushClip(clip *plusClip) bool {
	if b.dev == nil {
		return false
	}
	b.dev.Push()
	b.plusApplyClip(b.dev, clip)
	return true
}

func (b *RenderBackend) plusApplyClip(dev RenderDevice, clip *plusClip) {
	if clip == nil {
		return
	}
	switch clip.op {
	case clipOpInfinite:
		return
	case clipOpEmpty:
		dev.Rect(0, 0, 0, 0)
		dev.Clip(false)
		return
	case clipOpShape:
		b.plusEmitClipShape(clip)
		return
	case clipOpIntersect:
		b.plusApplyClip(dev, clip.a)
		b.plusApplyClip(dev, clip.b)
		return
	default:
		// 仅支持交集语义；并/差等退化为包围盒裁剪。
		if x0, y0, x1, y1, ok := clip.bounds(); ok {
			dev.Rect(x0, y0, x1-x0, y1-y0)
			dev.Clip(false)
		}
	}
}

func (b *RenderBackend) plusEmitClipShape(c *plusClip) {
	if len(c.polys) == 0 {
		return
	}
	for _, poly := range c.polys {
		if len(poly) < 3 {
			continue
		}
		b.dev.MoveTo(poly[0].X, poly[0].Y)
		for _, p := range poly[1:] {
			b.dev.LineTo(p.X, p.Y)
		}
		b.dev.ClosePath()
	}
	b.dev.Clip(c.evenOdd)
}

func (b *RenderBackend) plusClear(clip *plusClip, c color.RGBA) {
	if b.dev == nil {
		return
	}
	b.dev.Push()
	if clip != nil && clip.op != clipOpInfinite {
		if x0, y0, x1, y1, ok := clip.bounds(); ok {
			b.dev.Rect(x0, y0, x1-x0, y1-y0)
			b.dev.Clip(false)
		}
	}
	b.dev.SetFillRGB(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
	b.dev.SetFillOpacity(float64(c.A) / 255)
	b.dev.Rect(0, 0, b.pageW, b.pageH)
	b.dev.Fill(false)
	b.dev.Pop()
}

func (b *RenderBackend) plusFillPolys(polys [][]plusPt, evenOdd bool, br *plusBrush, clip *plusClip) {
	if b.dev == nil || br == nil || len(polys) == 0 {
		return
	}
	b.plusPushClip(clip)
	b.plusSetColor(plusBrushRepresentativeColor(br))
	emitted := false
	for _, poly := range polys {
		if len(poly) < 3 {
			continue
		}
		b.dev.MoveTo(poly[0].X, poly[0].Y)
		for _, p := range poly[1:] {
			b.dev.LineTo(p.X, p.Y)
		}
		b.dev.ClosePath()
		emitted = true
	}
	if emitted {
		b.dev.Fill(evenOdd)
	}
	b.dev.Pop()
}

func (b *RenderBackend) plusStrokeCurves(segs []plusCurve, pen *plusPen, clip *plusClip, matrix plusMatrix) {
	if b.dev == nil || pen == nil || len(segs) == 0 {
		return
	}
	b.plusPushClip(clip)
	c := plusBrushRepresentativeColor(&pen.brush)
	b.dev.SetStrokeRGB(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
	b.dev.SetStrokeOpacity(float64(c.A) / 255)
	width := pen.width * plusPenScale(b.emf, pen, matrix)
	if width < 1 {
		width = 1
	}
	b.dev.SetLineWidth(width)
	if pen.dash != nil {
		b.dev.SetDash(pen.dash, pen.dashOffset)
	} else {
		b.dev.SetDash(nil, 0)
	}
	b.dev.Push()
	for _, s := range segs {
		b.dev.MoveTo(s.start.X, s.start.Y)
		if s.isCurve {
			b.dev.CurveTo(s.c1.X, s.c1.Y, s.c2.X, s.c2.Y, s.end.X, s.end.Y)
		} else {
			b.dev.LineTo(s.end.X, s.end.Y)
		}
	}
	b.dev.Stroke()
	b.dev.Pop()
	b.dev.Pop()
}

func (b *RenderBackend) plusDrawImage(img image.Image, dst [4]plusPt, src plusRectF, attrs *plusImageAttrs, clip *plusClip) {
	if b.dev == nil || img == nil {
		return
	}
	ul, ur, _, ll := dst[0], dst[1], dst[2], dst[3]
	ex := plusPt{ur.X - ul.X, ur.Y - ul.Y}
	ey := plusPt{ll.X - ul.X, ll.Y - ul.Y}
	if math.Abs(ex.X*ey.Y-ex.Y*ey.X) < 1e-12 {
		return
	}
	b.plusPushClip(clip)
	b.dev.DrawImage(plusCropImage(img, src), ex.X, ex.Y, ey.X, ey.Y, ul.X, ul.Y)
	b.dev.Pop()
}

// plusCropImage crops img to the pixel sub-rectangle src (no-op when full).
func plusCropImage(img image.Image, src plusRectF) image.Image {
	b := img.Bounds()
	if src.W <= 0 || src.H <= 0 {
		return img
	}
	if src.X <= 0 && src.Y <= 0 && src.X+src.W >= float64(b.Dx()) && src.Y+src.H >= float64(b.Dy()) {
		return img
	}
	rgba := toRGBA(img)
	rb := rgba.Bounds()
	r := image.Rect(
		rb.Min.X+int(math.Floor(src.X)),
		rb.Min.Y+int(math.Floor(src.Y)),
		rb.Min.X+int(math.Ceil(src.X+src.W)),
		rb.Min.Y+int(math.Ceil(src.Y+src.H)),
	).Intersect(rb)
	if r.Empty() {
		return img
	}
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			out.SetRGBA(x, y, rgba.RGBAAt(r.Min.X+x, r.Min.Y+y))
		}
	}
	return out
}

func (b *RenderBackend) plusDrawString(text string, font *plusFont, br *plusBrush, layout plusRectF, format *plusStringFormat, clip *plusClip) {
	if b.dev == nil || text == "" {
		return
	}
	fh := plusFontPixelSize(b.emf, font)
	lines := plusWrapText(text, fh, layout.W, format)
	lineH := fh * 1.2
	if format != nil && format.leading > 0 {
		lineH += format.leading
	}
	name := "Microsoft YaHei"
	if font != nil && font.family != "" {
		name = font.family
	}
	bold := font != nil && font.style&1 != 0
	italic := font != nil && font.style&2 != 0
	c := plusBrushRepresentativeColor(br)
	b.plusPushClip(clip)
	for i, line := range lines {
		if line == "" {
			continue
		}
		lr := layout
		lr.Y = layout.Y + float64(i)*lineH
		lr.H = fh
		x, baseline, _ := plusTextOrigin(line, font, &lr, format, fh)
		b.dev.DrawTextStyled(line, fh, c, name, bold, italic, fh, 0, 0, -fh, x, baseline)
	}
	b.dev.Pop()
}
