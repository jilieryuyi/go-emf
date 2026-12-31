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

// extPenFields 是 EMR_EXTCREATEPEN 的完整固定字段（不含 8 字节记录头）。
type extPenFields struct {
	ih                       uint32
	offBmi, cbBmi            uint32
	offBits, cbBits          uint32
	style, width, brushStyle uint32
	colorR, colorG, colorB   uint8
	colorReserved            uint8
	hatch                    uint32
	styleEntries             []uint32
	extra                    []byte
}

func (f extPenFields) colorRef() ColorRef {
	return ColorRef{Red: f.colorR, Green: f.colorG, Blue: f.colorB, Reserved: f.colorReserved}
}

func (f extPenFields) bytes() []byte {
	body := bCat(
		bU32(f.ih),
		bU32(f.offBmi), bU32(f.cbBmi), bU32(f.offBits), bU32(f.cbBits),
		bU32(f.style), bU32(f.width), bU32(f.brushStyle),
		[]byte{f.colorR, f.colorG, f.colorB, f.colorReserved},
		bU32(f.hatch), bU32(uint32(len(f.styleEntries))),
	)
	for _, v := range f.styleEntries {
		body = append(body, bU32(v)...)
	}
	body = append(body, f.extra...)
	return rawRec(EMR_EXTCREATEPEN, body)
}

func TestPlayExtCreatePenFieldsAndEntries(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	entries := []uint32{0, 1, 0xFFFFFFFE, 0x80000000, 7}
	f := extPenFields{
		ih:     0x1234,
		style:  PS_USERSTYLE | PS_GEOMETRIC | PS_ENDCAP_SQUARE | PS_JOIN_BEVEL | 0xF0000000,
		width:  0xFFFFFFFF,
		colorR: 0x12, colorG: 0x34, colorB: 0x56, colorReserved: 0x78,
		brushStyle:   BS_SOLID,
		hatch:        0xA5A5A5A5,
		styleEntries: entries,
		extra:        []byte{0xDE, 0xAD, 0xBE, 0xEF},
	}
	rec := f.bytes()
	if err := e.playRecord(EMR_EXTCREATEPEN, rec); err != nil {
		t.Fatalf("playRecord: %v", err)
	}
	p, ok := e.dc.objects[0x1234].(*penObj)
	if !ok {
		t.Fatalf("object not stored as *penObj: %T", e.dc.objects[0x1234])
	}
	if !p.extended || p.style != f.style || p.width != float64(0xFFFFFFFF) || p.brushStyle != BS_SOLID ||
		p.color != f.colorRef() || p.hatch != f.hatch || p.pattern != nil {
		t.Fatalf("pen fields not preserved: %+v", p)
	}
	if len(p.styleEntries) != len(entries) || p.styleEntries[3] != 0x80000000 || p.styleEntries[0] != 0 || p.styleEntries[4] != 7 {
		t.Fatalf("styleEntries=%v, want %v", p.styleEntries, entries)
	}
	// 拷贝必须脱离记录缓冲区：修改原记录不影响对象状态。
	recCopy := append([]byte(nil), rec...)
	binary.LittleEndian.PutUint32(recCopy[52:], 0x11111111)
	binary.LittleEndian.PutUint32(recCopy[32:], 3)
	if p.styleEntries[0] != 0 || p.width != float64(0xFFFFFFFF) {
		t.Fatalf("pen aliases input record: entries=%v width=%v", p.styleEntries, p.width)
	}
	if len(e.Diagnostics()) != 0 {
		t.Fatalf("strict diagnostics=%+v", e.Diagnostics())
	}
}

func TestPlayExtCreatePenStyleMatrix(t *testing.T) {
	t.Run("cosmetic solid default", func(t *testing.T) {
		e := playHarness(ParseOptions{Strict: true})
		f := extPenFields{ih: 1, style: PS_SOLID | PS_COSMETIC, width: 1, brushStyle: BS_SOLID, colorR: 200, colorG: 100, colorB: 50}
		if err := e.playRecord(EMR_EXTCREATEPEN, f.bytes()); err != nil {
			t.Fatalf("cosmetic solid: %v", err)
		}
		p := e.dc.objects[1].(*penObj)
		if !p.extended || p.style != f.style || p.width != 1 || p.brushStyle != BS_SOLID || p.color != f.colorRef() || p.pattern != nil {
			t.Fatalf("cosmetic pen=%+v", p)
		}
		if len(p.styleEntries) != 0 {
			t.Fatalf("no entries expected, got %v", p.styleEntries)
		}
	})
	for _, ls := range []uint32{PS_DASH, PS_DOT, PS_DASHDOT, PS_DASHDOTDOT, PS_USERSTYLE, PS_INSIDEFRAME, PS_ALTERNATE} {
		for _, brush := range []uint32{BS_SOLID, BS_HATCHED} {
			t.Run("cosmetic accepted", func(t *testing.T) {
				e := playHarness(ParseOptions{Strict: true})
				style := ls | PS_COSMETIC
				hatch := uint32(HS_SOLIDBKCLR)
				if ls == PS_ALTERNATE && brush == BS_HATCHED {
					hatch = HS_SOLIDTEXTCLR
				}
				f := extPenFields{ih: 2, style: style, width: 1, brushStyle: brush, colorR: 2, colorG: 0, colorB: 0, hatch: hatch, styleEntries: []uint32{3, 2}}
				if err := e.playRecord(EMR_EXTCREATEPEN, f.bytes()); err != nil {
					t.Fatalf("style=%#x brush=%d: %v", style, brush, err)
				}
				p := e.dc.objects[2].(*penObj)
				if p.style != style || p.brushStyle != brush || p.hatch != hatch || len(p.styleEntries) != 2 {
					t.Fatalf("pen=%+v", p)
				}
			})
		}
	}
	for _, ls := range []uint32{PS_SOLID, PS_DASH, PS_DOT, PS_DASHDOT, PS_DASHDOTDOT, PS_USERSTYLE, PS_INSIDEFRAME} {
		for _, brush := range []uint32{BS_SOLID, BS_HATCHED} {
			t.Run("geometric accepted", func(t *testing.T) {
				e := playHarness(ParseOptions{Strict: true})
				style := ls | PS_GEOMETRIC
				f := extPenFields{ih: 3, style: style, width: 7, brushStyle: brush, colorR: 1, colorG: 4, colorB: 9, hatch: HS_DITHEREDBKCLR, styleEntries: []uint32{5, 1}}
				if err := e.playRecord(EMR_EXTCREATEPEN, f.bytes()); err != nil {
					t.Fatalf("style=%#x brush=%d: %v", style, brush, err)
				}
				p := e.dc.objects[3].(*penObj)
				if p.style != style || p.brushStyle != brush || p.width != 7 || p.hatch != HS_DITHEREDBKCLR {
					t.Fatalf("pen=%+v", p)
				}
			})
		}
	}
	t.Run("cosmetic BS_NULL with PS_NULL", func(t *testing.T) {
		e := playHarness(ParseOptions{Strict: true})
		style := uint32(PS_NULL | PS_COSMETIC)
		f := extPenFields{ih: 4, style: style, width: 1, brushStyle: BS_NULL, hatch: 0xFFFF, styleEntries: []uint32{9, 9}}
		if err := e.playRecord(EMR_EXTCREATEPEN, f.bytes()); err != nil {
			t.Fatalf("style=%#x brush=BS_NULL: %v", style, err)
		}
		p := e.dc.objects[4].(*penObj)
		if p.style != style || p.brushStyle != BS_NULL || p.width != 1 {
			t.Fatalf("pen=%+v", p)
		}
	})
	t.Run("geometric BS_NULL with PS_NULL", func(t *testing.T) {
		e := playHarness(ParseOptions{Strict: true})
		style := uint32(PS_NULL | PS_GEOMETRIC | PS_ENDCAP_SQUARE | PS_JOIN_MITER)
		f := extPenFields{ih: 4, style: style, width: 5, brushStyle: BS_NULL, hatch: 0xFFFF, styleEntries: []uint32{9, 9}}
		if err := e.playRecord(EMR_EXTCREATEPEN, f.bytes()); err != nil {
			t.Fatalf("style=%#x brush=BS_NULL: %v", style, err)
		}
		p := e.dc.objects[4].(*penObj)
		if p.style != style || p.brushStyle != BS_NULL || p.width != 5 {
			t.Fatalf("pen=%+v", p)
		}
	})
	t.Run("geometric hatch all documented values", func(t *testing.T) {
		for hatch := uint32(0); hatch <= 11; hatch++ {
			e := playHarness(ParseOptions{Strict: true})
			f := extPenFields{ih: 5, style: PS_DASHDOT | PS_GEOMETRIC, width: 2, brushStyle: BS_HATCHED, hatch: hatch}
			if err := e.playRecord(EMR_EXTCREATEPEN, f.bytes()); err != nil {
				t.Fatalf("hatch=%d: %v", hatch, err)
			}
			if p := e.dc.objects[5].(*penObj); p.hatch != hatch {
				t.Fatalf("hatch stored=%d want %d", p.hatch, hatch)
			}
		}
	})
}

