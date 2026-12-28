package emf

import (
	"image"
	"image/color"
	"math"
	"sort"
	"strings"
)

// RasterDevice 的 EMF+ 画布实现：扫描线填充、曲线描边、图像与文本。

var _ plusCanvas = (*RasterDevice)(nil)

type plusCross struct {
	x  float64
	dir int
}

// plusAllow reports whether device pixel (x,y) is inside both the GDI clip and
// the EMF+ clip expression.
func (d *RasterDevice) plusAllow(x, y int, clip *plusClip) bool {
	if d.img == nil || !image.Pt(x, y).In(d.img.Bounds()) {
		return false
	}
	if !d.inClip(x, y) {
		return false
	}
	if clip != nil && !clip.contains(float64(x)+0.5, float64(y)+0.5) {
		return false
	}
	return true
}

func (d *RasterDevice) plusPlot(x, y int, clip *plusClip, c color.RGBA) {
	if c.A == 0 {
		return
	}
	if !d.plusAllow(x, y, clip) {
		return
	}
	d.compositePixel(x, y, c)
}

func (d *RasterDevice) plusClear(clip *plusClip, c color.RGBA) {
	if d.img == nil {
		return
	}
	b := d.img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if !d.plusAllow(x, y, clip) {
				continue
			}
			if c.A == 255 {
				d.img.SetRGBA(x, y, c)
			} else {
				d.compositePixel(x, y, c)
			}
		}
	}
}

func (d *RasterDevice) plusFillPolys(polys [][]plusPt, evenOdd bool, br *plusBrush, clip *plusClip) {
	if d.img == nil || br == nil || len(polys) == 0 {
		return
	}
	colorAt := func(x, y float64) color.RGBA {
		return plusBrushColorAt(d.emf, br, x, y)
	}
	d.plusFillColor(polys, evenOdd, clip, colorAt)
}

// plusFillColor scans polygons with a per-pixel color callback.
func (d *RasterDevice) plusFillColor(polys [][]plusPt, evenOdd bool, clip *plusClip, colorAt func(x, y float64) color.RGBA) {
	if d.img == nil || len(polys) == 0 {
		return
	}
	var edges [][4]float64
	dirs := []int{}
	minY, maxY := math.Inf(1), math.Inf(-1)
	minX, maxX := math.Inf(1), math.Inf(-1)
	for _, poly := range polys {
		n := len(poly)
		if n < 3 {
			continue
		}
		for i := 0; i < n; i++ {
			a := poly[i]
			b := poly[(i+1)%n]
			if a.X < minX {
				minX = a.X
			}
			if a.X > maxX {
				maxX = a.X
			}
			if a.Y < minY {
				minY = a.Y
			}
			if a.Y > maxY {
				maxY = a.Y
			}
			if a.Y == b.Y {
				continue
			}
			edges = append(edges, [4]float64{a.X, a.Y, b.X, b.Y})
			if b.Y > a.Y {
				dirs = append(dirs, 1)
			} else {
				dirs = append(dirs, -1)
			}
		}
	}
	if len(edges) == 0 || math.IsInf(minY, 0) {
		return
	}
	bounds := d.img.Bounds()
	x0 := int(math.Floor(math.Max(minX, float64(bounds.Min.X))))
	x1 := int(math.Ceil(math.Min(maxX, float64(bounds.Max.X))))
	y0 := int(math.Floor(math.Max(minY, float64(bounds.Min.Y))))
	y1 := int(math.Ceil(math.Min(maxY, float64(bounds.Max.Y))))
	if clip != nil {
		cx0, cy0, cx1, cy1, ok := clip.bounds()
		if ok {
			x0 = int(math.Max(float64(x0), math.Floor(cx0)))
			y0 = int(math.Max(float64(y0), math.Floor(cy0)))
			x1 = int(math.Min(float64(x1), math.Ceil(cx1)))
			y1 = int(math.Min(float64(y1), math.Ceil(cy1)))
		}
	}
	var crosses []plusCross
	for y := y0; y < y1; y++ {
		sy := float64(y) + 0.5
		crosses = crosses[:0]
		for i, e := range edges {
			ay, by := e[1], e[3]
			if (ay <= sy && by > sy) || (by <= sy && ay > sy) {
				t := (sy - ay) / (by - ay)
				crosses = append(crosses, plusCross{x: e[0] + (e[2]-e[0])*t, dir: dirs[i]})
			}
		}
		if len(crosses) < 2 {
			continue
		}
		sort.Slice(crosses, func(i, j int) bool { return crosses[i].x < crosses[j].x })
		i := 0
		for i < len(crosses) {
			var xa, xb float64
			if evenOdd {
				// Closed polygons always produce an even number of crossings.
				xa = crosses[i].x
				xb = crosses[i+1].x
				i += 2
			} else {
				winding := 0
				start := i
				for i < len(crosses) {
					winding += crosses[i].dir
					i++
					if winding == 0 {
						break
					}
				}
				xa = crosses[start].x
				xb = crosses[i-1].x
			}
			px0 := int(math.Floor(xa))
			px1 := int(math.Ceil(xb))
			if px0 < x0 {
				px0 = x0
			}
			if px1 > x1 {
				px1 = x1
			}
			for x := px0; x < px1; x++ {
				cx := float64(x) + 0.5
				if cx < xa || cx >= xb {
					continue
				}
				if !d.plusAllow(x, y, clip) {
					continue
				}
				c := colorAt(cx, sy)
				if c.A == 0 {
					continue
				}
				d.compositePixel(x, y, c)
			}
		}
	}
}

