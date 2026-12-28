package emf

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
)

// RenderDevice is a renderer-neutral vector drawing backend. SVGDevice is the
// built-in pure Go implementation; callers may supply their own.
type RenderDevice interface {
	BeginPage(widthPt, heightPt, dpi float64)
	EndPage()
	Push()
	Pop()
	Concat(a, b, c, d, e, f float64)

	SetLineWidth(w float64)
	SetLineCap(style int)
	SetLineJoin(style int)
	SetMiterLimit(m float64)
	SetDash(dash []float64, phase float64)
	SetFillRGB(r, g, b float64)
	SetStrokeRGB(r, g, b float64)
	SetFillOpacity(a float64)
	SetStrokeOpacity(a float64)
	SetBlendMode(mode int)
	SetStrokeAdjust(v bool)

	MoveTo(x, y float64)
	LineTo(x, y float64)
	CurveTo(x1, y1, x2, y2, x3, y3 float64)
	ClosePath()
	Rect(x, y, w, h float64)
	Fill(evenOdd bool)
	Stroke()
	FillStroke(evenOdd bool)
	Clip(evenOdd bool)
	EndPath()

	DrawImage(img image.Image, a, b, c, d, e, f float64)
	DrawTextStyled(s string, fontSize float64, fill color.RGBA, fontName string, bold, italic bool, a, b, c, d, e, f float64)
	DrawText(s string, fontSize float64, fill color.RGBA, a, b, c, d, e, f float64)
	Bytes() []byte
}

// svgMatrix is a 3x3 affine transform (row-vector convention).
type svgMatrix [3][3]float64

var svgIdent = svgMatrix{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}

func (x svgMatrix) mul(y svgMatrix) svgMatrix {
	var z svgMatrix
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			var s float64
			for k := 0; k < 3; k++ {
				s += x[i][k] * y[k][j]
			}
			z[i][j] = s
		}
	}
	return z
}

type svgPathPoint struct {
	op           byte
	x, y         float64
	x1, y1       float64
	x2, y2       float64
}

type svgPath struct {
	pts []svgPathPoint
}

func (p *svgPath) clear() { p.pts = p.pts[:0] }

func (p *svgPath) moveTo(x, y float64) {
	p.pts = append(p.pts, svgPathPoint{op: 'M', x: x, y: y})
}

func (p *svgPath) lineTo(x, y float64) {
	p.pts = append(p.pts, svgPathPoint{op: 'L', x: x, y: y})
}

func (p *svgPath) curveTo(x1, y1, x2, y2, x, y float64) {
	p.pts = append(p.pts, svgPathPoint{op: 'C', x: x, y: y, x1: x1, y1: y1, x2: x2, y2: y2})
}

func (p *svgPath) closePath() {
	p.pts = append(p.pts, svgPathPoint{op: 'Z'})
}

func (p *svgPath) rect(x, y, w, h float64) {
	p.moveTo(x, y)
	p.lineTo(x+w, y)
	p.lineTo(x+w, y+h)
	p.lineTo(x, y+h)
	p.closePath()
}

func (p *svgPath) empty() bool { return len(p.pts) == 0 }

type svgState struct {
	ctm           svgMatrix
	fill          color.RGBA
	stroke        color.RGBA
	fillOpacity   float64
	strokeOpacity float64
	lineWidth     float64
	lineCap       int
	lineJoin      int
	miterLimit    float64
	dash          []float64
	dashPhase     float64
	strokeAdjust  bool
	blendMode     int

	hasClip     bool
	clipRect    image.Rectangle
	clipSVGID   int
	clipSVGPath string
	clipEvenOdd bool
}

// SVGDevice renders drawing primitives into an SVG document using only the Go
// standard library. It is the built-in RenderDevice implementation.
type SVGDevice struct {
	buf    bytes.Buffer
	body   bytes.Buffer
	width  float64
	height float64
	pageH  float64
	scale  float64
	clipN  int
	state  svgState
	stack  []svgState
	path   svgPath
}

// NewSVGDevice creates a new SVG drawing device.
func NewSVGDevice() *SVGDevice { return &SVGDevice{} }

var _ RenderDevice = (*SVGDevice)(nil)

func rgbToRGBA(r, g, b float64, a float64) color.RGBA {
	return color.RGBA{
		R: uint8(clampFloat(r, 0, 1) * 255),
		G: uint8(clampFloat(g, 0, 1) * 255),
		B: uint8(clampFloat(b, 0, 1) * 255),
		A: uint8(clampFloat(a, 0, 1) * 255),
	}
}

