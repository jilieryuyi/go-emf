package emf

import (
	"errors"
	"image"
	"image/color"
	"math"
	"testing"
)

type epGdiDevice struct {
	emptyDevice
	fills   [][]PointL
	strokes [][]PointL
}

func (d *epGdiDevice) fillPolygon(p []PointL)    { d.fills = append(d.fills, p) }
func (d *epGdiDevice) strokePolyline(p []PointL) { d.strokes = append(d.strokes, p) }

type epScaleDevice struct {
	*recDevice
	scale float64
}

func (d *epScaleDevice) beginPlayback(e *EMF) {
	d.recDevice.beginPlayback(e)
	e.DeviceContext().pixelScale = d.scale
}

func epDirect(dev Device) *EMF {
	return &EMF{
		dev:  dev,
		dc:   *newDeviceContext(),
		plus: newPlusState(),
		opts: ParseOptions{UnsupportedPolicy: UnsupportedIgnored},
	}
}

func epPlayOpts(t *testing.T, dev Device, opts ParseOptions, recs ...[]byte) (*EMF, error) {
	t.Helper()
	data := buildEMFPlus(recs...)
	e, err := ParseWithOptions(data, dev, opts)
	if err != nil {
		return nil, err
	}
	return e, e.Play()
}

func TestPlusPlayPureHelpers(t *testing.T) {
	if got := clampInt(-1, 0, 12); got != 0 {
		t.Fatalf("clampInt low=%d", got)
	}
	if got := clampInt(20, 0, 12); got != 12 {
		t.Fatalf("clampInt high=%d", got)
	}
	if got := clampInt(5, 0, 12); got != 5 {
		t.Fatalf("clampInt mid=%d", got)
	}
	if formatHex16(0x00AB) != "00AB" {
		t.Fatalf("formatHex16=%q", formatHex16(0x00AB))
	}
	if formatHex16(0xFFFF) != "FFFF" {
		t.Fatalf("formatHex16=%q", formatHex16(0xFFFF))
	}
	if itoa(0) != "0" || itoa(123) != "123" || itoa(-45) != "-45" {
		t.Fatalf("itoa=%q %q %q", itoa(0), itoa(123), itoa(-45))
	}

	poly := ellipsePlusPoly(plusRectF{0, 0, 10, 20}, 4)
	if len(poly) != 9 {
		t.Fatalf("ellipse poly len=%d", len(poly))
	}
	if math.Abs(poly[0].X-10) > 1e-9 || math.Abs(poly[0].Y-10) > 1e-9 {
		t.Fatalf("ellipse first=%v", poly[0])
	}

	pie := piePlusPoly(plusRectF{0, 0, 10, 10}, -90, 720, 72)
	if len(pie) != 146 {
		t.Fatalf("pie poly len=%d", len(pie))
	}
	if pie[0].X != 5 || pie[0].Y != 5 {
		t.Fatalf("pie center=%v", pie[0])
	}
	arcs := pieArcSegs(plusRectF{0, 0, 10, 10}, 0, 90, 8)
	if len(arcs) != 2 {
		t.Fatalf("pie arcs=%d", len(arcs))
	}

	if got := cardinalSpline(nil, 0, false); len(got) != 0 {
		t.Fatalf("cardinal nil=%d", len(got))
	}
	if got := cardinalSpline([]plusPt{{1, 2}}, 0, false); len(got) != 1 || got[0].X != 1 {
		t.Fatalf("cardinal one=%v", got)
	}
	closed := cardinalSpline([]plusPt{{0, 0}, {10, 0}, {5, 10}}, 2, true)
	if len(closed) != 24 {
		t.Fatalf("cardinal closed len=%d", len(closed))
	}
	open := cardinalSpline([]plusPt{{0, 0}, {10, 0}, {5, 10}}, -1, false)
	if len(open) != 16 {
		t.Fatalf("cardinal open len=%d", len(open))
	}
	if got := closedCardinal([]plusPt{{0, 0}, {10, 0}, {5, 10}}, 0); len(got) != 24 {
		t.Fatalf("closedCardinal len=%d", len(got))
	}

	sx, sy, ok := matrixScale(plusScale(2, 3))
	if sx != 2 || sy != 3 || !ok {
		t.Fatalf("matrixScale=%v %v %v", sx, sy, ok)
	}
	if _, _, ok := matrixScale(plusMatrix{}); ok {
		t.Fatal("zero matrix reported ok")
	}

	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	if imageFromPlus(nil) != nil {
		t.Fatal("imageFromPlus(nil) should be nil")
	}
	if got := imageFromPlus(&plusImage{img: img}); got == nil || got.Bounds() != img.Bounds() {
		t.Fatal("imageFromPlus should return the embedded image")
	}

	e := epDirect(&recDevice{})
	if r := e.resizeOf(0, rectFData(1, 2, 3, 4), 0); r.X != 1 || r.Y != 2 || r.W != 3 || r.H != 4 {
		t.Fatalf("resizeOf float=%v", r)
	}
	if r := e.resizeOf(plusFlagC, rectData(-1, 2, 3, 4), 0); r.X != -1 || r.Y != 2 || r.W != 3 || r.H != 4 {
		t.Fatalf("resizeOf int=%v", r)
	}

	if pts, off := e.plusPointsAt(0, pointBytes([2]float32{1, 2}, [2]float32{3, 4}), 0, 2); len(pts) != 2 || off != 16 {
		t.Fatalf("plusPointsAt=%v %d", pts, off)
	}
	if pts, _ := e.plusPointsAt(0, nil, 0, 1<<21); pts != nil {
		t.Fatal("plusPointsAt should reject >1<<20")
	}
	if pts, _ := e.plusPointsAt(0, nil, 0, -1); pts != nil {
		t.Fatal("plusPointsAt should reject negative")
	}

	if b := e.plusBrushFor(0, 5); b.kind != plusBrushSolid || b.solid.A != 0 {
		t.Fatalf("default brush=%+v", b)
	}
	if b := e.plusColorBrush(plusFlagS, 0xFF112233); b.kind != plusBrushSolid || b.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("inline brush=%+v", b)
	}
	if p := e.plusPenFor(5); p.width != 1 || p.brush.solid.A != 255 {
		t.Fatalf("default pen=%+v", p)
	}
	if e.plusPathFor(5) != nil {
		t.Fatal("missing path should be nil")
	}
	if e.plusImageFor(5) != nil {
		t.Fatal("missing image should be nil")
	}
}