// plusStrokeCurves flattens curves and strokes them with pen settings.
func (d *RasterDevice) plusStrokeCurves(segs []plusCurve, pen *plusPen, clip *plusClip, matrix plusMatrix) {
	if d.img == nil || pen == nil || len(segs) == 0 {
		return
	}
	width := pen.width * plusPenScale(d.emf, pen, matrix)
	if width <= 0 {
		width = 1
	}
	if width < 1 {
		width = 1
	}
	hw := width / 2
	colorAt := func(x, y float64) color.RGBA {
		return plusBrushColorAt(d.emf, &pen.brush, x, y)
	}
	var polys [][]plusPt
	addSeg := func(a, b plusPt) {
		dx, dy := b.X-a.X, b.Y-a.Y
		l := math.Hypot(dx, dy)
		if l < 1e-6 {
			return
		}
		nx, ny := -dy/l*hw, dx/l*hw
		quad := []plusPt{
			{a.X + nx, a.Y + ny},
			{a.X - nx, a.Y - ny},
			{b.X - nx, b.Y - ny},
			{b.X + nx, b.Y + ny},
		}
		polys = append(polys, quad)
		if hw >= 0.75 {
			polys = append(polys, plusCirclePoly(a.X, a.Y, hw))
			polys = append(polys, plusCirclePoly(b.X, b.Y, hw))
		}
	}
	for _, s := range segs {
		if s.isCurve {
			pts := flattenCubicF(s.start, s.c1, s.c2, s.end)
			prev := s.start
			for _, p := range pts {
				addSeg(prev, p)
				prev = p
			}
			continue
		}
		addSeg(s.start, s.end)
	}
	if len(polys) == 0 {
		return
	}
	d.plusFillColor(polys, false, clip, colorAt)
}

func plusCirclePoly(cx, cy, r float64) []plusPt {
	const n = 12
	out := make([]plusPt, n)
	for i := 0; i < n; i++ {
		a := 2 * math.Pi * float64(i) / n
		out[i] = plusPt{cx + r*math.Cos(a), cy + r*math.Sin(a)}
	}
	return out
}