func TestPlayExtCreatePenStyleErrors(t *testing.T) {
	valid := extPenFields{ih: 1, style: PS_USERSTYLE | PS_GEOMETRIC, width: 2, brushStyle: BS_SOLID, styleEntries: []uint32{3, 1}}
	for _, tc := range []struct {
		name   string
		mutate func(*extPenFields)
	}{
		{"line style above alternate", func(f *extPenFields) { f.style = PS_GEOMETRIC | 9 }},
		{"line style 0xF", func(f *extPenFields) { f.style = PS_GEOMETRIC | 0xF }},
		{"geometric alternate", func(f *extPenFields) { f.style = PS_GEOMETRIC | PS_ALTERNATE }},
		{"legacy-style alternate width 2", func(f *extPenFields) { f.style = PS_ALTERNATE; f.brushStyle = BS_NULL }},
		{"cosmetic brush null without null line", func(f *extPenFields) { f.style = PS_COSMETIC | PS_DOT; f.width = 1; f.brushStyle = BS_NULL }},
		{"geometric brush null without null line", func(f *extPenFields) { f.style = PS_GEOMETRIC | PS_DOT; f.width = 3; f.brushStyle = BS_NULL }},
		{"cosmetic brush null with solid line", func(f *extPenFields) { f.style = PS_SOLID; f.width = 1; f.brushStyle = BS_NULL }},
		{"geometric pattern", func(f *extPenFields) { f.style = PS_GEOMETRIC | PS_SOLID; f.width = 3; f.brushStyle = BS_PATTERN }},
		{"geometric dibpattern", func(f *extPenFields) { f.style = PS_GEOMETRIC | PS_SOLID; f.width = 3; f.brushStyle = BS_DIBPATTERN }},
		{"geometric dibpatternpt", func(f *extPenFields) { f.style = PS_GEOMETRIC | PS_SOLID; f.width = 3; f.brushStyle = BS_DIBPATTERNPT }},
		{"geometric unknown brush", func(f *extPenFields) { f.style = PS_GEOMETRIC | PS_SOLID; f.width = 3; f.brushStyle = 7 }},
		{"cosmetic unknown brush", func(f *extPenFields) { f.style = PS_COSMETIC | PS_SOLID; f.width = 1; f.brushStyle = 7 }},
		{"geometric hatch too large", func(f *extPenFields) {
			f.style = PS_GEOMETRIC | PS_SOLID
			f.width = 3
			f.brushStyle = BS_HATCHED
			f.hatch = 12
		}},
		{"geometric hatch max uint32", func(f *extPenFields) {
			f.style = PS_GEOMETRIC | PS_SOLID
			f.width = 3
			f.brushStyle = BS_HATCHED
			f.hatch = 0xFFFFFFFF
		}},
		{"cosmetic hatch solidclr", func(f *extPenFields) {
			f.style = PS_COSMETIC | PS_SOLID
			f.width = 1
			f.brushStyle = BS_HATCHED
			f.hatch = HS_SOLIDCLR
		}},
		{"cosmetic hatch dithered", func(f *extPenFields) {
			f.style = PS_COSMETIC | PS_SOLID
			f.width = 1
			f.brushStyle = BS_HATCHED
			f.hatch = HS_DITHEREDBKCLR
		}},
		{"cosmetic hatch zero", func(f *extPenFields) {
			f.style = PS_COSMETIC | PS_SOLID
			f.width = 1
			f.brushStyle = BS_HATCHED
			f.hatch = 0
		}},
		{"cosmetic pattern color usage rgb", func(f *extPenFields) {
			f.style = PS_COSMETIC | PS_SOLID
			f.width = 1
			f.brushStyle = BS_PATTERN
			f.colorR = 7
			f.colorG = 8
		}},
		{"cosmetic dibpattern color usage rgb", func(f *extPenFields) {
			f.style = PS_COSMETIC | PS_SOLID
			f.width = 1
			f.brushStyle = BS_DIBPATTERN
			f.colorR = 7
			f.colorG = 8
		}},
		{"cosmetic dibpatternpt color usage overflow", func(f *extPenFields) {
			f.style = PS_COSMETIC | PS_SOLID
			f.width = 1
			f.brushStyle = BS_DIBPATTERNPT
			f.colorR = 3
			f.colorG = 0
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := valid
			tc.mutate(&f)
			rec := f.bytes()
			e := playHarness(ParseOptions{Strict: true})
			err := e.playRecord(EMR_EXTCREATEPEN, rec)
			if !errors.Is(err, ErrInvalidEMF) {
				t.Fatalf("strict error=%v, want ErrInvalidEMF", err)
			}
			var pe *ParseError
			if !errors.As(err, &pe) || pe.RecordType != EMR_EXTCREATEPEN || pe.Msg == "" {
				t.Fatalf("strict error lacks ParseError details: %#v", err)
			}
			if len(e.dc.objects) != 0 || e.dc.nextHandle != 0 || len(e.Diagnostics()) != 0 {
				t.Fatalf("strict malformed changed state: objects=%v next=%d diags=%+v", e.dc.objects, e.dc.nextHandle, e.Diagnostics())
			}
			compat := playHarness(ParseOptions{})
			if err := compat.playRecord(EMR_EXTCREATEPEN, rec); err != nil {
				t.Fatalf("compat returned error: %v", err)
			}
			if len(compat.dc.objects) != 0 || compat.dc.nextHandle != 0 {
				t.Fatalf("compat malformed changed state: objects=%v next=%d", compat.dc.objects, compat.dc.nextHandle)
			}
			if len(compat.Diagnostics()) != 1 || compat.Diagnostics()[0].RecordType != EMR_EXTCREATEPEN || compat.Diagnostics()[0].Message == "" {
				t.Fatalf("compat diagnostics=%+v", compat.Diagnostics())
			}
		})
	}
}