func TestPlayEMFPlusStreamAndErrors(t *testing.T) {
	e0 := epDirect(&recDevice{})
	if err := e0.playEMFPlus(nil); err != nil {
		t.Fatal(err)
	}
	if err := e0.playEMFPlus([]byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if err := e0.playEMFPlus(bU32(0x11223344)); err != nil {
		t.Fatal(err)
	}
	if err := e0.playEMFPlus(plusStream()); err != nil {
		t.Fatal(err)
	}
	if len(e0.plus.streamBuf) != 0 {
		t.Fatalf("streamBuf=%d", len(e0.plus.streamBuf))
	}

	strict := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored}

	badSize := plusRecRaw(EmfPlusRecordTypeComment, 0, 8, 0, nil)
	e, err := playPlus(t, &recDevice{}, badSize)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(e, "EMF+ record size smaller than 12") {
		t.Fatal("missing size<12 diagnostic")
	}
	if _, err := epPlayOpts(t, &recDevice{}, strict, badSize); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("strict size<12 err=%v", err)
	}

	badAlign := plusRecRaw(EmfPlusRecordTypeComment, 0, 14, 2, []byte{0, 0})
	e, err = playPlus(t, &recDevice{}, badAlign)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(e, "EMF+ record size not 4-byte aligned") {
		t.Fatal("missing alignment diagnostic")
	}
	if _, err := epPlayOpts(t, &recDevice{}, strict, badAlign); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("strict align err=%v", err)
	}

	badData := plusRecRaw(EmfPlusRecordTypeComment, 0, 16, 0, make([]byte, 4))
	e, err = playPlus(t, &recDevice{}, badData)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(e, "EMF+ record DataSize does not match Size") {
		t.Fatal("missing DataSize diagnostic")
	}
	if _, err := epPlayOpts(t, &recDevice{}, strict, badData); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("strict DataSize err=%v", err)
	}

	limOpts := ParseOptions{Limits: Limits{MaxEMFPlusRecords: 1}, UnsupportedPolicy: UnsupportedIgnored}
	eLim, err := epPlayOpts(t, &recDevice{}, limOpts, plusRec(EmfPlusRecordTypeComment, 0, nil))
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(eLim, "MaxEMFPlusRecords") {
		t.Fatal("missing record limit diagnostic")
	}
	strictLim := strict
	strictLim.Limits = Limits{MaxEMFPlusRecords: 1}
	if _, err := epPlayOpts(t, &recDevice{}, strictLim, plusRec(EmfPlusRecordTypeComment, 0, nil)); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("strict record limit err=%v", err)
	}

	truncHdr := plusRec(EmfPlusRecordTypeHeader, 0, bU32(0))
	eHdr, err := playPlus(t, &recDevice{}, truncHdr)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(eHdr, "EmfPlusHeader truncated") {
		t.Fatal("missing truncated header diagnostic")
	}
	if _, err := epPlayOpts(t, &recDevice{}, strict, truncHdr); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("strict truncated header err=%v", err)
	}

	eUnk, err := playPlus(t, &recDevice{}, plusRec(0x4ABD, 0, nil))
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(eUnk, "unknown EMF+ record 0x4ABD") {
		t.Fatal("missing unknown record diagnostic")
	}
}

func TestPlayEMFPlusSplitAcrossComments(t *testing.T) {
	dev := &recDevice{}
	fill := plusRec(EmfPlusRecordTypeClear, 0, bU32(0x80112233))
	cut := len(fill) - 4
	recA := commentRec(plusStream(plusHeaderRec(), fill[:cut]))
	recB := commentRec(plusStream(fill[cut:]))
	data := buildEMF(recA, recB)
	e, err := ParseWithOptions(data, dev, ParseOptions{UnsupportedPolicy: UnsupportedIgnored})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	if len(dev.plusClears) != 1 {
		t.Fatalf("clears=%d", len(dev.plusClears))
	}
	want := color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0x80}
	if dev.plusClears[0] != want {
		t.Fatalf("clear color=%v want %v", dev.plusClears[0], want)
	}
	if len(e.plus.streamBuf) != 0 {
		t.Fatalf("streamBuf not drained: %d", len(e.plus.streamBuf))
	}

	// A trailing incomplete record stays buffered for a future comment.
	dev2 := &recDevice{}
	data2 := buildEMF(commentRec(plusStream(plusHeaderRec(), fill[:cut])))
	e2, err := ParseWithOptions(data2, dev2, ParseOptions{UnsupportedPolicy: UnsupportedIgnored})
	if err != nil {
		t.Fatal(err)
	}
	if err := e2.Play(); err != nil {
		t.Fatal(err)
	}
	if len(e2.plus.streamBuf) != cut {
		t.Fatalf("streamBuf=%d want %d", len(e2.plus.streamBuf), cut)
	}
	if len(dev2.plusClears) != 0 {
		t.Fatal("incomplete record must not be played")
	}
}

