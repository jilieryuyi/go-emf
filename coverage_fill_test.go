package emf

import (
	"errors"
	"image"
	"math"
	"testing"
)

func TestCoverageFillTextLayout(t *testing.T) {
	// ETO_RTLREADING mirrors per-rune offsets within the total advance.
	tl := textGlyphOffsets([]rune("AB"), nil, ETO_RTLREADING, 1, 1, 6)
	if tl.endX != 12 || tl.xs[0] != 6 || tl.xs[1] != 0 {
		t.Fatalf("rtl layout endX=%v xs=%v", tl.endX, tl.xs)
	}

	dc := newDeviceContext()
	dx, dy := textLogicalToDeviceDelta(dc, 2, 3)
	if dx != 2 || dy != 3 {
		t.Fatalf("identity delta = %v,%v", dx, dy)
	}
	dc.windowExt = SizeL{CX: 2, CY: 4}
	dx, dy = textLogicalToDeviceDelta(dc, 2, 3)
	if dx != 1 || dy != 0.75 {
		t.Fatalf("scaled delta = %v,%v", dx, dy)
	}
}

func TestCoverageFillRasterText(t *testing.T) {
	// ETO_CLIPPED: the text rect is intersected with the DC clip while drawing.
	dev, e := newRasterHarness(80, 40)
	e.dc.font = &fontObj{height: 12}
	e.dc.textColor = ColorRef{Red: 255}
	e.dc.textOpts = ETO_CLIPPED
	e.dc.textRectValid = true
	e.dc.textRect = RectL{0, 0, 20, 40}
	e.dc.textAlign = TA_TOP
	dev.drawText(10, 5, "HH", &e.dc)
	if !rasterHasNonWhite(dev.img, image.Rect(0, 0, 20, 40)) {
		t.Fatal("clipped text drew nothing inside rect")
	}
	if rasterHasNonWhite(dev.img, image.Rect(25, 0, 80, 40)) {
		t.Fatal("clipped text drew outside rect")
	}
	if e.dc.clip != nil || dev.clipSrc != nil {
		t.Fatalf("clip not restored: clip=%v src=%v", e.dc.clip, dev.clipSrc)
	}

	// drawStringSpaced with explicit spacing.
	dev2, e2 := newRasterHarness(80, 40)
	e2.dc.textColor = ColorRef{Red: 255}
	e2.dc.textDx = []int32{3, 5}
	dev2.drawText(10, 20, "AB", &e2.dc)
	if !rasterHasNonWhite(dev2.img, image.Rect(0, 0, 80, 40)) {
		t.Fatal("spaced text drew nothing")
	}

	// Zero logical→device delta clamps scale to 1 so glyphs still render.
	dev3, e3 := newRasterHarness(40, 30)
	e3.dc.textColor = ColorRef{Red: 255}
	e3.dc.textDx = []int32{3, 5}
	e3.dc.hasWorld = true
	e3.dc.world = XForm{}
	dev3.drawText(10, 20, "AB", &e3.dc)
	if !rasterHasNonWhite(dev3.img, image.Rect(0, 0, 40, 30)) {
		t.Fatal("zero-delta spaced text drew nothing")
	}
}

