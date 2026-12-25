package emf

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"golang.org/x/image/bmp"
)

// ExtractLargestBitmap scans EMF records for embedded DIB/bitmaps.
func ExtractLargestBitmap(data []byte) image.Image {
	if !IsEMF(data) {
		return nil
	}
	var best image.Image
	bestArea := 0
	for off := 0; off+8 <= len(data); {
		typ := binary.LittleEndian.Uint32(data[off:])
		size := int(binary.LittleEndian.Uint32(data[off+4:]))
		if size < 8 || off+size > len(data) {
			break
		}
		rec := data[off : off+size]
		if img := recordBitmap(rec, typ); img != nil {
			b := img.Bounds()
			if a := b.Dx() * b.Dy(); a > bestArea {
				bestArea = a
				best = img
			}
		}
		off += size
	}
	if best == nil {
		best = scanEmbeddedRaster(data)
	}
	return best
}

func recordBitmap(rec []byte, typ uint32) image.Image {
	switch typ {
	case EMR_STRETCHDIBITS, EMR_SETDIBITSTODEVICE, EMR_STRETCHBLT, EMR_BITBLT:
		return extractRecordDIB(rec)
	default:
		return nil
	}
}

func extractRecordDIB(rec []byte) image.Image {
	if len(rec) < 64 {
		return scanEmbeddedRaster(rec[8:])
	}
	offBmi := int(binary.LittleEndian.Uint32(rec[48:]))
	cbBmi := int(binary.LittleEndian.Uint32(rec[52:]))
	offBits := int(binary.LittleEndian.Uint32(rec[56:]))
	cbBits := int(binary.LittleEndian.Uint32(rec[60:]))
	if offBmi > 0 && cbBmi > 0 && offBmi+cbBmi <= len(rec) {
		bmi := rec[offBmi : offBmi+cbBmi]
		var bits []byte
		if offBits > 0 && cbBits > 0 && offBits+cbBits <= len(rec) {
			bits = rec[offBits : offBits+cbBits]
		}
		if img := dibToImage(bmi, bits); img != nil {
			return img
		}
	}
	return scanEmbeddedRaster(rec[8:])
}

func scanEmbeddedRaster(payload []byte) image.Image {
	var best image.Image
	bestArea := 0
	try := func(blob []byte) {
		img := decodeRasterBlob(blob)
		if img == nil {
			return
		}
		b := img.Bounds()
		if a := b.Dx() * b.Dy(); a > bestArea {
			bestArea = a
			best = img
		}
	}
	for i := 0; i+8 < len(payload); i++ {
		if payload[i] == 0x89 && payload[i+1] == 'P' && payload[i+2] == 'N' && payload[i+3] == 'G' {
			try(payload[i:])
		}
		if payload[i] == 0xFF && payload[i+1] == 0xD8 && payload[i+2] == 0xFF {
			try(payload[i:])
		}
		if payload[i] == 'B' && payload[i+1] == 'M' {
			try(payload[i:])
		}
		if i+4 < len(payload) {
			biSize := binary.LittleEndian.Uint32(payload[i:])
			if biSize == 40 || biSize == 108 || biSize == 124 {
				if img := dibToImage(payload[i:], nil); img != nil {
					try(dibToBMP(append([]byte(nil), payload[i:]...)))
				}
			}
		}
	}
	return best
}

// BI_BITFIELDS：MS-WMF/MS-EMF BITMAPINFOHEADER biCompression=3。
const biBitfields = 3

func dibToImage(bmi, bits []byte) image.Image {
	if len(bmi) < 40 {
		return nil
	}
	// MS-EMF EMR_CREATEDIBPATTERNBRUSHPT 常用 8×8 BI_BITFIELDS 32bpp 网点
	//（表1 camera image1 表体 #f2f2f2/#ffffff）；x/image/bmp 对 BI_BITFIELDS 支持不完整，
	// 先走专用解码，失败再拼 BMP 头交给通用解码器。
	if img := dibBitfieldsToImage(bmi, bits); img != nil {
		return img
	}
	var bmpData []byte
	if len(bits) > 0 {
		bmpData = dibToBMP(append(append([]byte(nil), bmi...), bits...))
	} else {
		bmpData = dibToBMP(bmi)
	}
	if len(bmpData) == 0 {
		return nil
	}
	img, err := bmp.Decode(bytes.NewReader(bmpData))
	if err != nil {
		return nil
	}
	return img
}

// dibBitfieldsToImage 解析 BITMAPINFOHEADER + BI_BITFIELDS 掩码的 16/32bpp DIB。
// biSize=40 时掩码紧随头部分 3×DWORD（ECMA/MS DIB）；像素按掩码抽 R/G/B。
func dibBitfieldsToImage(bmi, bits []byte) image.Image {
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
	h := int(hSigned)
	bottomUp := true
	if h < 0 {
		h = -h
		bottomUp = false
	}
	if h <= 0 {
		return nil
	}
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
	need := stride * h
	if len(pix) < need {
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
			if off+bpp > len(pix) {
				continue
			}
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
	// 将掩码字段右移到最低位再按字段宽度扩到 0..255。
	shift := 0
	for m := mask; m&1 == 0; m >>= 1 {
		shift++
	}
	val >>= shift
	width := 0
	for m := mask >> shift; m&1 == 1; m >>= 1 {
		width++
	}
	if width <= 0 {
		return 0
	}
	if width >= 8 {
		return uint8(val)
	}
	return uint8((val * 255) / ((1 << width) - 1))
}

func dibToBMP(dib []byte) []byte {
	if len(dib) < 4 {
		return nil
	}
	length := len(dib)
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
		// MS DIB：biSize=40 且 BI_BITFIELDS 时 RGB 掩码在头后另占 12 字节，
		// bfOffBits 须跳过掩码，否则位图起点落在掩码上导致解码失败。
		if len(dib) >= 20 && binary.LittleEndian.Uint32(dib[16:20]) == biBitfields && biSize == 40 {
			bfOffBits += 12
		}
	}
	binary.LittleEndian.PutUint32(out[10:], uint32(bfOffBits))
	copy(out[14:], dib)
	return out
}

func decodeRasterBlob(blob []byte) image.Image {
	if len(blob) >= 2 && blob[0] == 'B' && blob[1] == 'M' {
		img, err := bmp.Decode(bytes.NewReader(blob))
		if err == nil {
			return img
		}
	}
	img, _, err := image.Decode(bytes.NewReader(blob))
	if err == nil {
		return img
	}
	if len(blob) >= 40 {
		return dibToImage(blob, nil)
	}
	return nil
}