func TestPlayPlusHeaderAndState(t *testing.T) {
	dev := &recDevice{}
	badVer := plusHeaderData(0x12340000, true, 0, -5)
	e, err := playPlus(t, dev, plusRec(EmfPlusRecordTypeHeader, 0x0001, badVer))
	if err != nil {
		t.Fatal(err)
	}
	if !e.plus.headerSeen || !e.plus.dual || !e.plus.video {
		t.Fatalf("header state=%+v", e.plus)
	}
	if e.plus.dpiX != 96 || e.plus.dpiY != 96 {
		t.Fatalf("dpi=%v,%v", e.plus.dpiX, e.plus.dpiY)
	}
	if e.plus.emfRecordsEnabled {
		t.Fatal("header must disable GDI records")
	}
	if !hasDiag(e, "unexpected EmfPlusHeader version signature") {
		t.Fatal("missing version signature diagnostic")
	}

	dev2 := &recDevice{}
	e2, err := playPlus(t, dev2,
		plusRec(EmfPlusRecordTypeSetRenderingOrigin, 0, bCat(bI32(-5), bI32(7))),
		plusRec(EmfPlusRecordTypeSetRenderingOrigin, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeSetAntiAliasMode, 0x0045, nil),
		plusRec(EmfPlusRecordTypeSetTextRenderingHint, 0x01FF, nil),
		plusRec(EmfPlusRecordTypeSetTextContrast, 20, nil),
		plusRec(EmfPlusRecordTypeSetInterpolationMode, 3, nil),
		plusRec(EmfPlusRecordTypeSetPixelOffsetMode, 4, nil),
		plusRec(EmfPlusRecordTypeSetCompositingMode, 1, nil),
		plusRec(EmfPlusRecordTypeSetCompositingQuality, 2, nil),
	)
	if err != nil {
		t.Fatal(err)
	}
	if e2.plus.originX != -5 || e2.plus.originY != 7 {
		t.Fatalf("origin=%d,%d", e2.plus.originX, e2.plus.originY)
	}
	if e2.plus.smoothing != 0x45 || e2.plus.textHint != 0xFF {
		t.Fatalf("smoothing=%d textHint=%d", e2.plus.smoothing, e2.plus.textHint)
	}
	if e2.plus.textContrast != 12 {
		t.Fatalf("textContrast=%d", e2.plus.textContrast)
	}
	if !hasDiag(e2, "EmfPlusSetTextContrast out of range 0..12") {
		t.Fatal("missing text contrast diagnostic")
	}
	if e2.plus.interp != 3 || e2.plus.pixelOffset != 4 || e2.plus.compositing != 1 || e2.plus.compQuality != 2 {
		t.Fatalf("state=%+v", e2.plus)
	}
}

func TestPlayPlusCommentAndModeRecords(t *testing.T) {
	dev := &recDevice{}
	e, err := playPlus(t, dev,
		plusRec(EmfPlusRecordTypeComment, 0, nil),
		plusRec(EmfPlusRecordTypeMultiFormatStart, 0, nil),
		plusRec(EmfPlusRecordTypeMultiFormatSection, 0, nil),
		plusRec(EmfPlusRecordTypeMultiFormatEnd, 0, nil),
		plusRec(EmfPlusRecordTypeSerializableObject, 0, nil),
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Diagnostics()) != 0 {
		t.Fatalf("unexpected diagnostics: %v", e.Diagnostics())
	}

	// EmfPlusEndOfFile disables GDI records.
	pt := bCat(bI32(0), bI32(0))
	gdi := bCat(emfRec(EMR_MOVETOEX, pt), emfRec(EMR_LINETO, bCat(bI32(10), bI32(10))))
	stream := commentRec(plusStream(plusHeaderRec(), plusRec(EmfPlusRecordTypeEndOfFile, 0, nil)))
	devGDI := &recDevice{}
	data := buildEMF(stream, gdi)
	e1, err := ParseWithOptions(data, devGDI, ParseOptions{UnsupportedPolicy: UnsupportedIgnored})
	if err != nil {
		t.Fatal(err)
	}
	if err := e1.Play(); err != nil {
		t.Fatal(err)
	}
	if len(devGDI.strokes) != 0 {
		t.Fatalf("GDI records after EndOfFile must be ignored, got %d", len(devGDI.strokes))
	}

	// EmfPlusGetDC re-enables GDI records.
	stream2 := commentRec(plusStream(plusHeaderRec(),
		plusRec(EmfPlusRecordTypeEndOfFile, 0, nil),
		plusRec(EmfPlusRecordTypeGetDC, 0, nil)))
	devGDI2 := &recDevice{}
	data2 := buildEMF(stream2, gdi)
	e2, err := ParseWithOptions(data2, devGDI2, ParseOptions{UnsupportedPolicy: UnsupportedIgnored})
	if err != nil {
		t.Fatal(err)
	}
	if err := e2.Play(); err != nil {
		t.Fatal(err)
	}
	if len(devGDI2.strokes) != 1 {
		t.Fatalf("GDI records after GetDC should play, got %d", len(devGDI2.strokes))
	}
}

