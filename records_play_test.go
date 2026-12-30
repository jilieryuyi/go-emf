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

// testRegionHeader builds an empty RegionDataHeader with explicit counts so
// malformed-header cases can be expressed without encodeRegionData.
func testRegionHeader(count, rgnSize uint32, bounds RectL) []byte {
	b := make([]byte, 32)
	binary.LittleEndian.PutUint32(b[0:], 0x20)
	binary.LittleEndian.PutUint32(b[4:], 1)
	binary.LittleEndian.PutUint32(b[8:], count)
	binary.LittleEndian.PutUint32(b[12:], rgnSize)
	putTestRect(b[16:], bounds)
	return b
}

func putTestRect(b []byte, r RectL) {
	if len(b) < 16 {
		panic("emf: putTestRect requires 16 bytes")
	}
	binary.LittleEndian.PutUint32(b[0:], uint32(r.Left))
	binary.LittleEndian.PutUint32(b[4:], uint32(r.Top))
	binary.LittleEndian.PutUint32(b[8:], uint32(r.Right))
	binary.LittleEndian.PutUint32(b[12:], uint32(r.Bottom))
}

// testRegionData encodes rects as a RegionData object. Bounds are inferred;
// callers that need arbitrary bounds use testRegionHeader directly.
func testRegionData(rects []RectL) []byte {
	b := testRegionHeader(uint32(len(rects)), uint32(16*len(rects)), regionBounds(rects))
	for _, r := range rects {
		var raw [16]byte
		putTestRect(raw[:], r)
		b = append(b, raw[:]...)
	}
	return b
}

