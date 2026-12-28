package emf

import (
	"encoding/binary"
	"testing"
)

// textDevice 记录 drawText 时的 DC 临时文本状态与位置。
type textDevice struct {
	*recDevice
	xs      []float64
	ys      []float64
	opts    []uint32
	rects   []RectL
	valid   []bool
	dx      [][]int32
	gmode   []uint32
	exScale []float32
	eyScale []float32
}

func (d *textDevice) drawText(x, y float64, s string, dc *deviceContext) {
	d.xs = append(d.xs, x)
	d.ys = append(d.ys, y)
	d.opts = append(d.opts, dc.textOpts)
	d.rects = append(d.rects, dc.textRect)
	d.valid = append(d.valid, dc.textRectValid)
	d.dx = append(d.dx, append([]int32(nil), dc.textDx...))
	d.gmode = append(d.gmode, dc.textGraphicsMode)
	d.exScale = append(d.exScale, dc.textExScale)
	d.eyScale = append(d.eyScale, dc.textEyScale)
	d.recDevice.drawText(x, y, s, dc)
}

func newTextHarness() (*EMF, *textDevice) {
	td := &textDevice{recDevice: &recDevice{}}
	e := &EMF{
		dc:   *newDeviceContext(),
		plus: newPlusState(),
		dev:  td,
		opts: ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored},
	}
	return e, td
}

// emrTextBytes 编码 40 字节 EmrText；offsets 为相对记录起点的绝对偏移。
func emrTextBytes(ref PointL, nChars, offString, opts uint32, rect RectL, offDx uint32) []byte {
	return bCat(
		bI32(ref.X), bI32(ref.Y),
		bU32(nChars), bU32(offString),
		bU32(opts),
		bI32(rect.Left), bI32(rect.Top), bI32(rect.Right), bI32(rect.Bottom),
		bU32(offDx),
	)
}

// extTextOutRec 构造 76 字节固定头 + payload 的 EMR_EXTTEXTOUT 记录。
func extTextOutRec(typ uint32, payload []byte, ref PointL, nChars, opts uint32, rect RectL, gm uint32, ex, ey float32) []byte {
	body := bCat(
		make([]byte, 16),
		bU32(gm), bF32(ex), bF32(ey),
		emrTextBytes(ref, nChars, 76, opts, rect, 0),
		payload,
	)
	return rawRec(typ, body)
}

