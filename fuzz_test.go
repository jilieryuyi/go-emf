package emf

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// fuzzLimits keeps malformed-input fuzzing fast and allocation-bounded.
func fuzzLimits() Limits {
	return Limits{
		MaxRecords:        64,
		MaxRecordBytes:    8192,
		MaxObjects:        16,
		MaxPoints:         256,
		MaxPathPoints:     256,
		MaxRegionRects:    256,
		MaxImagePixels:    1 << 16,
		MaxImageBytes:     1 << 20,
		MaxStringLen:      256,
		MaxDescriptionLen: 64,
		MaxEMFPlusRecords: 64,
		MaxEMFPlusObjects: 16,
	}
}

func fuzzParseOpts(strict bool) ParseOptions {
	return ParseOptions{
		Limits:            fuzzLimits(),
		Strict:            strict,
		AllowTrailing:     !strict,
		UnsupportedPolicy: UnsupportedIgnored,
	}
}

// exerciseEMF runs every entry point over candidate input; none may panic.
func exerciseEMF(data []byte) {
	_ = IsEMF(data)
	_ = ContainsEMFPlus(data)
	_ = Validate(data, fuzzParseOpts(true))
	_, _ = Inspect(data)
	_, _ = Records(data)
	_ = Iterate(data, func(RecordInfo, []byte) error { return nil })

	for _, strict := range []bool{true, false} {
		e, err := ParseWithOptions(data, &emptyDevice{}, fuzzParseOpts(strict))
		if err != nil {
			continue
		}
		_ = e.Diagnostics()
		_, _ = e.OutputSize(64, 64)
		_ = e.Bounds()
		_ = e.Header()
		_ = e.HeaderDeviceSize()
		_ = e.DeviceContext()
		_, _ = e.TransformPoint(PointL{X: 3, Y: 4})
		_ = e.Play()
		// A second Play must be safe and deterministic.
		_ = e.Play()
	}

	_ = ExtractLargestBitmap(data)
	_ = DIBImage(data)
}