func TestPlayExtCreatePenCosmeticWidthNormalized(t *testing.T) {
	// Width=0 是 "1 像素装饰笔" 的惯用写法；其他非 1 值在真实 GDI 语料中同样
	// 只是被忽略的字段，不应导致整条记录回放失败。两者都归一为 1 像素。
	for _, tc := range []struct {
		name  string
		style uint32
		width uint32
	}{
		{"legacy solid default width 0", PS_SOLID, 0},
		{"cosmetic solid width 0", PS_COSMETIC | PS_SOLID, 0},
		{"cosmetic dot width 2", PS_COSMETIC | PS_DOT, 2},
		{"cosmetic userstyle max width", PS_COSMETIC | PS_USERSTYLE, 0xFFFFFFFF},
		{"legacy alternate width 2", PS_ALTERNATE, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := playHarness(ParseOptions{Strict: true})
			f := extPenFields{ih: 7, style: tc.style, width: tc.width, brushStyle: BS_SOLID, colorR: 0x20, colorG: 0x20, colorB: 0x20}
			if err := e.playRecord(EMR_EXTCREATEPEN, f.bytes()); err != nil {
				t.Fatalf("cosmetic pen width=%#x rejected: %v", tc.width, err)
			}
			p, ok := e.dc.objects[7].(*penObj)
			if !ok || p.width != 1 || !p.extended || p.style != tc.style {
				t.Fatalf("pen=%+v", e.dc.objects[7])
			}
			if len(e.Diagnostics()) != 0 {
				t.Fatalf("strict diagnostics=%+v", e.Diagnostics())
			}
		})
	}

	// EMR_CREATEPEN 走同一宽容口径（不因非 1 宽度报错），但保留原始 u32
	// 数值作为逻辑宽度：非几何宽笔同样按 Width 画出粗线。
	for rawWidth, wantWidth := range map[uint32]float64{0: 0, 2: 2, 0xFFFFFFFF: 0xFFFFFFFF} {
		e := playHarness(ParseOptions{Strict: true})
		rec := bCat(bU32(EMR_CREATEPEN), bU32(28), bU32(9), bU32(PS_SOLID), bU32(rawWidth), bI32(0), []byte{0x20, 0x20, 0x20, 0})
		if err := e.playRecord(EMR_CREATEPEN, rec); err != nil {
			t.Fatalf("EMR_CREATEPEN width=%#x: %v", rawWidth, err)
		}
		if p, ok := e.dc.objects[9].(*penObj); !ok || p.width != wantWidth {
			t.Fatalf("EMR_CREATEPEN width=%#x pen=%+v", rawWidth, e.dc.objects[9])
		}
	}
}

func TestPlayExtCreatePenColorUsageBoundaries(t *testing.T) {
	for _, brush := range []uint32{BS_PATTERN, BS_DIBPATTERN, BS_DIBPATTERNPT} {
		for _, usage := range []uint16{uint16(DibRGBColors), uint16(DibPalColors), uint16(DibPalIndices)} {
			e := playHarness(ParseOptions{Strict: true})
			f := extPenFields{ih: 1, style: PS_SOLID | PS_COSMETIC, width: 1, brushStyle: brush, colorR: byte(usage), colorG: 0, colorB: 0xAA, colorReserved: 0xBB}
			if err := e.playRecord(EMR_EXTCREATEPEN, f.bytes()); err != nil {
				t.Fatalf("brush=%d usage=%d: %v", brush, usage, err)
			}
			p := e.dc.objects[1].(*penObj)
			if p.color != f.colorRef() || p.brushStyle != brush {
				t.Fatalf("pen=%+v", p)
			}
			if brush == BS_PATTERN && p.pattern != nil {
				t.Fatalf("BS_PATTERN must not decode DIB: %T", p.pattern)
			}
		}
	}
}

func TestPlayExtCreatePenEntriesBounds(t *testing.T) {
	// 记录本身完整且字段合法，仅 NumStyleEntries 与记录尺寸不一致。
	for _, tc := range []struct {
		name string
		n    uint32
	}{
		{"two entries declared but only one slot", 2},
		{"more entries than fit", 3},
		{"uint32 max", 0xFFFFFFFF},
		{"0x40000000 overflow attempt", 0x40000000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 固定 52 字节 + 一个条目槽位；声明 >=2 项时越界。
			body := make([]byte, 44+4)
			binary.LittleEndian.PutUint32(body[0:], 1)
			binary.LittleEndian.PutUint32(body[20:], PS_USERSTYLE|PS_COSMETIC)
			binary.LittleEndian.PutUint32(body[24:], 1)
			binary.LittleEndian.PutUint32(body[40:], tc.n)
			rec := rawRec(EMR_EXTCREATEPEN, body)
			e := playHarness(ParseOptions{Strict: true})
			err := e.playRecord(EMR_EXTCREATEPEN, rec)
			if !errors.Is(err, ErrInvalidEMF) {
				t.Fatalf("strict entries error=%v want ErrInvalidEMF", err)
			}
			var pe *ParseError
			if !errors.As(err, &pe) || pe.RecordType != EMR_EXTCREATEPEN || pe.Msg == "" {
				t.Fatalf("ParseError=%#v", err)
			}
			if len(e.dc.objects) != 0 || e.dc.nextHandle != 0 {
				t.Fatalf("failed parse changed DC: objects=%v next=%d", e.dc.objects, e.dc.nextHandle)
			}
			compat := playHarness(ParseOptions{})
			if err := compat.playRecord(EMR_EXTCREATEPEN, rec); err != nil {
				t.Fatalf("compat: %v", err)
			}
			if len(compat.dc.objects) != 0 || compat.dc.nextHandle != 0 || len(compat.Diagnostics()) != 1 {
				t.Fatalf("compat state/diag: objects=%v next=%d diags=%+v", compat.dc.objects, compat.dc.nextHandle, compat.Diagnostics())
			}
		})
	}
	// 精确 52 字节、声明 1 项但无槽位：直接 helper 报告 ErrInvalidEMF，兼容播放仅诊断且不创建对象。
	noSlotBody := make([]byte, 44)
	binary.LittleEndian.PutUint32(noSlotBody[0:], 1)
	binary.LittleEndian.PutUint32(noSlotBody[20:], PS_USERSTYLE|PS_COSMETIC)
	binary.LittleEndian.PutUint32(noSlotBody[24:], 1)
	binary.LittleEndian.PutUint32(noSlotBody[40:], 1)
	noSlot := bCat(bU32(EMR_EXTCREATEPEN), bU32(52), noSlotBody)
	direct := playHarness(ParseOptions{Strict: true})
	if err := direct.playExtCreatePen(noSlot, 10); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("strict one entry without slot error=%v want ErrInvalidEMF", err)
	}
	directCompat := playHarness(ParseOptions{})
	if err := directCompat.playExtCreatePen(noSlot, 10); err != nil {
		t.Fatalf("compat no-slot: %v", err)
	}
	if len(directCompat.dc.objects) != 0 || directCompat.dc.nextHandle != 0 || len(directCompat.Diagnostics()) != 1 {
		t.Fatalf("compat no-slot state/diag: objects=%v next=%d diags=%+v", directCompat.dc.objects, directCompat.dc.nextHandle, directCompat.Diagnostics())
	}
	// NumStyleEntries=1 且恰有一个槽位应成功复制条目。
	e := playHarness(ParseOptions{Strict: true})
	f := extPenFields{ih: 8, style: PS_USERSTYLE | PS_COSMETIC, width: 1, brushStyle: BS_SOLID, styleEntries: []uint32{0x0BADF00D}}
	if err := e.playRecord(EMR_EXTCREATEPEN, f.bytes()); err != nil {
		t.Fatalf("exact one entry rejected: %v", err)
	}
	if p := e.dc.objects[8].(*penObj); len(p.styleEntries) != 1 || p.styleEntries[0] != 0x0BADF00D {
		t.Fatalf("one entry=%v", p.styleEntries)
	}
	// 合法但非 PS_USERSTYLE 的非零条目也按记录尺寸有界复制保存。
	eHard := playHarness(ParseOptions{Strict: true})
	fHard := extPenFields{ih: 9, style: PS_SOLID | PS_GEOMETRIC, width: 2, brushStyle: BS_SOLID, styleEntries: []uint32{0x01020304, 0x05060708}}
	if err := eHard.playRecord(EMR_EXTCREATEPEN, fHard.bytes()); err != nil {
		t.Fatalf("non-userstyle entries rejected: %v", err)
	}
	pHard := eHard.dc.objects[9].(*penObj)
	if len(pHard.styleEntries) != 2 || pHard.styleEntries[0] != 0x01020304 || pHard.styleEntries[1] != 0x05060708 {
		t.Fatalf("entries=%v", pHard.styleEntries)
	}
}