func TestPlayPlusSaveRestoreAndContainers(t *testing.T) {
	dev := &recDevice{}
	e, err := playPlus(t, dev,
		plusRec(EmfPlusRecordTypeRestore, 0, bU32(1)),
		plusRec(EmfPlusRecordTypeSetPageTransform, plusUnitPoint, bF32(2)),
		plusRec(EmfPlusRecordTypeSave, 0, nil),
		plusRec(EmfPlusRecordTypeSetPageTransform, plusUnitInch, bF32(3)),
		plusRec(EmfPlusRecordTypeRestore, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeRestore, 0, bU32(1)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if e.plus.pageUnit != plusUnitPoint || e.plus.pageScale != 2 {
		t.Fatalf("restored page state=%d/%v", e.plus.pageUnit, e.plus.pageScale)
	}

	// Direct plusRestore edge cases.
	eD := epDirect(&recDevice{})
	eD.plusRestore(nil)
	eD.plusRestore(bU32(1))
	eD.plus.saves = append(eD.plus.saves, plusSaveEntry{level: 0, state: eD.plus.clone()})
	eD.plus.world = plusTranslate(5, 5)
	// Unknown levels still pop the most recent state instead of leaking the
	// entry on the stack.
	eD.plusRestore(bU32(9))
	if !eD.plus.world.isIdent() || len(eD.plus.saves) != 0 {
		t.Fatalf("out of range level must pop the top state: world=%+v saves=%d", eD.plus.world, len(eD.plus.saves))
	}

	// BeginContainer with non-zero rectangles scales to map dst onto src.
	bc := bCat(rectFData(0, 0, 100, 100), rectFData(0, 0, 200, 200), bU32(7))
	devC := &recDevice{}
	eC, err := playPlus(t, devC, plusRec(EmfPlusRecordTypeBeginContainer, 0, bc))
	if err != nil {
		t.Fatal(err)
	}
	if eC.plus.world.M11 != 2 || eC.plus.world.M22 != 2 {
		t.Fatalf("container world=%+v", eC.plus.world)
	}
	if len(eC.plus.containers) != 1 || eC.plus.containers[0].index != 7 {
		t.Fatalf("containers=%+v", eC.plus.containers)
	}

	// Zero-sized rectangles keep the world transform.
	bcZero := bCat(rectFData(0, 0, 0, 10), rectFData(0, 0, 10, 10), bU32(1))
	eZ, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeBeginContainer, 0, bcZero))
	if err != nil {
		t.Fatal(err)
	}
	if !eZ.plus.world.isIdent() {
		t.Fatalf("zero container world=%+v", eZ.plus.world)
	}

	// Truncated BeginContainer.
	shortBC := plusRec(EmfPlusRecordTypeBeginContainer, 0, bU32(0))
	eBad, err := playPlus(t, &recDevice{}, shortBC)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(eBad, "EmfPlusBeginContainer truncated") {
		t.Fatal("missing BeginContainer diagnostic")
	}
	if _, err := epPlayOpts(t, &recDevice{}, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored}, shortBC); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("strict BeginContainer err=%v", err)
	}

	// BeginContainerNoParams does not alter the world matrix.
	eN, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeBeginContainerNoParams, 0, bU32(5)))
	if err != nil {
		t.Fatal(err)
	}
	if !eN.plus.world.isIdent() || len(eN.plus.containers) != 1 || eN.plus.containers[0].index != 5 {
		t.Fatalf("NoParams state=%+v", eN.plus)
	}

	// EndContainer matching index restores the saved world.
	bc7 := bCat(rectFData(0, 0, 100, 100), rectFData(0, 0, 200, 200), bU32(7))
	eEnd, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeBeginContainer, 0, bc7),
		plusRec(EmfPlusRecordTypeTranslateWorldTransform, 0, bCat(bF32(10), bF32(0))),
		plusRec(EmfPlusRecordTypeEndContainer, 0, bU32(7)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if eEnd.plus.world.Dx != 0 || eEnd.plus.world.M11 != 2 {
		t.Fatalf("EndContainer world=%+v", eEnd.plus.world)
	}

	// EndContainer with an unknown index falls back to the innermost container.
	eFall, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeBeginContainer, 0, bc7),
		plusRec(EmfPlusRecordTypeTranslateWorldTransform, 0, bCat(bF32(10), bF32(0))),
		plusRec(EmfPlusRecordTypeEndContainer, 0, bU32(99)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if eFall.plus.world.Dx != 0 {
		t.Fatalf("fallback container world=%+v", eFall.plus.world)
	}

	// EndContainer with no open containers is a no-op.
	eNo, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeEndContainer, 0, bU32(1)))
	if err != nil {
		t.Fatal(err)
	}
	if len(eNo.plus.containers) != 0 {
		t.Fatal("unexpected containers")
	}

	// Object table and save stack survive EndContainer.
	eKeep, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeBeginContainer, 0, bc7),
		plusRec(EmfPlusRecordTypeSave, 0, nil),
		solidBrushRec(3, 0xFF010203),
		plusRec(EmfPlusRecordTypeEndContainer, 0, bU32(7)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if obj, ok := eKeep.plus.objects[3]; !ok || obj.brush == nil {
		t.Fatal("object table should survive EndContainer")
	}
	if eKeep.plus.objCount != 1 {
		t.Fatalf("objCount=%d", eKeep.plus.objCount)
	}
}

