package emf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"reflect"
	"strings"
	"testing"
)

func objTContext(strict bool, policy UnsupportedPolicy, limits Limits) *EMF {
	e := playHarness(ParseOptions{Strict: strict, UnsupportedPolicy: policy, Limits: limits})
	e.dc.path.limit = e.opts.Limits.normalized().MaxPathPoints
	return e
}

func objTInvoke(e *EMF, rec []byte) error {
	e.idx, e.off = 9, 123
	return e.playRecord(binary.LittleEndian.Uint32(rec[:4]), rec)
}

func objTSeed(t *testing.T, e *EMF, rec []byte) {
	t.Helper()
	if err := objTInvoke(e, rec); err != nil {
		t.Fatalf("seed %s: %v", RecordName(binary.LittleEndian.Uint32(rec[:4])), err)
	}
	if ds := e.Diagnostics(); len(ds) != 0 {
		t.Fatalf("seed diagnostics: %+v", ds)
	}
}

func objTNoCallbacks(t *testing.T, e *EMF) {
	t.Helper()
	if got := e.dev.(*recDevice); !reflect.DeepEqual(got, &recDevice{}) {
		t.Fatalf("object-table record invoked device callbacks: %#v", got)
	}
}

func objTExpectedFramingError(t *testing.T, e *EMF, before deviceContext, rec []byte, kind error) {
	t.Helper()
	typ := binary.LittleEndian.Uint32(rec[:4])
	e.idx, e.off = 9, 123
	err := e.playRecord(typ, rec)
	if e.opts.Strict {
		stateTestExpectError(t, err, kind, 123, 9, typ)
		pe, ok := err.(*ParseError)
		if !ok || !strings.Contains(pe.Msg, RecordName(typ)+" record ") {
			t.Fatalf("framing error = %#v, want object-table diagnostic", err)
		}
	} else if err != nil || len(e.Diagnostics()) != 0 {
		t.Fatalf("compat framing: err=%v diagnostics=%+v", err, e.Diagnostics())
	}
	if !regionDCEqual(e.dc.clone(), before) {
		t.Fatalf("rejected Size %d changed DC state", binary.LittleEndian.Uint32(rec[4:8]))
	}
	for h, obj := range before.objects {
		if next, ok := e.dc.objects[h]; !ok || next != obj {
			t.Fatalf("rejected Size %d changed installed object at handle %d", binary.LittleEndian.Uint32(rec[4:8]), h)
		}
	}
	objTNoCallbacks(t, e)
}

func objTExpectRejected(t *testing.T, e *EMF, before deviceContext, rec []byte, kind error, strict, diagnose bool) {
	t.Helper()
	typ := binary.LittleEndian.Uint32(rec[:4])
	err := objTInvoke(e, rec)
	ds := e.Diagnostics()
	if strict {
		stateTestExpectError(t, err, kind, 123, 9, typ)
		if len(ds) != 0 {
			t.Fatalf("strict rejection diagnostics: %+v", ds)
		}
	} else {
		if err != nil {
			t.Fatalf("compat rejection returned %v", err)
		}
		if diagnose {
			if len(ds) != 1 || ds[0].Offset != 123 || ds[0].RecordIndex != 9 || ds[0].RecordType != typ || ds[0].Message == "" {
				t.Fatalf("compat diagnostics = %+v, want one located message for %s", ds, RecordName(typ))
			}
		} else if len(ds) != 0 {
			t.Fatalf("compat rejection diagnostics: %+v", ds)
		}
	}
	if !regionDCEqual(e.dc.clone(), before) {
		t.Fatalf("%s rejection changed live DC, object map, handles or selection", RecordName(typ))
	}
	objTNoCallbacks(t, e)
}

func objTColor(r, g, b, reserved byte) ColorRef {
	return ColorRef{Red: r, Green: g, Blue: b, Reserved: reserved}
}

func objTBrushRec(ih, style uint32, color ColorRef, hatch uint32) []byte {
	return rawRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(ih), bU32(style), bU32(uint32(color.Red)|uint32(color.Green)<<8|uint32(color.Blue)<<16|uint32(color.Reserved)<<24), bU32(hatch)))
}

func objTPenRec(ih, style, width, widthY uint32, color ColorRef) []byte {
	return rawRec(EMR_CREATEPEN, bCat(bU32(ih), bU32(style), bU32(width), bU32(widthY), bU32(uint32(color.Red)|uint32(color.Green)<<8|uint32(color.Blue)<<16|uint32(color.Reserved)<<24)))
}

func objTSelectRec(ih uint32) []byte { return rawRec(EMR_SELECTOBJECT, bU32(ih)) }
func objTDeleteRec(ih uint32) []byte { return rawRec(EMR_DELETEOBJECT, bU32(ih)) }

func objTSeedObject(t *testing.T, e *EMF, ih uint32, obj gdiObject) {
	t.Helper()
	if err := e.dc.createObject(ih, obj, e.opts.Limits.normalized().MaxObjects); err != nil {
		t.Fatalf("seed object %d: %v", ih, err)
	}
}

func objTAssertDefaultBrush(t *testing.T, got *brushObj) {
	t.Helper()
	want := stockBrush(0)
	if !reflect.DeepEqual(got, want) || got.brush.Style != BS_SOLID || got.brush.Color != objTColor(255, 255, 255, 255) {
		t.Fatalf("default brush = %#v, want local opaque-white solid approximation", got)
	}
}

func objTAssertDefaultPen(t *testing.T, got *penObj) {
	t.Helper()
	if !reflect.DeepEqual(got, stockPen(7)) || got.width != 1 || got.style != PS_SOLID || got.color != (ColorRef{}) {
		t.Fatalf("default pen = %#v, want local opaque-black 1-unit solid pen", got)
	}
}

func objTFramingRec(typ uint32) []byte {
	switch typ {
	case EMR_CREATEBRUSHINDIRECT:
		return objTBrushRec(17, BS_SOLID, objTColor(0x12, 0x34, 0x56, 0), 0x11223344)
	case EMR_CREATEPEN:
		return objTPenRec(17, PS_GEOMETRIC|PS_DASH|PS_ENDCAP_SQUARE|PS_JOIN_BEVEL, 4, 0xDEADBEEF, objTColor(0x21, 0x43, 0x65, 0))
	case EMR_SELECTOBJECT:
		return objTSelectRec(17)
	case EMR_DELETEOBJECT:
		return objTDeleteRec(17)
	}
	return nil
}

