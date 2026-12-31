package emf

import (
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

var (
	hxFg    = color.RGBA{R: 16, G: 32, B: 128, A: 255}
	hxBk    = color.RGBA{R: 255, G: 240, B: 192, A: 255}
	hxText  = color.RGBA{R: 17, G: 34, B: 51, A: 255}
	hxWhite = color.RGBA{R: 255, G: 255, B: 255, A: 255}
)

func hxVisible(r, g, b uint8) []byte {
	return emfRec(EMR_SETBKCOLOR, []byte{r, g, b, 0})
}

func hxTextColor(r, g, b uint8) []byte {
	return emfRec(EMR_SETTEXTCOLOR, []byte{r, g, b, 0})
}

func hxBrush(id, style uint32, r, g, b uint8, hatch uint32) []byte {
	return emfRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(id), bU32(style), []byte{r, g, b, 0}, bU32(hatch)))
}

func hxOrg(x, y int32) []byte {
	return emfRec(EMR_SETBRUSHORGEX, bCat(bI32(x), bI32(y)))
}

func hxNullPen() []byte { return crdSelect(stockObjectFlag | 8) }

func hxExtPen(id, style, width uint32, r, g, b uint8) []byte {
	return extPenFields{ih: id, style: style, width: width, brushStyle: BS_SOLID, colorR: r, colorG: g, colorB: b}.bytes()
}

func hxPackRows(w int, rows [][]byte) []byte {
	stride := (w + 7) / 8
	if stride <= 0 {
		stride = 1
	}
	stride = (stride + 3) &^ 3
	out := make([]byte, 0, stride*len(rows))
	for _, r := range rows {
		row := make([]byte, stride)
		copy(row, r)
		out = append(out, row...)
	}
	return out
}

// hxMonoBrush builds EMR_CREATEMONOBRUSH with a 1-bpp BI_RGB DIB. rows are in
// display order (top row first); bottom-up DIBs store them reversed.
func hxMonoBrush(id uint32, w, h int32, rows [][]byte, topDown bool, usage uint32) []byte {
	height := h
	var order [][]byte
	if topDown {
		height = -h
		order = rows
	} else {
		for i := len(rows) - 1; i >= 0; i-- {
			order = append(order, rows[i])
		}
	}
	packed := hxPackRows(int(w), order)
	bmi := bih(w, height, 1, biRGB, 0)
	body := bCat(
		bU32(id), bU32(usage),
		bU32(32), bU32(uint32(len(bmi))),
		bU32(uint32(32+len(bmi))), bU32(uint32(len(packed))),
		bmi, packed,
	)
	return rawRec(EMR_CREATEMONOBRUSH, body)
}

func hxRun(t *testing.T, w, h int, recs ...[]byte) *image.RGBA {
	t.Helper()
	_, _, img := crdPlay(t, crdBounds(buildEMF(recs...), int32(w), int32(h)), 1)
	return img
}

// hxMonoRows is the 8x8 "X" pattern from the reference corpus.
var hxMonoRows = [][]byte{{0x81}, {0x42}, {0x24}, {0x18}, {0x18}, {0x24}, {0x42}, {0x81}}

func hxMonoAt(rows [][]byte, dx, dy int) bool {
	dx = modPositive(dx, 8)
	dy = modPositive(dy, 8)
	return rows[dy][0]&(0x80>>uint(dx)) != 0
}

func hxMonoColor(rows [][]byte, bk, text color.RGBA, orgX, orgY, x, y int) color.RGBA {
	if hxMonoAt(rows, x-orgX, y-orgY) {
		return bk
	}
	return text
}

func hxCheckPixels(t *testing.T, label string, img *image.RGBA, want func(x, y int) color.RGBA) {
	t.Helper()
	bad := 0
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			if g, w := img.RGBAAt(x, y), want(x, y); g != w {
				if bad < 8 {
					t.Errorf("%s (%d,%d) = %v, want %v", label, x, y, g, w)
				}
				bad++
			}
		}
	}
	if bad != 0 {
		t.Fatalf("%s: %d pixel mismatches", label, bad)
	}
}

func TestDefaultDCBackgroundAndTextColors(t *testing.T) {
	dc := newDeviceContext()
	if dc.bkColor != (ColorRef{Red: 0xFF, Green: 0xFF, Blue: 0xFF}) {
		t.Fatalf("default bkColor = %+v, want white", dc.bkColor)
	}
	if dc.textColor != (ColorRef{}) {
		t.Fatalf("default textColor = %+v, want black", dc.textColor)
	}
	if got := dc.resolveColor(dc.bkColor); got != hxWhite {
		t.Fatalf("resolved bkColor = %v", got)
	}
	if got := dc.resolveColor(dc.textColor); got != (color.RGBA{A: 255}) {
		t.Fatalf("resolved textColor = %v", got)
	}
	if c := dc.dcBrushColors(); c.mode != BK_OPAQUE {
		t.Fatalf("default brush mode = %d, want BK_OPAQUE", c.mode)
	}
}

