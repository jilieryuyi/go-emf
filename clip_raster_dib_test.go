package emf

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"testing"
)

// This file is intentionally an independent raster contract suite. Expected
// pixels are computed below from the documented sampling, alpha, ROP and glyph
// rules; none of the production fill/blend/layout helpers produce expected
// values. Wire builders shared with other tests are used only for input.

type crdMap struct {
	m11, m12, m21, m22, dx, dy float64
	hasWorld                   bool
	wx, wy, wex, wey           float64
	vx, vy, vex, vey           float64
	scale                      float64
}

func crdIdentity(scale float64) crdMap {
	return crdMap{wex: 1, wey: 1, vex: 1, vey: 1, scale: scale}
}

func (m crdMap) point(x, y float64) (float64, float64) {
	if m.hasWorld {
		x, y = m.m11*x+m.m21*y+m.dx, m.m12*x+m.m22*y+m.dy
	}
	wex, wey, vex, vey := m.wex, m.wey, m.vex, m.vey
	if wex == 0 {
		wex = 1
	}
	if wey == 0 {
		wey = 1
	}
	if vex == 0 {
		vex = 1
	}
	if vey == 0 {
		vey = 1
	}
	x = (x-m.wx)*vex/wex + m.vx
	y = (y-m.wy)*vey/wey + m.vy
	if m.scale > 1 {
		x *= m.scale
		y *= m.scale
	}
	return x, y
}

func crdHarness(t *testing.T, w, h int32, scale float64) (*RasterDevice, *EMF, *image.RGBA) {
	t.Helper()
	dev := NewRasterDevice(float64(w), float64(h))
	dev.ssScale = scale
	e := &EMF{
		dc:     *newDeviceContext(),
		plus:   newPlusState(),
		header: EmrHeader{Bounds: RectL{Right: w, Bottom: h}},
		opts:   ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail},
	}
	dev.beginPlayback(e)
	return dev, e, dev.img
}

