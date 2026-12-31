package emf

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"math"
	"reflect"
	"testing"
)

func regionFields(typ uint32, bounds RectL, declared uint32, ih uint32, width, height int32, data []byte) []byte {
	body := bCat(bI32(bounds.Left), bI32(bounds.Top), bI32(bounds.Right), bI32(bounds.Bottom), bU32(declared))
	switch typ {
	case EMR_FILLRGN:
		body = bCat(body, bU32(ih))
	case EMR_FRAMERGN:
		body = bCat(body, bU32(ih), bI32(width), bI32(height))
	}
	return clipRecordExact(typ, bCat(body, data))
}

func regionRecord(typ uint32, bounds RectL, ih uint32, width, height int32, data []byte) []byte {
	return regionFields(typ, bounds, uint32(len(data)), ih, width, height, data)
}

func regionWireTightBounds(data []byte) RectL {
	if len(data) < 32 {
		panic("regionWireTightBounds requires a RegionDataHeader")
	}
	u := func(off int) int32 { return int32(binary.LittleEndian.Uint32(data[off : off+4])) }
	return RectL{u(16), u(20), u(24), u(28)}
}

// regionRecordAuto supplies the wire RegionDataHeader enclosure. Bounds
// policy/priority cases spell out Bounds explicitly instead of using this.
func regionRecordAuto(typ uint32, ih uint32, width, height int32, data []byte) []byte {
	return regionRecord(typ, regionWireTightBounds(data), ih, width, height, data)
}

func regionResized(rec []byte, n int) []byte {
	out := rawClipRec(binary.LittleEndian.Uint32(rec[0:4]), uint32(n), append([]byte(nil), rec[8:n]...))
	return out
}

// regionHarness binds the device to the EMF just like Play does. Tests that
// call playRecord directly still need this wiring to reach Raster drawing.
func regionHarness(t *testing.T, w, h int32, scale float64) (*RasterDevice, *EMF, *image.RGBA) {
	t.Helper()
	dev, e, img := crdHarness(t, w, h, scale)
	e.dev = dev
	return dev, e, img
}

// regionDCEqual compares complete DC state. Float fields (world transform)
// may legitimately be NaN for rejected mappings, and NaN != NaN for DeepEqual.
func regionDCEqual(a, b deviceContext) bool {
	canonicalNaN := func(dc *deviceContext) {
		for _, v := range []*float32{&dc.world.M11, &dc.world.M12, &dc.world.M21, &dc.world.M22, &dc.world.Dx, &dc.world.Dy} {
			if math.IsNaN(float64(*v)) {
				*v = 0
			}
		}
		if math.IsNaN(dc.miterLimit) {
			dc.miterLimit = 0
		}
		if math.IsNaN(dc.pixelScale) {
			dc.pixelScale = 0
		}
	}
	canonicalNaN(&a)
	canonicalNaN(&b)
	return reflect.DeepEqual(&a, &b)
}

func regionCreateBrushWire(id, style uint32, r, g, b uint8) []byte {
	return emfRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(id), bU32(style), []byte{r, g, b, 0}, bU32(0)))
}

func regionNeedParseError(t *testing.T, err, kind error, off int64, idx int, typ uint32) {
	t.Helper()
	var pe *ParseError
	if !errors.As(err, &pe) || !errors.Is(err, kind) || pe.Offset != off || pe.RecordIndex != idx || pe.RecordType != typ || pe.Msg == "" {
		t.Fatalf("err=%#v, want ParseError kind=%v offset=%d index=%d type=%d", err, kind, off, idx, typ)
	}
}

func regionNeedUnsupported(t *testing.T, err error, off int64, idx int, typ uint32) {
	t.Helper()
	var ue *UnsupportedError
	if !errors.As(err, &ue) || !errors.Is(err, ErrUnsupported) || ue.Offset != off || ue.RecordIndex != idx || ue.RecordType != typ || ue.Feature != RecordName(typ) {
		t.Fatalf("err=%#v, want UnsupportedError for %s at offset=%d index=%d", err, RecordName(typ), off, idx)
	}
}

func regionNeedDiags(t *testing.T, ds []Diagnostic, want []regionDiag) {
	t.Helper()
	if len(ds) != len(want) {
		t.Fatalf("diagnostics=%+v, want %d", ds, len(want))
	}
	for i, w := range want {
		d := ds[i]
		if d.Offset != w.off || d.RecordIndex != w.idx || d.RecordType != w.typ || d.Message == "" {
			t.Fatalf("diagnostic[%d]=%+v, want %+v", i, d, w)
		}
	}
}

type regionDiag struct {
	off int64
	idx int
	typ uint32
}

// regionOracleCanvas writes a varied, partly translucent backdrop. The same
// deterministic input is used for actual and expected images.
func regionOracleCanvas(img *image.RGBA) {
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(x*53 + y*29 + 17),
				G: uint8(x*31 + y*67 + 43),
				B: uint8(x*19 + y*47 + 89),
				A: uint8(x*23 + y*37 + 101),
			})
		}
	}
}

func regionOracleContains(rs []RectL, x, y int64) bool {
	for _, r := range rs {
		if int64(r.Left) <= x && x < int64(r.Right) && int64(r.Top) <= y && y < int64(r.Bottom) {
			return true
		}
	}
	return false
}

func regionOracleFloorDiv(a, b int64) int64 {
	q, r := a/b, a%b
	if r < 0 {
		q--
	}
	return q
}

func regionOracleMod(a, m int64) int64 {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

type regionOracleStyle struct {
	ox, oy, sx, sy int64
	brush          func(x, y int) color.RGBA
	ink            bool
	rop            uint32
	invert         bool
	frame          bool
	cx, cy         int64
	allow          func(x, y int) bool
	// keepAlpha models COPY of an alpha-carrying brush sample (e.g. a 32-bpp
	// pattern) instead of the ordinary opaque solid brush convention.
	keepAlpha bool
	// skip models transparent hatch/monochrome background pixels: the
	// destination is left untouched.
	skip func(x, y int) bool
}

// regionOracleApply evaluates each destination pixel independently. Logical
// cell membership comes from the original wire rectangles; FILL/PAINT use the
// union, while FRAME uses the diagonal-erosion rule directly on that union.
func regionOracleApply(dst *image.RGBA, rs []RectL, st regionOracleStyle) {
	rop := st.rop
	if rop == 0 {
		rop = R2_COPYPEN
	}
	for y := dst.Bounds().Min.Y; y < dst.Bounds().Max.Y; y++ {
		for x := dst.Bounds().Min.X; x < dst.Bounds().Max.X; x++ {
			if st.allow != nil && !st.allow(x, y) {
				continue
			}
			lx := regionOracleFloorDiv(int64(x)-st.ox, st.sx)
			ly := regionOracleFloorDiv(int64(y)-st.oy, st.sy)
			if !regionOracleContains(rs, lx, ly) {
				continue
			}
			if st.frame {
				interior := true
				seen := map[[2]int64]bool{}
				for _, dx := range []int64{st.cx, -st.cx} {
					for _, dy := range []int64{st.cy, -st.cy} {
						key := [2]int64{dx, dy}
						if seen[key] {
							continue
						}
						seen[key] = true
						if !regionOracleContains(rs, lx-dx, ly-dy) {
							interior = false
						}
					}
				}
				if interior {
					continue
				}
			}
			cur := dst.RGBAAt(x, y)
			if st.invert {
				dst.SetRGBA(x, y, color.RGBA{R: 255 - cur.R, G: 255 - cur.G, B: 255 - cur.B, A: cur.A})
				continue
			}
			if !st.ink {
				continue
			}
			if st.skip != nil && st.skip(x, y) {
				continue
			}
			c := st.brush(x, y)
			// COPY normally writes the brush opaque; only an alpha-carrying
			// brush sample keeps its own alpha, matching raster.go's source write.
			if rop == R2_COPYPEN {
				if !st.keepAlpha {
					c.A = 255
				}
				dst.SetRGBA(x, y, c)
			} else {
				dst.SetRGBA(x, y, crdRop2Oracle(rop, c, cur))
			}
		}
	}
}

func regionSolidBrush(c color.RGBA) func(x, y int) color.RGBA {
	return func(int, int) color.RGBA { return c }
}

func TestRegionGeometryWire(t *testing.T) {
	shapes := []struct {
		name string
		rs   []RectL
	}{
		{"empty", nil},
		{"single", []RectL{{2, 1, 6, 4}}},
		{"unsorted disjoint shared edges", []RectL{{4, 0, 8, 2}, {0, 2, 3, 5}, {3, 2, 6, 4}, {0, 0, 4, 2}}},
		{"shared horizontal edges", []RectL{{1, 1, 7, 3}, {1, 3, 4, 6}, {4, 3, 7, 6}}},
		{"disjoint corner contact", []RectL{{0, 0, 2, 2}, {2, 2, 5, 5}}},
		{"negative and partially outside", []RectL{{-4, -3, 2, 2}, {2, 1, 5, 3}, {8, 4, 14, 8}}},
		{"outside image platforms", []RectL{{-12, -9, -4, -2}, {12, 9, 16, 13}}},
		{"ring of disjoint rectangles", []RectL{{0, 0, 6, 1}, {0, 1, 1, 5}, {5, 1, 6, 5}, {0, 5, 6, 6}}},
	}
	for _, tc := range shapes {
		t.Run(tc.name, func(t *testing.T) {
			dev, e, img := regionHarness(t, 10, 8, 1)
			regionOracleCanvas(img)
			want := crdSnapshot(img)
			data := encodeTestRegion(tc.rs)
			e.off, e.idx = 777, 19
			before := e.dc.clone()
			// Tight wire Bounds enclose all of the canonical RegionData.
			rec := regionRecord(EMR_FILLRGN, regionWireTightBounds(data), stockObjectFlag|4, 0, 0, data)
			if err := e.playRecord(EMR_FILLRGN, rec); err != nil {
				t.Fatalf("FILLRGN: %v", err)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("unexpected diagnostics: %+v", ds)
			}
			if !regionDCEqual(e.dc, before) {
				t.Fatal("explicit-brush FILLRGN modified DC state")
			}
			regionOracleApply(want, tc.rs, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(color.RGBA{A: 255}), ink: true, rop: R2_COPYPEN})
			crdCheck(t, "fill pixels", img, want)
			if dev.img != img {
				t.Fatal("sanity: RasterDevice image changed")
			}
		})
	}
}

