package emf

import (
	"image"
	"image/color"
	"testing"
)

// epdRec encodes an EMF+ record with 4-byte aligned data (plusRec does not fix
// up the Size field for unaligned data).
func epdRec(typ, flags uint16, data []byte) []byte {
	return plusRec(typ, flags, bPad4(append([]byte(nil), data...)))
}

func epdNear(a, b float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < 1e-6
}

func epdPtNear(p plusPt, x, y float64) bool {
	return epdNear(p.X, x) && epdNear(p.Y, y)
}

func epdRectNear(r plusRectF, x, y, w, h float64) bool {
	return epdNear(r.X, x) && epdNear(r.Y, y) && epdNear(r.W, w) && epdNear(r.H, h)
}

func epdPlay(t *testing.T, recs ...[]byte) *recDevice {
	t.Helper()
	dev, _ := epdPlayDiag(t, recs...)
	return dev
}

func epdPlayDiag(t *testing.T, recs ...[]byte) (*recDevice, *EMF) {
	t.Helper()
	dev := &recDevice{}
	e, err := playPlus(t, dev, recs...)
	if err != nil {
		t.Fatalf("play: %v", err)
	}
	return dev, e
}

func epdPlayOn(t *testing.T, dev Device, recs ...[]byte) {
	t.Helper()
	if _, err := playPlus(t, dev, recs...); err != nil {
		t.Fatalf("play: %v", err)
	}
}

func epdBitmapImageRec(id int) []byte {
	return plusObjectRec(id, plusObjImage, 0, plusBitmapObjectData(2, 2, 8, plusPixel32bppARGB, 0, make([]byte, 16)))
}

func epdMetaImageRec(id int) []byte {
	return plusObjectRec(id, plusObjImage, 0, bCat(bU32(0), bU32(2), bU32(1), bU32(0)))
}

func epdPathObjects() [][]byte {
	return [][]byte{
		solidBrushRec(1, 0xFF112233),
		plusObjectRec(2, plusObjPen, 0, bPad4(plusPenData(0, plusUnitPixel, 3, 0xFF0000FF))),
		pathObjRec(3, [][2]float32{{0, 0}, {10, 0}, {10, 10}, {0, 10}}),
		epdBitmapImageRec(4),
		plusObjectRec(5, plusObjRegion, 0, bPad4(plusRegionRectData(0, 0, 10, 20))),
	}
}

func epdPlayObjs(t *testing.T, recs ...[]byte) *recDevice {
	t.Helper()
	all := epdPathObjects()
	all = append(all, recs...)
	return epdPlay(t, all...)
}

func epdDriverData(argb, matrixPresent uint32, text string, pos [][2]float32, m *plusMatrix) []byte {
	b := bCat(bU32(argb), bU32(0), bU32(matrixPresent), bU32(uint32(len([]rune(text)))))
	for _, r := range text {
		b = append(b, bU16(uint16(r))...)
	}
	for _, p := range pos {
		b = append(b, bF32(p[0])...)
		b = append(b, bF32(p[1])...)
	}
	if m != nil {
		b = append(b, plusMatrixData(*m)...)
	}
	return b
}

func TestPlayPlusDrawPixelScale(t *testing.T) {
	dev := &epScaleDevice{recDevice: &recDevice{}, scale: 2}
	epdPlayOn(t, dev,
		epdRec(EmfPlusRecordTypeSetClipRect, 0, rectFData(0, 0, 10, 10)),
		epdRec(EmfPlusRecordTypeFillRects, plusFlagS, bCat(bU32(0xFF112233), bU32(1), rectFData(10, 20, 30, 40))),
	)
	if len(dev.plusFills) != 1 || len(dev.plusFills[0]) != 1 || len(dev.plusFills[0][0]) != 4 {
		t.Fatalf("unexpected fills: %#v", dev.plusFills)
	}
	if !epdPtNear(dev.plusFills[0][0][0], 20, 40) {
		t.Fatalf("first point = %#v, want (20,40)", dev.plusFills[0][0][0])
	}
	if dev.plusFillEvenOdd[0] {
		t.Fatal("evenOdd = true, want false")
	}
	if dev.lastBrush == nil || dev.lastBrush.kind != plusBrushSolid ||
		dev.lastBrush.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("brush = %#v", dev.lastBrush)
	}
	if dev.lastClip == nil {
		t.Fatal("clip is nil")
	}
	_, _, x1, y1, ok := dev.lastClip.bounds()
	if !ok || !epdNear(x1, 20) || !epdNear(y1, 20) {
		t.Fatalf("clip bounds max = (%v,%v), want (20,20)", x1, y1)
	}

	devLines := &epScaleDevice{recDevice: &recDevice{}, scale: 2}
	epdPlayOn(t, devLines, epdRec(EmfPlusRecordTypeDrawLines, 0,
		bCat(bU32(2), pointBytes([2]float32{1, 2}, [2]float32{3, 4}))))
	if len(devLines.plusStrokes) != 1 || len(devLines.plusStrokes[0]) != 1 {
		t.Fatalf("unexpected strokes: %#v", devLines.plusStrokes)
	}
	seg := devLines.plusStrokes[0][0]
	if !epdPtNear(seg.start, 2, 4) || !epdPtNear(seg.end, 6, 8) {
		t.Fatalf("segment = %#v, want (2,4)->(6,8)", seg)
	}

	devImg := &epScaleDevice{recDevice: &recDevice{}, scale: 2}
	epdPlayOn(t, devImg, epdBitmapImageRec(1),
		epdRec(EmfPlusRecordTypeDrawImage, 1,
			bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), rectFData(5, 6, 7, 8))))
	if len(devImg.plusImageDst) != 1 {
		t.Fatalf("unexpected images: %#v", devImg.plusImageDst)
	}
	dst := devImg.plusImageDst[0]
	if !epdPtNear(dst[0], 10, 12) || !epdPtNear(dst[1], 24, 12) || !epdPtNear(dst[2], 24, 28) || !epdPtNear(dst[3], 10, 28) {
		t.Fatalf("dst = %#v", dst)
	}

	devStr := &epScaleDevice{recDevice: &recDevice{}, scale: 2}
	epdPlayOn(t, devStr, epdRec(EmfPlusRecordTypeDrawString, plusFlagS,
		bCat(bU32(0xFF112233), bU32(0), bU32(2), rectFData(1, 2, 3, 4), bU16('A'), bU16('B'))))
	if len(devStr.plusTexts) != 1 || devStr.plusTexts[0] != "AB" {
		t.Fatalf("texts = %#v", devStr.plusTexts)
	}
	if !epdRectNear(devStr.lastLayout, 2, 4, 6, 8) {
		t.Fatalf("layout = %#v, want (2,4,6,8)", devStr.lastLayout)
	}

	devDrv := &epScaleDevice{recDevice: &recDevice{}, scale: 2}
	epdPlayOn(t, devDrv, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		epdDriverData(0xFF112233, 0, "AB", [][2]float32{{10, 20}, {30, 40}}, nil)))
	if len(devDrv.plusTexts) != 1 || devDrv.plusTexts[0] != "AB" {
		t.Fatalf("texts = %#v", devDrv.plusTexts)
	}
	if !epdRectNear(devDrv.lastLayout, 20, 40, 2e9, 36) {
		t.Fatalf("layout = %#v, want (20,40,2e9,36)", devDrv.lastLayout)
	}
}

func TestPlayPlusDrawFillRects(t *testing.T) {
	dev := epdPlay(t, epdRec(EmfPlusRecordTypeFillRects, plusFlagS,
		bCat(bU32(0xFF112233), bU32(1), rectFData(2, 3, 4, 5))))
	if len(dev.plusFills) != 1 || len(dev.plusFills[0]) != 1 || len(dev.plusFills[0][0]) != 4 {
		t.Fatalf("unexpected fills: %#v", dev.plusFills)
	}
	if !epdPtNear(dev.plusFills[0][0][0], 2, 3) || !epdPtNear(dev.plusFills[0][0][2], 6, 8) {
		t.Fatalf("rect poly = %#v", dev.plusFills[0][0])
	}

	dev2 := epdPlay(t, epdRec(EmfPlusRecordTypeFillRects, plusFlagS|plusFlagC,
		bCat(bU32(0xFF112233), bU32(1), rectData(1, 2, 3, 4))))
	if len(dev2.plusFills) != 1 || len(dev2.plusFills[0][0]) != 4 {
		t.Fatalf("unexpected fills: %#v", dev2.plusFills)
	}
	if !epdPtNear(dev2.plusFills[0][0][0], 1, 2) || !epdPtNear(dev2.plusFills[0][0][2], 4, 6) {
		t.Fatalf("rect poly = %#v", dev2.plusFills[0][0])
	}

	// Multiple rectangles in one record.
	devMulti := epdPlay(t, epdRec(EmfPlusRecordTypeFillRects, plusFlagS,
		bCat(bU32(0xFF112233), bU32(2), rectFData(0, 0, 1, 1), rectFData(5, 5, 1, 1))))
	if len(devMulti.plusFills[0]) != 2 {
		t.Fatalf("polys = %d, want 2", len(devMulti.plusFills[0]))
	}

	// Truncated C rect (12 bytes total).
	devTruncC := epdPlay(t, epdRec(EmfPlusRecordTypeFillRects, plusFlagC,
		bCat(bU32(0), bU32(1), bF32(1))))
	if len(devTruncC.plusFills) != 1 || len(devTruncC.plusFills[0]) != 0 {
		t.Fatalf("truncated C polys = %#v", devTruncC.plusFills)
	}

	// Truncated F rect (16 bytes total).
	devTruncF := epdPlay(t, epdRec(EmfPlusRecordTypeFillRects, 0,
		bCat(bU32(0), bU32(1), bF32(1), bF32(2))))
	if len(devTruncF.plusFills) != 1 || len(devTruncF.plusFills[0]) != 0 {
		t.Fatalf("truncated F polys = %#v", devTruncF.plusFills)
	}

	// Short payload and count guard.
	devShort := epdPlay(t, epdRec(EmfPlusRecordTypeFillRects, 0, bU32(0)))
	if len(devShort.plusFills) != 0 {
		t.Fatalf("short payload drew %#v", devShort.plusFills)
	}
	devBadCount := epdPlay(t, epdRec(EmfPlusRecordTypeFillRects, 0, bCat(bU32(0), bU32(0xFFFFFFFF))))
	if len(devBadCount.plusFills) != 0 {
		t.Fatalf("bad count drew %#v", devBadCount.plusFills)
	}

	// Brush object lookup.
	devBrush := epdPlay(t, solidBrushRec(1, 0xFF112233),
		epdRec(EmfPlusRecordTypeFillRects, 1, bCat(bU32(1), bU32(1), rectFData(0, 0, 2, 2))))
	if devBrush.lastBrush == nil || devBrush.lastBrush.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("brush = %#v", devBrush.lastBrush)
	}
	// Brush object id missing -> default brush.
	devBrushMiss := epdPlay(t, epdRec(EmfPlusRecordTypeFillRects, 9,
		bCat(bU32(9), bU32(1), rectFData(0, 0, 2, 2))))
	if devBrushMiss.lastBrush == nil || devBrushMiss.lastBrush.solid.A != 0 {
		t.Fatalf("brush = %#v", devBrushMiss.lastBrush)
	}

	// GDI fallback.
	gdi := &epGdiDevice{}
	epdPlayOn(t, gdi, epdRec(EmfPlusRecordTypeFillRects, plusFlagC,
		bCat(bU32(0), bU32(1), rectData(1, 2, 3, 4))))
	if len(gdi.fills) != 1 || len(gdi.fills[0]) != 4 {
		t.Fatalf("gdi fills = %#v", gdi.fills)
	}
	want := []PointL{{1, 2}, {4, 2}, {4, 6}, {1, 6}}
	for i := range want {
		if gdi.fills[0][i] != want[i] {
			t.Fatalf("gdi fill[%d] = %#v, want %#v", i, gdi.fills[0][i], want[i])
		}
	}
}

