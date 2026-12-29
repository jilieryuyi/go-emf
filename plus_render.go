package emf

import (
	"image"
	"image/color"
	"math"
)

// plusCanvas 的共享辅助：画刷采样、渐变插值、坐标逆变换与文本度量。

func plusLerpColor(a, b color.RGBA, t float64) color.RGBA {
	t = clampFloat(t, 0, 1)
	mix := func(x, y uint8) uint8 {
		return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5)
	}
	return color.RGBA{
		R: mix(a.R, b.R),
		G: mix(a.G, b.G),
		B: mix(a.B, b.B),
		A: mix(a.A, b.A),
	}
}

// plusStopsColor 在颜色停靠点（pos 单调递增）之间线性插值。
func plusStopsColor(stops []color.RGBA, pos []float64, t float64) color.RGBA {
	if len(stops) == 0 {
		return color.RGBA{A: 255}
	}
	if len(stops) == 1 || len(pos) != len(stops) {
		return stops[0]
	}
	if t <= pos[0] {
		return stops[0]
	}
	for i := 1; i < len(stops); i++ {
		if t <= pos[i] {
			d := pos[i] - pos[i-1]
			return plusLerpColor(stops[i-1], stops[i], (t-pos[i-1])/d)
		}
	}
	return stops[len(stops)-1]
}

// plusBrushColorAt 在设备像素坐标 (x,y) 处计算画刷颜色。
func plusBrushColorAt(e *EMF, br *plusBrush, x, y float64) color.RGBA {
	if br == nil {
		return color.RGBA{}
	}
	switch br.kind {
	case plusBrushSolid:
		return br.solid
	case plusBrushHatch:
		if (int(math.Floor(x))+int(math.Floor(y)))&1 == 0 {
			return br.hatchFg
		}
		return br.hatchBg
	case plusBrushTexture:
		if br.image == nil || br.image.img == nil {
			return color.RGBA{}
		}
		lx, ly := x, y
		if br.hasMatrix && !br.noTransform {
			if inv, ok := br.matrix.inv(); ok {
				q := inv.apply(plusPt{x, y})
				lx, ly = q.X, q.Y
			}
		}
		rgba := toRGBA(br.image.img)
		b := rgba.Bounds()
		if b.Dx() <= 0 || b.Dy() <= 0 {
			return color.RGBA{}
		}
		ix := int(math.Floor(lx))
		iy := int(math.Floor(ly))
		if br.wrapMode == plusWrapModeClamp {
			// Clamp.
			if ix < 0 {
				ix = 0
			}
			if ix >= b.Dx() {
				ix = b.Dx() - 1
			}
			if iy < 0 {
				iy = 0
			}
			if iy >= b.Dy() {
				iy = b.Dy() - 1
			}
		} else {
			ix = wrapPlusTextureIndex(ix, b.Dx(), br.wrapMode == plusWrapModeTileFlipX || br.wrapMode == plusWrapModeTileFlipXY)
			iy = wrapPlusTextureIndex(iy, b.Dy(), br.wrapMode == plusWrapModeTileFlipY || br.wrapMode == plusWrapModeTileFlipXY)
		}
		return rgba.RGBAAt(b.Min.X+ix, b.Min.Y+iy)
	case plusBrushLinearGradient:
		return plusLinearGradientAt(e, br, x, y)
	case plusBrushPathGradient:
		return plusPathGradientAt(e, br, x, y)
	}
	return color.RGBA{}
}

func wrapPlusTextureIndex(index, size int, flip bool) int {
	tile, local := index/size, index%size
	if local < 0 {
		local += size
		tile--
	}
	if flip && tile%2 != 0 {
		local = size - 1 - local
	}
	return local
}

func wrapPlusGradientCoordinate(v float64, mode int, flip bool) float64 {
	if mode == plusWrapModeClamp {
		return clampFloat(v, 0, 1)
	}
	tile := math.Floor(v)
	local := v - tile
	if flip && math.Mod(tile, 2) != 0 {
		local = 1 - local
	}
	return local
}

// plusLogicalPoint 把设备像素坐标逆变换回 EMF+ 逻辑坐标。
func plusLogicalPoint(e *EMF, x, y float64) plusPt {
	if e == nil {
		return plusPt{x, y}
	}
	scale := e.plusPixelScale()
	m := plusScale(scale, scale).mul(e.ensurePlus().matrix())
	if inv, ok := m.inv(); ok {
		return inv.apply(plusPt{x, y})
	}
	return plusPt{x / scale, y / scale}
}