func crdPlay(t *testing.T, data []byte, scale float64) (*RasterDevice, *EMF, *image.RGBA) {
	t.Helper()
	dev := NewRasterDevice(2048, 2048)
	dev.ssScale = scale
	e, err := ParseWithOptions(data, dev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
	if err != nil {
		t.Fatalf("strict parse: %v", err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("strict playback: %v", err)
	}
	if ds := e.Diagnostics(); len(ds) != 0 {
		t.Fatalf("strict playback diagnostics: %+v", ds)
	}
	img, ok := dev.Image().(*image.RGBA)
	if !ok || img == nil {
		t.Fatalf("RasterDevice image = %T", dev.Image())
	}
	return dev, e, img
}

func crdBounds(data []byte, w, h int32) []byte {
	out := append([]byte(nil), data...)
	binary.LittleEndian.PutUint32(out[8:], 0)
	binary.LittleEndian.PutUint32(out[12:], 0)
	binary.LittleEndian.PutUint32(out[16:], uint32(w))
	binary.LittleEndian.PutUint32(out[20:], uint32(h))
	return out
}

func crdColor(r, g, b, a uint8) color.RGBA {
	return color.RGBA{R: r, G: g, B: b, A: a}
}

func crdPaint(img *image.RGBA, c color.RGBA) {
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func crdCheck(t *testing.T, label string, got, want *image.RGBA) {
	t.Helper()
	if got.Bounds() != want.Bounds() {
		t.Fatalf("%s bounds = %v, want %v", label, got.Bounds(), want.Bounds())
	}
	bad := 0
	for y := want.Bounds().Min.Y; y < want.Bounds().Max.Y; y++ {
		for x := want.Bounds().Min.X; x < want.Bounds().Max.X; x++ {
			w, g := want.RGBAAt(x, y), got.RGBAAt(x, y)
			if w != g {
				if bad < 6 {
					t.Errorf("%s at (%d,%d) = %v, want %v", label, x, y, g, w)
				}
				bad++
			}
		}
	}
	if bad != 0 {
		t.Fatalf("%s: %d pixel mismatches", label, bad)
	}
}

// snapshot converts an arbitrary source without using the production
// converter, preserving the source's own bounds.
func crdSnapshot(src image.Image) *image.RGBA {
	b := src.Bounds()
	out := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.SetRGBA(x, y, color.RGBAModel.Convert(src.At(x, y)).(color.RGBA))
		}
	}
	return out
}

func crdSample(s *image.RGBA, r image.Rectangle, u, v float64) color.RGBA {
	fx := u*float64(r.Dx()) - 0.5
	fy := v*float64(r.Dy()) - 0.5
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(x0), fy-float64(y0)
	at := func(x, y int) color.RGBA {
		if x < r.Min.X {
			x = r.Min.X
		}
		if x >= r.Max.X {
			x = r.Max.X - 1
		}
		if y < r.Min.Y {
			y = r.Min.Y
		}
		if y >= r.Max.Y {
			y = r.Max.Y - 1
		}
		return s.RGBAAt(x, y)
	}
	a, b, c, d := at(r.Min.X+x0, r.Min.Y+y0), at(r.Min.X+x0+1, r.Min.Y+y0),
		at(r.Min.X+x0, r.Min.Y+y0+1), at(r.Min.X+x0+1, r.Min.Y+y0+1)
	lerp := func(p, q uint8) float64 { return float64(p) + (float64(q)-float64(p))*tx }
	ch := func(p, q, p1, q1 uint8) uint8 {
		top, bot := lerp(p, q), lerp(p1, q1)
		v := top + (bot-top)*ty
		if v < 0 {
			v = 0
		} else if v > 255 {
			v = 255
		}
		return uint8(v + 0.5)
	}
	return color.RGBA{R: ch(a.R, b.R, c.R, d.R), G: ch(a.G, b.G, c.G, d.G),
		B: ch(a.B, b.B, c.B, d.B), A: ch(a.A, b.A, c.A, d.A)}
}

func crdOver(src, dst color.RGBA) color.RGBA {
	sa, da := uint32(src.A), uint32(dst.A)
	if da == 0 {
		da = 255
	}
	inv := 255 - sa
	outA := sa*255 + da*inv
	mix := func(s, d uint8) uint8 {
		return uint8((uint32(s)*sa*255 + uint32(d)*da*inv + outA/2) / outA)
	}
	return color.RGBA{R: mix(src.R, dst.R), G: mix(src.G, dst.G), B: mix(src.B, dst.B), A: uint8(outA / 255)}
}

// crdBoundsOfPixels computes the finite half-open device enclosure using
// pixel-center coverage, clamped to the destination image.
func crdBoundsOfPixels(minX, minY, maxX, maxY float64, b image.Rectangle) image.Rectangle {
	if b.Empty() || math.IsNaN(minX+minY+maxX+maxY) || math.IsInf(minX+minY+maxX+maxY, 0) {
		return image.Rectangle{}
	}
	lim := func(v float64, lo, hi int) int {
		if v <= float64(lo) {
			return lo
		}
		if v >= float64(hi) {
			return hi
		}
		return int(math.Ceil(v))
	}
	return image.Rect(lim(minX-0.5, b.Min.X, b.Max.X), lim(minY-0.5, b.Min.Y, b.Max.Y),
		lim(maxX-0.5, b.Min.X, b.Max.X), lim(maxY-0.5, b.Min.Y, b.Max.Y))
}

// crdExpectDIB writes the independently computed result into dst. allow is the
// visited logical clip mask; sampling uses the complete destination domain.
func crdExpectDIB(dst *image.RGBA, mp crdMap, dest PointL, size SizeL, src image.Image, allow func(x, y int) bool) {
	if dst == nil || src == nil || size.CX == 0 || size.CY == 0 {
		return
	}
	snap := crdSnapshot(src)
	r := snap.Bounds().Intersect(snap.Bounds())
	if r.Empty() {
		return
	}
	x, y := mp.point(float64(dest.X), float64(dest.Y))
	x1, y1 := mp.point(float64(dest.X), float64(dest.Y))
	x2, y2 := mp.point(float64(dest.X)+float64(size.CX), float64(dest.Y)+float64(size.CY))
	dx, dy := x2-x1, y2-y1
	dstRect := crdBoundsOfPixels(math.Min(x, x+dx), math.Min(y, y+dy), math.Max(x, x+dx), math.Max(y, y+dy), dst.Bounds())
	drawR := dstRect.Intersect(dst.Bounds())
	for py := drawR.Min.Y; py < drawR.Max.Y; py++ {
		for px := drawR.Min.X; px < drawR.Max.X; px++ {
			if allow != nil && !allow(px, py) {
				continue
			}
			u := (float64(px-dstRect.Min.X) + 0.5) / float64(dstRect.Dx())
			v := (float64(py-dstRect.Min.Y) + 0.5) / float64(dstRect.Dy())
			c := crdSample(snap, r, u, v)
			if c.A == 0 {
				continue
			}
			if c.A == 255 {
				dst.SetRGBA(px, py, c)
			} else {
				dst.SetRGBA(px, py, crdOver(c, dst.RGBAAt(px, py)))
			}
		}
	}
}

// crdAlphaStripes is deliberately colour- and alpha-varying, so a shifted
// sample domain, wrong row order, or a missed write is visible.
func crdAlphaStripes(b image.Rectangle) *image.RGBA {
	src := image.NewRGBA(b)
	as := []uint8{0, 64, 128, 255, 192, 96, 0, 224}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			i := x - b.Min.X + (y-b.Min.Y)*b.Dx()
			src.SetRGBA(x, y, crdColor(uint8(37+i*29), uint8(203-i*11), uint8(17+i*17), as[i%len(as)]))
		}
	}
	return src
}

func TestClipRasterDIBDeviceAlphaAndSamplingDomain(t *testing.T) {
	for _, tc := range []struct {
		name    string
		scale   float64
		dest    PointL
		size    SizeL
		w, h    int32
		allowed func(x, y int) bool
	}{
		{name: "ss1 negative origin", scale: 1, dest: PointL{-4, -4}, size: SizeL{18, 12}, w: 24, h: 20},
		{name: "ss2 negative origin", scale: 2, dest: PointL{-4, -4}, size: SizeL{18, 12}, w: 24, h: 20},
		{name: "ss2 negative extents", scale: 2, dest: PointL{14, 8}, size: SizeL{-18, -12}, w: 24, h: 20},
		{name: "ss2 mixed signs", scale: 2, dest: PointL{-4, 8}, size: SizeL{18, -12}, w: 24, h: 20},
		{name: "ss2 fully outside", scale: 2, dest: PointL{-40, 30}, size: SizeL{18, 12}, w: 24, h: 20},
		{name: "subpixel destination", scale: 1, dest: PointL{-2, 1}, size: SizeL{17, 11}, w: 24, h: 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dev, e, got := crdHarness(t, tc.w, tc.h, tc.scale)
			want := image.NewRGBA(got.Bounds())
			crdPaint(want, crdColor(21, 43, 67, 255))
			crdPaint(got, crdColor(21, 43, 67, 255))
			// Alpha-varying RGBA is a direct device contract: wire DIB decoding
			// supplies opaque pixels even when an input byte has another mask.
			src := crdAlphaStripes(image.Rect(0, 0, 7, 5))
			dev.drawDIB(tc.dest, tc.size, src)
			crdExpectDIB(want, crdIdentity(tc.scale), tc.dest, tc.size, src, nil)
			crdCheck(t, "direct RGBA source", got, want)
			_ = e
		})
	}
}