func TestCoverageFillBackendText(t *testing.T) {
	b, p := newBackendProbe()
	dc := &b.emf.dc
	dc.textAlign = TA_CENTER
	b.drawText(10, 20, "hi", dc)
	if len(p.texts) != 1 || p.texts[0] != "hi" {
		t.Fatalf("center texts=%v", p.texts)
	}
	if math.Abs(p.textArgs[0][0]-2.8) > 1e-9 || math.Abs(p.textArgs[0][1]-30) > 1e-9 || p.textArgs[0][2] != 12 {
		t.Fatalf("center args=%v", p.textArgs[0])
	}
	dc.textAlign = TA_RIGHT
	b.drawText(10, 20, "hi", dc)
	if math.Abs(p.textArgs[1][0]-(-4.4)) > 1e-9 {
		t.Fatalf("right args=%v", p.textArgs[1])
	}

	// ETO_CLIPPED pushes a clip rect around the text draw.
	bc, pc := newBackendProbe()
	dcc := &bc.emf.dc
	dcc.textOpts = ETO_CLIPPED
	dcc.textRectValid = true
	dcc.textRect = RectL{Left: 1, Top: 2, Right: 11, Bottom: 12}
	bc.drawText(10, 20, "hi", dcc)
	if pc.pushes != 1 || pc.pops != 1 || len(pc.rects) != 1 || pc.rects[0] != [4]float64{1, 2, 10, 10} ||
		len(pc.clips) != 1 || pc.clips[0] != false || len(pc.pathOps) != 1 || pc.pathOps[0] != "end" {
		t.Fatalf("clip ops pushes=%d pops=%d rects=%v clips=%v ops=%v",
			pc.pushes, pc.pops, pc.rects, pc.clips, pc.pathOps)
	}

	// Per-rune drawing with explicit spacing.
	bs, ps := newBackendProbe()
	dcs := &bs.emf.dc
	dcs.textDx = []int32{2, 3}
	bs.drawText(10, 20, "AB", dcs)
	if len(ps.texts) != 2 || ps.texts[0] != "A" || ps.texts[1] != "B" {
		t.Fatalf("spaced texts=%v", ps.texts)
	}
	if math.Abs(ps.textArgs[0][0]-10) > 1e-9 || math.Abs(ps.textArgs[0][1]-30) > 1e-9 ||
		math.Abs(ps.textArgs[1][0]-12) > 1e-9 || math.Abs(ps.textArgs[1][1]-30) > 1e-9 {
		t.Fatalf("spaced args=%v", ps.textArgs)
	}

	// Zero logical→device delta clamps the per-rune scale to 1.
	bz, pz := newBackendProbe()
	bz.emf.dc.hasWorld = true
	bz.emf.dc.world = XForm{}
	dcz := &bz.emf.dc
	dcz.textDx = []int32{2, 3}
	bz.drawText(10, 20, "AB", dcz)
	if len(pz.texts) != 2 || pz.texts[0] != "A" || pz.texts[1] != "B" {
		t.Fatalf("zero-delta texts=%v", pz.texts)
	}
	if math.Abs(pz.textArgs[0][0]-10) > 1e-9 || math.Abs(pz.textArgs[1][0]-12) > 1e-9 {
		t.Fatalf("zero-delta args=%v", pz.textArgs)
	}
}

func TestCoverageFillPathBuffer(t *testing.T) {
	p := &pathBuffer{limit: 1}
	p.moveTo(PointL{1, 1})
	p.moveTo(PointL{2, 2})
	p.lineTo(PointL{3, 3})
	p.curveTo(PointL{4, 4}, PointL{5, 5}, PointL{6, 6})
	if len(p.pts) != 1 || p.pts[0].P != (PointL{1, 1}) || !p.pts[0].Move {
		t.Fatalf("limited path = %v", p.pts)
	}
}

