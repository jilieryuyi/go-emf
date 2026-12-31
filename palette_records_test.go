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

func paletteCreateRec(ih uint32, entries ...color.RGBA) []byte {
	body := bCat(bU32(ih), bU16(logPaletteVersion), bU16(uint16(len(entries))))
	for _, c := range entries {
		body = append(body, c.R, c.G, c.B, 0x7F) // Flags/Reserved MUST be ignored.
	}
	return rawRec(EMR_CREATEPALETTE, body)
}

func paletteSetRec(ih, start, count uint32, entries ...color.RGBA) []byte {
	body := bCat(bU32(ih), bU32(start), bU32(count))
	for _, c := range entries {
		body = append(body, c.R, c.G, c.B, 0xC3)
	}
	return rawRec(EMR_SETPALETTEENTRIES, body)
}

func paletteResizeRec(ih, n uint32) []byte {
	return rawRec(EMR_RESIZEPALETTE, bCat(bU32(ih), bU32(n)))
}

func paletteSelectRec(ih uint32) []byte { return rawRec(EMR_SELECTPALETTE, bU32(ih)) }

func TestDCCloneObjectGraphIsolation(t *testing.T) {
	// 同一对象的别名必须共享克隆；对象字段和 slice 与 live 隔离。
	// pattern 仅作为只读已解码像素，允许共享 backing。
	pattern := image.NewRGBA(image.Rect(0, 0, 1, 1))
	pattern.SetRGBA(0, 0, color.RGBA{R: 101, G: 102, B: 103, A: 255})
	brush := &brushObj{brush: LogBrush{Style: BS_DIBPATTERNPT, Color: ColorRef{Red: 1}}, pattern: pattern}
	pen := &penObj{width: 7, extended: true, styleEntries: []uint32{1, 2}, pattern: pattern}
	font := &fontObj{height: 17, weight: 700, face: "clone-face"}
	pal := &paletteObj{entries: []color.RGBA{{R: 25, G: 26, B: 27, A: 255}, {R: 28, A: 255}}}
	cs := &colorSpaceObj{kind: EMR_CREATECOLORSPACEW, data: []byte{1, 2, 3, 4}}
	rgn := &regionObj{rects: []RectL{{0, 0, 3, 3}, {4, 2, 8, 9}}, canonical: true}
	dc := newDeviceContext()
	dc.nextHandle = 7
	dc.objects[1], dc.objects[2], dc.objects[3] = brush, brush, pen
	dc.objects[4], dc.objects[5], dc.objects[6], dc.objects[7] = font, pal, cs, rgn
	dc.clip = &regionObj{rects: []RectL{{0, 0, 11, 12}}, canonical: true}
	dc.metaClip = &regionObj{rects: []RectL{{3, 4, 7, 8}}, canonical: true}
	dc.path.pts = []pathPoint{{Move: true, P: PointL{1, 2}}, {P: PointL{3, 4}}}
	dc.textDx = []int32{5, 6}
	for _, h := range []uint32{1, 2, 3, 4, 5, 6} {
		if !dc.selectObject(h) {
			t.Fatalf("select handle %d", h)
		}
	}
	cp := dc.clone()
	for _, tc := range []struct {
		h    uint32
		live gdiObject
	}{
		{1, brush}, {2, brush}, {3, pen}, {4, font}, {5, pal}, {6, cs}, {7, rgn},
	} {
		if reflect.ValueOf(cp.objects[tc.h]).Pointer() == reflect.ValueOf(tc.live).Pointer() {
			t.Fatalf("cloned object %d aliases live %T", tc.h, tc.live)
		}
		if !reflect.DeepEqual(cp.objects[tc.h], tc.live) {
			t.Fatalf("cloned object %d differs from source: %#v vs %#v", tc.h, cp.objects[tc.h], tc.live)
		}
	}
	if cp.objects[1] != cp.objects[2] {
		t.Fatal("aliases of the same table object got separate clones")
	}
	if cp.brush != cp.objects[2] || cp.pen != cp.objects[3] || cp.font != cp.objects[4] || cp.palette != cp.objects[5] || cp.colorSpace != cp.objects[6] {
		t.Fatal("cloned selections are not linked to the cloned table")
	}
	if cp.clip == dc.clip || cp.metaClip == dc.metaClip || cp.stack != nil || cp.nextHandle != 7 {
		t.Fatal("clone shares clip/stack or loses table metadata")
	}
	if cp.objects[1].(*brushObj).pattern != pattern || cp.objects[3].(*penObj).pattern != pattern {
		t.Fatal("read-only pattern backing should be shared")
	}
	// 修改 live 的每个可变字段/切片，克隆必须保持不变。
	brush.brush.Color.Red = 88
	pen.styleEntries[0] = 99
	pen.width = 16
	font.face = "changed"
	pal.entries[0].G = 77
	cs.data[0] = 55
	rgn.rects[0].Left = 99
	dc.clip.rects[0].Right = 88
	dc.metaClip.rects[0].Bottom = 77
	dc.path.pts[0].P.X = 66
	dc.textDx[0] = 55
	if b := cp.objects[1].(*brushObj); b.brush.Color.Red != 1 || b.brush.Style != BS_DIBPATTERNPT {
		t.Fatalf("clone brush changed with source: %+v", b)
	}
	if p := cp.objects[3].(*penObj); p.width != 7 || !p.extended || !reflect.DeepEqual(p.styleEntries, []uint32{1, 2}) {
		t.Fatalf("clone pen changed with source: %+v", p)
	}
	if f := cp.objects[4].(*fontObj); f.face != "clone-face" || f.height != 17 || f.weight != 700 {
		t.Fatalf("clone font changed with source: %+v", f)
	}
	if p := cp.objects[5].(*paletteObj); p.entries[0] != (color.RGBA{R: 25, G: 26, B: 27, A: 255}) || p.entries[1].R != 28 {
		t.Fatalf("clone palette changed with source: %v", p.entries)
	}
	if s := cp.objects[6].(*colorSpaceObj); !reflect.DeepEqual(s.data, []byte{1, 2, 3, 4}) || s.kind != EMR_CREATECOLORSPACEW {
		t.Fatalf("clone color space changed with source: %+v", s)
	}
	if r := cp.objects[7].(*regionObj); r.rects[0].Left != 0 || !r.canonical || len(r.rects) != 2 {
		t.Fatalf("clone region changed with source: %+v", r)
	}
	if cp.clip.rects[0].Right != 11 || cp.metaClip.rects[0].Bottom != 8 || cp.path.pts[0].P.X != 1 || cp.textDx[0] != 5 {
		t.Fatal("clone clip/path/text state changed with source")
	}
	// 反方向修改克隆也不能影响 live。
	cpPal := cp.objects[5].(*paletteObj)
	cpPal.entries[1] = color.RGBA{R: 222, A: 255}
	cpPen := cp.objects[3].(*penObj)
	cpPen.styleEntries[1] = 33
	cpRegion := cp.objects[7].(*regionObj)
	cpRegion.rects[1].Right = 12
	if pal.entries[1] != (color.RGBA{R: 28, A: 255}) || pen.styleEntries[1] != 2 || rgn.rects[1].Right != 8 {
		t.Fatal("mutating cloned objects leaked into live objects")
	}
	if cp.brush != cp.objects[1] || cp.palette != cpPal {
		t.Fatal("clone selections stopped aliasing their table entries")
	}

	// stock 选中对象不在表内，也必须是独立快照。
	dc.brush, dc.pen, dc.font, dc.palette, dc.colorSpace = stockBrush(0), stockPen(7), nil, nil, nil
	snapshot := dc.clone()
	dc.brush.brush.Color.Red = 4
	dc.pen.color.Green = 5
	if snapshot.brush == dc.brush || snapshot.brush.brush.Color.Red != 255 || snapshot.pen == dc.pen || snapshot.pen.color.Green != 0 {
		t.Fatal("stock snapshot aliases the live stock object")
	}
	if snapshot.font != nil || snapshot.palette != nil || snapshot.colorSpace != nil {
		t.Fatal("clone did not preserve nil selections")
	}
	empty := newDeviceContext()
	empty.objects = nil
	if e := empty.clone(); e.objects == nil || len(e.objects) != 0 || e.brush == empty.brush || e.pen == empty.pen {
		t.Fatal("clone of nil map or default stock selection is not independent")
	}
	if (*regionObj)(nil).clone() != nil {
		t.Fatal("nil region clone must remain nil")
	}
}