func TestClipRasterDIBZeroEmptyAndForeignSources(t *testing.T) {
	dev, _, got := crdHarness(t, 20, 16, 2)
	base := crdColor(35, 79, 131, 255)
	crdPaint(got, base)
	changed := image.NewRGBA(got.Bounds())
	crdPaint(changed, base)
	src := crdAlphaStripes(image.Rect(0, 0, 3, 2))
	for _, axis := range []SizeL{{0, 8}, {8, 0}, {0, 0}} {
		dev.drawDIB(PointL{3, 2}, axis, src)
	}
	dev.drawDIB(PointL{3, 2}, SizeL{8, 8}, nil)
	// Empty image bounds and a source with no finite overlap.
	dev.drawDIB(PointL{0, 0}, SizeL{8, 8}, image.NewRGBA(image.Rectangle{}))
	// Non-finite affine transforms cover no pixels.
	e := dev.emf
	e.dc.hasWorld = true
	for i, xf := range []XForm{
		{M11: float32(math.NaN()), M22: 1}, {M11: 1, M12: float32(math.Inf(1))},
		{M11: 1, M22: 1, Dx: float32(math.Inf(-1))},
	} {
		e.dc.world = xf
		dev.drawDIB(PointL{0, 0}, SizeL{12, 12}, src)
		if i == 0 {
			crdCheck(t, "zero-axis or nil source modified the image", got, changed)
		}
	}
	crdCheck(t, "empty and non-finite destination", got, changed)

	// A foreign image type is sampled on its own non-zero origin; conversion
	// and sampling must not silently re-origin or assume RGBA storage.
	dev2, e2, got2 := crdHarness(t, 20, 16, 1)
	crdPaint(got2, base)
	want2 := image.NewRGBA(got2.Bounds())
	crdPaint(want2, base)
	src2 := image.NewGray(image.Rect(3, 5, 8, 8))
	for y := 5; y < 8; y++ {
		for x := 3; x < 8; x++ {
			src2.SetGray(x, y, color.Gray{Y: uint8(24 + (x-3)*31 + (y-5)*59)})
		}
	}
	dev2.drawDIB(PointL{1, 2}, SizeL{15, 11}, src2)
	crdExpectDIB(want2, crdIdentity(1), PointL{1, 2}, SizeL{15, 11}, src2, nil)
	crdCheck(t, "Gray source", got2, want2)
	_ = e2

	// Clipping only filters writes. Samples come from the unclipped 17x13
	// domain, including at both edges of each visible hole.
	dev3, e3, got3 := crdHarness(t, 22, 18, 1)
	crdPaint(got3, base)
	want3 := image.NewRGBA(got3.Bounds())
	crdPaint(want3, base)
	src3 := crdAlphaStripes(image.Rect(0, 0, 6, 4))
	e3.dc.clip = &regionObj{rects: []RectL{{2, 1, 5, 17}, {11, 3, 19, 9}}}
	dev3.drawDIB(PointL{-2, 1}, SizeL{17, 13}, src3)
	allow := func(x, y int) bool {
		return (x >= 2 && x < 5 && y >= 1 && y < 17) || (x >= 11 && x < 19 && y >= 3 && y < 9)
	}
	crdExpectDIB(want3, crdIdentity(1), PointL{-2, 1}, SizeL{17, 13}, src3, allow)
	crdCheck(t, "clipped sampling domain", got3, want3)
}

// crdDIBRecord makes a real STRETCHDIBITS/SETDIBITSTODEVICE wire record.
// Rows in the wire buffer are BGR with four-byte alignment. Designate the
// buffer bottom-up or top-down solely through the signed height.
func crdDIBRecord(typ uint32, dest PointL, size SizeL, rows [][][3]byte, topDown bool) []byte {
	width, height := len(rows[0]), len(rows)
	stride := (3*width + 3) &^ 3
	bmi := bih(int32(width), int32(height), 24, biRGB, 0)
	if topDown {
		binary.LittleEndian.PutUint32(bmi[8:], uint32(int32(-height)))
	}
	bits := make([]byte, 0, stride*height)
	for i := 0; i < height; i++ {
		row := rows[i]
		if !topDown {
			row = rows[height-1-i]
		}
		for x := 0; x < width; x++ {
			bits = append(bits, row[x][2], row[x][1], row[x][0])
		}
		bits = append(bits, make([]byte, stride-3*width)...)
	}
	rec := make([]byte, 80)
	binary.LittleEndian.PutUint32(rec[24:], uint32(dest.X))
	binary.LittleEndian.PutUint32(rec[28:], uint32(dest.Y))
	binary.LittleEndian.PutUint32(rec[48:], 80)
	binary.LittleEndian.PutUint32(rec[52:], uint32(len(bmi)))
	offBits := 80 + len(bmi)
	binary.LittleEndian.PutUint32(rec[56:], uint32(offBits))
	binary.LittleEndian.PutUint32(rec[60:], uint32(len(bits)))
	binary.LittleEndian.PutUint32(rec[72:], uint32(size.CX))
	binary.LittleEndian.PutUint32(rec[76:], uint32(size.CY))
	rec = append(rec, bmi...)
	rec = append(rec, bits...)
	return rawRec(typ, rec[8:])
}

