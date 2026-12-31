package emf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
)

// ExtractLargestBitmap scans EMF records for embedded DIB/bitmaps.
func ExtractLargestBitmap(data []byte) image.Image {
	return extractLargestBitmap(data, DefaultLimits())
}

func extractLargestBitmap(data []byte, lim Limits) image.Image {
	if !IsEMF(data) {
		return nil
	}
	lim = lim.normalized()
	var best image.Image
	bestArea := int64(0)
	count := 0
	for off := 0; off+8 <= len(data); {
		typ := binary.LittleEndian.Uint32(data[off:])
		rawSize := uint64(binary.LittleEndian.Uint32(data[off+4:]))
		if rawSize < 8 || rawSize > uint64(len(data)-off) {
			break
		}
		size := int(rawSize)
		count++
		if count > lim.MaxRecords {
			return best
		}
		rec := data[off : off+size]
		if img := recordBitmapLimits(rec, typ, lim); img != nil {
			b := img.Bounds()
			if a := int64(b.Dx()) * int64(b.Dy()); a > bestArea {
				bestArea = a
				best = img
			}
		}
		off += size
	}
	if best == nil {
		best = scanEmbeddedRasterLimits(data, lim)
	}
	return best
}

func recordBitmap(rec []byte, typ uint32) image.Image {
	return recordBitmapLimits(rec, typ, DefaultLimits())
}

// extractSourceDIBLimits 解析 EMR_BITBLT / EMR_STRETCHBLT 带源记录的嵌入 DIB：
// offBmi/cbBmi/offBits/cbBits 位于 recordOffset 之前的 84/88/92/96。minLen 为
// 该记录类型允许的最小长度（新增 cxSrc/cySrc 等尾部字段）。解析失败返回 nil。
func extractSourceDIBLimits(rec []byte, minLen int, lim Limits) image.Image {
	if len(rec) < minLen {
		return nil
	}
	offBmi := uint64(binary.LittleEndian.Uint32(rec[84:88]))
	cbBmi := uint64(binary.LittleEndian.Uint32(rec[88:92]))
	offBits := uint64(binary.LittleEndian.Uint32(rec[92:96]))
	cbBits := uint64(binary.LittleEndian.Uint32(rec[96:100]))
	if offBmi == 0 || cbBmi == 0 || offBmi+cbBmi < offBmi || offBmi+cbBmi > uint64(len(rec)) {
		return nil
	}
	bmi := rec[offBmi : offBmi+cbBmi]
	var bits []byte
	if offBits > 0 && cbBits > 0 && offBits+cbBits >= offBits && offBits+cbBits <= uint64(len(rec)) {
		bits = rec[offBits : offBits+cbBits]
	}
	return dibToImageLimits(bmi, bits, lim)
}

func recordBitmapLimits(rec []byte, typ uint32, lim Limits) image.Image {
	lim = lim.normalized()
	switch typ {
	case EMR_STRETCHDIBITS, EMR_SETDIBITSTODEVICE:
		return extractRecordDIBLimits(rec, lim)
	case EMR_STRETCHBLT, EMR_BITBLT:
		if len(rec) >= 100 {
			if img := extractSourceDIBLimits(rec, 100, lim); img != nil {
				return img
			}
		}
		return extractRecordDIBLimits(rec, lim)
	default:
		return nil
	}
}

// extractRecordDIB pulls the embedded DIB from bitmap record types.
// Field offsets (offBmi/cbBmi/offBits/cbBits) differ per record type:
//   - EMR_STRETCHDIBITS / EMR_STRETCHBLT / EMR_BITBLT: 48/52/56/60
//   - EMR_SETDIBITSTODEVICE: 48/52/56/60 as well (types use same EMBEDDED layout)
func extractRecordDIB(rec []byte) image.Image {
	return extractRecordDIBLimits(rec, DefaultLimits())
}