func objTSeedForRecord(t *testing.T, e *EMF, typ uint32) {
	t.Helper()
	if typ == EMR_CREATEPEN {
		// A valid pen at the same handle verifies that a rejected creation does
		// not truncate or replace a previously installed pen.
		objTSeed(t, e, objTPenRec(17, PS_GEOMETRIC|PS_DASH, 7, 0, objTColor(1, 2, 3, 0)))
		objTSeed(t, e, objTSelectRec(17))
		return
	}
	if typ == EMR_SELECTOBJECT || typ == EMR_DELETEOBJECT {
		objTSeed(t, e, objTBrushRec(17, BS_SOLID, objTColor(1, 2, 3, 0), 0))
		objTSeed(t, e, objTSelectRec(17))
	}
}

func objTDeclare(rec []byte, size uint32) []byte {
	out := append([]byte(nil), rec...)
	binary.LittleEndian.PutUint32(out[4:8], size)
	return out
}

func TestObjectTableRecordsFraming(t *testing.T) {
	for _, typ := range []uint32{EMR_CREATEBRUSHINDIRECT, EMR_CREATEPEN, EMR_SELECTOBJECT, EMR_DELETEOBJECT} {
		t.Run(RecordName(typ), func(t *testing.T) {
			required := map[uint32]int{EMR_CREATEBRUSHINDIRECT: 24, EMR_CREATEPEN: 28, EMR_SELECTOBJECT: 12, EMR_DELETEOBJECT: 12}[typ]
			if got := objectRecordSize(typ); got != required {
				t.Fatalf("objectRecordSize = %d, want %d", got, required)
			}
			valid := objTFramingRec(typ)
			if len(valid) != required {
				t.Fatalf("fixture length = %d, want %d", len(valid), required)
			}
			for _, strict := range []bool{true, false} {
				e := objTContext(strict, UnsupportedFail, Limits{})
				objTSeedForRecord(t, e, typ)
				before := e.dc.clone()
				extra := append(append([]byte(nil), valid...), 0xDE, 0xAD, 0xBE, 0xEF)
				if err := objTInvoke(e, extra); err != nil || len(e.Diagnostics()) != 0 {
					t.Fatalf("undeclared trailing bytes: err=%v diagnostics=%+v", err, e.Diagnostics())
				}
				switch typ {
				case EMR_CREATEBRUSHINDIRECT:
					got, ok := e.dc.objects[17].(*brushObj)
					if !ok || got == nil || got.brush != (LogBrush{BS_SOLID, objTColor(0x12, 0x34, 0x56, 0), 0x11223344}) || got.pattern != nil {
						t.Fatalf("created solid brush = %#v", e.dc.objects[17])
					}
					if e.dc.brush == gdiObject(got) {
						t.Fatal("brush creation implicitly selected the new object")
					}
					objTAssertDefaultBrush(t, e.dc.brush)
				case EMR_CREATEPEN:
					got, ok := e.dc.objects[17].(*penObj)
					if !ok || got == nil || got.width != 4 || got.style != PS_GEOMETRIC|PS_DASH|PS_ENDCAP_SQUARE|PS_JOIN_BEVEL || got.color != objTColor(0x21, 0x43, 0x65, 0) || got.extended {
						t.Fatalf("replacement pen = %#v", e.dc.objects[17])
					}
					// The existing selection remains the old object of identity 17
					// (this is a finite private model), not an implicit new selection.
					if e.dc.pen == got || e.dc.pen.width != 7 || e.dc.pen.style != PS_GEOMETRIC|PS_DASH {
						t.Fatalf("replacement pen unexpectedly changed existing selection: %#v", e.dc.pen)
					}
				case EMR_SELECTOBJECT:
					if !regionDCEqual(e.dc.clone(), before) || e.dc.brush != e.dc.objects[17] {
						t.Fatal("valid select did not retain the selected object by identity")
					}
				case EMR_DELETEOBJECT:
					if _, ok := e.dc.objects[17]; ok || e.dc.nextHandle != 17 {
						t.Fatalf("delete table/nextHandle: present=%v next=%d", ok, e.dc.nextHandle)
					}
					objTAssertDefaultBrush(t, e.dc.brush)
				}
				objTNoCallbacks(t, e)
			}

			bad := []struct {
				name string
				rec  []byte
				kind error
			}{
				{"short-by-one", valid[:required-1], ErrTruncated},
				{"short-by-four", valid[:required-4], ErrTruncated},
				{"declared-zero", objTDeclare(valid, 0), ErrInvalidEMF},
				{"declared-fixed-minus-one", objTDeclare(valid, uint32(required-1)), ErrInvalidEMF},
				{"declared-fixed-minus-two", objTDeclare(valid, uint32(required-2)), ErrInvalidEMF},
				{"declared-fixed-minus-four", objTDeclare(valid, uint32(required-4)), ErrInvalidEMF},
				{"declared-unaligned-plus-one", objTDeclare(valid, uint32(required+1)), ErrInvalidEMF},
				{"declared-unaligned-plus-two", objTDeclare(valid, uint32(required+2)), ErrInvalidEMF},
				{"declared-unaligned-plus-three", objTDeclare(valid, uint32(required+3)), ErrInvalidEMF},
				{"declared-overrun-by-four", objTDeclare(valid, uint32(required+4)), ErrTruncated},
				{"declared-overrun-by-eight", objTDeclare(valid, uint32(required+8)), ErrTruncated},
				{"declared-overrun-by-max-aligned", objTDeclare(valid, 0xFFFFFFFC), ErrTruncated},
				{"extra-aligned-declared-zero-data", objTDeclare(append(append([]byte(nil), valid...), 0, 0, 0, 0), uint32(required+4)), ErrInvalidEMF},
				{"extra-aligned-declared-nonzero-data", objTDeclare(append(append([]byte(nil), valid...), 0xDE, 0xAD, 0xBE, 0xEF), uint32(required+4)), ErrInvalidEMF},
			}
			for _, tc := range bad {
				for _, strict := range []bool{true, false} {
					mode := "compat"
					if strict {
						mode = "strict"
					}
					t.Run(tc.name+"/"+mode, func(t *testing.T) {
						e := objTContext(strict, UnsupportedFail, Limits{})
						objTSeedForRecord(t, e, typ)
						before := e.dc.clone()
						objTExpectRejected(t, e, before, tc.rec, tc.kind, strict, true)
					})
				}
			}
		})
	}

	for _, strict := range []bool{true, false} {
		e := objTContext(strict, UnsupportedIgnored, Limits{})
		objTSeed(t, e, objTBrushRec(17, BS_SOLID, objTColor(7, 8, 9, 0), 0))
		before := e.dc.clone()
		typ := uint32(0x12345678)
		err := e.playObjectRecord(typ, rawRec(typ, bU32(17)))
		if strict {
			stateTestExpectError(t, err, ErrInvalidEMF, 123, 9, typ)
		} else if err != nil || len(e.Diagnostics()) != 1 || e.Diagnostics()[0].RecordType != typ || e.Diagnostics()[0].Offset != 123 || e.Diagnostics()[0].RecordIndex != 9 {
			t.Fatalf("defensive unknown type in compatibility mode: err=%v diagnostics=%+v", err, e.Diagnostics())
		}
		if !regionDCEqual(e.dc.clone(), before) {
			t.Fatal("unknown object table record changed state")
		}
	}
}