func cssColor(c color.RGBA) string {
	return fmt.Sprintf("rgb(%d,%d,%d)", c.R, c.G, c.B)
}

func escapeSVGAttr(s string) string {
	return strings.NewReplacer(`"`, "&quot;", "&", "&amp;", "<", "&lt;").Replace(s)
}

func escapeSVGText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func svgFontFamilyAttr(fontName string) string {
	name := fontName
	if name == "" {
		name = "Microsoft YaHei"
	}
	primary := "'" + strings.ReplaceAll(name, "'", "&#39;") + "'"
	return escapeSVGText(primary + ", SimSun, Noto Sans CJK SC, sans-serif")
}

// BeginPage starts a new SVG page. widthPt/heightPt are page size in points;
// dpi scales them to pixels (default 150).
func (d *SVGDevice) BeginPage(widthPt, heightPt, dpi float64) {
	if dpi <= 0 {
		dpi = 150
	}
	d.scale = dpi / 72.0
	d.pageH = heightPt
	d.width = math.Ceil(widthPt * d.scale)
	d.height = math.Ceil(heightPt * d.scale)
	if d.width < 1 {
		d.width = 1
	}
	if d.height < 1 {
		d.height = 1
	}
	d.buf.Reset()
	d.body.Reset()
	d.clipN = 0
	d.state = svgState{
		ctm:           svgIdent,
		fill:          color.RGBA{A: 255},
		stroke:        color.RGBA{A: 255},
		fillOpacity:   1,
		strokeOpacity: 1,
		lineWidth:     1,
		miterLimit:    10,
	}
	d.stack = d.stack[:0]
	d.path.clear()
	d.body.WriteString(fmt.Sprintf(`<rect x="0" y="0" width="%g" height="%g" fill="white"/>`, d.width, d.height))
}

// EndPage assembles the SVG document from recorded elements.
func (d *SVGDevice) EndPage() {
	d.buf.Reset()
	d.buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	d.buf.WriteString(fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%g" height="%g" viewBox="0 0 %g %g">`,
		d.width, d.height, d.width, d.height,
	))
	d.buf.Write(d.body.Bytes())
	d.buf.WriteString(`</svg>`)
}

func (d *SVGDevice) Push() {
	cp := d.state
	if len(d.state.dash) > 0 {
		cp.dash = append([]float64(nil), d.state.dash...)
	}
	d.stack = append(d.stack, cp)
}

func (d *SVGDevice) Pop() {
	if len(d.stack) == 0 {
		return
	}
	d.state = d.stack[len(d.stack)-1]
	d.stack = d.stack[:len(d.stack)-1]
}

// Concat multiplies the current transformation matrix.
func (d *SVGDevice) Concat(a, b, c, dd, e, f float64) {
	m := svgMatrix{{a, b, 0}, {c, dd, 0}, {e, f, 1}}
	d.state.ctm = m.mul(d.state.ctm)
}

func (d *SVGDevice) SetLineWidth(w float64) {
	if w > 0 {
		d.state.lineWidth = w
	}
}

func (d *SVGDevice) SetLineCap(style int)  { d.state.lineCap = style }
func (d *SVGDevice) SetLineJoin(style int) { d.state.lineJoin = style }

func (d *SVGDevice) SetMiterLimit(m float64) {
	if m > 0 {
		d.state.miterLimit = m
	}
}

func (d *SVGDevice) SetDash(dash []float64, phase float64) {
	d.state.dash = append([]float64(nil), dash...)
	d.state.dashPhase = phase
}

func (d *SVGDevice) SetFillRGB(r, g, b float64) {
	d.state.fill = rgbToRGBA(r, g, b, d.state.fillOpacity)
}

func (d *SVGDevice) SetStrokeRGB(r, g, b float64) {
	d.state.stroke = rgbToRGBA(r, g, b, d.state.strokeOpacity)
}

func (d *SVGDevice) SetFillOpacity(a float64) {
	d.state.fillOpacity = clampFloat(a, 0, 1)
	d.state.fill.A = uint8(d.state.fillOpacity * 255)
}

func (d *SVGDevice) SetStrokeOpacity(a float64) {
	d.state.strokeOpacity = clampFloat(a, 0, 1)
	d.state.stroke.A = uint8(d.state.strokeOpacity * 255)
}

func (d *SVGDevice) SetBlendMode(mode int)   { d.state.blendMode = mode }
func (d *SVGDevice) SetStrokeAdjust(v bool)  { d.state.strokeAdjust = v }