func extractRecordDIBLimits(rec []byte, lim Limits) image.Image {
	lim = lim.normalized()
	if len(rec) < 64 {
		if len(rec) > 8 {
			return scanEmbeddedRasterLimits(rec[8:], lim)
		}
		return nil
	}
	offBmi := uint64(binary.LittleEndian.Uint32(rec[48:]))
	cbBmi := uint64(binary.LittleEndian.Uint32(rec[52:]))
	offBits := uint64(binary.LittleEndian.Uint32(rec[56:]))
	cbBits := uint64(binary.LittleEndian.Uint32(rec[60:]))
	if offBmi > 0 && cbBmi > 0 && offBmi+cbBmi >= offBmi && offBmi+cbBmi <= uint64(len(rec)) {
		bmi := rec[offBmi : offBmi+cbBmi]
		var bits []byte
		if offBits > 0 && cbBits > 0 && offBits+cbBits >= offBits && offBits+cbBits <= uint64(len(rec)) {
			bits = rec[offBits : offBits+cbBits]
		}
		if img := dibToImageLimits(bmi, bits, lim); img != nil {
			return img
		}
	}
	return scanEmbeddedRasterLimits(rec[8:], lim)
}

func scanEmbeddedRaster(payload []byte) image.Image {
	return scanEmbeddedRasterLimits(payload, DefaultLimits())
}

func scanEmbeddedRasterLimits(payload []byte, lim Limits) image.Image {
	lim = lim.normalized()
	var best image.Image
	bestArea := int64(0)
	attempts := 0
	maxAttempts := 64
	if lim.MaxRecords < maxAttempts {
		maxAttempts = lim.MaxRecords
	}
	try := func(blob []byte) {
		attempts++
		img := decodeRasterBlobLimits(blob, lim)
		if img == nil {
			return
		}
		b := img.Bounds()
		if a := int64(b.Dx()) * int64(b.Dy()); a > bestArea {
			bestArea = a
			best = img
		}
	}
	for i := 0; i+8 < len(payload) && attempts < maxAttempts; i++ {
		if payload[i] == 0x89 && payload[i+1] == 'P' && payload[i+2] == 'N' && payload[i+3] == 'G' {
			try(payload[i:])
		}
		if payload[i] == 0xFF && payload[i+1] == 0xD8 && payload[i+2] == 0xFF {
			try(payload[i:])
		}
		if payload[i] == 'B' && payload[i+1] == 'M' {
			try(payload[i:])
		}
		if i+4 < len(payload) && attempts < maxAttempts {
			biSize := binary.LittleEndian.Uint32(payload[i:])
			if biSize == 40 || biSize == 108 || biSize == 124 {
				if img := dibToImageLimits(payload[i:], nil, lim); img != nil {
					b := img.Bounds()
					if a := int64(b.Dx()) * int64(b.Dy()); a > bestArea {
						bestArea = a
						best = img
					}
				}
			}
		}
	}
	return best
}

// BI_BITFIELDS：MS-WMF/MS-EMF BITMAPINFOHEADER biCompression=3。
const biBitfields = 3

func dibToImage(bmi, bits []byte) image.Image {
	return dibToImageLimits(bmi, bits, DefaultLimits())
}

func dibToImageLimits(bmi, bits []byte, lim Limits) image.Image {
	lim = lim.normalized()
	if len(bmi) < 40 {
		return nil
	}
	// MS-EMF EMR_CREATEDIBPATTERNBRUSHPT 常用 BI_BITFIELDS 32bpp；先走专用解码。
	if img := dibBitfieldsToImageLimits(bmi, bits, lim); img != nil {
		return img
	}
	var bmpData []byte
	if len(bits) > 0 {
		bmpData = dibToBMPLimits(append(append([]byte(nil), bmi...), bits...), lim)
	} else {
		bmpData = dibToBMPLimits(bmi, lim)
	}
	if bmpData == nil {
		return nil
	}
	img, err := decodeBMPLimits(bmpData, lim)
	if err != nil {
		return nil
	}
	return img
}