func TestCreateBrushIndirectFields(t *testing.T) {
	type brushCase struct {
		name string
		obj  LogBrush
	}
	cases := []brushCase{
		{"solid-zero-reserved", LogBrush{BS_SOLID, objTColor(0x12, 0x34, 0x56, 0), 0}},
		{"solid-reserved-0x01-palette-index", LogBrush{BS_SOLID, objTColor(0x12, 0x34, 0x56, 0x01), 0}},
		{"hatched-reserved-0x02-palette-rgb", LogBrush{BS_HATCHED, objTColor(0x12, 0x34, 0x56, 0x02), HS_SOLIDTEXTCLR}},
		{"solid-reserved-0x10-direct", LogBrush{BS_SOLID, objTColor(0x03, 0x00, 0xFF, 0x10), 0}},
		{"solid-ignores-hatch-bits", LogBrush{BS_SOLID, objTColor(0xFE, 0xDC, 0xBA, 0), 0xFFFFFFFF}},
		{"null-or-hollow-retains-color-reserved-and-hatch", LogBrush{BS_HOLLOW, objTColor(0xFE, 0xDC, 0xBA, 0xFF), 0xDEADBEEF}},
	}
	for hatch := uint32(0); hatch <= HS_DITHEREDBKCLR; hatch++ {
		cases = append(cases, brushCase{fmt.Sprintf("hatched-%d", hatch), LogBrush{BS_HATCHED, objTColor(0xA1, 0xB2, 0xC3, 0), hatch}})
	}
	for _, strict := range []bool{true, false} {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				e := objTContext(strict, UnsupportedFail, Limits{})
				objTSeed(t, e, objTBrushRec(17, BS_SOLID, objTColor(0xA1, 0xB2, 0xC3, 0), 0))
				rec := objTBrushRec(23, tc.obj.Style, tc.obj.Color, tc.obj.Hatch)
				if err := objTInvoke(e, rec); err != nil || len(e.Diagnostics()) != 0 {
					t.Fatalf("err=%v diagnostics=%+v", err, e.Diagnostics())
				}
				obj, ok := e.dc.objects[23].(*brushObj)
				if !ok || obj == nil || obj.brush != tc.obj || obj.pattern != nil {
					t.Fatalf("stored brush = %#v, want %#v with no decoded pattern", e.dc.objects[23], tc.obj)
				}
				if e.dc.nextHandle != 23 {
					t.Fatalf("nextHandle = %d, want 23", e.dc.nextHandle)
				}
				// Creation neither replaces the existing handle nor implicitly selects.
				if e.dc.objects[17].(*brushObj).brush.Style != BS_SOLID || e.dc.objects[17].(*brushObj).brush.Color.Red != 0xA1 {
					t.Fatal("creation overwrote an unrelated existing handle")
				}
				objTAssertDefaultBrush(t, e.dc.brush)
				if e.dc.brushColor() != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
					t.Fatalf("unselected brush changed effective fill color: %#v", e.dc.brushColor())
				}
				objTNoCallbacks(t, e)
			})
		}
	}

	e := objTContext(true, UnsupportedFail, Limits{})
	hatched := objTBrushRec(17, BS_HATCHED, objTColor(0x10, 0x20, 0x30, 0), HS_DITHEREDBKCLR)
	objTSeed(t, e, hatched)
	objTSeed(t, e, objTSelectRec(17))
	if e.dc.brush.brush.Hatch != HS_DITHEREDBKCLR || e.dc.brush.pattern != nil || e.dc.brushColor() != (color.RGBA{R: 0x10, G: 0x20, B: 0x30, A: 255}) {
		t.Fatalf("hatched brush selection lost fields or changed foreground approximation: %#v", e.dc.brush)
	}

	bad := []struct {
		name   string
		rec    []byte
		compat bool
	}{
		{"solid-reserved-0x80", objTBrushRec(17, BS_SOLID, objTColor(9, 8, 7, 0x80), 0), true},
		{"solid-reserved-0xFF", objTBrushRec(17, BS_SOLID, objTColor(9, 8, 7, 0xFF), 0), true},
		{"solid-reserved-0x03", objTBrushRec(17, BS_SOLID, objTColor(9, 8, 7, 0x03), 0), true},
		{"hatched-reserved-0x80", objTBrushRec(17, BS_HATCHED, objTColor(9, 8, 7, 0x80), 0), true},
		{"hatched-reserved-0xFF", objTBrushRec(17, BS_HATCHED, objTColor(9, 8, 7, 0xFF), HS_SOLIDCLR), true},
		{"hatch-12", objTBrushRec(17, BS_HATCHED, objTColor(9, 8, 7, 0), 12), true},
		{"hatch-max", objTBrushRec(17, BS_HATCHED, objTColor(9, 8, 7, 0), 0xFFFFFFFF), true},
		{"pattern-style", objTBrushRec(17, BS_PATTERN, objTColor(9, 8, 7, 0), 0), true},
		{"dibpattern-style", objTBrushRec(17, BS_DIBPATTERN, objTColor(9, 8, 7, 0), 0), true},
		{"dibpatternpt-style", objTBrushRec(17, BS_DIBPATTERNPT, objTColor(9, 8, 7, 0), 0), true},
		{"undefined-style", objTBrushRec(17, 0x10000, objTColor(9, 8, 7, 0), 0), true},
	}
	for _, strict := range []bool{true, false} {
		for _, tc := range bad {
			mode := "compat"
			if strict {
				mode = "strict"
			}
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				e := objTContext(strict, UnsupportedFail, Limits{})
				objTSeed(t, e, objTBrushRec(17, BS_SOLID, objTColor(1, 2, 3, 0), 0))
				objTSeed(t, e, objTSelectRec(17))
				old := e.dc.brush
				before := e.dc.clone()
				objTExpectRejected(t, e, before, tc.rec, ErrInvalidEMF, strict, true)
				if e.dc.brush != old || old.brush.Color != objTColor(1, 2, 3, 0) {
					t.Fatal("rejected brush creation replaced or mutated the selected object")
				}
			})
		}
	}
}