func TestPlayExtTextOutSpec(t *testing.T) {
	e, td := newTextHarness()
	e.playExtTextOut(nil, false)
	short := rawRec(EMR_EXTTEXTOUTA, make([]byte, 48))
	e.playExtTextOut(short, false)
	if len(td.texts) != 0 {
		t.Fatalf("short drew: %v", td.texts)
	}

	rec := extTextOutRec(EMR_EXTTEXTOUTA, []byte("ABC"), PointL{10, 20}, 3, 0, RectL{}, GM_COMPATIBLE, 1, 1)
	e.playExtTextOut(rec, false)
	if len(td.texts) != 1 || td.texts[0] != "ABC" || td.xs[0] != 10 || td.ys[0] != 20 {
		t.Fatalf("ansi texts=%v pos=%v/%v", td.texts, td.xs, td.ys)
	}
	if td.gmode[0] != GM_COMPATIBLE || td.exScale[0] != 1 || td.eyScale[0] != 1 || td.valid[0] {
		t.Fatalf("state gm=%v ex=%v ey=%v valid=%v", td.gmode[0], td.exScale[0], td.eyScale[0], td.valid[0])
	}
	if e.dc.textOpts != 0 || e.dc.textDx != nil || e.dc.textRectValid {
		t.Fatalf("state not cleared: %+v", e.dc)
	}

	bad := rawRec(EMR_EXTTEXTOUTA, bCat(make([]byte, 68), []byte("x")))
	e.playExtTextOut(bad, false)
	bad2 := rawRec(EMR_EXTTEXTOUTA, bCat(make([]byte, 16), bU32(GM_ADVANCED), bF32(2), bF32(3),
		emrTextBytes(PointL{}, 2, 0, 0, RectL{}, 0), []byte("ab")))
	e.playExtTextOut(bad2, false)
	if len(td.texts) != 1 {
		t.Fatalf("invalid drew: %v", td.texts)
	}

	wide := extTextOutRec(EMR_EXTTEXTOUTW, bCat(bU16('H'), bU16('i')), PointL{1, 2}, 2, 0, RectL{}, GM_ADVANCED, 1.5, 2.5)
	e.playExtTextOut(wide, true)
	if len(td.texts) != 2 || td.texts[1] != "Hi" || td.gmode[1] != GM_ADVANCED || td.exScale[1] != 1.5 || td.eyScale[1] != 2.5 {
		t.Fatalf("wide=%v gm=%v", td.texts, td.gmode)
	}

	e.dc.bkColor = ColorRef{Red: 1, Green: 2, Blue: 3}
	rc := RectL{Left: 1, Top: 2, Right: 11, Bottom: 12}
	opaque := extTextOutRec(EMR_EXTTEXTOUTA, []byte("O"), PointL{0, 0}, 1, ETO_OPAQUE, rc, 0, 1, 1)
	e.playExtTextOut(opaque, false)
	if len(td.solids) != 1 || td.solids[0] != e.dc.bkColor.RGBA() {
		t.Fatalf("opaque solids=%v", td.solids)
	}
	if len(td.valid) < 3 || !td.valid[2] {
		t.Fatalf("valid=%v", td.valid)
	}
	empty := extTextOutRec(EMR_EXTTEXTOUTA, []byte("E"), PointL{0, 0}, 1, ETO_OPAQUE, RectL{}, 0, 1, 1)
	e.playExtTextOut(empty, false)
	if len(td.solids) != 1 {
		t.Fatalf("empty rect opaque filled: %v", td.solids)
	}

	noRect := extTextOutRec(EMR_EXTTEXTOUTA, []byte("N"), PointL{0, 0}, 1, ETO_NO_RECT|ETO_CLIPPED, rc, 0, 1, 1)
	e.playExtTextOut(noRect, false)
	last := len(td.valid) - 1
	if td.valid[last] {
		t.Fatalf("no-rect valid: %v", td.valid)
	}

	dxPayload := bCat(bU32(5), bU32(7))
	recDx := func(payload []byte, opts uint32, offDx uint32, nChars uint32) []byte {
		body := bCat(make([]byte, 16), bU32(0), bF32(1), bF32(1),
			emrTextBytes(PointL{3, 4}, nChars, 76, opts, RectL{}, offDx), payload)
		return rawRec(EMR_EXTTEXTOUTA, body)
	}
	// payload "AB" + 8 字节 dx：字符串自 76，dx 自 78。
	e.playExtTextOut(recDx(bCat([]byte("AB"), dxPayload), 0, 78, 2), false)
	last = len(td.dx) - 1
	if len(td.dx[last]) != 2 || td.dx[last][0] != 5 || td.dx[last][1] != 7 {
		t.Fatalf("dx=%v", td.dx[last])
	}
	pdyPayload := bCat(bU32(5), bU32(1), bU32(6), bU32(2))
	e.playExtTextOut(recDx(bCat([]byte("AB"), pdyPayload), ETO_PDY, 78, 2), false)
	last = len(td.dx) - 1
	if len(td.dx[last]) != 4 || td.dx[last][3] != 2 {
		t.Fatalf("pdy dx=%v", td.dx[last])
	}
	e.playExtTextOut(recDx([]byte("AB"), 0, 9999, 2), false)
	e2, td2 := newTextHarness()
	e2.playExtTextOut(recDx([]byte("AB"), 0, 84, 2), false)
	if len(td2.dx[0]) != 0 {
		t.Fatalf("short dx not ignored: %v", td2.dx)
	}

	e.dc.textAlign = TA_UPDATECP
	e.dc.current = PointL{7, 8}
	e.dc.font = &fontObj{height: 14}
	before := len(td.texts)
	cu := extTextOutRec(EMR_EXTTEXTOUTA, []byte("XY"), PointL{10, 20}, 2, 0, RectL{}, 0, 1, 1)
	e.playExtTextOut(cu, false)
	if td.xs[before] != 7 || td.ys[before] != 8 {
		t.Fatalf("updatecp pos=%v/%v", td.xs[before], td.ys[before])
	}
	if e.dc.current.X <= 7 || e.dc.current.Y != 8 {
		t.Fatalf("updatecp current=%v", e.dc.current)
	}
	e.dc.current = PointL{1, 1}
	e.playExtTextOut(recDx(bCat([]byte("AB"), dxPayload), 0, 78, 2), false)
	if e.dc.current != (PointL{13, 1}) {
		t.Fatalf("updatecp dx current=%v", e.dc.current)
	}
	e.dc.current = PointL{1, 1}
	e.playExtTextOut(recDx(bCat([]byte("AB"), pdyPayload), ETO_PDY, 78, 2), false)
	if e.dc.current != (PointL{12, 4}) {
		t.Fatalf("updatecp pdy current=%v", e.dc.current)
	}
	e.dc.textAlign = TA_NOUPDATECP

	glyph := extTextOutRec(EMR_EXTTEXTOUTW, bCat(bU16(65), bU16(66)), PointL{0, 0}, 2, ETO_GLYPH_INDEX, RectL{}, 0, 1, 1)
	before = len(td.texts)
	e.playExtTextOut(glyph, true)
	if len(td.texts) != before {
		t.Fatalf("glyph index drew: %v", td.texts)
	}
}