func plusLinearGradientAt(e *EMF, br *plusBrush, x, y float64) color.RGBA {
	q := plusLogicalPoint(e, x, y)
	if br.hasMatrix {
		if inv, ok := br.matrix.inv(); ok {
			q = inv.apply(q)
		}
	}
	r := br.rect
	t := 0.0
	den := r.W*r.W + r.H*r.H
	if den > 0 {
		u, v := 0.0, 0.0
		if r.W != 0 {
			u = (q.X - r.X) / r.W
		}
		if r.H != 0 {
			v = (q.Y - r.Y) / r.H
		}
		flipX := br.wrapMode == plusWrapModeTileFlipX || br.wrapMode == plusWrapModeTileFlipXY
		flipY := br.wrapMode == plusWrapModeTileFlipY || br.wrapMode == plusWrapModeTileFlipXY
		u = wrapPlusGradientCoordinate(u, br.wrapMode, flipX)
		v = wrapPlusGradientCoordinate(v, br.wrapMode, flipY)
		t = (u*r.W*r.W + v*r.H*r.H) / den
	}
	if len(br.presetCols) > 0 {
		return plusStopsColor(br.presetCols, br.blendPos, t)
	}
	c := plusLerpColor(br.startCol, br.endCol, t)
	if len(br.blendFac) > 0 {
		f := t
		if len(br.blendPos) == len(br.blendFac) {
			f = 0
			if len(br.blendPos) > 1 {
				for i := 1; i < len(br.blendPos); i++ {
					if t <= br.blendPos[i] {
						d := br.blendPos[i] - br.blendPos[i-1]
						if d > 0 {
							k := (t - br.blendPos[i-1]) / d
							f = br.blendFac[i-1] + (br.blendFac[i]-br.blendFac[i-1])*k
						}
						break
					}
				}
			}
		}
		a := clampFloat(f, 0, 1)
		c.A = uint8(float64(c.A) * a)
	}
	return c
}

func plusPathGradientAt(e *EMF, br *plusBrush, x, y float64) color.RGBA {
	q := plusLogicalPoint(e, x, y)
	if br.hasMatrix {
		if inv, ok := br.matrix.inv(); ok {
			q = inv.apply(q)
		}
	}

	var polys [][]plusPt
	if len(br.boundaryPts) > 0 {
		polys = [][]plusPt{br.boundaryPts}
	} else if br.boundaryPath != nil {
		polys = pathPolys(br.boundaryPath)
	}
	if len(polys) == 0 {
		return br.centerCol
	}

	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	pointCount := 0
	for _, poly := range polys {
		pointCount += len(poly)
		for _, p := range poly {
			minX = math.Min(minX, p.X)
			minY = math.Min(minY, p.Y)
			maxX = math.Max(maxX, p.X)
			maxY = math.Max(maxY, p.Y)
		}
	}
	if br.wrapMode != plusWrapModeClamp && maxX > minX && maxY > minY {
		u := (q.X - minX) / (maxX - minX)
		v := (q.Y - minY) / (maxY - minY)
		flipX := br.wrapMode == plusWrapModeTileFlipX || br.wrapMode == plusWrapModeTileFlipXY
		flipY := br.wrapMode == plusWrapModeTileFlipY || br.wrapMode == plusWrapModeTileFlipXY
		if u < 0 || u > 1 {
			u = wrapPlusGradientCoordinate(u, br.wrapMode, flipX)
		}
		if v < 0 || v > 1 {
			v = wrapPlusGradientCoordinate(v, br.wrapMode, flipY)
		}
		q = plusPt{minX + u*(maxX-minX), minY + v*(maxY-minY)}
	}

	t, boundaryColor, ok := plusPathGradientBoundaryColor(polys, br.surround, pointCount, br.centerPt, q)
	if !ok {
		if len(br.surround) > 0 {
			boundaryColor = br.surround[0]
		} else {
			boundaryColor = color.RGBA{A: 255}
		}
		radius := 0.0
		for _, poly := range polys {
			for _, p := range poly {
				radius = math.Max(radius, math.Hypot(p.X-br.centerPt.X, p.Y-br.centerPt.Y))
			}
		}
		if radius == 0 {
			radius = 1
		}
		distance := math.Hypot(q.X-br.centerPt.X, q.Y-br.centerPt.Y)
		t = distance / radius
	}

	if br.wrapMode == plusWrapModeClamp {
		t = clampFloat(t, 0, 1)
	} else if t < 0 || t > 1 {
		flip := br.wrapMode == plusWrapModeTileFlipX ||
			br.wrapMode == plusWrapModeTileFlipY ||
			br.wrapMode == plusWrapModeTileFlipXY
		t = wrapPlusGradientCoordinate(t, br.wrapMode, flip)
	}

	if len(br.presetCols) > 0 {
		return plusStopsColor(br.presetCols, br.blendPos, t)
	}
	c := plusLerpColor(br.centerCol, boundaryColor, t)
	if len(br.blendFac) > 0 {
		factor := br.blendFac[len(br.blendFac)-1]
		if len(br.blendPos) == len(br.blendFac) {
			factor = br.blendFac[0]
			for i := 1; i < len(br.blendPos); i++ {
				if t <= br.blendPos[i] {
					d := br.blendPos[i] - br.blendPos[i-1]
					if d > 0 {
						k := (t - br.blendPos[i-1]) / d
						factor = br.blendFac[i-1] + (br.blendFac[i]-br.blendFac[i-1])*k
					}
					break
				}
			}
		}
		c.A = uint8(float64(c.A)*clampFloat(factor, 0, 1) + 0.5)
	}
	return c
}