func TestRegionBrushesWire(t *testing.T) {
	t.Run("stock brushes need no selection", func(t *testing.T) {
		stock := []color.RGBA{{255, 255, 255, 255}, {192, 192, 192, 255}, {128, 128, 128, 255}, {64, 64, 64, 255}, {0, 0, 0, 255}}
		for id := uint32(0); id <= 5; id++ {
			_, e, img := regionHarness(t, 8, 6, 1)
			regionOracleCanvas(img)
			want := crdSnapshot(img)
			rs := []RectL{{-1, 1, 3, 3}, {3, 3, 6, 7}}
			before := e.dc.clone()
			if err := e.playRecord(EMR_FILLRGN, regionRecordAuto(EMR_FILLRGN, stockObjectFlag|id, 0, 0, encodeTestRegion(rs))); err != nil {
				t.Fatalf("stock %d: %v", id, err)
			}
			if !regionDCEqual(e.dc, before) {
				t.Fatalf("stock %d modified DC", id)
			}
			st := regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, ink: id < 5, rop: R2_COPYPEN}
			if id < 5 {
				st.brush = regionSolidBrush(stock[id])
			}
			regionOracleApply(want, rs, st)
			crdCheck(t, "stock brush", img, want)
		}
	})

	t.Run("created unselected solid null and hatched", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			style uint32
			ink   bool
		}{
			{"solid", BS_SOLID, true},
			{"null", BS_NULL, false},
			{"hatched uses foreground and DC background", BS_HATCHED, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, e, img := regionHarness(t, 8, 5, 1)
				regionOracleCanvas(img)
				fg := color.RGBA{27, 141, 203, 255}
				want := crdSnapshot(img)
				if err := e.playRecord(EMR_CREATEBRUSHINDIRECT, regionCreateBrushWire(31, tc.style, 27, 141, 203)); err != nil {
					t.Fatalf("create brush: %v", err)
				}
				if tc.style == BS_HATCHED {
					// HS_HORIZONTAL (BrushHatch 0): rows y%8==6 are foreground,
					// all other rows take the current DC background colour.
					if err := e.playRecord(EMR_SETBKCOLOR, rawRec(EMR_SETBKCOLOR, []byte{9, 8, 7, 0})); err != nil {
						t.Fatalf("set bk: %v", err)
					}
				}
				rs := []RectL{{0, 0, 4, 2}, {4, 2, 7, 5}}
				before := e.dc.clone()
				if err := e.playRecord(EMR_FILLRGN, regionRecordAuto(EMR_FILLRGN, 31, 0, 0, encodeTestRegion(rs))); err != nil {
					t.Fatalf("fill: %v", err)
				}
				if !regionDCEqual(e.dc, before) {
					t.Fatal("FILLRGN modified DC or object table")
				}
				brush := regionSolidBrush(fg)
				if tc.style == BS_HATCHED {
					brush = func(x, y int) color.RGBA {
						if y%8 == 6 {
							return fg
						}
						return color.RGBA{9, 8, 7, 255}
					}
				}
				regionOracleApply(want, rs, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: brush, ink: tc.ink, rop: R2_COPYPEN})
				crdCheck(t, "created brush", img, want)
			})
		}
	})

	t.Run("paint uses selected brush and default white", func(t *testing.T) {
		_, e, img := regionHarness(t, 8, 5, 1)
		regionOracleCanvas(img)
		want := crdSnapshot(img)
		rs := []RectL{{1, 0, 5, 5}}
		rec := regionRecord(EMR_PAINTRGN, regionWireTightBounds(encodeTestRegion(rs)), 0, 0, 0, encodeTestRegion(rs))
		before := e.dc.clone()
		if err := e.playRecord(EMR_PAINTRGN, rec); err != nil {
			t.Fatalf("default paint: %v", err)
		}
		if !regionDCEqual(e.dc, before) {
			t.Fatal("PAINTRGN modified DC")
		}
		regionOracleApply(want, rs, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(color.RGBA{255, 255, 255, 255}), ink: true, rop: R2_COPYPEN})
		crdCheck(t, "default white paint", img, want)

		if err := e.playRecord(EMR_CREATEBRUSHINDIRECT, regionCreateBrushWire(41, BS_SOLID, 211, 19, 73)); err != nil {
			t.Fatal(err)
		}
		if err := e.playRecord(EMR_SELECTOBJECT, crdSelect(41)); err != nil {
			t.Fatal(err)
		}
		before = e.dc.clone()
		if err := e.playRecord(EMR_PAINTRGN, rec); err != nil {
			t.Fatalf("selected paint: %v", err)
		}
		if !regionDCEqual(e.dc, before) {
			t.Fatal("PAINTRGN modified DC")
		}
		regionOracleApply(want, rs, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(color.RGBA{211, 19, 73, 255}), ink: true, rop: R2_COPYPEN})
		crdCheck(t, "selected paint", img, want)

		// The selected brush is restored to the default white stock brush
		// when deleted (MS-EMF §3.1.1.1 / §2.3.8.3).
		if err := e.playRecord(EMR_DELETEOBJECT, crdDelete(41)); err != nil {
			t.Fatal(err)
		}
		if _, still := e.dc.objects[41]; still {
			t.Fatal("deleted brush remains in object table")
		}
		if e.dc.brush == nil || e.dc.brush.brush.Style != BS_SOLID || e.dc.brush.brush.Color.Red != 255 || e.dc.brush.brush.Color.Green != 255 || e.dc.brush.brush.Color.Blue != 255 {
			t.Fatalf("deleting selected brush did not restore default white: %+v", e.dc.brush)
		}
		if err := e.playRecord(EMR_PAINTRGN, rec); err != nil {
			t.Fatalf("paint after deleting selected brush: %v", err)
		}
		regionOracleApply(want, rs, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(color.RGBA{255, 255, 255, 255}), ink: true, rop: R2_COPYPEN})
		crdCheck(t, "delete selected brush restores default white", img, want)
	})

	t.Run("nil and NULL current brush suppress paint", func(t *testing.T) {
		for _, mode := range []string{"nil", "stock NULL", "object NULL"} {
			_, e, img := regionHarness(t, 8, 5, 1)
			regionOracleCanvas(img)
			want := crdSnapshot(img)
			switch mode {
			case "nil":
				e.dc.brush = nil
			case "stock NULL":
				if err := e.playRecord(EMR_SELECTOBJECT, crdSelect(stockObjectFlag|5)); err != nil {
					t.Fatal(err)
				}
			default:
				if err := e.playRecord(EMR_CREATEBRUSHINDIRECT, regionCreateBrushWire(42, BS_NULL, 1, 2, 3)); err != nil {
					t.Fatal(err)
				}
				if err := e.playRecord(EMR_SELECTOBJECT, crdSelect(42)); err != nil {
					t.Fatal(err)
				}
			}
			before := e.dc.clone()
			rs := []RectL{{0, 0, 8, 5}}
			if err := e.playRecord(EMR_PAINTRGN, regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(rs))); err != nil {
				t.Fatalf("%s: %v", mode, err)
			}
			if !regionDCEqual(e.dc, before) {
				t.Fatalf("%s: PAINT changed DC", mode)
			}
			crdCheck(t, mode, img, want)
		}
	})

	t.Run("NULL explicit brush suppresses frame", func(t *testing.T) {
		_, e, img := regionHarness(t, 8, 5, 1)
		regionOracleCanvas(img)
		want := crdSnapshot(img)
		if err := e.playRecord(EMR_FRAMERGN, regionRecordAuto(EMR_FRAMERGN, stockObjectFlag|5, 1, 1, encodeTestRegion([]RectL{{0, 0, 8, 5}}))); err != nil {
			t.Fatal(err)
		}
		crdCheck(t, "NULL frame", img, want)
	})

	t.Run("invalid explicit brush handles", func(t *testing.T) {
		for _, kind := range []string{"unknown", "pen", "deleted", "plain zero", "bad stock id", "bad stock high bits"} {
			for _, strict := range []bool{true, false} {
				_, e, img := regionHarness(t, 8, 5, 1)
				regionOracleCanvas(img)
				want := crdSnapshot(img)
				e.opts.Strict = strict
				e.opts.UnsupportedPolicy = UnsupportedIgnored
				ih := uint32(99)
				switch kind {
				case "pen":
					ih = 51
					if err := e.playRecord(EMR_CREATEPEN, crdPen(ih, 1, 9, 8, 7)); err != nil {
						t.Fatal(err)
					}
				case "deleted":
					ih = 52
					if err := e.playRecord(EMR_CREATEBRUSHINDIRECT, regionCreateBrushWire(ih, BS_SOLID, 9, 8, 7)); err != nil {
						t.Fatal(err)
					}
					if err := e.playRecord(EMR_DELETEOBJECT, crdDelete(ih)); err != nil {
						t.Fatal(err)
					}
				case "plain zero":
					ih = 0
				case "bad stock id":
					ih = stockObjectFlag | 6
				case "bad stock high bits":
					ih = stockObjectFlag | 0x0c
				}
				for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN} {
					e.diags = nil
					e.off, e.idx = 901, 23
					before := e.dc.clone()
					err := e.playRecord(typ, regionRecordAuto(typ, ih, 1, 1, encodeTestRegion([]RectL{{1, 1, 5, 4}})))
					if strict {
						regionNeedParseError(t, err, ErrInvalidEMF, e.off, e.idx, typ)
						if len(e.Diagnostics()) != 0 {
							t.Fatalf("%s/%s: strict emitted diagnostics", kind, RecordName(typ))
						}
					} else {
						if err != nil {
							t.Fatalf("%s/%s lenient err: %v", kind, RecordName(typ), err)
						}
						regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, typ}})
					}
					if !regionDCEqual(e.dc, before) {
						t.Fatalf("%s/%s modified DC", kind, RecordName(typ))
					}
					crdCheck(t, kind+"/"+RecordName(typ), img, want)
				}
			}
		}
	})
}