// testExtSelect builds EMR_EXTSELECTCLIPRGN in wire field order:
// Type, Size, RgnDataSize, RegionMode, RgnData, optional zero padding to 4.
func testExtSelect(regionData []byte, mode RegionCombineMode, declared uint32, pad ...int) []byte {
	padding := 0
	if len(pad) > 0 {
		padding = pad[0]
	}
	body := append(bU32(declared), bU32(uint32(mode))...)
	body = append(body, regionData...)
	body = append(body, make([]byte, padding)...)
	return rawRec(EMR_EXTSELECTCLIPRGN, body)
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

	// Other short records retain their legacy best-effort behavior; fixed-width
	// DC state, palette, object-table, geometry/pixel/path framing and the
	// escape/OpenGL/pixel format/UFI/color profile records are rejected
	// strictly (see TestStateRecordsRejectFraming,
	// TestPlayRecordPaletteFraming, TestObjectTableRecordsFraming,
	// TestFixedGeomRecordsFraming and TestEscapeEffectRecordsDirectFraming).
	short := []byte{0, 0, 0, 0}
	for _, typ := range []uint32{
		EMR_CREATECOLORSPACE, EMR_CREATECOLORSPACEW, EMR_SETCOLORSPACE,
		EMR_DELETECOLORSPACE,
	} {
		if err := e.playRecord(typ, short); err != nil {
			t.Fatalf("short record %s: %v", RecordName(typ), err)
		}
	}
	for _, typ := range []uint32{EMR_CREATEBRUSHINDIRECT, EMR_CREATEPEN, EMR_SELECTOBJECT, EMR_DELETEOBJECT} {
		if err := e.playRecord(typ, short); !errors.Is(err, ErrTruncated) {
			t.Fatalf("strict short object record %s err=%v", RecordName(typ), err)
		}
	}
	for _, typ := range []uint32{
		EMR_MOVETOEX, EMR_LINETO, EMR_RECTANGLE, EMR_ELLIPSE, EMR_ROUNDRECT,
		EMR_SETPIXELV, EMR_FILLPATH, EMR_STROKEANDFILLPATH, EMR_STROKEPATH,
		EMR_BEGINPATH, EMR_ENDPATH, EMR_CLOSEFIGURE, EMR_FLATTENPATH,
		EMR_WIDENPATH, EMR_ABORTPATH,
	} {
		if err := e.playRecord(typ, short); !errors.Is(err, ErrTruncated) {
			t.Fatalf("strict short geometry record %s err=%v", RecordName(typ), err)
		}
	}
	for _, typ := range []uint32{EMR_CREATEPALETTE, EMR_SELECTPALETTE, EMR_SETPALETTEENTRIES, EMR_RESIZEPALETTE, EMR_REALIZEPALETTE, EMR_COLORCORRECTPALETTE} {
		if err := e.playRecord(typ, short); !errors.Is(err, ErrTruncated) {
			t.Fatalf("strict short palette record %s err=%v", RecordName(typ), err)
		}
	}
	for _, typ := range []uint32{
		EMR_GLSRECORD, EMR_GLSBOUNDEDRECORD, EMR_PIXELFORMAT, EMR_DRAWESCAPE,
		EMR_EXTESCAPE, EMR_NAMEDESCAPE, EMR_FORCEUFIMAPPING, EMR_SETLINKEDUFIS,
		EMR_COLORMATCHTOTARGETW, EMR_SETICMPROFILEA, EMR_SETICMPROFILEW,
	} {
		if err := e.playRecord(typ, short); !errors.Is(err, ErrTruncated) {
			t.Fatalf("strict short escape effect record %s err=%v", RecordName(typ), err)
		}
	}

	// Truncated clipping/state records are rejected strictly (and diagnosed,
	// not applied, under the default compat policy); see clip_semantics_test.go.
	for _, typ := range []uint32{EMR_RESTOREDC, EMR_INTERSECTCLIPRECT, EMR_EXCLUDECLIPRECT, EMR_OFFSETCLIPRGN, EMR_SELECTCLIPPATH} {
		if err := e.playRecord(typ, short); err == nil {
			t.Fatalf("strict short clipping record %s accepted", RecordName(typ))
		}
	}

	// Structurally valid records pay alone; state validation lives in the
	// handlers, so well-sized illegal enum values reach this stage.
	full := rawRec(EMR_SETMAPMODE, bU32(1))
	if err := e.playRecord(EMR_SETMAPMODE, full); err != nil || e.dc.mapMode != 1 {
		t.Fatalf("setmapmode: %v %d", err, e.dc.mapMode)
	}
	for _, step := range []struct {
		name string
		typ  uint32
		body []byte
	}{
		{"windowExt", EMR_SETWINDOWEXTEX, bCat(bI32(100), bI32(200))},
		{"windowOrg", EMR_SETWINDOWORGEX, bCat(bI32(3), bI32(4))},
		{"viewExt", EMR_SETVIEWPORTEXTEX, bCat(bI32(50), bI32(60))},
		{"viewOrg", EMR_SETVIEWPORTORGEX, bCat(bI32(7), bI32(8))},
		// MM_TEXT has fixed scale: these legal values must leave extents unchanged.
		{"scaleWindowFixedNoop", EMR_SCALEWINDOWEXTEX, bCat(bI32(2), bI32(1), bI32(3), bI32(1))},
		{"scaleViewportFixedNoop", EMR_SCALEVIEWPORTEXTEX, bCat(bI32(1), bI32(2), bI32(1), bI32(3))},
	} {
		if err := e.playRecord(step.typ, rawRec(step.typ, step.body)); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
	}
	if e.dc.windowExt != (SizeL{100, 200}) || e.dc.viewExt != (SizeL{50, 60}) {
		t.Fatalf("fixed-scale noop extents window=%v viewport=%v", e.dc.windowExt, e.dc.viewExt)
	}
	if err := e.playRecord(EMR_SETMAPMODE, rawRec(EMR_SETMAPMODE, bU32(MM_ANISOTROPIC))); err != nil {
		t.Fatalf("setmapmode anisotropic: %v", err)
	}
	if err := e.playRecord(EMR_SCALEVIEWPORTEXTEX, rawRec(EMR_SCALEVIEWPORTEXTEX, bCat(bI32(1), bI32(2), bI32(1), bI32(3)))); err != nil {
		t.Fatalf("scaleViewport: %v", err)
	}
	if err := e.playRecord(EMR_SCALEWINDOWEXTEX, rawRec(EMR_SCALEWINDOWEXTEX, bCat(bI32(2), bI32(1), bI32(3), bI32(1)))); err != nil {
		t.Fatalf("scaleWindow: %v", err)
	}
	if e.dc.windowExt != (SizeL{200, 600}) || e.dc.viewExt != (SizeL{25, 20}) {
		t.Fatalf("scaled extents window=%v viewport=%v", e.dc.windowExt, e.dc.viewExt)
	}
	if err := e.playRecord(EMR_SETBKCOLOR, rawRec(EMR_SETBKCOLOR, []byte{1, 2, 3, 0})); err != nil {
		t.Fatalf("setbkcolor: %v", err)
	}
	if e.dc.bkColor.Red != 1 || e.dc.bkColor.Blue != 3 {
		t.Fatalf("bkColor=%v", e.dc.bkColor)
	}
	if err := e.playRecord(EMR_SETTEXTCOLOR, rawRec(EMR_SETTEXTCOLOR, []byte{4, 5, 6, 0})); err != nil {
		t.Fatalf("settextcolor: %v", err)
	}
	if e.dc.textColor.Green != 5 {
		t.Fatalf("textColor=%v", e.dc.textColor)
	}
	if err := e.playRecord(EMR_SETBKMODE, rawRec(EMR_SETBKMODE, bU32(2))); err != nil {
		t.Fatalf("setbkmode: %v", err)
	}
	if e.dc.bkMode != 2 {
		t.Fatalf("bkMode=%d", e.dc.bkMode)
	}
	if err := e.playRecord(EMR_SETPOLYFILLMODE, rawRec(EMR_SETPOLYFILLMODE, bU32(WINDING))); err != nil {
		t.Fatalf("setpolyfillmode: %v", err)
	}
	if e.dc.polyFillMode != WINDING {
		t.Fatalf("polyFillMode=%d", e.dc.polyFillMode)
	}
	if err := e.playRecord(EMR_SETTEXTALIGN, rawRec(EMR_SETTEXTALIGN, bU32(TA_UPDATECP))); err != nil {
		t.Fatalf("settextalign: %v", err)
	}
	if e.dc.textAlign != TA_UPDATECP {
		t.Fatalf("textAlign=%d", e.dc.textAlign)
	}
	if err := e.playRecord(EMR_SETROP2, rawRec(EMR_SETROP2, bU32(R2_XORPEN))); err != nil {
		t.Fatalf("setrop2: %v", err)
	}
	if e.dc.rop2 != R2_XORPEN {
		t.Fatalf("rop2=%d", e.dc.rop2)
	}
	if err := e.playRecord(EMR_SETSTRETCHBLTMODE, rawRec(EMR_SETSTRETCHBLTMODE, bU32(3))); err != nil {
		t.Fatalf("setstretchbltmode: %v", err)
	}
	if e.dc.stretchMode != 3 {
		t.Fatalf("stretchMode=%d", e.dc.stretchMode)
	}
	if err := e.playRecord(EMR_SETARCDIRECTION, rawRec(EMR_SETARCDIRECTION, bU32(AD_CLOCKWISE))); err != nil {
		t.Fatalf("setarcdirection: %v", err)
	}
	if e.dc.arcDir != AD_CLOCKWISE {
		t.Fatalf("arcDir=%d", e.dc.arcDir)
	}
	if err := e.playRecord(EMR_SETMITERLIMIT, rawRec(EMR_SETMITERLIMIT, bF32(2.5))); err != nil {
		t.Fatalf("setmiterlimit: %v", err)
	}
	if e.dc.miterLimit != 2.5 {
		t.Fatalf("miterLimit=%v", e.dc.miterLimit)
	}
	if err := e.playRecord(EMR_SETMAPPERFLAGS, rawRec(EMR_SETMAPPERFLAGS, bU32(0x11))); err != nil {
		t.Fatalf("setmapperflags: %v", err)
	}
	if e.dc.mapperFlags != 0x11 {
		t.Fatalf("mapperFlags=%d", e.dc.mapperFlags)
	}
	wantAdj := ColorAdjustment{
		Size: 0x0018, Values: CA_NEGATIVE | CA_LOG_FILTER, IlluminantIndex: ILLUMINANT_D65,
		RedGamma: 10000, GreenGamma: 22000, BlueGamma: 65000,
		ReferenceBlack: 4000, ReferenceWhite: 6000, Contrast: -100, Brightness: 100,
		Colorfulness: -42, RedGreenTint: 37,
	}
	if err := e.playRecord(EMR_SETCOLORADJUSTMENT, rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(wantAdj))); err != nil {
		t.Fatalf("setcoloradjustment: %v", err)
	}
	if e.dc.colorAdjustment != wantAdj {
		t.Fatalf("colorAdjustment=%+v, want %+v", e.dc.colorAdjustment, wantAdj)
	}
	if err := e.playRecord(EMR_SETBRUSHORGEX, rawRec(EMR_SETBRUSHORGEX, bCat(bI32(9), bI32(10)))); err != nil {
		t.Fatalf("setbrushorgex: %v", err)
	}
	if e.dc.brushOrg != (PointL{9, 10}) {
		t.Fatalf("brushOrg=%v", e.dc.brushOrg)
	}
	xf := bCat(bF32(2), bF32(0), bF32(0), bF32(2), bF32(5), bF32(6))
	if err := e.playRecord(EMR_SETWORLDTRANSFORM, rawRec(EMR_SETWORLDTRANSFORM, xf)); err != nil {
		t.Fatalf("setworldtransform: %v", err)
	}
	if !e.dc.hasWorld || e.dc.world.M11 != 2 || e.dc.world.Dx != 5 {
		t.Fatalf("world=%v", e.dc.world)
	}
	if err := e.playRecord(EMR_MODIFYWORLDTRANSFORM, rawRec(EMR_MODIFYWORLDTRANSFORM, bCat(xf, bU32(1)))); err != nil {
		t.Fatalf("modifyworldtransform: %v", err)
	}
	if e.dc.hasWorld {
		t.Fatal("modify world identity should clear hasWorld")
	}
	if err := e.playRecord(EMR_SETLAYOUT, rawRec(EMR_SETLAYOUT, bU32(1))); err != nil {
		t.Fatalf("setlayout: %v", err)
	}
	if e.dc.layout != 1 {
		t.Fatalf("layout=%d", e.dc.layout)
	}
	if err := e.playRecord(EMR_SETTEXTJUSTIFICATION, rawRec(EMR_SETTEXTJUSTIFICATION, bCat(bI32(0), bI32(40)))); err != nil {
		t.Fatalf("settextjustification: %v", err)
	}
	if e.dc.textJustification != 40 {
		t.Fatalf("textJustification=%d", e.dc.textJustification)
	}
	if err := e.playRecord(EMR_SETICMMODE, rawRec(EMR_SETICMMODE, bU32(2))); err != nil {
		t.Fatalf("seticmmode: %v", err)
	}
	if e.dc.icmMode != 2 {
		t.Fatalf("icmMode=%d", e.dc.icmMode)
	}
}