func TestPlayPlusDrawRects(t *testing.T) {
	penRec := plusObjectRec(2, plusObjPen, 0, bPad4(plusPenData(0, plusUnitPixel, 3, 0xFF0000FF)))
	dev := epdPlay(t, penRec, epdRec(EmfPlusRecordTypeDrawRects, 2,
		bCat(bU32(1), rectFData(0, 0, 10, 10))))
	if len(dev.plusStrokes) != 1 || len(dev.plusStrokes[0]) != 4 {
		t.Fatalf("unexpected strokes: %#v", dev.plusStrokes)
	}
	if dev.plusStrokePens[0].width != 3 {
		t.Fatalf("pen width = %v, want 3", dev.plusStrokePens[0].width)
	}
	segs := dev.plusStrokes[0]
	if !epdPtNear(segs[0].start, 0, 0) || !epdPtNear(segs[0].end, 10, 0) ||
		!epdPtNear(segs[1].end, 10, 10) || !epdPtNear(segs[2].end, 0, 10) ||
		!epdPtNear(segs[3].end, 0, 0) {
		t.Fatalf("segs = %#v", segs)
	}

	devC := epdPlay(t, epdRec(EmfPlusRecordTypeDrawRects, plusFlagC,
		bCat(bU32(1), rectData(0, 0, 10, 10))))
	if len(devC.plusStrokes) != 1 || len(devC.plusStrokes[0]) != 4 {
		t.Fatalf("unexpected strokes: %#v", devC.plusStrokes)
	}

	// Truncated C and F rects.
	devTruncC := epdPlay(t, epdRec(EmfPlusRecordTypeDrawRects, plusFlagC, bCat(bU32(1), bF32(0))))
	if len(devTruncC.plusStrokes) != 1 || len(devTruncC.plusStrokes[0]) != 0 {
		t.Fatalf("truncated C strokes = %#v", devTruncC.plusStrokes)
	}
	devTruncF := epdPlay(t, epdRec(EmfPlusRecordTypeDrawRects, 0, bCat(bU32(1), bF32(0))))
	if len(devTruncF.plusStrokes) != 1 || len(devTruncF.plusStrokes[0]) != 0 {
		t.Fatalf("truncated F strokes = %#v", devTruncF.plusStrokes)
	}

	// Count guard and short payload.
	devBadCount := epdPlay(t, epdRec(EmfPlusRecordTypeDrawRects, 0, bU32(0xFFFFFFFF)))
	if len(devBadCount.plusStrokes) != 0 {
		t.Fatalf("bad count drew %#v", devBadCount.plusStrokes)
	}
	devShort := epdPlay(t, epdRec(EmfPlusRecordTypeDrawRects, 0, nil))
	if len(devShort.plusStrokes) != 0 {
		t.Fatalf("short payload drew %#v", devShort.plusStrokes)
	}

	// GDI fallback.
	gdi := &epGdiDevice{}
	epdPlayOn(t, gdi, epdRec(EmfPlusRecordTypeDrawRects, plusFlagC,
		bCat(bU32(1), rectData(0, 0, 10, 10))))
	if len(gdi.strokes) != 1 || len(gdi.strokes[0]) != 8 {
		t.Fatalf("gdi strokes = %#v", gdi.strokes)
	}
}

func TestPlayPlusDrawPolygonAndEllipse(t *testing.T) {
	// FillPolygon float points.
	dev := epdPlay(t, epdRec(EmfPlusRecordTypeFillPolygon, plusFlagS,
		bCat(bU32(0xFF112233), bU32(3), pointBytes([2]float32{0, 0}, [2]float32{10, 0}, [2]float32{5, 10}))))
	if len(dev.plusFills) != 1 || len(dev.plusFills[0]) != 1 || len(dev.plusFills[0][0]) != 3 {
		t.Fatalf("unexpected fills: %#v", dev.plusFills)
	}
	poly := dev.plusFills[0][0]
	if !epdPtNear(poly[0], 0, 0) || !epdPtNear(poly[1], 10, 0) || !epdPtNear(poly[2], 5, 10) {
		t.Fatalf("poly = %#v", poly)
	}
	if dev.plusFillEvenOdd[0] {
		t.Fatal("evenOdd = true, want false")
	}
	if dev.lastBrush == nil || dev.lastBrush.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("brush = %#v", dev.lastBrush)
	}

	// FillPolygon int16 points.
	devC := epdPlay(t, epdRec(EmfPlusRecordTypeFillPolygon, plusFlagS|plusFlagC,
		bCat(bU32(0xFF112233), bU32(3), pointBytes16([2]int16{0, 0}, [2]int16{10, 0}, [2]int16{5, 10}))))
	if len(devC.plusFills) != 1 || len(devC.plusFills[0][0]) != 3 {
		t.Fatalf("unexpected fills: %#v", devC.plusFills)
	}
	if !epdPtNear(devC.plusFills[0][0][1], 10, 0) || !epdPtNear(devC.plusFills[0][0][2], 5, 10) {
		t.Fatalf("poly = %#v", devC.plusFills[0][0])
	}

	// FillPolygon relative points.
	devP := epdPlay(t, epdRec(EmfPlusRecordTypeFillPolygon, plusFlagS|plusFlagP,
		bCat(bU32(0xFF112233), bU32(3), []byte{0x05, 0x03, 0x0A, 0x00, 0x00, 0x0A})))
	if len(devP.plusFills) != 1 || len(devP.plusFills[0][0]) != 3 {
		t.Fatalf("unexpected fills: %#v", devP.plusFills)
	}
	polyP := devP.plusFills[0][0]
	if !epdPtNear(polyP[0], 5, 3) || !epdPtNear(polyP[1], 15, 3) || !epdPtNear(polyP[2], 15, 13) {
		t.Fatalf("poly = %#v", polyP)
	}

	// FillPolygon with brush object.
	devBrush := epdPlay(t, solidBrushRec(1, 0xFF112233), epdRec(EmfPlusRecordTypeFillPolygon, 1,
		bCat(bU32(1), bU32(3), pointBytes([2]float32{0, 0}, [2]float32{10, 0}, [2]float32{5, 10}))))
	if devBrush.lastBrush == nil || devBrush.lastBrush.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("brush = %#v", devBrush.lastBrush)
	}

	// FillPolygon guards.
	devShortPoly := epdPlay(t, epdRec(EmfPlusRecordTypeFillPolygon, plusFlagS, bU32(0xFF112233)))
	if len(devShortPoly.plusFills) != 0 {
		t.Fatalf("short payload drew %#v", devShortPoly.plusFills)
	}
	devTwo := epdPlay(t, epdRec(EmfPlusRecordTypeFillPolygon, plusFlagS,
		bCat(bU32(0xFF112233), bU32(2), pointBytes([2]float32{0, 0}, [2]float32{10, 0}))))
	if len(devTwo.plusFills) != 0 {
		t.Fatalf("two points drew %#v", devTwo.plusFills)
	}
	devBadCount := epdPlay(t, epdRec(EmfPlusRecordTypeFillPolygon, plusFlagS,
		bCat(bU32(0xFF112233), bU32(0xFFFFFFFF))))
	if len(devBadCount.plusFills) != 0 {
		t.Fatalf("bad count drew %#v", devBadCount.plusFills)
	}

	// FillEllipse float and int16.
	devEllF := epdPlay(t, epdRec(EmfPlusRecordTypeFillEllipse, plusFlagS,
		bCat(bU32(0xFF112233), rectFData(0, 0, 10, 10))))
	if len(devEllF.plusFills) != 1 || len(devEllF.plusFills[0][0]) != 73 {
		t.Fatalf("ellipse points = %#v", devEllF.plusFills)
	}
	if !epdPtNear(devEllF.plusFills[0][0][0], 10, 5) || !epdPtNear(devEllF.plusFills[0][0][72], 10, 5) {
		t.Fatalf("ellipse start/end = %#v / %#v", devEllF.plusFills[0][0][0], devEllF.plusFills[0][0][72])
	}
	devEllC := epdPlay(t, epdRec(EmfPlusRecordTypeFillEllipse, plusFlagS|plusFlagC,
		bCat(bU32(0xFF112233), rectData(0, 0, 10, 10))))
	if len(devEllC.plusFills) != 1 || len(devEllC.plusFills[0][0]) != 73 {
		t.Fatalf("ellipse C points = %#v", devEllC.plusFills)
	}
	// FillEllipse truncated payloads.
	devEllShortF := epdPlay(t, epdRec(EmfPlusRecordTypeFillEllipse, plusFlagS,
		bCat(bU32(0xFF112233), bF32(0), bF32(0), bF32(10))))
	if len(devEllShortF.plusFills) != 0 {
		t.Fatalf("short F drew %#v", devEllShortF.plusFills)
	}
	devEllShortC := epdPlay(t, epdRec(EmfPlusRecordTypeFillEllipse, plusFlagS|plusFlagC,
		bCat(bU32(0xFF112233), bU32(0))))
	if len(devEllShortC.plusFills) != 0 {
		t.Fatalf("short C drew %#v", devEllShortC.plusFills)
	}

	// DrawEllipse float and int16.
	devDEllF := epdPlay(t, epdRec(EmfPlusRecordTypeDrawEllipse, 0, rectFData(0, 0, 10, 10)))
	if len(devDEllF.plusStrokes) != 1 || len(devDEllF.plusStrokes[0]) != 72 {
		t.Fatalf("draw ellipse segs = %#v", devDEllF.plusStrokes)
	}
	if !epdPtNear(devDEllF.plusStrokes[0][0].start, 10, 5) {
		t.Fatalf("draw ellipse start = %#v", devDEllF.plusStrokes[0][0].start)
	}
	devDEllC := epdPlay(t, epdRec(EmfPlusRecordTypeDrawEllipse, plusFlagC, rectData(0, 0, 10, 10)))
	if len(devDEllC.plusStrokes) != 1 || len(devDEllC.plusStrokes[0]) != 72 {
		t.Fatalf("draw ellipse C segs = %#v", devDEllC.plusStrokes)
	}
	devDEllShortF := epdPlay(t, epdRec(EmfPlusRecordTypeDrawEllipse, 0, rectFData(0, 0, 10, 10)[:12]))
	if len(devDEllShortF.plusStrokes) != 0 {
		t.Fatalf("short F drew %#v", devDEllShortF.plusStrokes)
	}
	devDEllShortC := epdPlay(t, epdRec(EmfPlusRecordTypeDrawEllipse, plusFlagC, rectData(0, 0, 10, 10)[:4]))
	if len(devDEllShortC.plusStrokes) != 0 {
		t.Fatalf("short C drew %#v", devDEllShortC.plusStrokes)
	}

	// GDI fallback.
	gdi := &epGdiDevice{}
	epdPlayOn(t, gdi,
		epdRec(EmfPlusRecordTypeFillEllipse, plusFlagS, bCat(bU32(0xFF112233), rectFData(0, 0, 10, 10))),
		epdRec(EmfPlusRecordTypeDrawEllipse, 0, rectFData(0, 0, 10, 10)),
	)
	if len(gdi.fills) != 1 || len(gdi.fills[0]) != 73 {
		t.Fatalf("gdi fills = %#v", gdi.fills)
	}
	if len(gdi.strokes) != 1 || len(gdi.strokes[0]) != 144 {
		t.Fatalf("gdi strokes = %#v", gdi.strokes)
	}
}