func TestCreatePenFields(t *testing.T) {
	type penCase struct {
		name string
		obj  penObj
	}
	w := func(raw uint32) float64 { return float64(raw) }
	cases := []penCase{
		{"cosmetic-solid-width-1", penObj{width: 1, style: PS_SOLID, color: objTColor(0x11, 0x22, 0x33, 0)}},
		{"cosmetic-dot-width-1-with-flags", penObj{width: 1, style: PS_DOT | PS_ENDCAP_SQUARE | PS_JOIN_BEVEL, color: objTColor(0x41, 0x42, 0x43, 0)}},
		{"cosmetic-dash-width-1-with-flags", penObj{width: 1, style: PS_DASH | PS_ENDCAP_FLAT | PS_JOIN_MITER, color: objTColor(0x51, 0x52, 0x53, 0)}},
		{"cosmetic-alternate-width-1", penObj{width: 1, style: PS_ALTERNATE, color: objTColor(0x61, 0x62, 0x63, 0)}},
		{"cosmetic-palette-index", penObj{width: 1, style: PS_SOLID, color: objTColor(0x05, 0x00, 0x00, 0x01)}},
		{"geometric-palette-rgb", penObj{width: w(3), style: PS_GEOMETRIC | PS_SOLID, color: objTColor(0x12, 0x34, 0x56, 0x02)}},
		{"cosmetic-null-width-1", penObj{width: 1, style: PS_NULL, color: objTColor(0x71, 0x72, 0x73, 0)}},
		// 装饰笔 Width 不再被忽略：真实 GDI 与参考渲染器都按它画出相应粗细的线。
		// 仅 width=0 按 1 个逻辑单位处理（由 penWidth 回落），其余按原始 u32 保留。
		{"cosmetic-solid-width-0", penObj{width: w(0), style: PS_SOLID, color: objTColor(9, 8, 7, 0)}},
		{"cosmetic-null-width-0", penObj{width: w(0), style: PS_NULL, color: objTColor(9, 8, 7, 0)}},
		{"cosmetic-solid-width-2", penObj{width: w(2), style: PS_SOLID, color: objTColor(9, 8, 7, 0)}},
		{"cosmetic-null-width-2", penObj{width: w(2), style: PS_NULL, color: objTColor(9, 8, 7, 0)}},
		{"cosmetic-solid-width-0x80000001", penObj{width: w(0x80000001), style: PS_SOLID, color: objTColor(9, 8, 7, 0)}},
		{"cosmetic-null-width-0x80000001", penObj{width: w(0x80000001), style: PS_NULL, color: objTColor(9, 8, 7, 0)}},
		{"cosmetic-solid-width-0xffffffff", penObj{width: w(0xFFFFFFFF), style: PS_SOLID, color: objTColor(9, 8, 7, 0)}},
		{"cosmetic-null-width-0xffffffff", penObj{width: w(0xFFFFFFFF), style: PS_NULL, color: objTColor(9, 8, 7, 0)}},
		{"cosmetic-dash-cap-flags-width-0", penObj{width: w(0), style: PS_DASH | PS_ENDCAP_SQUARE, color: objTColor(9, 8, 7, 0)}},
		{"geometric-zero-width", penObj{width: w(0), style: PS_GEOMETRIC | PS_SOLID, color: objTColor(0x12, 0x34, 0x56, 0)}},
		{"geometric-width-1", penObj{width: w(1), style: PS_GEOMETRIC | PS_SOLID, color: objTColor(0x12, 0x34, 0x56, 0)}},
		{"geometric-width-4", penObj{width: w(4), style: PS_GEOMETRIC | PS_DASH | PS_ENDCAP_SQUARE | PS_JOIN_BEVEL, color: objTColor(0x21, 0x43, 0x65, 0)}},
		{"geometric-high-bit-width", penObj{width: w(0x80000000), style: PS_GEOMETRIC | PS_SOLID, color: objTColor(0x12, 0x34, 0x56, 0)}},
		{"geometric-max-u32-width", penObj{width: w(0xFFFFFFFF), style: PS_GEOMETRIC | PS_DOT, color: objTColor(0x12, 0x34, 0x56, 0)}},
		{"geometric-null-width-4", penObj{width: w(4), style: PS_GEOMETRIC | PS_NULL, color: objTColor(0x81, 0x82, 0x83, 0)}},
	}
	for _, strict := range []bool{true, false} {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				e := objTContext(strict, UnsupportedFail, Limits{})
				objTSeed(t, e, objTBrushRec(17, BS_SOLID, objTColor(0xA1, 0xB2, 0xC3, 0), 0))
				// Both arbitrary signed-bit patterns in Width.y MUST be ignored.
				rec := objTPenRec(23, tc.obj.style, uint32(tc.obj.width), 0xDEADBEEF, tc.obj.color)
				if err := objTInvoke(e, rec); err != nil || len(e.Diagnostics()) != 0 {
					t.Fatalf("err=%v diagnostics=%+v", err, e.Diagnostics())
				}
				obj, ok := e.dc.objects[23].(*penObj)
				if !ok || obj == nil || !reflect.DeepEqual(*obj, tc.obj) {
					t.Fatalf("stored pen = %#v, want %#v", e.dc.objects[23], tc.obj)
				}
				if obj != nil && (obj.extended || obj.brushStyle != 0 || obj.hatch != 0 || obj.styleEntries != nil || obj.pattern != nil) {
					t.Fatalf("CREATEPEN acquired extended-pen fields: %#v", *obj)
				}
				if e.dc.nextHandle != 23 {
					t.Fatalf("nextHandle = %d, want 23", e.dc.nextHandle)
				}
				objTAssertDefaultPen(t, e.dc.pen)
				if e.dc.objects[17].(*brushObj).brush.Color != objTColor(0xA1, 0xB2, 0xC3, 0) {
					t.Fatal("pen creation mutated an existing brush")
				}
				objTNoCallbacks(t, e)
			})
		}
	}

	var bad []struct {
		name string
		rec  []byte
	}
	endColor := objTColor(9, 8, 7, 0)
	bad = append(bad,
		struct {
			name string
			rec  []byte
		}{"geometric-alternate-width-1", objTPenRec(17, PS_GEOMETRIC|PS_ALTERNATE, 1, 0, endColor)},
		struct {
			name string
			rec  []byte
		}{"reserved-0x03", objTPenRec(17, PS_GEOMETRIC|PS_SOLID, 3, 0, objTColor(9, 8, 7, 0x03))},
		struct {
			name string
			rec  []byte
		}{"reserved-0x80", objTPenRec(17, PS_GEOMETRIC|PS_SOLID, 3, 0, objTColor(9, 8, 7, 0x80))},
		struct {
			name string
			rec  []byte
		}{"reserved-0xFF", objTPenRec(17, PS_COSMETIC|PS_SOLID, 1, 0, objTColor(9, 8, 7, 0xFF))},
	)
	for code := uint32(9); code <= 15; code++ {
		bad = append(bad, struct {
			name string
			rec  []byte
		}{fmt.Sprintf("undefined-line-style-%d", code), objTPenRec(17, PS_GEOMETRIC|code, 2, 0, endColor)})
	}
	for _, strict := range []bool{true, false} {
		for _, tc := range bad {
			mode := "compat"
			if strict {
				mode = "strict"
			}
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				e := objTContext(strict, UnsupportedFail, Limits{})
				objTSeedForRecord(t, e, EMR_CREATEPEN)
				old := e.dc.pen
				before := e.dc.clone()
				objTExpectRejected(t, e, before, tc.rec, ErrInvalidEMF, strict, true)
				if e.dc.pen != old || old.width != 7 || old.style != PS_GEOMETRIC|PS_DASH {
					t.Fatal("rejected pen creation replaced or mutated the selected pen")
				}
			})
		}
	}
}