func TestRegionPatternBrushesWire(t *testing.T) {
	rows := [][][3]byte{{{190, 30, 40}, {21, 180, 69}, {17, 41, 203}}, {{220, 210, 23}, {90, 27, 177}, {37, 99, 151}}}
	for _, topDown := range []bool{true, false} {
		for _, xor := range []bool{false, true} {
			name := "bottom-up"
			if topDown {
				name = "top-down"
			}
			if xor {
				name += "/XOR"
			} else {
				name += "/COPY"
			}
			t.Run(name, func(t *testing.T) {
				_, e, img := regionHarness(t, 9, 8, 2)
				regionOracleCanvas(img)
				want := crdSnapshot(img)
				// 24 位 DIB 行填充位，按逻辑上到下给出，辅助函数负责正/倒置落盘。
				if err := e.playRecord(EMR_CREATEDIBPATTERNBRUSHPT, crdBrushPatternRecord(61, rows, topDown)); err != nil {
					t.Fatalf("create pattern: %v", err)
				}
				b, ok := e.dc.objects[61].(*brushObj)
				if !ok || b.pattern == nil || b.pattern.Bounds().Dx() != 3 || b.pattern.Bounds().Dy() != 2 {
					t.Fatalf("decoded pattern = %#v", e.dc.objects[61])
				}
				if err := e.playRecord(EMR_SETBRUSHORGEX, crdBrushOrg(-4, 3)); err != nil {
					t.Fatal(err)
				}
				rop := uint32(R2_COPYPEN)
				if xor {
					rop = R2_XORPEN
				}
				if err := e.playRecord(EMR_SETROP2, crdROP2(rop)); err != nil {
					t.Fatal(err)
				}
				rs := []RectL{{-1, -1, 4, 3}, {4, 1, 6, 5}}
				before := e.dc.clone()
				e.off, e.idx = 55, 7
				if err := e.playRecord(EMR_FILLRGN, regionRecordAuto(EMR_FILLRGN, 61, 0, 0, encodeTestRegion(rs))); err != nil {
					t.Fatal(err)
				}
				if !regionDCEqual(e.dc, before) {
					t.Fatal("pattern FILLRGN modified DC or objects")
				}
				org := PointL{-4, 3}
				sample := func(x, y int) color.RGBA {
					px := regionOracleMod(int64(x)-int64(org.X), 3)
					py := regionOracleMod(int64(y)-int64(org.Y), 2)
					rgb := rows[py][px]
					return color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}
				}
				// ssScale=2：设备坐标按 2 倍放大，图案原点代表示设备坐标。
				regionOracleApply(want, rs, regionOracleStyle{ox: 0, oy: 0, sx: 2, sy: 2, brush: sample, ink: true, rop: rop})
				crdCheck(t, "pattern pixels", img, want)
			})
		}
	}
}