func TestCoverageFillRecordsPlay(t *testing.T) {
	// ExtSelectClipRgn: RegionData rectangle count capped atomically by
	// MaxRegionRects. The prior clip survives a rejected record.
	region := testRegionData([]RectL{{0, 0, 10, 10}, {20, 0, 30, 10}, {0, 20, 10, 30}})
	previous, _ := canonicalRegion([]RectL{{100, 100, 120, 120}}, 10)
	e := playHarness(ParseOptions{Strict: true, Limits: Limits{MaxRegionRects: 2}})
	e.dc.clip = previous
	overRec := testExtSelect(region, RgnCopy, uint32(len(region)))
	if err := e.playRecord(EMR_EXTSELECTCLIPRGN, overRec); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("over-budget EXTSELECTCLIPRGN error = %v, want ErrResourceLimit", err)
	}
	if e.dc.clip != previous {
		t.Fatalf("over-budget EXTSELECTCLIPRGN changed prior clip: %v", e.dc.clip)
	}
	compat := playHarness(ParseOptions{Strict: false, Limits: Limits{MaxRegionRects: 2}})
	compat.dc.clip = previous
	if err := compat.playRecord(EMR_EXTSELECTCLIPRGN, overRec); err != nil || compat.dc.clip != previous || len(compat.Diagnostics()) != 1 {
		t.Fatalf("compat over-budget: err=%v clip=%v diags=%v", err, compat.dc.clip, compat.Diagnostics())
	}

	// ExtSelectClipRgn: truncated RegionData requires exactly count*16 bytes;
	// the trailing four-byte rectangle prefix is a truncation, not partial data.
	e2 := playHarness(ParseOptions{Strict: true})
	short := testExtSelect(append(append([]byte(nil), region[:32]...), region[32:36]...), RgnCopy, uint32(len(region)))
	if err := e2.playRecord(EMR_EXTSELECTCLIPRGN, short); !errors.Is(err, ErrTruncated) {
		t.Fatalf("truncated RegionData err=%v, want ErrTruncated", err)
	}
	if e2.dc.clip != nil {
		t.Fatalf("truncated clip committed: %v", e2.dc.clip)
	}

	// FlattenPath stops at MaxPathPoints on the outer loop.
	e3 := playHarness(ParseOptions{Strict: true, Limits: Limits{MaxPathPoints: 2}})
	e3.dc.path.moveTo(PointL{0, 0})
	e3.dc.path.lineTo(PointL{1, 1})
	e3.dc.path.lineTo(PointL{2, 2})
	e3.playFlattenPath()
	if len(e3.dc.path.pts) != 2 {
		t.Fatalf("flatten outer cap = %d", len(e3.dc.path.pts))
	}

	// FlattenPath stops at MaxPathPoints while expanding a curve.
	e4 := playHarness(ParseOptions{Strict: true, Limits: Limits{MaxPathPoints: 3}})
	e4.dc.path.moveTo(PointL{0, 0})
	e4.dc.path.curveTo(PointL{10, 10}, PointL{20, 10}, PointL{30, 0})
	e4.dc.path.lineTo(PointL{40, 0})
	e4.playFlattenPath()
	if len(e4.dc.path.pts) != 3 {
		t.Fatalf("flatten curve cap = %d", len(e4.dc.path.pts))
	}

	// WidenPath stops at MaxPathPoints/5 segments.
	e5 := playHarness(ParseOptions{Strict: true, Limits: Limits{MaxPathPoints: 5}})
	e5.dc.path.moveTo(PointL{0, 0})
	e5.dc.path.lineTo(PointL{10, 0})
	e5.dc.path.lineTo(PointL{10, 10})
	e5.dc.pen = &penObj{width: 4, style: PS_SOLID}
	e5.playWidenPath()
	if len(e5.dc.path.pts) != 5 {
		t.Fatalf("widen cap = %d", len(e5.dc.path.pts))
	}

	// PolyPolyL / PolyPoly16 reject point counts beyond MaxPoints.
	e6 := playHarness(ParseOptions{Strict: true, Limits: Limits{MaxPoints: 2}})
	if err := e6.playPolyPolyL(rawRec(EMR_POLYPOLYGON, bCat(make([]byte, 16), bU32(3), bU32(0))), true); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("PolyPolyL MaxPoints error = %v", err)
	}
	if err := e6.playPolyPoly16(rawRec(EMR_POLYPOLYGON16, bCat(make([]byte, 16), bU32(0), bU32(3))), true); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("PolyPoly16 MaxPoints error = %v", err)
	}
	if fills := e6.dev.(*recDevice).fills; len(fills) != 0 {
		t.Fatalf("limited polypoly filled: %v", fills)
	}

	// BitmapRecord: a decodable DIB in a too-short record is ignored.
	coreHdr := bCat(bU32(12), bU16(1), bU16(1), bU16(1), bU16(24))
	bmp := bCat(bmHeader(26, 30), coreHdr, []byte{1, 2, 3, 0})
	rec := bCat(make([]byte, 8), bmp)
	dev := &recDevice{}
	eb := epDirect(dev)
	eb.playBitmapRecord(EMR_ALPHABLEND, rec)
	if len(dev.dibs) != 0 {
		t.Fatalf("short bitmap record drew: %v", dev.dibs)
	}

	// drawTextRecord: empty text skips drawing and leaves the current point.
	e7, td := newTextHarness()
	e7.dc.current = PointL{5, 6}
	e7.drawTextRecord("", PointL{1, 2}, 0, RectL{}, nil, 0, 1, 1)
	if len(td.texts) != 0 || e7.dc.current != (PointL{5, 6}) {
		t.Fatalf("empty text drew=%v current=%v", td.texts, e7.dc.current)
	}

	// decodeEMFStringLimits clamps the character count to MaxStringLen.
	e8, td8 := newTextHarness()
	e8.opts.Limits = Limits{MaxStringLen: 2}
	rec8 := extTextOutRec(EMR_EXTTEXTOUTA, []byte("ABC"), PointL{1, 2}, 3, 0, RectL{}, 0, 1, 1)
	e8.playExtTextOut(rec8, false)
	if len(td8.texts) != 1 || td8.texts[0] != "AB" {
		t.Fatalf("clamped text = %v", td8.texts)
	}
}