func TestPlayPlusDrawPieAndArc(t *testing.T) {
	fillPie := func(flags uint16, start, sweep float32, cRect bool) []byte {
		var r []byte
		if cRect {
			r = rectData(0, 0, 10, 10)
		} else {
			r = rectFData(0, 0, 10, 10)
		}
		return epdRec(EmfPlusRecordTypeFillPie, flags, bCat(bU32(0xFF112233), bF32(start), bF32(sweep), r))
	}

	dev := epdPlay(t, fillPie(plusFlagS, 0, 90, false))
	if len(dev.plusFills) != 1 || len(dev.plusFills[0][0]) != 20 {
		t.Fatalf("pie points = %#v", dev.plusFills)
	}
	if !epdPtNear(dev.plusFills[0][0][0], 5, 5) {
		t.Fatalf("pie center = %#v, want (5,5)", dev.plusFills[0][0][0])
	}
	if dev.plusFillEvenOdd[0] {
		t.Fatal("evenOdd = true, want false")
	}

	devClampPos := epdPlay(t, fillPie(plusFlagS, 0, 720, false))
	if len(devClampPos.plusFills[0][0]) != 74 {
		t.Fatalf("sweep 720 points = %d, want 74", len(devClampPos.plusFills[0][0]))
	}
	devClampNeg := epdPlay(t, fillPie(plusFlagS, 0, -720, false))
	if len(devClampNeg.plusFills[0][0]) != 74 {
		t.Fatalf("sweep -720 points = %d, want 74", len(devClampNeg.plusFills[0][0]))
	}
	devNegStart := epdPlay(t, fillPie(plusFlagS, -90, 90, false))
	if len(devNegStart.plusFills[0][0]) != 20 {
		t.Fatalf("negative start points = %d, want 20", len(devNegStart.plusFills[0][0]))
	}
	devTiny := epdPlay(t, fillPie(plusFlagS, 0, 5, false))
	if len(devTiny.plusFills[0][0]) != 4 {
		t.Fatalf("sweep 5 points = %d, want 4", len(devTiny.plusFills[0][0]))
	}
	devZero := epdPlay(t, fillPie(plusFlagS, 0, 0, false))
	if len(devZero.plusFills[0][0]) != 4 {
		t.Fatalf("sweep 0 points = %d, want 4", len(devZero.plusFills[0][0]))
	}
	devC := epdPlay(t, fillPie(plusFlagS|plusFlagC, 0, 90, true))
	if len(devC.plusFills) != 1 || len(devC.plusFills[0][0]) != 20 {
		t.Fatalf("pie C points = %#v", devC.plusFills)
	}

	// FillPie truncated payloads.
	devShortF := epdPlay(t, epdRec(EmfPlusRecordTypeFillPie, plusFlagS,
		bCat(bU32(0xFF112233), bF32(0), bF32(90), rectFData(0, 0, 10, 10)[:12])))
	if len(devShortF.plusFills) != 0 {
		t.Fatalf("short F drew %#v", devShortF.plusFills)
	}
	devShortC := epdPlay(t, epdRec(EmfPlusRecordTypeFillPie, plusFlagS|plusFlagC,
		bCat(bU32(0xFF112233), bF32(0), bF32(90), rectData(0, 0, 10, 10)[:4])))
	if len(devShortC.plusFills) != 0 {
		t.Fatalf("short C drew %#v", devShortC.plusFills)
	}

	penRec := plusObjectRec(2, plusObjPen, 0, bPad4(plusPenData(0, plusUnitPixel, 3, 0xFF0000FF)))
	devDrawPie := epdPlay(t, penRec, epdRec(EmfPlusRecordTypeDrawPie, 2,
		bCat(bF32(0), bF32(90), rectFData(0, 0, 10, 10))))
	if len(devDrawPie.plusStrokes) != 1 || len(devDrawPie.plusStrokes[0]) != 20 {
		t.Fatalf("draw pie segs = %#v", devDrawPie.plusStrokes)
	}
	if devDrawPie.plusStrokePens[0].width != 3 {
		t.Fatalf("pen width = %v, want 3", devDrawPie.plusStrokePens[0].width)
	}
	pieSegs := devDrawPie.plusStrokes[0]
	if !epdPtNear(pieSegs[0].start, 5, 5) || !epdPtNear(pieSegs[0].end, 10, 5) {
		t.Fatalf("first pie seg = %#v", pieSegs[0])
	}
	lastSeg := pieSegs[len(pieSegs)-1]
	if !epdPtNear(lastSeg.end, 5, 5) {
		t.Fatalf("last pie seg = %#v", lastSeg)
	}

	devArc := epdPlay(t, penRec, epdRec(EmfPlusRecordTypeDrawArc, 2,
		bCat(bF32(0), bF32(90), rectFData(0, 0, 10, 10))))
	if len(devArc.plusStrokes) != 1 || len(devArc.plusStrokes[0]) != 18 {
		t.Fatalf("draw arc segs = %#v", devArc.plusStrokes)
	}
	arcSegs := devArc.plusStrokes[0]
	if !epdPtNear(arcSegs[0].start, 10, 5) || !epdPtNear(arcSegs[len(arcSegs)-1].end, 5, 10) {
		t.Fatalf("arc endpoints = %#v / %#v", arcSegs[0], arcSegs[len(arcSegs)-1])
	}

	devDrawPieC := epdPlay(t, epdRec(EmfPlusRecordTypeDrawPie, plusFlagC,
		bCat(bF32(0), bF32(90), rectData(0, 0, 10, 10))))
	if len(devDrawPieC.plusStrokes) != 1 || len(devDrawPieC.plusStrokes[0]) != 20 {
		t.Fatalf("draw pie C segs = %#v", devDrawPieC.plusStrokes)
	}

	devPieShortF := epdPlay(t, epdRec(EmfPlusRecordTypeDrawPie, 0,
		bCat(bF32(0), bF32(90), rectFData(0, 0, 10, 10)[:12])))
	if len(devPieShortF.plusStrokes) != 0 {
		t.Fatalf("short F drew %#v", devPieShortF.plusStrokes)
	}
	devPieShortC := epdPlay(t, epdRec(EmfPlusRecordTypeDrawPie, plusFlagC,
		bCat(bF32(0), bF32(90), rectData(0, 0, 10, 10)[:4])))
	if len(devPieShortC.plusStrokes) != 0 {
		t.Fatalf("short C drew %#v", devPieShortC.plusStrokes)
	}

	// GDI fallback.
	gdi := &epGdiDevice{}
	epdPlayOn(t, gdi, epdRec(EmfPlusRecordTypeDrawPie, 0,
		bCat(bF32(0), bF32(90), rectFData(0, 0, 10, 10))))
	if len(gdi.strokes) != 1 || len(gdi.strokes[0]) != 40 {
		t.Fatalf("gdi strokes = %#v", gdi.strokes)
	}
}

