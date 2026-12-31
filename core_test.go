package emf

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
)

func TestTypesRectAndColor(t *testing.T) {
	if !(RectL{Left: 10, Right: 10}).Empty() {
		t.Fatal("zero-width rect should be empty")
	}
	if !(RectL{Left: 0, Top: 5, Right: 10, Bottom: 5}).Empty() {
		t.Fatal("zero-height rect should be empty")
	}
	if (RectL{0, 0, 10, 10}).Empty() {
		t.Fatal("non-empty rect reported empty")
	}
	c := ColorRef{Red: 1, Green: 2, Blue: 3, Reserved: 4}
	if got := c.RGBA(); got != (color.RGBA{R: 1, G: 2, B: 3, A: 255}) {
		t.Fatalf("RGBA = %#v", got)
	}
	// Every gdiObject implementation and the typed nil checks.
	var objs []gdiObject = []gdiObject{
		brushObj{}, penObj{}, fontObj{}, paletteObj{}, regionObj{}, colorSpaceObj{},
	}
	for i, o := range objs {
		if o == nil {
			t.Fatalf("object %d is nil", i)
		}
		o.gdiObject()
	}
}

func TestRegionHelpers(t *testing.T) {
	var nilRegion *regionObj
	if nilRegion.clone() != nil {
		t.Fatal("clone of nil should be nil")
	}
	r := &regionObj{rects: []RectL{{0, 0, 10, 10}, {5, 5, 20, 30}}}
	cp := r.clone()
	if len(cp.rects) != 2 || cp == r {
		t.Fatalf("clone = %#v", cp)
	}
	cp.rects[0] = RectL{}
	if r.rects[0] == (RectL{}) {
		t.Fatal("clone shares backing array")
	}
	if b := nilRegion.bounds(); b != (RectL{}) {
		t.Fatalf("nil bounds = %#v", b)
	}
	if b := (&regionObj{}).bounds(); b != (RectL{}) {
		t.Fatalf("empty bounds = %#v", b)
	}
	if b := r.bounds(); b != (RectL{0, 0, 20, 30}) {
		t.Fatalf("bounds = %#v", b)
	}
	// A second rect that extends every edge.
	if b := (&regionObj{rects: []RectL{{0, 0, 5, 5}, {-1, -2, 9, 9}}}).bounds(); b != (RectL{-1, -2, 9, 9}) {
		t.Fatalf("bounds extend = %#v", b)
	}
	// Tighten lower bounds with a rect inside the existing union.
	r2 := &regionObj{rects: []RectL{{-5, 4, 3, 8}, {1, 2, 2, 6}, {0, 3, 1, 4}}}
	if b := r2.bounds(); b != (RectL{-5, 2, 3, 8}) {
		t.Fatalf("bounds = %#v", b)
	}

	if got := intersectRegionRect(nil, RectL{}); len(got.rects) != 0 {
		t.Fatalf("nil + empty = %#v", got.rects)
	}
	if got := intersectRegionRect(nil, RectL{0, 0, 5, 5}); len(got.rects) != 1 || got.rects[0] != (RectL{0, 0, 5, 5}) {
		t.Fatalf("nil + rect = %#v", got.rects)
	}
	got := intersectRegionRect(r, RectL{2, 2, 8, 8})
	want := []RectL{{2, 2, 8, 8}, {5, 5, 8, 8}}
	if len(got.rects) != 2 || got.rects[0] != want[0] || got.rects[1] != want[1] {
		t.Fatalf("intersect = %#v", got.rects)
	}
	got = intersectRegionRect(r, RectL{100, 100, 110, 110})
	if len(got.rects) != 0 {
		t.Fatalf("disjoint intersect = %#v", got.rects)
	}

	a := RectL{0, 0, 10, 10}
	b := RectL{5, 5, 20, 20}
	if got := intersectRect(nil, nil); got != nil {
		t.Fatalf("nil,nil = %#v", got)
	}
	if got := intersectRect(nil, &b); got != &b {
		t.Fatalf("nil,b = %#v", got)
	}
	if got := intersectRect(&a, nil); got != &a {
		t.Fatalf("a,nil = %#v", got)
	}
	if got := intersectRect(&a, &b); *got != (RectL{5, 5, 10, 10}) {
		t.Fatalf("intersect = %#v", *got)
	}
	if got := intersectRect(&a, &RectL{50, 50, 60, 60}); !got.Empty() {
		t.Fatalf("disjoint = %#v", *got)
	}
	// Exercises the "b fully inside a" branches of every field comparison.
	big := RectL{-10, -10, 30, 30}
	small := RectL{0, 0, 1, 1}
	if got := intersectRect(&big, &small); *got != small {
		t.Fatalf("contained = %#v", *got)
	}
}

func TestMaskWidthAndClampFloat(t *testing.T) {
	cases := []struct {
		mask uint32
		want int
	}{
		{0, 0},
		{1, 1},
		{0x3, 2},
		{0xFF, 8},
		{0xF0, 4},
		{0x0F0F, 4},
		{0x8000, 1},
	}
	for _, c := range cases {
		if got := maskWidth(c.mask); got != c.want {
			t.Fatalf("maskWidth(%#x) = %d, want %d", c.mask, got, c.want)
		}
	}
	if got := clampFloat(math.NaN(), 1, 2); got != 1 {
		t.Fatalf("clampFloat(NaN) = %v", got)
	}
	if got := clampFloat(0, 1, 2); got != 1 {
		t.Fatalf("clampFloat(low) = %v", got)
	}
	if got := clampFloat(3, 1, 2); got != 2 {
		t.Fatalf("clampFloat(high) = %v", got)
	}
	if got := clampFloat(1.5, 1, 2); got != 1.5 {
		t.Fatalf("clampFloat(mid) = %v", got)
	}
	// Enumeration constants used by playback.
	if DibRGBColors != 0 || DibPalColors != 1 || DibPalIndices != 2 {
		t.Fatal("DIBColors constants changed")
	}
	if RgnAnd != 1 || RgnOr != 2 || RgnXor != 3 || RgnDiff != 4 || RgnCopy != 5 {
		t.Fatal("RegionCombineMode constants changed")
	}
}

func TestErrorFormatting(t *testing.T) {
	pe := &ParseError{Offset: 12, Kind: ErrInvalidEMF}
	if got := pe.Error(); !strings.Contains(got, "offset 12") || strings.Contains(got, "record #") {
		t.Fatalf("ParseError.Error() = %q", got)
	}
	pe2 := &ParseError{Offset: 12, RecordIndex: 3, RecordType: 42, Msg: "boom", Kind: ErrTruncated}
	got := pe2.Error()
	if !strings.Contains(got, "record #3, type 42") || !strings.Contains(got, "boom") {
		t.Fatalf("ParseError.Error() = %q", got)
	}
	if !errors.Is(pe2, ErrTruncated) {
		t.Fatal("ParseError should unwrap to Kind")
	}
	ue := &UnsupportedError{Feature: "EMR_FOO", Offset: 8, RecordIndex: 2, RecordType: 99}
	if !strings.Contains(ue.Error(), "unsupported EMR_FOO") || !strings.Contains(ue.Error(), "offset 8") {
		t.Fatalf("UnsupportedError.Error() = %q", ue.Error())
	}
	if !errors.Is(ue, ErrUnsupported) {
		t.Fatal("UnsupportedError should unwrap to ErrUnsupported")
	}
	me := malformed(ErrResourceLimit, 4, 1, 7, "too big")
	if me.Kind != ErrResourceLimit || me.Offset != 4 || me.RecordIndex != 1 || me.RecordType != 7 {
		t.Fatalf("malformed = %#v", me)
	}
}

