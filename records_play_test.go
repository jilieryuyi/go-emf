package emf

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

// playHarness builds a bare EMF with a fresh DC and recDevice for directly
// driving playRecord / internal playback helpers.
func playHarness(opts ParseOptions) *EMF {
	return &EMF{
		dc:   *newDeviceContext(),
		plus: newPlusState(),
		dev:  &recDevice{},
		opts: opts,
	}
}

func ptsL(pts ...PointL) []byte {
	var b []byte
	for _, p := range pts {
		b = append(b, bI32(p.X)...)
		b = append(b, bI32(p.Y)...)
	}
	return b
}

func pts16(pts ...PointL) []byte {
	var b []byte
	for _, p := range pts {
		b = append(b, bU16(uint16(int16(p.X)))...)
		b = append(b, bU16(uint16(int16(p.Y)))...)
	}
	return b
}

// recAt builds a raw record with a length header followed by a 4-byte aligned
// body, i.e. a record of at least 8 bytes that playRecord accepts.
func rawRec(typ uint32, body []byte) []byte {
	body = bPad4(append([]byte(nil), body...))
	return bCat(bU32(typ), bU32(uint32(8+len(body))), body)
}

func TestPlayRecordParams(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})

	if err := e.playRecord(EMR_HEADER, nil); err != nil {
		t.Fatalf("header: %v", err)
	}
	if err := e.playRecord(EMR_EOF, nil); err != nil {
		t.Fatalf("eof: %v", err)
	}

	// Short records must be ignored without panic.
	short := []byte{0, 0, 0, 0}
	for _, typ := range []uint32{
		EMR_SETMAPMODE, EMR_SETWINDOWEXTEX, EMR_SETWINDOWORGEX,
		EMR_SETVIEWPORTEXTEX, EMR_SETVIEWPORTORGEX, EMR_SCALEWINDOWEXTEX,
		EMR_SCALEVIEWPORTEXTEX, EMR_SETBKCOLOR, EMR_SETTEXTCOLOR, EMR_SETBKMODE,
		EMR_SETPOLYFILLMODE, EMR_SETTEXTALIGN, EMR_SETROP2, EMR_SETSTRETCHBLTMODE,
		EMR_SETMITERLIMIT, EMR_SETMAPPERFLAGS,
		EMR_SETBRUSHORGEX, EMR_SETWORLDTRANSFORM,
		EMR_MODIFYWORLDTRANSFORM, EMR_RESTOREDC, EMR_INTERSECTCLIPRECT,
		EMR_EXCLUDECLIPRECT, EMR_OFFSETCLIPRGN, EMR_SELECTCLIPPATH,
		EMR_CREATEBRUSHINDIRECT, EMR_SELECTOBJECT, EMR_DELETEOBJECT,
		EMR_MOVETOEX, EMR_LINETO, EMR_RECTANGLE, EMR_ELLIPSE, EMR_ROUNDRECT,
		EMR_SETPIXELV, EMR_CREATEPALETTE, EMR_SELECTPALETTE,
		EMR_RESIZEPALETTE, EMR_SETLAYOUT, EMR_SETTEXTJUSTIFICATION, EMR_SETICMMODE,
		EMR_CREATECOLORSPACE, EMR_CREATECOLORSPACEW, EMR_SETCOLORSPACE,
		EMR_DELETECOLORSPACE,
	} {
		if err := e.playRecord(typ, short); err != nil {
			t.Fatalf("short record %s: %v", RecordName(typ), err)
		}
	}

	// Full-width parameter records.
	full := rawRec(EMR_SETMAPMODE, bU32(1))
	if err := e.playRecord(EMR_SETMAPMODE, full); err != nil || e.dc.mapMode != 1 {
		t.Fatalf("setmapmode: %v %d", err, e.dc.mapMode)
	}
	e.playRecord(EMR_SETWINDOWEXTEX, rawRec(EMR_SETWINDOWEXTEX, bCat(bI32(100), bI32(200))))
	if e.dc.windowExt != (SizeL{100, 200}) {
		t.Fatalf("windowExt=%v", e.dc.windowExt)
	}
	e.playRecord(EMR_SETWINDOWORGEX, rawRec(EMR_SETWINDOWORGEX, bCat(bI32(3), bI32(4))))
	if e.dc.windowOrg != (PointL{3, 4}) {
		t.Fatalf("windowOrg=%v", e.dc.windowOrg)
	}
	e.playRecord(EMR_SETVIEWPORTEXTEX, rawRec(EMR_SETVIEWPORTEXTEX, bCat(bI32(50), bI32(60))))
	if e.dc.viewExt != (SizeL{50, 60}) {
		t.Fatalf("viewExt=%v", e.dc.viewExt)
	}
	e.playRecord(EMR_SETVIEWPORTORGEX, rawRec(EMR_SETVIEWPORTORGEX, bCat(bI32(7), bI32(8))))
	if e.dc.viewOrg != (PointL{7, 8}) {
		t.Fatalf("viewOrg=%v", e.dc.viewOrg)
	}
	e.playRecord(EMR_SCALEWINDOWEXTEX, rawRec(EMR_SCALEWINDOWEXTEX, bCat(bI32(2), bI32(1), bI32(3), bI32(1))))
	if e.dc.windowExt != (SizeL{200, 600}) {
		t.Fatalf("scaleWindow=%v", e.dc.windowExt)
	}
	e.playRecord(EMR_SCALEVIEWPORTEXTEX, rawRec(EMR_SCALEVIEWPORTEXTEX, bCat(bI32(1), bI32(2), bI32(1), bI32(3))))
	if e.dc.viewExt != (SizeL{25, 20}) {
		t.Fatalf("scaleViewport=%v", e.dc.viewExt)
	}
	// Zero denominators are ignored.
	e.playRecord(EMR_SCALEWINDOWEXTEX, rawRec(EMR_SCALEWINDOWEXTEX, bCat(bI32(9), bI32(0), bI32(9), bI32(0))))
	if e.dc.windowExt != (SizeL{200, 600}) {
		t.Fatalf("zero denom window=%v", e.dc.windowExt)
	}
	e.playRecord(EMR_SCALEVIEWPORTEXTEX, rawRec(EMR_SCALEVIEWPORTEXTEX, bCat(bI32(9), bI32(0), bI32(9), bI32(0))))
	if e.dc.viewExt != (SizeL{25, 20}) {
		t.Fatalf("zero denom viewport=%v", e.dc.viewExt)
	}
	e.playRecord(EMR_SETBKCOLOR, rawRec(EMR_SETBKCOLOR, []byte{1, 2, 3, 0}))
	if e.dc.bkColor.Red != 1 || e.dc.bkColor.Blue != 3 {
		t.Fatalf("bkColor=%v", e.dc.bkColor)
	}
	e.playRecord(EMR_SETTEXTCOLOR, rawRec(EMR_SETTEXTCOLOR, []byte{4, 5, 6, 0}))
	if e.dc.textColor.Green != 5 {
		t.Fatalf("textColor=%v", e.dc.textColor)
	}
	e.playRecord(EMR_SETBKMODE, rawRec(EMR_SETBKMODE, bU32(2)))
	if e.dc.bkMode != 2 {
		t.Fatalf("bkMode=%d", e.dc.bkMode)
	}
	e.playRecord(EMR_SETPOLYFILLMODE, rawRec(EMR_SETPOLYFILLMODE, bU32(WINDING)))
	if e.dc.polyFillMode != WINDING {
		t.Fatalf("polyFillMode=%d", e.dc.polyFillMode)
	}
	e.playRecord(EMR_SETTEXTALIGN, rawRec(EMR_SETTEXTALIGN, bU32(TA_UPDATECP)))
	if e.dc.textAlign != TA_UPDATECP {
		t.Fatalf("textAlign=%d", e.dc.textAlign)
	}
	e.playRecord(EMR_SETROP2, rawRec(EMR_SETROP2, bU32(R2_XORPEN)))
	if e.dc.rop2 != R2_XORPEN {
		t.Fatalf("rop2=%d", e.dc.rop2)
	}
	e.playRecord(EMR_SETSTRETCHBLTMODE, rawRec(EMR_SETSTRETCHBLTMODE, bU32(3)))
	if e.dc.stretchMode != 3 {
		t.Fatalf("stretchMode=%d", e.dc.stretchMode)
	}
	if err := e.playRecord(EMR_SETARCDIRECTION, rawRec(EMR_SETARCDIRECTION, bU32(AD_CLOCKWISE))); err != nil {
		t.Fatalf("setarcdirection: %v", err)
	}
	if e.dc.arcDir != AD_CLOCKWISE {
		t.Fatalf("arcDir=%d", e.dc.arcDir)
	}
	e.playRecord(EMR_SETMITERLIMIT, rawRec(EMR_SETMITERLIMIT, bF32(2.5)))
	if e.dc.miterLimit != 2.5 {
		t.Fatalf("miterLimit=%v", e.dc.miterLimit)
	}
	e.playRecord(EMR_SETMAPPERFLAGS, rawRec(EMR_SETMAPPERFLAGS, bU32(0x11)))
	if e.dc.mapperFlags != 0x11 {
		t.Fatalf("mapperFlags=%d", e.dc.mapperFlags)
	}
	wantAdj := ColorAdjustment{
		Size: 0x0018, Values: CA_NEGATIVE | CA_LOG_FILTER, IlluminantIndex: ILLUMINANT_D65,
		RedGamma: 10000, GreenGamma: 22000, BlueGamma: 65000,
		ReferenceBlack: 4000, ReferenceWhite: 6000, Contrast: -100, Brightness: 100,
		Colorfulness: -42, RedGreenTint: 37,
	}
	e.playRecord(EMR_SETCOLORADJUSTMENT, rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(wantAdj)))
	if e.dc.colorAdjustment != wantAdj {
		t.Fatalf("colorAdjustment=%+v, want %+v", e.dc.colorAdjustment, wantAdj)
	}
	e.playRecord(EMR_SETBRUSHORGEX, rawRec(EMR_SETBRUSHORGEX, bCat(bI32(9), bI32(10))))
	if e.dc.brushOrg != (PointL{9, 10}) {
		t.Fatalf("brushOrg=%v", e.dc.brushOrg)
	}
	xf := bCat(bF32(2), bF32(0), bF32(0), bF32(2), bF32(5), bF32(6))
	e.playRecord(EMR_SETWORLDTRANSFORM, rawRec(EMR_SETWORLDTRANSFORM, xf))
	if !e.dc.hasWorld || e.dc.world.M11 != 2 || e.dc.world.Dx != 5 {
		t.Fatalf("world=%v", e.dc.world)
	}
	e.playRecord(EMR_MODIFYWORLDTRANSFORM, rawRec(EMR_MODIFYWORLDTRANSFORM, bCat(xf, bU32(1))))
	if e.dc.hasWorld {
		t.Fatal("modify world identity should clear hasWorld")
	}
	e.playRecord(EMR_SETLAYOUT, rawRec(EMR_SETLAYOUT, bU32(1)))
	if e.dc.layout != 1 {
		t.Fatalf("layout=%d", e.dc.layout)
	}
	e.playRecord(EMR_SETTEXTJUSTIFICATION, rawRec(EMR_SETTEXTJUSTIFICATION, bCat(bU32(0), bU32(40))))
	if e.dc.textJustification != 40 {
		t.Fatalf("textJustification=%d", e.dc.textJustification)
	}
	e.playRecord(EMR_SETICMMODE, rawRec(EMR_SETICMMODE, bU32(2)))
	if e.dc.icmMode != 2 {
		t.Fatalf("icmMode=%d", e.dc.icmMode)
	}
}