func TestPlusSaveRestoreStackBounded(t *testing.T) {
	// Repeated Save/restore pairs that reuse a producer-assigned level must
	// restore every time and keep the stack tiny.
	recs := [][]byte{plusRec(EmfPlusRecordTypeSave, 0, bU32(0))}
	for i := 0; i < 200; i++ {
		recs = append(recs,
			plusRec(EmfPlusRecordTypeSetPageTransform, plusUnitInch, bF32(float32(i+2))),
			plusRec(EmfPlusRecordTypeRestore, 0, bU32(0)),
			plusRec(EmfPlusRecordTypeSave, 0, bU32(0)),
		)
	}
	e, err := playPlus(t, &recDevice{}, recs...)
	if err != nil {
		t.Fatal(err)
	}
	if e.plus.pageUnit != plusUnitDisplay || e.plus.pageScale != 1 {
		t.Fatalf("page state=%d/%v", e.plus.pageUnit, e.plus.pageScale)
	}
	if len(e.plus.saves) != 1 {
		t.Fatalf("saves=%d", len(e.plus.saves))
	}

	// Nested saves restore the state matching the requested level and drop the
	// states saved above it.
	eN, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeSave, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeSetPageTransform, plusUnitInch, bF32(4)),
		plusRec(EmfPlusRecordTypeSave, 0, bU32(1)),
		plusRec(EmfPlusRecordTypeSetPageTransform, plusUnitInch, bF32(9)),
		plusRec(EmfPlusRecordTypeRestore, 0, bU32(0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if eN.plus.pageScale != 1 || len(eN.plus.saves) != 0 {
		t.Fatalf("restore level 0: scale=%v saves=%d", eN.plus.pageScale, len(eN.plus.saves))
	}
	eN1, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeSave, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeSetPageTransform, plusUnitInch, bF32(4)),
		plusRec(EmfPlusRecordTypeSave, 0, bU32(1)),
		plusRec(EmfPlusRecordTypeSetPageTransform, plusUnitInch, bF32(9)),
		plusRec(EmfPlusRecordTypeRestore, 0, bU32(1)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if eN1.plus.pageScale != 4 || len(eN1.plus.saves) != 1 {
		t.Fatalf("restore level 1: scale=%v saves=%d", eN1.plus.pageScale, len(eN1.plus.saves))
	}

	// An unbalanced stream stops at the depth limit instead of growing without
	// bound.
	eDeep := epDirect(&recDevice{})
	for i := 0; i < plusSaveDepthLimit+50; i++ {
		eDeep.plusSave(bU32(0))
	}
	if len(eDeep.plus.saves) != plusSaveDepthLimit {
		t.Fatalf("deep saves=%d", len(eDeep.plus.saves))
	}
}

func TestPlayPlusTransformRecords(t *testing.T) {
	dev := &recDevice{}
	recs := [][]byte{
		plusRec(EmfPlusRecordTypeSetWorldTransform, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeSetWorldTransform, 0, plusMatrixData(plusScale(2, 2))),
		plusRec(EmfPlusRecordTypeMultiplyWorldTransform, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeMultiplyWorldTransform, plusFlagPostMultiply, plusMatrixData(plusTranslate(3, 4))),
		plusRec(EmfPlusRecordTypeTranslateWorldTransform, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeTranslateWorldTransform, plusFlagPostMultiply, bCat(bF32(1), bF32(2))),
		plusRec(EmfPlusRecordTypeScaleWorldTransform, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeScaleWorldTransform, 0, bCat(bF32(2), bF32(3))),
		plusRec(EmfPlusRecordTypeRotateWorldTransform, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeRotateWorldTransform, plusFlagPostMultiply, bF32(90)),
	}
	e, err := playPlus(t, dev, recs...)
	if err != nil {
		t.Fatal(err)
	}
	if e.plus.world.isIdent() {
		t.Fatal("world transform should not be identity")
	}
	eReset, err := playPlus(t, &recDevice{}, append(recs, plusRec(EmfPlusRecordTypeResetWorldTransform, 0, nil))...)
	if err != nil {
		t.Fatal(err)
	}
	if !eReset.plus.world.isIdent() {
		t.Fatalf("ResetWorldTransform left %+v", eReset.plus.world)
	}

	// Short records are ignored.
	eShort, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeSetWorldTransform, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeMultiplyWorldTransform, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeTranslateWorldTransform, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeScaleWorldTransform, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeRotateWorldTransform, 0, bU32(0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if !eShort.plus.world.isIdent() {
		t.Fatalf("short transforms changed world: %+v", eShort.plus.world)
	}

	// SetPageTransform: short ignored, non-positive scale becomes 1.
	ePage, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeSetPageTransform, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeSetPageTransform, plusUnitPoint, bF32(0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if ePage.plus.pageUnit != plusUnitPoint || ePage.plus.pageScale != 1 {
		t.Fatalf("page=%d/%v", ePage.plus.pageUnit, ePage.plus.pageScale)
	}
	ePage2, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeSetPageTransform, plusUnitInch, bF32(2)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if ePage2.plus.pageUnit != plusUnitInch || ePage2.plus.pageScale != 2 {
		t.Fatalf("page2=%d/%v", ePage2.plus.pageUnit, ePage2.plus.pageScale)
	}
}

func TestPlayPlusClipRecords(t *testing.T) {
	// SetClipRect replace.
	e, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeSetClipRect, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeSetClipRect, 0, rectFData(10, 20, 30, 40)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if e.plus.clip.op != clipOpShape || len(e.plus.clip.polys) != 1 {
		t.Fatalf("clip=%+v", e.plus.clip)
	}
	if p := e.plus.clip.polys[0][0]; p.X != 10 || p.Y != 20 {
		t.Fatalf("clip first=%v", p)
	}

	// Intersect mode.
	eInt, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeSetClipRect, 0, rectFData(0, 0, 50, 50)),
		plusRec(EmfPlusRecordTypeSetClipRect, plusCombineIntersect<<8, rectFData(10, 10, 20, 20)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if eInt.plus.clip.op != clipOpIntersect {
		t.Fatalf("intersect clip op=%d", eInt.plus.clip.op)
	}

	// SetClipPath.
	pathObj := pathObjRec(2, [][2]float32{{0, 0}, {10, 0}, {10, 10}, {0, 10}})
	ePath, err := playPlus(t, &recDevice{},
		pathObj,
		plusRec(EmfPlusRecordTypeSetClipPath, 2, nil),
	)
	if err != nil {
		t.Fatal(err)
	}
	if ePath.plus.clip.op != clipOpShape || len(ePath.plus.clip.polys) != 1 {
		t.Fatalf("path clip=%+v", ePath.plus.clip)
	}
	ePathMiss, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetClipPath, 9, nil))
	if err != nil {
		t.Fatal(err)
	}
	if ePathMiss.plus.clip.op != clipOpInfinite {
		t.Fatalf("missing path clip op=%d", ePathMiss.plus.clip.op)
	}

	// SetClipRegion.
	regionObj := plusObjectRec(3, plusObjRegion, 0, plusRegionRectData(0, 0, 50, 50))
	eReg, err := playPlus(t, &recDevice{},
		regionObj,
		plusRec(EmfPlusRecordTypeSetClipRegion, 3, nil),
	)
	if err != nil {
		t.Fatal(err)
	}
	if eReg.plus.clip.op != clipOpShape {
		t.Fatalf("region clip op=%d", eReg.plus.clip.op)
	}
	eRegMiss, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetClipRegion, 9, nil))
	if err != nil {
		t.Fatal(err)
	}
	if eRegMiss.plus.clip.op != clipOpInfinite {
		t.Fatalf("missing region clip op=%d", eRegMiss.plus.clip.op)
	}

	// OffsetClip translates the current clip shape.
	eOff, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeSetClipRect, 0, rectFData(10, 20, 30, 40)),
		plusRec(EmfPlusRecordTypeOffsetClip, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeOffsetClip, 0, bCat(bF32(5), bF32(-5))),
	)
	if err != nil {
		t.Fatal(err)
	}
	if eOff.plus.clip.minX != 15 || eOff.plus.clip.minY != 15 || eOff.plus.clip.maxX != 45 || eOff.plus.clip.maxY != 55 {
		t.Fatalf("offset clip bounds=%v,%v,%v,%v", eOff.plus.clip.minX, eOff.plus.clip.minY, eOff.plus.clip.maxX, eOff.plus.clip.maxY)
	}

	// OffsetClip honours the world matrix linear part.
	eOffM, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeSetWorldTransform, 0, plusMatrixData(plusScale(2, 2))),
		plusRec(EmfPlusRecordTypeSetClipRect, 0, rectFData(0, 0, 10, 10)),
		plusRec(EmfPlusRecordTypeOffsetClip, 0, bCat(bF32(5), bF32(-5))),
	)
	if err != nil {
		t.Fatal(err)
	}
	if eOffM.plus.clip.minX != 10 || eOffM.plus.clip.maxX != 30 || eOffM.plus.clip.minY != -10 || eOffM.plus.clip.maxY != 10 {
		t.Fatalf("offset matrix clip=%v,%v,%v,%v", eOffM.plus.clip.minX, eOffM.plus.clip.minY, eOffM.plus.clip.maxX, eOffM.plus.clip.maxY)
	}

	// ResetClip restores the infinite clip.
	eReset, err := playPlus(t, &recDevice{},
		plusRec(EmfPlusRecordTypeSetClipRect, 0, rectFData(10, 20, 30, 40)),
		plusRec(EmfPlusRecordTypeResetClip, 0, nil),
	)
	if err != nil {
		t.Fatal(err)
	}
	if eReset.plus.clip.op != clipOpInfinite {
		t.Fatalf("reset clip op=%d", eReset.plus.clip.op)
	}
}