func TestDCCloneDeleteSelectedAndAliases(t *testing.T) {
	dc := newDeviceContext()
	shared := &paletteObj{entries: []color.RGBA{{R: 4, A: 255}, {R: 8, A: 255}}}
	dc.nextHandle = 3
	dc.objects[1], dc.objects[2] = shared, shared
	dc.objects[3] = &regionObj{rects: []RectL{{0, 0, 2, 2}}}
	if !dc.selectObject(1) {
		t.Fatal("select palette alias 1")
	}
	cp := dc.clone()
	if cp.objects[1] != cp.objects[2] || cp.palette != cp.objects[1] || cp.palette == shared {
		t.Fatal("clone did not remap palette alias and selection together")
	}
	// 删除未选中的别名保留其余句柄及数据；当前选中字段以对象指针识别，
	// 因此删除与当前选中共享实例的另一个句柄也会解除选中。
	other := &paletteObj{entries: []color.RGBA{{R: 12, A: 255}}}
	cp.objects[4] = other
	if !cp.selectObject(4) {
		t.Fatal("select independent palette")
	}
	if !cp.deleteObject(2) {
		t.Fatal("delete unselected alias")
	}
	if cp.palette != cp.objects[4] || cp.palette != other || len(cp.palette.entries) != 1 || len(cp.objects) != 3 {
		t.Fatal("deleting unrelated handle damaged current selection")
	}
	if cp.objects[1] != shared && cp.objects[1] == nil || len(cp.objects[1].(*paletteObj).entries) != 2 || cp.deleteObject(2) {
		t.Fatal("delete alias did not remove only its handle or was not idempotent")
	}
	if cp.selectObject(1); !cp.deleteObject(1) || cp.palette != nil {
		t.Fatalf("delete selected handle: palette=%v", cp.palette)
	}
	if _, exists := cp.objects[2]; exists {
		t.Fatal("deleted handle still present")
	}
	if dc.palette != shared || dc.objects[2] != shared || shared.entries[0].R != 4 || cp.objects[3] == dc.objects[3] || len(cp.objects) != 2 {
		t.Fatal("clone deletion or mutation changed live DC")
	}
	if !cp.deleteObject(0) == false || !cp.deleteObject(3) || len(cp.objects) != 1 || cp.palette != nil {
		t.Fatal("deleting unselected region damaged unrelated state")
	}
}