func TestRecordNames(t *testing.T) {
	if got := RecordName(EMR_HEADER); got != "EMR_HEADER" {
		t.Fatalf("RecordName(header) = %q", got)
	}
	if got := RecordName(0xDEADBEEF); got != "UNKNOWN" {
		t.Fatalf("RecordName(unknown) = %q", got)
	}
	all := KnownRecordTypes()
	if len(all) != len(recordNames) {
		t.Fatalf("KnownRecordTypes = %d, want %d", len(all), len(recordNames))
	}
	seen := map[uint32]bool{}
	for _, typ := range all {
		if seen[typ] {
			t.Fatalf("duplicate record type %d", typ)
		}
		seen[typ] = true
		if RecordName(typ) == "UNKNOWN" {
			t.Fatalf("type %d has no name", typ)
		}
	}
	reserved := map[uint32]bool{69: true, 107: true, 117: true}
	for typ := uint32(1); typ <= 122; typ++ {
		if reserved[typ] {
			if seen[typ] {
				t.Fatalf("reserved RecordType %d is registered", typ)
			}
			continue
		}
		if !seen[typ] {
			t.Fatalf("MS-EMF 18.0 RecordType %d is missing", typ)
		}
	}
	if len(all) != 119 {
		t.Fatalf("MS-EMF 18.0 RecordType count = %d, want 119", len(all))
	}
}

func TestEMFPlusHelpers(t *testing.T) {
	if EMFPlusRecordName(EmfPlusRecordTypeHeader) != "EmfPlusHeader" {
		t.Fatalf("name = %q", EMFPlusRecordName(EmfPlusRecordTypeHeader))
	}
	if EMFPlusRecordName(0xFFFF) != "EmfPlusUnknown" {
		t.Fatalf("unknown name = %q", EMFPlusRecordName(0xFFFF))
	}
	// Record name table has to be complete for all advertised types.
	if len(emfPlusRecordNames) != 58 {
		t.Fatalf("emfPlusRecordNames = %d, want 58", len(emfPlusRecordNames))
	}
	for typ := uint16(0x4001); typ <= 0x403A; typ++ {
		if EMFPlusRecordName(typ) == "EmfPlusUnknown" {
			t.Fatalf("MS-EMFPLUS 20.0 RecordType 0x%04X is missing", typ)
		}
	}

	if ContainsEMFPlus(nil) {
		t.Fatal("empty data contains EMF+")
	}
	if ContainsEMFPlus(make([]byte, 15)) {
		t.Fatal("short data contains EMF+")
	}
	// Trailing partial header stops the scan.
	if ContainsEMFPlus(bCat(bU32(EMR_COMMENT), bU32(8), bU32(0), bU32(0), []byte{1, 2})) {
		t.Fatal("partial trailing header contained EMF+")
	}
	// Size smaller than 8 aborts.
	if ContainsEMFPlus(bCat(bU32(EMR_COMMENT), bU32(4))) {
		t.Fatal("size<8 contained EMF+")
	}
	// Size past the end aborts.
	if ContainsEMFPlus(bCat(bU32(EMR_COMMENT), bU32(64), bU32(4), bU32(emfPlusCommentID))) {
		t.Fatal("oversized record contained EMF+")
	}
	// Non-comment record is skipped.
	plain := emfRec(EMR_SETMAPMODE, bU32(MM_TEXT))
	if ContainsEMFPlus(plain) {
		t.Fatal("plain record contained EMF+")
	}
	// Comment with data size smaller than the id.
	if ContainsEMFPlus(emfRec(EMR_COMMENT, bCat(bU32(2), bU32(emfPlusCommentID)))) {
		t.Fatal("small data size contained EMF+")
	}
	// Comment where dataSize exceeds payload length gets clamped; the id is intact.
	short := bCat(bU32(EMR_COMMENT), bU32(16), bU32(100), bU32(emfPlusCommentID))
	if !ContainsEMFPlus(short) {
		t.Fatal("clamped data size should still detect EMF+")
	}
	// Short comment record (size 12) skips the dataSize check.
	if ContainsEMFPlus(bCat(bU32(EMR_COMMENT), bU32(12), bU32(4))) {
		t.Fatal("short comment contained EMF+")
	}
	if !ContainsEMFPlus(buildEMFPlus()) {
		t.Fatal("buildEMFPlus should contain EMF+")
	}
}

func TestPathBuffer(t *testing.T) {
	var pb pathBuffer
	pb.closeFigure() // no points: no-op
	if len(pb.pts) != 0 {
		t.Fatalf("closeFigure on empty = %#v", pb.pts)
	}
	if pb.polygons() != nil {
		t.Fatal("polygons of empty should be nil")
	}
	if pb.lineSegments() != nil {
		t.Fatal("lineSegments of empty should be nil")
	}

	pb.moveTo(PointL{0, 0})
	pb.lineTo(PointL{10, 0})
	pb.lineTo(PointL{10, 10})
	pb.closeFigure()
	if polys := pb.polygons(); len(polys) != 1 || len(polys[0]) != 3 {
		t.Fatalf("closed tri = %#v", polys)
	}
	// A second figure started with MoveTo flushes the previous one.
	pb.moveTo(PointL{20, 20})
	pb.lineTo(PointL{30, 20})
	pb.lineTo(PointL{30, 30})
	pb.lineTo(PointL{20, 30})
	if polys := pb.polygons(); len(polys) != 2 || len(polys[1]) != 4 {
		t.Fatalf("two polys = %#v", polys)
	}
	// Close of a 2-point figure drops it.
	pb.reset()
	if len(pb.pts) != 0 {
		t.Fatal("reset did not clear")
	}
	pb.moveTo(PointL{0, 0})
	pb.lineTo(PointL{1, 1})
	pb.closeFigure()
	if polys := pb.polygons(); polys != nil {
		t.Fatalf("2-point figure kept: %#v", polys)
	}
	// MoveTo with a pending figure of < 3 points discards it.
	pb.moveTo(PointL{0, 0})
	pb.lineTo(PointL{1, 1})
	pb.moveTo(PointL{5, 5})
	pb.lineTo(PointL{6, 5})
	pb.lineTo(PointL{6, 6})
	if polys := pb.polygons(); len(polys) != 1 || len(polys[0]) != 3 {
		t.Fatalf("move split = %#v", polys)
	}
	// MoveTo with a pending figure of >= 3 points keeps it.
	pb.reset()
	pb.moveTo(PointL{0, 0})
	pb.lineTo(PointL{4, 0})
	pb.lineTo(PointL{4, 4})
	pb.moveTo(PointL{9, 9})
	pb.lineTo(PointL{10, 9})
	if polys := pb.polygons(); len(polys) != 1 || len(polys[0]) != 3 {
		t.Fatalf("move flush = %#v", polys)
	}
	// Trailing open figure of >= 3 points is retained.
	pb.reset()
	pb.lineTo(PointL{0, 0})
	pb.lineTo(PointL{4, 0})
	pb.lineTo(PointL{4, 4})
	if polys := pb.polygons(); len(polys) != 1 || len(polys[0]) != 3 {
		t.Fatalf("open tail = %#v", polys)
	}
	// Curve flattening in polygons.
	pb.reset()
	pb.moveTo(PointL{0, 0})
	pb.curveTo(PointL{0, 10}, PointL{10, 10}, PointL{10, 0})
	pb.lineTo(PointL{0, 0})
	if polys := pb.polygons(); len(polys) != 1 || len(polys[0]) != 10 {
		t.Fatalf("curve poly len = %d", len(polys[0]))
	}
	// Curve with no leading point seeds with C1.
	pb.reset()
	pb.curveTo(PointL{1, 1}, PointL{2, 2}, PointL{3, 3})
	if polys := pb.polygons(); len(polys) != 1 || len(polys[0]) != 9 {
		t.Fatalf("curve without move = %d", len(polys[0]))
	}

	// flattenCubic returns 8 points ending at p3.
	flat := flattenCubic(PointL{0, 0}, PointL{0, 10}, PointL{10, 10}, PointL{10, 0})
	if len(flat) != 8 {
		t.Fatalf("flattenCubic len = %d", len(flat))
	}
	if flat[7] != (PointL{10, 0}) {
		t.Fatalf("flattenCubic end = %#v", flat[7])
	}

	// lineSegments.
	pb.reset()
	if segs := pb.lineSegments(); segs != nil {
		t.Fatalf("single point segs = %#v", segs)
	}
	pb.moveTo(PointL{0, 0})
	pb.lineTo(PointL{10, 0})
	pb.closeFigure()
	pb.lineTo(PointL{10, 10})
	pb.curveTo(PointL{10, 20}, PointL{0, 20}, PointL{0, 10})
	segs := pb.lineSegments()
	if len(segs) != 3+8 {
		t.Fatalf("lineSegments = %d, want 11", len(segs))
	}
	if segs[0] != [2]PointL{{0, 0}, {10, 0}} {
		t.Fatalf("first seg = %#v", segs[0])
	}
	if segs[1] != [2]PointL{{10, 0}, {0, 0}} {
		t.Fatalf("closing seg = %#v", segs[1])
	}
	// A MoveTo mid-stream restarts the pen position.
	pb.reset()
	pb.moveTo(PointL{0, 0})
	pb.lineTo(PointL{5, 0})
	pb.moveTo(PointL{20, 20})
	pb.lineTo(PointL{25, 20})
	segs = pb.lineSegments()
	if len(segs) != 2 || segs[1] != [2]PointL{{20, 20}, {25, 20}} {
		t.Fatalf("move restart = %#v", segs)
	}
	// Curve as the first op: the curve itself is not flattenable without a
	// previous point, so only the following line contributes a segment.
	pb.reset()
	pb.curveTo(PointL{1, 1}, PointL{2, 2}, PointL{3, 3})
	pb.lineTo(PointL{5, 5})
	if segs := pb.lineSegments(); len(segs) != 1 || segs[0] != [2]PointL{{3, 3}, {5, 5}} {
		t.Fatalf("leading curve segs = %#v", segs)
	}
}