func (d *SVGDevice) MoveTo(x, y float64) { d.path.moveTo(x, y) }
func (d *SVGDevice) LineTo(x, y float64) { d.path.lineTo(x, y) }

func (d *SVGDevice) CurveTo(x1, y1, x2, y2, x3, y3 float64) {
	d.path.curveTo(x1, y1, x2, y2, x3, y3)
}

func (d *SVGDevice) ClosePath() { d.path.closePath() }

func (d *SVGDevice) Rect(x, y, w, h float64) { d.path.rect(x, y, w, h) }

func (d *SVGDevice) userToDevice(x, y float64) (float64, float64) {
	m := d.state.ctm
	ux := m[0][0]*x + m[1][0]*y + m[2][0]
	uy := m[0][1]*x + m[1][1]*y + m[2][1]
	return ux * d.scale, (d.pageH - uy) * d.scale
}

func (d *SVGDevice) pathD(p svgPath) string {
	var b strings.Builder
	for _, pt := range p.pts {
		switch pt.op {
		case 'M':
			x, y := d.userToDevice(pt.x, pt.y)
			b.WriteString(fmt.Sprintf("M%g %g ", x, y))
		case 'L':
			x, y := d.userToDevice(pt.x, pt.y)
			b.WriteString(fmt.Sprintf("L%g %g ", x, y))
		case 'C':
			x1, y1 := d.userToDevice(pt.x1, pt.y1)
			x2, y2 := d.userToDevice(pt.x2, pt.y2)
			x3, y3 := d.userToDevice(pt.x, pt.y)
			b.WriteString(fmt.Sprintf("C%g %g %g %g %g %g ", x1, y1, x2, y2, x3, y3))
		case 'Z':
			b.WriteString("Z ")
		}
	}
	return strings.TrimSpace(b.String())
}

func (d *SVGDevice) blendAttr() string {
	name := blendModeName(d.state.blendMode)
	if name == "" {
		return ""
	}
	return fmt.Sprintf(` style="mix-blend-mode:%s"`, name)
}

func (d *SVGDevice) emitPath(fill, stroke, evenOdd bool) {
	ds := d.pathD(d.path)
	if ds == "" {
		return
	}
	attrs := fmt.Sprintf(`d="%s"`, ds)
	if fill {
		attrs += fmt.Sprintf(` fill="%s"`, cssColor(d.state.fill))
		if d.state.fill.A < 255 {
			attrs += fmt.Sprintf(` fill-opacity="%g"`, float64(d.state.fill.A)/255)
		}
		if evenOdd {
			attrs += ` fill-rule="evenodd"`
		} else {
			attrs += ` fill-rule="nonzero"`
		}
	} else {
		attrs += ` fill="none"`
	}
	if stroke {
		lw := d.state.lineWidth * d.scale
		if d.state.strokeAdjust {
			if lw < 1 {
				lw = 1
			}
		} else if lw < 0.5 {
			lw = 0.5
		}
		attrs += fmt.Sprintf(` stroke="%s" stroke-width="%g"`, cssColor(d.state.stroke), lw)
		if d.state.stroke.A < 255 {
			attrs += fmt.Sprintf(` stroke-opacity="%g"`, float64(d.state.stroke.A)/255)
		}
		switch d.state.lineCap {
		case 1:
			attrs += ` stroke-linecap="round"`
		case 2:
			attrs += ` stroke-linecap="square"`
		default:
			attrs += ` stroke-linecap="butt"`
		}
		switch d.state.lineJoin {
		case 1:
			attrs += ` stroke-linejoin="round"`
		case 2:
			attrs += ` stroke-linejoin="bevel"`
		default:
			attrs += ` stroke-linejoin="miter"`
		}
		if d.state.miterLimit > 0 && d.state.miterLimit != 10 {
			attrs += fmt.Sprintf(` stroke-miterlimit="%g"`, d.state.miterLimit)
		}
		if len(d.state.dash) > 0 {
			parts := make([]string, len(d.state.dash))
			for i, v := range d.state.dash {
				parts[i] = fmt.Sprintf("%g", v*d.scale)
			}
			attrs += fmt.Sprintf(` stroke-dasharray="%s" stroke-dashoffset="%g"`,
				strings.Join(parts, " "), d.state.dashPhase*d.scale)
		}
	} else {
		attrs += ` stroke="none"`
	}
	attrs += d.clipAttr()
	attrs += d.blendAttr()
	d.body.WriteString("<path " + attrs + "/>")
}