func TestPlayRecordNoOps(t *testing.T) {
	// Despite its historical name, this is a regression guard: none of these
	// eleven records is a conformance no-op. A well-formed record is reported
	// through UnsupportedPolicy; see escape_effects_test.go for the full
	// framing, field validation, wire policy and replay coverage.
	for _, typ := range []uint32{
		EMR_NAMEDESCAPE, EMR_DRAWESCAPE, EMR_EXTESCAPE,
		EMR_GLSRECORD, EMR_GLSBOUNDEDRECORD, EMR_PIXELFORMAT,
		EMR_FORCEUFIMAPPING, EMR_SETLINKEDUFIS, EMR_COLORMATCHTOTARGETW,
		EMR_SETICMPROFILEA, EMR_SETICMPROFILEW,
	} {
		t.Run(RecordName(typ), func(t *testing.T) {
			e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
			e.idx, e.off = 23, 987
			before := e.dc.clone()
			err := e.playRecord(typ, escapeEffectValidFixture(typ))
			var ue *UnsupportedError
			var pe *ParseError
			if !errors.As(err, &ue) || errors.As(err, &pe) || !errors.Is(err, ErrUnsupported) || ue.Feature != RecordName(typ) ||
				ue.RecordType != typ || ue.RecordIndex != 23 || ue.Offset != 987 || len(e.Diagnostics()) != 0 {
				t.Fatalf("valid %s = %#v, want located UnsupportedError with no diagnostics", RecordName(typ), err)
			}
			stateTestNeedSameDC(t, "unsupported effect", &e.dc, &before, false)
			if len(e.dc.objects) != 0 || len(e.dc.stack) != 0 || e.dc.palette != nil {
				t.Fatalf("valid %s changed DC state: %#v", RecordName(typ), e.dc)
			}
		})
	}
}