func TestStockDefaultPaletteLocalSubstitute(t *testing.T) {
	got := stockDefaultPalette()
	if len(got.entries) != 256 {
		t.Fatalf("default palette substitute len=%d", len(got.entries))
	}
	// 前 20 项为 Windows 默认静态系统调色板（与参考渲染器实测一致）。
	static := []color.RGBA{
		{0, 0, 0, 255}, {128, 0, 0, 255}, {0, 128, 0, 255}, {128, 128, 0, 255},
		{0, 0, 128, 255}, {128, 0, 128, 255}, {0, 128, 128, 255}, {192, 192, 192, 255},
		{192, 220, 192, 255}, {166, 202, 240, 255}, {255, 251, 240, 255}, {160, 160, 164, 255},
		{128, 128, 128, 255}, {255, 0, 0, 255}, {0, 255, 0, 255}, {255, 255, 0, 255},
		{0, 0, 255, 255}, {255, 0, 255, 255}, {0, 255, 255, 255}, {255, 255, 255, 255},
	}
	for i := 0; i < 256; i++ {
		want := color.RGBA{A: 255}
		if i < len(static) {
			want = static[i]
		}
		if got.entries[i] != want {
			t.Fatalf("default palette entry %d = %v, want %v", i, got.entries[i], want)
		}
	}
	// 每次选择分配独立对象，不复用可被后续修改的单例。
	dc := newDeviceContext()
	if !dc.selectObject(stockObjectFlag | defaultPaletteStockID) {
		t.Fatal("select DEFAULT_PALETTE")
	}
	first := dc.palette
	first.entries[0].R = 42
	if !dc.selectObject(stockObjectFlag|defaultPaletteStockID) || dc.palette == first || dc.palette.entries[0].R != 0 {
		t.Fatal("DEFAULT_PALETTE selection reuses a mutable instance")
	}
}