// FuzzIsEMFAndValidate fuzzes header and complete-stream parsing.
func FuzzIsEMFAndValidate(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("not an emf"))
	f.Add(buildEMF())
	f.Add(benchPolygonEMF(2))
	f.Add(buildEMFPlus(plusRec(EmfPlusRecordTypeFillRects, 0,
		bCat(bU32(0), bU32(1), bF32(0), bF32(0), bF32(5), bF32(5)))))
	f.Add(commentRec(plusStream(plusHeaderRec())))

	// Complete clip streams with real RegionData: region combination,
	// rectangular clipping, metaregion adoption, unsupported path clipping,
	// and DC save/restore interactions.
	clipRects := encodeTestRegion([]RectL{{Left: 8, Top: 0, Right: 12, Bottom: 4}, {Left: 0, Top: 0, Right: 4, Bottom: 4}})
	clipBand := encodeTestRegion([]RectL{{Left: 0, Top: 0, Right: 12, Bottom: 8}})
	clipOverlap := encodeTestRegion([]RectL{{Left: 4, Top: 4, Right: 16, Bottom: 10}})
	clipEmpty := encodeTestRegion(nil)
	clipCopy := func(data []byte) []byte {
		return clipExtSelect(data, uint32(RgnCopy), uint32(len(data)), 0)
	}
	f.Add(buildEMF(
		clipCopy(clipRects),
		clipExtSelect(clipOverlap, uint32(RgnAnd), uint32(len(clipOverlap)), 0),
		clipExtSelect(clipOverlap, uint32(RgnOr), uint32(len(clipOverlap)), 0),
		clipExtSelect(clipOverlap, uint32(RgnXor), uint32(len(clipOverlap)), 0),
		clipExtSelect(clipOverlap, uint32(RgnDiff), uint32(len(clipOverlap)), 0),
		clipCopy(clipEmpty),
		clipExtSelect(nil, uint32(RgnCopy), 0, 0),
	))
	f.Add(buildEMF(
		clipCopy(clipBand),
		clipRectRec(EMR_INTERSECTCLIPRECT, RectL{Left: 2, Top: 1, Right: 11, Bottom: 9}),
		clipOffsetRec(-3, 7),
		clipRectRec(EMR_EXCLUDECLIPRECT, RectL{Left: 4, Top: 5, Right: 8, Bottom: 9}),
		clipSetMetargnRec(),
		clipCopy(clipBand),
		clipSelectPathRec(uint32(RgnCopy)),
		clipRecordExact(EMR_SAVEDC, nil),
		clipOffsetRec(9, -2),
		clipRectRec(EMR_EXCLUDECLIPRECT, RectL{Left: 1, Top: 1, Right: 3, Bottom: 4}),
		clipRestoreRec(-1),
		clipSetMetargnRec(),
	))

	// Complete region streams exercise explicit/current brushes, all four draw
	// records, canonical multi-rectangle geometry, and brush/ROP state.
	regionA := encodeTestRegion([]RectL{{Left: -2, Top: 1, Right: 3, Bottom: 4}, {Left: 3, Top: 1, Right: 6, Bottom: 3}, {Left: 5, Top: 4, Right: 9, Bottom: 6}})
	regionRing := encodeTestRegion([]RectL{{Left: 0, Top: 0, Right: 8, Bottom: 1}, {Left: 0, Top: 1, Right: 1, Bottom: 6}, {Left: 7, Top: 1, Right: 8, Bottom: 6}, {Left: 0, Top: 6, Right: 8, Bottom: 7}})
	regionEmpty := encodeTestRegion(nil)
	rows := [][][3]byte{{{190, 30, 40}, {21, 180, 69}, {17, 41, 203}}, {{220, 210, 23}, {90, 27, 177}, {37, 99, 151}}}
	f.Add(buildEMF(
		regionCreateBrushWire(41, BS_SOLID, 251, 33, 90),
		regionCreateBrushWire(42, BS_HATCHED, 12, 200, 127),
		crdBrushPatternRecord(43, rows, true),
		crdSelect(41),
		crdBrushOrg(-4, 3),
		// Inverted record Bounds with non-empty canonical RegionData is rejected
		// by local policy; it must not reach drawing.
		regionRecord(EMR_FILLRGN, RectL{-91, 67, 5, -8}, 41, 0, 0, regionA),
		regionRecordAuto(EMR_FRAMERGN, 43, 2, -1, regionRing),
		regionRecordAuto(EMR_INVERTRGN, 0, 0, 0, regionA),
		regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, regionA),
		regionRecord(EMR_FILLRGN, RectL{}, stockObjectFlag|4, 0, 0, regionEmpty),
	))
	f.Add(buildEMF(
		crdSelect(0x80000002),
		crdROP2(R2_XORPEN),
		regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, regionRing),
		regionRecordAuto(EMR_FRAMERGN, stockObjectFlag|5, 1, 1, regionRing),
		regionRecord(EMR_INVERTRGN, RectL{-4, -4, 4, 4}, 99, 1, 1, regionEmpty),
	))

	// Truncated prefixes and byte-mutated headers of a valid file.
	seed := buildEMF(emfRec(EMR_RECTANGLE, make([]byte, 16)))
	for i := 0; i < len(seed); i += 7 {
		f.Add(seed[:i])
	}
	hdr := buildEMF()
	for i := 0; i < 88 && i < len(hdr); i += 5 {
		mut := append([]byte(nil), hdr...)
		mut[i] ^= 0xFF
		f.Add(mut)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		exerciseEMF(data)
	})
}