func TestPlayRecordNoOps(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	for _, typ := range []uint32{
		EMR_SETMETARGN, EMR_REALIZEPALETTE, EMR_COLORCORRECTPALETTE,
		EMR_NAMEDESCAPE, EMR_DRAWESCAPE, EMR_EXTESCAPE,
		EMR_GLSRECORD, EMR_GLSBOUNDEDRECORD, EMR_PIXELFORMAT,
		EMR_FORCEUFIMAPPING, EMR_SETLINKEDUFIS, EMR_COLORMATCHTOTARGETW,
		EMR_SETICMPROFILEA, EMR_SETICMPROFILEW,
	} {
		if err := e.playRecord(typ, rawRec(typ, bU32(0))); err != nil {
			t.Fatalf("no-op %s: %v", RecordName(typ), err)
		}
	}
}

func TestPlayRecordUnsupportedPolicies(t *testing.T) {
	const unknown = 0xFEED
	rec := rawRec(unknown, nil)

	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
	err := e.playRecord(unknown, rec)
	var ue *UnsupportedError
	if !errors.As(err, &ue) {
		t.Fatalf("expected UnsupportedError, got %v", err)
	}
	if ue.RecordType != unknown || !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unexpected error fields: %#v", ue)
	}

	e = playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedWarn})
	if err := e.playRecord(unknown, rec); err != nil {
		t.Fatalf("warn: %v", err)
	}
	if !hasDiag(e, "unsupported record") {
		t.Fatalf("warn diagnostic missing: %#v", e.Diagnostics())
	}

	e = playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	if err := e.playRecord(unknown, rec); err != nil {
		t.Fatalf("ignored: %v", err)
	}
	if len(e.Diagnostics()) != 0 {
		t.Fatalf("ignored diags=%v", e.Diagnostics())
	}
}