func TestPlayExtCreatePenFrameAndOffset(t *testing.T) {
	// 直接 helper：短记录报告 ErrTruncated。
	e := playHarness(ParseOptions{Strict: true})
	for _, n := range []int{0, 1, 8, 51} {
		if err := e.playExtCreatePen(make([]byte, n), 10); !errors.Is(err, ErrTruncated) {
			t.Fatalf("helper short len=%d error=%v want ErrTruncated", n, err)
		}
	}
	// 公共 strict 扫描先按 minRecordSize 做 framing，报 ErrInvalidEMF。
	data := buildEMF(rawRec(EMR_EXTCREATEPEN, make([]byte, 40)))
	if err := Validate(data, DefaultParseOptions()); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("Validate framed short=%v want ErrInvalidEMF", err)
	}
	if _, err := Parse(data, nil); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("Parse framed short=%v want ErrInvalidEMF", err)
	}
	// 兼容模式不拒绝短流，但 helper 只产生诊断且不创建对象。
	parsed, err := ParseWithOptions(data, nil, ParseOptions{})
	if err != nil {
		t.Fatalf("Parse compat: %v", err)
	}
	if err := parsed.Play(); err != nil {
		t.Fatalf("Play compat: %v", err)
	}
	if len(parsed.dc.objects) != 0 || len(parsed.Diagnostics()) == 0 {
		t.Fatalf("compat short record state: objects=%v diags=%+v", parsed.dc.objects, parsed.Diagnostics())
	}
	// 完整流中 malformed 的偏移/序号指向 EXTCREATEPEN 自身，而不是 header 或 EOF。
	bad := extPenFields{ih: 1, style: PS_GEOMETRIC | PS_ALTERNATE, width: 3, brushStyle: BS_SOLID}.bytes()
	data = buildEMF(rawRec(EMR_SETMAPMODE, bU32(1)), bad)
	parsed, err = Parse(data, nil)
	if err != nil {
		t.Fatalf("Parse valid framing: %v", err)
	}
	err = parsed.Play()
	var pe *ParseError
	if !errors.As(err, &pe) || !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("Play malformed err=%v want *ParseError ErrInvalidEMF", err)
	}
	if pe.RecordIndex != 3 || pe.RecordType != EMR_EXTCREATEPEN || pe.Offset != 100 {
		t.Fatalf("ParseError location=%+v want index=3 type=EXT offset=100", pe)
	}
	if len(parsed.dc.objects) != 0 || parsed.dc.nextHandle != 0 {
		t.Fatalf("malformed playback changed DC: %v", parsed.dc.objects)
	}
}

func TestExtCreatePenDIBFixture(t *testing.T) {
	// 构造 32bpp BI_BITFIELDS（底向上）或 24bpp BI_RGB（顶向下）DIB，供多个用例复用。
	t.Run("32bpp bitfields separate bottom-up", func(t *testing.T) {
		bmi := bCat(bih(2, 2, 32, biBitfields, 0), bU32(0xFF0000), bU32(0xFF00), bU32(0xFF))
		// 行宽 2*4=8，正高度：首行是图像最底行。
		bits := bCat(
			bU32(0x00112233), bU32(0x00445566), // 底行：左(17,34,51) 右(68,85,102)
			bU32(0x00778899), bU32(0x00AABBCC), // 顶行：左(119,136,153) 右(170,187,204)
		)
		img := dibToImage(bmi, bits)
		if img == nil {
			t.Fatal("fixture 32bpp did not decode")
		}
		checkExtPenPixels(t, img, [4][4]uint8{
			{119, 136, 153, 255}, {170, 187, 204, 255},
			{17, 34, 51, 255}, {68, 85, 102, 255},
		})
	})
	t.Run("24bpp RGB separate top-down", func(t *testing.T) {
		bmi := bih(2, -2, 24, biRGB, 0)
		// stride = ((2*24+31)/32)*4 = 8，每像素 BGR 3 字节 + 2 字节 padding。
		bits := bCat(
			[]byte{0x33, 0x22, 0x11, 0x66, 0x55, 0x44, 0, 0}, // 顶行
			[]byte{0x99, 0x88, 0x77, 0xCC, 0xBB, 0xAA, 0, 0}, // 底行
		)
		img := dibToImage(bmi, bits)
		if img == nil {
			t.Fatal("fixture 24bpp did not decode")
		}
		checkExtPenPixels(t, img, [4][4]uint8{
			{17, 34, 51, 255}, {68, 85, 102, 255},
			{119, 136, 153, 255}, {170, 187, 204, 255},
		})
	})
}

func checkExtPenPixels(t *testing.T, img image.Image, want [4][4]uint8) {
	t.Helper()
	b := img.Bounds()
	if b.Dx() != 2 || b.Dy() != 2 {
		t.Fatalf("bounds=%v want 2x2", b)
	}
	for i := 0; i < 4; i++ {
		x, y := i%2, i/2
		c := color.RGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.RGBA)
		got := [4]uint8{c.R, c.G, c.B, c.A}
		if got != want[i] {
			t.Fatalf("pixel(%d,%d)=%v want %v", x, y, got, want[i])
		}
	}
}

// extPenDIBRecord 把 DIB 头与 bits 顺序放入记录，colorUsage 写入 ColorRef 低字。
func extPenDIBRecord(style, brushStyle, colorUsage uint32, bmi, bits []byte) []byte {
	f := extPenFields{
		ih: 1, style: style, width: 1, brushStyle: brushStyle,
		colorG: 0, colorB: 0, hatch: HS_SOLIDCLR,
	}
	f.colorR = uint8(colorUsage)
	if len(bmi) > 0 {
		f.offBmi, f.cbBmi = 52, uint32(len(bmi))
	}
	if len(bits) > 0 {
		f.offBits, f.cbBits = 52+uint32(len(bmi)), uint32(len(bits))
	}
	f.extra = bCat(bmi, bits)
	return f.bytes()
}

