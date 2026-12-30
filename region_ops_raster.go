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
				c := regionBrushColorAt(style.brush, style.brushOrg, int(x), int(y))
				if rop == R2_COPYPEN {
					img.SetRGBA(int(x), int(y), c)
					continue
				}
				img.SetRGBA(int(x), int(y), applyROP2(rop, c, dst))
			}
		}
	}
}

func regionBrushHasInk(b *brushObj) bool {
	if b == nil {
		return false
	}
	if b.pattern != nil {
		return true
	}
	return b.brush.Style != BS_NULL && b.brush.Style != BS_HOLLOW
}

// regionBrushColorAt samples an explicit brush. DIB pattern tiles use the
// same device-coordinate origin and modulo convention as brushColorAt, but
// never require or alter the DC's selected brush.
func regionBrushColorAt(b *brushObj, org PointL, x, y int) color.RGBA {
	if b != nil && b.pattern != nil {
		pb := b.pattern.Bounds()
		w, h := pb.Dx(), pb.Dy()
		if w > 0 && h > 0 {
			px := pb.Min.X + modPositive(x-int(org.X), w)
			py := pb.Min.Y + modPositive(y-int(org.Y), h)
			r, g, bl, a := b.pattern.At(px, py).RGBA()
			return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(bl >> 8), A: uint8(a >> 8)}
		}
	}
	if b == nil {
		return color.RGBA{A: 255}
	}
	return b.brush.Color.RGBA()
}