func TestLimitErrorStrictAndLax(t *testing.T) {
	strict := playHarness(ParseOptions{Strict: true, Limits: Limits{MaxObjects: 1}})
	strict.off = 12
	strict.idx = 3
	if err := strict.limitError(EMR_CREATEPEN, "too many"); err == nil {
		t.Fatal("strict limitError = nil")
	} else {
		var pe *ParseError
		if !errors.As(err, &pe) || pe.Kind != ErrResourceLimit {
			t.Fatalf("unexpected error %v", err)
		}
	}
	lax := playHarness(ParseOptions{Strict: false})
	if err := lax.limitError(EMR_CREATEPEN, "too many"); err != nil {
		t.Fatalf("lax limitError = %v", err)
	}
}

func TestPlayCommentVariants(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	// Record too short to carry a DataSize field.
	if err := e.playComment([]byte{0, 0, 0, 0, 0, 0, 0, 0}); err != nil {
		t.Fatalf("short comment: %v", err)
	}
	// dataSize larger than the remaining payload is clamped.
	rec := rawRec(EMR_COMMENT, bCat(bU32(9999), bU32(1)))
	if err := e.playComment(rec); err != nil {
		t.Fatalf("oversized dataSize: %v", err)
	}
	// dataSize smaller than the EMF+ signature is ignored.
	rec = rawRec(EMR_COMMENT, bCat(bU32(2), bU32(1)))
	if err := e.playComment(rec); err != nil {
		t.Fatalf("tiny dataSize: %v", err)
	}
	// Non-EMF+ comment payload is ignored.
	rec = rawRec(EMR_COMMENT, bCat(bU32(8), bU32(0x12345678), bU32(0)))
	if err := e.playComment(rec); err != nil {
		t.Fatalf("plain comment: %v", err)
	}
	// EMF+ signature with no records after it.
	rec = rawRec(EMR_COMMENT, bCat(bU32(4), bU32(emfPlusCommentID)))
	if err := e.playComment(rec); err != nil {
		t.Fatalf("empty emf+ comment: %v", err)
	}
	// EMF+ comment with header record is parsed.
	payload := plusStream(plusHeaderRec())
	rec = commentRec(payload)
	if err := e.playComment(rec); err != nil {
		t.Fatalf("emf+ header comment: %v", err)
	}
	if !e.plus.headerSeen {
		t.Fatal("EMF+ header not parsed from comment")
	}
}

func TestExcludeClipRect(t *testing.T) {
	if got := excludeClipRect(nil, RectL{0, 0, 10, 10}); got != nil {
		t.Fatalf("nil clip = %v", got)
	}
	clip := &regionObj{rects: []RectL{{0, 0, 100, 100}}}
	// Disjoint rect: the original is kept untouched.
	out := excludeClipRect(clip, RectL{200, 200, 300, 300})
	if len(out.rects) != 1 || out.rects[0] != (RectL{0, 0, 100, 100}) {
		t.Fatalf("disjoint = %v", out.rects)
	}
	// Hole in the middle produces four surrounding rects.
	out = excludeClipRect(clip, RectL{20, 30, 60, 70})
	if len(out.rects) != 4 {
		t.Fatalf("hole rects = %v", out.rects)
	}
	// Full coverage leaves nothing.
	out = excludeClipRect(clip, RectL{0, 0, 100, 100})
	if len(out.rects) != 0 {
		t.Fatalf("full cover = %v", out.rects)
	}
	// Partial on each single side.
	for _, r := range []RectL{
		{0, 0, 50, 50},     // cuts top-left corner
		{50, 50, 100, 100}, // cuts bottom-right corner
		{-10, -10, 110, 20},
		{-10, 80, 110, 110},
		{-10, -10, 20, 110},
		{80, -10, 110, 110},
	} {
		if got := excludeClipRect(clip, r); len(got.rects) == 0 {
			t.Fatalf("exclude %v produced empty region", r)
		}
	}
}