func TestPlayPlusObjectsAndLimits(t *testing.T) {
	dev := &recDevice{}
	e, err := playPlus(t, dev,
		solidBrushRec(1, 0xFF112233),
		plusObjectRec(1, plusObjBrush, 0, plusSolidBrushData(0xFF445566)),
		plusObjectRec(2, 5, 0, bU32(0)),
		plusRec(EmfPlusRecordTypeObject, 0x0100, nil),
	)
	if err != nil {
		t.Fatal(err)
	}
	obj, ok := e.plus.objects[1]
	if !ok || obj.brush == nil {
		t.Fatal("object 1 missing")
	}
	if e.plus.objCount != 1 {
		t.Fatalf("objCount=%d want 1", e.plus.objCount)
	}
	if !hasDiag(e, "unable to decode EMF+ object type 5") {
		t.Fatal("missing image decode diagnostic")
	}
	if !hasDiag(e, "object payload truncated") {
		t.Fatal("missing truncated object diagnostic")
	}

	// Continued object reassembly.
	payload := plusSolidBrushData(0xFF0A0B0C)
	first := plusObjectRec(4, plusObjBrush, 0x8000, bCat(bU32(uint32(len(payload))), payload[:4]))
	second := plusObjectRec(4, plusObjBrush, 0, payload[4:])
	eCont, err := playPlus(t, &recDevice{}, first, second)
	if err != nil {
		t.Fatal(err)
	}
	o, ok := eCont.plus.objects[4]
	if !ok || o.brush == nil || o.brush.solid != (color.RGBA{R: 0x0A, G: 0x0B, B: 0x0C, A: 0xFF}) {
		t.Fatalf("continued object=%+v", o.brush)
	}
	if eCont.plus.pending != nil {
		t.Fatal("pending should be cleared")
	}

	// Incomplete continued object stays pending and is not parsed.
	ePart, err := playPlus(t, &recDevice{}, first)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ePart.plus.objects[4]; ok || ePart.plus.pending == nil {
		t.Fatal("incomplete object should stay pending")
	}

	// Continued object missing TotalObjectSize.
	miss := plusObjectRec(4, plusObjBrush, 0x8000, nil)
	eMiss, err := playPlus(t, &recDevice{}, miss)
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(eMiss, "continued object missing TotalObjectSize") {
		t.Fatal("missing TotalObjectSize diagnostic")
	}
	if _, err := epPlayOpts(t, &recDevice{}, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored}, miss); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("strict missing total err=%v", err)
	}

	// TotalObjectSize limit, direct so scanRecords does not reject the stream.
	eTot := epDirect(&recDevice{})
	eTot.opts = ParseOptions{Limits: Limits{MaxRecordBytes: 10}}
	if err := eTot.plusObject(0x8000|uint16(plusObjBrush)<<8|4, bCat(bU32(1000), bU32(0))); err != nil {
		t.Fatal(err)
	}
	if !hasDiag(eTot, "continued object TotalObjectSize exceeds limit") {
		t.Fatal("missing TotalObjectSize limit diagnostic")
	}
	eTotS := epDirect(&recDevice{})
	eTotS.opts = ParseOptions{Strict: true, Limits: Limits{MaxRecordBytes: 10}}
	if err := eTotS.plusObject(0x8000|uint16(plusObjBrush)<<8|4, bCat(bU32(1000), bU32(0))); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("strict total limit err=%v", err)
	}

	// Object payload shorter than 4 bytes.
	eShort := epDirect(&recDevice{})
	if err := eShort.plusObject(uint16(plusObjBrush)<<8|4, nil); err != nil {
		t.Fatal(err)
	}
	if !hasDiag(eShort, "object payload truncated") {
		t.Fatal("missing short object diagnostic")
	}

	// MaxEMFPlusObjects non-strict diagnostic.
	eObjLim, err := epPlayOpts(t, &recDevice{},
		ParseOptions{UnsupportedPolicy: UnsupportedIgnored, Limits: Limits{MaxEMFPlusObjects: 1}},
		solidBrushRec(1, 0xFF0000FF), solidBrushRec(2, 0xFF00FF00))
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(eObjLim, "EMF+ object count exceeds MaxEMFPlusObjects") {
		t.Fatal("missing object limit diagnostic")
	}
	if _, err := epPlayOpts(t, &recDevice{},
		ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored, Limits: Limits{MaxEMFPlusObjects: 1}},
		solidBrushRec(1, 0xFF0000FF), solidBrushRec(2, 0xFF00FF00)); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("strict object limit err=%v", err)
	}
	// Replacing an existing object ID is allowed at the limit.
	eObjSame, err := epPlayOpts(t, &recDevice{},
		ParseOptions{UnsupportedPolicy: UnsupportedIgnored, Limits: Limits{MaxEMFPlusObjects: 1}},
		solidBrushRec(1, 0xFF0000FF), solidBrushRec(1, 0xFF00FF00))
	if err != nil {
		t.Fatal(err)
	}
	if hasDiag(eObjSame, "MaxEMFPlusObjects") {
		t.Fatal("replacing an existing object must not hit the limit")
	}
	// plusObjInvalid skips the object limit check.
	eObjInv, err := epPlayOpts(t, &recDevice{},
		ParseOptions{UnsupportedPolicy: UnsupportedIgnored, Limits: Limits{MaxEMFPlusObjects: 1}},
		solidBrushRec(1, 0xFF0000FF), plusObjectRec(2, plusObjInvalid, 0, plusSolidBrushData(1)))
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(eObjInv, "unable to decode EMF+ object type 0") {
		t.Fatal("missing invalid object type diagnostic")
	}
	if hasDiag(eObjInv, "MaxEMFPlusObjects") {
		t.Fatal("plusObjInvalid should skip the object limit")
	}
}