// dibBitfieldsToImage 解析 BITMAPINFOHEADER + BI_BITFIELDS 掩码的 16/32bpp DIB。
func dibBitfieldsToImage(bmi, bits []byte) image.Image {
	return dibBitfieldsToImageLimits(bmi, bits, DefaultLimits())
}

func dibBitfieldsToImageLimits(bmi, bits []byte, lim Limits) image.Image {
	lim = lim.normalized()
	if len(bmi) < 40 {
		return nil
	}
	biSize := binary.LittleEndian.Uint32(bmi[0:4])
	w := int(int32(binary.LittleEndian.Uint32(bmi[4:8])))
	hSigned := int32(binary.LittleEndian.Uint32(bmi[8:12]))
	bitCount := binary.LittleEndian.Uint16(bmi[14:16])
	compression := binary.LittleEndian.Uint32(bmi[16:20])
	if compression != biBitfields || (bitCount != 16 && bitCount != 32) || w <= 0 {
		return nil
	}
	h64 := int64(hSigned)
	bottomUp := true
	if h64 < 0 {
		h64 = -h64
		bottomUp = false
	}
	if h64 <= 0 || h64 > 1<<16 || int64(w)*h64 > lim.MaxImagePixels {
		return nil
	}
	h := int(h64)
	var rMask, gMask, bMask uint32
	maskOff := int(biSize)
	if biSize == 40 {
		if len(bmi) < 52 {
			return nil
		}
		rMask = binary.LittleEndian.Uint32(bmi[40:44])
		gMask = binary.LittleEndian.Uint32(bmi[44:48])
		bMask = binary.LittleEndian.Uint32(bmi[48:52])
		maskOff = 52
	} else if biSize >= 56 && int(biSize) <= len(bmi) {
		// BITMAPV3/V4 等：掩码在头内偏移 40。
		rMask = binary.LittleEndian.Uint32(bmi[40:44])
		gMask = binary.LittleEndian.Uint32(bmi[44:48])
		bMask = binary.LittleEndian.Uint32(bmi[48:52])
	} else {
		return nil
	}
	if rMask == 0 || gMask == 0 || bMask == 0 {
		return nil
	}
	pix := bits
	if len(pix) == 0 {
		if maskOff >= len(bmi) {
			return nil
		}
		pix = bmi[maskOff:]
	}
	bpp := int(bitCount) / 8
	stride := (w*int(bitCount) + 31) / 32 * 4
	need := int64(stride) * int64(h)
	if need <= 0 || need > int64(lim.MaxImageBytes) || int64(len(pix)) < need {
		return nil
	}
	if int64(h)*int64(stride) > lim.MaxImagePixels {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for row := 0; row < h; row++ {
		srcY := row
		if bottomUp {
			srcY = h - 1 - row
		}
		rowOff := srcY * stride
		for x := 0; x < w; x++ {
			off := rowOff + x*bpp
			var v uint32
			switch bpp {
			case 2:
				v = uint32(binary.LittleEndian.Uint16(pix[off : off+2]))
			default:
				v = binary.LittleEndian.Uint32(pix[off : off+4])
			}
			img.SetRGBA(x, row, color.RGBA{
				R: maskChannel(v, rMask),
				G: maskChannel(v, gMask),
				B: maskChannel(v, bMask),
				A: 255,
			})
		}
	}
	return img
}

func maskChannel(v, mask uint32) uint8 {
	if mask == 0 {
		return 0
	}
	val := v & mask
	shift := 0
	for m := mask; m&1 == 0; m >>= 1 {
		shift++
	}
	val >>= shift
	width := 0
	for m := mask >> shift; m&1 == 1; m >>= 1 {
		width++
	}
	if width >= 8 {
		return uint8(val)
	}
	return uint8((val * 255) / ((1 << width) - 1))
}

func dibToBMP(dib []byte) []byte {
	return dibToBMPLimits(dib, DefaultLimits())
}

func dibToBMPLimits(dib []byte, lim Limits) []byte {
	lim = lim.normalized()
	if len(dib) < 36 {
		return nil
	}
	length := len(dib)
	if length > lim.MaxImageBytes-14 {
		return nil
	}
	out := make([]byte, length+14)
	out[0] = 'B'
	out[1] = 'M'
	binary.LittleEndian.PutUint32(out[2:], uint32(length+14))
	biSize := binary.LittleEndian.Uint32(dib[0:4])
	biBitCount := binary.LittleEndian.Uint16(dib[14:16])
	clrUsed := binary.LittleEndian.Uint32(dib[32:36])
	bfOffBits := uint64(biSize + 14)
	switch biBitCount {
	case 1:
		bfOffBits += 2 * 4
	case 4:
		bfOffBits += 16 * 4
	case 8:
		if clrUsed != 0 {
			bfOffBits += uint64(clrUsed) * 4
		} else {
			bfOffBits += 256 * 4
		}
	case 16, 24, 32:
		if clrUsed != 0 {
			bfOffBits += uint64(clrUsed) * 4
		}
		if len(dib) >= 20 && binary.LittleEndian.Uint32(dib[16:20]) == biBitfields && biSize == 40 {
			bfOffBits += 12
		}
	}
	if bfOffBits > uint64(^uint32(0)) {
		return nil
	}
	binary.LittleEndian.PutUint32(out[10:], uint32(bfOffBits))
	copy(out[14:], dib)
	return out
}

func decodeRasterBlob(blob []byte) image.Image {
	return decodeRasterBlobLimits(blob, DefaultLimits())
}

func decodeRasterBlobLimits(blob []byte, lim Limits) image.Image {
	lim = lim.normalized()
	if len(blob) >= 2 && blob[0] == 'B' && blob[1] == 'M' {
		img, err := decodeBMPLimits(blob, lim)
		if err == nil {
			return img
		}
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(blob)); err == nil {
		w, h := int64(cfg.Width), int64(cfg.Height)
		if w <= 0 || h <= 0 || w*h > lim.MaxImagePixels || w*h*4 > int64(lim.MaxImageBytes) {
			return nil
		}
		if img, _, err := image.Decode(bytes.NewReader(blob)); err == nil && img != nil {
			return img
		}
	}
	if len(blob) >= 40 {
		return dibToImageLimits(blob, nil, lim)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Pure-Go BMP decoder (replaces golang.org/x/image/bmp).
// Supports BITMAPCOREHEADER/INFOHEADER/V4/V5, 1/2/4/8/16/24/32 bpp, palettes,
// BI_RGB, BI_BITFIELDS, BI_RLE8, BI_RLE4, top-down and bottom-up layouts.
// ---------------------------------------------------------------------------

var (
	errBMPInvalid = errors.New("emf: invalid BMP")
	errBMPUnsup   = errors.New("emf: unsupported BMP format")
)

const (
	biRGB       = 0
	biRLE8      = 1
	biRLE4      = 2
	biCMYK      = 5
	biRGBColors = 0
)

// decodeBMP decodes a BMP (with "BM" file header) into an image.Image.
func decodeBMP(data []byte) (image.Image, error) {
	return decodeBMPLimits(data, DefaultLimits())
}

func decodeBMPLimits(data []byte, lim Limits) (image.Image, error) {
	lim = lim.normalized()
	if len(data) < 14+12 {
		return nil, errBMPInvalid
	}
	if data[0] != 'B' || data[1] != 'M' {
		return nil, errBMPInvalid
	}
	offBits := uint64(binary.LittleEndian.Uint32(data[10:14]))
	if offBits < 14+12 || offBits > uint64(len(data)) {
		return nil, errBMPInvalid
	}
	return decodeDIBLimits(data[14:], int(offBits)-14, lim)
}

// decodeDIB decodes a DIB (BITMAPINFOHEADER + palette/masks + pixel data)
// beginning at start of buf; pixelDataOffset is relative to buf start (0 =
// derive from header).
func decodeDIB(buf []byte, pixelDataOffset int) (image.Image, error) {
	return decodeDIBLimits(buf, pixelDataOffset, DefaultLimits())
}

func decodeDIBLimits(buf []byte, pixelDataOffset int, lim Limits) (image.Image, error) {
	lim = lim.normalized()
	if len(buf) < 12 {
		return nil, errBMPInvalid
	}
	biSize := uint64(binary.LittleEndian.Uint32(buf[0:4]))
	var (
		w, h        int
		bpp         int
		compression uint32
		clrUsed     uint32
		hdrEnd      uint64
		topDown     bool
		rMask, gMask, bMask, aMask uint32
		hasAlpha    bool
	)
	switch biSize {
	case 12: // BITMAPCOREHEADER
		w = int(int16(binary.LittleEndian.Uint16(buf[4:6])))
		h = int(int16(binary.LittleEndian.Uint16(buf[6:8])))
		bpp = int(binary.LittleEndian.Uint16(buf[10:12]))
		hdrEnd = 12
	case 40, 52, 56, 108, 124:
		if len(buf) < 40 {
			return nil, errBMPInvalid
		}
		w = int(int32(binary.LittleEndian.Uint32(buf[4:8])))
		hs := int32(binary.LittleEndian.Uint32(buf[8:12]))
		if hs < 0 {
			topDown = true
			h = int(-int64(hs))
		} else {
			h = int(hs)
		}
		bpp = int(binary.LittleEndian.Uint16(buf[14:16]))
		compression = binary.LittleEndian.Uint32(buf[16:20])
		clrUsed = binary.LittleEndian.Uint32(buf[32:36])
		hdrEnd = biSize
		if biSize >= 52 && len(buf) >= 52 {
			rMask = binary.LittleEndian.Uint32(buf[40:44])
			gMask = binary.LittleEndian.Uint32(buf[44:48])
			bMask = binary.LittleEndian.Uint32(buf[48:52])
			if biSize >= 56 && len(buf) >= 56 {
				aMask = binary.LittleEndian.Uint32(buf[52:56])
				hasAlpha = aMask != 0
			}
		}
	default:
		return nil, errBMPUnsup
	}
	if w <= 0 || h <= 0 || w > 1<<16 || h > 1<<16 {
		return nil, errBMPInvalid
	}
	if int64(w)*int64(h) > lim.MaxImagePixels {
		return nil, errBMPUnsup
	}
	if int64(w)*int64(h)*4 > int64(lim.MaxImageBytes) {
		return nil, errBMPUnsup
	}
	paletteEntry := uint64(4)
	if biSize == 12 {
		paletteEntry = 3
	}
	if compression == biBitfields {
		if biSize == 40 {
			// Masks follow the 40-byte header.
			if len(buf) < 52 {
				return nil, errBMPInvalid
			}
			rMask = binary.LittleEndian.Uint32(buf[40:44])
			gMask = binary.LittleEndian.Uint32(buf[44:48])
			bMask = binary.LittleEndian.Uint32(buf[48:52])
			hdrEnd = 52
		}
		if rMask == 0 || gMask == 0 || bMask == 0 {
			return nil, errBMPInvalid
		}
	}
	var palette []color.RGBA
	if pixelDataOffset < 0 {
		return nil, errBMPInvalid
	}
	pixOff := uint64(pixelDataOffset)
	bufLen := uint64(len(buf))

	if bpp >= 0 && bpp <= 8 {
		n := 1 << uint(bpp)
		if clrUsed != 0 && uint64(clrUsed) < uint64(n) {
			n = int(clrUsed)
		}
		if n > 0 {
			palOff := hdrEnd
			if uint64(n) > bufLen/paletteEntry || palOff+uint64(n)*paletteEntry > bufLen {
				return nil, errBMPInvalid
			}
			palette = make([]color.RGBA, n)
			for i := 0; i < n; i++ {
				o := palOff + uint64(i)*paletteEntry
				palette[i] = color.RGBA{R: buf[o+2], G: buf[o+1], B: buf[o], A: 255}
			}
			palOff += uint64(n) * paletteEntry
			if pixOff == 0 {
				pixOff = palOff
			}
		}
	} else if clrUsed != 0 {
		if uint64(clrUsed) > bufLen/paletteEntry || hdrEnd+uint64(clrUsed)*paletteEntry > bufLen {
			return nil, errBMPInvalid
		}
		hdrEnd += uint64(clrUsed) * paletteEntry
	}
	if pixOff == 0 {
		pixOff = hdrEnd
	}
	if pixOff > bufLen {
		return nil, errBMPInvalid
	}
	pix := buf[pixOff:]
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	switch compression {
	case biRGB:
		if err := decodeBMPUncompressed(buf, pix, img, w, h, bpp, topDown, palette); err != nil {
			return nil, err
		}
	case biBitfields:
		if bpp != 16 && bpp != 32 {
			return nil, errBMPUnsup
		}
		if err := decodeBMPBitfields(pix, img, w, h, bpp, topDown, rMask, gMask, bMask, aMask, hasAlpha); err != nil {
			return nil, err
		}
	case biRLE8:
		if bpp != 8 {
			return nil, errBMPUnsup
		}
		decodeBMPRLE(pix, img, w, h, palette, false)
	case biRLE4:
		if bpp != 4 {
			return nil, errBMPUnsup
		}
		decodeBMPRLE(pix, img, w, h, palette, true)
	case biCMYK:
		// Rare; support 8bpp via palette-like CMYK not implemented.
		return nil, errBMPUnsup
	default:
		return nil, errBMPUnsup
	}
	return img, nil
}

func rowStride(w, bpp int) int {
	return (w*bpp + 31) / 32 * 4
}

func decodeBMPUncompressed(buf, pix []byte, img *image.RGBA, w, h, bpp int, topDown bool, palette []color.RGBA) error {
	stride := rowStride(w, bpp)
	if int64(len(pix)) < int64(stride)*int64(h) {
		return errBMPInvalid
	}
	for row := 0; row < h; row++ {
		srcY := row
		if !topDown {
			srcY = h - 1 - row
		}
		rowOff := srcY * stride
		for x := 0; x < w; x++ {
			var c color.RGBA
			switch bpp {
			case 1:
				o := rowOff + x/8
				bit := (pix[o] >> uint(7-(x&7))) & 1
				if int(bit) < len(palette) {
					c = palette[bit]
				} else {
					c = color.RGBA{A: 255}
				}
			case 2:
				o := rowOff + x/4
				shift := uint(6 - (x&3)*2)
				idx := int((pix[o] >> shift) & 3)
				if idx < len(palette) {
					c = palette[idx]
				} else {
					c = color.RGBA{A: 255}
				}
			case 4:
				o := rowOff + x/2
				var idx int
				if x&1 == 0 {
					idx = int(pix[o] >> 4)
				} else {
					idx = int(pix[o] & 0x0F)
				}
				if idx < len(palette) {
					c = palette[idx]
				} else {
					c = color.RGBA{A: 255}
				}
			case 8:
				idx := int(pix[rowOff+x])
				if idx < len(palette) {
					c = palette[idx]
				} else {
					c = color.RGBA{A: 255}
				}
			case 16:
				o := rowOff + x*2
				v := binary.LittleEndian.Uint16(pix[o : o+2])
				r5 := (v >> 10) & 0x1F
				g5 := (v >> 5) & 0x1F
				b5 := v & 0x1F
				c = color.RGBA{
					R: uint8(r5*255/31),
					G: uint8(g5*255/31),
					B: uint8(b5*255/31),
					A: 255,
				}
			case 24:
				o := rowOff + x*3
				c = color.RGBA{R: pix[o+2], G: pix[o+1], B: pix[o], A: 255}
			case 32:
				o := rowOff + x*4
				c = color.RGBA{R: pix[o+2], G: pix[o+1], B: pix[o], A: 255}
			default:
				return errBMPUnsup
			}
			img.SetRGBA(x, row, c)
		}
	}
	return nil
}

func decodeBMPBitfields(pix []byte, img *image.RGBA, w, h, bpp int, topDown bool, rMask, gMask, bMask, aMask uint32, hasAlpha bool) error {
	stride := rowStride(w, bpp)
	if int64(len(pix)) < int64(stride)*int64(h) {
		return errBMPInvalid
	}
	for row := 0; row < h; row++ {
		srcY := row
		if !topDown {
			srcY = h - 1 - row
		}
		rowOff := srcY * stride
		for x := 0; x < w; x++ {
			var v uint32
			if bpp == 16 {
				o := rowOff + x*2
				v = uint32(binary.LittleEndian.Uint16(pix[o : o+2]))
			} else {
				o := rowOff + x*4
				v = binary.LittleEndian.Uint32(pix[o : o+4])
			}
			a := uint8(255)
			if hasAlpha {
				a = maskChannel(v, aMask)
			}
			img.SetRGBA(x, row, color.RGBA{
				R: maskChannel(v, rMask),
				G: maskChannel(v, gMask),
				B: maskChannel(v, bMask),
				A: a,
			})
		}
	}
	return nil
}

// decodeBMPRLE decodes BI_RLE8 / BI_RLE4 compressed pixel data.
func decodeBMPRLE(pix []byte, img *image.RGBA, w, h int, palette []color.RGBA, rle4 bool) error {
	palAt := func(idx int) color.RGBA {
		if idx >= 0 && idx < len(palette) {
			return palette[idx]
		}
		return color.RGBA{A: 255}
	}
	x, y := 0, 0
	set := func(px, py int, c color.RGBA) {
		if px < 0 || px >= w || py < 0 || py >= h {
			return
		}
		// RLE is bottom-up: row 0 of stream is the bottom row of the image.
		img.SetRGBA(px, h-1-py, c)
	}
	i := 0
	for i+1 < len(pix) && y < h {
		count := int(pix[i])
		val := int(pix[i+1])
		i += 2
		if count > 0 {
			for k := 0; k < count; k++ {
				idx := val
				if rle4 {
					if k&1 == 0 {
						idx = val >> 4
					} else {
						idx = val & 0x0F
					}
				}
				set(x, y, palAt(idx))
				x++
			}
			continue
		}
		switch val {
		case 0: // end of line
			x = 0
			y++
		case 1: // end of bitmap
			return nil
		case 2: // delta
			if i+1 >= len(pix) {
				return nil
			}
			x += int(pix[i])
			y += int(pix[i+1])
			i += 2
		default: // absolute run of val pixels
			n := val
			if rle4 {
				nb := (n + 1) / 2
				if i+nb > len(pix) {
					return nil
				}
				for k := 0; k < n; k++ {
					b := pix[i+k/2]
					var idx int
					if k&1 == 0 {
						idx = int(b >> 4)
					} else {
						idx = int(b & 0x0F)
					}
					set(x, y, palAt(idx))
					x++
				}
				i += nb
			} else {
				if i+n > len(pix) {
					return nil
				}
				for k := 0; k < n; k++ {
					set(x, y, palAt(int(pix[i+k])))
					x++
				}
				i += n
			}
			if i < len(pix) {
				i += i & 1 // word align
			}
		}
	}
	return nil
}