func TestPlayPolyTextOutSpec(t *testing.T) {
	e, td := newTextHarness()
	e.playPolyTextOut(nil, false)
	if len(td.texts) != 0 {
		t.Fatal("nil polytextout drew")
	}
	e.playPolyTextOut(rawRec(EMR_POLYTEXTOUTA, make([]byte, 44)), false)
	if len(td.texts) != 0 {
		t.Fatal("short polytextout drew")
	}
	e.playPolyTextOut(rawRec(EMR_POLYTEXTOUTA, bCat(make([]byte, 16), bU32(0), bF32(1), bF32(1), bU32(0), make([]byte, 40))), false)
	if len(td.texts) != 0 {
		t.Fatal("zero cStrings drew")
	}

	// 两条 EmrText：首条有效、次条非法。字符串自 40+80=120。
	const str1 = uint32(120)
	body := make([]byte, 16)
	body = bCat(body,
		bU32(GM_ADVANCED), bF32(2), bF32(3), bU32(2),
		emrTextBytes(PointL{5, 6}, 2, str1, 0, RectL{}, 0),
		emrTextBytes(PointL{7, 8}, 2, 0, 0, RectL{}, 0),
		[]byte("AB"),
	)
	e.playPolyTextOut(rawRec(EMR_POLYTEXTOUTA, body), false)
	if len(td.texts) != 1 || td.texts[0] != "AB" || td.xs[0] != 5 || td.ys[0] != 6 {
		t.Fatalf("poly texts=%v pos=%v/%v", td.texts, td.xs, td.ys)
	}
	if td.gmode[0] != GM_ADVANCED || td.exScale[0] != 2 || td.eyScale[0] != 3 {
		t.Fatalf("poly gm=%v ex=%v ey=%v", td.gmode[0], td.exScale[0], td.eyScale[0])
	}

	// Wide 变体 + n 大于可容纳项数。
	bodyW := make([]byte, 16)
	bodyW = bCat(bodyW, bU32(0), bF32(1), bF32(1), bU32(5),
		emrTextBytes(PointL{0, 0}, 2, 80, 0, RectL{}, 0),
		bU16('O'), bU16('K'))
	e.playPolyTextOut(rawRec(EMR_POLYTEXTOUTW, bodyW), true)
	if len(td.texts) != 2 || td.texts[1] != "OK" {
		t.Fatalf("poly wide=%v", td.texts)
	}

	// 每项独立 ETO_OPAQUE。
	e.dc.bkColor = ColorRef{Red: 9, Green: 8, Blue: 7}
	rect := RectL{1, 2, 3, 4}
	bodyR := make([]byte, 16)
	bodyR = bCat(bodyR, bU32(0), bF32(1), bF32(1), bU32(1),
		emrTextBytes(PointL{0, 0}, 1, 80, ETO_OPAQUE, rect, 0),
		[]byte("Z"))
	e.playPolyTextOut(rawRec(EMR_POLYTEXTOUTA, bodyR), false)
	if len(td.solids) != 1 || td.solids[0] != e.dc.bkColor.RGBA() {
		t.Fatalf("poly opaque=%v", td.solids)
	}
}