func objTSeedMixedDC(t *testing.T, e *EMF) {
	t.Helper()
	objTSeed(t, e, objTBrushRec(17, BS_SOLID, objTColor(0x21, 0x43, 0x65, 0), 0))
	objTSeed(t, e, objTPenRec(18, PS_GEOMETRIC|PS_DASH, 5, 0, objTColor(0x66, 0x77, 0x88, 0)))
	objTSeed(t, e, objTSelectRec(17))
	objTSeed(t, e, objTSelectRec(18))
	objTSeedObject(t, e, 19, &fontObj{height: 17, weight: 600, face: "Object Test"})
	objTSeedObject(t, e, 20, &paletteObj{entries: []color.RGBA{{R: 1, G: 2, B: 3, A: 255}, {R: 4, G: 5, B: 6, A: 128}}})
	objTSeedObject(t, e, 21, &colorSpaceObj{kind: 0x1234, data: []byte{1, 2, 3}})
	for _, ih := range []uint32{19, 20, 21} {
		objTSeed(t, e, objTSelectRec(ih))
	}
}

func objTAssertUnsupportedSelect(t *testing.T, e *EMF, before deviceContext, rec []byte, strict bool, policy UnsupportedPolicy) {
	t.Helper()
	typ := binary.LittleEndian.Uint32(rec[:4])
	err := objTInvoke(e, rec)
	if policy == UnsupportedFail {
		if !errors.Is(err, ErrUnsupported) {
			t.Fatalf("err=%v, want ErrUnsupported", err)
		}
		var ue *UnsupportedError
		if !errors.As(err, &ue) {
			t.Fatalf("err=%T %v, want *UnsupportedError", err, err)
		}
		if ue.Feature != RecordName(typ) || ue.Offset != 123 || ue.RecordIndex != 9 || ue.RecordType != typ {
			t.Fatalf("UnsupportedError = %#v", ue)
		}
		var pe *ParseError
		if errors.As(err, &pe) {
			t.Fatalf("unsupported selection classified as malformed ParseError: %v", err)
		}
	}
	ds := e.Diagnostics()
	if err != nil {
		if policy != UnsupportedFail {
			t.Fatalf("policy %v returned %v", policy, err)
		}
		if len(ds) != 0 {
			t.Fatalf("UnsupportedFail diagnostics: %+v", ds)
		}
	} else if policy == UnsupportedWarn {
		if len(ds) != 1 || ds[0].Offset != 123 || ds[0].RecordIndex != 9 || ds[0].RecordType != typ || ds[0].Message == "" {
			t.Fatalf("Warn diagnostics = %+v, want one located message", ds)
		}
	} else if policy == UnsupportedIgnored && len(ds) != 0 {
		t.Fatalf("Ignored diagnostics: %+v", ds)
	}
	if !regionDCEqual(e.dc.clone(), before) {
		t.Fatalf("unsupported selection (policy %v, strict %v) modified DC state", policy, strict)
	}
	objTNoCallbacks(t, e)
}