func TestDecodeFallbackStubOnNonWindows(t *testing.T) {
	// On Windows this hits real GDI; see TestDecodeEMFPlusFallbackWindows for
	// the guard paths. Here we only check the early bail-out for non-EMF+ data.
	if img := decodeEMFPlusFallback([]byte{1, 2, 3}, 10, 10); img != nil {
		t.Fatalf("non-EMF+ fallback = %#v", img)
	}
	if img := decodeEMFPlusFallback(nil, 10, 10); img != nil {
		t.Fatalf("nil fallback = %#v", img)
	}
}

func TestDeviceEmptyAndNilDevice(t *testing.T) {
	var e emptyDevice
	e.beginPlayback(nil)
	e.endPlayback()
	e.setMaxSize(1, 2)
	e.fillPolygon(nil)
	e.strokePolyline(nil)
	e.strokeBezier(nil)
	e.fillRect(RectL{})
	e.strokeRect(RectL{})
	e.fillEllipse(RectL{})
	e.strokeEllipse(RectL{})
	e.fillRoundRect(RectL{}, SizeL{})
	e.strokeRoundRect(RectL{}, SizeL{})
	e.drawArc(RectL{}, PointL{}, PointL{}, arcOpen)
	e.fillPath(nil)
	e.strokePath(nil)
	e.drawDIB(PointL{}, SizeL{}, nil)
	e.drawText(0, 0, "", nil)
	e.drawPixel(0, 0, ColorRef{})
	e.fillRectSolid(RectL{}, color.RGBA{})
	e.invertRect(RectL{})
	e.xorRect(RectL{}, color.RGBA{})

	// Play with a nil device uses the empty device internally.
	data := buildEMF()
	p, err := Parse(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.device() == nil {
		t.Fatal("device() returned nil")
	}
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
}

func TestSummaryAndRecordInspection(t *testing.T) {
	data := buildEMF(emfRec(EMR_SETMAPMODE, bU32(MM_TEXT)))
	sum, err := Inspect(data)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Bounds != (RectL{0, 0, 200, 200}) || sum.Signature != emfSignature {
		t.Fatalf("summary = %#v", sum)
	}
	if sum.HasEMFPlus {
		t.Fatal("plain EMF reported EMF+")
	}
	if _, err := Inspect([]byte("not emf")); !errors.Is(err, ErrNotEMF) {
		t.Fatalf("Inspect bad = %v", err)
	}
	if _, err := Inspect(data[:20]); err == nil {
		t.Fatal("Inspect truncated should fail")
	}
	plus := buildEMFPlus()
	sum, err = Inspect(plus)
	if err != nil {
		t.Fatal(err)
	}
	if !sum.HasEMFPlus {
		t.Fatal("EMF+ not reported")
	}

	recs, err := Records(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 3 || recs[0].Type != EMR_HEADER || recs[2].Type != EMR_EOF {
		t.Fatalf("records = %#v", recs)
	}
	if recs[1].Name != "EMR_SETMAPMODE" || recs[1].Offset != 88 {
		t.Fatalf("record[1] = %#v", recs[1])
	}
	if _, err := Records([]byte("nope")); !errors.Is(err, ErrNotEMF) {
		t.Fatalf("Records bad = %v", err)
	}
	if _, err := Records([]byte{}); !errors.Is(err, ErrNotEMF) {
		t.Fatalf("Records empty = %v", err)
	}

	var seen []uint32
	if err := Iterate(data, func(info RecordInfo, rec []byte) error {
		seen = append(seen, info.Type)
		if len(rec) != info.Size {
			t.Fatalf("rec len = %d, info = %d", len(rec), info.Size)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 3 {
		t.Fatalf("seen = %#v", seen)
	}
	if err := Iterate([]byte("nope"), func(RecordInfo, []byte) error { return nil }); !errors.Is(err, ErrNotEMF) {
		t.Fatalf("Iterate bad = %v", err)
	}
	sentinel := errors.New("stop")
	if err := Iterate(data, func(RecordInfo, []byte) error { return sentinel }); err != sentinel {
		t.Fatalf("Iterate callback error = %v", err)
	}
}

func TestValidateStrictScanErrors(t *testing.T) {
	if err := Validate([]byte("nope"), DefaultParseOptions()); !errors.Is(err, ErrNotEMF) {
		t.Fatalf("Validate bad = %v", err)
	}
	good := buildEMF(emfRec(EMR_SETMAPMODE, bU32(MM_TEXT)))
	if err := Validate(good, DefaultParseOptions()); err != nil {
		t.Fatalf("Validate good = %v", err)
	}
	if err := Validate(good, ParseOptions{}); err != nil {
		t.Fatalf("Validate with zero opts = %v", err)
	}

	// A standalone valid header record: nBytes matches its own length so
	// readHeader succeeds and the record scan has to reject the tail.
	header := func() []byte {
		h := append([]byte(nil), good[:88]...)
		binary.LittleEndian.PutUint32(h[48:52], 88)
		return h
	}
	h := header()

	// Trailing bytes after EOF.
	withTrailing := bCat(good, []byte{1, 2, 3, 4})
	if err := Validate(withTrailing, DefaultParseOptions()); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("trailing = %v", err)
	}
	if err := Validate(withTrailing, ParseOptions{Strict: true, AllowTrailing: true}); err != nil {
		t.Fatalf("AllowTrailing = %v", err)
	}
	// Zero padding after EOF is accepted even without AllowTrailing.
	if err := Validate(bCat(good, make([]byte, 8)), ParseOptions{Strict: true}); err != nil {
		t.Fatalf("zero trailing = %v", err)
	}
	// Non-zero trailing data fails allZero.
	if err := Validate(bCat(good, []byte{0, 0, 0, 1}), ParseOptions{Strict: true}); err == nil {
		t.Fatal("non-zero trailing accepted")
	}

	// Truncated record header (< 8 bytes left).
	if err := Validate(bCat(h, []byte{1, 2, 3}), ParseOptions{Strict: true}); !errors.Is(err, ErrTruncated) {
		t.Fatalf("truncated header = %v", err)
	}
	// Record size < 8.
	if err := Validate(bCat(h, bU32(EMR_SETMAPMODE), bU32(4)), ParseOptions{Strict: true}); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("size<8 = %v", err)
	}
	// Unaligned record size.
	if err := Validate(bCat(h, bU32(EMR_SETMAPMODE), bU32(10), make([]byte, 10)), ParseOptions{Strict: true}); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("unaligned = %v", err)
	}
	// Record larger than MaxRecordBytes.
	if err := Validate(bCat(h, bU32(EMR_SETMAPMODE), bU32(16), make([]byte, 8)),
		ParseOptions{Strict: true, Limits: Limits{MaxRecordBytes: 8}}); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("MaxRecordBytes = %v", err)
	}
	// Record extends past the end of data.
	if err := Validate(bCat(h, bU32(EMR_SETMAPMODE), bU32(64)), ParseOptions{Strict: true}); !errors.Is(err, ErrTruncated) {
		t.Fatalf("past end = %v", err)
	}
	// Too many records.
	if err := Validate(good, ParseOptions{Strict: true, Limits: Limits{MaxRecords: 1}}); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("MaxRecords = %v", err)
	}
	// Record smaller than the minimum size for its type.
	short := bCat(h, bU32(EMR_SETMAPMODE), bU32(8), bU32(EMR_EOF), bU32(20), bU32(0), bU32(16), bU32(20))
	if err := Validate(short, ParseOptions{Strict: true}); err == nil {
		t.Fatal("undersized EMR_SETMAPMODE accepted")
	}
	// Missing EMR_EOF.
	noEOF := bCat(h, emfRec(EMR_SETMAPMODE, bU32(MM_TEXT)))
	if err := Validate(noEOF, ParseOptions{Strict: true}); err == nil || !strings.Contains(err.Error(), "missing EMR_EOF") {
		t.Fatalf("missing EOF = %v", err)
	}

	// Non-strict scans stop silently on structural problems.
	nonStrict := ParseOptions{Strict: false}
	if err := scanRecords(bCat(h, []byte{1, 2, 3}), nonStrict, nil); err != nil {
		t.Fatalf("non-strict truncated = %v", err)
	}
	if err := scanRecords(bCat(h, bU32(EMR_SETMAPMODE), bU32(4)), nonStrict, nil); err != nil {
		t.Fatalf("non-strict size<8 = %v", err)
	}
	if err := scanRecords(bCat(h, bU32(EMR_SETMAPMODE), bU32(10), make([]byte, 10)), nonStrict, nil); err != nil {
		t.Fatalf("non-strict unaligned = %v", err)
	}
	if err := scanRecords(bCat(h, bU32(EMR_SETMAPMODE), bU32(16), make([]byte, 8)),
		ParseOptions{Strict: false, Limits: Limits{MaxRecordBytes: 8}}, nil); err != nil {
		t.Fatalf("non-strict MaxRecordBytes = %v", err)
	}
	if err := scanRecords(bCat(h, bU32(EMR_SETMAPMODE), bU32(64)), nonStrict, nil); err != nil {
		t.Fatalf("non-strict past end = %v", err)
	}
	if err := scanRecords(good, ParseOptions{Strict: false, Limits: Limits{MaxRecords: 1}}, nil); err != nil {
		t.Fatalf("non-strict MaxRecords = %v", err)
	}
	if err := scanRecords(short, nonStrict, nil); err != nil {
		t.Fatalf("non-strict undersized = %v", err)
	}
}