func TestPlayRecordPaletteFraming(t *testing.T) {
	header := func(typ, declared uint32, body []byte) []byte {
		return bCat(bU32(typ), bU32(declared), body)
	}
	createBody := bCat(bU32(1), bU16(logPaletteVersion), bU16(1), []byte{1, 2, 3, 0})
	setBody := bCat(bU32(1), bU32(0), bU32(1), []byte{1, 2, 3, 0})
	selectBody := bU32(1)
	resizeBody := bCat(bU32(1), bU32(1))
	withDecl := func(typ, declared uint32, body []byte) []byte {
		rec := rawRec(typ, body)
		binary.LittleEndian.PutUint32(rec[4:8], declared)
		return rec
	}
	// Each malformed record is rejected before state mutation. The palette
	// record families are local implementations; case list also covers the
	// public regression cases in existing tests.
	cases := []struct {
		name string
		typ  uint32
		rec  []byte
		kind error
		want string
	}{
		{"create short", EMR_CREATEPALETTE, header(EMR_CREATEPALETTE, 12, []byte{1, 2, 3, 4}), ErrTruncated, "create"},
		{"create unaligned", EMR_CREATEPALETTE, withDecl(EMR_CREATEPALETTE, 21, createBody), ErrInvalidEMF, "create"},
		{"create underfixed", EMR_CREATEPALETTE, withDecl(EMR_CREATEPALETTE, 12, createBody), ErrInvalidEMF, "create"},
		{"create fixed fields but missing entry", EMR_CREATEPALETTE, withDecl(EMR_CREATEPALETTE, 16, createBody), ErrTruncated, "create"},
		{"create extends data", EMR_CREATEPALETTE, header(EMR_CREATEPALETTE, 44, createBody), ErrTruncated, "create"},
		{"create wrong version", EMR_CREATEPALETTE, rawRec(EMR_CREATEPALETTE, bCat(bU32(1), bU16(0x0299), bU16(1), []byte{1, 2, 3, 0})), ErrInvalidEMF, "create"},
		{"create zero entries", EMR_CREATEPALETTE, rawRec(EMR_CREATEPALETTE, bCat(bU32(1), bU16(logPaletteVersion), bU16(0))), ErrInvalidEMF, "create"},
		{"create short entries", EMR_CREATEPALETTE, rawRec(EMR_CREATEPALETTE, bCat(bU32(1), bU16(logPaletteVersion), bU16(2), []byte{1, 2, 3, 0})), ErrTruncated, "create"},
		{"select short", EMR_SELECTPALETTE, header(EMR_SELECTPALETTE, 0, nil), ErrTruncated, "select"},
		{"select wrong size", EMR_SELECTPALETTE, withDecl(EMR_SELECTPALETTE, 16, selectBody), ErrInvalidEMF, "select"},
		{"select zero handle", EMR_SELECTPALETTE, paletteSelectRec(0), ErrInvalidEMF, "select"},
		{"select wrong stock", EMR_SELECTPALETTE, paletteSelectRec(stockObjectFlag | 0x0E), ErrInvalidEMF, "select"},
		{"select unknown", EMR_SELECTPALETTE, paletteSelectRec(9), ErrInvalidEMF, "select"},
		{"select wrong type", EMR_SELECTPALETTE, paletteSelectRec(9), ErrInvalidEMF, "select-type"},
		{"set short", EMR_SETPALETTEENTRIES, header(EMR_SETPALETTEENTRIES, 16, []byte{1, 2, 3, 4}), ErrTruncated, "set"},
		{"set unaligned", EMR_SETPALETTEENTRIES, withDecl(EMR_SETPALETTEENTRIES, 21, setBody), ErrInvalidEMF, "set"},
		{"set underfixed", EMR_SETPALETTEENTRIES, withDecl(EMR_SETPALETTEENTRIES, 16, setBody), ErrInvalidEMF, "set"},
		{"set extends data", EMR_SETPALETTEENTRIES, header(EMR_SETPALETTEENTRIES, 40, setBody), ErrTruncated, "set"},
		{"set zero handle", EMR_SETPALETTEENTRIES, paletteSetRec(0, 0, 1, color.RGBA{R: 1}), ErrInvalidEMF, "set"},
		{"set unknown", EMR_SETPALETTEENTRIES, paletteSetRec(9, 0, 1, color.RGBA{R: 1}), ErrInvalidEMF, "set"},
		{"set wrong type", EMR_SETPALETTEENTRIES, paletteSetRec(9, 0, 1, color.RGBA{R: 1}), ErrInvalidEMF, "set-type"},
		{"set short payload", EMR_SETPALETTEENTRIES, rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(1), bU32(0), bU32(2), []byte{1, 2, 3, 0})), ErrTruncated, "set"},
		{"set start over max", EMR_SETPALETTEENTRIES, paletteSetRec(1, maxPaletteEntries+1, 0), ErrResourceLimit, "set"},
		{"set start max uint", EMR_SETPALETTEENTRIES, paletteSetRec(1, math.MaxUint32, 1, color.RGBA{R: 1}), ErrResourceLimit, "set"},
		{"set count max uint", EMR_SETPALETTEENTRIES, paletteSetRec(1, 0, math.MaxUint32, color.RGBA{R: 1}), ErrResourceLimit, "set"},
		{"set end over max", EMR_SETPALETTEENTRIES, paletteSetRec(1, maxPaletteEntries-1, 2), ErrResourceLimit, "set"},
		{"resize short", EMR_RESIZEPALETTE, header(EMR_RESIZEPALETTE, 12, []byte{1, 2, 3, 4}), ErrTruncated, "resize"},
		{"resize wrong size", EMR_RESIZEPALETTE, withDecl(EMR_RESIZEPALETTE, 20, resizeBody), ErrInvalidEMF, "resize"},
		{"resize zero handle", EMR_RESIZEPALETTE, paletteResizeRec(0, 1), ErrInvalidEMF, "resize"},
		{"resize unknown", EMR_RESIZEPALETTE, paletteResizeRec(9, 1), ErrInvalidEMF, "resize"},
		{"resize wrong type", EMR_RESIZEPALETTE, paletteResizeRec(9, 1), ErrInvalidEMF, "resize-type"},
		{"resize zero count", EMR_RESIZEPALETTE, paletteResizeRec(1, 0), ErrInvalidEMF, "resize"},
		{"resize count too large", EMR_RESIZEPALETTE, paletteResizeRec(1, maxResizePaletteEntries+1), ErrInvalidEMF, "resize"},
	}
	goodCreate := paletteCreateRec(1, color.RGBA{R: 8, G: 16, B: 24})
	goodSet := paletteSetRec(1, 0, 1, color.RGBA{R: 32, G: 48})
	goodResize := paletteResizeRec(1, 222)
	goodSelect := paletteSelectRec(1)
	goodSelect2 := paletteSelectRec(2)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, strict := range []bool{true, false} {
				e := playHarness(ParseOptions{Strict: strict})
				e.off, e.idx = 44, 3
				stateTestPlayDirect(t, e, crdPen(9, 1, 1, 2, 3))
				switch tc.typ {
				case EMR_CREATEPALETTE:
					stateTestPlayDirect(t, e, paletteCreateRec(2, color.RGBA{R: 90}))
					stateTestPlayDirect(t, e, goodSelect2)
				case EMR_SELECTPALETTE:
					stateTestPlayDirect(t, e, goodCreate)
					stateTestPlayDirect(t, e, paletteCreateRec(2, color.RGBA{R: 90}))
					stateTestPlayDirect(t, e, goodSelect2)
				default:
					stateTestPlayDirect(t, e, goodCreate)
					stateTestPlayDirect(t, e, goodSelect)
				}
				e.off, e.idx = 44, 3
				before := e.dc.clone()
				selected := e.dc.palette
				penBefore := e.dc.pen
				err := e.playRecord(tc.typ, append([]byte(nil), tc.rec...))
				if strict {
					var pe *ParseError
					if !errors.As(err, &pe) || !errors.Is(pe.Kind, tc.kind) || pe.Offset != 44 || pe.RecordIndex != 3 || pe.RecordType != tc.typ || pe.Msg == "" {
						t.Fatalf("strict err = %#v, want %v at 44/3", err, tc.kind)
					}
					if len(e.Diagnostics()) != 0 {
						t.Fatalf("strict diagnostic: %+v", e.Diagnostics())
					}
				} else {
					if err != nil {
						t.Fatalf("compat err = %v", err)
					}
					ds := e.Diagnostics()
					if len(ds) != 1 || ds[0].RecordType != tc.typ || ds[0].Offset != 44 || ds[0].RecordIndex != 3 || ds[0].Message == "" {
						t.Fatalf("compat diagnostic = %+v", ds)
					}
				}
				// The malformed record must leave object values, selected
				// pointers, next handle and unrelated pen untouched.
				if !reflect.DeepEqual(e.dc.objects, before.objects) || e.dc.palette != selected || e.dc.nextHandle != before.nextHandle || e.dc.pen != penBefore {
					t.Fatalf("malformed record changed state (strict=%v)", strict)
				}
				if tc.typ != EMR_CREATEPALETTE && len(e.dc.objects[1].(*paletteObj).entries) != 1 {
					t.Fatal("rejected operation changed existing palette entries")
				}
				// The next well-formed palette operation still works.
				// CREATE 的框架拒绝用例使用全新句柄 1，其余已存在调色板。
				wantNext := goodCreate
				switch tc.typ {
				case EMR_SELECTPALETTE:
					wantNext = goodSelect
				case EMR_RESIZEPALETTE:
					wantNext = goodResize
				case EMR_SETPALETTEENTRIES:
					wantNext = goodSet
				}
				if err := e.playRecord(binary.LittleEndian.Uint32(wantNext), wantNext); err != nil {
					t.Fatalf("valid continuation: %v", err)
				}
				wantDiags := 0
				if !strict {
					wantDiags = 1
				}
				if len(e.Diagnostics()) != wantDiags {
					t.Fatalf("continuation diagnostics = %+v", e.Diagnostics())
				}
				if (tc.typ == EMR_CREATEPALETTE || tc.typ == EMR_SELECTPALETTE) && len(e.dc.objects) != 3 || (tc.typ == EMR_SETPALETTEENTRIES || tc.typ == EMR_RESIZEPALETTE) && len(e.dc.objects) != 2 {
					t.Fatalf("valid continuation objects=%d", len(e.dc.objects))
				}
				created := e.dc.objects[1].(*paletteObj)
				if tc.typ == EMR_CREATEPALETTE || tc.typ == EMR_SELECTPALETTE {
					if !reflect.DeepEqual(created.entries, []color.RGBA{{R: 8, G: 16, B: 24, A: 255}}) {
						t.Fatalf("CREATE continuation entries=%v", created.entries)
					}
				}
				if tc.typ == EMR_CREATEPALETTE && (e.dc.palette != selected || e.dc.palette != e.dc.objects[2]) {
					t.Fatal("valid CREATE continuation did not preserve its existing selection")
				}
				if tc.typ == EMR_SELECTPALETTE && e.dc.palette != created {
					t.Fatal("valid SELECT continuation did not select the existing palette")
				}
				if tc.typ == EMR_SETPALETTEENTRIES && (!reflect.DeepEqual(created.entries, []color.RGBA{{R: 32, G: 48, A: 255}}) || e.dc.palette != created) {
					t.Fatalf("valid SET continuation entries/selection invalid: %v", created.entries)
				}
				if tc.typ == EMR_RESIZEPALETTE && (len(created.entries) != 222 || created.entries[0] != (color.RGBA{R: 8, G: 16, B: 24, A: 255}) || e.dc.palette != created) {
					t.Fatal("valid RESIZE continuation did not resize the selected palette in place")
				}
			}
		})
	}
}