func plusPathGradientBoundaryColor(polys [][]plusPt, colors []color.RGBA, pointCount int, center, q plusPt) (float64, color.RGBA, bool) {
	dx, dy := q.X-center.X, q.Y-center.Y
	distance := math.Hypot(dx, dy)
	if distance == 0 || pointCount == 0 {
		return 0, color.RGBA{}, false
	}
	dx, dy = dx/distance, dy/distance
	best := math.Inf(1)
	var bestColor color.RGBA
	offset := 0
	for _, poly := range polys {
		if len(poly) < 2 {
			offset += len(poly)
			continue
		}
		for i, a := range poly {
			b := poly[(i+1)%len(poly)]
			edgeX, edgeY := b.X-a.X, b.Y-a.Y
			denom := dx*edgeY - dy*edgeX
			if math.Abs(denom) < 1e-12 {
				continue
			}
			fromX, fromY := a.X-center.X, a.Y-center.Y
			rayDistance := (fromX*edgeY - fromY*edgeX) / denom
			edgePos := (fromX*dy - fromY*dx) / denom
			if rayDistance <= 1e-9 || edgePos < -1e-9 || edgePos > 1+1e-9 || rayDistance >= best {
				continue
			}
			best = rayDistance
			if len(colors) > 0 {
				position := (float64(offset+i) + clampFloat(edgePos, 0, 1)) * float64(len(colors)) / float64(pointCount)
				position = math.Mod(position, float64(len(colors)))
				if position < 0 {
					position += float64(len(colors))
				}
				colorIndex := int(math.Floor(position))
				nextIndex := (colorIndex + 1) % len(colors)
				bestColor = plusLerpColor(colors[colorIndex], colors[nextIndex], position-float64(colorIndex))
			}
		}
		offset += len(poly)
	}
	if math.IsInf(best, 1) {
		return 0, color.RGBA{}, false
	}
	if len(colors) == 0 {
		return distance / best, color.RGBA{A: 255}, true
	}
	return distance / best, bestColor, true
}

// plusBrushRepresentativeColor 返回矢量后端可用的单色近似。
func plusBrushRepresentativeColor(br *plusBrush) color.RGBA {
	if br == nil {
		return color.RGBA{}
	}
	switch br.kind {
	case plusBrushSolid:
		return br.solid
	case plusBrushHatch:
		return br.hatchFg
	case plusBrushTexture:
		if br.image != nil && br.image.img != nil {
			return color.RGBAModel.Convert(br.image.img.At(br.image.img.Bounds().Min.X, br.image.img.Bounds().Min.Y)).(color.RGBA)
		}
		return color.RGBA{}
	case plusBrushLinearGradient:
		if len(br.presetCols) > 0 {
			return br.presetCols[len(br.presetCols)/2]
		}
		return br.startCol
	case plusBrushPathGradient:
		return br.centerCol
	}
	return color.RGBA{}
}