func TestPlayExtCreatePenPatternDecode(t *testing.T) {
	bmi := bCat(bih(2, 2, 32, biBitfields, 0), bU32(0xFF0000), bU32(0xFF00), bU32(0xFF))
	bits := bCat(bU32(0x00112233), bU32(0x00445566), bU32(0x00778899), bU32(0x00AABBCC))
	want := [4][4]uint8{
		{119, 136, 153, 255}, {170, 187, 204, 255},
		{17, 34, 51, 255}, {68, 85, 102, 255},
	}
	for _, brush := range []uint32{BS_DIBPATTERN, BS_DIBPATTERNPT} {
		t.Run("decodes 32bpp", func(t *testing.T) {
			e := playHarness(ParseOptions{Strict: true})
			rec := extPenDIBRecord(PS_SOLID|PS_COSMETIC, brush, 0, bmi, bits)
			if err := e.playRecord(EMR_EXTCREATEPEN, rec); err != nil {
				t.Fatalf("brush=%d decode failed: %v", brush, err)
			}
			p := e.dc.objects[1].(*penObj)
			if p.pattern == nil {
				t.Fatalf("brush=%d pattern nil", brush)
			}
			checkExtPenPixels(t, p.pattern, want)
		})
	}
	t.Run("invalid DIB content only leaves pattern nil", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			bmi  []byte
			bits []byte
		}{
			{"unsupported compression", bih(2, 2, 32, 1, 0), bits},
			{"truncated pixels", bmi, bits[:8]},
			{"zero width", bCat(bih(0, 2, 32, biBitfields, 0), bU32(0xFF0000), bU32(0xFF00), bU32(0xFF)), bits},
			{"zero masks", bCat(bih(2, 2, 32, biBitfields, 0), bU32(0), bU32(0), bU32(0)), bits},
			{"garbage bmi", []byte{1, 2, 3, 4}, bits},
		} {
			t.Run(tc.name, func(t *testing.T) {
				e := playHarness(ParseOptions{Strict: true})
				rec := extPenDIBRecord(PS_SOLID|PS_COSMETIC, BS_DIBPATTERN, 0, tc.bmi, tc.bits)
				if err := e.playRecord(EMR_EXTCREATEPEN, rec); err != nil {
					t.Fatalf("bad DIB should not fail pen creation: %v", err)
				}
				p := e.dc.objects[1].(*penObj)
				if p.pattern != nil {
					t.Fatalf("bad DIB produced pattern %T", p.pattern)
				}
				if p.brushStyle != BS_DIBPATTERN || p.extended != true {
					t.Fatalf("pen not created with metadata: %+v", p)
				}
			})
		}
	})
	t.Run("decode limits leave pattern nil but keep pen", func(t *testing.T) {
		lim := DefaultLimits()
		lim.MaxImagePixels = 1
		e := playHarness(ParseOptions{Strict: true, Limits: lim})
		rec := extPenDIBRecord(PS_SOLID|PS_COSMETIC, BS_DIBPATTERN, 0, bmi, bits)
		if err := e.playRecord(EMR_EXTCREATEPEN, rec); err != nil {
			t.Fatalf("limits should not reject structurally valid pen: %v", err)
		}
		if p := e.dc.objects[1].(*penObj); p.pattern != nil {
			t.Fatalf("over-limit DIB decoded: %T", p.pattern)
		}

		lim2 := DefaultLimits()
		lim2.MaxImageBytes = 4
		e2 := playHarness(ParseOptions{Strict: true, Limits: lim2})
		if err := e2.playRecord(EMR_EXTCREATEPEN, rec); err != nil {
			t.Fatalf("MaxImageBytes: %v", err)
		}
		if p := e2.dc.objects[1].(*penObj); p.pattern != nil {
			t.Fatalf("over-byte-limit DIB decoded: %T", p.pattern)
		}
	})
	t.Run("BS_PATTERN never decodes", func(t *testing.T) {
		e := playHarness(ParseOptions{Strict: true})
		rec := extPenDIBRecord(PS_SOLID|PS_COSMETIC, BS_PATTERN, 0, bmi, bits)
		if err := e.playRecord(EMR_EXTCREATEPEN, rec); err != nil {
			t.Fatalf("BS_PATTERN: %v", err)
		}
		if p := e.dc.objects[1].(*penObj); p.pattern != nil {
			t.Fatalf("BS_PATTERN decoded DIB: %T", p.pattern)
		}
	})
	t.Run("BS_SOLID ignores DIB ranges semantically", func(t *testing.T) {
		e := playHarness(ParseOptions{Strict: true})
		f := extPenFields{ih: 1, style: PS_SOLID | PS_COSMETIC, width: 1, brushStyle: BS_SOLID}
		// 合法的零 offset/size 对，直接走固定布局即可。
		if err := e.playRecord(EMR_EXTCREATEPEN, f.bytes()); err != nil {
			t.Fatalf("solid: %v", err)
		}
		if p := e.dc.objects[1].(*penObj); p.pattern != nil {
			t.Fatalf("BS_SOLID decoded pattern: %T", p.pattern)
		}
	})
}

func TestPlayExtCreatePenDIBRanges(t *testing.T) {
	bmi := bCat(bih(1, 1, 32, biBitfields, 0), bU32(0xFF0000), bU32(0xFF00), bU32(0xFF))
	bits := bU32(0x00112233)
	build := func(entries int, offBmi, cbBmi, offBits, cbBits uint32, payload []byte) []byte {
		body := bCat(
			bU32(1),
			bU32(offBmi), bU32(cbBmi), bU32(offBits), bU32(cbBits),
			bU32(PS_SOLID|PS_COSMETIC), bU32(1), bU32(BS_DIBPATTERN),
			[]byte{0, 0, 0, 0}, bU32(0), bU32(uint32(entries)),
		)
		for i := 0; i < entries; i++ {
			body = append(body, bU32(2)...)
		}
		body = append(body, payload...)
		return rawRec(EMR_EXTCREATEPEN, body)
	}
	// 成功布局：顺序、逆向（header 在 bits 之后）、有 gap、额外尾部 padding。
	success := []struct {
		name string
		n    int
		rec  []byte
	}{
		{"standard separate", 0, build(0, 52, uint32(len(bmi)), 52+uint32(len(bmi)), uint32(len(bits)), bCat(bmi, bits))},
		{"reversed layout with gaps", 0, build(0, 52+4+uint32(len(bits)), uint32(len(bmi)), 52+4, uint32(len(bits)), bCat(make([]byte, 4), bits, make([]byte, 4), bmi, make([]byte, 16)))},
		{"inline bits in bmi", 0, func() []byte {
			inline := bCat(bmi, bits)
			return build(0, 52, uint32(len(inline)), 0, 0, inline)
		}()},
		{"entries shift data start", 2, build(2, 60, uint32(len(bmi)), 60+uint32(len(bmi)), uint32(len(bits)), bCat(bmi, bits))},
		{"no dib ranges", 0, build(0, 0, 0, 0, 0, nil)},
	}
	for _, tc := range success {
		t.Run(tc.name, func(t *testing.T) {
			e := playHarness(ParseOptions{Strict: true})
			if err := e.playRecord(EMR_EXTCREATEPEN, tc.rec); err != nil {
				t.Fatalf("valid ranges rejected: %v", err)
			}
			if p := e.dc.objects[1].(*penObj); p == nil {
				t.Fatal("pen not stored")
			}
		})
	}
	// 失败布局：offset/size 半零、越界、重叠、未对齐（含 styles 后 dataStart 前移）。
	fail := []struct {
		name string
		rec  []byte
	}{
		{"offBmi set size zero", build(0, 52, 0, 0, 0, bmi)},
		{"offBmi zero size set", build(0, 0, 4, 0, 0, bmi)},
		{"offBits set size zero", build(0, 52, uint32(len(bmi)), 100, 0, bmi)},
		{"offBits zero size set", build(0, 52, uint32(len(bmi)), 0, 4, bmi)},
		{"bmi out of bounds", build(0, 52, 1000, 0, 0, bmi)},
		{"bmi before data start", build(0, 48, uint32(len(bmi)), 0, 0, bmi)},
		{"bits before entries end", build(2, 52, uint32(len(bmi)), 56, 4, bCat(bmi, bits))},
		{"bmi unaligned", build(0, 53, 4, 0, 0, bmi)},
		{"bits overflow", build(0, 52, uint32(len(bmi)), 0xFFFFFFFC, 16, bmi)},
		{"overlap equal", build(0, 52, 8, 52, 8, make([]byte, 16))},
		{"overlap partial", build(0, 52, 12, 60, 8, make([]byte, 24))},
	}
	for _, tc := range fail {
		t.Run(tc.name, func(t *testing.T) {
			e := playHarness(ParseOptions{Strict: true})
			err := e.playRecord(EMR_EXTCREATEPEN, tc.rec)
			if !errors.Is(err, ErrInvalidEMF) {
				t.Fatalf("error=%v want ErrInvalidEMF", err)
			}
			if len(e.dc.objects) != 0 || e.dc.nextHandle != 0 {
				t.Fatalf("failed ranges changed DC: %v", e.dc.objects)
			}
			compat := playHarness(ParseOptions{})
			if err := compat.playRecord(EMR_EXTCREATEPEN, tc.rec); err != nil {
				t.Fatalf("compat: %v", err)
			}
			if len(compat.dc.objects) != 0 || len(compat.Diagnostics()) != 1 {
				t.Fatalf("compat state/diag: %v %+v", compat.dc.objects, compat.Diagnostics())
			}
		})
	}
}