func TestPlayPlusDrawPathAndStrokeFill(t *testing.T) {
	// FillRegion with region object and inline color.
	devRegion := epdPlayObjs(t, epdRec(EmfPlusRecordTypeFillRegion, plusFlagS|5, bU32(0xFF010203)))
	if len(devRegion.plusFills) != 1 || len(devRegion.plusFills[0]) != 1 || len(devRegion.plusFills[0][0]) != 4 {
		t.Fatalf("region fills = %#v", devRegion.plusFills)
	}
	if !epdPtNear(devRegion.plusFills[0][0][0], 0, 0) || !epdPtNear(devRegion.plusFills[0][0][2], 10, 20) {
		t.Fatalf("region poly = %#v", devRegion.plusFills[0][0])
	}
	if devRegion.plusFillEvenOdd[0] {
		t.Fatal("region evenOdd = true, want false")
	}
	if devRegion.lastBrush == nil || devRegion.lastBrush.solid != (color.RGBA{R: 1, G: 2, B: 3, A: 0xFF}) {
		t.Fatalf("region brush = %#v", devRegion.lastBrush)
	}

	// FillRegion guards and non-region objects.
	if dev := epdPlayObjs(t, epdRec(EmfPlusRecordTypeFillRegion, plusFlagS|5, nil)); len(dev.plusFills) != 0 {
		t.Fatalf("short FillRegion drew %#v", dev.plusFills)
	}
	if dev := epdPlayObjs(t, epdRec(EmfPlusRecordTypeFillRegion, plusFlagS|9, bU32(0))); len(dev.plusFills) != 0 {
		t.Fatalf("missing region drew %#v", dev.plusFills)
	}
	if dev := epdPlayObjs(t, epdRec(EmfPlusRecordTypeFillRegion, 3, bU32(0))); len(dev.plusFills) != 0 {
		t.Fatalf("path-as-region drew %#v", dev.plusFills)
	}
	if dev := epdPlayObjs(t, epdRec(EmfPlusRecordTypeFillRegion, 1, bU32(0))); len(dev.plusFills) != 0 {
		t.Fatalf("brush-as-region drew %#v", dev.plusFills)
	}

	// FillPath with path object.
	devPath := epdPlayObjs(t, epdRec(EmfPlusRecordTypeFillPath, 3, bU32(0)))
	if len(devPath.plusFills) != 1 || len(devPath.plusFills[0]) != 1 || len(devPath.plusFills[0][0]) != 4 {
		t.Fatalf("path fills = %#v", devPath.plusFills)
	}
	pathPoly := devPath.plusFills[0][0]
	if !epdPtNear(pathPoly[0], 0, 0) || !epdPtNear(pathPoly[1], 10, 0) || !epdPtNear(pathPoly[3], 0, 10) {
		t.Fatalf("path poly = %#v", pathPoly)
	}
	if dev := epdPlayObjs(t, epdRec(EmfPlusRecordTypeFillPath, 3, nil)); len(dev.plusFills) != 0 {
		t.Fatalf("short FillPath drew %#v", dev.plusFills)
	}
	if dev := epdPlayObjs(t, epdRec(EmfPlusRecordTypeFillPath, 9, bU32(0))); len(dev.plusFills) != 0 {
		t.Fatalf("missing path drew %#v", dev.plusFills)
	}
	if dev := epdPlayObjs(t, epdRec(EmfPlusRecordTypeFillPath, 5, bU32(0))); len(dev.plusFills) != 0 {
		t.Fatalf("region-as-path drew %#v", dev.plusFills)
	}
	if dev := epdPlayObjs(t, epdRec(EmfPlusRecordTypeFillPath, 1, bU32(0))); len(dev.plusFills) != 0 {
		t.Fatalf("brush-as-path drew %#v", dev.plusFills)
	}

	// DrawPath with pen object, default pen, and guards.
	devDraw := epdPlayObjs(t, epdRec(EmfPlusRecordTypeDrawPath, 3, bU32(2)))
	if len(devDraw.plusStrokes) != 1 || len(devDraw.plusStrokes[0]) != 3 {
		t.Fatalf("draw path segs = %#v", devDraw.plusStrokes)
	}
	if devDraw.plusStrokePens[0].width != 3 {
		t.Fatalf("pen width = %v, want 3", devDraw.plusStrokePens[0].width)
	}
	if !epdPtNear(devDraw.plusStrokes[0][0].start, 0, 0) || !epdPtNear(devDraw.plusStrokes[0][2].end, 0, 10) {
		t.Fatalf("draw path segs = %#v", devDraw.plusStrokes[0])
	}
	devDefaultPen := epdPlayObjs(t, epdRec(EmfPlusRecordTypeDrawPath, 3, bU32(9)))
	if len(devDefaultPen.plusStrokes) != 1 || devDefaultPen.plusStrokePens[0].width != 1 {
		t.Fatalf("default pen = %#v", devDefaultPen.plusStrokePens)
	}
	if dev := epdPlayObjs(t, epdRec(EmfPlusRecordTypeDrawPath, 3, nil)); len(dev.plusStrokes) != 0 {
		t.Fatalf("short DrawPath drew %#v", dev.plusStrokes)
	}
	if dev := epdPlayObjs(t, epdRec(EmfPlusRecordTypeDrawPath, 9, bU32(2))); len(dev.plusStrokes) != 0 {
		t.Fatalf("missing path drew %#v", dev.plusStrokes)
	}
	if dev := epdPlayObjs(t, epdRec(EmfPlusRecordTypeDrawPath, 1, bU32(2))); len(dev.plusStrokes) != 0 {
		t.Fatalf("brush-as-path drew %#v", dev.plusStrokes)
	}

	// GDI fallback for DrawPath.
	gdi := &epGdiDevice{}
	all := epdPathObjects()
	all = append(all, epdRec(EmfPlusRecordTypeDrawPath, 3, bU32(2)))
	epdPlayOn(t, gdi, all...)
	if len(gdi.strokes) != 1 || len(gdi.strokes[0]) != 6 {
		t.Fatalf("gdi strokes = %#v", gdi.strokes)
	}

	// StrokeFillPath: all object args absent, path from flags.
	devA := epdPlayObjs(t, epdRec(EmfPlusRecordTypeStrokeFillPath, 3, bU32(0xFFFFFFFF)))
	if len(devA.plusFills) != 1 || len(devA.plusFills[0][0]) != 4 {
		t.Fatalf("stroke-fill a fills = %#v", devA.plusFills)
	}
	if devA.lastBrush == nil || devA.lastBrush.solid != (color.RGBA{}) {
		t.Fatalf("stroke-fill a brush = %#v", devA.lastBrush)
	}
	if len(devA.plusStrokes) != 1 || devA.plusStrokePens[0].width != 1 {
		t.Fatalf("stroke-fill a strokes = %#v", devA.plusStrokes)
	}

	// Single-argument inline ARGB brush via S flag.
	devB := epdPlayObjs(t, epdRec(EmfPlusRecordTypeStrokeFillPath, plusFlagS|3, bU32(0x7F112233)))
	if devB.lastBrush == nil || devB.lastBrush.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0x7F}) {
		t.Fatalf("stroke-fill b brush = %#v", devB.lastBrush)
	}

	// Single-argument without S flag -> default brush.
	devI := epdPlayObjs(t, epdRec(EmfPlusRecordTypeStrokeFillPath, 3, bU32(0x7F112233)))
	if devI.lastBrush == nil || devI.lastBrush.solid != (color.RGBA{}) {
		t.Fatalf("stroke-fill i brush = %#v", devI.lastBrush)
	}

	// Pen and brush object arguments.
	devC := epdPlayObjs(t, epdRec(EmfPlusRecordTypeStrokeFillPath, 3, bCat(bU32(1), bU32(1))))
	if devC.lastBrush == nil || devC.lastBrush.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("stroke-fill c brush = %#v", devC.lastBrush)
	}

	// Explicit path argument, no flags path id.
	devD := epdPlayObjs(t, epdRec(EmfPlusRecordTypeStrokeFillPath, 0,
		bCat(bU32(0xFFFFFFFF), bU32(0xFFFFFFFF), bU32(3))))
	if len(devD.plusFills) != 1 || len(devD.plusFills[0][0]) != 4 {
		t.Fatalf("stroke-fill d fills = %#v", devD.plusFills)
	}
	if devD.lastBrush == nil || devD.lastBrush.solid != (color.RGBA{}) {
		t.Fatalf("stroke-fill d brush = %#v", devD.lastBrush)
	}

	// No path object reachable at all.
	devE := epdPlayObjs(t, epdRec(EmfPlusRecordTypeStrokeFillPath, 0, bU32(0xFFFFFFFF)))
	if len(devE.plusFills) != 0 || len(devE.plusStrokes) != 0 {
		t.Fatalf("stroke-fill e drew fills=%#v strokes=%#v", devE.plusFills, devE.plusStrokes)
	}

	// Brush argument points at a pen object -> default brush.
	devG := epdPlayObjs(t, epdRec(EmfPlusRecordTypeStrokeFillPath, 3, bCat(bU32(0xFFFFFFFF), bU32(2))))
	if devG.lastBrush == nil || devG.lastBrush.solid != (color.RGBA{}) {
		t.Fatalf("stroke-fill g brush = %#v", devG.lastBrush)
	}

	// Explicit path id missing -> falls back to flags path id.
	devH := epdPlayObjs(t, epdRec(EmfPlusRecordTypeStrokeFillPath, 3,
		bCat(bU32(0xFFFFFFFF), bU32(0xFFFFFFFF), bU32(9))))
	if len(devH.plusFills) != 1 || len(devH.plusFills[0][0]) != 4 {
		t.Fatalf("stroke-fill h fills = %#v", devH.plusFills)
	}
}