func TestCoverageFillPlusObjects(t *testing.T) {
	b := bU32(plusRegionEmpty)
	remaining := 1
	n, no, ok := parsePlusRegionNode(b, 0, &remaining)
	if !ok || no != 4 || remaining != 0 || n == nil || n.Type != plusRegionEmpty {
		t.Fatalf("region node ok=%v off=%d remaining=%d node=%+v", ok, no, remaining, n)
	}

	// Bitmap whose declared area exceeds MaxImagePixels.
	data := plusBitmapObjectData(2, 2, 8, plusPixel32bppARGB, 0, make([]byte, 16))
	if _, _, ok := parsePlusImageLimits(data, 0, len(data), Limits{MaxImagePixels: 1}); ok {
		t.Fatal("bitmap area over limit accepted")
	}

	// Compressed bitmap whose PNG dimensions exceed MaxImagePixels.
	pngBytes := encodePNG(t)
	data = plusBitmapObjectData(1, 1, 0, plusPixel32bppARGB, plusBitmapDataCompressed, pngBytes)
	if _, _, ok := parsePlusImageLimits(data, 0, len(data), Limits{MaxImagePixels: 1}); ok {
		t.Fatal("compressed bitmap over pixel limit accepted")
	}
	data = plusBitmapObjectData(0, 0, 0, plusPixelUndefined, plusBitmapDataCompressed, pngBytes)
	if _, _, ok := parsePlusImageLimits(data, 0, len(data), Limits{MaxImageBytes: 4}); ok {
		t.Fatal("compressed bitmap over byte limit accepted")
	}

	// Compressed bitmap with valid header but truncated image data.
	trunc := encodePNG(t)[:33]
	data = plusBitmapObjectData(2, 2, 0, plusPixel32bppARGB, plusBitmapDataCompressed, trunc)
	if _, _, ok := parsePlusImageLimits(data, 0, len(data), DefaultLimits()); ok {
		t.Fatal("truncated compressed bitmap accepted")
	}

	// Metafile whose declared size exceeds MaxImageBytes.
	data = bCat(bU32(0), bU32(2), bU32(1), bU32(8), make([]byte, 8))
	if _, _, ok := parsePlusImageLimits(data, 0, len(data), Limits{MaxImageBytes: 4}); ok {
		t.Fatal("oversized metafile accepted")
	}

	if _, _, ok := decodePlusBitmapLimits(make([]byte, 16), 0, 16, 0, 1, 0, plusPixel32bppARGB, nil, DefaultLimits()); ok {
		t.Fatal("zero-width bitmap accepted")
	}
	if _, _, ok := decodePlusBitmapLimits(make([]byte, 16), 0, 16, 2, 2, 0, plusPixel32bppARGB, nil, Limits{MaxImagePixels: 1}); ok {
		t.Fatal("bitmap over pixel limit decoded")
	}
	if _, _, ok := decodePlusBitmapLimits(make([]byte, 16), 0, 16, 100, 1, 0, plusPixel32bppARGB, nil, Limits{MaxImageBytes: 4}); ok {
		t.Fatal("bitmap with huge derived stride decoded")
	}
}