func TestPlayRecordPaletteWireOperations(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	if err := e.playRecord(EMR_CREATEPALETTE, paletteCreateRec(1,
		color.RGBA{R: 10, G: 20, B: 30}, color.RGBA{R: 40, G: 50, B: 60})); err != nil {
		t.Fatal(err)
	}
	pal := e.dc.objects[1].(*paletteObj)
	want := []color.RGBA{{R: 10, G: 20, B: 30, A: 255}, {R: 40, G: 50, B: 60, A: 255}}
	if !reflect.DeepEqual(pal.entries, want) {
		t.Fatalf("created entries=%v", pal.entries)
	}
	if len(e.Diagnostics()) != 0 || e.dc.nextHandle != 1 || len(e.dc.objects) != 1 {
		t.Fatal("valid create changed unexpected state")
	}
	if err := e.playRecord(EMR_SELECTPALETTE, paletteSelectRec(stockObjectFlag|0x0B)); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("wrong stock accepted: %v", err)
	}
	// Declared Size trims entries outside the declared record; padding bytes
	// within fixed fields are not misread as palette entries.
	// The count governs decoding; an appended undeclared entry is ignored.
	create := paletteCreateRec(2, color.RGBA{R: 70, G: 80, B: 90}, color.RGBA{R: 1})
	binary.LittleEndian.PutUint16(create[14:16], 1)
	if err := e.playRecord(EMR_CREATEPALETTE, create); err != nil {
		t.Fatalf("create with declared tail: %v", err)
	}
	if got := e.dc.objects[2].(*paletteObj).entries; !reflect.DeepEqual(got, []color.RGBA{{R: 70, G: 80, B: 90, A: 255}}) {
		t.Fatalf("create decoded beyond declared Size: %v", got)
	}
	// Select normal palette then DEFAULT_PALETTE; trailing bytes beyond a
	// declared 12-byte record are ignored by this parser.
	sel := append(paletteSelectRec(1), []byte{1, 2, 3, 4}...)
	if err := e.playRecord(EMR_SELECTPALETTE, sel); err != nil || e.dc.palette != pal {
		t.Fatalf("select handle 1: %v", err)
	}
	if err := e.playRecord(EMR_SELECTPALETTE, paletteSelectRec(stockObjectFlag|defaultPaletteStockID)); err != nil {
		t.Fatalf("select stock default: %v", err)
	}
	stock := e.dc.palette
	if stock == nil || stock == pal || len(stock.entries) != 256 || stock.entries[0] != (color.RGBA{A: 255}) {
		t.Fatalf("stock palette selection=%v", stock)
	}
	// Missing/wrong type/out-of-range selections keep the current stock.
	for _, ih := range []uint32{9, stockObjectFlag, 0} {
		if err := e.playRecord(EMR_SELECTPALETTE, paletteSelectRec(ih)); err == nil || e.dc.palette != stock {
			t.Fatalf("select invalid handle %#x err=%v", ih, err)
		}
	}
	if err := e.playRecord(EMR_CREATEPALETTE, paletteCreateRec(4)); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("zero entry CREATE err=%v", err)
	}
	if err := e.playRecord(EMR_CREATEPALETTE, paletteCreateRec(4, color.RGBA{R: 9, A: 255})); err != nil {
		t.Fatal(err)
	}
	// SET with trailing data: declared Size includes fixed20 plus one entry;
	// the second trailing entry must be ignored.
	trailing := paletteSetRec(4, 1, 1, color.RGBA{R: 11, G: 22, B: 33}, color.RGBA{R: 1})
	binary.LittleEndian.PutUint32(trailing[4:8], 24)
	if err := e.playRecord(EMR_SETPALETTEENTRIES, trailing); err != nil {
		t.Fatalf("set declared one entry: %v", err)
	}
	p4 := e.dc.objects[4].(*paletteObj)
	if len(p4.entries) != 2 || p4.entries[0] != (color.RGBA{R: 9, A: 255}) || p4.entries[1] != (color.RGBA{R: 11, G: 22, B: 33, A: 255}) {
		t.Fatalf("declared SET entries=%v", p4.entries)
	}
	// Zero count is no-op at Start 0 and beyond current length.
	for _, start := range []uint32{0, 3, maxPaletteEntries - 1} {
		if err := e.playRecord(EMR_SETPALETTEENTRIES, paletteSetRec(4, start, 0)); err != nil {
			t.Fatalf("zero SET start=%d: %v", start, err)
		}
	}
	if len(p4.entries) != 2 || !reflect.DeepEqual(p4.entries, []color.RGBA{{R: 9, A: 255}, {R: 11, G: 22, B: 33, A: 255}}) {
		t.Fatalf("zero SET changed palette: %v", p4.entries)
	}
	// Failure after partial-looking payload cannot partially overwrite entries.
	if err := e.playRecord(EMR_SETPALETTEENTRIES, rawRec(EMR_SETPALETTEENTRIES, bCat(bU32(4), bU32(0), bU32(3), make([]byte, 8)))); !errors.Is(err, ErrTruncated) {
		t.Fatalf("short SET err=%v", err)
	}
	if !reflect.DeepEqual(p4.entries, []color.RGBA{{R: 9, A: 255}, {R: 11, G: 22, B: 33, A: 255}}) {
		t.Fatalf("short SET modified entries: %v", p4.entries)
	}
	// Max local boundary fills opaque padding and writes one entry.
	if err := e.playRecord(EMR_SETPALETTEENTRIES, paletteSetRec(4, maxPaletteEntries-1, 1, color.RGBA{R: 111, G: 222, B: 123})); err != nil {
		t.Fatalf("SET max boundary: %v", err)
	}
	if len(p4.entries) != maxPaletteEntries || p4.entries[2] != (color.RGBA{A: 255}) || p4.entries[maxPaletteEntries-1] != (color.RGBA{R: 111, G: 222, B: 123, A: 255}) {
		t.Fatalf("SET max boundary length/contents invalid: len=%d", len(p4.entries))
	}
	// Resize: shrink retains a prefix, grow pads opaque, equal is stable.
	if err := e.playRecord(EMR_RESIZEPALETTE, paletteResizeRec(1, 1)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pal.entries, []color.RGBA{{R: 10, G: 20, B: 30, A: 255}}) {
		t.Fatalf("shrink entries=%v", pal.entries)
	}
	if err := e.playRecord(EMR_RESIZEPALETTE, paletteResizeRec(1, 1)); err != nil || len(pal.entries) != 1 {
		t.Fatalf("equal resize len=%d err=%v", len(pal.entries), err)
	}
	if err := e.playRecord(EMR_RESIZEPALETTE, paletteResizeRec(1, 3)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pal.entries, []color.RGBA{{R: 10, G: 20, B: 30, A: 255}, {A: 255}, {A: 255}}) {
		t.Fatalf("grow entries=%v", pal.entries)
	}
	// Wrong object family for SET/RESIZE.
	if err := e.playRecord(EMR_CREATEPEN, rawRec(EMR_CREATEPEN, bCat(bU32(5), bU32(PS_SOLID), bI32(1), bI32(0), []byte{1, 2, 3, 0}))); err != nil {
		t.Fatal(err)
	}
	for _, rec := range [][]byte{paletteSetRec(5, 0, 1, color.RGBA{R: 1}), paletteResizeRec(5, 1)} {
		typ := binary.LittleEndian.Uint32(rec[0:4])
		if err := e.playRecord(typ, rec); !errors.Is(err, ErrInvalidEMF) || len(e.Diagnostics()) != 0 {
			t.Fatalf("wrong type %s err=%v", RecordName(typ), err)
		}
	}
	// Deleting selected palette detaches it; subsequent SET fails without
	// changing live unrelated handles or installing a replacement object.
	if err := e.playRecord(EMR_SELECTPALETTE, paletteSelectRec(1)); err != nil {
		t.Fatal(err)
	}
	if !e.dc.deleteObject(1) || e.dc.palette != nil {
		t.Fatalf("deleted selected palette still selected or deletion failed: %v", e.dc.palette)
	}
	if err := e.playRecord(EMR_SETPALETTEENTRIES, paletteSetRec(1, 0, 0)); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("SET deleted palette err=%v", err)
	}
	if len(e.Diagnostics()) != 0 || len(e.dc.objects) != 3 || len(e.dc.objects[5].(*penObj).styleEntries) != 0 {
		t.Fatalf("valid palette operations left diagnostics or modified unrelated handles: objects=%d diags=%+v", len(e.dc.objects), e.Diagnostics())
	}
}