func TestHatchMasksAndOrigins(t *testing.T) {
	type pt struct{ x, y int }
	cases := []struct {
		style uint32
		fg    []pt
		bg    []pt
	}{
		{HS_HORIZONTAL, []pt{{0, 6}, {5, 6}, {7, 14}}, []pt{{0, 0}, {0, 3}, {0, 5}, {3, 7}}},
		{HS_VERTICAL, []pt{{1, 0}, {9, 7}, {17, 5}}, []pt{{0, 0}, {3, 4}, {5, 4}, {7, 7}}},
		{HS_FDIAGONAL, []pt{{0, 0}, {3, 3}, {7, 7}, {9, 1}}, []pt{{1, 0}, {0, 1}, {4, 3}, {7, 0}}},
		{HS_BDIAGONAL, []pt{{0, 7}, {7, 0}, {3, 4}, {1, 6}}, []pt{{0, 0}, {4, 4}, {7, 7}, {2, 4}}},
		{HS_CROSS, []pt{{1, 0}, {0, 6}, {9, 3}, {12, 14}}, []pt{{0, 0}, {3, 2}, {5, 4}, {7, 7}}},
		{HS_DIAGCROSS, []pt{{0, 0}, {4, 4}, {0, 7}, {7, 0}, {1, 1}, {2, 5}}, []pt{{1, 0}, {0, 1}, {2, 0}, {6, 3}}},
	}
	orgs := []PointL{{0, 0}, {3, 1}, {-5, 11}}
	def := brushColors{fg: hxFg, bk: hxBk, mode: BK_OPAQUE}
	for _, tc := range cases {
		b := &brushObj{brush: LogBrush{Style: BS_HATCHED, Color: ffRef(hxFg), Hatch: tc.style}}
		for _, org := range orgs {
			for _, p := range tc.fg {
				s := sampleBrushAt(b, org, p.x+int(org.X), p.y+int(org.Y), def)
				if s.skip || s.rgba != hxFg {
					t.Fatalf("style %d org %v (%d,%d): %+v, want fg", tc.style, org, p.x, p.y, s)
				}
				// The 8x8 cell repeats in both directions.
				s = sampleBrushAt(b, org, p.x+int(org.X)+8, p.y+int(org.Y)-16, def)
				if s.skip || s.rgba != hxFg {
					t.Fatalf("style %d org %v (%d,%d) tile: %+v, want fg", tc.style, org, p.x, p.y, s)
				}
			}
			for _, p := range tc.bg {
				s := sampleBrushAt(b, org, p.x+int(org.X), p.y+int(org.Y), def)
				if s.skip || s.rgba != hxBk {
					t.Fatalf("style %d org %v (%d,%d): %+v, want bk", tc.style, org, p.x, p.y, s)
				}
			}
		}
	}
	// Negative device offsets reduce modulo 8: (-1,-2) is (7,6), which is a
	// horizontal cross bar (dy==6) of HS_CROSS.
	b := &brushObj{brush: LogBrush{Style: BS_HATCHED, Color: ffRef(hxFg), Hatch: HS_CROSS}}
	s := sampleBrushAt(b, PointL{0, 0}, -1, -2, def)
	if s.rgba != hxFg || !hatchMask(HS_CROSS, 7, 6) {
		t.Fatalf("negative offset sample = %+v", s)
	}
	// (-1,-3) is (7,5): neither a vertical bar nor a horizontal bar.
	if s := sampleBrushAt(b, PointL{0, 0}, -1, -3, def); s.rgba != hxBk {
		t.Fatalf("negative offset background sample = %+v", s)
	}
}

func TestHatchTransparentAndOtherStyles(t *testing.T) {
	def := brushColors{fg: hxFg, bk: hxBk, mode: BK_TRANSPARENT}
	for style := uint32(HS_HORIZONTAL); style <= HS_DIAGCROSS; style++ {
		b := &brushObj{brush: LogBrush{Style: BS_HATCHED, Color: ffRef(hxFg), Hatch: style}}
		if !patternBrush(b) {
			t.Fatalf("style %d not detected as pattern brush", style)
		}
	}
	b := &brushObj{brush: LogBrush{Style: BS_HATCHED, Color: ffRef(hxFg), Hatch: HS_CROSS}}
	if s := sampleBrushAt(b, PointL{}, 1, 0, def); s.skip || s.rgba != hxFg {
		t.Fatalf("transparent hatch foreground = %+v, want fg", s)
	}
	if s := sampleBrushAt(b, PointL{}, 0, 0, def); !s.skip {
		t.Fatalf("transparent hatch background = %+v, want skip", s)
	}
	// Styles outside the six documented 8x8 hatches (and unknown values) are
	// painted as a solid foreground colour, even in transparent mode.
	for _, style := range []uint32{6, 7, 8, 9, 10, 11, 99} {
		o := &brushObj{brush: LogBrush{Style: BS_HATCHED, Color: ffRef(hxFg), Hatch: style}}
		if patternBrush(o) {
			t.Fatalf("hatch %d treated as pattern brush", style)
		}
		if s := sampleBrushAt(o, PointL{}, 0, 0, def); s.skip || s.rgba != hxFg {
			t.Fatalf("hatch %d sample = %+v, want solid fg", style, s)
		}
	}
	n := &brushObj{brush: LogBrush{Style: BS_NULL, Color: ffRef(hxFg)}}
	if s := sampleBrushAt(n, PointL{}, 0, 0, def); !s.skip {
		t.Fatalf("BS_NULL sample = %+v, want skip", s)
	}
}