func TestCoverageFillPlusPlay(t *testing.T) {
	// playEMFPlus: stream buffer exceeding MaxRecordBytes.
	payload := bCat(bU32(emfPlusCommentID), make([]byte, 8))
	el := epDirect(&recDevice{})
	el.opts = ParseOptions{Limits: Limits{MaxRecordBytes: 4}}
	if err := el.playEMFPlus(payload); err != nil {
		t.Fatalf("non-strict limit err = %v", err)
	}
	if !hasDiag(el, "EMF+ stream buffer exceeds MaxRecordBytes") {
		t.Fatal("missing stream buffer limit diagnostic")
	}
	es := epDirect(&recDevice{})
	es.opts = ParseOptions{Strict: true, Limits: Limits{MaxRecordBytes: 4}}
	if err := es.playEMFPlus(payload); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("strict limit err = %v", err)
	}

	// plusObject: first fragment truncated to TotalObjectSize.
	blob := plusSolidBrushData(0xFF102030)
	eo := epDirect(&recDevice{})
	data := bCat(bU32(12), blob, make([]byte, 8))
	if err := eo.plusObject(0x8000|uint16(plusObjBrush)<<8|4, data); err != nil {
		t.Fatalf("truncated fragment err = %v", err)
	}
	if eo.plus.pending != nil {
		t.Fatal("pending not cleared after complete fragment")
	}
	if obj, ok := eo.plus.objects[4]; !ok || obj.brush == nil || obj.brush.solid.A != 0xFF || obj.brush.solid.R != 0x10 {
		t.Fatalf("brush object = %+v ok=%v", obj, ok)
	}

	// plusObject: continuation fragment truncated to the remaining bytes.
	ec := epDirect(&recDevice{})
	if err := ec.plusObject(0x8000|uint16(plusObjBrush)<<8|4, bCat(bU32(12), blob[:4])); err != nil {
		t.Fatalf("first fragment err = %v", err)
	}
	if ec.plus.pending == nil {
		t.Fatal("pending fragment missing")
	}
	if err := ec.plusObject(uint16(plusObjBrush)<<8|4, bCat(blob[4:], make([]byte, 8))); err != nil {
		t.Fatalf("continuation err = %v", err)
	}
	if ec.plus.pending != nil {
		t.Fatal("pending not cleared after continuation")
	}
	if obj, ok := ec.plus.objects[4]; !ok || obj.brush == nil {
		t.Fatalf("continued brush object = %+v ok=%v", obj, ok)
	}

	// plusStrokeFillPath: short data is ignored.
	ep := epDirect(&recDevice{})
	if err := ep.plusStrokeFillPath(0, nil); err != nil {
		t.Fatalf("nil stroke fill err = %v", err)
	}
	if err := ep.plusStrokeFillPath(0, []byte{1, 2, 3}); err != nil {
		t.Fatalf("short stroke fill err = %v", err)
	}

	// plusDrawCurve: spline output exceeding MaxPathPoints.
	dcv := &recDevice{}
	ecu := epDirect(dcv)
	ecu.opts = ParseOptions{Limits: Limits{MaxPathPoints: 8}}
	dataCurve := bCat(bF32(0.5), bU32(0), bU32(1), bU32(2),
		pointBytes([2]float32{0, 0}, [2]float32{10, 0}))
	if err := ecu.plusDrawCurve(0, dataCurve); err != nil {
		t.Fatalf("curve limit err = %v", err)
	}
	if len(dcv.plusStrokes) != 0 {
		t.Fatalf("curve over path limit stroked: %v", dcv.plusStrokes)
	}

	// plusDrawString: length beyond MaxStringLen.
	dsv := &recDevice{}
	eds := epDirect(dsv)
	eds.opts = ParseOptions{Limits: Limits{MaxStringLen: 2}}
	dataStr := bCat(bU32(0), bU32(0), bU32(3), make([]byte, 16))
	if err := eds.plusDrawString(0, dataStr); err != nil {
		t.Fatalf("string limit err = %v", err)
	}
	if len(dsv.plusTexts) != 0 {
		t.Fatalf("string over limit drew: %v", dsv.plusTexts)
	}
}