func TestPlayPlusTSGraphics(t *testing.T) {
	short := plusRec(EmfPlusRecordTypeSetTSGraphics, 0, bU32(0))
	eShort, err := playPlus(t, &recDevice{}, short)
	if err != nil {
		t.Fatal(err)
	}
	if !eShort.plus.tsActive {
		t.Fatal("tsActive should be set even for short data")
	}

	full12 := []byte{1, 2, 3, 4, 0xFF, 0xFF, 0x05, 0x00, 20, 0, 6, 7}
	e12, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSGraphics, 0, full12))
	if err != nil {
		t.Fatal(err)
	}
	if e12.plus.tsAntiAlias != 1 || e12.plus.tsTextHint != 2 || e12.plus.tsCompositing != 3 || e12.plus.tsCompQuality != 4 {
		t.Fatalf("ts fields=%+v", e12.plus)
	}
	if e12.plus.originX != -1 || e12.plus.originY != 5 {
		t.Fatalf("ts origin=%d,%d", e12.plus.originX, e12.plus.originY)
	}
	if e12.plus.tsTextContrast != 12 || e12.plus.tsFilter != 6 || e12.plus.tsPixelOffset != 7 {
		t.Fatalf("ts contrast=%d filter=%d pixel=%d", e12.plus.tsTextContrast, e12.plus.tsFilter, e12.plus.tsPixelOffset)
	}

	mat := plusMatrixData(plusScale(2, 2))
	data36 := bCat(full12, mat)
	e36, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSGraphics, 0, data36))
	if err != nil {
		t.Fatal(err)
	}
	if e36.plus.tsWorld.M11 != 2 || e36.plus.tsWorld.M22 != 2 {
		t.Fatalf("tsWorld36=%+v", e36.plus.tsWorld)
	}
	if m := e36.plus.matrix(); m.M11 != 2 || m.M22 != 2 {
		t.Fatalf("matrix with tsWorld=%+v", m)
	}

	data40 := bCat(full12, bU32(0), mat)
	e40, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSGraphics, 0, data40))
	if err != nil {
		t.Fatal(err)
	}
	if e40.plus.tsWorld.M11 != 2 || e40.plus.tsWorld.M22 != 2 {
		t.Fatalf("tsWorld40=%+v", e40.plus.tsWorld)
	}
	e40f, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSGraphics, 1, data40))
	if err != nil {
		t.Fatal(err)
	}
	if !e40f.plus.tsActive {
		t.Fatal("40-byte flags=1 should stay active")
	}
}