// plusDrawImage maps an image onto a destination parallelogram.
func (d *RasterDevice) plusDrawImage(img image.Image, dst [4]plusPt, src plusRectF, attrs *plusImageAttrs, clip *plusClip) {
	if d.img == nil || img == nil {
		return
	}
	srcRGBA := toRGBA(img)
	sb := srcRGBA.Bounds()
	if sb.Dx() <= 0 || sb.Dy() <= 0 {
		return
	}
	ul, ur, lr, ll := dst[0], dst[1], dst[2], dst[3]
	// 平行四边形假设：dst[3] = ul + (ll - ul)。使用仿射逆映射。
	ex := plusPt{ur.X - ul.X, ur.Y - ul.Y}
	ey := plusPt{ll.X - ul.X, ll.Y - ul.Y}
	det := ex.X*ey.Y - ex.Y*ey.X
	if math.Abs(det) < 1e-12 {
		return
	}
	invDet := 1 / det
	wrap := 0
	clampCol := color.RGBA{A: 255}
	if attrs != nil {
		wrap = attrs.wrapMode
		clampCol = attrs.clampColor
	}
	if src.W <= 0 {
		src.W = float64(sb.Dx())
	}
	if src.H <= 0 {
		src.H = float64(sb.Dy())
	}
	minX := math.Min(math.Min(ul.X, ur.X), math.Min(lr.X, ll.X))
	maxX := math.Max(math.Max(ul.X, ur.X), math.Max(lr.X, ll.X))
	minY := math.Min(math.Min(ul.Y, ur.Y), math.Min(lr.Y, ll.Y))
	maxY := math.Max(math.Max(ul.Y, ur.Y), math.Max(lr.Y, ll.Y))
	bounds := d.img.Bounds()
	x0 := int(math.Floor(math.Max(minX, float64(bounds.Min.X))))
	x1 := int(math.Ceil(math.Min(maxX, float64(bounds.Max.X))))
	y0 := int(math.Floor(math.Max(minY, float64(bounds.Min.Y))))
	y1 := int(math.Ceil(math.Min(maxY, float64(bounds.Max.Y))))
	if clip != nil && clip.op != clipOpInfinite {
		if cx0, cy0, cx1, cy1, ok := clip.bounds(); ok {
			x0 = int(math.Max(float64(x0), math.Floor(cx0)))
			y0 = int(math.Max(float64(y0), math.Floor(cy0)))
			x1 = int(math.Min(float64(x1), math.Ceil(cx1)))
			y1 = int(math.Min(float64(y1), math.Ceil(cy1)))
		}
	}
	// 各向异性过滤：在像素尺寸大于源尺寸时做 2×2 超采样。
	aa := 1
	if (x1-x0) > int(math.Abs(src.W)) || (y1-y0) > int(math.Abs(src.H)) {
		aa = 2
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if !d.plusAllow(x, y, clip) {
				continue
			}
			var accR, accG, accB, accA float64
			count := 0
			for sy := 0; sy < aa; sy++ {
				for sx := 0; sx < aa; sx++ {
					px := float64(x) + (float64(sx)+0.5)/float64(aa)
					py := float64(y) + (float64(sy)+0.5)/float64(aa)
					dx := px - ul.X
					dy := py - ul.Y
					u := (dx*ey.Y - dy*ey.X) * invDet
					v := (ex.X*dy - ex.Y*dx) * invDet
					if u < 0 || u >= 1 || v < 0 || v >= 1 {
						continue
					}
					c := plusSampleImageAt(srcRGBA, sb, src, ul, ex, ey, u, v, wrap, clampCol)
					accR += float64(c.R)
					accG += float64(c.G)
					accB += float64(c.B)
					accA += float64(c.A)
					count++
				}
			}
			if count == 0 {
				continue
			}
			c := color.RGBA{
				R: uint8(accR/float64(count) + 0.5),
				G: uint8(accG/float64(count) + 0.5),
				B: uint8(accB/float64(count) + 0.5),
				A: uint8(accA/float64(count) + 0.5),
			}
			if c.A == 0 {
				continue
			}
			d.compositePixel(x, y, c)
		}
	}
}