func TestReadHeaderErrors(t *testing.T) {
	// Data shorter than EMR_HEADER.
	if _, err := ParseWithOptions(make([]byte, 10), nil, ParseOptions{}); !errors.Is(err, ErrNotEMF) {
		t.Fatalf("short parse = %v", err)
	}
	// Signature present but the file is shorter than EMR_HEADER.
	base := buildEMF()
	if _, err := ParseWithOptions(base[:44], nil, ParseOptions{}); !errors.Is(err, ErrTruncated) {
		t.Fatalf("44-byte parse = %v", err)
	}
	if _, err := ParseWithOptions(base[:40], nil, ParseOptions{}); !errors.Is(err, ErrNotEMF) {
		t.Fatalf("sig missing = %v", err)
	}

	// readHeader branches that IsEMF screens out are exercised directly.
	notHeader := append([]byte(nil), base...)
	binary.LittleEndian.PutUint32(notHeader[0:4], EMR_EOF)
	if err := (&EMF{data: notHeader}).readHeader(); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("readHeader non-header = %v", err)
	}
	badSig := append([]byte(nil), base...)
	binary.LittleEndian.PutUint32(badSig[40:44], 0)
	if err := (&EMF{data: badSig}).readHeader(); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("readHeader bad signature = %v", err)
	}

	// Header record whose declared size is bigger than the buffer.
	badSize := append([]byte(nil), base...)
	binary.LittleEndian.PutUint32(badSize[4:8], uint32(len(badSize)+4))
	if _, err := ParseWithOptions(badSize, nil, ParseOptions{}); err == nil {
		t.Fatal("oversized header accepted")
	}
	// Header record smaller than the minimum.
	small := append([]byte(nil), base[:88]...)
	binary.LittleEndian.PutUint32(small[4:8], 80)
	if _, err := ParseWithOptions(small, nil, ParseOptions{}); err == nil {
		t.Fatal("undersized header accepted")
	}
	// nBytes larger than the file.
	badBytes := append([]byte(nil), base...)
	binary.LittleEndian.PutUint32(badBytes[48:52], uint32(len(badBytes)+16))
	if _, err := ParseWithOptions(badBytes, nil, ParseOptions{}); !errors.Is(err, ErrTruncated) {
		t.Fatalf("nBytes too large = %v", err)
	}
	// A header-only buffer with a consistent nBytes inspects cleanly.
	headerOnly := append([]byte(nil), base[:88]...)
	binary.LittleEndian.PutUint32(headerOnly[48:52], 88)
	if sum, err := Inspect(headerOnly); err != nil || sum.Bounds != (RectL{0, 0, 200, 200}) {
		t.Fatalf("Inspect header-only = %v, %v", sum, err)
	}
	// Extended header fields (size >= 108).
	ext := make([]byte, 108)
	copy(ext, base[:88])
	binary.LittleEndian.PutUint32(ext[4:8], 108)
	binary.LittleEndian.PutUint32(ext[48:52], 108)
	binary.LittleEndian.PutUint32(ext[52:56], 1)
	binary.LittleEndian.PutUint32(ext[88:92], 32)    // cbPixelFormat
	binary.LittleEndian.PutUint32(ext[96:100], 1)    // bOpenGL
	binary.LittleEndian.PutUint32(ext[100:104], 500) // szlMicrometers.cx
	binary.LittleEndian.PutUint32(ext[104:108], 600)
	e, err := ParseWithOptions(ext, nil, ParseOptions{})
	if err != nil {
		t.Fatalf("parse extended header: %v", err)
	}
	h := e.Header()
	if h.PixelFormat != 32 || !h.OpenGL || h.MicrometerSize != (SizeL{500, 600}) {
		t.Fatalf("extended header = %#v", h)
	}
	if h.DeviceSize != (SizeL{200, 200}) {
		t.Fatalf("device size = %#v", h.DeviceSize)
	}
	if e.HeaderDeviceSize() != (SizeL{200, 200}) {
		t.Fatalf("HeaderDeviceSize = %#v", e.HeaderDeviceSize())
	}
	if e.Bounds() != (RectL{0, 0, 200, 200}) {
		t.Fatalf("Bounds = %#v", e.Bounds())
	}
}