// FuzzRecordStream fuzzes a single arbitrary record inside a valid envelope.
func FuzzRecordStream(f *testing.F) {
	f.Add(uint32(EMR_RECTANGLE), []byte{1, 2, 3, 4, 5, 6, 7, 8})
	f.Add(uint32(EMR_POLYGON), make([]byte, 24))
	f.Add(uint32(EMR_COMMENT), make([]byte, 16))
	f.Add(uint32(EMR_EXTTEXTOUTA), make([]byte, 80))
	f.Add(uint32(EMR_BITBLT), make([]byte, 120))
	f.Add(uint32(EMR_GRADIENTFILL), make([]byte, 64))
	f.Add(uint32(EMR_EXTCREATEPEN), make([]byte, 48))
	extPenPayload := func(f extPenFields) []byte {
		rec := f.bytes()
		return append([]byte(nil), rec[8:]...)
	}
	// Valid geometric USERSTYLE with fractional/odd entries, plus a valid
	// cosmetic DIB pattern that exercises optional texture decoding.
	userStyle := extPenPayload(extPenFields{
		ih: 1, style: PS_USERSTYLE | PS_GEOMETRIC | PS_ENDCAP_SQUARE | PS_JOIN_BEVEL,
		width: 4, brushStyle: BS_SOLID, colorR: 255, hatch: HS_SOLIDCLR,
		styleEntries: []uint32{6, 2, 3},
	})
	f.Add(uint32(EMR_EXTCREATEPEN), userStyle)
	dibBMI := bCat(bih(2, 2, 32, biBitfields, 0), bU32(0xFF0000), bU32(0xFF00), bU32(0xFF))
	dibBits := bCat(bU32(0x00112233), bU32(0x00445566), bU32(0x00778899), bU32(0x00AABBCC))
	dibPen := extPenDIBRecord(PS_SOLID|PS_COSMETIC, BS_DIBPATTERN, uint32(DibRGBColors), dibBMI, dibBits)
	f.Add(uint32(EMR_EXTCREATEPEN), append([]byte(nil), dibPen[8:]...))
	// Declared entry counts beyond the record, DIB ranges outside it, and
	// boundary styles must diagnose or saturate without panics.
	truncatedEntries := append([]byte(nil), userStyle...)
	binary.LittleEndian.PutUint32(truncatedEntries[40:], 0xFFFFFFFF)
	f.Add(uint32(EMR_EXTCREATEPEN), truncatedEntries)
	f.Add(uint32(EMR_EXTCREATEPEN), extPenPayload(extPenFields{
		ih: 2, style: PS_SOLID | PS_GEOMETRIC, width: 0, brushStyle: BS_HATCHED,
		offBmi: 52, cbBmi: 16, offBits: 60, cbBits: 64, hatch: HS_DITHEREDBKCLR,
	}))
	f.Add(uint32(EMR_EXTCREATEPEN), extPenPayload(extPenFields{
		ih: 3, style: PS_NULL | PS_COSMETIC, width: 1, brushStyle: BS_NULL, colorReserved: 0xFF,
		styleEntries: []uint32{0}, extra: []byte{0xFF, 0xFF, 0xFF, 0xFF},
	}))
	f.Add(uint32(EMR_EXTCREATEPEN), extPenPayload(extPenFields{
		ih: 4, style: PS_ALTERNATE | PS_GEOMETRIC, width: 0xFFFFFFFF, brushStyle: BS_HATCHED,
		hatch: HS_DITHEREDCLR, styleEntries: []uint32{0, 1, 0, 0xFFFFFFFF},
	}))
	// Valid clip records exercise exact wire layouts and RegionData parsing.
	clipRects := encodeTestRegion([]RectL{{Left: 8, Top: 0, Right: 12, Bottom: 4}, {Left: 0, Top: 0, Right: 4, Bottom: 4}, {Left: 2, Top: 6, Right: 6, Bottom: 9}})
	f.Add(uint32(EMR_EXTSELECTCLIPRGN), clipExtSelect(clipRects, uint32(RgnCopy), uint32(len(clipRects)), 0)[8:])
	f.Add(uint32(EMR_EXTSELECTCLIPRGN), clipExtSelect(nil, uint32(RgnCopy), 0, 0)[8:])
	f.Add(uint32(EMR_INTERSECTCLIPRECT), rectBody(RectL{Left: 1, Top: 2, Right: 9, Bottom: 7}))
	f.Add(uint32(EMR_EXCLUDECLIPRECT), rectBody(RectL{Left: 3, Top: 1, Right: 6, Bottom: 8}))
	f.Add(uint32(EMR_OFFSETCLIPRGN), bCat(bI32(-5), bI32(11)))
	f.Add(uint32(EMR_SETMETARGN), []byte{})
	f.Add(uint32(EMR_SAVEDC), []byte{})
	f.Add(uint32(EMR_RESTOREDC), bI32(-1))
	f.Add(uint32(EMR_SELECTCLIPPATH), bU32(uint32(RgnCopy)))
	// Real region records cover valid brushes and geometry plus malformed bounds
	// and lengths that must diagnose without drawing. Positive seeds use an
	// automatically derived positive-area record-Bounds box for the wire RegionData;
	// malformed payload, thickness and explicit record-Bounds cases remain separate negatives.
	regionA := []byte(encodeTestRegion([]RectL{{Left: 1, Top: 1, Right: 7, Bottom: 4}, {Left: 7, Top: 1, Right: 10, Bottom: 6}, {Left: -3, Top: -2, Right: -1, Bottom: 2}}))
	regionRing := []byte(encodeTestRegion([]RectL{{Left: 0, Top: 0, Right: 8, Bottom: 1}, {Left: 0, Top: 1, Right: 1, Bottom: 6}, {Left: 7, Top: 1, Right: 8, Bottom: 6}, {Left: 0, Top: 6, Right: 8, Bottom: 7}}))
	f.Add(uint32(EMR_FILLRGN), regionRecordAuto(EMR_FILLRGN, stockObjectFlag|4, 0, 0, regionA)[8:])
	f.Add(uint32(EMR_FRAMERGN), regionRecordAuto(EMR_FRAMERGN, stockObjectFlag|4, -2, 1, regionRing)[8:])
	f.Add(uint32(EMR_FRAMERGN), regionRecordAuto(EMR_FRAMERGN, stockObjectFlag|4, 1, 1, encodeTestRegion(nil))[8:])
	f.Add(uint32(EMR_INVERTRGN), regionRecordAuto(EMR_INVERTRGN, 0, 0, 0, regionA)[8:])
	f.Add(uint32(EMR_PAINTRGN), regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, regionRing)[8:])
	overlap := encodeTestRegion([]RectL{{Left: 0, Top: 0, Right: 4, Bottom: 4}, {Left: 3, Top: 3, Right: 6, Bottom: 6}})
	// A positive-area record Bounds keeps this negative focused on overlapping payload rectangles.
	f.Add(uint32(EMR_FILLRGN), regionRecord(EMR_FILLRGN, RectL{0, 0, 6, 6}, stockObjectFlag|4, 0, 0, overlap)[8:])
	nonTight := append([]byte(nil), regionA...)
	binary.LittleEndian.PutUint32(nonTight[16:], uint32(0xFFFFFF9D))
	// Record Bounds is positive-area; the RegionDataHeader mismatch is the error under test (the record still reaches the region decoder).
	f.Add(uint32(EMR_PAINTRGN), regionRecord(EMR_PAINTRGN, RectL{-3, -2, 10, 6}, 0, 0, 0, nonTight)[8:])
	truncated := regionRecord(EMR_INVERTRGN, RectL{-3, -2, 10, 6}, 0, 0, 0, regionA)
	f.Add(uint32(EMR_INVERTRGN), truncated[:len(truncated)-3][8:])
	f.Add(uint32(EMR_FRAMERGN), regionRecord(EMR_FRAMERGN, RectL{0, 0, 8, 7}, stockObjectFlag|4, math.MinInt32, 1, regionRing)[8:])
	// Positive-area loose boxes with negative coordinates remain valid for all four types;
	// empty sources accept arbitrary record Bounds and thickness fields.
	looseA := RectL{-100, -90, 120, 110}
	looseRing := RectL{-50, -60, 70, 80}
	for _, rec := range [][]byte{
		regionRecord(EMR_FILLRGN, looseA, stockObjectFlag|4, 0, 0, regionA),
		regionRecord(EMR_FRAMERGN, looseRing, stockObjectFlag|4, 2, -1, regionRing),
		regionRecord(EMR_INVERTRGN, looseA, 0, 0, 0, regionA),
		regionRecord(EMR_PAINTRGN, looseA, 0, 0, 0, regionA),
	} {
		f.Add(binary.LittleEndian.Uint32(rec[0:4]), rec[8:])
	}
	// Non-empty sources require positive-area record Bounds only; GDI writes
	// device-space bounds that may be smaller or shifted relative to RegionData.
	// Degenerate boxes get a sample per side and direction; smaller enclosing
	// boxes stay valid and are drawn from the canonical geometry.
	for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
		for _, bounds := range []RectL{
			{}, {0, 0, 0, 6}, {-3, 1, 10, 1}, {-4, -2, 10, 6}, {-2, -2, 10, 6}, {-3, -2, 9, 6}, {-3, -2, 10, 5},
		} {
			rec := regionRecord(typ, bounds, stockObjectFlag|4, 1, 1, regionA)
			f.Add(typ, rec[8:])
		}
	}
	// Empty canonical sources are not governed by record Bounds, even if inverted.
	for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
		rec := regionRecord(typ, RectL{5, 5, -5, -5}, stockObjectFlag|4, -2, 3, encodeTestRegion(nil))
		f.Add(typ, rec[8:])
	}
	// Seed every known record type with a zero-filled body of plausible size.
	for _, typ := range KnownRecordTypes() {
		n := 8
		if m, ok := minRecordSize[typ]; ok && m > 8 {
			n = m - 8
		}
		if n > 512 {
			n = 512
		}
		f.Add(typ, make([]byte, n))
	}

	f.Fuzz(func(t *testing.T, typ uint32, body []byte) {
		if len(body) > 4096 {
			body = body[:4096]
		}
		data := buildEMF(emfRec(typ, body))
		exerciseEMF(data)
		if img, err := RenderToImage(data, 48, 48); err == nil && img != nil {
			_ = img.Bounds()
		}
		_, _ = RenderToSVG(data, 64, 64)
	})
}

