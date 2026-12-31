package emf

import (
	"encoding/binary"
	"image/color"
)

// hatchMask reports whether an 8x8 hatch cell carries the foreground colour
// for the given LogBrush.BrushHatch style (MS-WMF §2.1.1.12 / MS-EMF §2.1.17).
// dx, dy are the device offsets from the brush origin already reduced
// modulo 8.
func hatchMask(style uint32, dx, dy int) bool {
	switch style {
	case HS_HORIZONTAL:
		return dy == 6
	case HS_VERTICAL:
		return dx == 1
	case HS_FDIAGONAL:
		return dx == dy
	case HS_BDIAGONAL:
		return (dx+dy)%8 == 7
	case HS_CROSS:
		return dx == 1 || dy == 6
	case HS_DIAGCROSS:
		return dx == dy || (dx+dy)%8 == 7
	}
	return false
}

// monoPattern is the decoded EMR_CREATEMONOBRUSH 1-bpp bitmap. A set bit
// selects the DC background colour, a clear bit the DC text colour.
type monoPattern struct {
	width, height int
	// topDown is true when BITMAPINFOHEADER.biHeight is negative; rows are
	// then stored starting at the top display row.
	topDown bool
	bits    []byte
	stride  int
}

func (m *monoPattern) at(dx, dy int) bool {
	if m == nil || m.width <= 0 || m.height <= 0 || m.stride <= 0 {
		return false
	}
	col := modPositive(dx, m.width)
	row := modPositive(dy, m.height)
	if !m.topDown {
		row = m.height - 1 - row
	}
	if row < 0 || row >= m.height {
		return false
	}
	off := row*m.stride + col/8
	if off < 0 || off >= len(m.bits) {
		return false
	}
	return m.bits[off]&(0x80>>uint(col%8)) != 0
}

// decodeMonoPattern parses the DIB header and bits of EMR_CREATEMONOBRUSH.
// The bitmap is a 1-bpp BI_RGB DIB without a colour table (colour usage is
// ignored); positive biHeight stores rows bottom-up.
func decodeMonoPattern(bmi, bits []byte, lim Limits) *monoPattern {
	if len(bmi) < 40 {
		return nil
	}
	hdr := binary.LittleEndian.Uint32(bmi[0:4])
	if hdr < 40 || int(hdr) > len(bmi) {
		return nil
	}
	w := int32(binary.LittleEndian.Uint32(bmi[4:8]))
	hs := int32(binary.LittleEndian.Uint32(bmi[8:12]))
	planes := binary.LittleEndian.Uint16(bmi[12:14])
	bitCount := binary.LittleEndian.Uint16(bmi[14:16])
	compression := binary.LittleEndian.Uint32(bmi[16:20])
	if bitCount != 1 || compression != 0 || planes != 1 {
		return nil
	}
	topDown := hs < 0
	h := int64(hs)
	if topDown {
		h = -h
	}
	if w <= 0 || hs == 0 || w > 1<<16 || h > 1<<16 {
		return nil
	}
	if int64(w)*h > lim.MaxImagePixels {
		return nil
	}
	stride := ((int(w)+7)/8 + 3) &^ 3
	if int64(stride)*h > int64(lim.MaxImageBytes) || int64(len(bits)) < int64(stride)*h {
		return nil
	}
	// Keep an owned copy so the pattern does not pin the record buffer.
	owned := make([]byte, stride*int(h))
	copy(owned, bits[:stride*int(h)])
	return &monoPattern{width: int(w), height: int(h), topDown: topDown, bits: owned, stride: stride}
}

// brushColors holds the resolved colours a brush draws with. fg is the brush
// colour (LogBrush.Color); hatched and monochrome brushes take the background
// and text colours from the DC at paint time.
type brushColors struct {
	fg, bk, text color.RGBA
	mode         uint32
}

// brushSample is one device pixel produced by a brush. skip is true when the
// brush leaves the destination untouched (BS_NULL, or a background pixel of a
// transparent hatched or monochrome brush).
type brushSample struct {
	rgba color.RGBA
	skip bool
}