func TestPlayExtCreatePenResourceAndLifecycle(t *testing.T) {
	full := extPenFields{ih: 1, style: PS_GEOMETRIC | PS_SOLID, width: 3, brushStyle: BS_SOLID, colorR: 9, colorG: 8, colorB: 7}.bytes()
	other := extPenFields{ih: 2, style: PS_COSMETIC | PS_SOLID, width: 1, brushStyle: BS_SOLID, colorR: 6}.bytes()

	e := playHarness(ParseOptions{Strict: true, Limits: Limits{MaxObjects: 1}})
	if err := e.playRecord(EMR_EXTCREATEPEN, full); err != nil {
		t.Fatalf("first pen: %v", err)
	}
	// 满 map 时创建新 handle 返回资源错误；不修改 map/nextHandle/当前笔。
	beforeCurrent := e.dc.pen
	err := e.playRecord(EMR_EXTCREATEPEN, other)
	var pe *ParseError
	if !errors.Is(err, ErrResourceLimit) || !errors.As(err, &pe) || pe.RecordType != EMR_EXTCREATEPEN {
		t.Fatalf("full map error=%v want ParseError ErrResourceLimit", err)
	}
	if len(e.dc.objects) != 1 || e.dc.nextHandle != 1 || e.dc.pen != beforeCurrent {
		t.Fatalf("resource failure changed DC: objects=%v next=%d pen=%p", e.dc.objects, e.dc.nextHandle, e.dc.pen)
	}
	// 满 map 但 handle 已存在：允许替换，且 nextHandle 不降级。
	if err := e.playRecord(EMR_EXTCREATEPEN, rawReplace(full, 1, PS_COSMETIC|PS_DOT, 1, BS_SOLID)); err != nil {
		t.Fatalf("replace existing handle with full map: %v", err)
	}
	if p := e.dc.objects[1].(*penObj); p.style != PS_COSMETIC|PS_DOT || p.width != 1 {
		t.Fatalf("replacement not stored: %+v", p)
	}
	// 兼容模式资源错误不返回错误也不发诊断（沿用 limitError 现有契约）。
	compat := playHarness(ParseOptions{Limits: Limits{MaxObjects: 1}})
	if err := compat.playRecord(EMR_EXTCREATEPEN, full); err != nil {
		t.Fatalf("compat first: %v", err)
	}
	if err := compat.playRecord(EMR_EXTCREATEPEN, other); err != nil {
		t.Fatalf("compat over limit: %v", err)
	}
	if len(compat.dc.objects) != 1 || len(compat.Diagnostics()) != 0 {
		t.Fatalf("compat over limit objects=%d diags=%+v", len(compat.dc.objects), compat.Diagnostics())
	}

	// 允许删除当前选中的对象，并立即恢复该类型的默认笔。
	life := playHarness(ParseOptions{Strict: true})
	if err := life.playRecord(EMR_EXTCREATEPEN, full); err != nil {
		t.Fatal(err)
	}
	if err := life.playRecord(EMR_EXTCREATEPEN, other); err != nil {
		t.Fatal(err)
	}
	oldPen := life.dc.pen
	// 选择 handle 1（扩展笔）后，当前指针切换；旧库存笔不属于 map。
	if !life.dc.selectObject(1) {
		t.Fatal("select ext pen failed")
	}
	selected := life.dc.pen
	if selected == oldPen || selected.width != 3 || selected.color.Red != 9 {
		t.Fatalf("selected pen=%+v", selected)
	}
	if !life.dc.deleteObject(1) {
		t.Fatal("delete currently selected ext pen failed")
	}
	if _, exists := life.dc.objects[1]; exists || life.dc.pen == selected || !reflect.DeepEqual(life.dc.pen, stockPen(7)) {
		t.Fatalf("deleting selected pen did not restore black stock pen: pen=%+v", life.dc.pen)
	}
	if life.dc.pen.width != 1 || life.dc.pen.style != PS_SOLID || life.dc.pen.extended || life.dc.pen.brushStyle != 0 || life.dc.pen.hatch != 0 || life.dc.pen.styleEntries != nil || life.dc.pen.pattern != nil {
		t.Fatalf("restored default pen contains extended fields: %+v", life.dc.pen)
	}
	if life.dc.deleteObject(1) {
		t.Fatal("deleted pen handle a second time")
	}
	if life.dc.selectObject(7|stockObjectFlag) != true {
		t.Fatal("select stock black pen failed")
	}
	if _, exists := life.dc.objects[2]; !exists || life.dc.nextHandle != 2 {
		t.Fatalf("deleting handle 1 changed other objects/nextHandle: objects=%d next=%d", len(life.dc.objects), life.dc.nextHandle)
	}
	if !life.dc.deleteObject(2) {
		t.Fatal("unselected ext pen not deletable")
	}

	// Save/Restore：保存点之前的扩展笔和选择可用；保存后新建对象不在快照中。
	sr := playHarness(ParseOptions{Strict: true})
	if err := sr.playRecord(EMR_EXTCREATEPEN, full); err != nil {
		t.Fatal(err)
	}
	if !sr.dc.selectObject(1) {
		t.Fatal("select before save")
	}
	savedPen := sr.dc.pen
	if savedPen == nil || savedPen.width != 3 || savedPen.color.Red != 9 {
		t.Fatalf("selected ext pen before save=%+v", savedPen)
	}
	sr.dc.saveDC()
	if err := sr.playRecord(EMR_EXTCREATEPEN, other); err != nil {
		t.Fatal(err)
	}
	if !sr.dc.selectObject(2) {
		t.Fatal("select after save")
	}
	if !sr.dc.restoreDC(-1) {
		t.Fatal("restore failed")
	}
	restoredPen, ok := sr.dc.objects[1].(*penObj)
	if !ok || sr.dc.pen != restoredPen || restoredPen == savedPen {
		t.Fatalf("restored DC pen/table links: pen=%p table=%p saved=%p", sr.dc.pen, restoredPen, savedPen)
	}
	if !reflect.DeepEqual(restoredPen, savedPen) || restoredPen.width != 3 || restoredPen.color.Red != 9 {
		t.Fatalf("restored ext pen=%+v want %+v", restoredPen, savedPen)
	}
	if _, exists := sr.dc.objects[2]; exists {
		t.Fatal("post-save pen unexpectedly present in restored table")
	}
	if sr.dc.stack != nil {
		t.Fatalf("restored DC kept snapshot stack: %+v", sr.dc.stack)
	}
}