func TestRegionFrameOracle(t *testing.T) {
	ring := []RectL{{0, 0, 6, 1}, {0, 1, 1, 5}, {5, 1, 6, 5}, {0, 5, 6, 6}}
	multi := []RectL{{2, 2, 5, 3}, {2, 3, 3, 5}, {3, 4, 6, 6}, {8, 1, 11, 5}, {9, 5, 12, 7}}
	cases := []struct {
		name string
		rs   []RectL
		w, h int32
	}{
		{"one pixel", []RectL{{3, 2, 8, 7}}, 1, 1},
		{"positive thickness", []RectL{{3, 2, 8, 7}}, 2, 1},
		{"negative width and height same as positive", []RectL{{3, 2, 8, 7}}, -2, -1},
		{"mixed sign thickness", []RectL{{3, 2, 8, 7}}, 2, -1},
		{"width only frames left and right", []RectL{{2, 1, 8, 6}}, 2, 0},
		{"height only frames top and bottom", []RectL{{2, 1, 8, 6}}, 0, 2},
		{"both zero", []RectL{{2, 1, 8, 6}}, 0, 0},
		{"thickness exceeds shape draws entire source", []RectL{{3, 2, 8, 7}}, 100, 90},
		{"empty source", nil, 3, 4},
		{"hollow source ring", ring, 1, 1},
		{"multiple islands and notches", multi, 1, 1},
		{"negative island partly outside", []RectL{{-4, -3, 3, 2}, {4, 1, 10, 8}, {10, 2, 13, 5}}, 2, 1},
		{"large thickness leaves small islands intact", multi, 300, 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, e, img := regionHarness(t, 16, 12, 1)
			regionOracleCanvas(img)
			want := crdSnapshot(img)
			rec := regionRecordAuto(EMR_FRAMERGN, stockObjectFlag|4, tc.w, tc.h, encodeTestRegion(tc.rs))
			before := e.dc.clone()
			e.off, e.idx = 13, 29
			if err := e.playRecord(EMR_FRAMERGN, rec); err != nil {
				t.Fatalf("FRAMERGN: %v", err)
			}
			if !regionDCEqual(e.dc, before) {
				t.Fatal("FRAMERGN modified DC")
			}
			cx, cy := int64(tc.w), int64(tc.h)
			if cx < 0 {
				cx = -cx
			}
			if cy < 0 {
				cy = -cy
			}
			regionOracleApply(want, tc.rs, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(color.RGBA{A: 255}), ink: true, rop: R2_COPYPEN, frame: true, cx: cx, cy: cy})
			crdCheck(t, "frame pixels", img, want)
		})
	}
}

func TestRegionROP2AndInvert(t *testing.T) {
	rs := []RectL{{1, 1, 7, 5}}
	pen := color.RGBA{R: 43, G: 173, B: 109, A: 255}
	modes := []uint32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_PAINTRGN} {
		for _, mode := range modes {
			t.Run(RecordName(typ)+"/ROP"+uintString(mode), func(t *testing.T) {
				_, e, img := regionHarness(t, 8, 6, 1)
				regionOracleCanvas(img)
				want := crdSnapshot(img)
				if err := e.playRecord(EMR_CREATEBRUSHINDIRECT, regionCreateBrushWire(71, BS_SOLID, pen.R, pen.G, pen.B)); err != nil {
					t.Fatal(err)
				}
				ih := uint32(71)
				if typ == EMR_PAINTRGN {
					if err := e.playRecord(EMR_SELECTOBJECT, crdSelect(ih)); err != nil {
						t.Fatal(err)
					}
				}
				if err := e.playRecord(EMR_SETROP2, crdROP2(mode)); err != nil {
					t.Fatal(err)
				}
				w, h := int32(0), int32(0)
				source := rs
				if typ == EMR_FRAMERGN {
					w, h = 1, 1
					source = []RectL{{1, 1, 7, 7}}
				}
				before := e.dc.clone()
				e.off, e.idx = 202, 41
				rec := regionRecordAuto(typ, ih, w, h, encodeTestRegion(source))
				if err := e.playRecord(typ, rec); err != nil {
					t.Fatalf("%s mode %d: %v", RecordName(typ), mode, err)
				}
				if !regionDCEqual(e.dc, before) {
					t.Fatalf("%s mode %d modified DC", RecordName(typ), mode)
				}
				st := regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(pen), ink: true, rop: mode}
				if typ == EMR_FRAMERGN {
					st.frame, st.cx, st.cy = true, 1, 1
				}
				regionOracleApply(want, source, st)
				crdCheck(t, RecordName(typ)+" ROP", img, want)
			})
		}
	}

	t.Run("INVERTRGN complements RGB preserves alpha and ignores brush and ROP2", func(t *testing.T) {
		_, e, img := regionHarness(t, 11, 8, 1)
		regionOracleCanvas(img)
		original := crdSnapshot(img)
		want := crdSnapshot(img)
		e.dc.brush = nil
		if err := e.playRecord(EMR_SETROP2, crdROP2(R2_BLACK)); err != nil {
			t.Fatal(err)
		}
		rs := []RectL{{-2, -1, 3, 4}, {8, 3, 13, 9}}
		rec := regionRecordAuto(EMR_INVERTRGN, 0, 77, 88, encodeTestRegion(rs))
		e.off, e.idx = 707, 31
		before := e.dc.clone()
		if err := e.playRecord(EMR_INVERTRGN, rec); err != nil {
			t.Fatalf("invert: %v", err)
		}
		if !regionDCEqual(e.dc, before) {
			t.Fatal("INVERTRGN modified DC")
		}
		regionOracleApply(want, rs, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, invert: true})
		crdCheck(t, "first inversion", img, want)
		if reflect.DeepEqual(img.RGBAAt(1, 1), original.RGBAAt(1, 1)) {
			t.Fatal("sanity: covered pixel did not change")
		}
		if err := e.playRecord(EMR_INVERTRGN, rec); err != nil {
			t.Fatalf("second invert: %v", err)
		}
		crdCheck(t, "second inversion restores original pixels", img, original)
	})
}