// FuzzEMFPlusComment fuzzes EMF+ payloads carried inside EMR_COMMENT.
func FuzzEMFPlusComment(f *testing.F) {
	f.Add(plusStream(plusHeaderRec()))
	f.Add(plusStream(
		plusHeaderRec(),
		solidBrushRec(1, 0xFF336699),
		plusRec(EmfPlusRecordTypeFillRects, 0,
			bCat(bU32(1), bU32(1), bF32(1), bF32(2), bF32(8), bF32(9))),
	))
	f.Add(plusStream(
		plusHeaderRec(),
		solidPenRec(1, 0xFF112233),
		pathObjRec(2, [][2]float32{{0, 0}, {10, 10}, {20, 0}}),
	))
	f.Add(plusStream(
		plusHeaderRec(),
		plusObjectRec(1, plusObjBrush, 0, plusSolidBrushData(0xFF00FF00)),
	))

	f.Fuzz(func(t *testing.T, payload []byte) {
		if len(payload) > 4096 {
			payload = payload[:4096]
		}
		stream := append([]byte(nil), payload...)
		// Half the time prepend the EMF+ signature so the parser engages.
		if len(payload)%2 == 0 {
			stream = plusStream(payload)
		}
		data := buildEMF(commentRec(stream))
		exerciseEMF(data)
	})
}

