package emf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"math"
	"reflect"
	"testing"
)

func stateTestAllTypes() []uint32 {
	return []uint32{
		EMR_SETWINDOWEXTEX, EMR_SETWINDOWORGEX, EMR_SETVIEWPORTEXTEX,
		EMR_SETVIEWPORTORGEX, EMR_SETBRUSHORGEX, EMR_SETMAPPERFLAGS,
		EMR_SETMAPMODE, EMR_SETBKMODE, EMR_SETPOLYFILLMODE, EMR_SETROP2,
		EMR_SETSTRETCHBLTMODE, EMR_SETTEXTALIGN, EMR_SETTEXTCOLOR,
		EMR_SETBKCOLOR, EMR_SCALEVIEWPORTEXTEX, EMR_SCALEWINDOWEXTEX,
		EMR_SETWORLDTRANSFORM, EMR_MODIFYWORLDTRANSFORM, EMR_SETARCDIRECTION,
		EMR_SETMITERLIMIT, EMR_SETICMMODE, EMR_SETLAYOUT,
		EMR_SETTEXTJUSTIFICATION,
	}
}

func stateTestFixedSizes() map[uint32]int {
	return map[uint32]int{
		EMR_SETMAPMODE: 12, EMR_SETBKMODE: 12, EMR_SETPOLYFILLMODE: 12,
		EMR_SETROP2: 12, EMR_SETSTRETCHBLTMODE: 12, EMR_SETTEXTALIGN: 12,
		EMR_SETMITERLIMIT: 12, EMR_SETMAPPERFLAGS: 12, EMR_SETLAYOUT: 12,
		EMR_SETICMMODE: 12, EMR_SETARCDIRECTION: 12,
		EMR_SETBKCOLOR: 12, EMR_SETTEXTCOLOR: 12,
		EMR_SETWINDOWEXTEX: 16, EMR_SETWINDOWORGEX: 16,
		EMR_SETVIEWPORTEXTEX: 16, EMR_SETVIEWPORTORGEX: 16,
		EMR_SETBRUSHORGEX: 16, EMR_SETTEXTJUSTIFICATION: 16,
		EMR_SCALEWINDOWEXTEX: 24, EMR_SCALEVIEWPORTEXTEX: 24,
		EMR_SETWORLDTRANSFORM: 32, EMR_MODIFYWORLDTRANSFORM: 36,
	}
}

func stateTestXFormBytes(x XForm) []byte {
	return bCat(bF32(x.M11), bF32(x.M12), bF32(x.M21), bF32(x.M22), bF32(x.Dx), bF32(x.Dy))
}

func stateTestScaleRec(typ uint32, xn, xd, yn, yd int32) []byte {
	return rawRec(typ, bCat(bI32(xn), bI32(xd), bI32(yn), bI32(yd)))
}

// stateTestValidRecord returns a well-formed record whose value differs from
// its fresh-DC target, so accepting a malformed variant would be observable.
func stateTestValidRecord(typ uint32) []byte {
	switch typ {
	case EMR_SETMAPMODE:
		return rawRec(typ, bU32(MM_ISOTROPIC))
	case EMR_SETBKMODE:
		return rawRec(typ, bU32(2))
	case EMR_SETPOLYFILLMODE:
		return rawRec(typ, bU32(WINDING))
	case EMR_SETROP2:
		return rawRec(typ, bU32(R2_XORPEN))
	case EMR_SETSTRETCHBLTMODE:
		return rawRec(typ, bU32(0x01020304))
	case EMR_SETTEXTALIGN:
		return rawRec(typ, bU32(0x0000011B))
	case EMR_SETMITERLIMIT:
		return rawRec(typ, bU32(math.Float32bits(2.5)))
	case EMR_SETMAPPERFLAGS:
		return rawRec(typ, bU32(0x11))
	case EMR_SETLAYOUT:
		return rawRec(typ, bU32(9))
	case EMR_SETICMMODE:
		return rawRec(typ, bU32(4))
	case EMR_SETARCDIRECTION:
		return rawRec(typ, bU32(AD_CLOCKWISE))
	case EMR_SETTEXTCOLOR:
		return rawRec(typ, []byte{0x12, 0x34, 0x56, 0})
	case EMR_SETBKCOLOR:
		return rawRec(typ, []byte{0xED, 0xCB, 0xA9, 0})
	case EMR_SETWINDOWEXTEX:
		return rawRec(typ, bCat(bI32(-321), bI32(math.MaxInt32)))
	case EMR_SETVIEWPORTEXTEX:
		return rawRec(typ, bCat(bI32(math.MinInt32), bI32(-765)))
	case EMR_SETWINDOWORGEX:
		return rawRec(typ, bCat(bI32(-111), bI32(222)))
	case EMR_SETVIEWPORTORGEX:
		return rawRec(typ, bCat(bI32(333), bI32(-444)))
	case EMR_SETBRUSHORGEX:
		return rawRec(typ, bCat(bI32(-555), bI32(666)))
	case EMR_SCALEWINDOWEXTEX:
		return stateTestScaleRec(typ, 7, 4, -3, 4)
	case EMR_SCALEVIEWPORTEXTEX:
		return stateTestScaleRec(typ, 7, 4, -3, 4)
	case EMR_SETWORLDTRANSFORM:
		return rawRec(typ, stateTestXFormBytes(XForm{M11: 1.5, M12: 0.25, M21: -0.5, M22: 2, Dx: -3.5, Dy: 7.25}))
	case EMR_MODIFYWORLDTRANSFORM:
		return rawRec(typ, bCat(stateTestXFormBytes(XForm{M11: 1.5, M22: 2, Dx: -3.5, Dy: 7.25}), bU32(4)))
	case EMR_SETTEXTJUSTIFICATION:
		return rawRec(typ, bCat(bI32(-123), bI32(-7)))
	}
	panic(fmt.Sprintf("stateTestValidRecord: unhandled type %d", typ))
}