func uintString(v uint32) string {
	if v == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

func TestRegionWireValidation(t *testing.T) {
	validRS := []RectL{{1, 1, 4, 4}}
	type tcCase struct {
		name  string
		kind  error
		build func(typ uint32) []byte
	}
	validRec := func(typ uint32) []byte {
		return regionRecordAuto(typ, stockObjectFlag|4, 1, 1, encodeTestRegion(validRS))
	}
	fixed := map[uint32]int{EMR_FILLRGN: 32, EMR_FRAMERGN: 40, EMR_INVERTRGN: 28, EMR_PAINTRGN: 28}
	cases := []tcCase{
		{"fewer bytes than fixed prefix", ErrTruncated, func(typ uint32) []byte {
			rec := validRec(typ)
			return regionResized(rec[:fixed[typ]-4], fixed[typ]-4)
		}},
		{"Size disagrees with actual length", ErrInvalidEMF, func(typ uint32) []byte {
			rec := append([]byte(nil), validRec(typ)...)
			binary.LittleEndian.PutUint32(rec[4:], uint32(len(rec)+4))
			return rec
		}},
		{"RegionData cut short of declared size", ErrTruncated, func(typ uint32) []byte {
			rec := validRec(typ)
			return regionResized(rec[:len(rec)-4], len(rec)-4)
		}},
		{"RgnDataSize declares fewer bytes than record carries", ErrInvalidEMF, func(typ uint32) []byte {
			rec := append([]byte(nil), validRec(typ)...)
			decl := binary.LittleEndian.Uint32(rec[24:28])
			binary.LittleEndian.PutUint32(rec[24:], decl-4)
			return rec
		}},
		{"RgnDataSize declares more bytes than record carries", ErrTruncated, func(typ uint32) []byte {
			rec := append([]byte(nil), validRec(typ)...)
			decl := binary.LittleEndian.Uint32(rec[24:28])
			binary.LittleEndian.PutUint32(rec[24:], decl+4)
			return rec
		}},
		{"trailing bytes after RegionData", ErrInvalidEMF, func(typ uint32) []byte {
			rec := append([]byte(nil), validRec(typ)...)
			rec = append(rec, 0xde, 0xad, 0xbe, 0xef)
			binary.LittleEndian.PutUint32(rec[4:], uint32(len(rec)))
			return rec
		}},
	}
	for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
		for _, c := range cases {
			t.Run(RecordName(typ)+"/"+c.name, func(t *testing.T) {
				rec := c.build(typ)
				for _, strict := range []bool{true, false} {
					_, e, img := regionHarness(t, 10, 8, 1)
					regionOracleCanvas(img)
					want := crdSnapshot(img)
					e.off, e.idx = 4321, 17
					before := e.dc.clone()
					e.opts.Strict = strict
					e.opts.UnsupportedPolicy = UnsupportedIgnored
					err := e.playRecord(typ, rec)
					if strict {
						regionNeedParseError(t, err, c.kind, e.off, e.idx, typ)
						if len(e.Diagnostics()) != 0 {
							t.Fatal("strict mode emitted diagnostics")
						}
					} else {
						if err != nil {
							t.Fatalf("lenient error: %v", err)
						}
						regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, typ}})
					}
					if !regionDCEqual(e.dc, before) {
						t.Fatal("malformed region record modified DC")
					}
					crdCheck(t, "atomic malformed record", img, want)
				}
			})
		}
	}

	base := encodeTestRegion(validRS)
	payloadCases := []struct {
		name string
		data func() []byte
	}{
		{"RegionData header size", func() []byte { d := append([]byte(nil), base...); binary.LittleEndian.PutUint32(d[0:], 0x24); return d }},
		{"RegionData type", func() []byte { d := append([]byte(nil), base...); binary.LittleEndian.PutUint32(d[4:], 2); return d }},
		{"RegionData count mismatch", func() []byte { d := append([]byte(nil), base...); binary.LittleEndian.PutUint32(d[8:], 2); return d }},
		{"RegionData RgnSize mismatch", func() []byte { d := append([]byte(nil), base...); binary.LittleEndian.PutUint32(d[12:], 12); return d }},
		{"RegionData extra trailing bytes", func() []byte { return append(append([]byte(nil), base...), 11, 22, 33, 44) }},
		{"RegionData truncated header", func() []byte { return append([]byte(nil), base[:28]...) }},
		{"empty RegionData nonzero bounds", func() []byte {
			d := encodeTestRegion(nil)
			binary.LittleEndian.PutUint32(d[16:], 1)
			return d
		}},
		{"non-tight RegionData bounds", func() []byte {
			d := append([]byte(nil), base...)
			for i, v := range []int32{-1, -1, 9, 9} {
				binary.LittleEndian.PutUint32(d[16+i*4:], uint32(v))
			}
			return d
		}},
		{"RegionData rect outside bounds", func() []byte {
			d := append([]byte(nil), base...)
			for i, v := range []int32{1, 1, 2, 4} {
				binary.LittleEndian.PutUint32(d[16+i*4:], uint32(v))
			}
			return d
		}},
		{"overlapping rectangles", func() []byte { return encodeTestRegion([]RectL{{0, 0, 4, 4}, {3, 3, 6, 6}}) }},
		{"zero area rectangle", func() []byte { return encodeTestRegion([]RectL{{1, 1, 1, 3}}) }},
		{"inverted rectangle", func() []byte { return encodeTestRegion([]RectL{{3, 1, 1, 4}}) }},
		{"negative area rectangle", func() []byte { return encodeTestRegion([]RectL{{1, 4, 4, 1}}) }},
	}
	for _, tc := range payloadCases {
		for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
			t.Run(RecordName(typ)+"/payload/"+tc.name, func(t *testing.T) {
				for _, strict := range []bool{true, false} {
					_, e, img := regionHarness(t, 10, 8, 1)
					regionOracleCanvas(img)
					want := crdSnapshot(img)
					e.off, e.idx = 616, 12
					before := e.dc.clone()
					e.opts.Strict = strict
					e.opts.UnsupportedPolicy = UnsupportedIgnored
					rec := regionRecord(typ, RectL{0, 0, 10, 10}, stockObjectFlag|4, 1, 1, tc.data())
					err := e.playRecord(typ, rec)
					if strict {
						regionNeedParseError(t, err, ErrInvalidEMF, e.off, e.idx, typ)
						if len(e.Diagnostics()) != 0 {
							t.Fatal("strict mode emitted diagnostics")
						}
					} else {
						if err != nil {
							t.Fatalf("lenient error: %v", err)
						}
						regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, typ}})
					}
					if !regionDCEqual(e.dc, before) {
						t.Fatal("invalid RegionData modified DC")
					}
					crdCheck(t, "invalid RegionData", img, want)
				}
			})
		}
	}
}

func TestRegionResourceLimitsAtomic(t *testing.T) {
	rs := []RectL{{0, 0, 1, 1}, {2, 0, 3, 1}, {4, 0, 5, 1}}
	for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
		t.Run(RecordName(typ)+"/raw count over MaxRegionRects", func(t *testing.T) {
			for _, strict := range []bool{true, false} {
				_, e, img := regionHarness(t, 10, 8, 1)
				regionOracleCanvas(img)
				want := crdSnapshot(img)
				e.opts.Limits = Limits{MaxRegionRects: 2}
				e.off, e.idx = 321, 14
				before := e.dc.clone()
				e.opts.Strict = strict
				rec := regionRecordAuto(typ, stockObjectFlag|4, 1, 1, encodeTestRegion(rs))
				err := e.playRecord(typ, rec)
				if strict {
					regionNeedParseError(t, err, ErrResourceLimit, e.off, e.idx, typ)
					if len(e.Diagnostics()) != 0 {
						t.Fatal("strict resource failure emitted diagnostics")
					}
				} else {
					if err != nil {
						t.Fatalf("lenient resource failure returned %v", err)
					}
					regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, typ}})
				}
				if !regionDCEqual(e.dc, before) {
					t.Fatal("resource failure modified DC")
				}
				crdCheck(t, "raw budget atomic", img, want)
			}
		})
	}

	t.Run("canonical grid cap through FILLRGN", func(t *testing.T) {
		const n = 4097
		diag := make([]RectL, n)
		for i := range diag {
			x := int32(i * 3)
			diag[i] = RectL{Left: x, Top: x, Right: x + 1, Bottom: x + 1}
		}
		rec := regionRecordAuto(EMR_FILLRGN, stockObjectFlag|4, 0, 0, encodeTestRegion(diag))
		for _, strict := range []bool{true, false} {
			_, e, img := regionHarness(t, 8, 8, 1)
			regionOracleCanvas(img)
			want := crdSnapshot(img)
			e.opts.Limits = Limits{MaxRegionRects: n + 1}
			e.opts.Strict = strict
			e.off, e.idx = 111, 9
			err := e.playRecord(EMR_FILLRGN, rec)
			if strict {
				regionNeedParseError(t, err, ErrResourceLimit, e.off, e.idx, EMR_FILLRGN)
			} else {
				if err != nil {
					t.Fatal(err)
				}
				regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, EMR_FILLRGN}})
			}
			crdCheck(t, "canonical grid cap atomic", img, want)
		}
	})

	t.Run("FRAMERGN decomposition budget", func(t *testing.T) {
		rs := []RectL{{1, 1, 10, 8}}
		rec := regionRecordAuto(EMR_FRAMERGN, stockObjectFlag|4, 1, 1, encodeTestRegion(rs))
		for _, strict := range []bool{true, false} {
			_, e, img := regionHarness(t, 12, 10, 1)
			regionOracleCanvas(img)
			want := crdSnapshot(img)
			e.opts.Limits = Limits{MaxRegionRects: 2}
			e.opts.Strict = strict
			e.off, e.idx = 88, 6
			err := e.playRecord(EMR_FRAMERGN, rec)
			if strict {
				regionNeedParseError(t, err, ErrResourceLimit, e.off, e.idx, EMR_FRAMERGN)
				if len(e.Diagnostics()) != 0 {
					t.Fatal("strict frame budget produced diagnostics")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, EMR_FRAMERGN}})
			}
			crdCheck(t, "frame budget leaves destination untouched", img, want)
		}
	})

	t.Run("FRAMERGN offset overflow is resource failure", func(t *testing.T) {
		for _, rs := range [][]RectL{
			{{Left: math.MaxInt32 - 3, Top: 0, Right: math.MaxInt32, Bottom: 4}},
			{{Left: math.MinInt32, Top: 0, Right: math.MinInt32 + 3, Bottom: 4}},
			{{Left: 0, Top: math.MaxInt32 - 3, Right: 4, Bottom: math.MaxInt32}},
			{{Left: 0, Top: math.MinInt32, Right: 4, Bottom: math.MinInt32 + 3}},
		} {
			rec := regionRecordAuto(EMR_FRAMERGN, stockObjectFlag|4, 1, 1, encodeTestRegion(rs))
			_, e, img := regionHarness(t, 8, 8, 1)
			regionOracleCanvas(img)
			want := crdSnapshot(img)
			e.off, e.idx = 456, 10
			before := e.dc.clone()
			err := e.playRecord(EMR_FRAMERGN, rec)
			regionNeedParseError(t, err, ErrResourceLimit, e.off, e.idx, EMR_FRAMERGN)
			if len(e.Diagnostics()) != 0 {
				t.Fatal("strict overflow emitted diagnostics")
			}
			if !regionDCEqual(e.dc, before) {
				t.Fatal("overflow modified DC")
			}
			crdCheck(t, "overflow atomic", img, want)
		}
	})

	t.Run("MinInt32 thickness is malformed before frame arithmetic", func(t *testing.T) {
		for _, dims := range [][2]int32{{math.MinInt32, 1}, {1, math.MinInt32}, {math.MinInt32, 0}, {math.MinInt32, math.MinInt32}} {
			for _, strict := range []bool{true, false} {
				_, e, img := regionHarness(t, 8, 8, 1)
				regionOracleCanvas(img)
				want := crdSnapshot(img)
				e.opts.Strict = strict
				e.off, e.idx = 123, 4
				before := e.dc.clone()
				rec := regionRecordAuto(EMR_FRAMERGN, stockObjectFlag|4, dims[0], dims[1], encodeTestRegion([]RectL{{1, 1, 6, 6}}))
				err := e.playRecord(EMR_FRAMERGN, rec)
				if strict {
					regionNeedParseError(t, err, ErrInvalidEMF, e.off, e.idx, EMR_FRAMERGN)
				} else {
					if err != nil {
						t.Fatal(err)
					}
					regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, EMR_FRAMERGN}})
				}
				if !regionDCEqual(e.dc, before) {
					t.Fatal("MinInt32 thickness modified DC")
				}
				crdCheck(t, "MinInt32 thickness atomic", img, want)
			}
		}
	})
}