// plusPenScale 返回 EMF+ 笔宽从逻辑单位到设备像素的倍率（不含 matrix 的旋转）。
func plusPenScale(e *EMF, pen *plusPen, matrix plusMatrix) float64 {
	if pen == nil {
		return 1
	}
	scale := math.Abs(matrix.M11)
	if math.Abs(matrix.M22) > scale {
		scale = math.Abs(matrix.M22)
	}
	if scale <= 0 {
		scale = 1
	}
	unit := pen.unit
	if unit == plusUnitWorld || unit == 0 {
		unit = plusUnitPixel
	}
	if e != nil {
		p := e.ensurePlus()
		fx, _ := p.unitScale()
		switch unit {
		case plusUnitPoint:
			scale *= p.dpiX / 72
		case plusUnitInch:
			scale *= p.dpiX
		case plusUnitDocument:
			scale *= p.dpiX / 300
		case plusUnitMillimeter:
			scale *= p.dpiX / 25.4
		case plusUnitDisplay, plusUnitPixel:
			_ = fx
		}
		scale *= e.plusPixelScale()
	}
	return scale
}

// plusFontPixelSize 返回字体像素高度（含页面单位与超采样缩放）。
func plusFontPixelSize(e *EMF, font *plusFont) float64 {
	size := 12.0
	unit := plusUnitDisplay
	if font != nil {
		if font.emSize > 0 {
			size = font.emSize
		}
		unit = font.unit
	}
	scale := 1.0
	if e != nil {
		p := e.ensurePlus()
		switch unit {
		case plusUnitPoint:
			scale = p.dpiX / 72
		case plusUnitInch:
			scale = p.dpiX
		case plusUnitDocument:
			scale = p.dpiX / 300
		case plusUnitMillimeter:
			scale = p.dpiX / 25.4
		case plusUnitWorld, plusUnitDisplay, plusUnitPixel:
			sx, _ := p.unitScale()
			scale = sx
		default:
			sx, _ := p.unitScale()
			scale = sx
		}
		scale *= e.plusPixelScale()
	}
	px := size * scale
	if px < 1 {
		px = 1
	}
	return px
}

// plusTextOrigin 依据 StringFormat 对齐方式计算基线起点。
func plusTextOrigin(text string, font *plusFont, layout *plusRectF, format *plusStringFormat, fh float64) (x, baseline, width float64) {
	width = textWidth(text, fh)
	x = layout.X
	baseline = layout.Y + fh
	if format != nil {
		switch format.align {
		case 1: // Center
			x = layout.X + (layout.W-width)/2
		case 2: // Far
			x = layout.X + layout.W - width
		}
		ascent, _ := textAscentDescent(fh)
		switch format.lineAlign {
		case 1: // Center
			baseline = layout.Y + layout.H/2 + ascent/2
		case 2: // Far (bottom)
			baseline = layout.Y + layout.H
		}
	}
	return x, baseline, width
}

// plusGlyphs 逐字形绘制回调用：对每个点阵位调用 fill(rect)。
func plusGlyphCells(text string, x, baseline, fh float64, fill func(x0, y0, x1, y1 float64)) {
	cellW := fh / 7
	if cellW < 1 {
		cellW = 1
	}
	penX := x
	for _, r := range text {
		g := cellGlyph(r)
		for gy := 0; gy < 7; gy++ {
			for gx := 0; gx < 5; gx++ {
				if g[gy]&(1<<uint(4-gx)) == 0 {
					continue
				}
				px0 := penX + float64(gx)*cellW
				py0 := baseline - fh + float64(gy)*cellW
				fill(px0, py0, px0+cellW, py0+cellW)
			}
		}
		penX += cellW * 6
	}
}

// samplePlusImage 在 src 图像上按当前打包模式取 (x,y)（图像像素坐标）。
func samplePlusImage(src *image.RGBA, x, y float64, wrapMode int, clampCol color.RGBA) color.RGBA {
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return clampCol
	}
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	inRange := ix >= b.Min.X && ix < b.Max.X && iy >= b.Min.Y && iy < b.Max.Y
	if wrapMode == 4 { // Clamp
		if !inRange {
			return clampCol
		}
		return src.RGBAAt(ix, iy)
	}
	ix = ((ix-b.Min.X)%b.Dx()+b.Dx())%b.Dx() + b.Min.X
	iy = ((iy-b.Min.Y)%b.Dy()+b.Dy())%b.Dy() + b.Min.Y
	return src.RGBAAt(ix, iy)
}