func TestPaintBrushPixelROP(t *testing.T) {
	dst := color.RGBA{R: 200, G: 100, B: 50, A: 128}
	if got := paintBrushPixel(brushSample{skip: true, rgba: hxFg}, R2_COPYPEN, dst); got != dst {
		t.Fatalf("skip = %v, want %v", got, dst)
	}
	if got := paintBrushPixel(brushSample{rgba: hxFg}, R2_COPYPEN, dst); got != hxFg {
		t.Fatalf("COPY = %v, want %v", got, hxFg)
	}
	if got, want := paintBrushPixel(brushSample{rgba: hxFg}, R2_XORPEN, dst), applyROP2(R2_XORPEN, hxFg, dst); got != want {
		t.Fatalf("XOR = %v, want %v", got, want)
	}
}

func TestDecodeMonoPattern(t *testing.T) {
	lim := Limits{}.normalized()
	packed := hxPackRows(8, [][]byte{hxMonoRows[7], hxMonoRows[6], hxMonoRows[5], hxMonoRows[4], hxMonoRows[3], hxMonoRows[2], hxMonoRows[1], hxMonoRows[0]})
	m := decodeMonoPattern(bih(8, 8, 1, biRGB, 0), packed, lim)
	if m == nil || m.topDown || m.width != 8 || m.height != 8 || m.stride != 4 {
		t.Fatalf("decoded = %+v", m)
	}
	for _, c := range []struct {
		x, y int
		want bool
	}{
		{0, 0, true}, {7, 0, true}, {1, 0, false},
		{1, 1, true}, {6, 1, true}, {0, 1, false},
		{3, 3, true}, {4, 4, true}, {0, 3, false}, {7, 4, false},
		{0, -8, true}, {0, 8, true}, {1, 8, false}, {2, 0, false},
	} {
		if got := m.at(c.x, c.y); got != c.want {
			t.Fatalf("at(%d,%d) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
	packed[len(packed)-1] = 0
	if !m.at(0, 0) {
		t.Fatal("pattern aliases the record buffer")
	}

	// A top-down DIB stores display row 0 first; the same bytes read as
	// bottom-up would put these marks on the opposite rows.
	top := hxPackRows(8, [][]byte{{0x80}, {0}, {0}, {0}, {0}, {0}, {0}, {0x01}})
	mt := decodeMonoPattern(bih(8, -8, 1, biRGB, 0), top, lim)
	if mt == nil || !mt.topDown {
		t.Fatalf("top-down decode = %+v", mt)
	}
	if !mt.at(0, 0) || !mt.at(7, 7) || mt.at(0, 7) || mt.at(7, 0) || mt.at(1, 0) {
		t.Fatalf("top-down rows not in display order")
	}
	mb := decodeMonoPattern(bih(8, 8, 1, biRGB, 0), top, lim)
	if mb == nil || mb.topDown || !mb.at(0, 7) || !mb.at(7, 0) || mb.at(0, 0) {
		t.Fatalf("bottom-up rows not in display order")
	}

	odd := []byte{0, 0x80, 0, 0, 0x80, 0, 0, 0}
	m3 := decodeMonoPattern(bih(9, 2, 1, biRGB, 0), odd, lim)
	if m3 == nil || m3.stride != 4 {
		t.Fatalf("odd width decode = %+v", m3)
	}
	if !m3.at(8, 1) || !m3.at(0, 0) || m3.at(0, 1) || m3.at(8, 0) {
		t.Fatalf("odd width rows misplaced: (8,1)=%v (0,0)=%v (0,1)=%v (8,0)=%v", m3.at(8, 1), m3.at(0, 0), m3.at(0, 1), m3.at(8, 0))
	}
}

func TestDecodeMonoPatternRejects(t *testing.T) {
	lim := Limits{}.normalized()
	good := bih(8, 8, 1, biRGB, 0)
	bits := make([]byte, 32)
	if decodeMonoPattern(nil, bits, lim) != nil || decodeMonoPattern(good[:39], bits, lim) != nil {
		t.Fatal("short header accepted")
	}
	small := append([]byte(nil), good...)
	binary.LittleEndian.PutUint32(small[0:], 16)
	huge := append([]byte(nil), good...)
	binary.LittleEndian.PutUint32(huge[0:], 108)
	if decodeMonoPattern(small, bits, lim) != nil || decodeMonoPattern(huge, bits, lim) != nil {
		t.Fatal("bad biSize accepted")
	}
	if decodeMonoPattern(bih(8, 8, 24, biRGB, 0), bits, lim) != nil ||
		decodeMonoPattern(bih(8, 8, 1, biRLE8, 0), bits, lim) != nil ||
		decodeMonoPattern(bih(8, 8, 0, biRGB, 0), bits, lim) != nil {
		t.Fatal("non 1-bpp BI_RGB accepted")
	}
	if decodeMonoPattern(bih(8, 0, 1, biRGB, 0), bits, lim) != nil ||
		decodeMonoPattern(bih(0, 8, 1, biRGB, 0), bits, lim) != nil ||
		decodeMonoPattern(bih(-8, -8, 1, biRGB, 0), bits, lim) != nil {
		t.Fatal("empty dimensions accepted")
	}
	planes := bih(8, 8, 1, biRGB, 0)
	binary.LittleEndian.PutUint16(planes[12:], 2)
	if decodeMonoPattern(planes, bits, lim) != nil {
		t.Fatal("planes=2 accepted")
	}
	if decodeMonoPattern(good, bits[:31], lim) != nil {
		t.Fatal("truncated bits accepted")
	}
	if decodeMonoPattern(good, bits, Limits{MaxImagePixels: 64, MaxImageBytes: 16}) != nil {
		t.Fatal("MaxImageBytes not enforced")
	}
	if decodeMonoPattern(good, bits, Limits{MaxImagePixels: 63, MaxImageBytes: 64}) != nil {
		t.Fatal("MaxImagePixels not enforced")
	}
	bigBits := make([]byte, 32*5000)
	if decodeMonoPattern(bih(5000, 5000, 1, biRGB, 0), bigBits, lim) != nil {
		t.Fatal("oversized bitmap accepted under default limits")
	}
}

func TestPlayCreateMonoBrushRecord(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	if err := e.playRecord(EMR_CREATEMONOBRUSH, hxMonoBrush(5, 8, 8, hxMonoRows, false, 2)); err != nil {
		t.Fatalf("create: %v", err)
	}
	b, ok := e.dc.objects[5].(*brushObj)
	if !ok || b.mono == nil || b.pattern != nil || b.brush.Style != BS_PATTERN {
		t.Fatalf("object = %#v", e.dc.objects[5])
	}
	if !b.mono.at(0, 0) || !b.mono.at(7, 0) || b.mono.at(1, 0) || !b.mono.at(1, 1) {
		t.Fatal("mono pattern bits misplaced")
	}
	empty := make([]byte, 32)
	binary.LittleEndian.PutUint32(empty[8:], 6)
	if err := e.playRecord(EMR_CREATEMONOBRUSH, empty); err != nil {
		t.Fatalf("header-only create: %v", err)
	}
	if b6, ok := e.dc.objects[6].(*brushObj); !ok || b6.mono != nil {
		t.Fatalf("header-only record object = %#v", e.dc.objects[6])
	}
	if err := e.playRecord(EMR_CREATEMONOBRUSH, hxMonoBrush(8, 8, 8, hxMonoRows, false, 2)[:48]); err != nil {
		t.Fatalf("truncated create: %v", err)
	}
	if b8, ok := e.dc.objects[8].(*brushObj); !ok || b8.mono != nil {
		t.Fatalf("truncated record object = %#v", e.dc.objects[8])
	}
	if err := e.playCreateMonoBrush(hxMonoBrush(7, 8, 8, hxMonoRows, false, 2), 2); err != ErrResourceLimit {
		t.Fatalf("limit err = %v, want ErrResourceLimit", err)
	}
	if _, exists := e.dc.objects[7]; exists {
		t.Fatal("rejected object 7 was created")
	}
	if !e.dc.deleteObject(6) || !e.dc.deleteObject(8) {
		t.Fatal("delete fallback objects failed")
	}
	if err := e.playCreateMonoBrush(hxMonoBrush(5, 8, 8, hxMonoRows, false, 2), 2); err != nil {
		t.Fatalf("replace existing: %v", err)
	}
}

func TestRasterHatchRectangleOpaqueTransparentAndROP(t *testing.T) {
	const w, h = 24, 17
	fg, bk := hxFg, hxBk
	hatch := func(style uint32, x, y int) bool { return hatchMask(style, modPositive(x, 8), modPositive(y, 8)) }

	t.Run("opaque rectangle", func(t *testing.T) {
		img := hxRun(t, w, h,
			hxVisible(bk.R, bk.G, bk.B),
			hxBrush(1, BS_HATCHED, fg.R, fg.G, fg.B, HS_CROSS),
			crdSelect(1), hxNullPen(),
			crdRect(RectL{Left: 0, Top: 0, Right: w, Bottom: h}),
		)
		hxCheckPixels(t, "opaque", img, func(x, y int) color.RGBA {
			if hatch(HS_CROSS, x, y) {
				return fg
			}
			return bk
		})
	})

	t.Run("patblt region", func(t *testing.T) {
		img := hxRun(t, w, h,
			hxVisible(bk.R, bk.G, bk.B),
			hxBrush(1, BS_HATCHED, fg.R, fg.G, fg.B, HS_DIAGCROSS),
			crdSelect(1),
			crdBitBlt(2, 1, 11, 9, ropPATCOPY),
		)
		hxCheckPixels(t, "patblt", img, func(x, y int) color.RGBA {
			if x < 2 || x >= 13 || y < 1 || y > 9 {
				return hxWhite
			}
			if hatch(HS_DIAGCROSS, x, y) {
				return fg
			}
			return bk
		})
	})

	t.Run("transparent with origin", func(t *testing.T) {
		img := hxRun(t, w, h,
			hxVisible(255, 240, 192),
			crdBkMode(BK_TRANSPARENT),
			hxOrg(3, 1),
			hxBrush(1, BS_HATCHED, fg.R, fg.G, fg.B, HS_CROSS),
			crdSelect(1), hxNullPen(),
			crdRect(RectL{Left: 0, Top: 0, Right: w, Bottom: h}),
		)
		hxCheckPixels(t, "transparent", img, func(x, y int) color.RGBA {
			if hatchMask(HS_CROSS, modPositive(x-3, 8), modPositive(y-1, 8)) {
				return fg
			}
			return hxWhite
		})
	})

	t.Run("xor rop2", func(t *testing.T) {
		r := RectL{Left: 2, Top: 2, Right: 12, Bottom: 8}
		img := hxRun(t, w, h,
			hxVisible(bk.R, bk.G, bk.B),
			crdROP2(R2_XORPEN),
			hxBrush(1, BS_HATCHED, fg.R, fg.G, fg.B, HS_VERTICAL),
			crdSelect(1), hxNullPen(),
			crdRect(r),
		)
		hxCheckPixels(t, "xor", img, func(x, y int) color.RGBA {
			if x < int(r.Left) || x >= int(r.Right) || y < int(r.Top) || y >= int(r.Bottom) {
				return hxWhite
			}
			want := bk
			if hatch(HS_VERTICAL, x, y) {
				want = fg
			}
			return applyROP2(R2_XORPEN, want, hxWhite)
		})
	})

	t.Run("clipped transparent", func(t *testing.T) {
		img := hxRun(t, w, h,
			hxVisible(bk.R, bk.G, bk.B),
			hxBrush(1, BS_HATCHED, fg.R, fg.G, fg.B, HS_HORIZONTAL),
			crdSelect(1), hxNullPen(),
			crdBkMode(BK_TRANSPARENT),
			emfRec(EMR_INTERSECTCLIPRECT, rectBody(RectL{Left: 4, Top: 0, Right: 10, Bottom: 8})),
			crdRect(RectL{Left: 0, Top: 0, Right: w, Bottom: h}),
		)
		hxCheckPixels(t, "clipped", img, func(x, y int) color.RGBA {
			if x >= 4 && x < 10 && y < 8 && y%8 == 6 {
				return fg
			}
			return hxWhite
		})
	})
}

func TestRasterMonoBrushRectangleAndPolygon(t *testing.T) {
	const w, h = 24, 20
	bk, text := hxBk, hxText

	t.Run("opaque rectangle with origin", func(t *testing.T) {
		img := hxRun(t, w, h,
			hxVisible(bk.R, bk.G, bk.B),
			hxTextColor(text.R, text.G, text.B),
			hxOrg(2, 5),
			hxMonoBrush(1, 8, 8, hxMonoRows, false, 2),
			crdSelect(1), hxNullPen(),
			crdRect(RectL{Left: 0, Top: 0, Right: w, Bottom: h}),
		)
		hxCheckPixels(t, "mono opaque", img, func(x, y int) color.RGBA {
			return hxMonoColor(hxMonoRows, bk, text, 2, 5, x, y)
		})
	})

	t.Run("polygon interior ignores outside", func(t *testing.T) {
		img := hxRun(t, w, h,
			hxVisible(bk.R, bk.G, bk.B),
			hxTextColor(text.R, text.G, text.B),
			hxMonoBrush(1, 8, 8, hxMonoRows, false, 2),
			crdSelect(1), hxNullPen(),
			polyRec(EMR_POLYGON, PointL{2, 2}, PointL{18, 2}, PointL{18, 14}, PointL{2, 14}),
		)
		hxCheckPixels(t, "mono polygon", img, func(x, y int) color.RGBA {
			if x < 2 || x >= 18 || y < 2 || y >= 14 {
				return hxWhite
			}
			return hxMonoColor(hxMonoRows, bk, text, 0, 0, x, y)
		})
	})

	t.Run("transparent leaves clear pixels", func(t *testing.T) {
		img := hxRun(t, w, h,
			hxVisible(bk.R, bk.G, bk.B),
			hxTextColor(text.R, text.G, text.B),
			crdBkMode(BK_TRANSPARENT),
			hxMonoBrush(1, 8, 8, hxMonoRows, false, 2),
			crdSelect(1), hxNullPen(),
			crdRect(RectL{Left: 0, Top: 0, Right: w, Bottom: h}),
		)
		hxCheckPixels(t, "mono transparent", img, func(x, y int) color.RGBA {
			if hxMonoAt(hxMonoRows, x, y) {
				return bk
			}
			return hxWhite
		})
	})

	t.Run("top-down monochrome pattern", func(t *testing.T) {
		img := hxRun(t, w, h,
			hxVisible(bk.R, bk.G, bk.B),
			hxTextColor(text.R, text.G, text.B),
			hxMonoBrush(1, 8, -8, hxMonoRows, true, 0),
			crdSelect(1),
			crdBitBlt(0, 0, w, h, ropPATCOPY),
		)
		hxCheckPixels(t, "mono top-down", img, func(x, y int) color.RGBA {
			return hxMonoColor(hxMonoRows, bk, text, 0, 0, x, y)
		})
	})
}

func TestRasterHatchPolygonPathEllipseAndFloodFill(t *testing.T) {
	const w, h = 24, 20
	fg, bk := color.RGBA{R: 16, G: 128, B: 16, A: 255}, color.RGBA{R: 255, G: 240, B: 160, A: 255}
	hatchPx := func(x, y int) color.RGBA {
		if hatchMask(HS_FDIAGONAL, modPositive(x, 8), modPositive(y, 8)) {
			return fg
		}
		return bk
	}
	setup := func() [][]byte {
		return [][]byte{
			hxVisible(bk.R, bk.G, bk.B),
			hxBrush(1, BS_HATCHED, fg.R, fg.G, fg.B, HS_FDIAGONAL),
			crdSelect(1), hxNullPen(),
		}
	}
	run := func(extra ...[]byte) *image.RGBA {
		return hxRun(t, w, h, append(setup(), extra...)...)
	}

	t.Run("polygon", func(t *testing.T) {
		img := run(polyRec(EMR_POLYGON, PointL{2, 2}, PointL{14, 2}, PointL{14, 12}, PointL{2, 12}))
		hxCheckPixels(t, "polygon", img, func(x, y int) color.RGBA {
			if x < 2 || x >= 14 || y < 2 || y >= 12 {
				return hxWhite
			}
			return hatchPx(x, y)
		})
	})

	t.Run("fillpath", func(t *testing.T) {
		img := hxRun(t, w, h, append(setup(),
			rawRec(EMR_BEGINPATH, nil),
			crdMoveTo(PointL{3, 1}),
			crdLineTo(PointL{17, 1}),
			crdLineTo(PointL{17, 11}),
			crdLineTo(PointL{3, 11}),
			rawRec(EMR_CLOSEFIGURE, nil),
			rawRec(EMR_ENDPATH, nil),
			emfRec(EMR_FILLPATH, make([]byte, 16)),
		)...)
		hxCheckPixels(t, "fillpath", img, func(x, y int) color.RGBA {
			if x < 3 || x >= 17 || y < 1 || y >= 11 {
				return hxWhite
			}
			return hatchPx(x, y)
		})
	})

	t.Run("ellipse", func(t *testing.T) {
		img := run(emfRec(EMR_ELLIPSE, rectBody(RectL{Left: 0, Top: 0, Right: 20, Bottom: 16})))
		for _, p := range [][2]int{{0, 0}, {19, 15}, {0, 15}, {19, 0}} {
			if img.RGBAAt(p[0], p[1]) != hxWhite {
				t.Fatalf("ellipse corner (%d,%d) = %v, want white", p[0], p[1], img.RGBAAt(p[0], p[1]))
			}
		}
		for _, p := range [][2]int{{10, 8}, {9, 7}, {10, 4}, {3, 8}} {
			if got, want := img.RGBAAt(p[0], p[1]), hatchPx(p[0], p[1]); got != want {
				t.Fatalf("ellipse interior (%d,%d) = %v, want %v", p[0], p[1], got, want)
			}
		}
		hatchNN := 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				got := img.RGBAAt(x, y)
				if got == hxWhite {
					continue
				}
				if want := hatchPx(x, y); got != want {
					t.Fatalf("ellipse pixel (%d,%d) = %v, want %v", x, y, got, want)
				}
				hatchNN++
			}
		}
		if hatchNN < 150 {
			t.Fatalf("ellipse covered only %d hatch pixels", hatchNN)
		}
	})

	t.Run("flood fill hatch transparent", func(t *testing.T) {
		red := ffRed
		rows := make([]string, 8)
		for i := range rows {
			rows[i] = "RRRRRRRR"
		}
		dev, e := ffNew(t, ffGrid(t, rows...))
		e.dc.bkMode = BK_TRANSPARENT
		e.dc.brush = &brushObj{brush: LogBrush{Style: BS_HATCHED, Color: ffRef(fg), Hatch: HS_FDIAGONAL}}
		e.dc.brushOrg = PointL{X: 1, Y: 2}
		e.dc.rop2 = R2_COPYPEN
		dev.floodFill(PointL{0, 0}, ffRef(ffBlue), FLOODFILLBORDER)
		img := dev.Image().(*image.RGBA)
		hxCheckPixels(t, "flood hatch", img, func(x, y int) color.RGBA {
			if hatchMask(HS_FDIAGONAL, modPositive(x-1, 8), modPositive(y-2, 8)) {
				return fg
			}
			return red
		})
	})

	t.Run("flood fill monochrome", func(t *testing.T) {
		red := ffRed
		rows := make([]string, 10)
		for i := range rows {
			rows[i] = "RRRRRRRR"
		}
		dev, e := ffNew(t, ffGrid(t, rows...))
		lim := Limits{}.normalized()
		packed := hxPackRows(8, [][]byte{hxMonoRows[7], hxMonoRows[6], hxMonoRows[5], hxMonoRows[4], hxMonoRows[3], hxMonoRows[2], hxMonoRows[1], hxMonoRows[0]})
		mono := decodeMonoPattern(bih(8, 8, 1, biRGB, 0), packed, lim)
		if mono == nil {
			t.Fatal("mono pattern not decoded")
		}
		e.dc.bkMode = BK_OPAQUE
		e.dc.bkColor = ColorRef{Red: bk.R, Green: bk.G, Blue: bk.B}
		e.dc.textColor = ColorRef{Red: hxText.R, Green: hxText.G, Blue: hxText.B}
		e.dc.brush = &brushObj{brush: LogBrush{Style: BS_PATTERN}, mono: mono}
		e.dc.brushOrg = PointL{X: 3, Y: 1}
		e.dc.rop2 = R2_COPYPEN
		dev.floodFill(PointL{0, 0}, ffRef(ffBlue), FLOODFILLBORDER)
		img := dev.Image().(*image.RGBA)
		hxCheckPixels(t, "flood mono", img, func(x, y int) color.RGBA {
			if img.RGBAAt(x, y) == red {
				return red
			}
			return hxMonoColor(hxMonoRows, bk, hxText, 3, 1, x, y)
		})
	})
}

func TestRasterHatchInsideFramePen(t *testing.T) {
	const w, h = 24, 24
	fg, bk := color.RGBA{R: 16, G: 128, B: 16, A: 255}, color.RGBA{R: 255, G: 240, B: 160, A: 255}
	penColor := color.RGBA{A: 255}
	img := hxRun(t, w, h,
		hxVisible(bk.R, bk.G, bk.B),
		hxBrush(1, BS_HATCHED, fg.R, fg.G, fg.B, HS_HORIZONTAL),
		hxExtPen(10, PS_GEOMETRIC|PS_INSIDEFRAME|PS_SOLID|PS_ENDCAP_FLAT|PS_JOIN_MITER, 4, 0, 0, 0),
		crdSelect(1), crdSelect(10),
		emfRec(EMR_ELLIPSE, rectBody(RectL{Left: 4, Top: 4, Right: 20, Bottom: 20})),
	)
	penNN, hatchNN := 0, 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			got := img.RGBAAt(x, y)
			if got == hxWhite {
				continue
			}
			if got == penColor {
				penNN++
				continue
			}
			want := bk
			if hatchMask(HS_HORIZONTAL, x%8, y%8) {
				want = fg
			}
			if got != want {
				t.Fatalf("pixel (%d,%d) = %v, want pen %v or hatch %v", x, y, got, penColor, want)
			}
			hatchNN++
		}
	}
	if penNN == 0 || hatchNN == 0 {
		t.Fatalf("pen pixels=%d hatch pixels=%d, want both painted", penNN, hatchNN)
	}
}