func crdXForm(x XForm) []byte {
	return bCat(bF32(x.M11), bF32(x.M12), bF32(x.M21), bF32(x.M22), bF32(x.Dx), bF32(x.Dy))
}

func crdSetWorld(x XForm) []byte {
	return emfRec(EMR_SETWORLDTRANSFORM, crdXForm(x))
}

func crdModifyWorld(x XForm, mode uint32) []byte {
	return emfRec(EMR_MODIFYWORLDTRANSFORM, bCat(crdXForm(x), bU32(mode)))
}

func crdWindowExt(cx, cy int32) []byte {
	return emfRec(EMR_SETWINDOWEXTEX, bCat(bU32(uint32(cx)), bU32(uint32(cy))))
}

func crdViewExt(cx, cy int32) []byte {
	return emfRec(EMR_SETVIEWPORTEXTEX, bCat(bU32(uint32(cx)), bU32(uint32(cy))))
}

func crdWindowOrg(x, y int32) []byte {
	return emfRec(EMR_SETWINDOWORGEX, bCat(bI32(x), bI32(y)))
}

func crdViewOrg(x, y int32) []byte {
	return emfRec(EMR_SETVIEWPORTORGEX, bCat(bI32(x), bI32(y)))
}

func crdColorRecord(typ uint32, r, g, b uint8) []byte {
	return emfRec(typ, []byte{r, g, b, 0})
}

func crdAlign(v uint32) []byte  { return emfRec(EMR_SETTEXTALIGN, bU32(v)) }
func crdBkMode(v uint32) []byte { return emfRec(EMR_SETBKMODE, bU32(v)) }

func crdSelect(id uint32) []byte { return emfRec(EMR_SELECTOBJECT, bU32(id)) }
func crdDelete(id uint32) []byte { return emfRec(EMR_DELETEOBJECT, bU32(id)) }

func crdSolidBrush(id uint32, r, g, b uint8) []byte {
	return emfRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(id), bU32(BS_SOLID), []byte{r, g, b, 0}, bU32(0)))
}

func crdPen(id uint32, width int32, r, g, b uint8) []byte {
	style := uint32(PS_SOLID)
	if width != 1 {
		// MS-EMF §2.2.19: only geometric pens can have a width other than 1.
		// Keep legacy penObj.extended=false rendering while using legal wire.
		style |= PS_GEOMETRIC
	}
	return emfRec(EMR_CREATEPEN, bCat(bU32(id), bU32(style), bI32(width), bI32(0), []byte{r, g, b, 0}))
}

func crdFont(id uint32, height int32) []byte {
	lf := make([]byte, 92)
	binary.LittleEndian.PutUint32(lf, uint32(height))
	binary.LittleEndian.PutUint32(lf[16:], 400)
	return emfRec(EMR_EXTCREATEFONTINDIRECTW, bCat(bU32(id), lf))
}

func crdROP2(v uint32) []byte { return emfRec(EMR_SETROP2, bU32(v)) }

func crdRect(r RectL) []byte { return emfRec(EMR_RECTANGLE, rectBody(r)) }

func crdBitBlt(x, y, cx, cy int32, rop uint32) []byte {
	// EMR_BITBLT is a 100-byte record. Its bitmap-buffer fields stay zero, so
	// strict replay reaches the PATBLT fallback with no source DIB.
	rec := make([]byte, 100)
	binary.LittleEndian.PutUint32(rec[24:], uint32(x))
	binary.LittleEndian.PutUint32(rec[28:], uint32(y))
	binary.LittleEndian.PutUint32(rec[32:], uint32(cx))
	binary.LittleEndian.PutUint32(rec[36:], uint32(cy))
	binary.LittleEndian.PutUint32(rec[40:], rop)
	return rawRec(EMR_BITBLT, rec[8:])
}

func crdMoveTo(p PointL) []byte {
	return emfRec(EMR_MOVETOEX, bCat(bI32(p.X), bI32(p.Y)))
}
func crdLineTo(p PointL) []byte {
	return emfRec(EMR_LINETO, bCat(bI32(p.X), bI32(p.Y)))
}

func crdClipPolyFill(v uint32) []byte { return emfRec(EMR_SETPOLYFILLMODE, bU32(v)) }

// crdRenderExpect independently performs the transcoder's final 2x sample
// from a known, already rendered device image.
func crdRenderExpect(dev *image.RGBA, out image.Rectangle) *image.RGBA {
	got := image.NewRGBA(out)
	for y := out.Min.Y; y < out.Max.Y; y++ {
		for x := out.Min.X; x < out.Max.X; x++ {
			c := crdSample(dev, dev.Bounds(), (float64(x-out.Min.X)+0.5)/float64(out.Dx()),
				(float64(y-out.Min.Y)+0.5)/float64(out.Dy()))
			got.SetRGBA(x, y, c)
		}
	}
	return got
}

