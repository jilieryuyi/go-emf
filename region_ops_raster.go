package emf

import "image/color"

// rasterRegionDevice is a private optional capability. Devices that only
// implement rectangular primitives are not treated as region-capable.
type rasterRegionDevice interface {
	drawRegion(rects []RectL, style regionRasterStyle)
}

type regionRasterStyle struct {
	brush    *brushObj
	brushOrg PointL
	rop      uint32
	mapping  regionRasterMapping
	invert   bool
	// resolve 解析显式画刷的 ColorRef（PALETTEINDEX 依赖调用时 DC 的调色板）。
	resolve func(ColorRef) color.RGBA
	// palette 是绘制时的 DC 状态：hatch/单色画刷的背景色、文字色与背景模式
	// 取自 DC，而前景色取自本次操作解析出的画刷。
	colors brushColors
}

// drawRegion paints canonical logical rectangles through an exact positive
// integer affine mapping. Every device pixel is visited at most once. Image
// bounds and the effective clip gate writes; no destination pixels outside the
// region are touched. COPY and other ROP2 modes follow the existing Raster
// opaque-color convention. Inversion complements RGB and preserves alpha.
func (d *RasterDevice) drawRegion(rects []RectL, style regionRasterStyle) {
	if d.img == nil {
		return
	}
	img := d.img
	bounds := img.Bounds()
	m := style.mapping
	invert := style.invert
	ink := style.invert || regionBrushHasInk(style.brush)
	if !ink {
		return
	}
	rop := style.rop
	if rop == 0 {
		rop = R2_COPYPEN
	}
	for _, rc := range rects {
		if rc.Empty() {
			continue
		}
		x0 := m.ox + m.sx*int64(rc.Left)
		x1 := m.ox + m.sx*int64(rc.Right)
		y0 := m.oy + m.sy*int64(rc.Top)
		y1 := m.oy + m.sy*int64(rc.Bottom)
		loX, hiX := int64(bounds.Min.X), int64(bounds.Max.X)
		loY, hiY := int64(bounds.Min.Y), int64(bounds.Max.Y)
		if x1 <= loX || x0 >= hiX || y1 <= loY || y0 >= hiY {
			continue
		}
		if x0 < loX {
			x0 = loX
		}
		if x1 > hiX {
			x1 = hiX
		}
		if y0 < loY {
			y0 = loY
		}
		if y1 > hiY {
			y1 = hiY
		}
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if !d.inClip(int(x), int(y)) {
					continue
				}
				dst := img.RGBAAt(int(x), int(y))
				if invert {
					img.SetRGBA(int(x), int(y), color.RGBA{R: 255 - dst.R, G: 255 - dst.G, B: 255 - dst.B, A: dst.A})
					continue
				}
				s := regionBrushSampleAt(style.brush, style.brushOrg, int(x), int(y), style.resolve, style.colors)
				if s.skip {
					continue
				}
				img.SetRGBA(int(x), int(y), paintBrushPixel(s, rop, dst))
			}
		}
	}
}

func regionBrushHasInk(b *brushObj) bool {
	if b == nil {
		return false
	}
	if b.pattern != nil || b.mono != nil {
		return true
	}
	return b.brush.Style != BS_NULL && b.brush.Style != BS_HOLLOW
}

// regionBrushSampleAt samples an explicit brush. fg resolves the brush's own
// LogBrush.Color through the DC palette; background/text colours and the
// background mode come from the DC at paint time. DIB pattern tiles use the
// same device-coordinate origin and modulo convention as brushSampleAt, but
// never require or alter the DC's selected brush.
func regionBrushSampleAt(b *brushObj, org PointL, x, y int, resolve func(ColorRef) color.RGBA, colors brushColors) brushSample {
	def := colors
	if b != nil {
		if resolve != nil {
			def.fg = resolve(b.brush.Color)
		} else {
			def.fg = color.RGBA{R: b.brush.Color.Red, G: b.brush.Color.Green, B: b.brush.Color.Blue, A: 255}
		}
	}
	return sampleBrushAt(b, org, x, y, def)
}