func TestPlayPlusTSClip(t *testing.T) {
	// numRects == 0 -> empty terminal-server clip, graphics clip unchanged.
	e0, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSClip, 0, nil))
	if err != nil {
		t.Fatal(err)
	}
	if e0.plus.tsClip == nil || e0.plus.tsClip.op != clipOpEmpty || !e0.plus.tsHasClip {
		t.Fatalf("tsClip zero=%+v", e0.plus.tsClip)
	}
	if e0.plus.clip.op != clipOpInfinite {
		t.Fatal("numRects=0 must not replace the graphics clip")
	}

	// Uncompressed absolute int32 layout (16 bytes per rect).
	absData := bCat(bI32(10), bI32(20), bI32(60), bI32(40))
	eAbs, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSClip, 1, absData))
	if err != nil {
		t.Fatal(err)
	}
	if !eAbs.plus.tsHasClip || eAbs.plus.tsClip.op != clipOpShape {
		t.Fatalf("abs tsClip=%+v", eAbs.plus.tsClip)
	}
	if eAbs.plus.tsClip.minX != 10 || eAbs.plus.tsClip.minY != 20 || eAbs.plus.tsClip.maxX != 60 || eAbs.plus.tsClip.maxY != 40 {
		t.Fatalf("abs bounds=%v,%v,%v,%v", eAbs.plus.tsClip.minX, eAbs.plus.tsClip.minY, eAbs.plus.tsClip.maxX, eAbs.plus.tsClip.maxY)
	}
	if eAbs.plus.clip != eAbs.plus.tsClip {
		t.Fatal("successful SetTSClip should assign the graphics clip")
	}

	// Uncompressed 8-byte int16 rectangles.
	stdData := bCat(rectData(0, 0, 10, 10), rectData(5, 5, 20, 25))
	eStd, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSClip, 2, stdData))
	if err != nil {
		t.Fatal(err)
	}
	if len(eStd.plus.tsClip.polys) != 2 {
		t.Fatalf("std polys=%d", len(eStd.plus.tsClip.polys))
	}

	// Too little data for the declared rect count.
	eBad, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSClip, 2, rectData(0, 0, 10, 10)))
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(eBad, "EmfPlusSetTSClip payload does not match NumRects") {
		t.Fatal("missing TSClip payload diagnostic")
	}
	if eBad.plus.tsHasClip {
		t.Fatal("failed TSClip must not set tsHasClip")
	}

	// Compressed delta: 1-byte and 2-byte values, positive and negative.
	delta := []byte{0x81, 0x00, 0x05, 0xFF, 0x8A, 0, 0, 0}
	eDelta, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSClip, 0x8001, delta))
	if err != nil {
		t.Fatal(err)
	}
	if !eDelta.plus.tsHasClip || eDelta.plus.tsClip.op != clipOpShape {
		t.Fatalf("delta tsClip=%+v", eDelta.plus.tsClip)
	}
	if eDelta.plus.tsClip.minX != -1 || eDelta.plus.tsClip.minY != 5 || eDelta.plus.tsClip.maxX != 1 || eDelta.plus.tsClip.maxY != 15 {
		t.Fatalf("delta bounds=%v,%v,%v,%v", eDelta.plus.tsClip.minX, eDelta.plus.tsClip.minY, eDelta.plus.tsClip.maxX, eDelta.plus.tsClip.maxY)
	}
	deltaNeg := []byte{0x40, 0x01, 0x81, 0x82, 0x83, 0, 0, 0}
	eDeltaNeg, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSClip, 0x8001, deltaNeg))
	if err != nil {
		t.Fatal(err)
	}
	if eDeltaNeg.plus.tsClip.minX != -16383 || eDeltaNeg.plus.tsClip.minY != 1 || eDeltaNeg.plus.tsClip.maxX != 2 || eDeltaNeg.plus.tsClip.maxY != 4 {
		t.Fatalf("deltaNeg bounds=%v,%v,%v,%v", eDeltaNeg.plus.tsClip.minX, eDeltaNeg.plus.tsClip.minY, eDeltaNeg.plus.tsClip.maxX, eDeltaNeg.plus.tsClip.maxY)
	}

	// Compressed fallback to int8 rectangles.
	fallback := []byte{0, 0, 0, 5}
	eFb, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSClip, 0x8001, fallback))
	if err != nil {
		t.Fatal(err)
	}
	if !eFb.plus.tsHasClip || eFb.plus.tsClip.minX != 0 || eFb.plus.tsClip.maxY != 5 {
		t.Fatalf("fallback tsClip=%+v", eFb.plus.tsClip)
	}

	// Compressed payload too short for both delta and int8 layouts.
	eShort, err := playPlus(t, &recDevice{}, plusRec(EmfPlusRecordTypeSetTSClip, 0x8002, []byte{0, 0, 0, 0}))
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiag(eShort, "EmfPlusSetTSClip payload does not match NumRects") {
		t.Fatal("missing compressed TSClip diagnostic")
	}
}

func TestParseTSClipRectHelpers(t *testing.T) {
	if r, ok := parseTSClipRects(nil, 0, false); !ok || r != nil {
		t.Fatal("numRects 0 should succeed with nil")
	}
	if r, ok := parseTSClipRects(nil, -1, true); !ok || r != nil {
		t.Fatal("negative numRects should succeed with nil")
	}
	if _, ok := parseTSClipRects(make([]byte, 8), 2, false); ok {
		t.Fatal("short uncompressed data should fail")
	}
	if _, ok := parseTSClipRects(make([]byte, 2), 1, true); ok {
		t.Fatal("short compressed data should fail")
	}
	if _, ok := parseTSClipRectsAbsolute(nil, 0); ok {
		t.Fatal("absolute numRects 0 should fail")
	}
	if _, ok := parseTSClipRectsAbsolute(make([]byte, 4), 1); ok {
		t.Fatal("short absolute data should fail")
	}
	absData := bCat(bI32(0), bI32(0), bI32(4), bI32(4))
	if r, ok := parseTSClipRectsAbsolute(absData, 1); !ok || len(r) != 1 || r[0].W != 4 || r[0].H != 4 {
		t.Fatalf("absolute rects=%v %v", r, ok)
	}
	if _, ok := parseTSClipRectsDelta([]byte{0x85}, 1); ok {
		t.Fatal("delta single value should fail")
	}
	if _, ok := parseTSClipRectsDelta([]byte{0x00}, 1); ok {
		t.Fatal("delta truncated 2-byte value should fail")
	}
}