func (d *SVGDevice) Stroke() {
	d.emitPath(false, true, false)
	d.path.clear()
}

func (d *SVGDevice) Fill(evenOdd bool) {
	d.emitPath(true, false, evenOdd)
	d.path.clear()
}

func (d *SVGDevice) FillStroke(evenOdd bool) {
	d.emitPath(true, true, evenOdd)
	d.path.clear()
}

func (d *SVGDevice) EndPath() { d.path.clear() }

// pathDeviceBBox computes the device-space bounding box of the current path and
// reports whether the path is an axis-aligned rectangle.
func (d *SVGDevice) pathDeviceBBox() (image.Rectangle, bool, bool) {
	if len(d.path.pts) == 0 {
		return image.Rectangle{}, false, false
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	extend := func(x, y float64) {
		if x < minX {
			minX = x
		}
		if y < minY {
			minY = y
		}
		if x > maxX {
			maxX = x
		}
		if y > maxY {
			maxY = y
		}
	}
	hasCurve := false
	var verts [][2]float64
	for _, pt := range d.path.pts {
		switch pt.op {
		case 'M', 'L':
			x, y := d.userToDevice(pt.x, pt.y)
			extend(x, y)
			verts = append(verts, [2]float64{x, y})
		case 'C':
			x1, y1 := d.userToDevice(pt.x1, pt.y1)
			x2, y2 := d.userToDevice(pt.x2, pt.y2)
			x3, y3 := d.userToDevice(pt.x, pt.y)
			extend(x1, y1)
			extend(x2, y2)
			extend(x3, y3)
			hasCurve = true
		}
	}
	if math.IsInf(minX, 0) {
		return image.Rectangle{}, false, false
	}
	rect := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)),
		int(math.Ceil(maxX)), int(math.Ceil(maxY)))
	if hasCurve {
		return rect, false, true
	}
	// Axis-aligned rect requires 4 vertices at the corners of the bbox.
	if len(verts) >= 4 {
		ok := true
		seen := map[[2]float64]bool{}
		for _, v := range verts {
			onX := math.Abs(v[0]-minX) < 1e-6 || math.Abs(v[0]-maxX) < 1e-6
			onY := math.Abs(v[1]-minY) < 1e-6 || math.Abs(v[1]-maxY) < 1e-6
			if !onX || !onY {
				ok = false
				break
			}
			key := [2]float64{math.Round(v[0]*1000) / 1000, math.Round(v[1]*1000) / 1000}
			seen[key] = true
		}
		if ok && len(seen) == 4 && maxX > minX && maxY > minY {
			return rect, true, true
		}
	}
	return rect, false, true
}

// Clip intersects the current clip with the current path.
func (d *SVGDevice) Clip(evenOdd bool) {
	r, exact, ok := d.pathDeviceBBox()
	if !ok {
		return
	}
	page := image.Rect(0, 0, int(math.Ceil(d.width)), int(math.Ceil(d.height)))
	r = r.Intersect(page)
	if d.state.hasClip {
		r = r.Intersect(d.state.clipRect)
	}
	svgPath := ""
	if !exact {
		svgPath = d.pathD(d.path)
	}
	d.state.hasClip = true
	d.state.clipRect = r
	d.state.clipEvenOdd = evenOdd
	d.state.clipSVGPath = svgPath
	d.state.clipSVGID = 0
}

func (d *SVGDevice) clipAttr() string {
	if !d.state.hasClip {
		return ""
	}
	if d.state.clipSVGID == 0 {
		d.clipN++
		d.state.clipSVGID = d.clipN
		if d.state.clipSVGPath != "" {
			rule := "nonzero"
			if d.state.clipEvenOdd {
				rule = "evenodd"
			}
			d.body.WriteString(fmt.Sprintf(
				`<defs><clipPath id="c%d" clipPathUnits="userSpaceOnUse"><path d="%s" clip-rule="%s"/></clipPath></defs>`,
				d.state.clipSVGID, d.state.clipSVGPath, rule,
			))
		} else {
			r := d.state.clipRect
			d.body.WriteString(fmt.Sprintf(
				`<defs><clipPath id="c%d"><rect x="%d" y="%d" width="%d" height="%d"/></clipPath></defs>`,
				d.state.clipSVGID, r.Min.X, r.Min.Y, r.Dx(), r.Dy(),
			))
		}
	}
	return fmt.Sprintf(` clip-path="url(#c%d)"`, d.state.clipSVGID)
}