func TestSelectObjectRecords(t *testing.T) {
	t.Run("valid stock selection changes only its own class", func(t *testing.T) {
		ids := []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 0x0D, 0x0F, 0x12, 0x13}
		for _, id := range ids {
			for _, strict := range []bool{true, false} {
				mode := "compat"
				if strict {
					mode = "strict"
				}
				t.Run(fmt.Sprintf("%#x/%s", id, mode), func(t *testing.T) {
					e := objTContext(strict, UnsupportedFail, Limits{})
					objTSeedMixedDC(t, e)
					oldBrush, oldPen, oldFont, oldPalette, oldColorSpace := e.dc.brush, e.dc.pen, e.dc.font, e.dc.palette, e.dc.colorSpace
					oldObjects := make(map[uint32]gdiObject, len(e.dc.objects))
					for h, obj := range e.dc.objects {
						oldObjects[h] = obj
					}
					oldNext := e.dc.nextHandle
					want := e.dc.clone()
					objTSeed(t, e, objTSelectRec(stockObjectFlag|id))
					switch id {
					case 0, 1, 2, 3, 4, 5, 0x12:
						want.brush = stockBrush(id)
						if id == 0x12 {
							want.brush = stockBrush(0)
						}
						if e.dc.brush == oldBrush {
							t.Fatal("brush stock selection reused the previous custom brush pointer")
						}
						if e.dc.brush == nil || e.dc.pen != oldPen || e.dc.font != oldFont || e.dc.palette != oldPalette || e.dc.colorSpace != oldColorSpace {
							t.Fatal("brush stock selection changed another object class")
						}
					case 6, 7, 8, 0x13:
						want.pen = stockPen(id)
						if id == 0x13 {
							want.pen = stockPen(7)
						}
						if e.dc.pen == oldPen {
							t.Fatal("pen stock selection reused the previous custom pen pointer")
						}
						if e.dc.brush != oldBrush || e.dc.pen == nil || e.dc.font != oldFont || e.dc.palette != oldPalette || e.dc.colorSpace != oldColorSpace {
							t.Fatal("pen stock selection changed another object class")
						}
					case 0x0D:
						want.font = &fontObj{height: 12, weight: 400, face: "Microsoft YaHei"}
						if e.dc.font == oldFont || e.dc.font == nil || !reflect.DeepEqual(e.dc.font, want.font) {
							t.Fatalf("stock SYSTEM_FONT = %#v, want documented deterministic approximation", e.dc.font)
						}
						if e.dc.brush != oldBrush || e.dc.pen != oldPen || e.dc.palette != oldPalette || e.dc.colorSpace != oldColorSpace {
							t.Fatal("font stock selection changed another object class")
						}
					case 0x0F:
						want.palette = stockDefaultPalette()
						if e.dc.palette == oldPalette || e.dc.palette == nil || !reflect.DeepEqual(e.dc.palette, want.palette) {
							t.Fatalf("stock DEFAULT_PALETTE = %#v, want documented local palette approximation", e.dc.palette)
						}
						if e.dc.brush != oldBrush || e.dc.pen != oldPen || e.dc.font != oldFont || e.dc.colorSpace != oldColorSpace {
							t.Fatal("palette stock selection changed another object class")
						}
					default:
						t.Fatalf("unhandled supported stock id %#x", id)
					}
					if !regionDCEqual(e.dc.clone(), want) {
						t.Fatalf("stock %#x changed DC fields outside the selected stock class", id)
					}
					if len(e.dc.objects) != len(oldObjects) || e.dc.nextHandle != oldNext {
						t.Fatalf("stock selection touched application object table: len=%d next=%d", len(e.dc.objects), e.dc.nextHandle)
					}
					for h, obj := range oldObjects {
						if got, ok := e.dc.objects[h]; !ok || got != obj {
							t.Fatalf("stock selection changed or removed handle %d", h)
						}
					}
					objTNoCallbacks(t, e)
				})
			}
		}
	})

	t.Run("ordinary handles preserve selected object identity", func(t *testing.T) {
		for _, strict := range []bool{true, false} {
			mode := "compat"
			if strict {
				mode = "strict"
			}
			t.Run(mode, func(t *testing.T) {
				e := objTContext(strict, UnsupportedFail, Limits{})
				oldPen := e.dc.pen
				objTSeed(t, e, objTBrushRec(17, BS_SOLID, objTColor(0x21, 0x43, 0x65, 0), 0))
				createdBrush := e.dc.objects[17].(*brushObj)
				if e.dc.brush == gdiObject(createdBrush) {
					t.Fatal("creation selected brush before SELECTOBJECT")
				}
				objTSeed(t, e, objTSelectRec(17))
				if e.dc.brush != createdBrush || e.dc.pen != oldPen || !e.dc.hasBrush() || !e.dc.hasPen() {
					t.Fatal("SELECTOBJECT did not select the created brush or changed the pen")
				}
				if got := e.dc.brushColor(); got != (color.RGBA{R: 0x21, G: 0x43, B: 0x65, A: 255}) {
					t.Fatalf("selected brushColor = %#v", got)
				}
				objTSeed(t, e, objTPenRec(18, PS_GEOMETRIC|PS_DASH, 5, 0xDEADBEEF, objTColor(0x66, 0x77, 0x88, 0)))
				createdPen := e.dc.objects[18].(*penObj)
				objTSeed(t, e, objTSelectRec(18))
				if e.dc.pen != createdPen || e.dc.brush != createdBrush || !e.dc.hasPen() {
					t.Fatal("SELECTOBJECT did not select the created pen or changed the brush")
				}
				if got := e.dc.penColor(); got != (color.RGBA{R: 0x66, G: 0x77, B: 0x88, A: 255}) {
					t.Fatalf("selected penColor = %#v", got)
				}
				if createdPen.width != 5 || createdPen.style != PS_GEOMETRIC|PS_DASH || createdPen.extended {
					t.Fatalf("selected pen fields = %#v", createdPen)
				}
				e.dc.font, e.dc.palette, e.dc.colorSpace = nil, nil, nil
				objTSeedObject(t, e, 19, &fontObj{height: 19, weight: 700, face: "Select Test"})
				objTSeedObject(t, e, 20, &paletteObj{entries: []color.RGBA{{R: 9, G: 8, B: 7, A: 255}}})
				objTSeedObject(t, e, 21, &colorSpaceObj{kind: 7, data: []byte{9, 8}})
				for _, tc := range []struct {
					ih  uint32
					get func() gdiObject
				}{
					{19, func() gdiObject { return e.dc.font }},
					{20, func() gdiObject { return e.dc.palette }},
					{21, func() gdiObject { return e.dc.colorSpace }},
				} {
					objTSeed(t, e, objTSelectRec(tc.ih))
					if got, ok := e.dc.objects[tc.ih]; !ok || tc.get() != got {
						t.Fatalf("handle %d selection did not preserve exact object identity", tc.ih)
					}
					if e.dc.brush != createdBrush || e.dc.pen != createdPen {
						t.Fatalf("handle %d selection changed brush/pen", tc.ih)
					}
				}
				objTNoCallbacks(t, e)
			})
		}
	})

	t.Run("malformed stock ids and absent handles are rejected atomically", func(t *testing.T) {
		bad := []uint32{0, stockObjectFlag | 9, stockObjectFlag | 0x14, stockObjectFlag | 0x15, stockObjectFlag | 0xFFFFFFFF, stockObjectFlag | 0x20, 31}
		for _, ih := range bad {
			for _, strict := range []bool{true, false} {
				mode := "compat"
				if strict {
					mode = "strict"
				}
				t.Run(fmt.Sprintf("%#x/%s", ih, mode), func(t *testing.T) {
					e := objTContext(strict, UnsupportedFail, Limits{})
					objTSeedMixedDC(t, e)
					objTExpectRejected(t, e, e.dc.clone(), objTSelectRec(ih), ErrInvalidEMF, strict, true)
				})
			}
		}
	})

	t.Run("valid but unimplemented stock ids follow UnsupportedPolicy", func(t *testing.T) {
		for _, id := range []uint32{0x0A, 0x0B, 0x0C, 0x0E, 0x10, 0x11} {
			for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
				for _, strict := range []bool{true, false} {
					mode := "compat"
					if strict {
						mode = "strict"
					}
					t.Run(fmt.Sprintf("%#x/policy-%d/%s", id, policy, mode), func(t *testing.T) {
						e := objTContext(strict, policy, Limits{})
						objTSeedMixedDC(t, e)
						objTAssertUnsupportedSelect(t, e, e.dc.clone(), objTSelectRec(stockObjectFlag|id), strict, policy)
					})
				}
			}
		}
		if got := (&deviceContext{}).selectObject(stockObjectFlag | 0x0A); !got {
			t.Fatal("private helper fixture changed; wire-only OEM_FONT guard above must be kept separate")
		}
	})

	t.Run("existing nonselectable object class is unsupported not malformed", func(t *testing.T) {
		for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
			for _, strict := range []bool{true, false} {
				mode := "compat"
				if strict {
					mode = "strict"
				}
				t.Run(fmt.Sprintf("policy-%d/%s", policy, mode), func(t *testing.T) {
					e := objTContext(strict, policy, Limits{})
					objTSeedMixedDC(t, e)
					objTSeedObject(t, e, 30, &regionObj{rects: []RectL{{1, 2, 3, 4}}})
					objTAssertUnsupportedSelect(t, e, e.dc.clone(), objTSelectRec(30), strict, policy)
				})
			}
		}
	})
}