func stateTestWire(t *testing.T, recs ...[]byte) (*EMF, *recDevice) {
	t.Helper()
	data := buildEMF(recs...)
	dev := &recDevice{}
	opts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail}
	e, err := ParseWithOptions(data, dev, opts)
	if err != nil {
		t.Fatalf("strict Parse: %v", err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("strict Play: %v", err)
	}
	if ds := e.Diagnostics(); len(ds) != 0 {
		t.Fatalf("strict diagnostics: %+v", ds)
	}
	return e, dev
}

func stateTestNoDraw(t *testing.T, dev *recDevice) {
	t.Helper()
	want := &recDevice{beginCalls: 1, endCalls: 1}
	if !reflect.DeepEqual(dev, want) {
		t.Fatalf("state-only stream invoked drawing callbacks: got %#v", dev)
	}
}

func stateTestPlayDirect(t *testing.T, e *EMF, recs ...[]byte) {
	t.Helper()
	e.dc.path.limit = e.opts.Limits.normalized().MaxPathPoints
	for _, rec := range recs {
		typ := binary.LittleEndian.Uint32(rec[0:4])
		if err := e.playRecord(typ, rec); err != nil {
			t.Fatalf("%s: %v", RecordName(typ), err)
		}
	}
	if ds := e.Diagnostics(); len(ds) != 0 {
		t.Fatalf("diagnostics: %+v", ds)
	}
}

// stateTestContinueDirect applies records during a non-strict playback that
// may already carry diagnostics for earlier rejected records.
func stateTestContinueDirect(t *testing.T, e *EMF, recs ...[]byte) {
	t.Helper()
	e.dc.path.limit = e.opts.Limits.normalized().MaxPathPoints
	for _, rec := range recs {
		typ := binary.LittleEndian.Uint32(rec[0:4])
		if err := e.playRecord(typ, rec); err != nil {
			t.Fatalf("%s: %v", RecordName(typ), err)
		}
	}
}

func stateTestExpectError(t *testing.T, err, kind error, off int64, idx int, typ uint32) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %v at offset %d index %d type %d", kind, off, idx, typ)
	}
	var pe *ParseError
	if !errors.As(err, &pe) || !errors.Is(err, kind) || pe.Offset != off ||
		pe.RecordIndex != idx || pe.RecordType != typ || pe.Msg == "" {
		t.Fatalf("error=%#v, want kind=%v offset=%d index=%d type=%d with message", err, kind, off, idx, typ)
	}
}