func TestDescriptionParsing(t *testing.T) {
	headerWith := func(nDesc, offDesc int, desc string, extra []byte) []byte {
		base := buildEMF()
		data := bCat(base[:88], extra)
		binary.LittleEndian.PutUint32(data[60:64], uint32(nDesc))
		binary.LittleEndian.PutUint32(data[64:68], uint32(offDesc))
		binary.LittleEndian.PutUint32(data[48:52], uint32(len(data)))
		_ = desc
		return data
	}
	// Description stored right after the header record; the record stream is
	// invalid but ParseWithOptions with non-strict opts only reads the header.
	text := []byte{0x41, 0, 0x42, 0, 0, 0}
	data := headerWith(3, 88, "", text)
	e, err := ParseWithOptions(data, nil, ParseOptions{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if e.Header().Description != "AB" {
		t.Fatalf("description = %q", e.Header().Description)
	}
	// nDesc clamps to MaxDescriptionLen.
	data = headerWith(100, 88, "", text)
	e, err = ParseWithOptions(data, nil, ParseOptions{Limits: Limits{MaxDescriptionLen: 1}})
	if err != nil {
		t.Fatalf("parse limited: %v", err)
	}
	if e.Header().Description != "A" {
		t.Fatalf("clamped description = %q", e.Header().Description)
	}
	// offDesc past the end yields no description.
	data = headerWith(3, 200, "", text)
	e, err = ParseWithOptions(data, nil, ParseOptions{})
	if err != nil {
		t.Fatalf("parse far: %v", err)
	}
	if e.Header().Description != "" {
		t.Fatalf("description = %q", e.Header().Description)
	}
	// nDesc runs past the buffer and gets clamped to the remaining bytes.
	data = headerWith(50, 88, "", []byte{0x43, 0})
	e, err = ParseWithOptions(data, nil, ParseOptions{})
	if err != nil {
		t.Fatalf("parse trailing: %v", err)
	}
	if e.Header().Description != "C" {
		t.Fatalf("truncated description = %q", e.Header().Description)
	}
	// nDesc == 0 / offDesc == 0 skip parsing.
	data = headerWith(0, 0, "", nil)
	e, err = ParseWithOptions(data, nil, ParseOptions{})
	if err != nil {
		t.Fatalf("parse no desc: %v", err)
	}
	if e.Header().Description != "" {
		t.Fatalf("description = %q", e.Header().Description)
	}
}

func TestParseStrictRejectsBrokenStream(t *testing.T) {
	data := buildEMF()
	data = data[:len(data)-4] // chop the last 4 bytes of EMR_EOF
	binary.LittleEndian.PutUint32(data[48:52], uint32(len(data)))
	if _, err := Parse(data, nil); err == nil {
		t.Fatal("strict parse accepted truncated stream")
	}
	if _, err := ParseWithOptions(data, nil, ParseOptions{}); err != nil {
		t.Fatalf("non-strict parse = %v", err)
	}
}

func TestPlayStrictPreScanFailure(t *testing.T) {
	data := buildEMF(emfRec(EMR_SETMAPMODE, bU32(MM_TEXT)))
	// Corrupt the record size so the strict pre-scan fails while Parse succeeds
	// later (parse happened before corruption here, so validate via Play direct).
	bad := append([]byte(nil), data...)
	binary.LittleEndian.PutUint32(bad[88+4:], 10) // unaligned size
	e, err := ParseWithOptions(bad, nil, ParseOptions{Strict: false})
	if err != nil {
		t.Fatalf("non-strict parse: %v", err)
	}
	e.opts.Strict = true
	dev := &recDevice{}
	e.dev = dev
	if err := e.Play(); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("strict Play err = %v", err)
	}
	if dev.beginCalls != 1 || dev.endCalls != 1 {
		t.Fatalf("device lifecycle begin=%d end=%d", dev.beginCalls, dev.endCalls)
	}
}

func TestEnsurePlusAndHeaderAccessors(t *testing.T) {
	e := &EMF{}
	if e.plus != nil {
		t.Fatal("fresh EMF should have nil plus state")
	}
	p1 := e.ensurePlus()
	if p1 == nil {
		t.Fatal("ensurePlus returned nil")
	}
	if e.ensurePlus() != p1 {
		t.Fatal("ensurePlus should reuse the state")
	}
}

func TestOutputSizeAndTransform(t *testing.T) {
	e := &EMF{}
	e.header.Bounds = RectL{0, 0, 0, 0}
	e.dc = *newDeviceContext()
	e.dc.viewExt = SizeL{CX: 0, CY: 0}
	w, h := e.OutputSize(0, 0)
	if w != 1 || h != 1 {
		t.Fatalf("degenerate OutputSize = %d,%d", w, h)
	}
	e.dc.viewExt = SizeL{CX: 50, CY: 40}
	w, h = e.OutputSize(0, 0)
	if w != 50 || h != 40 {
		t.Fatalf("viewport OutputSize = %d,%d", w, h)
	}
	e.header.Bounds = RectL{0, 0, 400, 200}
	if w, h := e.OutputSize(100, 0); w != 100 || h != 50 {
		t.Fatalf("maxW OutputSize = %d,%d", w, h)
	}
	if w, h := e.OutputSize(0, 50); w != 100 || h != 50 {
		t.Fatalf("maxH OutputSize = %d,%d", w, h)
	}
	// Extreme maxH causes the width to collapse; both are clamped to >= 1.
	if w, h := e.OutputSize(0, 1); w < 1 || h != 1 {
		t.Fatalf("clamped OutputSize = %d,%d", w, h)
	}
	if w, h := e.OutputSize(100000, 1); w < 1 || h != 1 {
		t.Fatalf("small result OutputSize = %d,%d", w, h)
	}

	// TransformPoint goes through toDevicePoint.
	e.dc = *newDeviceContext()
	e.dc.windowExt = SizeL{CX: 100, CY: 100}
	e.dc.viewExt = SizeL{CX: 200, CY: 200}
	x, y := e.TransformPoint(PointL{X: 10, Y: 20})
	if x != 20 || y != 40 {
		t.Fatalf("TransformPoint = %v,%v", x, y)
	}
	if e.DeviceContext() != &e.dc {
		t.Fatal("DeviceContext should point at the live DC")
	}

	// SetMaxSize forwards to the device and remembers the values.
	dev := &recDevice{}
	dev2 := &sizeDevice{recDevice: dev}
	e.dev = dev2
	e.SetMaxSize(300, 400)
	if e.maxW != 300 || e.maxH != 400 || dev2.maxW != 300 || dev2.maxH != 400 {
		t.Fatalf("SetMaxSize = %v,%v dev = %v,%v", e.maxW, e.maxH, dev2.maxW, dev2.maxH)
	}
	// Without a device it only records the values.
	e2 := &EMF{}
	e2.SetMaxSize(1, 2)
	if e2.maxW != 1 || e2.maxH != 2 {
		t.Fatalf("SetMaxSize no dev = %v,%v", e2.maxW, e2.maxH)
	}
}

type sizeDevice struct {
	*recDevice
	maxW, maxH float64
}

func (d *sizeDevice) setMaxSize(w, h float64) { d.maxW, d.maxH = w, h }

func TestLowLevelReaders(t *testing.T) {
	b := bCat(
		bI32(1), bI32(2), bI32(3), bI32(4),
		bI32(5), bI32(6), bI32(7), bI32(8),
	)
	rl := readRectL(b, 0)
	if rl != (RectL{1, 2, 3, 4}) {
		t.Fatalf("readRectL = %#v", rl)
	}
	if p := readPointL(b, 0); p != (PointL{1, 2}) {
		t.Fatalf("readPointL = %#v", p)
	}
	if s := readSizeL(b, 0); s != (SizeL{1, 2}) {
		t.Fatalf("readSizeL = %#v", s)
	}
	if c := readColorRef([]byte{1, 2, 3, 4}, 0); c != (ColorRef{1, 2, 3, 4}) {
		t.Fatalf("readColorRef = %#v", c)
	}
	xf := readXForm(bCat(bF32(1), bF32(2), bF32(3), bF32(4), bF32(5), bF32(6)), 0)
	if xf != (XForm{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("readXForm = %#v", xf)
	}
	pts := readPointsL(b, 0, 2)
	if len(pts) != 2 || pts[1] != (PointL{3, 4}) {
		t.Fatalf("readPointsL = %#v", pts)
	}
	p16 := readPoints16(bCat(bU16(0xFFFF), bU16(2), bU16(3), bU16(4)), 0, 2)
	if p16[0] != (PointL{-1, 2}) || p16[1] != (PointL{3, 4}) {
		t.Fatalf("readPoints16 = %#v", p16)
	}
}

func TestMultiplyXForm(t *testing.T) {
	ident := XForm{M11: 1, M22: 1}
	scale := XForm{M11: 2, M22: 3}
	trans := XForm{M11: 1, M22: 1, Dx: 10, Dy: 20}
	got := multiplyXForm(scale, trans)
	if got.M11 != 2 || got.M22 != 3 || got.Dx != 20 || got.Dy != 60 {
		t.Fatalf("scale*trans = %#v", got)
	}
	if got := multiplyXForm(ident, scale); got != scale {
		t.Fatalf("ident*scale = %#v", got)
	}
}

func TestAllZero(t *testing.T) {
	if !allZero(nil) || !allZero([]byte{0, 0}) {
		t.Fatal("zero slices should be all zero")
	}
	if allZero([]byte{0, 1}) {
		t.Fatal("non-zero slice reported all zero")
	}
}

func TestDIBImageHelper(t *testing.T) {
	// Minimal EMF without bitmaps: DIBImage returns nil.
	if img := DIBImage(buildEMF()); img != nil {
		t.Fatalf("DIBImage = %#v", img)
	}
}

func TestEMFSupportsImage(t *testing.T) {
	var _ image.Image = NewRasterDevice(10, 10).Image()
}

func TestIsEMFRejectsNonHeaderRecord(t *testing.T) {
	base := buildEMF()
	bad := append([]byte(nil), base...)
	binary.LittleEndian.PutUint32(bad[0:4], EMR_EOF)
	if IsEMF(bad) {
		t.Fatal("IsEMF accepted a non-header first record")
	}
}

func TestUnsupportedPolicies(t *testing.T) {
	// A record type that has no handler and no name.
	unknown := emfRec(0x7FFF, bU32(0))
	data := buildEMF(unknown)

	// Warn policy collects a diagnostic and continues.
	dev := &recDevice{}
	e, err := ParseWithOptions(data, dev, ParseOptions{UnsupportedPolicy: UnsupportedWarn})
	if err != nil {
		t.Fatalf("parse warn: %v", err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("play warn: %v", err)
	}
	diags := e.Diagnostics()
	if len(diags) != 1 || diags[0].RecordType != 0x7FFF || diags[0].Message != "unsupported record UNKNOWN" {
		t.Fatalf("diagnostics = %#v", diags)
	}

	// Fail policy returns UnsupportedError.
	_, err = playPlusOpts(t, data, ParseOptions{UnsupportedPolicy: UnsupportedFail})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("fail policy = %v", err)
	}
	// Ignored policy (default) is silent.
	e, err = ParseWithOptions(data, &recDevice{}, ParseOptions{})
	if err != nil {
		t.Fatalf("parse ignored: %v", err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("play ignored: %v", err)
	}
	if len(e.Diagnostics()) != 0 {
		t.Fatalf("ignored diagnostics = %#v", e.Diagnostics())
	}
}

func playPlusOpts(t *testing.T, data []byte, opts ParseOptions) (*EMF, error) {
	t.Helper()
	e, err := ParseWithOptions(data, &recDevice{}, opts)
	if err != nil {
		return nil, err
	}
	return e, e.Play()
}

func TestValidateAndInspectHeaderErrors(t *testing.T) {
	base := buildEMF()
	badBytes := append([]byte(nil), base...)
	binary.LittleEndian.PutUint32(badBytes[48:52], uint32(len(badBytes)+16))
	if err := Validate(badBytes, DefaultParseOptions()); err == nil {
		t.Fatal("Validate accepted oversized nBytes")
	}
	// Inspect goes through the same readHeader error path.
	if _, err := Inspect(badBytes); errors.Is(err, ErrNotEMF) || err == nil {
		t.Fatalf("Inspect oversized nBytes = %v", err)
	}
	// Records cannot fail after a valid header on a well-formed stream, but a
	// truncated stream trips the scan path.
	if _, err := Records(base[:len(base)-4]); err == nil {
		t.Fatal("Records accepted truncated stream")
	}
}

func TestModifyWorldTransformModes(t *testing.T) {
	run := func(mode uint32, pre ...[]byte) *deviceContext {
		xf := bCat(bF32(2), bF32(0), bF32(0), bF32(3), bF32(5), bF32(7))
		recs := append([][]byte{}, pre...)
		recs = append(recs, emfRec(EMR_MODIFYWORLDTRANSFORM, bCat(xf, bU32(mode))))
		data := buildEMF(recs...)
		e, err := ParseWithOptions(data, &recDevice{}, ParseOptions{UnsupportedPolicy: UnsupportedIgnored})
		if err != nil {
			t.Fatalf("parse mode %d: %v", mode, err)
		}
		if err := e.Play(); err != nil {
			t.Fatalf("play mode %d: %v", mode, err)
		}
		dc := e.DeviceContext()
		return dc
	}
	// MWT_IDENTITY resets.
	if dc := run(1); dc.hasWorld || dc.world.M11 != 1 || dc.world.Dy != 0 {
		t.Fatalf("identity = %#v", dc.world)
	}
	// MWT_LEFTMULTIPLY seeds identity when needed.
	if dc := run(2); !dc.hasWorld || dc.world.M11 != 2 || dc.world.M22 != 3 {
		t.Fatalf("left = %#v", dc.world)
	}
	// MWT_RIGHTMULTIPLY seeds identity when needed.
	if dc := run(3); !dc.hasWorld || dc.world.M11 != 2 || dc.world.M22 != 3 || dc.world.Dx != 5 || dc.world.Dy != 7 {
		t.Fatalf("right seed = %#v", dc.world)
	}
	// LEFTMULTIPLY and RIGHTMULTIPLY with an existing transform. The expected
	// offsets were measured with Windows GDI for this specified XForm;
	// non-diagonal golden cases live in TestStateRecordsModifyWorldAffine.
	setWorld := emfRec(EMR_SETWORLDTRANSFORM, bCat(bF32(1), bF32(0), bF32(0), bF32(1), bF32(10), bF32(20)))
	if dc := run(2, setWorld); dc.world.M11 != 2 || dc.world.Dx != 15 || dc.world.Dy != 27 {
		t.Fatalf("left existing = %#v", dc.world)
	}
	if dc := run(3, setWorld); !dc.hasWorld || dc.world.M11 != 2 || dc.world.Dx != 25 || dc.world.Dy != 67 {
		t.Fatalf("right existing = %#v", dc.world)
	}
	// MWT_SET assigns directly.
	if dc := run(4); dc.world.M11 != 2 || dc.world.Dx != 5 {
		t.Fatalf("set = %#v", dc.world)
	}
	// Undefined modes are neither SET nor identity; see
	// TestModifyWorldTransformInvalidMode for strict and compat behavior.
}

func TestModifyWorldTransformInvalidMode(t *testing.T) {
	for _, mode := range []uint32{0, 5, 99, math.MaxUint32} {
		rec := emfRec(EMR_MODIFYWORLDTRANSFORM, bCat(bCat(bF32(2), bF32(0), bF32(0), bF32(3), bF32(5), bF32(7)), bU32(mode)))
		data := buildEMF(rec)
		// Well-sized bodies are structurally parseable regardless of enum.
		if _, err := Parse(data, nil); err != nil {
			t.Fatalf("structural Parse mode %d: %v", mode, err)
		}
		e, err := Parse(data, &recDevice{})
		if err != nil {
			t.Fatal(err)
		}
		prior := XForm{M11: 4, M12: 1, M21: 2, M22: 5, Dx: 11, Dy: 13}
		e.dc.world = prior
		e.dc.hasWorld = true
		e.idx, e.off = 7, 111
		err = e.playRecord(EMR_MODIFYWORLDTRANSFORM, rec)
		if !errors.Is(err, ErrInvalidEMF) || len(e.Diagnostics()) != 0 {
			t.Fatalf("strict mode %d err=%v diagnostics=%+v", mode, err, e.Diagnostics())
		}
		var pe *ParseError
		if !errors.As(err, &pe) || pe.Kind != ErrInvalidEMF || pe.RecordType != EMR_MODIFYWORLDTRANSFORM || pe.RecordIndex != 7 || pe.Offset != 111 {
			t.Fatalf("mode %d error location=%+v err=%v", mode, pe, err)
		}
		if !e.dc.hasWorld || e.dc.world != prior {
			t.Fatalf("strict mode %d changed existing world=%+v has=%v", mode, e.dc.world, e.dc.hasWorld)
		}
		// Strict Play on a fresh context rejects rather than applying the mode.
		fresh, err := Parse(data, &recDevice{})
		if err != nil {
			t.Fatal(err)
		}
		if err := fresh.Play(); !errors.Is(err, ErrInvalidEMF) {
			t.Fatalf("fresh strict mode %d err=%v", mode, err)
		}
		if fresh.dc.hasWorld || fresh.dc.world != (XForm{}) {
			t.Fatalf("fresh strict mode %d committed world=%+v has=%v", mode, fresh.dc.world, fresh.dc.hasWorld)
		}

		compat, err := ParseWithOptions(data, &recDevice{}, ParseOptions{UnsupportedPolicy: UnsupportedIgnored})
		if err != nil {
			t.Fatal(err)
		}
		if err := compat.Play(); err != nil {
			t.Fatalf("compat mode %d err=%v", mode, err)
		}
		if compat.dc.hasWorld || compat.dc.world != (XForm{}) {
			t.Fatalf("compat mode %d committed world=%+v has=%v", mode, compat.dc.world, compat.dc.hasWorld)
		}
		ds := compat.Diagnostics()
		if len(ds) != 1 || ds[0].RecordType != EMR_MODIFYWORLDTRANSFORM || ds[0].Message == "" || ds[0].Offset <= 0 || ds[0].RecordIndex != 2 {
			t.Fatalf("compat mode %d diagnostics=%+v", mode, ds)
		}
	}
}

func TestOutputSizePostClamp(t *testing.T) {
	e := &EMF{}
	e.header.Bounds = RectL{0, 0, 1000, 10}
	// maxW squeezes the height below 1, then maxH squeezes the width below 1.
	w, h := e.OutputSize(0.5, 0.5)
	if w != 1 || h != 1 {
		t.Fatalf("OutputSize = %d,%d", w, h)
	}
}

// extendedHeaderStream builds an EMR_HEADER record of hdrSize bytes followed
// by a valid EMR_EOF, with nBytes/nRecords patched to match the stream.
func extendedHeaderStream(hdrSize int) []byte {
	b := make([]byte, hdrSize)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[off:off+4], v) }
	put(0, EMR_HEADER)
	put(4, uint32(hdrSize))
	put(16, 200)
	put(20, 200)
	put(32, 2000)
	put(36, 2000)
	put(40, emfSignature)
	put(44, emfVersion)
	binary.LittleEndian.PutUint16(b[56:58], 1)
	put(72, 200)
	put(76, 200)
	put(80, 100)
	put(84, 100)
	b = append(b, emfRec(EMR_EOF, bCat(bU32(0), bU32(16), bU32(20)))...)
	put(48, uint32(len(b)))
	put(52, 2)
	return b
}

func TestHeaderFigure3AndStrictValidation(t *testing.T) {
	if err := Validate(extendedHeaderStream(108), DefaultParseOptions()); err != nil {
		t.Fatalf("valid extended header: %v", err)
	}

	// 100-byte header reads HeaderExtension1 but not HeaderExtension2.
	h100 := extendedHeaderStream(100)
	binary.LittleEndian.PutUint32(h100[96:100], 1)
	e, err := Parse(h100, nil)
	if err != nil {
		t.Fatalf("h100: %v", err)
	}
	if !e.Header().OpenGL || e.Header().MicrometerSize != (SizeL{}) {
		t.Fatalf("h100 header = %#v", e.Header())
	}

	// A description inside the record reduces HeaderSize to its offset.
	desc := extendedHeaderStream(120)
	binary.LittleEndian.PutUint32(desc[60:64], 2)
	binary.LittleEndian.PutUint32(desc[64:68], 100)
	e, err = Parse(desc, nil)
	if err != nil {
		t.Fatalf("desc header: %v", err)
	}
	if e.Header().HeaderSize != 100 {
		t.Fatalf("desc HeaderSize = %d", e.Header().HeaderSize)
	}

	// A pixel format descriptor earlier than the description wins.
	pix := extendedHeaderStream(120)
	binary.LittleEndian.PutUint32(pix[88:92], 8)
	binary.LittleEndian.PutUint32(pix[92:96], 104)
	e, err = Parse(pix, nil)
	if err != nil {
		t.Fatalf("pixel header: %v", err)
	}
	if e.Header().HeaderSize != 104 || e.Header().PixelFormat != 8 ||
		e.Header().PixelFormatOffset != 104 || e.Header().MicrometerSize != (SizeL{}) {
		t.Fatalf("pixel header = %#v", e.Header())
	}

	if err := Validate(extendedHeaderStream(88), DefaultParseOptions()); err != nil {
		t.Fatalf("base header: %v", err)
	}

	cases := []struct {
		name  string
		build func() []byte
		msg   string
	}{
		{"reserved", func() []byte {
			b := extendedHeaderStream(108)
			binary.LittleEndian.PutUint16(b[58:60], 1)
			return b
		}, "reserved"},
		{"bOpenGL", func() []byte {
			b := extendedHeaderStream(108)
			binary.LittleEndian.PutUint32(b[96:100], 2)
			return b
		}, "bOpenGL"},
		{"incompletePixel", func() []byte {
			b := extendedHeaderStream(108)
			binary.LittleEndian.PutUint32(b[88:92], 32)
			return b
		}, "incomplete pixel format"},
		{"pixelOutOfRange", func() []byte {
			b := extendedHeaderStream(120)
			binary.LittleEndian.PutUint32(b[88:92], 32)
			binary.LittleEndian.PutUint32(b[92:96], 104)
			return b
		}, "pixel format descriptor out of range"},
		{"descOffsetTooSmall", func() []byte {
			b := extendedHeaderStream(88)
			binary.LittleEndian.PutUint32(b[60:64], 1)
			binary.LittleEndian.PutUint32(b[64:68], 86)
			return b
		}, "description out of range"},
		{"descPastSize", func() []byte {
			b := extendedHeaderStream(88)
			binary.LittleEndian.PutUint32(b[60:64], 100)
			binary.LittleEndian.PutUint32(b[64:68], 88)
			return b
		}, "description out of range"},
		{"descriptionPixelOverlap", func() []byte {
			b := extendedHeaderStream(128)
			binary.LittleEndian.PutUint32(b[60:64], 4)
			binary.LittleEndian.PutUint32(b[64:68], 112)
			binary.LittleEndian.PutUint32(b[88:92], 16)
			binary.LittleEndian.PutUint32(b[92:96], 104)
			return b
		}, "description overlaps pixel format descriptor"},
	}
	for _, tc := range cases {
		err := Validate(tc.build(), DefaultParseOptions())
		if !errors.Is(err, ErrInvalidEMF) || !strings.Contains(err.Error(), tc.msg) {
			t.Fatalf("%s = %v", tc.name, err)
		}
	}

	adjacent := extendedHeaderStream(128)
	binary.LittleEndian.PutUint32(adjacent[60:64], 4)
	binary.LittleEndian.PutUint32(adjacent[64:68], 112)
	binary.LittleEndian.PutUint32(adjacent[88:92], 8)
	binary.LittleEndian.PutUint32(adjacent[92:96], 104)
	if err := Validate(adjacent, DefaultParseOptions()); err != nil {
		t.Fatalf("adjacent description and pixel format ranges: %v", err)
	}

	handles := extendedHeaderStream(88)
	binary.LittleEndian.PutUint16(handles[56:58], 2)
	if err := Validate(handles, ParseOptions{Strict: true, Limits: Limits{MaxObjects: 1}}); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("nHandles limit = %v", err)
	}
}