// plusSampleImageAt samples the source image at normalized (u,v) with wrap mode.
func plusSampleImageAt(src *image.RGBA, sb image.Rectangle, srcRect plusRectF, ul, ex, ey plusPt, u, v float64, wrap int, clampCol color.RGBA) color.RGBA {
	// srcRect 相对图像左上角，单位像素。
	fx := srcRect.X + u*srcRect.W - 0.5
	fy := srcRect.Y + v*srcRect.H - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	get := func(ix, iy int) color.RGBA {
		gx := ix + sb.Min.X
		gy := iy + sb.Min.Y
		if wrap == 4 {
			if gx < sb.Min.X {
				gx = sb.Min.X
			}
			if gx >= sb.Max.X {
				gx = sb.Max.X - 1
			}
			if gy < sb.Min.Y {
				gy = sb.Min.Y
			}
			if gy >= sb.Max.Y {
				gy = sb.Max.Y - 1
			}
			if ix < 0 || iy < 0 || ix >= sb.Dx() || iy >= sb.Dy() {
				return clampCol
			}
			return src.RGBAAt(gx, gy)
		}
		ix = ((ix % sb.Dx()) + sb.Dx()) % sb.Dx()
		iy = ((iy % sb.Dy()) + sb.Dy()) % sb.Dy()
		return src.RGBAAt(sb.Min.X+ix, sb.Min.Y+iy)
	}
	c00 := get(x0, y0)
	c10 := get(x0+1, y0)
	c01 := get(x0, y0+1)
	c11 := get(x0+1, y0+1)
	mix := func(a, b uint8) float64 { return float64(a) + (float64(b)-float64(a))*tx }
	top := func(a, b, c, d uint8) float64 { return mix(a, b) + (mix(c, d)-mix(a, b))*ty }
	return color.RGBA{
		R: uint8(clampFloat(top(c00.R, c10.R, c01.R, c11.R), 0, 255) + 0.5),
		G: uint8(clampFloat(top(c00.G, c10.G, c01.G, c11.G), 0, 255) + 0.5),
		B: uint8(clampFloat(top(c00.B, c10.B, c01.B, c11.B), 0, 255) + 0.5),
		A: uint8(clampFloat(top(c00.A, c10.A, c01.A, c11.A), 0, 255) + 0.5),
	}
}

// plusDrawString renders text with layout/format handling.
func (d *RasterDevice) plusDrawString(text string, font *plusFont, br *plusBrush, layout plusRectF, format *plusStringFormat, clip *plusClip) {
	if d.img == nil || text == "" {
		return
	}
	fh := plusFontPixelSize(d.emf, font)
	lines := plusWrapText(text, fh, layout.W, format)
	lineH := fh * 1.2
	if format != nil && format.leading > 0 {
		lineH += format.leading
	}
	for i, line := range lines {
		if line == "" {
			continue
		}
		lr := layout
		lr.Y = layout.Y + float64(i)*lineH
		lr.H = fh
		x, baseline, _ := plusTextOrigin(line, font, &lr, format, fh)
		colorAt := func(px, py float64) color.RGBA {
			return plusBrushColorAt(d.emf, br, px, py)
		}
		plusGlyphCells(line, x, baseline, fh, func(x0, y0, x1, y1 float64) {
			poly := []plusPt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
			d.plusFillColor([][]plusPt{poly}, false, clip, colorAt)
		})
	}
}

// plusWrapText splits text into lines, honoring newlines and word wrapping.
func plusWrapText(text string, fh, maxWidth float64, format *plusStringFormat) []string {
	noWrap := false
	if format != nil {
		noWrap = format.flags&0x1000 != 0
	}
	raw := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
	var out []string
	for _, para := range raw {
		if noWrap || maxWidth <= 0 || maxWidth > 1e8 || textWidth(para, fh) <= maxWidth {
			out = append(out, para)
			continue
		}
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		cur := words[0]
		for _, w := range words[1:] {
			cand := cur + " " + w
			if textWidth(cand, fh) <= maxWidth {
				cur = cand
				continue
			}
			out = append(out, cur)
			cur = w
		}
		out = append(out, cur)
	}
	return out
}