func rawReplace(rec []byte, ih, style, width, brush uint32) []byte {
	out := append([]byte(nil), rec...)
	binary.LittleEndian.PutUint32(out[8:], ih)
	binary.LittleEndian.PutUint32(out[28:], style)
	binary.LittleEndian.PutUint32(out[32:], width)
	binary.LittleEndian.PutUint32(out[36:], brush)
	return out
}

func extPenDC(p *penObj) *deviceContext {
	dc := newDeviceContext()
	dc.pen = p
	return dc
}

func TestExtendedPenUnitsAndTransform(t *testing.T) {
	t.Run("cosmetic ignores world/window/viewport and follows device pixel scale only", func(t *testing.T) {
		dc := extPenDC(&penObj{extended: true, style: PS_SOLID | PS_COSMETIC, width: 1, brushStyle: BS_SOLID})
		if w := dc.penWidth(); w != 1 {
			t.Fatalf("default cosmetic width=%v want 1", w)
		}
		dc.world = XForm{M11: 4, M22: 6, Dx: 100, Dy: -50}
		dc.hasWorld = true
		dc.windowExt = SizeL{CX: 10, CY: 20}
		dc.viewExt = SizeL{CX: 100, CY: 200}
		dc.pixelScale = 2
		if w := dc.penWidth(); w != 2 {
			t.Fatalf("cosmetic with transform+pixelScale=%v want 2", w)
		}
		dc.mapMode = MM_ANISOTROPIC
		if w := dc.penWidth(); w != 2 {
			t.Fatalf("cosmetic mapMode=%v", w)
		}
		dc.pixelScale = 1
		if w := dc.penWidth(); w != 1 {
			t.Fatalf("cosmetic no pixelScale=%v", w)
		}
	})
	t.Run("geometric width follows composed device transform", func(t *testing.T) {
		p := &penObj{extended: true, style: PS_SOLID | PS_GEOMETRIC, width: 10, brushStyle: BS_SOLID}
		dc := extPenDC(p)
		// 默认单位：10 → 10。
		if w := dc.penWidth(); w != 10 {
			t.Fatalf("default geo=%v want 10", w)
		}
		// 非均匀 viewport 缩放：只沿逻辑 x 轴测量，(10,0)→设备(30,0)，宽度10→30。
		dc.windowExt = SizeL{CX: 10, CY: 10}
		dc.viewExt = SizeL{CX: 30, CY: 20}
		want := 30.0
		if w := dc.penWidth(); math.Abs(w-want) > 1e-9 {
			t.Fatalf("viewport scale geo=%v want %v", w, want)
		}
		// 加 world 缩放 M11=2,M22=4：逻辑 x 轴变为设备 (2*3, 0) = 6 倍，宽度10→60。
		dc.world = XForm{M11: 2, M22: 4}
		dc.hasWorld = true
		if w := dc.penWidth(); math.Abs(w-60) > 1e-9 {
			t.Fatalf("world+viewport geo=%v want 60", w)
		}
		// 旋转 90° 且各向异性：x 轴经旋转后落在 y 方向，viewport y 为 2 倍；逻辑(10,0)→世界(0,20)→设备(0,40)。
		dc.viewExt = SizeL{CX: 10, CY: 20}
		dc.world = XForm{M11: 0, M12: 2, M21: -2, M22: 0}
		if w := dc.penWidth(); math.Abs(w-40) > 1e-9 {
			t.Fatalf("rotated geo=%v want 40", w)
		}
		// pixelScale 再乘到设备结果上，结果80。
		dc.pixelScale = 2
		if w := dc.penWidth(); math.Abs(w-80) > 1e-9 {
			t.Fatalf("geo with pixelScale=%v want 80", w)
		}
	})
	t.Run("geometric below one clamps to one; zero declared width", func(t *testing.T) {
		// viewport 缩小到 0.05 倍：10→0.5，penWidth 下限 1。
		dc := extPenDC(&penObj{extended: true, style: PS_GEOMETRIC | PS_SOLID, width: 10, brushStyle: BS_SOLID})
		dc.windowExt = SizeL{CX: 100, CY: 100}
		dc.viewExt = SizeL{CX: 5, CY: 5}
		if w := dc.penWidth(); w != 1 {
			t.Fatalf("thin geo width=%v want clamp 1", w)
		}
		dc.pen.width = 0
		if w := dc.penWidth(); w != 1 {
			t.Fatalf("zero geo width=%v want 1", w)
		}
	})
	t.Run("uint32 max and extreme transform saturate to MaxFloat32", func(t *testing.T) {
		dc := extPenDC(&penObj{extended: true, style: PS_GEOMETRIC | PS_SOLID, width: 0xFFFFFFFF, brushStyle: BS_SOLID})
		if w := dc.penWidth(); math.IsInf(w, 0) || math.IsNaN(w) || w > math.MaxFloat32 || w <= 0 {
			t.Fatalf("default huge geo=%v", w)
		}
		// 默认单位下 uint32 max 精确可代表为 float64。
		if w := dc.penWidth(); w != float64(0xFFFFFFFF) {
			t.Fatalf("huge geo=%v want 4294967295", w)
		}
		dc.world = XForm{M11: math.MaxFloat32}
		dc.hasWorld = true
		if w := dc.penWidth(); w != float64(math.MaxFloat32) {
			t.Fatalf("overflow geo=%v want MaxFloat32", w)
		}
		// 斜向 hypot 可能超过 MaxFloat32，也须饱和，不能 Inf。
		dc.world = XForm{M11: math.MaxFloat32, M12: math.MaxFloat32}
		if w := dc.penWidth(); w != float64(math.MaxFloat32) {
			t.Fatalf("diagonal overflow=%v", w)
		}
		// 非有限 matrix/window 值也不能穿透 Inf/NaN。
		dc.world = XForm{M11: float32(math.NaN())}
		if w := dc.penWidth(); w != float64(math.MaxFloat32) {
			t.Fatalf("NaN geo=%v", w)
		}
		dc2 := extPenDC(&penObj{extended: true, style: PS_GEOMETRIC | PS_SOLID, width: 5, brushStyle: BS_SOLID})
		dc2.windowExt = SizeL{CX: 0, CY: 0} // 零 extent 回退 1，不能除零成 Inf。
		if w := dc2.penWidth(); w != 5 {
			t.Fatalf("zero window extent=%v", w)
		}
	})
	t.Run("cosmetic pixel scale saturation", func(t *testing.T) {
		dc := extPenDC(&penObj{extended: true, style: PS_COSMETIC | PS_SOLID, width: 1, brushStyle: BS_SOLID})
		dc.pixelScale = 1e300
		if w := dc.penWidth(); w != float64(math.MaxFloat32) {
			t.Fatalf("pixelScale overflow=%v want MaxFloat32", w)
		}
		dc.pixelScale = 10
		if w := dc.penWidth(); w != 10 {
			t.Fatalf("pixelScale=%v want 10", w)
		}
	})
}