func TestDIBPatternBrushDataRanges(t *testing.T) {
	buildStream := func(typ uint32, offBmi, cbBmi, offBits, cbBits uint32, payload []byte) []byte {
		rec := rawRec(typ, bCat(
			bU32(1), bU32(0), bU32(offBmi), bU32(cbBmi), bU32(offBits), bU32(cbBits), payload,
		))
		base := extendedHeaderStream(88)
		stream := bCat(base[:88], rec, base[88:])
		binary.LittleEndian.PutUint32(stream[48:52], uint32(len(stream)))
		binary.LittleEndian.PutUint32(stream[52:56], 3)
		return stream
	}

	for _, typ := range []uint32{EMR_CREATEDIBPATTERNBRUSHPT, EMR_CREATEMONOBRUSH} {
		// DIB blocks may be separated by unused bytes and need not be contiguous.
		valid := buildStream(typ, 32, 4, 40, 4, make([]byte, 12))
		if err := Validate(valid, DefaultParseOptions()); err != nil {
			t.Fatalf("%s separated blocks: %v", RecordName(typ), err)
		}

		cases := []struct {
			name            string
			offBmi, cbBmi   uint32
			offBits, cbBits uint32
			payload         []byte
			want            string
		}{
			{"headerBeyondRecord", 32, 8, 0, 0, make([]byte, 4), "DIB header range"},
			{"overlap", 32, 8, 36, 4, make([]byte, 8), "overlaps DIB bits"},
			{"misaligned", 33, 4, 0, 0, make([]byte, 8), "misaligned"},
			{"incompletePair", 32, 0, 0, 0, make([]byte, 8), "offset and size"},
		}
		for _, tc := range cases {
			stream := buildStream(typ, tc.offBmi, tc.cbBmi, tc.offBits, tc.cbBits, tc.payload)
			err := Validate(stream, DefaultParseOptions())
			if !errors.Is(err, ErrInvalidEMF) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s %s: got %v, want %q", RecordName(typ), tc.name, err, tc.want)
			}
		}
	}
}