func stateTestExpectRejectedStream(t *testing.T, data, rec []byte, typ uint32, directKind error) {
	t.Helper()
	dev := &recDevice{}
	e, err := ParseWithOptions(data, dev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	if err == nil || e != nil {
		t.Fatalf("strict Parse accepted stream: e=%v err=%v", e != nil, err)
	}
	var pe *ParseError
	if !errors.As(err, &pe) || pe.Kind == nil || pe.Msg == "" || pe.Offset < 88 || pe.RecordIndex < 1 {
		t.Fatalf("strict Parse error=%#v, want positioned parse rejection", err)
	}

	direct := playHarness(ParseOptions{Strict: true})
	before := direct.dc.clone()
	direct.idx, direct.off = 9, 123
	err = direct.playRecord(typ, rec)
	stateTestExpectError(t, err, directKind, 123, 9, typ)
	if !regionDCEqual(direct.dc, before) || len(direct.Diagnostics()) != 0 {
		t.Fatal("direct strict rejection mutated state or emitted diagnostics")
	}
}

func TestStateRecordsWireRoundTrip(t *testing.T) {
	xf := XForm{M11: 1.5, M12: 0.25, M21: -0.5, M22: 2, Dx: -3.5, Dy: 7.25}
	cases := []struct {
		name  string
		recs  [][]byte
		check func(*testing.T, *deviceContext)
	}{
		{"SETMAPMODE", [][]byte{rawRec(EMR_SETMAPMODE, bU32(MM_ISOTROPIC))}, func(t *testing.T, dc *deviceContext) {
			if dc.mapMode != MM_ISOTROPIC {
				t.Fatalf("mapMode=%d", dc.mapMode)
			}
		}},
		{"SETBKMODE", [][]byte{rawRec(EMR_SETBKMODE, bU32(2))}, func(t *testing.T, dc *deviceContext) {
			if dc.bkMode != 2 {
				t.Fatalf("bkMode=%d", dc.bkMode)
			}
		}},
		{"SETPOLYFILLMODE", [][]byte{rawRec(EMR_SETPOLYFILLMODE, bU32(WINDING))}, func(t *testing.T, dc *deviceContext) {
			if dc.polyFillMode != WINDING {
				t.Fatalf("polyFillMode=%d", dc.polyFillMode)
			}
		}},
		{"SETROP2", [][]byte{rawRec(EMR_SETROP2, bU32(R2_XORPEN))}, func(t *testing.T, dc *deviceContext) {
			if dc.rop2 != R2_XORPEN {
				t.Fatalf("rop2=%d", dc.rop2)
			}
		}},
		{"SETSTRETCHBLTMODE", [][]byte{rawRec(EMR_SETSTRETCHBLTMODE, bU32(0x87654321))}, func(t *testing.T, dc *deviceContext) {
			if dc.stretchMode != 0x87654321 {
				t.Fatalf("stretchMode=%#x", dc.stretchMode)
			}
		}},
		{"SETTEXTALIGN", [][]byte{rawRec(EMR_SETTEXTALIGN, bU32(0x0000011B))}, func(t *testing.T, dc *deviceContext) {
			if dc.textAlign != 0x11B {
				t.Fatalf("textAlign=%#x", dc.textAlign)
			}
		}},
		{"SETMITERLIMIT", [][]byte{rawRec(EMR_SETMITERLIMIT, bU32(math.Float32bits(2.5)))}, func(t *testing.T, dc *deviceContext) {
			if dc.miterLimit != 2.5 {
				t.Fatalf("miterLimit=%v", dc.miterLimit)
			}
		}},
		{"SETMAPPERFLAGS", [][]byte{rawRec(EMR_SETMAPPERFLAGS, bU32(0x11))}, func(t *testing.T, dc *deviceContext) {
			if dc.mapperFlags != 0x11 {
				t.Fatalf("mapperFlags=%#x", dc.mapperFlags)
			}
		}},
		{"SETLAYOUT", [][]byte{rawRec(EMR_SETLAYOUT, bU32(9))}, func(t *testing.T, dc *deviceContext) {
			if dc.layout != 9 {
				t.Fatalf("layout=%#x", dc.layout)
			}
		}},
		{"SETICMMODE", [][]byte{rawRec(EMR_SETICMMODE, bU32(4))}, func(t *testing.T, dc *deviceContext) {
			if dc.icmMode != 4 {
				t.Fatalf("icmMode=%d", dc.icmMode)
			}
		}},
		{"SETARCDIRECTION", [][]byte{rawRec(EMR_SETARCDIRECTION, bU32(AD_CLOCKWISE))}, func(t *testing.T, dc *deviceContext) {
			if dc.arcDir != AD_CLOCKWISE {
				t.Fatalf("arcDir=%d", dc.arcDir)
			}
		}},
		{"SETTEXTCOLOR", [][]byte{rawRec(EMR_SETTEXTCOLOR, []byte{0x12, 0x34, 0x56, 0})}, func(t *testing.T, dc *deviceContext) {
			if dc.textColor != (ColorRef{Red: 0x12, Green: 0x34, Blue: 0x56}) {
				t.Fatalf("textColor=%+v", dc.textColor)
			}
			if dc.bkColor != (ColorRef{Red: 0xFF, Green: 0xFF, Blue: 0xFF}) {
				t.Fatalf("SETTEXTCOLOR changed bkColor=%+v", dc.bkColor)
			}
		}},
		{"SETBKCOLOR", [][]byte{rawRec(EMR_SETBKCOLOR, []byte{0xED, 0xCB, 0xA9, 0})}, func(t *testing.T, dc *deviceContext) {
			if dc.bkColor != (ColorRef{Red: 0xED, Green: 0xCB, Blue: 0xA9}) {
				t.Fatalf("bkColor=%+v", dc.bkColor)
			}
			if dc.textColor != (ColorRef{}) {
				t.Fatalf("SETBKCOLOR changed textColor=%+v", dc.textColor)
			}
		}},
		{"SETWINDOWEXTEX", [][]byte{rawRec(EMR_SETWINDOWEXTEX, bCat(bI32(-321), bI32(math.MaxInt32)))}, func(t *testing.T, dc *deviceContext) {
			if dc.windowExt != (SizeL{CX: -321, CY: math.MaxInt32}) {
				t.Fatalf("windowExt=%+v", dc.windowExt)
			}
		}},
		{"SETVIEWPORTEXTEX", [][]byte{rawRec(EMR_SETVIEWPORTEXTEX, bCat(bI32(math.MinInt32), bI32(-765)))}, func(t *testing.T, dc *deviceContext) {
			if dc.viewExt != (SizeL{CX: math.MinInt32, CY: -765}) {
				t.Fatalf("viewExt=%+v", dc.viewExt)
			}
		}},
		{"SETWINDOWORGEX", [][]byte{rawRec(EMR_SETWINDOWORGEX, bCat(bI32(-111), bI32(222)))}, func(t *testing.T, dc *deviceContext) {
			if dc.windowOrg != (PointL{X: -111, Y: 222}) {
				t.Fatalf("windowOrg=%+v", dc.windowOrg)
			}
		}},
		{"SETVIEWPORTORGEX", [][]byte{rawRec(EMR_SETVIEWPORTORGEX, bCat(bI32(333), bI32(-444)))}, func(t *testing.T, dc *deviceContext) {
			if dc.viewOrg != (PointL{X: 333, Y: -444}) {
				t.Fatalf("viewOrg=%+v", dc.viewOrg)
			}
		}},
		{"SETBRUSHORGEX", [][]byte{rawRec(EMR_SETBRUSHORGEX, bCat(bI32(-555), bI32(666)))}, func(t *testing.T, dc *deviceContext) {
			if dc.brushOrg != (PointL{X: -555, Y: 666}) {
				t.Fatalf("brushOrg=%+v", dc.brushOrg)
			}
		}},
		{"SCALEWINDOWEXTEX", [][]byte{
			rawRec(EMR_SETMAPMODE, bU32(MM_ANISOTROPIC)),
			rawRec(EMR_SETWINDOWEXTEX, bCat(bI32(30), bI32(-7))),
			stateTestScaleRec(EMR_SCALEWINDOWEXTEX, 7, 4, -3, 4),
		}, func(t *testing.T, dc *deviceContext) {
			if dc.windowExt != (SizeL{CX: 52, CY: 5}) || dc.viewExt != (SizeL{CX: 1, CY: 1}) {
				t.Fatalf("windowExt=%+v viewExt=%+v", dc.windowExt, dc.viewExt)
			}
		}},
		{"SCALEVIEWPORTEXTEX", [][]byte{
			rawRec(EMR_SETMAPMODE, bU32(MM_ISOTROPIC)),
			rawRec(EMR_SETVIEWPORTEXTEX, bCat(bI32(-100), bI32(15))),
			stateTestScaleRec(EMR_SCALEVIEWPORTEXTEX, 7, 4, -3, 4),
		}, func(t *testing.T, dc *deviceContext) {
			if dc.viewExt != (SizeL{CX: -175, CY: -11}) || dc.windowExt != (SizeL{CX: 1, CY: 1}) {
				t.Fatalf("windowExt=%+v viewExt=%+v", dc.windowExt, dc.viewExt)
			}
		}},
		{"SETWORLDTRANSFORM", [][]byte{rawRec(EMR_SETWORLDTRANSFORM, stateTestXFormBytes(xf))}, func(t *testing.T, dc *deviceContext) {
			if !dc.hasWorld || dc.world != xf {
				t.Fatalf("world=%+v hasWorld=%v", dc.world, dc.hasWorld)
			}
		}},
		{"MODIFYWORLDTRANSFORM", [][]byte{
			rawRec(EMR_SETWORLDTRANSFORM, stateTestXFormBytes(XForm{M11: 3, M22: 4, Dx: -1, Dy: -2})),
			rawRec(EMR_MODIFYWORLDTRANSFORM, bCat(stateTestXFormBytes(xf), bU32(4))),
		}, func(t *testing.T, dc *deviceContext) {
			if !dc.hasWorld || dc.world != xf {
				t.Fatalf("world=%+v hasWorld=%v", dc.world, dc.hasWorld)
			}
		}},
		{"SETTEXTJUSTIFICATION", [][]byte{rawRec(EMR_SETTEXTJUSTIFICATION, bCat(bI32(-123), bI32(-7)))}, func(t *testing.T, dc *deviceContext) {
			if dc.textBreakExtra != -123 || dc.textJustification != -7 {
				t.Fatalf("textBreakExtra=%d textJustification=%d", dc.textBreakExtra, dc.textJustification)
			}
		}},
	}
	if len(cases) != len(stateTestAllTypes()) {
		t.Fatalf("round-trip cases=%d, want %d", len(cases), len(stateTestAllTypes()))
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, dev := stateTestWire(t, tc.recs...)
			tc.check(t, &e.dc)
			stateTestNoDraw(t, dev)
		})
	}
}