func TestPlayPlusDrawClosedCurveAndCurve(t *testing.T) {
	ptsF := pointBytes([2]float32{0, 0}, [2]float32{10, 0}, [2]float32{5, 10})
	ptsC := pointBytes16([2]int16{0, 0}, [2]int16{10, 0}, [2]int16{5, 10})

	dev := epdPlay(t, epdRec(EmfPlusRecordTypeFillClosedCurve, plusFlagS,
		bCat(bU32(0xFF112233), bF32(0), bU32(3), ptsF)))
	if len(dev.plusFills) != 1 || len(dev.plusFills[0][0]) != 24 {
		t.Fatalf("closed curve points = %#v", dev.plusFills)
	}
	if !dev.plusFillEvenOdd[0] {
		t.Fatal("evenOdd = false, want true when W flag clear")
	}
	if dev.lastBrush == nil || dev.lastBrush.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("brush = %#v", dev.lastBrush)
	}

	devC := epdPlay(t, epdRec(EmfPlusRecordTypeFillClosedCurve, plusFlagS|plusFlagC,
		bCat(bU32(0xFF112233), bF32(0), bU32(3), ptsC)))
	if len(devC.plusFills) != 1 || len(devC.plusFills[0][0]) != 24 {
		t.Fatalf("closed curve C points = %#v", devC.plusFills)
	}

	devW := epdPlay(t, epdRec(EmfPlusRecordTypeFillClosedCurve, plusFlagS|plusFlagW,
		bCat(bU32(0xFF112233), bF32(0), bU32(3), ptsF)))
	if devW.plusFillEvenOdd[0] {
		t.Fatal("evenOdd = true, want false when W flag set")
	}

	// Tension clamping (t<0 and t>0.5).
	devNegT := epdPlay(t, epdRec(EmfPlusRecordTypeFillClosedCurve, plusFlagS,
		bCat(bU32(0xFF112233), bF32(-4), bU32(3), ptsF)))
	if len(devNegT.plusFills[0][0]) != 24 {
		t.Fatalf("negative tension points = %d, want 24", len(devNegT.plusFills[0][0]))
	}
	devBigT := epdPlay(t, epdRec(EmfPlusRecordTypeFillClosedCurve, plusFlagS,
		bCat(bU32(0xFF112233), bF32(8), bU32(3), ptsF)))
	if len(devBigT.plusFills[0][0]) != 24 {
		t.Fatalf("large tension points = %d, want 24", len(devBigT.plusFills[0][0]))
	}

	// FillClosedCurve guards.
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeFillClosedCurve, 0, bCat(bU32(0), bF32(0)))); len(dev.plusFills) != 0 {
		t.Fatalf("short payload drew %#v", dev.plusFills)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeFillClosedCurve, 0,
		bCat(bU32(0), bF32(0), bU32(2), pointBytes([2]float32{0, 0}, [2]float32{10, 0})))); len(dev.plusFills) != 0 {
		t.Fatalf("two points drew %#v", dev.plusFills)
	}

	// GDI fallback.
	gdi := &epGdiDevice{}
	epdPlayOn(t, gdi, epdRec(EmfPlusRecordTypeFillClosedCurve, plusFlagS,
		bCat(bU32(0xFF112233), bF32(0), bU32(3), ptsF)))
	if len(gdi.fills) != 1 || len(gdi.fills[0]) != 24 {
		t.Fatalf("gdi fills = %#v", gdi.fills)
	}

	// DrawClosedCurve.
	devDC := epdPlay(t, epdRec(EmfPlusRecordTypeDrawClosedCurve, 0,
		bCat(bF32(0), bU32(3), ptsF)))
	if len(devDC.plusStrokes) != 1 || len(devDC.plusStrokes[0]) != 23 {
		t.Fatalf("draw closed curve segs = %#v", devDC.plusStrokes)
	}
	devDCC := epdPlay(t, epdRec(EmfPlusRecordTypeDrawClosedCurve, plusFlagC,
		bCat(bF32(0), bU32(3), ptsC)))
	if len(devDCC.plusStrokes) != 1 || len(devDCC.plusStrokes[0]) != 23 {
		t.Fatalf("draw closed curve C segs = %#v", devDCC.plusStrokes)
	}
	penRec := plusObjectRec(2, plusObjPen, 0, bPad4(plusPenData(0, plusUnitPixel, 3, 0xFF0000FF)))
	devDCPen := epdPlay(t, penRec, epdRec(EmfPlusRecordTypeDrawClosedCurve, 2,
		bCat(bF32(0), bU32(3), ptsF)))
	if len(devDCPen.plusStrokes) != 1 || devDCPen.plusStrokePens[0].width != 3 {
		t.Fatalf("draw closed curve pen = %#v", devDCPen.plusStrokePens)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawClosedCurve, 0, bF32(0))); len(dev.plusStrokes) != 0 {
		t.Fatalf("short payload drew %#v", dev.plusStrokes)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawClosedCurve, 0,
		bCat(bF32(0), bU32(2), pointBytes([2]float32{0, 0}, [2]float32{10, 0})))); len(dev.plusStrokes) != 0 {
		t.Fatalf("two points drew %#v", dev.plusStrokes)
	}

	gdiDC := &epGdiDevice{}
	epdPlayOn(t, gdiDC, epdRec(EmfPlusRecordTypeDrawClosedCurve, 0,
		bCat(bF32(0), bU32(3), ptsF)))
	if len(gdiDC.strokes) != 1 || len(gdiDC.strokes[0]) != 46 {
		t.Fatalf("gdi strokes = %#v", gdiDC.strokes)
	}

	// DrawCurve.
	pts3 := pointBytes([2]float32{0, 0}, [2]float32{10, 0}, [2]float32{5, 10})
	devCurve := epdPlay(t, epdRec(EmfPlusRecordTypeDrawCurve, 0,
		bCat(bF32(0), bU32(0), bU32(10), bU32(3), pts3)))
	if len(devCurve.plusStrokes) != 1 || len(devCurve.plusStrokes[0]) != 15 {
		t.Fatalf("draw curve segs = %#v", devCurve.plusStrokes)
	}
	pts4 := pointBytes([2]float32{1, 1}, [2]float32{0, 0}, [2]float32{10, 0}, [2]float32{5, 10})
	devOffset := epdPlay(t, epdRec(EmfPlusRecordTypeDrawCurve, 0,
		bCat(bF32(0), bU32(1), bU32(10), bU32(4), pts4)))
	if len(devOffset.plusStrokes) != 1 || len(devOffset.plusStrokes[0]) != 15 {
		t.Fatalf("offset curve segs = %#v", devOffset.plusStrokes)
	}
	pts5 := pointBytes([2]float32{0, 0}, [2]float32{5, 5}, [2]float32{10, 0}, [2]float32{15, 5}, [2]float32{20, 0})
	devSegLimit := epdPlay(t, epdRec(EmfPlusRecordTypeDrawCurve, 0,
		bCat(bF32(0), bU32(0), bU32(1), bU32(5), pts5)))
	if len(devSegLimit.plusStrokes) != 1 || len(devSegLimit.plusStrokes[0]) != 7 {
		t.Fatalf("segment-limited curve segs = %#v", devSegLimit.plusStrokes)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawCurve, 0, bCat(bF32(0), bU32(0), bU32(1), bU32(0)))); len(dev.plusStrokes) != 0 {
		t.Fatalf("short payload drew %#v", dev.plusStrokes)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawCurve, 0,
		bCat(bF32(0), bU32(0), bU32(1), bU32(1)))); len(dev.plusStrokes) != 0 {
		t.Fatalf("count 1 drew %#v", dev.plusStrokes)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawCurve, 0,
		bCat(bF32(0), bU32(0), bU32(0), bU32(3)))); len(dev.plusStrokes) != 0 {
		t.Fatalf("numSegments 0 drew %#v", dev.plusStrokes)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawCurve, 0,
		bCat(bF32(0), bU32(0), bU32(1), bU32(0xFFFFFFFF)))); len(dev.plusStrokes) != 0 {
		t.Fatalf("bad count drew %#v", dev.plusStrokes)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawCurve, 0,
		bCat(bF32(0), bU32(0), bU32(1), bU32(2)))); len(dev.plusStrokes) != 0 {
		t.Fatalf("no points drew %#v", dev.plusStrokes)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawCurve, 0,
		bCat(bF32(0), bU32(5), bU32(1), bU32(2), pointBytes([2]float32{0, 0}, [2]float32{10, 0})))); len(dev.plusStrokes) != 0 {
		t.Fatalf("offset overrun drew %#v", dev.plusStrokes)
	}

	gdiCurve := &epGdiDevice{}
	epdPlayOn(t, gdiCurve, epdRec(EmfPlusRecordTypeDrawCurve, 0,
		bCat(bF32(0), bU32(0), bU32(10), bU32(3), pts3)))
	if len(gdiCurve.strokes) != 1 || len(gdiCurve.strokes[0]) != 30 {
		t.Fatalf("gdi strokes = %#v", gdiCurve.strokes)
	}
}

func TestPlayPlusDrawBeziers(t *testing.T) {
	dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawBeziers, 0,
		bCat(bU32(4), pointBytes([2]float32{0, 0}, [2]float32{1, 2}, [2]float32{3, 4}, [2]float32{5, 6}))))
	if len(dev.plusStrokes) != 1 || len(dev.plusStrokes[0]) != 1 {
		t.Fatalf("bezier segs = %#v", dev.plusStrokes)
	}
	seg := dev.plusStrokes[0][0]
	if !seg.isCurve || !epdPtNear(seg.start, 0, 0) || !epdPtNear(seg.c1, 1, 2) ||
		!epdPtNear(seg.c2, 3, 4) || !epdPtNear(seg.end, 5, 6) {
		t.Fatalf("bezier seg = %#v", seg)
	}

	pts7 := pointBytes(
		[2]float32{0, 0}, [2]float32{1, 2}, [2]float32{3, 4}, [2]float32{5, 6},
		[2]float32{7, 8}, [2]float32{9, 10}, [2]float32{11, 12})
	dev7 := epdPlay(t, epdRec(EmfPlusRecordTypeDrawBeziers, 0, bCat(bU32(7), pts7)))
	if len(dev7.plusStrokes) != 1 || len(dev7.plusStrokes[0]) != 2 {
		t.Fatalf("two bezier segs = %#v", dev7.plusStrokes)
	}
	if !epdPtNear(dev7.plusStrokes[0][1].start, 5, 6) || !epdPtNear(dev7.plusStrokes[0][1].end, 11, 12) {
		t.Fatalf("second bezier seg = %#v", dev7.plusStrokes[0][1])
	}

	penRec := plusObjectRec(2, plusObjPen, 0, bPad4(plusPenData(0, plusUnitPixel, 3, 0xFF0000FF)))
	devC := epdPlay(t, penRec, epdRec(EmfPlusRecordTypeDrawBeziers, plusFlagC|2,
		bCat(bU32(4), pointBytes16([2]int16{0, 0}, [2]int16{1, 2}, [2]int16{3, 4}, [2]int16{5, 6}))))
	if len(devC.plusStrokes) != 1 || len(devC.plusStrokes[0]) != 1 {
		t.Fatalf("bezier C segs = %#v", devC.plusStrokes)
	}
	if devC.plusStrokePens[0].width != 3 {
		t.Fatalf("pen width = %v, want 3", devC.plusStrokePens[0].width)
	}

	// Guards.
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawBeziers, 0, nil)); len(dev.plusStrokes) != 0 {
		t.Fatalf("short payload drew %#v", dev.plusStrokes)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawBeziers, 0, bU32(3))); len(dev.plusStrokes) != 0 {
		t.Fatalf("count 3 drew %#v", dev.plusStrokes)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawBeziers, 0, bU32(0xFFFFFFFF))); len(dev.plusStrokes) != 0 {
		t.Fatalf("bad count drew %#v", dev.plusStrokes)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawBeziers, 0, bU32(4))); len(dev.plusStrokes) != 0 {
		t.Fatalf("missing points drew %#v", dev.plusStrokes)
	}
	pts5 := pointBytes([2]float32{0, 0}, [2]float32{1, 2}, [2]float32{3, 4}, [2]float32{5, 6}, [2]float32{7, 8})
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawBeziers, 0, bCat(bU32(5), pts5))); len(dev.plusStrokes) != 0 {
		t.Fatalf("5 points drew %#v", dev.plusStrokes)
	}

	// GDI fallback.
	gdi := &epGdiDevice{}
	epdPlayOn(t, gdi, epdRec(EmfPlusRecordTypeDrawBeziers, 0,
		bCat(bU32(4), pointBytes([2]float32{0, 0}, [2]float32{1, 2}, [2]float32{3, 4}, [2]float32{5, 6}))))
	if len(gdi.strokes) != 1 || len(gdi.strokes[0]) != 2 {
		t.Fatalf("gdi strokes = %#v", gdi.strokes)
	}
}