// sampleBrushAt returns the brush colour at device pixel (x, y).
func sampleBrushAt(b *brushObj, org PointL, x, y int, def brushColors) brushSample {
	if b == nil {
		return brushSample{skip: true}
	}
	// A decoded pattern (DIB or monochrome) paints regardless of the
	// LogBrush.Style field.
	if b.mono != nil {
		dx, dy := x-int(org.X), y-int(org.Y)
		if b.mono.at(dx, dy) {
			return brushSample{rgba: def.bk}
		}
		if def.mode == BK_TRANSPARENT {
			return brushSample{skip: true}
		}
		return brushSample{rgba: def.text}
	}
	if b.pattern != nil {
		pb := b.pattern.Bounds()
		w, h := pb.Dx(), pb.Dy()
		if w > 0 && h > 0 {
			px := pb.Min.X + modPositive(x-int(org.X), w)
			py := pb.Min.Y + modPositive(y-int(org.Y), h)
			r, g, bl, a := b.pattern.At(px, py).RGBA()
			return brushSample{rgba: color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(bl >> 8), A: uint8(a >> 8)}}
		}
		return brushSample{rgba: def.fg}
	}
	if b.brush.Style == BS_NULL || b.brush.Style == BS_HOLLOW {
		return brushSample{skip: true}
	}
	if b.brush.Style == BS_HATCHED && b.brush.Hatch <= HS_DIAGCROSS {
		dx := modPositive(x-int(org.X), 8)
		dy := modPositive(y-int(org.Y), 8)
		if hatchMask(b.brush.Hatch, dx, dy) {
			return brushSample{rgba: def.fg}
		}
		if def.mode == BK_TRANSPARENT {
			return brushSample{skip: true}
		}
		return brushSample{rgba: def.bk}
	}
	return brushSample{rgba: def.fg}
}

// dcBrushColors returns the colours for the DC's selected brush. A zero
// bkMode is the DC default (opaque); only BK_TRANSPARENT suppresses the
// background pixels of hatched and monochrome brushes.
func (dc *deviceContext) dcBrushColors() brushColors {
	mode := uint32(BK_OPAQUE)
	if dc.bkMode == BK_TRANSPARENT {
		mode = BK_TRANSPARENT
	}
	return brushColors{fg: dc.brushColor(), bk: dc.resolveColor(dc.bkColor), text: dc.resolveColor(dc.textColor), mode: mode}
}

// patternBrush reports whether the brush needs per-pixel sampling instead of
// a single solid colour (DIB pattern, monochrome pattern or hatch 0..5).
func patternBrush(b *brushObj) bool {
	if b == nil {
		return false
	}
	if b.mono != nil || b.pattern != nil {
		return true
	}
	return b.brush.Style == BS_HATCHED && b.brush.Hatch <= HS_DIAGCROSS
}

// brushOpaqueAt samples the DC's selected brush at device pixel (x, y) as an
// opaque pattern: PatBlt and ROP3 blits always take the hatch/mono background
// colour even when the text background mode is BK_TRANSPARENT. ok is false
// when the brush leaves the pixel untouched (BS_NULL/hollow, or no brush).
func (dc *deviceContext) brushOpaqueAt(x, y int) (rgba color.RGBA, ok bool) {
	def := dc.dcBrushColors()
	def.mode = BK_OPAQUE
	s := sampleBrushAt(dc.brush, dc.brushOrg, x, y, def)
	return s.rgba, !s.skip
}

// brushSampleAt samples the DC's selected brush at device pixel (x, y).
func (dc *deviceContext) brushSampleAt(x, y int) brushSample {
	return sampleBrushAt(dc.brush, dc.brushOrg, x, y, dc.dcBrushColors())
}

// paintBrushPixel applies one brush sample to a destination pixel. COPY
// (R2_COPYPEN) writes the sample as-is; every other ROP2 combines it with
// the destination through applyROP2.
func paintBrushPixel(s brushSample, rop uint32, dst color.RGBA) color.RGBA {
	if s.skip {
		return dst
	}
	if rop == R2_COPYPEN {
		return s.rgba
	}
	return applyROP2(rop, s.rgba, dst)
}
