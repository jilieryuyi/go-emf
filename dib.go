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

// extractRecordDIB pulls the embedded DIB from bitmap record types.
// Field offsets (offBmi/cbBmi/offBits/cbBits) differ per record type:
//   - EMR_STRETCHDIBITS / EMR_STRETCHBLT / EMR_BITBLT: 48/52/56/60
//   - EMR_SETDIBITSTODEVICE: 48/52/56/60 as well (types use same EMBEDDED layout)
func extractRecordDIB(rec []byte) image.Image {
	if len(rec) < 64 {
		if len(rec) > 8 {
			return scanEmbeddedRaster(rec[8:])
		}
		return nil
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
	// MS-EMF EMR_CREATEDIBPATTERNBRUSHPT 常用 BI_BITFIELDS 32bpp；先走专用解码。
	if img := dibBitfieldsToImage(bmi, bits); img != nil {
		return img
	}
	var bmpData []byte
	if len(bits) > 0 {
		bmpData = dibToBMP(append(append([]byte(nil), bmi...), bits...))
	} else {
		bmpData = dibToBMP(bmi)
	}
	img, err := decodeBMP(bmpData)
	if err != nil {
		return nil
	}
	return img
}

// dibBitfieldsToImage 解析 BITMAPINFOHEADER + BI_BITFIELDS 掩码的 16/32bpp DIB。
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
	if h <= 0 || int64(w)*int64(h) > DefaultLimits().MaxImagePixels {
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
	if len(dib) < 36 {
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
		img, err := decodeBMP(blob)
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
	if len(data) < 14+12 {
		return nil, errBMPInvalid
	}
	if data[0] != 'B' || data[1] != 'M' {
		return nil, errBMPInvalid
	}
	offBits := int(binary.LittleEndian.Uint32(data[10:14]))
	if offBits < 14+12 || offBits > len(data) {
		return nil, errBMPInvalid
	}
	return decodeDIB(data[14:], offBits-14)
}

// decodeDIB decodes a DIB (BITMAPINFOHEADER + palette/masks + pixel data)
// beginning at start of buf; pixelDataOffset is relative to buf start (0 =
// derive from header).
func decodeDIB(buf []byte, pixelDataOffset int) (image.Image, error) {
	if len(buf) < 12 {
		return nil, errBMPInvalid
	}
	biSize := int(binary.LittleEndian.Uint32(buf[0:4]))
	var (
		w, h        int
		bpp         int
		compression uint32
		clrUsed     uint32
		hdrEnd      int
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
			h = int(-hs)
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
	if int64(w)*int64(h) > DefaultLimits().MaxImagePixels {
		return nil, errBMPUnsup
	}
	lim := DefaultLimits().MaxImageBytes
	if int64(w)*int64(h)*4 > int64(lim) {
		return nil, errBMPUnsup
	}
	paletteEntry := 4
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

	if bpp <= 8 {
		n := 1 << uint(bpp)
		if clrUsed != 0 && int(clrUsed) < n {
			n = int(clrUsed)
		}
		if n > 0 {
			palOff := hdrEnd
			if palOff+n*paletteEntry > len(buf) {
				return nil, errBMPInvalid
			}
			palette = make([]color.RGBA, n)
			for i := 0; i < n; i++ {
				o := palOff + i*paletteEntry
				palette[i] = color.RGBA{R: buf[o+2], G: buf[o+1], B: buf[o], A: 255}
			}
			palOff += n * paletteEntry
			if pixelDataOffset == 0 {
				pixelDataOffset = palOff
			}
		}
	} else if clrUsed != 0 {
		hdrEnd += int(clrUsed) * paletteEntry
	}
	if pixelDataOffset == 0 {
		pixelDataOffset = hdrEnd
	}
	if pixelDataOffset < 0 || pixelDataOffset > len(buf) {
		return nil, errBMPInvalid
	}
	pix := buf[pixelDataOffset:]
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
	if len(pix) < stride*h {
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
	if len(pix) < stride*h {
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