func TestPathRegionRectsAndSelectClipPath(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	if got := e.pathRegionRects(); len(got.rects) != 0 {
		t.Fatalf("empty path rects=%v", got.rects)
	}
	// A degenerate path (fewer than 3 points) yields no rects.
	e.dc.path.moveTo(PointL{0, 0})
	e.dc.path.lineTo(PointL{0, 0})
	if got := e.pathRegionRects(); len(got.rects) != 0 {
		t.Fatalf("degenerate rects=%v", got.rects)
	}
	// A real polygon yields its bounding rect.
	e.dc.path.reset()
	e.dc.path.moveTo(PointL{10, 20})
	e.dc.path.lineTo(PointL{30, 5})
	e.dc.path.lineTo(PointL{50, 60})
	e.dc.path.closeFigure()
	// Exercise the Left/Top/Right/Bottom branches of the bounding rect loop.
	e.dc.path.reset()
	e.dc.path.moveTo(PointL{20, 30})
	e.dc.path.lineTo(PointL{5, 5})
	e.dc.path.lineTo(PointL{60, 70})
	e.dc.path.closeFigure()
	if got := e.pathRegionRects(); len(got.rects) != 1 || got.rects[0] != (RectL{5, 5, 60, 70}) {
		t.Fatalf("max rects=%v", got.rects)
	}
	e.dc.path.reset()
	e.dc.path.moveTo(PointL{10, 20})
	e.dc.path.lineTo(PointL{30, 5})
	e.dc.path.lineTo(PointL{50, 60})
	e.dc.path.closeFigure()
	e.playSelectClipPath(uint32(RgnCopy))
	if e.dc.clip == nil || len(e.dc.clip.rects) != 1 {
		t.Fatalf("clip=%v", e.dc.clip)
	}
	r := e.dc.clip.rects[0]
	if r.Left != 10 || r.Top != 5 || r.Right != 50 || r.Bottom != 60 {
		t.Fatalf("clip rect=%v", r)
	}
}

func TestCombineRegionModes(t *testing.T) {
	a := &regionObj{rects: []RectL{{0, 0, 10, 10}}}
	b := &regionObj{rects: []RectL{{5, 5, 15, 15}}}

	if got := combineRegion(nil, nil, uint32(RgnOr)); len(got.rects) != 0 {
		t.Fatalf("nil or = %v", got.rects)
	}
	and := combineRegion(a, b, uint32(RgnAnd))
	if len(and.rects) != 1 || and.rects[0] != (RectL{5, 5, 10, 10}) {
		t.Fatalf("and = %v", and.rects)
	}
	if got := combineRegion(a, &regionObj{rects: []RectL{{20, 20, 30, 30}}}, uint32(RgnAnd)); len(got.rects) != 0 {
		t.Fatalf("disjoint and = %v", got.rects)
	}
	or := combineRegion(a, b, uint32(RgnOr))
	if len(or.rects) != 2 {
		t.Fatalf("or = %v", or.rects)
	}
	xor := combineRegion(a, b, uint32(RgnXor))
	if len(xor.rects) == 0 {
		t.Fatalf("xor = %v", xor.rects)
	}
	diff := combineRegion(a, b, uint32(RgnDiff))
	if len(diff.rects) == 0 {
		t.Fatalf("diff = %v", diff.rects)
	}
	cp := combineRegion(a, b, uint32(RgnCopy))
	if len(cp.rects) != 1 || cp.rects[0] != (RectL{5, 5, 15, 15}) {
		t.Fatalf("copy = %v", cp.rects)
	}
	unk := combineRegion(a, b, 99)
	if len(unk.rects) != 1 || unk.rects[0] != (RectL{5, 5, 15, 15}) {
		t.Fatalf("unknown = %v", unk.rects)
	}
	// Nil operands normalize to empty regions in every mode.
	if got := combineRegion(nil, b, uint32(RgnAnd)); len(got.rects) != 0 {
		t.Fatalf("nil and = %v", got.rects)
	}
	if got := combineRegion(a, nil, uint32(RgnXor)); len(got.rects) != 1 {
		t.Fatalf("nil xor = %v", got.rects)
	}
	if got := combineRegion(nil, nil, uint32(RgnCopy)); len(got.rects) != 0 {
		t.Fatalf("nil copy = %v", got.rects)
	}
}