func TestClipRasterDIRECTWire24Bit(t *testing.T) {
	rows := [][][3]byte{
		{{241, 17, 19}, {37, 207, 65}, {84, 109, 199}, {233, 181, 41}, {51, 47, 223}},
		{{29, 61, 235}, {149, 187, 77}, {7, 103, 139}, {219, 11, 167}, {91, 211, 113}},
		{{201, 79, 29}, {69, 229, 149}, {121, 17, 211}, {17, 191, 235}, {191, 67, 107}},
	}
	srcPixels := func() *image.RGBA {
		s := image.NewRGBA(image.Rect(0, 0, 5, 3))
		for y, row := range rows {
			for x, r := range row {
				s.SetRGBA(x, y, crdColor(r[0], r[1], r[2], 255))
			}
		}
		return s
	}
	// EMR_SETDIBITSTODEVICE shares the embedded bitmap layout but not the
	// destination semantics (it drops scanlines at rclBounds.Left/Top and never
	// scales), so it is covered by TestClipRasterDIRECTWireSetDIBitsToDevice in
	// setdib_test.go.
	for _, typ := range []uint32{EMR_STRETCHDIBITS} {
		for _, topDown := range []bool{false, true} {
			for _, tc := range []struct {
				name  string
				scale float64
				dest  PointL
				size  SizeL
				r     RectL
			}{
				{"identity at origin", 1, PointL{1, 2}, SizeL{5, 3}, RectL{0, 0, 20, 16}},
				{"scaled negative origin", 1, PointL{-4, -4}, SizeL{34, 26}, RectL{0, 0, 24, 20}},
				{"negative size with offset", 1, PointL{17, 15}, SizeL{-13, -11}, RectL{0, 0, 24, 20}},
				{"flipped destination under transform", 2, PointL{14, 10}, SizeL{-13, -11}, RectL{0, 0, 24, 20}},
				{"mixed signs with clipping", 2, PointL{-3, 6}, SizeL{15, -14}, RectL{0, 0, 24, 20}},
				{"zero width", 1, PointL{4, 4}, SizeL{0, 12}, RectL{0, 0, 20, 16}},
				{"zero height", 1, PointL{4, 4}, SizeL{12, 0}, RectL{0, 0, 20, 16}},
				{"zero both", 2, PointL{4, 4}, SizeL{0, 0}, RectL{0, 0, 20, 16}},
				{"clipped destination", 1, PointL{-3, -2}, SizeL{14, 12}, RectL{2, 1, 10, 8}},
				{"off canvas", 2, PointL{32, 2}, SizeL{9, 9}, RectL{0, 0, 20, 16}},
			} {
				t.Run(fmtRecord(typ, topDown, tc.name), func(t *testing.T) {
					w, h := int32(20), int32(16)
					if tc.scale == 2 {
						w, h = 24, 20
					}
					data := crdBounds(buildEMF(clipRectRec(EMR_INTERSECTCLIPRECT, tc.r),
						crdDIBRecord(typ, tc.dest, tc.size, rows, topDown)), w, h)
					dev, _, got := crdPlay(t, data, tc.scale)
					want := image.NewRGBA(got.Bounds())
					crdPaint(want, color.RGBA{255, 255, 255, 255})
					// This wire path uses an opaque 24-bit BI_RGB payload. Its
					// destination is a screen-space box, not alpha blending.
					crdExpectDIB(want, crdIdentity(tc.scale), tc.dest, tc.size, srcPixels(), func(x, y int) bool {
						// A non-empty source rectangle narrows the destination.
						rr := crdMap{wex: 1, wey: 1, vex: 1, vey: 1, scale: tc.scale}
						aX, aY := rr.point(float64(tc.r.Left), float64(tc.r.Top))
						bX, bY := rr.point(float64(tc.r.Right), float64(tc.r.Bottom))
						cover := crdBoundsOfPixels(math.Min(aX, bX), math.Min(aY, bY), math.Max(aX, bX), math.Max(aY, bY), got.Bounds())
						return x >= cover.Min.X && x < cover.Max.X && y >= cover.Min.Y && y < cover.Max.Y
					})
					crdCheck(t, fmtRecord(typ, topDown, tc.name), got, want)
					if tc.scale == 2 && tc.name == "scaled negative origin" {
						full := image.NewRGBA(got.Bounds())
						crdPaint(full, color.RGBA{255, 255, 255, 255})
						crdExpectDIB(full, crdIdentity(2), tc.dest, tc.size, srcPixels(), nil)
						rendered, err := RenderToImage(data, 100, 100)
						if err != nil {
							t.Fatalf("RenderToImage: %v", err)
						}
						out, ok := rendered.(*image.RGBA)
						if !ok {
							t.Fatalf("RenderToImage returned %T", rendered)
						}
						crdCheck(t, "2x device supersampling", got, full)
						crdCheck(t, "independent RenderToImage downsample", out, crdRenderExpect(full, out.Bounds()))
						_ = dev
					}
				})
			}
		}
	}
}

func fmtRecord(typ uint32, topDown bool, name string) string {
	kind := "bottom-up"
	if topDown {
		kind = "top-down"
	}
	return RecordName(typ) + "/" + kind + "/" + name
}

func crdBrushPatternRecord(id uint32, rows [][][3]byte, topDown bool) []byte {
	width, height := len(rows[0]), len(rows)
	stride := (3*width + 3) &^ 3
	bmi := bih(int32(width), int32(height), 24, biRGB, 0)
	if topDown {
		binary.LittleEndian.PutUint32(bmi[8:], uint32(int32(-height)))
	}
	bits := make([]byte, 0, stride*height)
	for i := 0; i < height; i++ {
		row := rows[i]
		if !topDown {
			row = rows[height-1-i]
		}
		for x := 0; x < width; x++ {
			bits = append(bits, row[x][2], row[x][1], row[x][0])
		}
		bits = append(bits, make([]byte, stride-3*width)...)
	}
	rec := make([]byte, 32)
	binary.LittleEndian.PutUint32(rec[8:], id)
	offBmi := 32
	offBits := offBmi + len(bmi)
	binary.LittleEndian.PutUint32(rec[16:], uint32(offBmi))
	binary.LittleEndian.PutUint32(rec[20:], uint32(len(bmi)))
	binary.LittleEndian.PutUint32(rec[24:], uint32(offBits))
	binary.LittleEndian.PutUint32(rec[28:], uint32(len(bits)))
	rec = append(rec, bmi...)
	rec = append(rec, bits...)
	return rawRec(EMR_CREATEDIBPATTERNBRUSHPT, rec[8:])
}