func TestPlayPlusDrawImageAndPoints(t *testing.T) {
	imgRec := epdBitmapImageRec(1)

	// DrawImage guards.
	if dev := epdPlay(t, imgRec, epdRec(EmfPlusRecordTypeDrawImage, plusFlagC|1,
		bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), bF32(1)))); len(dev.plusImages) != 0 {
		t.Fatalf("short C drew %#v", dev.plusImages)
	}
	if dev := epdPlay(t, imgRec, epdRec(EmfPlusRecordTypeDrawImage, 1,
		bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), bF32(5), bF32(6), bF32(7)))); len(dev.plusImages) != 0 {
		t.Fatalf("short F drew %#v", dev.plusImages)
	}

	// Wrong SrcUnit.
	devUnit, emfUnit := epdPlayDiag(t, imgRec, epdRec(EmfPlusRecordTypeDrawImage, 1,
		bCat(bU32(0), bU32(plusUnitWorld), rectFData(0, 0, 2, 2), rectFData(5, 6, 7, 8))))
	if len(devUnit.plusImages) != 0 {
		t.Fatalf("wrong unit drew %#v", devUnit.plusImages)
	}
	if !hasDiag(emfUnit, "EmfPlusDrawImage SrcUnit must be UnitPixel") {
		t.Fatal("missing SrcUnit diagnostic")
	}

	// Missing image object.
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawImage, 0,
		bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), rectFData(5, 6, 7, 8)))); len(dev.plusImages) != 0 {
		t.Fatalf("missing image drew %#v", dev.plusImages)
	}
	// Metafile image object has no raster image.
	if dev := epdPlay(t, epdMetaImageRec(3), epdRec(EmfPlusRecordTypeDrawImage, 3,
		bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), rectFData(5, 6, 7, 8)))); len(dev.plusImages) != 0 {
		t.Fatalf("metafile image drew %#v", dev.plusImages)
	}

	// Valid bitmap image.
	devImg := epdPlay(t, imgRec, epdRec(EmfPlusRecordTypeDrawImage, 1,
		bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), rectFData(5, 6, 7, 8))))
	if len(devImg.plusImages) != 1 || len(devImg.plusImageImg) != 1 {
		t.Fatalf("image draw = %#v", devImg.plusImages)
	}
	if !epdRectNear(devImg.plusImages[0], 0, 0, 2, 2) {
		t.Fatalf("src = %#v", devImg.plusImages[0])
	}
	b := devImg.plusImageImg[0].Bounds()
	if b.Dx() != 2 || b.Dy() != 2 {
		t.Fatalf("image bounds = %v", b)
	}
	if devImg.plusImageAttrs[0] != nil {
		t.Fatalf("attrs = %#v, want nil", devImg.plusImageAttrs[0])
	}
	dst := devImg.plusImageDst[0]
	if !epdPtNear(dst[0], 5, 6) || !epdPtNear(dst[1], 12, 6) || !epdPtNear(dst[2], 12, 14) || !epdPtNear(dst[3], 5, 14) {
		t.Fatalf("dst = %#v", dst)
	}

	// Image attributes object hit.
	attrsRec := plusObjectRec(2, plusObjImageAttrs, 0, plusImageAttrsData(1, 0xFFFFFFFF))
	devAttrs := epdPlay(t, imgRec, attrsRec, epdRec(EmfPlusRecordTypeDrawImage, 1,
		bCat(bU32(2), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), rectFData(5, 6, 7, 8))))
	if len(devAttrs.plusImageAttrs) != 1 || devAttrs.plusImageAttrs[0] == nil {
		t.Fatalf("attrs = %#v", devAttrs.plusImageAttrs)
	}
	if devAttrs.plusImageAttrs[0].wrapMode != 1 ||
		devAttrs.plusImageAttrs[0].clampColor != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("attrs value = %#v", devAttrs.plusImageAttrs[0])
	}

	// Image attributes id refers to a non-attribute object -> nil.
	devAttrsMiss := epdPlay(t, imgRec, solidBrushRec(6, 0xFFFFFFFF), epdRec(EmfPlusRecordTypeDrawImage, 1,
		bCat(bU32(6), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), rectFData(5, 6, 7, 8))))
	if devAttrsMiss.plusImageAttrs[0] != nil {
		t.Fatalf("attrs = %#v, want nil", devAttrsMiss.plusImageAttrs[0])
	}

	// C variant.
	devImgC := epdPlay(t, imgRec, epdRec(EmfPlusRecordTypeDrawImage, plusFlagC|1,
		bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), rectData(5, 6, 7, 8))))
	if len(devImgC.plusImages) != 1 {
		t.Fatalf("image C = %#v", devImgC.plusImages)
	}
	dstC := devImgC.plusImageDst[0]
	if !epdPtNear(dstC[0], 5, 6) || !epdPtNear(dstC[2], 12, 14) {
		t.Fatalf("dst C = %#v", dstC)
	}

	// GDI device has no plusCanvas: no drawing, no error.
	gdi := &epGdiDevice{}
	epdPlayOn(t, gdi, imgRec, epdRec(EmfPlusRecordTypeDrawImage, 1,
		bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), rectFData(5, 6, 7, 8))))

	// DrawImagePoints guards.
	pts3 := pointBytes([2]float32{10, 10}, [2]float32{20, 10}, [2]float32{10, 20})
	head := bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), bU32(3))
	if dev := epdPlay(t, imgRec, epdRec(EmfPlusRecordTypeDrawImagePoints, 1,
		bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2)))); len(dev.plusImages) != 0 {
		t.Fatalf("short payload drew %#v", dev.plusImages)
	}
	devPtsUnit, emfPtsUnit := epdPlayDiag(t, imgRec, epdRec(EmfPlusRecordTypeDrawImagePoints, 1,
		bCat(bU32(0), bU32(plusUnitWorld), rectFData(0, 0, 2, 2), bU32(3))))
	if len(devPtsUnit.plusImages) != 0 || !hasDiag(emfPtsUnit, "EmfPlusDrawImagePoints SrcUnit must be UnitPixel") {
		t.Fatalf("wrong unit images = %#v, diag = %v", devPtsUnit.plusImages, emfPtsUnit.Diagnostics())
	}
	if dev := epdPlay(t, imgRec, epdRec(EmfPlusRecordTypeDrawImagePoints, 1,
		bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), bU32(2)))); len(dev.plusImages) != 0 {
		t.Fatalf("count 2 drew %#v", dev.plusImages)
	}
	if dev := epdPlay(t, imgRec, epdRec(EmfPlusRecordTypeDrawImagePoints, plusFlagC|1,
		bCat(head, pointBytes16([2]int16{1, 1})))); len(dev.plusImages) != 0 {
		t.Fatalf("short points drew %#v", dev.plusImages)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawImagePoints, 9,
		bCat(head, pts3))); len(dev.plusImages) != 0 {
		t.Fatalf("missing image drew %#v", dev.plusImages)
	}

	// Effect flag warning, still draws.
	devEff, emfEff := epdPlayDiag(t, imgRec, epdRec(EmfPlusRecordTypeDrawImagePoints, plusFlagE|1,
		bCat(head, pts3)))
	if len(devEff.plusImages) != 1 {
		t.Fatalf("effect draw = %#v", devEff.plusImages)
	}
	if !hasDiag(emfEff, "effect flag set without serialized effect") {
		t.Fatal("missing effect diagnostic")
	}

	// Valid float points.
	devPts := epdPlay(t, imgRec,
		plusObjectRec(2, plusObjImageAttrs, 0, plusImageAttrsData(1, 0xFFFFFFFF)),
		epdRec(EmfPlusRecordTypeDrawImagePoints, 1, bCat(bU32(0), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), bU32(3), pts3)))
	if len(devPts.plusImages) != 1 {
		t.Fatalf("points draw = %#v", devPts.plusImages)
	}
	dstPts := devPts.plusImageDst[0]
	if !epdPtNear(dstPts[0], 10, 10) || !epdPtNear(dstPts[1], 20, 10) ||
		!epdPtNear(dstPts[2], 20, 20) || !epdPtNear(dstPts[3], 10, 20) {
		t.Fatalf("dst points = %#v", dstPts)
	}

	// attrs hit via DrawImagePoints.
	devPtsAttrs := epdPlay(t, imgRec,
		plusObjectRec(2, plusObjImageAttrs, 0, plusImageAttrsData(1, 0xFFFFFFFF)),
		epdRec(EmfPlusRecordTypeDrawImagePoints, 1, bCat(bU32(2), bU32(plusUnitPixel), rectFData(0, 0, 2, 2), bU32(3), pts3)))
	if devPtsAttrs.plusImageAttrs[0] == nil || devPtsAttrs.plusImageAttrs[0].wrapMode != 1 {
		t.Fatalf("attrs = %#v", devPtsAttrs.plusImageAttrs)
	}

	// C point variant.
	devPtsC := epdPlay(t, imgRec, epdRec(EmfPlusRecordTypeDrawImagePoints, plusFlagC|1,
		bCat(head, pointBytes16([2]int16{10, 10}, [2]int16{20, 10}, [2]int16{10, 20}))))
	if len(devPtsC.plusImages) != 1 {
		t.Fatalf("points C draw = %#v", devPtsC.plusImages)
	}
	dstPtsC := devPtsC.plusImageDst[0]
	if !epdPtNear(dstPtsC[0], 10, 10) || !epdPtNear(dstPtsC[2], 20, 20) {
		t.Fatalf("dst C points = %#v", dstPtsC)
	}

	// P (relative) point variant.
	devPtsP := epdPlay(t, imgRec, epdRec(EmfPlusRecordTypeDrawImagePoints, plusFlagP|1,
		bCat(head, []byte{0x05, 0x05, 0x0A, 0x00, 0x00, 0x0A})))
	if len(devPtsP.plusImages) != 1 {
		t.Fatalf("points P draw = %#v", devPtsP.plusImages)
	}
	dstPtsP := devPtsP.plusImageDst[0]
	if !epdPtNear(dstPtsP[0], 5, 5) || !epdPtNear(dstPtsP[1], 15, 5) ||
		!epdPtNear(dstPtsP[2], 25, 15) || !epdPtNear(dstPtsP[3], 15, 15) {
		t.Fatalf("dst P points = %#v", dstPtsP)
	}

	// GDI device: no canvas, no panic.
	epdPlayOn(t, gdi, imgRec, epdRec(EmfPlusRecordTypeDrawImagePoints, 1,
		bCat(head, pts3)))
}