func TestRegionMappingSupportedRaster(t *testing.T) {
	type mapCase struct {
		name           string
		w, h           int32
		scale          float64
		setup          [][]byte
		ox, oy, sx, sy int64
		rs             []RectL
	}
	maxI := int32(math.MaxInt32)
	minI := int32(math.MinInt32)
	cases := []mapCase{
		{
			name: "identity with negative and clipped cells", w: 10, h: 7, scale: 1,
			ox: 0, oy: 0, sx: 1, sy: 1,
			rs: []RectL{{-3, -2, 2, 3}, {2, 1, 5, 5}, {8, 5, 12, 9}},
		},
		{
			name: "supersampling scale two", w: 8, h: 6, scale: 2,
			ox: 0, oy: 0, sx: 2, sy: 2,
			rs: []RectL{{-1, -1, 2, 2}, {2, 1, 5, 5}},
		},
		{
			name: "world positive integer scale and translation", w: 12, h: 12, scale: 1,
			setup: [][]byte{crdSetWorld(XForm{M11: 2, M22: 3, Dx: 1, Dy: 1})},
			ox:    1, oy: 1, sx: 2, sy: 3,
			rs: []RectL{{-2, -1, 3, 2}, {3, 2, 5, 4}},
		},
		{
			name: "world negative translation partial clipping", w: 10, h: 8, scale: 1,
			setup: [][]byte{crdSetWorld(XForm{M11: 1, M22: 1, Dx: -2, Dy: -3})},
			ox:    -2, oy: -3, sx: 1, sy: 1,
			rs: []RectL{{1, 0, 3, 3}, {3, 3, 6, 7}, {10, 0, 15, 3}},
		},
		{
			name: "window and view positive scales and origins", w: 16, h: 16, scale: 1,
			setup: [][]byte{crdWindowExt(2, 3), crdViewExt(6, 12), crdWindowOrg(1, -2), crdViewOrg(4, 3)},
			ox:    1, oy: 11, sx: 3, sy: 4,
			rs: []RectL{{0, -2, 2, 0}, {2, 0, 5, 4}, {-2, 6, 1, 9}},
		},
		{
			name: "combined world window view and pixel scale", w: 32, h: 32, scale: 2,
			setup: [][]byte{
				crdSetWorld(XForm{M11: 2, M22: 5, Dx: -1, Dy: 2}),
				crdWindowExt(2, 5), crdViewExt(4, 10), crdWindowOrg(1, -1), crdViewOrg(2, 3),
			},
			ox: -4, oy: 18, sx: 8, sy: 20,
			rs: []RectL{{-1, -1, 1, 0}, {0, 0, 3, 3}, {3, 2, 5, 4}},
		},
		{
			name: "large exact scale and int32 origin", w: 100, h: 100, scale: 1,
			setup: [][]byte{crdSetWorld(XForm{M11: 1 << 30, M22: 1 << 29, Dx: -1073741696, Dy: -536870848})},
			ox:    -1073741696, oy: -536870848, sx: 1 << 30, sy: 1 << 29,
			rs: []RectL{{0, 0, 2, 2}, {2, 2, 3, 3}},
		},
		{
			name: "int32 extreme source coordinates stay clipped", w: 8, h: 8, scale: 1,
			ox: 0, oy: 0, sx: 1, sy: 1,
			rs: []RectL{{Left: minI, Top: minI, Right: minI + 1, Bottom: maxI}, {Left: maxI - 1, Top: maxI - 1, Right: maxI, Bottom: maxI}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, e, img := regionHarness(t, tc.w, tc.h, tc.scale)
			regionOracleCanvas(img)
			want := crdSnapshot(img)
			for _, cfg := range tc.setup {
				if err := e.playRecord(binary.LittleEndian.Uint32(cfg[0:4]), cfg); err != nil {
					t.Fatalf("DC setup: %v", err)
				}
			}
			before := e.dc.clone()
			e.off, e.idx = 159, 27
			rec := regionRecordAuto(EMR_FILLRGN, stockObjectFlag|4, 0, 0, encodeTestRegion(tc.rs))
			if err := e.playRecord(EMR_FILLRGN, rec); err != nil {
				t.Fatalf("FILLRGN: %v", err)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("unexpected diagnostics: %+v", ds)
			}
			if !regionDCEqual(e.dc, before) {
				t.Fatal("supported mapping FILLRGN modified DC")
			}
			regionOracleApply(want, tc.rs, regionOracleStyle{ox: tc.ox, oy: tc.oy, sx: tc.sx, sy: tc.sy, brush: regionSolidBrush(color.RGBA{A: 255}), ink: true, rop: R2_COPYPEN})
			crdCheck(t, "mapped pixels", img, want)
		})
	}
}