func TestPlaySmallTextOutSpec(t *testing.T) {
	e, td := newTextHarness()
	e.playSmallTextOut(nil)
	e.playSmallTextOut(rawRec(EMR_SMALLTEXTOUT, bCat(make([]byte, 28), bU32(0), make([]byte, 16))))
	if len(td.texts) != 0 {
		t.Fatal("zero cChars drew")
	}

	body := bCat(
		bI32(15), bI32(25), bU32(2), bU32(0),
		bU32(GM_COMPATIBLE), bF32(1), bF32(1),
		make([]byte, 16),
		[]byte("hi"),
	)
	e.playSmallTextOut(rawRec(EMR_SMALLTEXTOUT, body))
	if len(td.texts) != 1 || td.texts[0] != "hi" || td.xs[0] != 15 || td.ys[0] != 25 {
		t.Fatalf("small texts=%v pos=%v/%v", td.texts, td.xs, td.ys)
	}
	if td.valid[0] {
		t.Fatalf("empty bounds valid: %v", td.valid)
	}

	trunc := rawRec(EMR_SMALLTEXTOUT, bCat(bI32(1), bI32(2), bU32(2), bU32(0), bU32(0), bF32(1), bF32(1), make([]byte, 4)))
	before := len(td.texts)
	e.playSmallTextOut(trunc)
	if len(td.texts) != before {
		t.Fatalf("truncated bounds drew: %v", td.texts)
	}

	bodyNR := bCat(
		bI32(3), bI32(4), bU32(2), bU32(ETO_NO_RECT),
		bU32(GM_ADVANCED), bF32(1), bF32(1),
		[]byte("no"),
	)
	e.playSmallTextOut(rawRec(EMR_SMALLTEXTOUT, bodyNR))
	if len(td.texts) != 2 || td.texts[1] != "no" || td.xs[1] != 3 || td.ys[1] != 4 {
		t.Fatalf("no-rect texts=%v", td.texts)
	}
	if td.gmode[1] != GM_ADVANCED || td.valid[1] {
		t.Fatalf("no-rect state gm=%v valid=%v", td.gmode[1], td.valid[1])
	}

	bodySC := bCat(
		bI32(5), bI32(6), bU32(3), bU32(ETO_NO_RECT|ETO_SMALL_CHARS),
		bU32(0), bF32(1), bF32(1),
		[]byte{'a', 'b', 'c'},
	)
	e.playSmallTextOut(rawRec(EMR_SMALLTEXTOUT, bodySC))
	if len(td.texts) != 3 || td.texts[2] != "abc" {
		t.Fatalf("smallchars=%v", td.texts)
	}

	shortSC := bCat(
		bI32(0), bI32(0), bU32(9), bU32(ETO_NO_RECT|ETO_SMALL_CHARS),
		bU32(0), bF32(1), bF32(1),
		[]byte{'x'},
	)
	e.playSmallTextOut(rawRec(EMR_SMALLTEXTOUT, shortSC))
	got := td.texts[len(td.texts)-1]
	if len(got) == 0 || got[0] != 'x' {
		t.Fatalf("smallchars clamp=%q", got)
	}
	e.opts.Limits = Limits{MaxStringLen: 2}
	e.playSmallTextOut(rawRec(EMR_SMALLTEXTOUT, bodySC))
	if td.texts[len(td.texts)-1] != "ab" {
		t.Fatalf("smallchars limit=%v", td.texts)
	}
	e.opts.Limits = DefaultLimits()

	e.dc.bkColor = ColorRef{Red: 4, Green: 5, Blue: 6}
	rect := RectL{1, 2, 5, 6}
	opaqueBody := bCat(
		bI32(0), bI32(0), bU32(1), bU32(ETO_OPAQUE),
		bU32(0), bF32(1), bF32(1),
		bI32(rect.Left), bI32(rect.Top), bI32(rect.Right), bI32(rect.Bottom),
		[]byte("p"),
	)
	e.playSmallTextOut(rawRec(EMR_SMALLTEXTOUT, opaqueBody))
	if len(td.solids) != 1 || td.solids[0] != e.dc.bkColor.RGBA() {
		t.Fatalf("small opaque=%v", td.solids)
	}
	last := len(td.valid) - 1
	if !td.valid[last] || td.rects[last] != rect {
		t.Fatalf("opaque bounds valid=%v rect=%v", td.valid[last], td.rects[last])
	}
}

func TestReadEmrTextAndAdvance(t *testing.T) {
	rec := make([]byte, 48)
	binary.LittleEndian.PutUint32(rec[8:], 1)
	binary.LittleEndian.PutUint32(rec[12:], 40)
	binary.LittleEndian.PutUint32(rec[36:], 44)
	rec[40] = 'A'
	negDX := int32(-3)
	binary.LittleEndian.PutUint32(rec[44:], uint32(negDX))
	e, _ := newTextHarness()
	text, _, _, dx, ok := e.readEmrText(rec, 0, false)
	if !ok || text != "A" || len(dx) != 1 || dx[0] != -3 {
		t.Fatalf("read=%q dx=%v ok=%v", text, dx, ok)
	}
	ax, _ := textAdvanceSum("A", dx, 0, 12)
	if ax != -3 {
		t.Fatalf("advance=%v", ax)
	}
	if _, _, ok := emrTextAdvance([]int32{1}, 0, true); ok {
		t.Fatal("pdy short accepted")
	}
	if _, _, ok := emrTextAdvance(nil, 0, false); ok {
		t.Fatal("empty dx accepted")
	}
	if textLogicalHeight(nil) != 12 || textLogicalHeight(newDeviceContext()) != 12 {
		t.Fatal("default logical height")
	}
	dc := newDeviceContext()
	dc.font = &fontObj{height: -18}
	if textLogicalHeight(dc) != 18 {
		t.Fatal("font logical height")
	}
	if textDefaultStep(0) != 6 || textDefaultStep(7) != 6 {
		t.Fatalf("step=%v", textDefaultStep(7))
	}
}