func crdBrushOrg(x, y int32) []byte {
	return emfRec(EMR_SETBRUSHORGEX, bCat(bI32(x), bI32(y)))
}

func crdRop2Oracle(mode uint32, b, d color.RGBA) color.RGBA {
	var r, g, bl uint8
	back := color.RGBA{R: 255 - b.R, G: 255 - b.G, B: 255 - b.B}
	dback := color.RGBA{R: 255 - d.R, G: 255 - d.G, B: 255 - d.B}
	switch mode {
	case R2_BLACK:
		return color.RGBA{A: 255}
	case R2_WHITE:
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}
	case R2_NOP:
		return d
	case R2_NOT:
		return color.RGBA{R: dback.R, G: dback.G, B: dback.B, A: d.A}
	case R2_COPYPEN:
		return color.RGBA{R: b.R, G: b.G, B: b.B, A: 255}
	case R2_NOTCOPYPEN:
		return color.RGBA{R: back.R, G: back.G, B: back.B, A: 255}
	case R2_MASKPEN:
		r, g, bl = b.R&d.R, b.G&d.G, b.B&d.B
	case R2_MASKNOTPEN:
		r, g, bl = back.R&d.R, back.G&d.G, back.B&d.B
	case R2_MASKPENNOT:
		r, g, bl = b.R&dback.R, b.G&dback.G, b.B&dback.B
	case R2_NOTMASKPEN:
		r, g, bl = 255-(b.R&d.R), 255-(b.G&d.G), 255-(b.B&d.B)
	case R2_MERGEPEN:
		r, g, bl = b.R|d.R, b.G|d.G, b.B|d.B
	case R2_MERGENOTPEN:
		r, g, bl = back.R|d.R, back.G|d.G, back.B|d.B
	case R2_MERGEPENNOT:
		r, g, bl = b.R|dback.R, b.G|dback.G, b.B|dback.B
	case R2_NOTMERGEPEN:
		r, g, bl = 255-(b.R|d.R), 255-(b.G|d.G), 255-(b.B|d.B)
	case R2_XORPEN:
		r, g, bl = b.R^d.R, b.G^d.G, b.B^d.B
	case R2_NOTXORPEN:
		r, g, bl = 255-(b.R^d.R), 255-(b.G^d.G), 255-(b.B^d.B)
	default:
		return color.RGBA{R: b.R, G: b.G, B: b.B, A: 255}
	}
	return color.RGBA{R: r, G: g, B: bl, A: 255}
}

// crdRectOracle independently applies mapped rectangle writes. Solid COPY
// uses the internal rectangle compositor; ROP2 and pattern writes replace
// pixels, respecting the DC clip. Floor/ceil normalization applies to the
// pixel coverage of reversed or fractional boxes.
func crdRectOracle(dst *image.RGBA, mp crdMap, rr RectL, src color.RGBA, rop uint32, compositor bool, allow func(x, y int) bool) {
	aX, aY := mp.point(float64(rr.Left), float64(rr.Top))
	bX, bY := mp.point(float64(rr.Right), float64(rr.Bottom))
	x1, x2 := math.Min(aX, bX), math.Max(aX, bX)
	y1, y2 := math.Min(aY, bY), math.Max(aY, bY)
	trunc := func(v float64) int { return int(v) }
	// RECTANGLE takes the compositor only for solid COPY; other ROP2 inks
	// enumerate floor(min)..ceil(max) pixels after reversing the axes.
	var box image.Rectangle
	if compositor {
		b := dst.Bounds()
		clamp := func(v, lo, hi float64) float64 { return math.Min(math.Max(v, lo), hi) }
		x1, x2 = clamp(x1, float64(b.Min.X)-1, float64(b.Max.X)+1), clamp(x2, float64(b.Min.X)-1, float64(b.Max.X)+1)
		y1, y2 = clamp(y1, float64(b.Min.Y)-1, float64(b.Max.Y)+1), clamp(y2, float64(b.Min.Y)-1, float64(b.Max.Y)+1)
		ix0, ix1 := trunc(math.Min(x1, x2)), trunc(math.Max(x1, x2))
		iy0, iy1 := trunc(math.Min(y1, y2)), trunc(math.Max(y1, y2))
		if ix0 == ix1 {
			ix1++
		}
		if iy0 == iy1 {
			iy1++
		}
		box = image.Rect(ix0, iy0, ix1, iy1).Intersect(b)
	} else {
		b := dst.Bounds()
		ix0, ix1 := int(math.Floor(x1)), int(math.Ceil(x2))
		iy0, iy1 := int(math.Floor(y1)), int(math.Ceil(y2))
		if ix0 < b.Min.X {
			ix0 = b.Min.X
		}
		if iy0 < b.Min.Y {
			iy0 = b.Min.Y
		}
		if ix1 > b.Max.X {
			ix1 = b.Max.X
		}
		if iy1 > b.Max.Y {
			iy1 = b.Max.Y
		}
		if ix1 < ix0 {
			ix1 = ix0
		}
		if iy1 < iy0 {
			iy1 = iy0
		}
		box = image.Rect(ix0, iy0, ix1, iy1)
	}
	if box.Empty() {
		return
	}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if allow != nil && !allow(x, y) {
				continue
			}
			if compositor {
				if src.A == 255 {
					dst.SetRGBA(x, y, src)
				} else if src.A != 0 {
					dst.SetRGBA(x, y, crdOver(src, dst.RGBAAt(x, y)))
				}
				continue
			}
			dst.SetRGBA(x, y, crdRop2Oracle(rop, src, dst.RGBAAt(x, y)))
		}
	}
}