func TestRegionUnsupportedMappingAndNonRaster(t *testing.T) {
	rs := []RectL{{1, 1, 5, 4}, {5, 3, 7, 6}}
	validData := encodeTestRegion(rs)

	t.Run("raster non-positive-integer maps follow UnsupportedPolicy", func(t *testing.T) {
		maps := []struct {
			name  string
			scale float64
			xf    *XForm
			exts  [][2]int32
		}{
			{"non-integer supersampling", 1.5, nil, nil},
			{"fractional window ratio", 1, nil, [][2]int32{{2, 3}, {3, 3}}},
			{"fractional fractional origin", 1, &XForm{M11: 1, M22: 1, Dx: 0.25}, nil},
			{"negative x scale", 1, &XForm{M11: -1, M22: 1}, nil},
			{"negative y scale", 1, &XForm{M11: 1, M22: -2}, nil},
			{"zero x scale", 1, &XForm{M11: 0, M22: 1}, nil},
			{"zero y scale", 1, &XForm{M11: 1, M22: 0}, nil},
			{"quarter turn rotation", 1, &XForm{M11: 0, M12: 1, M21: -1, M22: 0}, nil},
			{"reflection with rotation", 1, &XForm{M12: 1, M21: 1}, nil},
			{"x shear", 1, &XForm{M11: 1, M22: 1, M21: 1}, nil},
			{"y shear", 1, &XForm{M11: 1, M22: 1, M12: 1}, nil},
			{"scale beyond MaxInt32", 1, &XForm{M11: 2147483648, M22: 1}, nil},
			{"origin below MinInt32", 1, &XForm{M11: 1, M22: 1, Dx: -2147483904}, nil},
			{"origin above MaxInt32", 1, &XForm{M11: 1, M22: 1, Dy: 2147483648}, nil},
			{"NaN scale", 1, &XForm{M11: float32(math.NaN()), M22: 1}, nil},
			{"infinite translation", 1, &XForm{M11: 1, M22: 1, Dy: float32(math.Inf(1))}, nil},
			{"negative infinite scale", 1, &XForm{M11: float32(math.Inf(-1)), M22: 1}, nil},
		}
		for _, mc := range maps {
			t.Run(mc.name, func(t *testing.T) {
				_, e, img := regionHarness(t, 12, 10, mc.scale)
				regionOracleCanvas(img)
				want := crdSnapshot(img)
				if mc.xf != nil {
					if err := e.playRecord(EMR_SETWORLDTRANSFORM, crdSetWorld(*mc.xf)); err != nil {
						t.Fatal(err)
					}
				}
				for _, ext := range mc.exts {
					if err := e.playRecord(EMR_SETWINDOWEXTEX, crdWindowExt(ext[0], ext[1])); err != nil {
						t.Fatal(err)
					}
				}
				for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
					for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
						e.diags = nil
						e.opts.Strict = true
						e.opts.UnsupportedPolicy = policy
						e.off, e.idx = 180, 25
						before := e.dc.clone()
						rec := regionRecordAuto(typ, stockObjectFlag|4, 1, 1, validData)
						err := e.playRecord(typ, rec)
						switch policy {
						case UnsupportedFail:
							regionNeedUnsupported(t, err, e.off, e.idx, typ)
							if len(e.Diagnostics()) != 0 {
								t.Fatal("UnsupportedFail emitted diagnostics")
							}
						case UnsupportedWarn:
							if err != nil {
								t.Fatalf("Warn returned %v", err)
							}
							regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, typ}})
						default:
							if err != nil {
								t.Fatalf("Ignored returned %v", err)
							}
							if len(e.Diagnostics()) != 0 {
								t.Fatal("Ignored emitted diagnostics")
							}
						}
						if !regionDCEqual(e.dc, before) {
							t.Fatalf("policy %v %s modified DC", policy, RecordName(typ))
						}
						crdCheck(t, mc.name, img, want)
					}
				}
			})
		}
	})

	t.Run("unsupported map also skips empty RegionData and NULL brush", func(t *testing.T) {
		empty := encodeTestRegion(nil)
		_, e, img := regionHarness(t, 8, 8, 1.5)
		regionOracleCanvas(img)
		want := crdSnapshot(img)
		e.opts.UnsupportedPolicy = UnsupportedFail
		e.off, e.idx = 90, 3
		for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
			ih := uint32(stockObjectFlag | 5)
			if typ == EMR_PAINTRGN {
				e.dc.brush = nil
				ih = 0
			}
			err := e.playRecord(typ, regionRecordAuto(typ, ih, 1, 1, empty))
			regionNeedUnsupported(t, err, e.off, e.idx, typ)
		}
		crdCheck(t, "empty operations do not bypass map check", img, want)
	})

	t.Run("malformed wire brush and thickness outrank unsupported", func(t *testing.T) {
		_, e, img := regionHarness(t, 12, 10, 1.5)
		regionOracleCanvas(img)
		want := crdSnapshot(img)
		e.opts.UnsupportedPolicy = UnsupportedFail
		e.off, e.idx = 211, 8
		before := e.dc.clone()
		err := e.playRecord(EMR_FILLRGN, regionRecord(EMR_FILLRGN, regionWireTightBounds(validData), 99, 0, 0, validData))
		regionNeedParseError(t, err, ErrInvalidEMF, e.off, e.idx, EMR_FILLRGN)
		err = e.playRecord(EMR_FRAMERGN, regionRecord(EMR_FRAMERGN, regionWireTightBounds(validData), 99, 1, 1, validData))
		regionNeedParseError(t, err, ErrInvalidEMF, e.off, e.idx, EMR_FRAMERGN)
		err = e.playRecord(EMR_FRAMERGN, regionRecord(EMR_FRAMERGN, regionWireTightBounds(validData), stockObjectFlag|4, math.MinInt32, 1, validData))
		regionNeedParseError(t, err, ErrInvalidEMF, e.off, e.idx, EMR_FRAMERGN)
		bad := append([]byte(nil), validData...)
		binary.LittleEndian.PutUint32(bad[4:], 99)
		err = e.playRecord(EMR_INVERTRGN, regionRecord(EMR_INVERTRGN, regionWireTightBounds(validData), 0, 0, 0, bad))
		regionNeedParseError(t, err, ErrInvalidEMF, e.off, e.idx, EMR_INVERTRGN)
		if len(e.Diagnostics()) != 0 {
			t.Fatalf("malformed operations emitted diagnostics: %+v", e.Diagnostics())
		}
		if !regionDCEqual(e.dc, before) {
			t.Fatal("malformed priority checks modified DC")
		}
		crdCheck(t, "malformed before unsupported", img, want)
	})

	t.Run("non-raster device policies and error priority", func(t *testing.T) {
		for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
			for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
				dev := &recDevice{}
				e := playHarnessWithDevice(ParseOptions{Strict: true, UnsupportedPolicy: policy}, dev)
				e.off, e.idx = 303, 15
				before := e.dc.clone()
				inner := rs
				if typ == EMR_FRAMERGN {
					inner = []RectL{{1, 1, 6, 6}}
				}
				err := e.playRecord(typ, regionRecordAuto(typ, stockObjectFlag|4, 1, 1, encodeTestRegion(inner)))
				switch policy {
				case UnsupportedFail:
					regionNeedUnsupported(t, err, e.off, e.idx, typ)
					if len(e.Diagnostics()) != 0 {
						t.Fatal("UnsupportedFail emitted diagnostics")
					}
				case UnsupportedWarn:
					if err != nil {
						t.Fatal(err)
					}
					regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, typ}})
				default:
					if err != nil {
						t.Fatal(err)
					}
					if len(e.Diagnostics()) != 0 {
						t.Fatal("Ignored emitted diagnostics")
					}
				}
				if !clipDeviceIdle(dev) || !regionDCEqual(e.dc, before) {
					t.Fatalf("%s policy %v used callbacks or changed DC", RecordName(typ), policy)
				}
			}
		}

		dev := &recDevice{}
		e := playHarnessWithDevice(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail}, dev)
		e.off, e.idx = 99, 5
		err := e.playRecord(EMR_FILLRGN, regionRecordAuto(EMR_FILLRGN, 77, 0, 0, validData))
		regionNeedParseError(t, err, ErrInvalidEMF, e.off, e.idx, EMR_FILLRGN)
		err = e.playRecord(EMR_FRAMERGN, regionRecordAuto(EMR_FRAMERGN, stockObjectFlag|4, math.MinInt32, 2, validData))
		regionNeedParseError(t, err, ErrInvalidEMF, e.off, e.idx, EMR_FRAMERGN)
		bad := append([]byte(nil), validData...)
		binary.LittleEndian.PutUint32(bad[4:], 7)
		err = e.playRecord(EMR_PAINTRGN, regionRecord(EMR_PAINTRGN, regionWireTightBounds(validData), 0, 0, 0, bad))
		regionNeedParseError(t, err, ErrInvalidEMF, e.off, e.idx, EMR_PAINTRGN)
		// 资源几何只在 Raster 支持检查和映射通过后才计算。
		e.opts.Limits = Limits{MaxRegionRects: 2}
		err = e.playRecord(EMR_FRAMERGN, regionRecordAuto(EMR_FRAMERGN, stockObjectFlag|4, 1, 1, encodeTestRegion([]RectL{{1, 1, 10, 8}})))
		regionNeedUnsupported(t, err, e.off, e.idx, EMR_FRAMERGN)
		if len(e.Diagnostics()) != 0 || !clipDeviceIdle(dev) {
			t.Fatalf("non-raster priority diagnostics=%+v idle=%v", e.Diagnostics(), clipDeviceIdle(dev))
		}
	})
}