func TestLegacyPenWidthFiniteGuard(t *testing.T) {
	dc := extPenDC(&penObj{width: 7, style: PS_SOLID}) // extended=false: legacy
	dc.world = XForm{M11: math.MaxFloat32}
	dc.hasWorld = true
	w := dc.penWidth()
	if math.IsInf(w, 0) || math.IsNaN(w) || w > math.MaxFloat32 || w <= 0 {
		t.Fatalf("legacy extreme width=%v", w)
	}
	if w != float64(math.MaxFloat32) {
		t.Fatalf("legacy overflow=%v want MaxFloat32", w)
	}
	dc.world = XForm{M11: float32(math.NaN())}
	w = dc.penWidth()
	if math.IsNaN(w) || math.IsInf(w, 0) || w != float64(math.MaxFloat32) {
		t.Fatalf("legacy NaN width=%v", w)
	}
	// 普通 legacy 笔仍跟随缩放且下限 1。
	dc2 := extPenDC(&penObj{width: 7, style: PS_SOLID})
	dc2.windowExt = SizeL{CX: 10, CY: 10}
	dc2.viewExt = SizeL{CX: 30, CY: 30}
	if got := dc2.penWidth(); got != 21 {
		t.Fatalf("legacy scaled=%v want 21", got)
	}
}

func TestExtendedPenDashUnits(t *testing.T) {
	t.Run("geometric userstyle preserves fractional order and odd count", func(t *testing.T) {
		entries := []uint32{3, 1, 7}
		dc := extPenDC(&penObj{extended: true, style: PS_USERSTYLE | PS_GEOMETRIC, width: 2, brushStyle: BS_SOLID, styleEntries: entries})
		dc.windowExt = SizeL{CX: 10, CY: 10}
		dc.viewExt = SizeL{CX: 25, CY: 25} // 缩放 2.5 → 7.5 2.5 17.5
		got := dc.extendedPenDash()
		want := []float64{7.5, 2.5, 17.5}
		if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
			t.Fatalf("dash=%v want %v", got, want)
		}
		// 返回数组是拷贝：修改返回值不影响已保存的 entries 或后续调用。
		got[0] = 999
		if dc.pen.styleEntries[0] != 3 || dc.extendedPenDash()[0] != 7.5 {
			t.Fatalf("dash aliases stored entries: %v", dc.pen.styleEntries)
		}
	})
	t.Run("cosmetic userstyle ignores world/window/viewport uses pixelScale", func(t *testing.T) {
		dc := extPenDC(&penObj{extended: true, style: PS_USERSTYLE | PS_COSMETIC, width: 1, brushStyle: BS_SOLID, styleEntries: []uint32{4, 2}})
		dc.world = XForm{M11: 4, M22: 4}
		dc.hasWorld = true
		dc.windowExt = SizeL{CX: 1, CY: 1}
		dc.viewExt = SizeL{CX: 8, CY: 8}
		if got := dc.extendedPenDash(); len(got) != 2 || got[0] != 4 || got[1] != 2 {
			t.Fatalf("cosmetic dash with transform=%v want [4 2]", got)
		}
		dc.pixelScale = 2.5
		if got := dc.extendedPenDash(); len(got) != 2 || got[0] != 10 || got[1] != 5 {
			t.Fatalf("cosmetic dash with pixelScale=%v want [10 5]", got)
		}
	})
	t.Run("all zero or empty falls back to solid", func(t *testing.T) {
		for _, entries := range [][]uint32{nil, {}, {0}, {0, 0, 0}} {
			dc := extPenDC(&penObj{extended: true, style: PS_USERSTYLE | PS_GEOMETRIC, width: 3, brushStyle: BS_SOLID, styleEntries: entries})
			if got := dc.extendedPenDash(); got != nil {
				t.Fatalf("entries=%v dash=%v want nil solid fallback", entries, got)
			}
		}
	})
	t.Run("mixed zero entries preserved and tiny values not rounded to integer", func(t *testing.T) {
		dc := extPenDC(&penObj{extended: true, style: PS_USERSTYLE | PS_GEOMETRIC, width: 1, brushStyle: BS_SOLID, styleEntries: []uint32{0, 1, 2, 0, 3, 4}})
		dc.windowExt = SizeL{CX: 1000, CY: 1000}
		dc.viewExt = SizeL{CX: 5, CY: 5} // 0.005 倍：1→0.005, 2→0.01...
		got := dc.extendedPenDash()
		if len(got) != 6 || got[0] != 0 || math.Abs(got[1]-0.005) > 1e-12 || math.Abs(got[2]-0.01) > 1e-12 || math.Abs(got[4]-0.015) > 1e-12 || math.Abs(got[5]-0.02) > 1e-12 {
			t.Fatalf("fractional dash=%v", got)
		}
	})
	t.Run("huge entries saturate", func(t *testing.T) {
		dc := extPenDC(&penObj{extended: true, style: PS_USERSTYLE | PS_GEOMETRIC, width: 2, brushStyle: BS_SOLID, styleEntries: []uint32{0xFFFFFFFF, 1}})
		dc.world = XForm{M11: math.MaxFloat32}
		dc.hasWorld = true
		got := dc.extendedPenDash()
		if len(got) != 2 || got[0] != float64(math.MaxFloat32) || got[1] != float64(math.MaxFloat32) {
			t.Fatalf("huge dash=%v", got)
		}
	})
	t.Run("only userstyle extended returns dash", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			pen  *penObj
		}{
			{"legacy userstyle", &penObj{style: PS_USERSTYLE | PS_GEOMETRIC, width: 2, styleEntries: []uint32{3, 1}}},
			{"extended solid", &penObj{extended: true, style: PS_SOLID | PS_GEOMETRIC, width: 2, styleEntries: []uint32{3, 1}}},
			{"extended dash entries ignored", &penObj{extended: true, style: PS_DASH | PS_COSMETIC, width: 1, styleEntries: []uint32{3, 1}}},
			{"nil pen", nil},
		} {
			dc := extPenDC(tc.pen)
			if got := dc.extendedPenDash(); got != nil {
				t.Fatalf("%s dash=%v want nil", tc.name, got)
			}
		}
	})
}

func TestExtendedPenHasPen(t *testing.T) {
	for _, tc := range []struct {
		name string
		pen  *penObj
		want bool
	}{
		{"nil", nil, false},
		{"legacy null line", &penObj{style: PS_NULL}, false},
		{"extended null line", &penObj{extended: true, style: PS_NULL | PS_GEOMETRIC, brushStyle: BS_NULL}, false},
		{"extended solid line with BS_NULL brush style", &penObj{extended: true, style: PS_SOLID, brushStyle: BS_NULL}, false},
		{"extended null line but non-null brush style", &penObj{extended: true, style: PS_NULL, brushStyle: BS_SOLID}, false},
		{"extended geometric solid", &penObj{extended: true, style: PS_GEOMETRIC | PS_SOLID, brushStyle: BS_SOLID}, true},
		{"extended hatched", &penObj{extended: true, style: PS_COSMETIC | PS_DASH, brushStyle: BS_HATCHED}, true},
		{"legacy zero-value brush style still has pen", &penObj{style: PS_SOLID, width: 2}, true},
	} {
		if got := extPenDC(tc.pen).hasPen(); got != tc.want {
			t.Fatalf("%s hasPen=%v want %v", tc.name, got, tc.want)
		}
	}
	dc := extPenDC(&penObj{extended: true, style: PS_GEOMETRIC | PS_NULL, brushStyle: BS_NULL, color: ColorRef{Red: 255}})
	if c := dc.penColor(); c.R != 0 || c.G != 0 || c.B != 0 || c.A != 255 {
		t.Fatalf("no-pen color=%v want opaque black", c)
	}
}