func TestPlayRecordSetMetargnNoOpFixture(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	if err := e.playRecord(EMR_SETMETARGN, []byte{28, 0, 0, 0, 8, 0, 0, 0}); err != nil || !e.dc.metaSet || e.dc.metaClip != nil {
		t.Fatalf("8-byte SETMETARGN = err %v set=%v meta=%v", err, e.dc.metaSet, e.dc.metaClip)
	}
	for _, rec := range [][]byte{{28, 0, 0, 0, 16, 0, 0, 0, 0, 0, 0, 0}} {
		e2 := playHarness(ParseOptions{Strict: true})
		if err := e2.playRecord(EMR_SETMETARGN, rec); !errors.Is(err, ErrInvalidEMF) {
			t.Fatalf("malformed SETMETARGN %d bytes = %v", len(rec), err)
		}
		if e2.dc.metaSet || len(e2.dc.stack) != 0 {
			t.Fatalf("malformed SETMETARGN changed state: %+v", e2.dc)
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
	e.idx, e.off = 4, 56
	// Strict framing requires the 12-byte fixed header; the old clamp is gone.
	err := e.playComment([]byte{0, 0, 0, 0, 0, 0, 0, 0})
	stateTestExpectError(t, err, ErrTruncated, 56, 4, EMR_COMMENT)
	// A dataSize larger than Size minus the fixed fields is rejected, not clamped.
	rec := rawRec(EMR_COMMENT, bCat(bU32(9999), bU32(1)))
	err = e.playComment(rec)
	stateTestExpectError(t, err, ErrTruncated, 56, 4, EMR_COMMENT)
	if len(e.Diagnostics()) != 0 {
		t.Fatalf("strict framing rejection emitted diagnostics: %+v", e.Diagnostics())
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