func TestPlayPlusDrawStringAndDriverString(t *testing.T) {
	drawStr := func(flags uint16, argb, formatID, length uint32, rect []byte, glyphs string) []byte {
		b := bCat(bU32(argb), bU32(formatID), bU32(length), rect)
		for _, r := range glyphs {
			b = append(b, bU16(uint16(r))...)
		}
		return epdRec(EmfPlusRecordTypeDrawString, flags, b)
	}

	// Guards.
	if dev := epdPlay(t, drawStr(0, 0, 0, 0, nil, "")); len(dev.plusTexts) != 0 {
		t.Fatalf("short nil drew %#v", dev.plusTexts)
	}
	if dev := epdPlay(t, drawStr(0, 0, 0, 0, rectFData(0, 0, 1, 0)[:12], "")); len(dev.plusTexts) != 0 {
		t.Fatalf("short 24B drew %#v", dev.plusTexts)
	}
	if dev := epdPlay(t, drawStr(plusFlagS, 0xFF112233, 0, 9, rectFData(0, 0, 1, 1), "")); len(dev.plusTexts) != 0 {
		t.Fatalf("guard1 drew %#v", dev.plusTexts)
	}
	if dev := epdPlay(t, drawStr(plusFlagS, 0xFF112233, 0, 8, rectFData(0, 0, 1, 1), "")); len(dev.plusTexts) != 0 {
		t.Fatalf("guard2 drew %#v", dev.plusTexts)
	}

	// Empty string.
	devEmpty := epdPlay(t, drawStr(plusFlagS, 0xFF112233, 0, 0, rectFData(1, 2, 3, 4), ""))
	if len(devEmpty.plusTexts) != 1 || devEmpty.plusTexts[0] != "" {
		t.Fatalf("texts = %#v", devEmpty.plusTexts)
	}
	if devEmpty.lastFont == nil || devEmpty.lastFont.emSize != 12 || devEmpty.lastFont.family != "Microsoft YaHei" {
		t.Fatalf("font = %#v", devEmpty.lastFont)
	}
	if devEmpty.lastFormat != nil {
		t.Fatalf("format = %#v, want nil", devEmpty.lastFormat)
	}
	if !epdRectNear(devEmpty.lastLayout, 1, 2, 3, 4) {
		t.Fatalf("layout = %#v", devEmpty.lastLayout)
	}
	if devEmpty.lastBrush == nil || devEmpty.lastBrush.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("brush = %#v", devEmpty.lastBrush)
	}

	// Non-empty string.
	devStr := epdPlay(t, drawStr(plusFlagS, 0xFF112233, 0, 2, rectFData(1, 2, 3, 4), "AB"))
	if len(devStr.plusTexts) != 1 || devStr.plusTexts[0] != "AB" {
		t.Fatalf("texts = %#v", devStr.plusTexts)
	}
	if !epdRectNear(devStr.lastLayout, 1, 2, 3, 4) {
		t.Fatalf("layout = %#v", devStr.lastLayout)
	}

	// Font and string format objects hit.
	fontRec := plusObjectRec(1, plusObjFont, 0, bPad4(plusFontObjectData(18, plusUnitPoint, 0, "Ab")))
	fmtRec := plusObjectRec(2, plusObjStringFormat, 0, plusStringFormatData())
	devObj := epdPlay(t, fontRec, fmtRec,
		drawStr(plusFlagS|1, 0xFF112233, 2, 2, rectFData(1, 2, 3, 4), "AB"))
	if devObj.lastFont == nil || devObj.lastFont.emSize != 18 || devObj.lastFont.family != "Ab" {
		t.Fatalf("font = %#v", devObj.lastFont)
	}
	if devObj.lastFormat == nil {
		t.Fatal("format = nil, want object")
	}
	if devObj.lastBrush == nil || devObj.lastBrush.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("brush = %#v", devObj.lastBrush)
	}

	// Non-matching objects (font id points at a brush, format id at a pen).
	penRec := plusObjectRec(2, plusObjPen, 0, bPad4(plusPenData(0, plusUnitPixel, 3, 0xFF0000FF)))
	devMiss := epdPlay(t, solidBrushRec(1, 0xFF112233), penRec,
		drawStr(plusFlagS|1, 0xFF112233, 2, 0, rectFData(1, 2, 3, 4), ""))
	if devMiss.lastFont == nil || devMiss.lastFont.emSize != 12 || devMiss.lastFont.family != "Microsoft YaHei" {
		t.Fatalf("font = %#v", devMiss.lastFont)
	}
	if devMiss.lastFormat != nil {
		t.Fatalf("format = %#v, want nil", devMiss.lastFormat)
	}

	// GDI device: no canvas.
	gdi := &epGdiDevice{}
	epdPlayOn(t, gdi, drawStr(plusFlagS, 0xFF112233, 0, 0, rectFData(1, 2, 3, 4), ""))

	// DrawDriverString guards.
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS, nil)); len(dev.plusTexts) != 0 {
		t.Fatalf("short nil drew %#v", dev.plusTexts)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		bCat(bU32(0), bU32(0), bU32(0)))); len(dev.plusTexts) != 0 {
		t.Fatalf("short 12B drew %#v", dev.plusTexts)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		bCat(bU32(0), bU32(0), bU32(0), bU32(0xFFFFFFFF)))); len(dev.plusTexts) != 0 {
		t.Fatalf("bad glyph count drew %#v", dev.plusTexts)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		bCat(bU32(0xFF112233), bU32(0), bU32(0), bU32(0)))); len(dev.plusTexts) != 0 {
		t.Fatalf("zero glyph count drew %#v", dev.plusTexts)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		bCat(bU32(0), bU32(0), bU32(0), bU32(2), bU16('A'), bU16('B')))); len(dev.plusTexts) != 0 {
		t.Fatalf("truncated positions drew %#v", dev.plusTexts)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		epdDriverData(0, 1, "AB", [][2]float32{{10, 20}, {30, 40}}, nil))); len(dev.plusTexts) != 0 {
		t.Fatalf("truncated matrix drew %#v", dev.plusTexts)
	}

	// Normal driver string.
	posAB := [][2]float32{{10, 20}, {30, 40}}
	devDrv := epdPlay(t, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		epdDriverData(0xFF010203, 0, "AB", posAB, nil)))
	if len(devDrv.plusTexts) != 1 || devDrv.plusTexts[0] != "AB" {
		t.Fatalf("texts = %#v", devDrv.plusTexts)
	}
	if devDrv.lastFont == nil || devDrv.lastFont.emSize != 12 || devDrv.lastFont.family != "Microsoft YaHei" {
		t.Fatalf("font = %#v", devDrv.lastFont)
	}
	if devDrv.lastFormat != nil {
		t.Fatalf("format = %#v, want nil", devDrv.lastFormat)
	}
	if !epdRectNear(devDrv.lastLayout, 10, 20, 1e9, 18) {
		t.Fatalf("layout = %#v, want (10,20,1e9,18)", devDrv.lastLayout)
	}
	if devDrv.lastBrush == nil || devDrv.lastBrush.solid != (color.RGBA{R: 1, G: 2, B: 3, A: 255}) {
		t.Fatalf("brush = %#v", devDrv.lastBrush)
	}

	// Identity matrix present.
	ident := plusIdent()
	devIdent := epdPlay(t, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		epdDriverData(0xFF010203, 1, "AB", posAB, &ident)))
	if !epdRectNear(devIdent.lastLayout, 10, 20, 1e9, 18) || devIdent.lastFont.emSize != 12 {
		t.Fatalf("layout = %#v font = %#v", devIdent.lastLayout, devIdent.lastFont)
	}

	// Scale matrix scales the origin and font size.
	scale2 := plusScale(2, 2)
	devScale := epdPlay(t, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		epdDriverData(0xFF010203, 1, "AB", posAB, &scale2)))
	if !epdRectNear(devScale.lastLayout, 20, 40, 1e9, 36) {
		t.Fatalf("layout = %#v, want (20,40,1e9,36)", devScale.lastLayout)
	}
	if devScale.lastFont == nil || devScale.lastFont.emSize != 24 {
		t.Fatalf("font = %#v", devScale.lastFont)
	}

	// Zero matrix does not scale.
	zero := plusMatrix{}
	devZero := epdPlay(t, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		epdDriverData(0xFF010203, 1, "AB", posAB, &zero)))
	if !epdRectNear(devZero.lastLayout, 0, 0, 1e9, 18) {
		t.Fatalf("layout = %#v, want (0,0,1e9,18)", devZero.lastLayout)
	}
	if devZero.lastFont == nil || devZero.lastFont.emSize != 12 {
		t.Fatalf("font = %#v", devZero.lastFont)
	}

	// Font object and matrix scale.
	devFont := epdPlay(t, fontRec, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS|1,
		epdDriverData(0xFF010203, 0, "AB", posAB, nil)))
	if devFont.lastFont == nil || devFont.lastFont.emSize != 18 || devFont.lastFont.family != "Ab" {
		t.Fatalf("font = %#v", devFont.lastFont)
	}
	if !epdRectNear(devFont.lastLayout, 10, 20, 1e9, 27) {
		t.Fatalf("layout = %#v, want (10,20,1e9,27)", devFont.lastLayout)
	}
	devFontScale := epdPlay(t, fontRec, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS|1,
		epdDriverData(0xFF010203, 1, "AB", posAB, &scale2)))
	if devFontScale.lastFont == nil || devFontScale.lastFont.emSize != 36 {
		t.Fatalf("font = %#v", devFontScale.lastFont)
	}
	if !epdRectNear(devFontScale.lastLayout, 20, 40, 1e9, 54) {
		t.Fatalf("layout = %#v, want (20,40,1e9,54)", devFontScale.lastLayout)
	}

	// Font id pointing at a non-font object falls back to the default font.
	devFontMiss := epdPlay(t, solidBrushRec(1, 0xFF112233), epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS|1,
		epdDriverData(0xFF010203, 0, "AB", posAB, nil)))
	if devFontMiss.lastFont == nil || devFontMiss.lastFont.emSize != 12 || devFontMiss.lastFont.family != "Microsoft YaHei" {
		t.Fatalf("font = %#v", devFontMiss.lastFont)
	}

	// MatrixPresent other than 1 is ignored.
	devM2 := epdPlay(t, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		epdDriverData(0xFF010203, 2, "AB", posAB, nil)))
	if !epdRectNear(devM2.lastLayout, 10, 20, 1e9, 18) {
		t.Fatalf("layout = %#v, want (10,20,1e9,18)", devM2.lastLayout)
	}

	// GDI device: no canvas.
	epdPlayOn(t, gdi, epdRec(EmfPlusRecordTypeDrawDriverString, plusFlagS,
		epdDriverData(0xFF010203, 0, "AB", posAB, nil)))
}