func TestPlayExtSelectClipRgn(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	full := &regionObj{rects: []RectL{{0, 0, 100, 100}}}

	// Too short: no change.
	e.dc.clip = full
	e.playExtSelectClipRgn(make([]byte, 12))
	if len(e.dc.clip.rects) != 1 {
		t.Fatalf("short changed clip: %v", e.dc.clip)
	}
	// cb == 0 with RgnCopy clears the clip.
	e.playExtSelectClipRgn(rawRec(EMR_EXTSELECTCLIPRGN, bCat(bU32(uint32(RgnCopy)), bU32(0))))
	if e.dc.clip != nil {
		t.Fatalf("cb0 copy clip=%v", e.dc.clip)
	}
	// cb == 0 with a non-copy mode leaves the clip alone.
	e.dc.clip = full
	e.playExtSelectClipRgn(rawRec(EMR_EXTSELECTCLIPRGN, bCat(bU32(uint32(RgnAnd)), bU32(0))))
	if e.dc.clip == nil || len(e.dc.clip.rects) != 1 {
		t.Fatalf("cb0 and changed clip: %v", e.dc.clip)
	}
	// cb past the record end is ignored.
	e.playExtSelectClipRgn(rawRec(EMR_EXTSELECTCLIPRGN, bCat(bU32(uint32(RgnAnd)), bU32(999))))
	if e.dc.clip == nil {
		t.Fatal("out-of-range cb changed clip")
	}

	// data shorter than 20 bytes: ignored.
	data := make([]byte, 8)
	e.playExtSelectClipRgn(rawRec(EMR_EXTSELECTCLIPRGN, bCat(bU32(uint32(RgnCopy)), bU32(uint32(len(data))), data)))
	if e.dc.clip == nil {
		t.Fatal("tiny data changed clip")
	}

	// 20 <= len(data) < 32: single rect at offset 4.
	rect := bCat(bI32(10), bI32(20), bI32(30), bI32(40))
	data = bCat(make([]byte, 4), rect, make([]byte, 4)) // len 24
	e.dc.clip = nil
	e.playExtSelectClipRgn(rawRec(EMR_EXTSELECTCLIPRGN, bCat(bU32(uint32(RgnCopy)), bU32(uint32(len(data))), data)))
	if e.dc.clip == nil || len(e.dc.clip.rects) != 1 || e.dc.clip.rects[0] != (RectL{10, 20, 30, 40}) {
		t.Fatalf("single rect clip=%v", e.dc.clip)
	}

	// >= 32 bytes without mode2: falls back to the first rect.
	data = make([]byte, 36)
	copy(data[4:], rect)
	binary.LittleEndian.PutUint32(data[32:], 5) // count without mode2 (only 4 bytes available)
	e.dc.clip = nil
	e.playExtSelectClipRgn(rawRec(EMR_EXTSELECTCLIPRGN, bCat(bU32(uint32(RgnCopy)), bU32(uint32(len(data))), data)))
	if e.dc.clip == nil || len(e.dc.clip.rects) != 1 {
		t.Fatalf("no mode2 clip=%v", e.dc.clip)
	}

	// >= 40 bytes with a rectangle list.
	rects := bCat(rect, rect)
	data = bCat(make([]byte, 4), rect, make([]byte, 12), bU32(2), bU32(1), rects)
	e.dc.clip = nil
	e.playExtSelectClipRgn(rawRec(EMR_EXTSELECTCLIPRGN, bCat(bU32(uint32(RgnCopy)), bU32(uint32(len(data))), data)))
	if e.dc.clip == nil || len(e.dc.clip.rects) != 2 {
		t.Fatalf("rect list clip=%v", e.dc.clip)
	}

	// mode2 != 1 (RDH_RECTANGLES) falls back to the first rect.
	data = bCat(make([]byte, 4), rect, make([]byte, 12), bU32(3), bU32(2), rects)
	e.dc.clip = nil
	e.playExtSelectClipRgn(rawRec(EMR_EXTSELECTCLIPRGN, bCat(bU32(uint32(RgnCopy)), bU32(uint32(len(data))), data)))
	if e.dc.clip == nil || len(e.dc.clip.rects) != 1 {
		t.Fatalf("mode2!=1 clip=%v", e.dc.clip)
	}

	// mode2 == 1 but count zero: falls back to the first rect.
	data = bCat(make([]byte, 4), rect, make([]byte, 12), bU32(0), bU32(1), rects)
	e.dc.clip = nil
	e.playExtSelectClipRgn(rawRec(EMR_EXTSELECTCLIPRGN, bCat(bU32(uint32(RgnCopy)), bU32(uint32(len(data))), data)))
	if e.dc.clip == nil || len(e.dc.clip.rects) != 1 {
		t.Fatalf("count0 clip=%v", e.dc.clip)
	}

	// Empty data (cb == 0) combined with RgnOr keeps the existing clip.
	e.dc.clip = full
	e.playExtSelectClipRgn(rawRec(EMR_EXTSELECTCLIPRGN, bCat(bU32(uint32(RgnOr)), bU32(4), bU32(0))))
	if e.dc.clip == nil {
		t.Fatal("or with empty data cleared clip")
	}
}

func TestPlayFlattenPath(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	e.playFlattenPath() // empty path is a no-op
	if len(e.dc.path.pts) != 0 {
		t.Fatalf("flatten empty=%v", e.dc.path.pts)
	}

	e.dc.path.moveTo(PointL{0, 0})
	e.dc.path.lineTo(PointL{10, 0})
	e.dc.path.curveTo(PointL{20, 10}, PointL{30, 10}, PointL{40, 0})
	e.dc.path.closeFigure()
	e.playFlattenPath()

	var moves, lines, closes int
	for _, pt := range e.dc.path.pts {
		switch {
		case pt.Move:
			moves++
		case pt.Close:
			closes++
		default:
			lines++
		}
	}
	if moves != 1 || closes < 1 || lines < 9 {
		t.Fatalf("flattened moves=%d lines=%d closes=%d", moves, lines, closes)
	}
}

func TestPlayWidenPath(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	e.playWidenPath() // empty path
	if len(e.dc.path.pts) != 0 {
		t.Fatalf("widen empty=%v", e.dc.path.pts)
	}

	// A zero-length segment is skipped entirely.
	e.dc.path.moveTo(PointL{5, 5})
	e.dc.path.lineTo(PointL{5, 5})
	e.playWidenPath()
	if len(e.dc.path.pts) != 0 {
		t.Fatalf("widen zero-length=%v", e.dc.path.pts)
	}

	// A normal segment expands to a 5-point closed polygon.
	e.dc.path.reset()
	e.dc.path.moveTo(PointL{0, 0})
	e.dc.path.lineTo(PointL{10, 0})
	e.dc.pen = &penObj{width: 4, color: ColorRef{0, 0, 0, 0}, style: PS_SOLID}
	e.playWidenPath()
	if len(e.dc.path.pts) != 5 {
		t.Fatalf("widen segment=%v", e.dc.path.pts)
	}
	if !e.dc.path.pts[0].Move || !e.dc.path.pts[4].Close {
		t.Fatalf("widen points=%v", e.dc.path.pts)
	}

	// Curve segments are flattened before widening.
	e.dc.path.reset()
	e.dc.path.moveTo(PointL{0, 0})
	e.dc.path.curveTo(PointL{10, 10}, PointL{20, 10}, PointL{30, 0})
	e.playWidenPath()
	if len(e.dc.path.pts) != 8*5 {
		t.Fatalf("widen curve=%d", len(e.dc.path.pts))
	}
}