func TestRegionExplicitBrushesHatchMonoAndOrigin(t *testing.T) {
	fg := color.RGBA{R: 16, G: 48, B: 144, A: 255}
	bk := color.RGBA{R: 255, G: 240, B: 192, A: 255}
	play := func(t *testing.T, e *EMF, recs ...[]byte) {
		t.Helper()
		for _, rec := range recs {
			if err := e.playRecord(binary.LittleEndian.Uint32(rec), rec); err != nil {
				t.Fatalf("play %s: %v", RecordName(binary.LittleEndian.Uint32(rec)), err)
			}
		}
	}

	t.Run("fillrgn explicit hatch and origin", func(t *testing.T) {
		const w, h = 20, 14
		rs := []RectL{{1, 1, 9, 6}, {10, 4, 18, 12}}
		for _, org := range []PointL{{0, 0}, {3, 1}, {-2, -9}} {
			_, e, img := regionHarness(t, w, h, 1)
			regionOracleCanvas(img)
			want := crdSnapshot(img)
			play(t, e,
				hxVisible(bk.R, bk.G, bk.B),
				hxOrg(org.X, org.Y),
				hxBrush(2, BS_HATCHED, fg.R, fg.G, fg.B, HS_CROSS),
			)
			before := e.dc.clone()
			play(t, e, regionRecordAuto(EMR_FILLRGN, 2, 0, 0, encodeTestRegion(rs)))
			if !regionDCEqual(before, e.dc.clone()) {
				t.Fatalf("org %v: DC state mutated", org)
			}
			regionOracleApply(want, rs, regionOracleStyle{
				sx: 1, sy: 1, ink: true, rop: R2_COPYPEN,
				brush: func(x, y int) color.RGBA {
					if hatchMask(HS_CROSS, modPositive(x-int(org.X), 8), modPositive(y-int(org.Y), 8)) {
						return fg
					}
					return bk
				},
			})
			crdCheck(t, "fillrgn hatch", img, want)
		}
	})

	t.Run("paintrgn transparent hatch", func(t *testing.T) {
		const w, h = 16, 10
		fg := color.RGBA{R: 16, G: 128, B: 16, A: 255}
		rs := []RectL{{0, 0, 16, 10}}
		_, e, img := regionHarness(t, w, h, 1)
		regionOracleCanvas(img)
		want := crdSnapshot(img)
		play(t, e,
			crdBkMode(BK_TRANSPARENT),
			hxVisible(255, 240, 160),
			hxOrg(2, 0),
			hxBrush(2, BS_HATCHED, fg.R, fg.G, fg.B, HS_HORIZONTAL),
			crdSelect(2),
		)
		before := e.dc.clone()
		play(t, e, regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(rs)))
		if !regionDCEqual(before, e.dc.clone()) {
			t.Fatal("DC state mutated")
		}
		regionOracleApply(want, rs, regionOracleStyle{
			sx: 1, sy: 1, ink: true, rop: R2_COPYPEN,
			brush: regionSolidBrush(fg),
			skip: func(x, y int) bool {
				return !hatchMask(HS_HORIZONTAL, modPositive(x-2, 8), modPositive(y, 8))
			},
		})
		crdCheck(t, "paintrgn transparent hatch", img, want)
	})

	t.Run("paintrgn monochrome", func(t *testing.T) {
		const w, h = 16, 12
		rs := []RectL{{2, 1, 12, 9}}
		_, e, img := regionHarness(t, w, h, 1)
		regionOracleCanvas(img)
		want := crdSnapshot(img)
		play(t, e,
			hxVisible(bk.R, bk.G, bk.B),
			hxTextColor(hxText.R, hxText.G, hxText.B),
			hxOrg(1, 3),
			hxMonoBrush(1, 8, 8, hxMonoRows, false, 2),
			crdSelect(1),
		)
		before := e.dc.clone()
		play(t, e, regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(rs)))
		if !regionDCEqual(before, e.dc.clone()) {
			t.Fatal("DC state mutated")
		}
		regionOracleApply(want, rs, regionOracleStyle{
			sx: 1, sy: 1, ink: true, rop: R2_COPYPEN,
			brush: func(x, y int) color.RGBA {
				return hxMonoColor(hxMonoRows, bk, hxText, 1, 3, x, y)
			},
		})
		crdCheck(t, "paintrgn mono", img, want)
	})

	t.Run("framergn explicit hatch xor", func(t *testing.T) {
		const w, h = 18, 12
		rs := []RectL{{2, 2, 14, 10}}
		_, e, img := regionHarness(t, w, h, 1)
		regionOracleCanvas(img)
		want := crdSnapshot(img)
		play(t, e,
			hxVisible(bk.R, bk.G, bk.B),
			crdROP2(R2_XORPEN),
			hxBrush(3, BS_HATCHED, fg.R, fg.G, fg.B, HS_DIAGCROSS),
		)
		before := e.dc.clone()
		play(t, e, regionRecordAuto(EMR_FRAMERGN, 3, 1, 1, encodeTestRegion(rs)))
		if !regionDCEqual(before, e.dc.clone()) {
			t.Fatal("DC state mutated")
		}
		regionOracleApply(want, rs, regionOracleStyle{
			sx: 1, sy: 1, ink: true, rop: R2_XORPEN, frame: true, cx: 1, cy: 1,
			brush: func(x, y int) color.RGBA {
				if hatchMask(HS_DIAGCROSS, modPositive(x, 8), modPositive(y, 8)) {
					return fg
				}
				return bk
			},
		})
		crdCheck(t, "framergn hatch xor", img, want)
	})
}