func crdMapFor(scale float64, world *XForm, wx, wy, wex, wey, vx, vy, vex, vey int32) crdMap {
	m := crdMap{wex: float64(wex), wey: float64(wey), vex: float64(vex), vey: float64(vey), wx: float64(wx), wy: float64(wy), vx: float64(vx), vy: float64(vy), scale: scale}
	if world != nil {
		m.hasWorld = true
		m.m11, m.m12, m.m21, m.m22, m.dx, m.dy = float64(world.M11), float64(world.M12), float64(world.M21), float64(world.M22), float64(world.Dx), float64(world.Dy)
	}
	return m
}

func TestClipRasterDIRECTWireROPAndBrushes(t *testing.T) {
	// A channel-separated opaque background distinguishes each binary op from
	// the retained destination and from a cross-channel swap. OPAQUE wire
	// colours do not exercise destination alpha preservation here.
	base := crdColor(198, 90, 51, 255)
	seed := func(logicalW, logicalH int, pixelScale float64) ([][]byte, func(*image.RGBA)) {
		var recs [][]byte
		deviceW, deviceH := logicalW, logicalH
		if pixelScale > 1 {
			deviceW, deviceH = int(float64(logicalW)*pixelScale), int(float64(logicalH)*pixelScale)
		}
		paintWant := func(b *image.RGBA) {
			if b.Bounds() != image.Rect(0, 0, deviceW, deviceH) {
				panic("unexpected device bounds for seeded background")
			}
			// SETPIXELV writes an opaque point independently of ROP2 and never
			// fills gaps between samples; untouched device pixels remain white.
			crdPaint(b, crdColor(255, 255, 255, 255))
			for y := 0; y < logicalH; y++ {
				for x := 0; x < logicalW; x++ {
					dx, dy := x, y
					if pixelScale > 1 {
						dx, dy = int(float64(x)*pixelScale), int(float64(y)*pixelScale)
					}
					b.SetRGBA(dx, dy, color.RGBA{R: uint8(int(base.R) + dx*7), G: uint8(int(base.G) + dy*11), B: uint8(int(base.B) + dx*3 + dy*5), A: 255})
				}
			}
		}
		for y := 0; y < logicalH; y++ {
			for x := 0; x < logicalW; x++ {
				dx, dy := x, y
				if pixelScale > 1 {
					dx, dy = int(float64(x)*pixelScale), int(float64(y)*pixelScale)
				}
				recs = append(recs, emfRec(EMR_SETPIXELV, bCat(bI32(int32(x)), bI32(int32(y)), []byte{uint8(int(base.R) + dx*7), uint8(int(base.G) + dy*11), uint8(int(base.B) + dx*3 + dy*5), 0})))
			}
		}
		return recs, paintWant
	}
	solid := crdColor(43, 173, 109, 255)
	inner := RectL{2, 2, 19, 14}
	clip := RectL{6, 4, 17, 13}
	allow := func(x, y int) bool {
		// Logical clipping uses the centre of each half-open device pixel,
		// unlike RECTANGLE pixels which count an integer boundary in their ink.
		return float64(x)+0.5 >= float64(clip.Left) && float64(x)+0.5 < float64(clip.Right) &&
			float64(y)+0.5 >= float64(clip.Top) && float64(y)+0.5 < float64(clip.Bottom)
	}
	mappedClip := func(m crdMap) func(x, y int) bool {
		// A logical clip rectangle is enclosed by the device bounding box of
		// its mapped corners. This is deliberately wider than the sheared
		// rectangle and is independent of the rendering helper that computes it.
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		for _, cx := range []float64{float64(clip.Left), float64(clip.Right)} {
			for _, cy := range []float64{float64(clip.Top), float64(clip.Bottom)} {
				dx, dy := m.point(cx, cy)
				minX, maxX = math.Min(minX, dx), math.Max(maxX, dx)
				minY, maxY = math.Min(minY, dy), math.Max(maxY, dy)
			}
		}
		return func(x, y int) bool {
			px, py := float64(x)+0.5, float64(y)+0.5
			return px >= minX && px < maxX && py >= minY && py < maxY
		}
	}
	for _, tc := range []struct {
		name                               string
		rop                                uint32
		scale                              float64
		world                              *XForm
		wx, wy, wex, wey, vx, vy, vex, vey int32
		rr                                 RectL
	}{
		{"default copy clipped solid", R2_COPYPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"reversed integer-solid via RECTANGLE", R2_COPYPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, RectL{19, 14, 3, 2}},
		{"scaled negative origin copy", R2_COPYPEN, 2, nil, 0, 0, 1, 1, 0, 0, 1, 1, RectL{2, 1, 11, 6}},
		{"zero width normalizes closed pixel span", R2_COPYPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, RectL{11, 5, 11, 11}},
		{"truncated mapping coverage", R2_COPYPEN, 1, nil, 1, 2, 4, 4, 3, 1, 8, 8, RectL{4, 4, 10, 7}},
		{"world shear bbox and scaling", R2_XORPEN, 1, &XForm{M11: 0.6, M12: 0.25, M21: -0.3, M22: 0.8, Dx: 2.5, Dy: 1.25}, 0, 0, 1, 1, 0, 0, 1, 1, RectL{0, 0, 24, 18}},
		{"black", R2_BLACK, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"white", R2_WHITE, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"not", R2_NOT, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"nop", R2_NOP, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"notcopypen", R2_NOTCOPYPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"mergepen", R2_MERGEPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"mergenotpen", R2_MERGENOTPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"mergepennot", R2_MERGEPENNOT, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"notmergepen", R2_NOTMERGEPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"maskpen", R2_MASKPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"masknotpen", R2_MASKNOTPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"maskpennot", R2_MASKPENNOT, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"notmaskpen", R2_NOTMASKPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"xorpent", R2_XORPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
		{"notxorpent", R2_NOTXORPEN, 1, nil, 0, 0, 1, 1, 0, 0, 1, 1, inner},
	} {
		t.Run("solid/"+tc.name, func(t *testing.T) {
			bg, bgWant := seed(34, 26, tc.scale)
			wire := append(bg, crdSolidBrush(41, solid.R, solid.G, solid.B), crdSelect(41), crdSelect(stockObjectFlag|uint32(8)),
				crdColorRecord(EMR_SETBKCOLOR, 37, 113, 227),
				crdWindowExt(tc.wex, tc.wey), crdViewExt(tc.vex, tc.vey), crdWindowOrg(tc.wx, tc.wy), crdViewOrg(tc.vx, tc.vy))
			if tc.world != nil {
				wire = append(wire, crdSetWorld(*tc.world))
			}
			wire = append(wire, clipRectRec(EMR_INTERSECTCLIPRECT, clip), crdROP2(tc.rop), crdRect(tc.rr))
			data := crdBounds(buildEMF(wire...), 34, 26)
			_, _, got := crdPlay(t, data, tc.scale)
			want := image.NewRGBA(got.Bounds())
			bgWant(want)
			m := crdMapFor(tc.scale, tc.world, tc.wx, tc.wy, tc.wex, tc.wey, tc.vx, tc.vy, tc.vex, tc.vey)
			rop := tc.rop
			crdRectOracle(want, m, tc.rr, solid, rop, rop == R2_COPYPEN, mappedClip(m))
			crdCheck(t, tc.name, got, want)
		})
	}

	rows := [][][3]byte{
		{{17, 227, 117}, {39, 43, 173}, {227, 13, 61}},
		{{111, 37, 209}, {63, 173, 19}, {29, 117, 211}},
	}
	for _, topDown := range []bool{false, true} {
		for _, tc := range []struct {
			name       string
			rop        uint32
			orgX, orgY int32
		}{
			{"solid copy clipped solid", R2_COPYPEN, 0, 0},
			{"offset positive", R2_COPYPEN, 1, 2},
			{"negative origin and clip hole", R2_COPYPEN, -1, -2},
			{"not", R2_NOT, 5, 3},
			{"nop", R2_NOP, 2, -7},
			{"notcopypen", R2_NOTCOPYPEN, -11, 4},
			{"mergepen", R2_MERGEPEN, 1, 1},
			{"mergenotpen", R2_MERGENOTPEN, 2, 3},
			{"mergepennot", R2_MERGEPENNOT, -3, 9},
			{"notmergepen", R2_NOTMERGEPEN, 7, -1},
			{"maskpen", R2_MASKPEN, -4, 3},
			{"masknotpen", R2_MASKNOTPEN, 2, -1},
			{"maskpennot", R2_MASKPENNOT, 1, 5},
			{"notmaskpen", R2_NOTMASKPEN, -8, -9},
			{"xorpent", R2_XORPEN, -2, 3},
			{"notxorpent", R2_NOTXORPEN, 15, -11},
		} {
			t.Run("pattern/"+topDownName(topDown)+"/"+tc.name, func(t *testing.T) {
				br := crdBrushPatternRecord(42, rows, topDown)
				bg, bgWant := seed(24, 18, 1)
				data := crdBounds(buildEMF(append(append(bg, br, crdSelect(42), crdSelect(stockObjectFlag|uint32(8)), crdBrushOrg(tc.orgX, tc.orgY)),
					clipRectRec(EMR_INTERSECTCLIPRECT, clip), crdROP2(tc.rop), crdRect(inner))...), 24, 18)
				_, _, got := crdPlay(t, data, 1)
				want := image.NewRGBA(got.Bounds())
				bgWant(want)
				for y := inner.Top; y < inner.Bottom; y++ {
					for x := inner.Left; x < inner.Right; x++ {
						if !allow(int(x), int(y)) {
							continue
						}
						u := int(x) - int(tc.orgX)
						v := int(y) - int(tc.orgY)
						u = ((u % len(rows[0])) + len(rows[0])) % len(rows[0])
						v = ((v % len(rows)) + len(rows)) % len(rows)
						r := rows[v][u]
						c := crdColor(r[0], r[1], r[2], 255)
						if tc.rop == R2_COPYPEN {
							want.SetRGBA(int(x), int(y), c)
						} else {
							want.SetRGBA(int(x), int(y), crdRop2Oracle(tc.rop, c, want.RGBAAt(int(x), int(y))))
						}
					}
				}
				crdCheck(t, tc.name, got, want)
			})
		}
	}
}

func topDownName(v bool) string {
	if v {
		return "top-down"
	}
	return "bottom-up"
}