func TestStateRecordsHardEnumsAndColors(t *testing.T) {
	type u32Case struct {
		typ    uint32
		name   string
		values []uint32
	}
	var rawCases []u32Case
	rawCases = append(rawCases,
		u32Case{EMR_SETMAPMODE, "MapMode", []uint32{0, 9, 10, math.MaxUint32}},
		u32Case{EMR_SETBKMODE, "BackgroundMode", []uint32{0, 3, math.MaxUint32}},
		u32Case{EMR_SETPOLYFILLMODE, "PolygonFillMode", []uint32{0, 3, math.MaxUint32}},
		u32Case{EMR_SETROP2, "BinaryRasterOperation", []uint32{0, 17, 18, math.MaxUint32}},
		u32Case{EMR_SETICMMODE, "ICMMode", []uint32{0, 5, 6, math.MaxUint32}},
		u32Case{EMR_SETARCDIRECTION, "ArcDirection", []uint32{0, 3, math.MaxUint32}},
	)
	for _, rc := range rawCases {
		for _, v := range rc.values {
			t.Run(fmt.Sprintf("%s/%d", rc.name, v), func(t *testing.T) {
				seed := stateTestValidRecord(rc.typ)
				bad := rawRec(rc.typ, bU32(v))
				stateTestHardRejection(t, rc.typ, [][]byte{seed}, bad)
			})
		}
	}
	// Reserved 0x01(PALETTEINDEX)/0x02(PALETTERGB)/0x10 为语料与参考渲染器接受的
	// 编码；其余未知值在改变任一颜色前被拒绝。
	for _, typ := range []uint32{EMR_SETTEXTCOLOR, EMR_SETBKCOLOR} {
		for _, reserved := range []byte{0x03, 0x0F, 0x11, 0x7F, 0x80, 0xFE, 0xFF} {
			t.Run(fmt.Sprintf("%s/Reserved%d", RecordName(typ), reserved), func(t *testing.T) {
				seed := stateTestValidRecord(typ)
				bad := rawRec(typ, []byte{0xFF, 0xFF, 0xFF, reserved})
				stateTestHardRejection(t, typ, [][]byte{seed}, bad)
			})
		}
	}
	for _, typ := range []uint32{EMR_SETTEXTCOLOR, EMR_SETBKCOLOR} {
		t.Run(RecordName(typ)+"/all-unknown-Reserved", func(t *testing.T) {
			e := playHarness(ParseOptions{Strict: true})
			seed := stateTestValidRecord(typ)
			stateTestPlayDirect(t, e, seed)
			before := e.dc.clone()
			e.idx, e.off = 7, 111
			for reserved := 1; reserved <= 255; reserved++ {
				if validColorRefReserved(byte(reserved)) {
					continue
				}
				bad := rawRec(typ, []byte{byte(reserved), 0x80, 0x40, byte(reserved)})
				err := e.playRecord(typ, bad)
				stateTestExpectError(t, err, ErrInvalidEMF, 111, 7, typ)
				if !regionDCEqual(e.dc, before) || len(e.Diagnostics()) != 0 {
					t.Fatalf("Reserved=%d mutated state or emitted diagnostics", reserved)
				}
			}
		})
		t.Run(RecordName(typ)+"/palette-colour-encodings-kept-raw", func(t *testing.T) {
			for _, encoding := range []uint8{0x01, 0x02, 0x10} {
				e := playHarness(ParseOptions{Strict: true})
				rec := rawRec(typ, []byte{0x05, 0x80, 0x40, encoding})
				if err := e.playRecord(typ, rec); err != nil {
					t.Fatalf("encoding=0x%02X err=%v", encoding, err)
				}
				// SET 时保留原始 ColorRef；调色板内容随后变化时由 resolveColor 解析。
				want := ColorRef{Red: 0x05, Green: 0x80, Blue: 0x40, Reserved: encoding}
				got := e.dc.textColor
				if typ == EMR_SETBKCOLOR {
					got = e.dc.bkColor
				}
				if got != want {
					t.Fatalf("encoding=0x%02X stored=%+v want %+v", encoding, got, want)
				}
				wantRGBA := color.RGBA{R: 0x05, G: 0x80, B: 0x40, A: 255}
				if encoding == 0x01 {
					// 未选调色板时索引使用系统默认调色板：[5] 为 DARK_MAGENTA。
					wantRGBA = color.RGBA{R: 128, G: 0, B: 128, A: 255}
				}
				if got := e.dc.resolveColor(got); got != wantRGBA {
					t.Fatalf("encoding=0x%02X resolved=%v want %v", encoding, got, wantRGBA)
				}
			}
		})
	}

	t.Run("valid enum bounds and colour octets", func(t *testing.T) {
		for mode := uint32(MM_TEXT); mode <= MM_ANISOTROPIC; mode++ {
			e, _ := stateTestWire(t, rawRec(EMR_SETMAPMODE, bU32(mode)))
			if e.dc.mapMode != mode {
				t.Fatalf("mapMode=%d, want %d", e.dc.mapMode, mode)
			}
		}
		for _, mode := range []uint32{1, 2} {
			e, _ := stateTestWire(t, rawRec(EMR_SETBKMODE, bU32(mode)))
			if e.dc.bkMode != mode {
				t.Fatalf("bkMode=%d", e.dc.bkMode)
			}
			e, _ = stateTestWire(t, rawRec(EMR_SETPOLYFILLMODE, bU32(mode)))
			if e.dc.polyFillMode != mode {
				t.Fatalf("polyFillMode=%d", e.dc.polyFillMode)
			}
			e, _ = stateTestWire(t, rawRec(EMR_SETARCDIRECTION, bU32(mode)))
			if e.dc.arcDir != mode {
				t.Fatalf("arcDir=%d", e.dc.arcDir)
			}
		}
		for mode := uint32(R2_BLACK); mode <= R2_WHITE; mode++ {
			e, _ := stateTestWire(t, rawRec(EMR_SETROP2, bU32(mode)))
			if e.dc.rop2 != mode {
				t.Fatalf("rop2=%d, want %d", e.dc.rop2, mode)
			}
		}
		for mode := uint32(1); mode <= 4; mode++ {
			e, _ := stateTestWire(t, rawRec(EMR_SETICMMODE, bU32(mode)))
			if e.dc.icmMode != mode {
				t.Fatalf("icmMode=%d, want %d", e.dc.icmMode, mode)
			}
		}
		for _, rgb := range [][3]byte{{0, 0, 0}, {255, 255, 255}, {255, 0, 128}} {
			for _, typ := range []uint32{EMR_SETTEXTCOLOR, EMR_SETBKCOLOR} {
				e, dev := stateTestWire(t, rawRec(typ, []byte{rgb[0], rgb[1], rgb[2], 0}))
				want := ColorRef{Red: rgb[0], Green: rgb[1], Blue: rgb[2]}
				if typ == EMR_SETTEXTCOLOR && e.dc.textColor != want {
					t.Fatalf("textColor=%+v, want %+v", e.dc.textColor, want)
				}
				if typ == EMR_SETBKCOLOR && e.dc.bkColor != want {
					t.Fatalf("bkColor=%+v, want %+v", e.dc.bkColor, want)
				}
				stateTestNoDraw(t, dev)
			}
		}
	})
}

