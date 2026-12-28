package emf

import (
	"bytes"
	"encoding/binary"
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