// FuzzDIBDecode fuzzes the embedded bitmap decoders with bounded dimensions.
func FuzzDIBDecode(f *testing.F) {
	f.Add([]byte("BM"), []byte{})
	f.Add([]byte{0x28, 0, 0, 0}, make([]byte, 64))
	f.Add([]byte{0x0C, 0, 0, 0, 2, 0, 2, 0, 1, 0, 8, 0}, []byte{0, 0, 0, 0})
	f.Add([]byte{0x28, 0, 0, 0, 2, 0, 0, 0, 2, 0, 0, 0, 1, 0, 24, 0},
		bytes.Repeat([]byte{0x80}, 32))

	f.Fuzz(func(t *testing.T, hdr, payload []byte) {
		if len(hdr) > 256 {
			hdr = hdr[:256]
		}
		if len(payload) > 4096 {
			payload = payload[:4096]
		}
		buf := append(append([]byte(nil), hdr...), payload...)

		// Keep fuzz allocations bounded: skip headers that declare a
		// bitmap larger than 256x256 pixels.
		if len(buf) >= 16 {
			biSize := binary.LittleEndian.Uint32(buf[0:4])
			var w, h int
			switch {
			case biSize == 12:
				w = int(int16(binary.LittleEndian.Uint16(buf[4:6])))
				h = int(int16(binary.LittleEndian.Uint16(buf[6:8])))
			case biSize >= 40:
				w = int(int32(binary.LittleEndian.Uint32(buf[4:8])))
				h = int(int32(binary.LittleEndian.Uint32(buf[8:12])))
				if h < 0 {
					h = -h
				}
			}
			if w > 256 || h > 256 || w*h > 1<<16 {
				return
			}
		}

		_, _ = decodeDIB(append([]byte(nil), buf...), 0)
		_, _ = decodeBMP(append([]byte("BM"), buf...))
		_ = decodeRasterBlob(buf)
		_ = scanEmbeddedRaster(buf)
		_ = dibToBMP(buf)
	})
}