// stateTestHardRejection checks direct strict/compat handling and a real
// strict stream whose prefix must survive a well-sized semantic rejection.
func stateTestHardRejection(t *testing.T, typ uint32, seeds [][]byte, bad []byte) {
	t.Helper()
	strict := playHarness(ParseOptions{Strict: true})
	stateTestPlayDirect(t, strict, seeds...)
	before := strict.dc.clone()
	strict.idx, strict.off = 7, 111
	err := strict.playRecord(typ, bad)
	stateTestExpectError(t, err, ErrInvalidEMF, 111, 7, typ)
	if !regionDCEqual(strict.dc, before) || len(strict.Diagnostics()) != 0 {
		t.Fatal("strict rejection mutated DC or emitted diagnostics")
	}

	lax := playHarness(ParseOptions{Strict: false})
	stateTestPlayDirect(t, lax, seeds...)
	lax.idx, lax.off = 7, 111
	if err := lax.playRecord(typ, bad); err != nil {
		t.Fatalf("compat rejection returned error: %v", err)
	}
	ds := lax.Diagnostics()
	if len(ds) != 1 || ds[0].Offset != 111 || ds[0].RecordIndex != 7 ||
		ds[0].RecordType != typ || ds[0].Message == "" || !regionDCEqual(lax.dc, before) {
		t.Fatalf("compat diagnostics=%+v state changed=%v", ds, !regionDCEqual(lax.dc, before))
	}
	// Compatibility playback continues with later valid records.
	stateTestContinueDirect(t, lax, seeds...)
	if ds2 := lax.Diagnostics(); len(ds2) != 1 || !regionDCEqual(lax.dc, before) {
		t.Fatalf("after compatible recovery diagnostics=%+v", ds2)
	}

	var prefix []byte
	for _, rec := range seeds {
		prefix = append(prefix, rec...)
	}
	badOff := int64(88 + len(prefix))
	badIdx := 2 + len(seeds)
	data := buildEMF(append(append([][]byte{}, seeds...), bad)...)
	dev := &recDevice{}
	e, err := ParseWithOptions(data, dev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	if err != nil {
		t.Fatalf("well-sized enum must pass structural Parse: %v", err)
	}
	err = e.Play()
	stateTestExpectError(t, err, ErrInvalidEMF, badOff, badIdx, typ)
	if len(e.Diagnostics()) != 0 || !regionDCEqual(e.dc, before) {
		t.Fatalf("strict stream changed prefix state or emitted diagnostics: %+v", e.Diagnostics())
	}
	stateTestNoDraw(t, dev)
}

func TestStateRecordsSoftValues(t *testing.T) {
	cases := []struct {
		name   string
		typ    uint32
		values []uint32
		get    func(*deviceContext) uint32
	}{
		{"SETSTRETCHBLTMODE", EMR_SETSTRETCHBLTMODE, []uint32{0, 1, 2, 3, 4, 5, 6, 8, 0x7FFFFFFF, 0xFFFFFFFF}, func(d *deviceContext) uint32 { return d.stretchMode }},
		{"SETTEXTALIGN", EMR_SETTEXTALIGN, []uint32{0, 1, 2, 3, 6, 8, 0x18, 0x19, 0x100, 0x80000000, 0xFFFFFFFF}, func(d *deviceContext) uint32 { return d.textAlign }},
		{"SETMAPPERFLAGS", EMR_SETMAPPERFLAGS, []uint32{0, 1, 2, 0x11, 0x80000000, 0xFFFFFFFF}, func(d *deviceContext) uint32 { return d.mapperFlags }},
		{"SETLAYOUT", EMR_SETLAYOUT, []uint32{0, 1, 8, 9, 0x80000001, 0xFFFFFFFF}, func(d *deviceContext) uint32 { return d.layout }},
	}
	for _, tc := range cases {
		for _, v := range tc.values {
			t.Run(fmt.Sprintf("%s/0x%08X", tc.name, v), func(t *testing.T) {
				e, dev := stateTestWire(t, rawRec(tc.typ, bU32(v)))
				if got := tc.get(&e.dc); got != v {
					t.Fatalf("stored %#x, want %#x", got, v)
				}
				stateTestNoDraw(t, dev)
			})
		}
	}
	miterBits := []uint32{
		0, 0x80000000, 0x3F800000, 0xBF800000, 0x7F7FFFFF, 0xFF7FFFFF,
		0x00000001, 0x80000001, 0x7F800000, 0xFF800000, 0x7FC00000,
		0x7FA00001, 0xFFFFFFFF,
	}
	for _, bits := range miterBits {
		t.Run(fmt.Sprintf("SETMITERLIMIT/0x%08X", bits), func(t *testing.T) {
			e, dev := stateTestWire(t, rawRec(EMR_SETMITERLIMIT, bU32(bits)))
			want := float64(math.Float32frombits(bits))
			if math.Float64bits(e.dc.miterLimit) != math.Float64bits(want) {
				t.Fatalf("miterLimit bits=%#x, want decoded FLOAT32 bits=%#x", math.Float64bits(e.dc.miterLimit), math.Float64bits(want))
			}
			if bits == 0x80000000 && !math.Signbit(e.dc.miterLimit) {
				t.Fatal("negative zero lost its sign")
			}
			stateTestNoDraw(t, dev)
		})
	}
	just := [][2]int32{{0, 0}, {1, 1}, {-1, -1}, {math.MinInt32, math.MaxInt32}, {math.MaxInt32, math.MinInt32}}
	for _, pair := range just {
		t.Run(fmt.Sprintf("SETTEXTJUSTIFICATION/%d/%d", pair[0], pair[1]), func(t *testing.T) {
			e, dev := stateTestWire(t, rawRec(EMR_SETTEXTJUSTIFICATION, bCat(bI32(pair[0]), bI32(pair[1]))))
			if e.dc.textBreakExtra != pair[0] || e.dc.textJustification != pair[1] {
				t.Fatalf("extra=%d justification=%d", e.dc.textBreakExtra, e.dc.textJustification)
			}
			stateTestNoDraw(t, dev)
		})
	}
}

func TestStateRecordsRejectFraming(t *testing.T) {
	types := stateTestAllTypes()
	sizes := stateTestFixedSizes()
	if len(sizes) != len(types) {
		t.Fatalf("size oracle has %d entries, want %d", len(sizes), len(types))
	}
	for _, typ := range types {
		t.Run(RecordName(typ), func(t *testing.T) {
			valid := stateTestValidRecord(typ)
			required := sizes[typ]
			if len(valid) != required || stateRecordFixedSize(typ) != required {
				t.Fatalf("valid=%d helper=%d oracle=%d", len(valid), stateRecordFixedSize(typ), required)
			}
			// Direct playback rejects every prefix of the fixed fields.
			for n := 0; n < required; n++ {
				e := playHarness(ParseOptions{Strict: true})
				before := e.dc.clone()
				e.idx, e.off = 9, 123
				err := e.playRecord(typ, valid[:n])
				if err == nil {
					t.Fatalf("short length %d accepted", n)
				}
				var pe *ParseError
				if !errors.As(err, &pe) || pe.Kind != ErrTruncated || pe.Offset != 123 ||
					pe.RecordIndex != 9 || pe.RecordType != typ || !regionDCEqual(e.dc, before) || len(e.Diagnostics()) != 0 {
					t.Fatalf("length %d: err=%#v stateChanged=%v", n, err, !regionDCEqual(e.dc, before))
				}
			}
			lax := playHarness(ParseOptions{Strict: false})
			before := lax.dc.clone()
			lax.idx, lax.off = 9, 123
			if err := lax.playRecord(typ, valid[:required-1]); err != nil {
				t.Fatalf("compat short returned %v", err)
			}
			if ds := lax.Diagnostics(); len(ds) != 1 || ds[0].RecordType != typ || ds[0].Offset != 123 ||
				ds[0].RecordIndex != 9 || ds[0].Message == "" || !regionDCEqual(lax.dc, before) {
				t.Fatalf("compat short diagnostics=%+v changed=%v", ds, !regionDCEqual(lax.dc, before))
			}

			// A larger declared Size may include ignored padding/tail bytes.
			clean := playHarness(ParseOptions{Strict: true})
			stateTestPlayDirect(t, clean, valid)
			padded := append(append([]byte(nil), valid...), 0xDE, 0xAD, 0xBE, 0xEF)
			binary.LittleEndian.PutUint32(padded[4:8], uint32(len(padded)))
			pe := playHarness(ParseOptions{Strict: true})
			stateTestContinueDirect(t, pe, padded)
			if !regionDCEqual(pe.dc, clean.dc) || len(pe.Diagnostics()) != 0 {
				t.Fatalf("declared padding stateChanged=%v diagnostics=%+v", !regionDCEqual(pe.dc, clean.dc), pe.Diagnostics())
			}
			wirePad, padDev := stateTestWire(t, padded)
			if !regionDCEqual(wirePad.dc, clean.dc) {
				t.Fatal("strict stream with declared padding changed state decoding")
			}
			stateTestNoDraw(t, padDev)

			// Direct callers supplying bytes beyond Size do not extend the record.
			extra := playHarness(ParseOptions{Strict: true})
			stateTestContinueDirect(t, extra, append(append([]byte(nil), valid...), 1, 2, 3, 4))
			if !regionDCEqual(extra.dc, clean.dc) {
				t.Fatal("direct caller tail changed state decoding")
			}

			backing := append([]byte(nil), valid...)
			backing = append(backing, 0, 0, 0, 0)
			invalid := []struct {
				declared uint32
				kind     error
			}{
				{0, ErrInvalidEMF}, {4, ErrInvalidEMF}, {8, ErrInvalidEMF}, {uint32(required - 4), ErrInvalidEMF},
				{uint32(required + 1), ErrInvalidEMF}, {uint32(required + 2), ErrInvalidEMF}, {uint32(required + 3), ErrInvalidEMF},
				{uint32(required + 8), ErrTruncated}, {uint32(required + 100), ErrTruncated}, {0xFFFFFFFC, ErrTruncated},
			}
			for _, ic := range invalid {
				rec := append([]byte(nil), backing...)
				binary.LittleEndian.PutUint32(rec[4:8], ic.declared)
				e := playHarness(ParseOptions{Strict: true})
				before := e.dc.clone()
				e.idx, e.off = 9, 123
				err := e.playRecord(typ, rec)
				stateTestExpectError(t, err, ic.kind, 123, 9, typ)
				if !regionDCEqual(e.dc, before) || len(e.Diagnostics()) != 0 {
					t.Fatalf("declared=%#x mutated state or emitted diagnostics", ic.declared)
				}

				stateTestExpectRejectedStream(t, buildEMF(rec), rec, typ, ic.kind)
			}

			// Direct compatibility emits a diagnostic and preserves state.
			for _, declared := range []uint32{uint32(required + 1), 0xFFFFFFFC} {
				rec := append([]byte(nil), backing...)
				binary.LittleEndian.PutUint32(rec[4:8], declared)
				lax := playHarness(ParseOptions{Strict: false})
				before := lax.dc.clone()
				lax.idx, lax.off = 9, 123
				if err := lax.playRecord(typ, rec); err != nil {
					t.Fatalf("compat declared=%#x err=%v", declared, err)
				}
				if ds := lax.Diagnostics(); len(ds) != 1 || ds[0].RecordType != typ || ds[0].Message == "" ||
					!regionDCEqual(lax.dc, before) {
					t.Fatalf("compat declared=%#x diagnostics=%+v changed=%v", declared, ds, !regionDCEqual(lax.dc, before))
				}
			}

			// Structural scanner behavior for real streams in both modes.
			// The clean stream is checked first, then an unaligned Size is
			// rejected structurally before any handler can run.
			_, cleanDev := stateTestWire(t, valid)
			stateTestNoDraw(t, cleanDev)
			corrupt := append([]byte(nil), backing...)
			binary.LittleEndian.PutUint32(corrupt[4:8], uint32(required+1))
			dev := &recDevice{}
			if _, err := ParseWithOptions(buildEMF(corrupt), dev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored}); err == nil {
				t.Fatal("strict scan accepted unaligned record")
			} else {
				var pe *ParseError
				if !errors.As(err, &pe) || pe.Kind != ErrInvalidEMF || pe.Offset != 88 || pe.RecordIndex != 1 || pe.RecordType != typ || pe.Msg == "" {
					t.Fatalf("scan corrupt error=%#v", err)
				}
				if has, ok := minRecordSize[typ]; ok && required < int(has) {
					t.Fatalf("minimum table=%d exceeds handler width=%d", has, required)
				}
			}

			prefix := rawRec(EMR_SETTEXTCOLOR, []byte{1, 2, 3, 0})
			after := rawRec(EMR_SETBKCOLOR, []byte{9, 8, 7, 0})
			data := buildEMF(prefix, corrupt, after)
			laxOpts := ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedIgnored}
			laxDev := &recDevice{}
			le, err := ParseWithOptions(data, laxDev, laxOpts)
			if err != nil {
				t.Fatalf("compat Parse: %v", err)
			}
			if err := le.Play(); err != nil {
				t.Fatalf("compat Play: %v", err)
			}
			expected := playHarness(laxOpts)
			stateTestPlayDirect(t, expected, prefix)
			if !regionDCEqual(le.dc, expected.dc) || len(le.Diagnostics()) != 0 {
				t.Fatalf("compat structural stop state=%+v diagnostics=%+v", le.dc, le.Diagnostics())
			}
			stateTestNoDraw(t, laxDev)
		})
	}

	t.Run("unknown state type", func(t *testing.T) {
		typ := uint32(EMR_SETCOLORADJUSTMENT)
		rec := rawRec(typ, make([]byte, 24))
		for _, strict := range []bool{true, false} {
			e := playHarness(ParseOptions{Strict: strict})
			before := e.dc.clone()
			e.idx, e.off = 3, 77
			err := e.playStateRecord(typ, rec)
			if strict {
				stateTestExpectError(t, err, ErrInvalidEMF, 77, 3, typ)
				if len(e.Diagnostics()) != 0 || !regionDCEqual(e.dc, before) {
					t.Fatal("unknown state changed DC or emitted strict diagnostics")
				}
			} else if err != nil || len(e.Diagnostics()) != 1 || !regionDCEqual(e.dc, before) {
				t.Fatalf("compat unknown err=%v diagnostics=%+v stateChanged=%v", err, e.Diagnostics(), !regionDCEqual(e.dc, before))
			}
		}
	})
}