// DrawImage draws img mapped by the given affine matrix.
func (d *SVGDevice) DrawImage(img image.Image, a, b, c, dd, e, f float64) {
	if img == nil {
		return
	}
	m := svgMatrix{{a, b, 0}, {c, dd, 0}, {e, f, 1}}.mul(d.state.ctm)
	corners := [][2]float64{
		{m[2][0], m[2][1]},
		{m[0][0] + m[2][0], m[0][1] + m[2][1]},
		{m[0][0] + m[1][0] + m[2][0], m[0][1] + m[1][1] + m[2][1]},
		{m[1][0] + m[2][0], m[1][1] + m[2][1]},
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, p := range corners {
		dx := p[0] * d.scale
		dy := (d.pageH - p[1]) * d.scale
		if dx < minX {
			minX = dx
		}
		if dy < minY {
			minY = dy
		}
		if dx > maxX {
			maxX = dx
		}
		if dy > maxY {
			maxY = dy
		}
	}
	dstW := math.Ceil(maxX - minX)
	dstH := math.Ceil(maxY - minY)
	if dstW < 1 || dstH < 1 {
		return
	}
	x := math.Floor(minX)
	y := math.Floor(minY)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return
	}
	href := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	d.body.WriteString(fmt.Sprintf(
		`<image x="%g" y="%g" width="%g" height="%g" xlink:href="%s" preserveAspectRatio="none"%s%s/>`,
		x, y, dstW, dstH, href, d.clipAttr(), d.blendAttr(),
	))
}

// DrawText draws text using the default family.
func (d *SVGDevice) DrawText(s string, fontSize float64, fill color.RGBA, a, b, c, dd, e, f float64) {
	d.DrawTextStyled(s, fontSize, fill, "Microsoft YaHei", false, false, a, b, c, dd, e, f)
}

// DrawTextStyled emits an SVG <text> element with family/weight/style.
func (d *SVGDevice) DrawTextStyled(s string, fontSize float64, fill color.RGBA, fontName string, bold, italic bool, a, b, c, dd, e, f float64) {
	if s == "" {
		return
	}
	m := svgMatrix{{a, b, 0}, {c, dd, 0}, {e, f, 1}}.mul(d.state.ctm)
	x := m[2][0] * d.scale
	y := (d.pageH - m[2][1]) * d.scale
	sz := math.Abs(fontSize) * d.scale
	if sz < 1 {
		sz = 1
	}
	opacity := ""
	fillAttr := cssColor(fill)
	if fill.A == 0 {
		fillAttr = "none"
		opacity = ` opacity="0"`
	} else if fill.A < 255 {
		opacity = fmt.Sprintf(` fill-opacity="%g"`, float64(fill.A)/255)
	}
	family := svgFontFamilyAttr(fontName)
	weight := ""
	if bold {
		weight = ` font-weight="bold"`
	}
	style := ""
	if italic {
		style = ` font-style="italic"`
	}
	xform := ""
	if math.Abs(m[0][1]) > 1e-9 {
		ang := -math.Atan2(m[0][1], m[0][0]) * 180 / math.Pi
		xform = fmt.Sprintf(` transform="rotate(%g %g %g)"`, ang, x, y)
	}
	d.body.WriteString(fmt.Sprintf(
		`<text x="%g" y="%g" font-size="%g" font-family="%s"%s%s fill="%s"%s%s%s>%s</text>`,
		x, y, sz, family, weight, style, fillAttr, opacity, d.clipAttr(), xform, escapeSVGText(s),
	))
}

// Bytes returns the assembled SVG document.
func (d *SVGDevice) Bytes() []byte {
	if d.buf.Len() == 0 {
		d.EndPage()
	}
	return append([]byte(nil), d.buf.Bytes()...)
}

// blendModeName maps a blend mode constant to a CSS mix-blend-mode value.
func blendModeName(mode int) string {
	switch mode {
	case 1:
		return "multiply"
	case 2:
		return "screen"
	case 3:
		return "overlay"
	case 4:
		return "darken"
	case 5:
		return "lighten"
	case 6:
		return "color-dodge"
	case 7:
		return "color-burn"
	case 8:
		return "hard-light"
	case 9:
		return "soft-light"
	case 10:
		return "difference"
	case 11:
		return "exclusion"
	case 12:
		return "hue"
	case 13:
		return "saturation"
	case 14:
		return "color"
	case 15:
		return "luminosity"
	}
	return ""
}