func TestPlayCreatePenRecords(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	if err := e.playCreatePen(nil, 10); err != nil {
		t.Fatalf("short createPen=%v", err)
	}
	rec := bCat(bU32(EMR_CREATEPEN), bU32(28), bU32(1), bU32(PS_SOLID), bI32(0), bI32(0), []byte{1, 2, 3, 0})
	if err := e.playCreatePen(rec, 10); err != nil {
		t.Fatalf("createPen=%v", err)
	}
	obj, ok := e.dc.objects[1].(*penObj)
	if !ok || obj.width != 1 || obj.color.Red != 1 || obj.style != PS_SOLID {
		t.Fatalf("pen=%#v", e.dc.objects[1])
	}
	// A positive width is preserved.
	rec = bCat(bU32(EMR_CREATEPEN), bU32(28), bU32(2), bU32(PS_DASH), bI32(3), bI32(0), []byte{4, 5, 6, 0})
	if err := e.playCreatePen(rec, 10); err != nil {
		t.Fatalf("createPen width=%v", err)
	}
	if p := e.dc.objects[2].(*penObj); p.width != 3 || p.style != PS_DASH {
		t.Fatalf("pen width=%#v", p)
	}
	// MaxObjects is enforced.
	e.dc.objects = map[uint32]gdiObject{9: &penObj{}}
	rec = bCat(bU32(EMR_CREATEPEN), bU32(28), bU32(3), bU32(PS_SOLID), bI32(1), bI32(0), []byte{0, 0, 0, 0})
	if err := e.playCreatePen(rec, 1); err != ErrResourceLimit {
		t.Fatalf("createPen limit=%v", err)
	}
	// Updating an existing handle is allowed even at capacity.
	rec = bCat(bU32(EMR_CREATEPEN), bU32(28), bU32(9), bU32(PS_SOLID), bI32(1), bI32(0), []byte{0, 0, 0, 0})
	if err := e.playCreatePen(rec, 1); err != nil {
		t.Fatalf("createPen replace=%v", err)
	}
}

func TestPlayExtCreatePenRecord(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	if err := e.playExtCreatePen(nil, 10); !errors.Is(err, ErrTruncated) {
		t.Fatalf("short extCreatePen=%v", err)
	}
	body := make([]byte, 44)
	copy(body[0:], bU32(5))       // ih at rec[8:12]
	copy(body[20:], bU32(PS_DOT)) // style at rec[28:32]
	copy(body[24:], bU32(1))      // cosmetic width at rec[32:36] MUST be 1
	copy(body[32:], []byte{7, 8, 9, 0})
	rec := bCat(bU32(EMR_EXTCREATEPEN), bU32(52), body)
	if err := e.playExtCreatePen(rec, 10); err != nil {
		t.Fatalf("extCreatePen=%v", err)
	}
	p := e.dc.objects[5].(*penObj)
	if p.width != 1 || p.color.Red != 7 || p.color.Blue != 9 {
		t.Fatalf("ext pen=%#v", p)
	}
	// DOT is valid for geometric pens too; its declared width is kept, not clamped.
	body2 := make([]byte, 44)
	copy(body2[0:], bU32(6))
	copy(body2[20:], bU32(PS_DOT|PS_GEOMETRIC))
	copy(body2[24:], bU32(7))
	rec2 := bCat(bU32(EMR_EXTCREATEPEN), bU32(52), body2)
	if err := e.playExtCreatePen(rec2, 10); err != nil {
		t.Fatalf("extCreatePen width=%v", err)
	}
	if got := e.dc.objects[6].(*penObj).width; got != 7 {
		t.Fatalf("ext pen width=%v", got)
	}
	// MaxObjects exceeded with an otherwise valid extended pen.
	e.dc.objects = map[uint32]gdiObject{1: &penObj{}}
	body3 := make([]byte, 44)
	copy(body3[0:], bU32(7))
	copy(body3[24:], bU32(1))
	rec3 := bCat(bU32(EMR_EXTCREATEPEN), bU32(52), body3)
	if err := e.playExtCreatePen(rec3, 1); err != ErrResourceLimit {
		t.Fatalf("extCreatePen limit=%v", err)
	}
}