func TestExtCreatePenVariableDataRanges(t *testing.T) {
	buildStream := func(numEntries, offBmi, cbBmi, offBits, cbBits uint32, styleEntries, payload []byte) []byte {
		body := bCat(
			bU32(1), bU32(offBmi), bU32(cbBmi), bU32(offBits), bU32(cbBits),
			bU32(PS_USERSTYLE), bU32(1), bU32(BS_SOLID), bU32(0), bU32(0), bU32(numEntries),
			styleEntries, payload,
		)
		rec := rawRec(EMR_EXTCREATEPEN, body)
		base := extendedHeaderStream(88)
		stream := bCat(base[:88], rec, base[88:])
		binary.LittleEndian.PutUint32(stream[48:52], uint32(len(stream)))
		binary.LittleEndian.PutUint32(stream[52:56], 3)
		return stream
	}

	if err := Validate(buildStream(2, 0, 0, 0, 0, bCat(bU32(3), bU32(2)), nil), DefaultParseOptions()); err != nil {
		t.Fatalf("valid style entries: %v", err)
	}
	if err := Validate(buildStream(1, 56, 4, 60, 4, bU32(3), make([]byte, 8)), DefaultParseOptions()); err != nil {
		t.Fatalf("valid optional DIB blocks: %v", err)
	}
	// 部分 GDI 写手对未提供的可选 DIB 块写 offBmi=offBits=记录长度、cbBmi=cbBits=0。
	if err := Validate(buildStream(1, 56, 0, 56, 0, bU32(3), nil), DefaultParseOptions()); err != nil {
		t.Fatalf("empty DIB blocks at record end: %v", err)
	}

	shortRecord := rawRec(EMR_EXTCREATEPEN, make([]byte, 36))
	base := extendedHeaderStream(88)
	shortStream := bCat(base[:88], shortRecord, base[88:])
	binary.LittleEndian.PutUint32(shortStream[48:52], uint32(len(shortStream)))
	binary.LittleEndian.PutUint32(shortStream[52:56], 3)
	if err := Validate(shortStream, DefaultParseOptions()); !errors.Is(err, ErrInvalidEMF) ||
		!strings.Contains(err.Error(), "record smaller than minimum size") {
		t.Fatalf("truncated LogPenEx fixed fields: %v", err)
	}

	cases := []struct {
		name                  string
		numEntries            uint32
		offBmi, cbBmi         uint32
		offBits, cbBits       uint32
		styleEntries, payload []byte
		want                  string
	}{
		{"styleArrayTruncated", 2, 0, 0, 0, 0, bU32(3), nil, "style entries exceed record size"},
		{"dibOverlapsStyleArray", 1, 52, 4, 0, 0, bU32(3), make([]byte, 8), "DIB header range"},
		{"dibBlocksOverlap", 0, 52, 8, 56, 4, nil, make([]byte, 8), "overlaps DIB bits"},
		{"dibPastRecord", 0, 52, 12, 0, 0, nil, make([]byte, 4), "DIB header range"},
		{"dibSizeZeroAtStyleArray", 1, 52, 0, 0, 0, bU32(3), make([]byte, 8), "offset and size"},
		{"dibSizeZeroPastRecord", 1, 60, 0, 0, 0, bU32(3), nil, "offset and size"},
	}
	for _, tc := range cases {
		err := Validate(buildStream(tc.numEntries, tc.offBmi, tc.cbBmi, tc.offBits, tc.cbBits, tc.styleEntries, tc.payload), DefaultParseOptions())
		if !errors.Is(err, ErrInvalidEMF) || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: got %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestEMREofValidation(t *testing.T) {
	good := buildEMF()
	eofOff := len(good) - 20
	invalid := func(nPal, offPal uint32) error {
		b := append([]byte(nil), good...)
		binary.LittleEndian.PutUint32(b[eofOff+8:], nPal)
		binary.LittleEndian.PutUint32(b[eofOff+12:], offPal)
		return Validate(b, DefaultParseOptions())
	}

	for _, offPal := range []uint32{8, 24} {
		err := invalid(0, offPal)
		if !errors.Is(err, ErrInvalidEMF) || !strings.Contains(err.Error(), "offPalEntries out of range") {
			t.Fatalf("nPal=0 offPal=%d = %v", offPal, err)
		}
	}
	for _, offPal := range []uint32{8, 16} {
		err := invalid(1, offPal)
		if !errors.Is(err, ErrInvalidEMF) || !strings.Contains(err.Error(), "palette entries out of range") {
			t.Fatalf("nPal=1 offPal=%d = %v", offPal, err)
		}
	}

	// A palette entry that fits before SizeLast with a matching header count.
	pal := make([]byte, 88)
	copy(pal, good[:88])
	binary.LittleEndian.PutUint32(pal[68:72], 1)
	pal = append(pal, emfRec(EMR_EOF, bCat(bU32(1), bU32(16), bU32(0), bU32(24)))...)
	binary.LittleEndian.PutUint32(pal[48:52], uint32(len(pal)))
	binary.LittleEndian.PutUint32(pal[52:56], 2)
	if err := Validate(pal, DefaultParseOptions()); err != nil {
		t.Fatalf("valid palette EOF: %v", err)
	}
}