func TestRegionFullStreamRecoveryAndReplay(t *testing.T) {
	c1 := color.RGBA{30, 160, 210, 255}
	c2 := color.RGBA{210, 70, 25, 255}
	regionA := []RectL{{1, 1, 4, 3}}
	regionB := []RectL{{3, 2, 6, 5}}
	fillRec := func(id uint32, rs []RectL) []byte {
		return regionRecordAuto(EMR_FILLRGN, id, 0, 0, encodeTestRegion(rs))
	}
	paintRec := func(rs []RectL) []byte {
		return regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(rs))
	}
	frameRec := func(id uint32, rs []RectL) []byte {
		return regionRecordAuto(EMR_FRAMERGN, id, 1, 1, encodeTestRegion(rs))
	}
	malformedFill := regionRecord(EMR_FILLRGN, RectL{1, 1, 5, 4}, 10, 0, 0, encodeTestRegion([]RectL{{1, 1, 4, 3}, {2, 2, 5, 4}}))
	unknownFrame := frameRec(99, []RectL{{2, 1, 7, 6}})
	resourceFrame := frameRec(10, []RectL{{1, 1, 10, 8}})
	recs := [][]byte{
		crdSolidBrush(10, c1.R, c1.G, c1.B),
		crdSolidBrush(11, c2.R, c2.G, c2.B),
		fillRec(10, regionA),
		crdROP2(R2_XORPEN),
		emfRec(EMR_SAVEDC, nil),
		crdSelect(11),
		crdROP2(R2_MASKPENNOT),
		malformedFill,
		unknownFrame,
		resourceFrame,
		paintRec(regionB),
		emfRec(EMR_RESTOREDC, bI32(-1)),
		paintRec([]RectL{{6, 5, 10, 8}}),
		fillRec(10, []RectL{{5, 1, 8, 4}}),
		regionRecordAuto(EMR_INVERTRGN, 0, 0, 0, encodeTestRegion([]RectL{{0, 5, 4, 8}})),
		crdROP2(R2_COPYPEN),
		frameRec(11, []RectL{{4, 2, 5, 3}}),
	}

	opts := ParseOptions{Strict: false, Limits: Limits{MaxRegionRects: 2}, UnsupportedPolicy: UnsupportedIgnored}
	backdrop := image.NewRGBA(image.Rect(0, 0, 12, 10))
	crdPaint(backdrop, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	want := crdSnapshot(backdrop)
	regionOracleApply(want, regionA, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(c1), ink: true, rop: R2_COPYPEN})
	regionOracleApply(want, regionB, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(c2), ink: true, rop: R2_MASKPENNOT})
	regionOracleApply(want, []RectL{{6, 5, 10, 8}}, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(color.RGBA{255, 255, 255, 255}), ink: true, rop: R2_XORPEN})
	regionOracleApply(want, []RectL{{5, 1, 8, 4}}, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(c1), ink: true, rop: R2_XORPEN})
	regionOracleApply(want, []RectL{{0, 5, 4, 8}}, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, invert: true})
	regionOracleApply(want, []RectL{{4, 2, 5, 3}}, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(c2), ink: true, rop: R2_COPYPEN, frame: true, cx: 1, cy: 1})

	offset := int64(88)
	var diags []regionDiag
	for i, rec := range recs {
		if i == 7 || i == 8 || i == 9 {
			diags = append(diags, regionDiag{offset, i + 2, binary.LittleEndian.Uint32(rec[0:4])})
		}
		offset += int64(len(rec))
	}
	if diags[0].typ != EMR_FILLRGN || diags[1].typ != EMR_FRAMERGN || diags[2].typ != EMR_FRAMERGN {
		t.Fatalf("unexpected diagnostic records: %+v", diags)
	}

	data := crdBounds(buildEMF(recs...), 12, 10)
	// Validate 也执行严格预扫，因此语义非法的 RegionData 在这里同样被拒绝。
	if err := Validate(data, DefaultParseOptions()); err == nil {
		t.Fatal("Validate accepted overlapping RegionData")
	} else {
		regionNeedParseError(t, err, ErrInvalidEMF, diags[0].off, diags[0].idx, EMR_FILLRGN)
	}
	if _, err := ParseWithOptions(data, &recDevice{}, opts); err != nil {
		t.Fatalf("lenient parse: %v", err)
	}

	strictOpts := opts
	strictOpts.Strict = true
	strictOpts.UnsupportedPolicy = UnsupportedWarn
	if _, err := ParseWithOptions(data, &recDevice{}, strictOpts); err != nil {
		regionNeedParseError(t, err, ErrInvalidEMF, diags[0].off, diags[0].idx, EMR_FILLRGN)
	} else {
		t.Fatal("strict Parse accepted overlapping RegionData")
	}
	if err := Validate(data, strictOpts); err == nil {
		t.Fatal("strict Validate accepted overlapping RegionData")
	} else {
		regionNeedParseError(t, err, ErrInvalidEMF, diags[0].off, diags[0].idx, EMR_FILLRGN)
	}

	dev := NewRasterDevice(2048, 2048)
	e, err := ParseWithOptions(data, dev, opts)
	if err != nil {
		t.Fatalf("parse for playback: %v", err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("lenient Play: %v", err)
	}
	img, ok := dev.Image().(*image.RGBA)
	if !ok || img == nil {
		t.Fatalf("raster image = %T", dev.Image())
	}
	regionNeedDiags(t, e.Diagnostics(), diags)
	crdCheck(t, "mixed stream playback", img, want)

	first := e.Diagnostics()
	if err := e.Play(); err != nil {
		t.Fatalf("second Play: %v", err)
	}
	second := e.Diagnostics()
	if len(second) != 2*len(first) {
		t.Fatalf("diagnostics after replay=%d, want %d", len(second), 2*len(first))
	}
	if !reflect.DeepEqual(second[:len(first)], first) || !reflect.DeepEqual(second[len(first):], first) {
		t.Fatalf("replay did not append identical diagnostics: first=%+v second=%+v", first, second)
	}
	crdCheck(t, "deterministic replay", img, want)

	t.Run("strict Play reports frame resource error without partial output", func(t *testing.T) {
		recs := [][]byte{
			crdSolidBrush(10, 4, 44, 123),
			regionRecordAuto(EMR_FRAMERGN, 10, 1, 1, encodeTestRegion([]RectL{{1, 1, 10, 8}})),
			crdSelect(stockObjectFlag | 4),
			regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion([]RectL{{0, 0, 2, 2}})),
		}
		stream := crdBounds(buildEMF(recs...), 12, 10)
		render := NewRasterDevice(2048, 2048)
		strict := ParseOptions{Strict: true, Limits: Limits{MaxRegionRects: 2}, UnsupportedPolicy: UnsupportedFail}
		parsed, err := ParseWithOptions(stream, render, strict)
		if err != nil {
			t.Fatalf("strict structural Parse: %v", err)
		}
		err = parsed.Play()
		off := int64(88 + len(recs[0]))
		regionNeedParseError(t, err, ErrResourceLimit, off, 3, EMR_FRAMERGN)
		if len(parsed.Diagnostics()) != 0 {
			t.Fatalf("strict failure diagnostics: %+v", parsed.Diagnostics())
		}
		img, ok := render.Image().(*image.RGBA)
		if !ok || img == nil {
			t.Fatalf("raster image = %T", render.Image())
		}
		white := image.NewRGBA(image.Rect(0, 0, 12, 10))
		crdPaint(white, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		crdCheck(t, "strict resource failure must not draw later PAINT or partial frame", img, white)
	})
}