func TestPlayCreateDIBPatternBrushAndMonoBrush(t *testing.T) {
	for _, fn := range []func(*EMF, []byte, int) error{
		(*EMF).playCreateDIBPatternBrushPT,
		(*EMF).playCreateMonoBrush,
	} {
		e := playHarness(ParseOptions{Strict: true})
		if err := fn(e, nil, 10); err != nil {
			t.Fatalf("short brush=%v", err)
		}
		// No bitmap offsets: the brush is still created without a pattern.
		rec := make([]byte, 32)
		binary.LittleEndian.PutUint32(rec[8:], 1)
		if err := fn(e, rec, 10); err != nil {
			t.Fatalf("no bmi brush=%v", err)
		}
		br, ok := e.dc.objects[1].(*brushObj)
		if !ok || br.brush.Style != BS_DIBPATTERNPT || br.pattern != nil {
			t.Fatalf("no bmi brush=%#v", e.dc.objects[1])
		}

		// Valid BITMAPINFOHEADER but missing pixel bits.
		bmi := bih(1, 1, 24, biRGB, 0)
		offBmi := 32
		rec = make([]byte, offBmi)
		binary.LittleEndian.PutUint32(rec[8:], 2)
		binary.LittleEndian.PutUint32(rec[16:], uint32(offBmi))
		binary.LittleEndian.PutUint32(rec[20:], uint32(len(bmi)))
		rec = bCat(rec, bmi)
		if err := fn(e, rec, 10); err != nil {
			t.Fatalf("bmi-only brush=%v", err)
		}

		// Full embedded 24bpp DIB.
		bits := []byte{1, 2, 3, 0}
		rec = make([]byte, offBmi)
		binary.LittleEndian.PutUint32(rec[8:], 3)
		binary.LittleEndian.PutUint32(rec[16:], uint32(offBmi))
		binary.LittleEndian.PutUint32(rec[20:], uint32(len(bmi)))
		binary.LittleEndian.PutUint32(rec[24:], uint32(offBmi+len(bmi)))
		binary.LittleEndian.PutUint32(rec[28:], uint32(len(bits)))
		rec = bCat(rec, bmi, bits)
		if err := fn(e, rec, 10); err != nil {
			t.Fatalf("full dib brush=%v", err)
		}
		br = e.dc.objects[3].(*brushObj)
		if br.pattern == nil || br.pattern.Bounds().Dx() != 1 {
			t.Fatalf("pattern=%v", br.pattern)
		}

		// MaxObjects enforced for a new handle.
		recLim := append([]byte(nil), rec...)
		binary.LittleEndian.PutUint32(recLim[8:], 4)
		if err := fn(e, recLim, 1); err != ErrResourceLimit {
			t.Fatalf("limit=%v", err)
		}
		// Replacing an existing handle is allowed at capacity.
		if err := fn(e, rec, 1); err != nil {
			t.Fatalf("replace=%v", err)
		}
	}
}

func TestPlayExtCreateFont(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	if err := e.playExtCreateFont(nil, DefaultLimits()); err != nil {
		t.Fatalf("short font=%v", err)
	}
	build := func(ih uint32, face string, maxFace int) []byte {
		// record is 12 + 92 bytes: 12-byte record header, then LOGFONTW fields
		// starting at offset 12.
		rec := make([]byte, 12+92)
		copy(rec[8:12], bU32(ih))
		copy(rec[12+0:], bI32(18))   // height
		copy(rec[12+4:], bI32(7))    // width
		copy(rec[12+8:], bI32(45))   // escapement
		copy(rec[12+12:], bI32(30))  // orientation
		copy(rec[12+16:], bI32(700)) // weight
		rec[12+20] = 1               // italic
		rec[12+21] = 1               // underline
		rec[12+22] = 1               // strikeout
		rec[12+23] = 204             // charset
		rec[12+24] = 3               // out precision
		rec[12+25] = 2               // clip precision
		rec[12+26] = 4               // quality
		rec[12+27] = 0x22            // pitch & family
		u := []uint16{}
		for _, r := range face {
			u = append(u, uint16(r))
		}
		for i, c := range u {
			if i >= maxFace {
				break
			}
			binary.LittleEndian.PutUint16(rec[12+28+i*2:], c)
		}
		return rec
	}
	if err := e.playExtCreateFont(build(1, "Arial", 5), DefaultLimits()); err != nil {
		t.Fatalf("font=%v", err)
	}
	f, ok := e.dc.objects[1].(*fontObj)
	if !ok || f.face != "Arial" || f.height != 18 || f.weight != 700 ||
		f.italic != 1 || f.underline != 1 || f.strikeOut != 1 ||
		f.charset != 204 || f.quality != 4 || f.pitchAndFamily != 0x22 ||
		f.escapement != 45 || f.orientation != 30 ||
		f.lfWidth != 7 || f.outPrecision != 3 || f.clipPrecision != 2 {
		t.Fatalf("font=%#v", f)
	}
	// NUL terminates the face name early.
	if err := e.playExtCreateFont(build(2, "Ari", 32), DefaultLimits()); err != nil {
		t.Fatalf("font2=%v", err)
	}
	if f := e.dc.objects[2].(*fontObj); f.face != "Ari" {
		t.Fatalf("face2=%q", f.face)
	}
	// MaxStringLen truncates the face name.
	lim := DefaultLimits()
	lim.MaxStringLen = 3
	if err := e.playExtCreateFont(build(3, "Arial", 5), lim); err != nil {
		t.Fatalf("font3=%v", err)
	}
	if f := e.dc.objects[3].(*fontObj); f.face != "Ari" {
		t.Fatalf("face3=%q", f.face)
	}
	// MaxObjects exceeded in strict mode returns a ParseError.
	e.dc.objects = map[uint32]gdiObject{9: &penObj{}}
	lim.MaxObjects = 1
	if err := e.playExtCreateFont(build(4, "Arial", 5), lim); err == nil {
		t.Fatal("expected MaxObjects error")
	} else {
		var pe *ParseError
		if !errors.As(err, &pe) || pe.Kind != ErrResourceLimit {
			t.Fatalf("unexpected error %v", err)
		}
	}
	// In non-strict mode the limit error is swallowed.
	lax := playHarness(ParseOptions{Strict: false, Limits: Limits{MaxObjects: 1}})
	lax.dc.objects[9] = &penObj{}
	if err := lax.playExtCreateFont(build(4, "Arial", 5), Limits{MaxObjects: 1}); err != nil {
		t.Fatalf("lax font=%v", err)
	}
}