func TestDeleteObjectRecords(t *testing.T) {
	t.Run("zero and stock handles cannot be deleted", func(t *testing.T) {
		ids := []uint32{0, stockObjectFlag, stockObjectFlag | 0xD, stockObjectFlag | 0xFFFFFFFF, stockObjectFlag | 0x80000011}
		for _, ih := range ids {
			for _, strict := range []bool{true, false} {
				mode := "compat"
				if strict {
					mode = "strict"
				}
				t.Run(fmt.Sprintf("%#x/%s", ih, mode), func(t *testing.T) {
					e := objTContext(strict, UnsupportedFail, Limits{})
					objTSeedMixedDC(t, e)
					objTExpectRejected(t, e, e.dc.clone(), objTDeleteRec(ih), ErrInvalidEMF, strict, true)
				})
			}
		}
	})

	t.Run("missing and duplicate deletes are harmless and never reset handles", func(t *testing.T) {
		for _, strict := range []bool{true, false} {
			mode := "compat"
			if strict {
				mode = "strict"
			}
			t.Run(mode, func(t *testing.T) {
				e := objTContext(strict, UnsupportedFail, Limits{})
				objTSeedMixedDC(t, e)
				objTSeed(t, e, objTBrushRec(23, BS_SOLID, objTColor(1, 2, 3, 0), 0))
				objTSeed(t, e, objTBrushRec(22, BS_SOLID, objTColor(5, 6, 7, 0), 0))
				before := e.dc.clone()
				objTSeed(t, e, objTDeleteRec(9))
				objTSeed(t, e, objTDeleteRec(0x7FFFFFFF))
				objTSeed(t, e, objTDeleteRec(31))
				if !regionDCEqual(e.dc.clone(), before) {
					t.Fatal("missing handle deletion changed DC, selection, objects or nextHandle")
				}
				selectedBrush, selectedPen := e.dc.brush, e.dc.pen
				objTSeed(t, e, objTDeleteRec(22))
				after := e.dc.clone()
				if _, ok := e.dc.objects[22]; ok || len(e.dc.objects) != len(before.objects)-1 {
					t.Fatalf("delete did not remove only handle 22: len=%d", len(e.dc.objects))
				}
				if e.dc.nextHandle != 23 || e.dc.brush != selectedBrush || e.dc.pen != selectedPen {
					t.Fatalf("deleting nonselected object changed selection or nextHandle: %d", e.dc.nextHandle)
				}
				objTSeed(t, e, objTDeleteRec(22))
				if !regionDCEqual(e.dc.clone(), after) {
					t.Fatal("duplicate delete modified DC, selection, objects or nextHandle")
				}
				if got := e.dc.brushColor(); got != (color.RGBA{R: 0x21, G: 0x43, B: 0x65, A: 255}) {
					t.Fatalf("unselected deletion changed selected brush color: %#v", got)
				}
				objTNoCallbacks(t, e)
			})
		}
	})

	t.Run("selected object deletion restores only that class", func(t *testing.T) {
		cases := []struct {
			name string
			ih   uint32
			get  func(*deviceContext) gdiObject
		}{
			{"brush", 17, func(dc *deviceContext) gdiObject { return dc.brush }},
			{"pen", 18, func(dc *deviceContext) gdiObject { return dc.pen }},
			{"font", 19, func(dc *deviceContext) gdiObject { return dc.font }},
			{"palette", 20, func(dc *deviceContext) gdiObject { return dc.palette }},
			{"colorSpace", 21, func(dc *deviceContext) gdiObject { return dc.colorSpace }},
		}
		for _, tc := range cases {
			for _, strict := range []bool{true, false} {
				mode := "compat"
				if strict {
					mode = "strict"
				}
				t.Run(tc.name+"/"+mode, func(t *testing.T) {
					e := objTContext(strict, UnsupportedFail, Limits{})
					objTSeedMixedDC(t, e)
					oldBrush, oldPen, oldFont, oldPalette, oldColorSpace := e.dc.brush, e.dc.pen, e.dc.font, e.dc.palette, e.dc.colorSpace
					removed := e.dc.objects[tc.ih]
					objTSeed(t, e, objTDeleteRec(tc.ih))
					if _, ok := e.dc.objects[tc.ih]; ok {
						t.Fatal("deleted handle remains in the map")
					}
					if e.dc.nextHandle != 21 {
						t.Fatalf("nextHandle = %d, want retained maximum 21", e.dc.nextHandle)
					}
					got := tc.get(&e.dc)
					switch tc.ih {
					case 17:
						if got == nil || got == gdiObject(oldBrush) || got == removed {
							t.Fatal("selected brush deletion did not install a new default object")
						}
						objTAssertDefaultBrush(t, got.(*brushObj))
						if e.dc.pen != oldPen || e.dc.font != oldFont || e.dc.palette != oldPalette || e.dc.colorSpace != oldColorSpace {
							t.Fatal("brush deletion changed other selections")
						}
					case 18:
						if got == nil || got == gdiObject(oldPen) || got == removed {
							t.Fatal("selected pen deletion did not install a new default object")
						}
						objTAssertDefaultPen(t, got.(*penObj))
						if e.dc.brush != oldBrush || e.dc.font != oldFont || e.dc.palette != oldPalette || e.dc.colorSpace != oldColorSpace {
							t.Fatal("pen deletion changed other selections")
						}
					default:
						if got != nil && !reflect.ValueOf(got).IsNil() || e.dc.brush != oldBrush || e.dc.pen != oldPen {
							t.Fatalf("selected %s deletion did not clear just its reference: %#v", tc.name, got)
						}
						if tc.ih != 19 && e.dc.font != oldFont || tc.ih != 20 && e.dc.palette != oldPalette || tc.ih != 21 && e.dc.colorSpace != oldColorSpace {
							t.Fatalf("selected %s deletion changed another reference", tc.name)
						}
					}
					objTNoCallbacks(t, e)
				})
			}
		}
	})

	t.Run("shared handle identity restores only the deleted selected object", func(t *testing.T) {
		for _, strict := range []bool{true, false} {
			mode := "compat"
			if strict {
				mode = "strict"
			}
			t.Run(mode, func(t *testing.T) {
				e := objTContext(strict, UnsupportedFail, Limits{})
				p := stockPen(7)
				p.width = 9
				p.color = objTColor(4, 5, 6, 0)
				q := stockPen(7)
				q.width = 9
				q.color = objTColor(4, 5, 6, 0)
				objTSeedObject(t, e, 17, p)
				objTSeedObject(t, e, 18, p)
				objTSeedObject(t, e, 19, q)
				otherBrush := stockBrush(2)
				objTSeedObject(t, e, 20, otherBrush)
				objTSeed(t, e, objTSelectRec(17))
				objTSeed(t, e, objTSelectRec(20))
				if e.dc.pen != p || e.dc.brush != otherBrush {
					t.Fatal("alias fixture did not select expected objects")
				}
				// Removing the selected alias clears selection, but eligible
				// object-table handles are not restored automatically.
				objTSeed(t, e, objTDeleteRec(17))
				if _, ok := e.dc.objects[17]; ok || e.dc.objects[18] != p || e.dc.objects[19] != q || len(e.dc.objects) != 3 {
					t.Fatal("delete changed another handle or removed an eligible object")
				}
				objTAssertDefaultPen(t, e.dc.pen)
				if e.dc.pen == p || e.dc.brush != otherBrush {
					t.Fatal("delete restored an alias or changed brush selection")
				}
				objTSeed(t, e, objTSelectRec(18))
				if e.dc.pen != p {
					t.Fatal("remaining alias could not be selected")
				}
				objTSeed(t, e, objTDeleteRec(18))
				objTAssertDefaultPen(t, e.dc.pen)
				if _, ok := e.dc.objects[18]; ok || e.dc.objects[19] != q || len(e.dc.objects) != 2 {
					t.Fatal("second alias delete touched an equal-valued distinct pen")
				}
				// The remaining q has identical field values, but is not the
				// deleted selected pointer. A fresh default replaces selection.
				if e.dc.pen == q {
					t.Fatal("alias cleanup incorrectly reused or selected equal-valued q")
				}
				if e.dc.brush != otherBrush {
					t.Fatal("pen lifetime changes affected the selected brush")
				}
				objTSeed(t, e, objTDeleteRec(19))
				objTAssertDefaultPen(t, e.dc.pen)
				if len(e.dc.objects) != 1 || e.dc.objects[20] != otherBrush {
					t.Fatal("deleting remaining pen affected the unrelated brush")
				}
				objTNoCallbacks(t, e)
			})
		}
	})
}