func TestPlayRecordPaletteSaveRestoreLifecycle(t *testing.T) {
	first := color.RGBA{R: 10, G: 20, B: 30, A: 255}
	second := color.RGBA{R: 40, G: 50, B: 60, A: 255}
	changed := color.RGBA{R: 70, G: 80, B: 90, A: 255}
	replacement := color.RGBA{R: 110, G: 120, B: 130, A: 255}
	create := paletteCreateRec(1, first, second)
	selectOne := paletteSelectRec(1)
	save := clipRecordExact(EMR_SAVEDC, nil)
	restore := clipRestoreRec(-1)
	setFirst := paletteSetRec(1, 0, 1, changed)
	grow := paletteResizeRec(1, 3)
	setSecond := paletteSetRec(1, 1, 1, replacement)
	deleteOne := rawRec(EMR_DELETEOBJECT, bU32(1))

	t.Run("live edits and deletion leave the saved palette intact", func(t *testing.T) {
		recs := [][]byte{create, selectOne, save, setFirst, grow}
		mid, dev := stateTestWire(t, recs...)
		stateTestNoDraw(t, dev)
		live, ok := mid.dc.objects[1].(*paletteObj)
		if !ok || mid.dc.palette != live || !reflect.DeepEqual(live.entries, []color.RGBA{changed, second, {A: 255}}) || len(mid.dc.stack) != 1 {
			t.Fatalf("edited live palette=%v selected=%v stack=%d", live, mid.dc.palette, len(mid.dc.stack))
		}
		savedPal, ok := mid.dc.stack[0].objects[1].(*paletteObj)
		if !ok || savedPal == live || mid.dc.stack[0].palette != savedPal || !reflect.DeepEqual(savedPal.entries, []color.RGBA{first, second}) {
			t.Fatalf("saved palette aliases or follows live edits: %v", savedPal)
		}
		afterDelete, dev := stateTestWire(t, append(append([][]byte{}, recs...), deleteOne)...)
		stateTestNoDraw(t, dev)
		if _, exists := afterDelete.dc.objects[1]; exists || afterDelete.dc.palette != nil || len(afterDelete.dc.objects) != 0 {
			t.Fatalf("deletion kept palette handle/selection: objects=%d selected=%v", len(afterDelete.dc.objects), afterDelete.dc.palette)
		}
		if kept := afterDelete.dc.stack[0].objects[1].(*paletteObj); kept == live || !reflect.DeepEqual(kept.entries, []color.RGBA{first, second}) {
			t.Fatalf("deleting live palette changed saved entries: %v", kept.entries)
		}
		restored, dev := stateTestWire(t, append(append([][]byte{}, recs...), deleteOne, restore)...)
		stateTestNoDraw(t, dev)
		pal, ok := restored.dc.objects[1].(*paletteObj)
		if !ok || restored.dc.palette != pal || !reflect.DeepEqual(pal.entries, []color.RGBA{first, second}) || len(restored.dc.objects) != 1 || restored.dc.nextHandle != 1 || len(restored.dc.stack) != 0 {
			t.Fatalf("restored palette/table: objects=%d next=%d stack=%d entries=%v", len(restored.dc.objects), restored.dc.nextHandle, len(restored.dc.stack), pal.entries)
		}
	})

	t.Run("nested restore picks the requested palette and reselects it", func(t *testing.T) {
		oldSave := append([][]byte{}, create, selectOne, save, setFirst, grow, save, setSecond, deleteOne)
		recs := append(append([][]byte{}, oldSave...), restore)
		toNewer, dev := stateTestWire(t, recs...)
		stateTestNoDraw(t, dev)
		newer, ok := toNewer.dc.objects[1].(*paletteObj)
		if !ok || toNewer.dc.palette != newer || !reflect.DeepEqual(newer.entries, []color.RGBA{changed, second, {A: 255}}) || len(toNewer.dc.stack) != 1 {
			t.Fatalf("restore newer snapshot: palette=%v selected=%v stack=%d", newer, toNewer.dc.palette, len(toNewer.dc.stack))
		}
		olderPal, ok := toNewer.dc.stack[0].objects[1].(*paletteObj)
		if !ok || olderPal == newer || toNewer.dc.stack[0].palette != olderPal || !reflect.DeepEqual(olderPal.entries, []color.RGBA{first, second}) {
			t.Fatal("restoring newer palette shared storage with or changed the older snapshot")
		}
		// Restore the newer snapshot, edit it, then restore the older snapshot:
		// the edits hit only the live clone and the older palette survives.
		recs = append(append([][]byte{}, recs...), setSecond, restore)
		toOlder, dev := stateTestWire(t, recs...)
		stateTestNoDraw(t, dev)
		oldest, ok := toOlder.dc.objects[1].(*paletteObj)
		if !ok || toOlder.dc.palette != oldest || !reflect.DeepEqual(oldest.entries, []color.RGBA{first, second}) || len(toOlder.dc.objects) != 1 || toOlder.dc.nextHandle != 1 || len(toOlder.dc.stack) != 0 {
			t.Fatalf("restore older snapshot: objects=%d next=%d stack=%d palette=%v selected=%v", len(toOlder.dc.objects), toOlder.dc.nextHandle, len(toOlder.dc.stack), oldest, toOlder.dc.palette)
		}
	})

	t.Run("selected default palette survives save and restore", func(t *testing.T) {
		stockSelect := paletteSelectRec(stockObjectFlag | defaultPaletteStockID)
		recs := [][]byte{create, stockSelect, save, setFirst, grow}
		mid, dev := stateTestWire(t, recs...)
		stateTestNoDraw(t, dev)
		liveStock := mid.dc.palette
		if liveStock == nil || liveStock == mid.dc.objects[1] || len(liveStock.entries) != 256 || liveStock.entries[0] != (color.RGBA{A: 255}) {
			t.Fatalf("live default palette substitute invalid: %v", liveStock)
		}
		savedStock := mid.dc.stack[0].palette
		if savedStock == nil || savedStock == liveStock || len(savedStock.entries) != 256 || savedStock.entries[0] != (color.RGBA{A: 255}) {
			t.Fatal("saved default palette is missing, aliased, or not the local substitute")
		}
		restored, dev := stateTestWire(t, append(append([][]byte{}, recs...), restore)...)
		stateTestNoDraw(t, dev)
		pal, ok := restored.dc.objects[1].(*paletteObj)
		if !ok || restored.dc.palette == nil || restored.dc.palette == pal || len(restored.dc.palette.entries) != 256 || restored.dc.palette.entries[0] != (color.RGBA{A: 255}) || !reflect.DeepEqual(pal.entries, []color.RGBA{first, second}) || len(restored.dc.stack) != 0 {
			t.Fatalf("restored default palette or untouched normal palette invalid: objects=%d selected=%v", len(restored.dc.objects), restored.dc.palette)
		}
	})
}