func TestPlayPlusDrawCanvasAndHelpers(t *testing.T) {
	if epDirect(&epGdiDevice{}).plusCanvas() != nil {
		t.Fatal("epGdiDevice should not implement plusCanvas")
	}
	if epDirect(&recDevice{}).plusCanvas() == nil {
		t.Fatal("recDevice should implement plusCanvas")
	}

	ePS := epDirect(&recDevice{})
	if got := ePS.plusPixelScale(); got != 1 {
		t.Fatalf("plusPixelScale = %v, want 1", got)
	}
	ePS.dc.pixelScale = 0.5
	if got := ePS.plusPixelScale(); got != 1 {
		t.Fatalf("plusPixelScale(0.5) = %v, want 1", got)
	}
	ePS.dc.pixelScale = 2
	if got := ePS.plusPixelScale(); got != 2 {
		t.Fatalf("plusPixelScale(2) = %v, want 2", got)
	}

	eClip := epDirect(&recDevice{})
	eClip.plus.clip = clipShape([][]plusPt{{{0, 0}, {10, 0}, {10, 10}, {0, 10}}}, false)
	if eClip.plusDevClip() != eClip.plus.clip {
		t.Fatal("identity scale should return original clip")
	}
	eClip.dc.pixelScale = 2
	sc := eClip.plusDevClip()
	if sc == eClip.plus.clip {
		t.Fatal("scaled clip should be a new node")
	}
	x0, y0, x1, y1, ok := sc.bounds()
	if !ok || !epdNear(x0, 0) || !epdNear(y0, 0) || !epdNear(x1, 20) || !epdNear(y1, 20) {
		t.Fatalf("scaled clip bounds = (%v,%v,%v,%v,%v)", x0, y0, x1, y1, ok)
	}

	eRect := epDirect(&recDevice{})
	if r := eRect.plusDevRect(plusRectF{10, 20, 30, 40}); !epdRectNear(r, 10, 20, 30, 40) {
		t.Fatalf("plusDevRect identity = %#v", r)
	}
	eRect.dc.pixelScale = 2
	if r := eRect.plusDevRect(plusRectF{10, 20, 30, 40}); !epdRectNear(r, 20, 40, 60, 80) {
		t.Fatalf("plusDevRect scaled = %#v", r)
	}
	if r := eRect.plusDevRect(plusRectF{40, 60, -30, -40}); !epdRectNear(r, 20, 40, 60, 80) {
		t.Fatalf("plusDevRect normalized = %#v", r)
	}
	eRect.plus.world = plusTranslate(100, 200)
	if r := eRect.plusDevRect(plusRectF{10, 20, 30, 40}); !epdRectNear(r, 220, 440, 60, 80) {
		t.Fatalf("plusDevRect translated = %#v", r)
	}

	eDev := epDirect(&recDevice{})
	eDev.plus.world = plusTranslate(100, 200)
	eDev.dc.pixelScale = 2
	polys := eDev.plusDevPolys([][]plusPt{{{1, 2}, {3, 4}}})
	if len(polys) != 1 || len(polys[0]) != 2 || !epdPtNear(polys[0][0], 202, 404) || !epdPtNear(polys[0][1], 206, 408) {
		t.Fatalf("plusDevPolys = %#v", polys)
	}
	segs := eDev.plusDevSegs([]plusCurve{{start: plusPt{1, 2}, c1: plusPt{3, 4}, c2: plusPt{5, 6}, end: plusPt{7, 8}, isCurve: true}})
	if len(segs) != 1 || !segs[0].isCurve || !epdPtNear(segs[0].start, 202, 404) ||
		!epdPtNear(segs[0].c1, 206, 408) || !epdPtNear(segs[0].c2, 210, 412) || !epdPtNear(segs[0].end, 214, 416) {
		t.Fatalf("plusDevSegs = %#v", segs)
	}

	// plusPointsAt guards.
	if pts, _ := eDev.plusPointsAt(0, nil, 0, 1<<21); pts != nil {
		t.Fatalf("plusPointsAt big count = %#v", pts)
	}
	if pts, _ := eDev.plusPointsAt(0, nil, 0, -1); pts != nil {
		t.Fatalf("plusPointsAt negative count = %#v", pts)
	}

	// GDI fallback of fillPlus and strokePlus (via direct EMF).
	gdi := &epGdiDevice{}
	eGDI := epDirect(gdi)
	eGDI.fillPlus([][]plusPt{{{1, 2}, {3, 4}}, {{5, 6}, {7, 8}, {9, 10}}}, false, &plusBrush{})
	if len(gdi.fills) != 1 || len(gdi.fills[0]) != 3 {
		t.Fatalf("gdi fills = %#v", gdi.fills)
	}
	for i, want := range []PointL{{5, 6}, {7, 8}, {9, 10}} {
		if gdi.fills[0][i] != want {
			t.Fatalf("gdi fill[%d] = %#v, want %#v", i, gdi.fills[0][i], want)
		}
	}
	eGDI.strokePlus(nil, &plusPen{})
	if len(gdi.strokes) != 0 {
		t.Fatalf("gdi strokes = %#v", gdi.strokes)
	}
	eGDI.strokePlus([]plusCurve{{start: plusPt{1.2, 2.7}, end: plusPt{3.4, 4.4}}}, &plusPen{})
	if len(gdi.strokes) != 1 || len(gdi.strokes[0]) != 2 {
		t.Fatalf("gdi strokes = %#v", gdi.strokes)
	}
	if gdi.strokes[0][0] != (PointL{1, 3}) || gdi.strokes[0][1] != (PointL{3, 4}) {
		t.Fatalf("gdi stroke points = %#v", gdi.strokes[0])
	}

	// Canvas fillPlus and strokePlus with clip / matrix passthrough.
	devFill := &recDevice{}
	eFill := epDirect(devFill)
	eFill.fillPlus([][]plusPt{{{1, 2}, {3, 4}, {5, 6}}}, true, &plusBrush{kind: plusBrushSolid})
	if len(devFill.plusFills) != 1 || len(devFill.plusFills[0][0]) != 3 {
		t.Fatalf("canvas fills = %#v", devFill.plusFills)
	}
	if !devFill.plusFillEvenOdd[0] {
		t.Fatal("canvas evenOdd = false, want true")
	}
	if devFill.lastBrush == nil || devFill.lastBrush.kind != plusBrushSolid {
		t.Fatalf("canvas brush = %#v", devFill.lastBrush)
	}
	if devFill.lastClip != eFill.plus.clip || len(devFill.plusClipArgs) != 1 {
		t.Fatalf("canvas clip = %#v, want %#v", devFill.lastClip, eFill.plus.clip)
	}

	devStroke := &recDevice{}
	eStroke := epDirect(devStroke)
	eStroke.plus.world = plusTranslate(10, 20)
	pen := &plusPen{width: 2}
	eStroke.strokePlus([]plusCurve{{start: plusPt{1, 2}, c1: plusPt{3, 4}, c2: plusPt{5, 6}, end: plusPt{7, 8}, isCurve: true}}, pen)
	if len(devStroke.plusStrokes) != 1 || len(devStroke.plusStrokes[0]) != 1 {
		t.Fatalf("canvas strokes = %#v", devStroke.plusStrokes)
	}
	cs := devStroke.plusStrokes[0][0]
	if !cs.isCurve || !epdPtNear(cs.start, 11, 22) || !epdPtNear(cs.c1, 13, 24) ||
		!epdPtNear(cs.c2, 15, 26) || !epdPtNear(cs.end, 17, 28) {
		t.Fatalf("canvas seg = %#v", cs)
	}
	if devStroke.plusStrokePens[0] != pen {
		t.Fatalf("canvas pen = %#v", devStroke.plusStrokePens[0])
	}
	if devStroke.matrices[0] != eStroke.plus.matrix() {
		t.Fatalf("canvas matrix = %#v, want %#v", devStroke.matrices[0], eStroke.plus.matrix())
	}
	if devStroke.lastClip != eStroke.plus.clip {
		t.Fatalf("canvas stroke clip = %#v, want %#v", devStroke.lastClip, eStroke.plus.clip)
	}

	// Object lookup helpers.
	devLookup := &recDevice{}
	eLookup, err := playPlus(t, devLookup, epdPathObjects()...)
	if err != nil {
		t.Fatalf("play: %v", err)
	}
	if br := eLookup.plusBrushFor(0, 1); br == nil || br.kind != plusBrushSolid ||
		br.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("plusBrushFor hit = %#v", br)
	}
	if br := eLookup.plusColorBrush(0, 1); br == nil || br.solid != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("plusColorBrush object = %#v", br)
	}
	if br := eLookup.plusBrushFor(0, 5); br == nil || br.solid != (color.RGBA{}) {
		t.Fatalf("plusBrushFor non-brush = %#v", br)
	}
	if br := eLookup.plusBrushFor(0, 9); br == nil || br.solid != (color.RGBA{}) {
		t.Fatalf("plusBrushFor missing = %#v", br)
	}
	if br := eLookup.plusColorBrush(0, 9); br == nil || br.solid != (color.RGBA{}) {
		t.Fatalf("plusColorBrush missing = %#v", br)
	}
	if pn := eLookup.plusPenFor(2); pn == nil || pn.width != 3 {
		t.Fatalf("plusPenFor hit = %#v", pn)
	}
	if pn := eLookup.plusPenFor(5); pn == nil || pn.width != 1 {
		t.Fatalf("plusPenFor non-pen = %#v", pn)
	}
	if pn := eLookup.plusPenFor(9); pn == nil || pn.width != 1 {
		t.Fatalf("plusPenFor missing = %#v", pn)
	}
	if p := eLookup.plusPathFor(3); p == nil {
		t.Fatal("plusPathFor hit = nil")
	}
	if p := eLookup.plusPathFor(5); p != nil {
		t.Fatalf("plusPathFor non-path = %#v", p)
	}
	if p := eLookup.plusPathFor(9); p != nil {
		t.Fatalf("plusPathFor missing = %#v", p)
	}
	if im := eLookup.plusImageFor(4); im == nil || im.img == nil {
		t.Fatalf("plusImageFor hit = %#v", im)
	}
	if im := eLookup.plusImageFor(5); im != nil {
		t.Fatalf("plusImageFor non-image = %#v", im)
	}

	// plusClear: short payload, direct canvas call and record dispatch.
	eClear := epDirect(&recDevice{})
	eClear.plusClear(nil)
	eClear.plusClear([]byte{1, 2, 3})
	if clears := eClear.dev.(*recDevice).plusClears; len(clears) != 0 {
		t.Fatalf("short clear = %#v", clears)
	}
	eClear.plusClear([]byte{1, 2, 3, 4})
	clears := eClear.dev.(*recDevice).plusClears
	if len(clears) != 1 || clears[0] != (color.RGBA{R: 3, G: 2, B: 1, A: 4}) {
		t.Fatalf("clear = %#v", clears)
	}
	devRecClear := epdPlay(t, epdRec(EmfPlusRecordTypeClear, 0, bU32(0xFF112233)))
	if len(devRecClear.plusClears) != 1 ||
		devRecClear.plusClears[0] != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("record clear = %#v", devRecClear.plusClears)
	}
	devRecClearShort := epdPlay(t, epdRec(EmfPlusRecordTypeClear, 0, nil))
	if len(devRecClearShort.plusClears) != 0 {
		t.Fatalf("short record clear = %#v", devRecClearShort.plusClears)
	}

	// Pure helpers.
	if got := cardinalSpline([]plusPt{{1, 2}}, 0, true); len(got) != 1 || got[0] != (plusPt{1, 2}) {
		t.Fatalf("cardinalSpline single = %#v", got)
	}
	if got := ellipsePlusPoly(plusRectF{0, 0, 4, 4}, 4); len(got) != 9 {
		t.Fatalf("ellipsePlusPoly segs=4 = %d, want 9", len(got))
	}
	if imageFromPlus(nil) != nil {
		t.Fatal("imageFromPlus(nil) != nil")
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	if imageFromPlus(&plusImage{img: img}) != img {
		t.Fatal("imageFromPlus should return the underlying image")
	}
}

func TestPlayPlusDrawLinesAndCurveGuards(t *testing.T) {
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawLines, 0, nil)); len(dev.plusStrokes) != 0 {
		t.Fatalf("short payload drew %#v", dev.plusStrokes)
	}
	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawLines, 0, bCat(bU32(1), bF32(0)))); len(dev.plusStrokes) != 0 {
		t.Fatalf("one point drew %#v", dev.plusStrokes)
	}
	closed := epdPlay(t, epdRec(EmfPlusRecordTypeDrawLines, plusFlagL,
		bCat(bU32(2), pointBytes([2]float32{0, 0}, [2]float32{10, 0}))))
	if len(closed.plusStrokes) != 1 || len(closed.plusStrokes[0]) != 2 {
		t.Fatalf("closed lines segs = %#v", closed.plusStrokes)
	}
	segs := closed.plusStrokes[0]
	if !epdPtNear(segs[1].start, 10, 0) || !epdPtNear(segs[1].end, 0, 0) {
		t.Fatalf("closing segment = %#v", segs[1])
	}

	if dev := epdPlay(t, epdRec(EmfPlusRecordTypeDrawCurve, 0, bCat(bF32(0), bU32(0)))); len(dev.plusStrokes) != 0 {
		t.Fatalf("short curve payload drew %#v", dev.plusStrokes)
	}
}