func TestObjectTableResourceLimits(t *testing.T) {
	for _, strict := range []bool{true, false} {
		mode := "compat"
		if strict {
			mode = "strict"
		}
		for _, typ := range []uint32{EMR_CREATEBRUSHINDIRECT, EMR_CREATEPEN} {
			t.Run(fmt.Sprintf("%s/%s", RecordName(typ), mode), func(t *testing.T) {
				e := objTContext(strict, UnsupportedFail, Limits{MaxObjects: 1})
				objTSeed(t, e, objTBrushRec(17, BS_SOLID, objTColor(0x12, 0x34, 0x56, 0), 0))
				objTSeed(t, e, objTSelectRec(17))
				before := e.dc.clone()
				var rec []byte
				if typ == EMR_CREATEBRUSHINDIRECT {
					rec = objTBrushRec(18, BS_SOLID, objTColor(1, 2, 3, 0), 0)
				} else {
					rec = objTPenRec(18, PS_GEOMETRIC|PS_SOLID, 9, 0, objTColor(1, 2, 3, 0))
				}
				objTExpectRejected(t, e, before, rec, ErrResourceLimit, strict, false)
			})
		}

		t.Run("same handle replacement/"+mode, func(t *testing.T) {
			e := objTContext(strict, UnsupportedFail, Limits{MaxObjects: 1})
			objTSeed(t, e, objTBrushRec(17, BS_SOLID, objTColor(0x12, 0x34, 0x56, 0), 0))
			objTSeed(t, e, objTSelectRec(17))
			oldSelected := e.dc.brush
			objTSeed(t, e, objTBrushRec(17, BS_HATCHED, objTColor(1, 2, 3, 0), HS_DITHEREDBKCLR))
			replacement, ok := e.dc.objects[17].(*brushObj)
			if !ok || replacement == oldSelected || replacement == nil || replacement == e.dc.brush || replacement.brush.Style != BS_HATCHED || replacement.brush.Hatch != HS_DITHEREDBKCLR {
				t.Fatalf("same-handle replacement failed or implicitly selected: %#v", e.dc.objects[17])
			}
			if len(e.dc.objects) != 1 || e.dc.nextHandle != 17 || e.dc.brush != oldSelected || oldSelected.brush.Style != BS_SOLID {
				t.Fatal("same-handle replacement changed count, nextHandle, or existing selection identity")
			}
			// A pen may not be installed as a new key once the single slot is
			// occupied, but an existing handle can be replaced by any type.
			objTExpectRejected(t, e, e.dc.clone(), objTPenRec(18, PS_GEOMETRIC|PS_SOLID, 9, 0, objTColor(4, 5, 6, 0)), ErrResourceLimit, strict, false)
			objTSeed(t, e, objTPenRec(17, PS_GEOMETRIC|PS_SOLID, 9, 0, objTColor(4, 5, 6, 0)))
			if _, ok := e.dc.objects[17].(*penObj); !ok || len(e.dc.objects) != 1 || e.dc.nextHandle != 17 {
				t.Fatalf("existing key was not replaced by pen: %T", e.dc.objects[17])
			}
			if e.dc.brush != oldSelected || !e.dc.hasBrush() || e.dc.pen == nil || e.dc.pen.width != 1 {
				t.Fatal("replacements changed selections or implicitly selected a pen")
			}
			objTNoCallbacks(t, e)
		})

		t.Run("field validation precedes capacity/"+mode, func(t *testing.T) {
			e := objTContext(strict, UnsupportedFail, Limits{MaxObjects: 1})
			objTSeed(t, e, objTBrushRec(17, BS_SOLID, objTColor(0x12, 0x34, 0x56, 0), 0))
			before := e.dc.clone()
			for _, tc := range []struct {
				name string
				rec  []byte
			}{
				{"new-brush-bad-reserved", objTBrushRec(18, BS_SOLID, objTColor(1, 2, 3, 0x03), 0)},
				{"new-pen-bad-line-style", objTPenRec(18, PS_GEOMETRIC|12, 2, 0, objTColor(1, 2, 3, 0))},
				{"new-pen-bad-reserved", objTPenRec(18, PS_GEOMETRIC, 2, 0, objTColor(1, 2, 3, 0x80))},
				{"same-handle-bad-brush-style", objTBrushRec(17, BS_PATTERN, objTColor(1, 2, 3, 0), 0)},
				{"same-handle-bad-pen-reserved", objTPenRec(17, PS_GEOMETRIC, 3, 0, objTColor(1, 2, 3, 0xFF))},
				{"same-handle-bad-brush-reserved", objTBrushRec(17, BS_SOLID, objTColor(1, 2, 3, 0x11), 0)},
			} {
				e.diags = nil
				objTExpectRejected(t, e, before, tc.rec, ErrInvalidEMF, strict, true)
			}
		})
	}
}