func TestPlayArcVariants(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	if err := e.playArc(nil, arcOpen); !errors.Is(err, ErrTruncated) {
		t.Fatalf("nil arc err=%v", err)
	}
	if err := e.playRecord(EMR_ARC, rawRec(EMR_ARC, make([]byte, 8))); !errors.Is(err, ErrTruncated) {
		t.Fatalf("short arc err=%v", err)
	}
	if len(dev.arcs) != 0 {
		t.Fatalf("short arc drew %v", dev.arcs)
	}
	body := bCat(bI32(0), bI32(0), bI32(100), bI32(100), bI32(0), bI32(50), bI32(100), bI32(50))
	e.dc.current = PointL{7, 8}
	for _, tc := range []struct {
		typ  uint32
		kind int
	}{
		{EMR_ARC, arcOpen}, {EMR_CHORD, arcChord}, {EMR_PIE, arcPie},
	} {
		if err := e.playRecord(tc.typ, rawRec(tc.typ, body)); err != nil {
			t.Fatalf("%s: %v", RecordName(tc.typ), err)
		}
		if e.dc.current != (PointL{7, 8}) {
			t.Fatalf("%s changed current to %v", RecordName(tc.typ), e.dc.current)
		}
	}
	if len(dev.arcs) != 3 || dev.arcs[0] != arcOpen || dev.arcs[1] != arcChord || dev.arcs[2] != arcPie {
		t.Fatalf("arcs=%v", dev.arcs)
	}
	for i, call := range dev.arcCalls {
		want := recArcCall{
			Box: RectL{0, 0, 100, 100}, Start: PointL{0, 50}, End: PointL{100, 50}, Kind: dev.arcs[i],
		}
		if call != want {
			t.Fatalf("arcCalls[%d]=%+v want %+v", i, call, want)
		}
	}
}

func TestPlayArcTo(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	if err := e.playArcTo(nil); !errors.Is(err, ErrTruncated) {
		t.Fatalf("nil arcto err=%v", err)
	}
	if len(dev.strokes) != 0 {
		t.Fatalf("short arcto stroked %v", dev.strokes)
	}
	body := bCat(bI32(0), bI32(0), bI32(100), bI32(100), bI32(0), bI32(50), bI32(100), bI32(50))
	rec := rawRec(EMR_ARCTO, body)
	e.dc.current = PointL{1, 2}
	if err := e.playRecord(EMR_ARCTO, rec); err != nil {
		t.Fatalf("arcto: %v", err)
	}
	if len(dev.strokes) != 1 || dev.strokes[0][0] != (PointL{1, 2}) {
		t.Fatalf("arcto strokes=%v", dev.strokes)
	}
	if e.dc.current != (PointL{100, 50}) {
		t.Fatalf("arcto current=%v", e.dc.current)
	}
	// In-path arcs are appended to the path instead of stroking.
	e.dc.inPath = true
	before := len(dev.strokes)
	if err := e.playArcTo(rec); err != nil {
		t.Fatalf("in-path arcto: %v", err)
	}
	if len(dev.strokes) != before {
		t.Fatal("in-path arcto stroked device")
	}
	if len(e.dc.path.pts) == 0 {
		t.Fatal("in-path arcto left path empty")
	}
}

func TestPlayAngleArc(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	dev := e.dev.(*recDevice)
	if err := e.playAngleArc(nil); !errors.Is(err, ErrTruncated) {
		t.Fatalf("nil anglearc err=%v", err)
	}
	if len(dev.strokes) != 0 {
		t.Fatalf("short anglearc stroked")
	}
	body := bCat(bI32(50), bI32(50), bU32(20), bF32(0), bF32(90))
	rec := rawRec(EMR_ANGLEARC, body)
	if err := e.playRecord(EMR_ANGLEARC, rec); err != nil {
		t.Fatalf("anglearc: %v", err)
	}
	if len(dev.strokes) != 1 {
		t.Fatalf("anglearc strokes=%v", dev.strokes)
	}
	// Positive sweep is counterclockwise on screen (Y-down): from right to top.
	if e.dc.current != (PointL{50, 30}) {
		t.Fatalf("anglearc end=%v want (50,30)", e.dc.current)
	}
	// Negative sweep works too.
	body = bCat(bI32(50), bI32(50), bU32(20), bF32(0), bF32(-90))
	if err := e.playAngleArc(rawRec(EMR_ANGLEARC, body)); err != nil {
		t.Fatalf("negative anglearc: %v", err)
	}
	if len(dev.strokes) != 2 {
		t.Fatalf("negative anglearc strokes=%d", len(dev.strokes))
	}
	if e.dc.current != (PointL{50, 70}) {
		t.Fatalf("negative anglearc end=%v want (50,70)", e.dc.current)
	}
	// In-path mode appends to the path.
	e.dc.inPath = true
	e.dc.path.reset()
	if err := e.playAngleArc(rec); err != nil {
		t.Fatalf("in-path anglearc: %v", err)
	}
	if len(e.dc.path.pts) == 0 || len(dev.strokes) != 2 {
		t.Fatalf("in-path anglearc path=%d strokes=%d", len(e.dc.path.pts), len(dev.strokes))
	}
}

func TestSampleArcPoints(t *testing.T) {
	box := RectL{0, 0, 100, 100}
	start := PointL{100, 50}
	end := PointL{0, 50}
	pts := sampleArcPoints(box, start, end, 1)
	if len(pts) < 2 {
		t.Fatalf("ccw arc too short: %v", pts)
	}
	// Clockwise (direction 2) wraps the opposite way.
	cw := sampleArcPoints(box, start, end, 2)
	if len(cw) < 2 {
		t.Fatalf("cw arc too short: %v", cw)
	}
	if pts[1] == cw[1] {
		t.Fatalf("expected different directions, both %v", pts[1])
	}
	// Equal start/end still produce a full circle.
	same := sampleArcPoints(box, start, start, 1)
	if len(same) < 10 {
		t.Fatalf("full circle too short: %d", len(same))
	}
	// Degenerate zero-size box clamps radii to 1.
	tiny := sampleArcPoints(RectL{10, 10, 10, 10}, PointL{10, 10}, PointL{10, 10}, 2)
	if len(tiny) < 2 {
		t.Fatalf("tiny arc=%v", tiny)
	}
	for _, p := range tiny {
		if math.Abs(float64(p.X-10)) > 2 || math.Abs(float64(p.Y-10)) > 2 {
			t.Fatalf("tiny arc point out of range: %v", p)
		}
	}
}
