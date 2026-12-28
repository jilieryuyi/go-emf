package emf

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

// ---------- helpers ----------

// bmHeader builds a 14-byte BMP file header with the given offset to bits.
func bmHeader(offBits uint32, total int) []byte {
	h := make([]byte, 14)
	h[0] = 'B'
	h[1] = 'M'
	binary.LittleEndian.PutUint32(h[2:], uint32(total))
	binary.LittleEndian.PutUint32(h[10:], offBits)
	return h
}

// bih builds a 40-byte BITMAPINFOHEADER.
func bih(w, h int32, bpp uint16, compression, clrUsed uint32) []byte {
	buf := make([]byte, 40)
	binary.LittleEndian.PutUint32(buf[0:], 40)
	binary.LittleEndian.PutUint32(buf[4:], uint32(w))
	binary.LittleEndian.PutUint32(buf[8:], uint32(h))
	binary.LittleEndian.PutUint16(buf[12:], 1)
	binary.LittleEndian.PutUint16(buf[14:], bpp)
	binary.LittleEndian.PutUint32(buf[16:], compression)
	binary.LittleEndian.PutUint32(buf[32:], clrUsed)
	return buf
}

// makeBMP builds a complete BMP buffer: header + DIB + pixel data.
func makeBMP(dib, pixels []byte) []byte {
	off := 14 + len(dib)
	return bCat(bmHeader(uint32(off), off+len(pixels)), dib, pixels)
}

// grayBMP builds a tiny valid 8bpp BMP with palette + pixels (bottom-up).
func grayBMP() []byte {
	dib := bih(1, 1, 8, biRGB, 0)
	pal := make([]byte, 256*4)
	pal[0], pal[1], pal[2] = 10, 20, 30 // index 0 = RGB(10,20,30)
	return makeBMP(dib, bCat(pal, []byte{0, 0, 0, 0}))
}

func encodePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png: %v", err)
	}
	return buf.Bytes()
}

func encodeJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("jpeg: %v", err)
	}
	return buf.Bytes()
}

func encodeGIF(t *testing.T) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White})
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("gif: %v", err)
	}
	return buf.Bytes()
}

// ---------- decodeBMP / decodeDIB ----------

func TestDIBDecodeBMPHeaderErrors(t *testing.T) {
	if _, err := decodeBMP(make([]byte, 10)); err != errBMPInvalid {
		t.Fatalf("short: %v", err)
	}
	bad := make([]byte, 30)
	if _, err := decodeBMP(bad); err != errBMPInvalid {
		t.Fatalf("not BM: %v", err)
	}
	bad[0], bad[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(bad[10:], 10)
	if _, err := decodeBMP(bad); err != errBMPInvalid {
		t.Fatalf("offBits small: %v", err)
	}
	binary.LittleEndian.PutUint32(bad[10:], 31)
	if _, err := decodeBMP(bad); err != errBMPInvalid {
		t.Fatalf("offBits big: %v", err)
	}
}

func TestDIBDecodeDIBHeaderErrors(t *testing.T) {
	if _, err := decodeDIB(make([]byte, 8), 0); err != errBMPInvalid {
		t.Fatalf("short: %v", err)
	}
	buf := make([]byte, 16)
	binary.LittleEndian.PutUint32(buf[0:], 99)
	if _, err := decodeDIB(buf, 0); err != errBMPUnsup {
		t.Fatalf("unknown biSize: %v", err)
	}
	// biSize=40 but len < 40
	buf = make([]byte, 16)
	binary.LittleEndian.PutUint32(buf[0:], 40)
	if _, err := decodeDIB(buf, 0); err != errBMPInvalid {
		t.Fatalf("truncated header: %v", err)
	}
	// invalid dimensions
	for _, dims := range [][2]int32{{0, 1}, {1, 0}, {-1, 1}, {1 << 17, 1}} {
		d := bih(dims[0], dims[1], 24, biRGB, 0)
		if _, err := decodeDIB(d, 0); err != errBMPInvalid {
			t.Fatalf("dims %v: %v", dims, err)
		}
	}
	// too many pixels
	big := bih(30000, 30000, 1, biRGB, 0)
	if _, err := decodeDIB(big, 0); err != errBMPUnsup {
		t.Fatalf("max pixels: %v", err)
	}
	// too many bytes (but under pixel limit)
	big2 := bih(6000, 5000, 1, biRGB, 0)
	if _, err := decodeDIB(big2, 0); err != errBMPUnsup {
		t.Fatalf("max bytes: %v", err)
	}
}

func TestDIBDecodeDIBCoreHeader(t *testing.T) {
	// BITMAPCOREHEADER (12 bytes), 24bpp, 1x1, paletteEntry=3 not used.
	buf := make([]byte, 12+4)
	binary.LittleEndian.PutUint32(buf[0:], 12)
	binary.LittleEndian.PutUint16(buf[4:], 1)
	binary.LittleEndian.PutUint16(buf[6:], 1)
	binary.LittleEndian.PutUint16(buf[10:], 24)
	buf[12], buf[13], buf[14] = 1, 2, 3
	img, err := decodeDIB(buf, 0)
	if err != nil {
		t.Fatalf("core header: %v", err)
	}
	if c := img.At(0, 0); c.(color.RGBA).R != 3 || c.(color.RGBA).G != 2 || c.(color.RGBA).B != 1 {
		t.Fatalf("pixel: %v", c)
	}
}

func TestDIBDecodeDIBMasksAndPalettes(t *testing.T) {
	// biSize=52/56 with masks, BI_RGB, 32bpp -> masks read but unused.
	hdr := make([]byte, 56)
	binary.LittleEndian.PutUint32(hdr[0:], 56)
	binary.LittleEndian.PutUint32(hdr[4:], 1)
	binary.LittleEndian.PutUint32(hdr[8:], 1)
	binary.LittleEndian.PutUint16(hdr[14:], 32)
	binary.LittleEndian.PutUint32(hdr[16:], biRGB)
	binary.LittleEndian.PutUint32(hdr[40:], 0xFF0000)
	binary.LittleEndian.PutUint32(hdr[44:], 0xFF00)
	binary.LittleEndian.PutUint32(hdr[48:], 0xFF)
	binary.LittleEndian.PutUint32(hdr[52:], 0xFF000000)
	buf := bCat(hdr, []byte{1, 2, 3, 4})
	img, err := decodeDIB(buf, 0)
	if err != nil {
		t.Fatalf("v4: %v", err)
	}
	_ = img

	// biSize=52 but len(buf) < 52 is impossible since we check len>=40 only;
	// craft header claiming biSize=52 while buffer is 40 bytes -> len(buf)=40,
	// so `len(buf) >= 52` false, masks omitted; pixel data at hdrEnd=52 > len -> invalid.
	hdr40 := bih(1, 1, 32, biRGB, 0)
	binary.LittleEndian.PutUint32(hdr40[0:], 52)
	if _, err := decodeDIB(hdr40, 0); err != errBMPInvalid {
		t.Fatalf("truncated v4: %v", err)
	}

	// top-down (negative height)
	td := bCat(bih(1, -1, 24, biRGB, 0), []byte{1, 2, 3, 0})
	img, err = decodeDIB(td, 0)
	if err != nil {
		t.Fatalf("topdown: %v", err)
	}
	if c := img.At(0, 0).(color.RGBA); c.R != 3 {
		t.Fatalf("topdown pixel: %v", c)
	}
}

func TestDIBDecodeDIBBitfieldsHeaderValidation(t *testing.T) {
	// biSize=40, BI_BITFIELDS but len(buf) < 52
	h := bih(1, 1, 32, biBitfields, 0)
	buf := bCat(h, make([]byte, 4))
	if _, err := decodeDIB(buf, 0); err != errBMPInvalid {
		t.Fatalf("missing masks: %v", err)
	}
	// masks zero
	zero := bCat(h, make([]byte, 12), make([]byte, 8))
	if _, err := decodeDIB(zero, 0); err != errBMPInvalid {
		t.Fatalf("zero masks: %v", err)
	}
	// valid masks, 32bpp BI_BITFIELDS
	masks := bCat(bU32(0xFF0000), bU32(0xFF00), bU32(0xFF))
	valid := bCat(h, masks, []byte{3, 2, 1, 0})
	img, err := decodeDIB(valid, 0)
	if err != nil {
		t.Fatalf("bitfields: %v", err)
	}
	if c := img.At(0, 0).(color.RGBA); c.R != 1 || c.G != 2 || c.B != 3 {
		t.Fatalf("pixel: %v", c)
	}
	// bitfields unsupported bpp
	h8 := bih(1, 1, 8, biBitfields, 0)
	b8 := bCat(h8, masks, make([]byte, 1100))
	if _, err := decodeDIB(b8, 0); err != errBMPUnsup {
		t.Fatalf("bitfields bpp8: %v", err)
	}
}

func TestDIBDecodeDIBPixelPaths(t *testing.T) {
	// biRGB with insufficient pixel data -> error propagated
	if _, err := decodeDIB(bih(4, 4, 24, biRGB, 0), 0); err != errBMPInvalid {
		t.Fatalf("biRGB short: %v", err)
	}
	// biBitfields with insufficient data
	h := bih(4, 4, 32, biBitfields, 0)
	b := bCat(h, bU32(0xFF0000), bU32(0xFF00), bU32(0xFF), []byte{3, 2, 1, 0})
	if _, err := decodeDIB(b, 0); err != errBMPInvalid {
		t.Fatalf("bitfields short: %v", err)
	}
	// biRLE8 success path (8bpp, palette of 256 entries, then data)
	rle8 := bCat(bih(2, 1, 8, biRLE8, 0), make([]byte, 256*4), []byte{2, 0, 0, 1})
	img, err := decodeDIB(rle8, 0)
	if err != nil {
		t.Fatalf("rle8: %v", err)
	}
	_ = img
	// biRLE4 success path (4bpp)
	rle4 := bCat(bih(2, 1, 4, biRLE4, 0), make([]byte, 16*4), []byte{2, 0x12, 0, 1})
	if _, err := decodeDIB(rle4, 0); err != nil {
		t.Fatalf("rle4: %v", err)
	}
}

func TestDIBDecodeDIBCompressionErrors(t *testing.T) {
	// RLE8 with bpp != 8
	if _, err := decodeDIB(bCat(bih(1, 1, 4, biRLE8, 0), make([]byte, 128)), 0); err != errBMPUnsup {
		t.Fatalf("rle8 bpp4: %v", err)
	}
	// RLE4 with bpp != 4
	if _, err := decodeDIB(bCat(bih(1, 1, 8, biRLE4, 0), make([]byte, 1100)), 0); err != errBMPUnsup {
		t.Fatalf("rle4 bpp8: %v", err)
	}
	// CMYK
	if _, err := decodeDIB(bCat(bih(1, 1, 24, biCMYK, 0), make([]byte, 4)), 0); err != errBMPUnsup {
		t.Fatalf("cmyk: %v", err)
	}
	// unknown compression
	if _, err := decodeDIB(bCat(bih(1, 1, 24, 99, 0), make([]byte, 4)), 0); err != errBMPUnsup {
		t.Fatalf("unknown compression: %v", err)
	}
}

func TestDIBDecodeDIBClrUsedAndOffsets(t *testing.T) {
	// bpp <= 8 with clrUsed != 0 && clrUsed < n -> n = clrUsed
	h := bih(1, 1, 8, biRGB, 1)
	pal := []byte{10, 20, 30, 0}
	buf := bCat(h, pal, []byte{0, 0, 0, 0})
	img, err := decodeDIB(buf, 0)
	if err != nil {
		t.Fatalf("clrUsed palette: %v", err)
	}
	if c := img.At(0, 0).(color.RGBA); c.R != 30 || c.G != 20 || c.B != 10 {
		t.Fatalf("pixel: %v", c)
	}
	// palette truncated
	if _, err := decodeDIB(bCat(h, make([]byte, 2)), 0); err != errBMPInvalid {
		t.Fatalf("palette truncated: %v", err)
	}
	// bpp > 8 with clrUsed != 0 shifts hdrEnd
	h24 := bih(1, 1, 24, biRGB, 2)
	buf24 := bCat(h24, make([]byte, 8), []byte{1, 2, 3, 0})
	img, err = decodeDIB(buf24, 0)
	if err != nil {
		t.Fatalf("clrUsed 24bpp: %v", err)
	}
	if c := img.At(0, 0).(color.RGBA); c.R != 3 {
		t.Fatalf("pixel: %v", c)
	}
	// explicit negative offset
	if _, err := decodeDIB(buf24, -1); err != errBMPInvalid {
		t.Fatalf("negative offset: %v", err)
	}
	// explicit offset beyond len
	if _, err := decodeDIB(buf24, 999); err != errBMPInvalid {
		t.Fatalf("offset too big: %v", err)
	}
	// explicit offset (nonzero) for palette path stays untouched
	img, err = decodeDIB(buf, 44)
	if err != nil {
		t.Fatalf("explicit offset: %v", err)
	}
	_ = img
}

// ---------- decodeBMPUncompressed ----------

func TestDIBUncompressedAllBPP(t *testing.T) {
	pal := []color.RGBA{{R: 1, G: 2, B: 3, A: 255}, {R: 4, G: 5, B: 6, A: 255}}

	// 1bpp: pixels 0b10000000 -> index 1
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	if err := decodeBMPUncompressed(nil, []byte{0x80, 0, 0, 0}, img, 2, 1, 1, true, pal); err != nil {
		t.Fatalf("1bpp: %v", err)
	}
	if img.RGBAAt(0, 0).R != 4 || img.RGBAAt(1, 0).R != 1 {
		t.Fatalf("1bpp pixels: %v %v", img.RGBAAt(0, 0), img.RGBAAt(1, 0))
	}
	// 1bpp out-of-palette
	img = image.NewRGBA(image.Rect(0, 0, 1, 1))
	if err := decodeBMPUncompressed(nil, []byte{0x80, 0, 0, 0}, img, 1, 1, 1, true, nil); err != nil {
		t.Fatalf("1bpp no pal: %v", err)
	}
	if c := img.RGBAAt(0, 0); c.R != 0 || c.A != 255 {
		t.Fatalf("1bpp no pal pixel: %v", c)
	}

	// 2bpp
	img = image.NewRGBA(image.Rect(0, 0, 2, 1))
	if err := decodeBMPUncompressed(nil, []byte{0x10, 0, 0, 0}, img, 2, 1, 2, true, pal); err != nil {
		t.Fatalf("2bpp: %v", err)
	}
	if img.RGBAAt(0, 0).R != 1 || img.RGBAAt(1, 0).R != 4 {
		t.Fatalf("2bpp pixels: %v %v", img.RGBAAt(0, 0), img.RGBAAt(1, 0))
	}
	// 2bpp out-of-palette
	img = image.NewRGBA(image.Rect(0, 0, 1, 1))
	if err := decodeBMPUncompressed(nil, []byte{0xC0, 0, 0, 0}, img, 1, 1, 2, true, nil); err != nil {
		t.Fatalf("2bpp no pal: %v", err)
	}

	// 4bpp
	img = image.NewRGBA(image.Rect(0, 0, 2, 1))
	if err := decodeBMPUncompressed(nil, []byte{0x10, 0, 0, 0}, img, 2, 1, 4, true, pal); err != nil {
		t.Fatalf("4bpp: %v", err)
	}
	if img.RGBAAt(0, 0).R != 4 || img.RGBAAt(1, 0).R != 1 {
		t.Fatalf("4bpp pixels: %v %v", img.RGBAAt(0, 0), img.RGBAAt(1, 0))
	}
	// 4bpp high nibble out-of-palette (index 0 in pal1 len 1 -> ok), use empty palette
	img = image.NewRGBA(image.Rect(0, 0, 1, 1))
	if err := decodeBMPUncompressed(nil, []byte{0xF0, 0, 0, 0}, img, 1, 1, 4, true, nil); err != nil {
		t.Fatalf("4bpp no pal: %v", err)
	}
	// 4bpp odd nibble out-of-palette (index 0xF >= pal len 2)
	img = image.NewRGBA(image.Rect(0, 0, 2, 1))
	if err := decodeBMPUncompressed(nil, []byte{0x1F, 0, 0, 0}, img, 2, 1, 4, true, pal); err != nil {
		t.Fatalf("4bpp odd oob: %v", err)
	}

	// 8bpp
	img = image.NewRGBA(image.Rect(0, 0, 2, 1))
	if err := decodeBMPUncompressed(nil, []byte{1, 5, 0, 0}, img, 2, 1, 8, true, pal); err != nil {
		t.Fatalf("8bpp: %v", err)
	}
	if img.RGBAAt(0, 0).R != 4 || img.RGBAAt(1, 0).R != 0 {
		t.Fatalf("8bpp pixels: %v %v", img.RGBAAt(0, 0), img.RGBAAt(1, 0))
	}
	// 8bpp out-of-palette
	img = image.NewRGBA(image.Rect(0, 0, 1, 1))
	if err := decodeBMPUncompressed(nil, []byte{9, 0, 0, 0}, img, 1, 1, 8, true, pal); err != nil {
		t.Fatalf("8bpp oob pal: %v", err)
	}

	// 16bpp (555)
	img = image.NewRGBA(image.Rect(0, 0, 1, 1))
	if err := decodeBMPUncompressed(nil, []byte{0x00, 0x7C, 0, 0}, img, 1, 1, 16, true, nil); err != nil {
		t.Fatalf("16bpp: %v", err)
	}
	if c := img.RGBAAt(0, 0); c.R != 255 || c.G != 0 || c.B != 0 {
		t.Fatalf("16bpp pixel: %v", c)
	}

	// 24bpp BGR
	img = image.NewRGBA(image.Rect(0, 0, 1, 1))
	if err := decodeBMPUncompressed(nil, []byte{1, 2, 3, 0}, img, 1, 1, 24, true, nil); err != nil {
		t.Fatalf("24bpp: %v", err)
	}
	if c := img.RGBAAt(0, 0); c.R != 3 || c.G != 2 || c.B != 1 {
		t.Fatalf("24bpp pixel: %v", c)
	}

	// 32bpp BGRA
	img = image.NewRGBA(image.Rect(0, 0, 1, 1))
	if err := decodeBMPUncompressed(nil, []byte{1, 2, 3, 4}, img, 1, 1, 32, true, nil); err != nil {
		t.Fatalf("32bpp: %v", err)
	}
	if c := img.RGBAAt(0, 0); c.R != 3 || c.G != 2 || c.B != 1 || c.A != 255 {
		t.Fatalf("32bpp pixel: %v", c)
	}

	// bottom-up (topDown=false) row ordering
	img = image.NewRGBA(image.Rect(0, 0, 1, 2))
	if err := decodeBMPUncompressed(nil, []byte{1, 1, 1, 0, 2, 2, 2, 0}, img, 1, 2, 24, false, nil); err != nil {
		t.Fatalf("bottom-up: %v", err)
	}
	if img.RGBAAt(0, 0).R != 2 || img.RGBAAt(0, 1).R != 1 {
		t.Fatalf("bottom-up rows: %v %v", img.RGBAAt(0, 0), img.RGBAAt(0, 1))
	}

	// short pixel data
	img = image.NewRGBA(image.Rect(0, 0, 4, 4))
	if err := decodeBMPUncompressed(nil, []byte{1, 2}, img, 4, 4, 24, true, nil); err != errBMPInvalid {
		t.Fatalf("short: %v", err)
	}

	// unsupported bpp
	img = image.NewRGBA(image.Rect(0, 0, 1, 1))
	if err := decodeBMPUncompressed(nil, make([]byte, 4), img, 1, 1, 3, true, nil); err != errBMPUnsup {
		t.Fatalf("bpp3: %v", err)
	}
}

// ---------- decodeBMPBitfields ----------

func TestDIBBitfieldsDecode(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	// 16bpp, no alpha
	if err := decodeBMPBitfields([]byte{0xFF, 0x7F, 0, 0}, img, 1, 1, 16, true, 0x7C00, 0x03E0, 0x001F, 0, false); err != nil {
		t.Fatalf("16bpp: %v", err)
	}
	if c := img.RGBAAt(0, 0); c.R < 250 || c.G < 250 || c.B < 250 || c.A != 255 {
		t.Fatalf("16bpp pixel: %v", c)
	}
	// 32bpp with alpha
	img = image.NewRGBA(image.Rect(0, 0, 1, 1))
	v := uint32(0x11223344)
	if err := decodeBMPBitfields([]byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)}, img, 1, 1, 32, true, 0xFF0000, 0xFF00, 0xFF, 0xFF000000, true); err != nil {
		t.Fatalf("32bpp: %v", err)
	}
	if c := img.RGBAAt(0, 0); c.R != 0x22 || c.G != 0x33 || c.B != 0x44 || c.A != 0x11 {
		t.Fatalf("32bpp pixel: %v", c)
	}
	// bottom-up ordering
	img = image.NewRGBA(image.Rect(0, 0, 1, 2))
	pix := make([]byte, 16)
	binary.LittleEndian.PutUint32(pix[0:], 0x000000FF) // bottom row
	binary.LittleEndian.PutUint32(pix[4:], 0x00FF0000) // top row
	if err := decodeBMPBitfields(pix, img, 1, 2, 32, false, 0xFF0000, 0xFF00, 0xFF, 0, false); err != nil {
		t.Fatalf("bottom-up: %v", err)
	}
	if img.RGBAAt(0, 0).R != 0xFF || img.RGBAAt(0, 1).B != 0xFF {
		t.Fatalf("bottom-up rows: %v %v", img.RGBAAt(0, 0), img.RGBAAt(0, 1))
	}
	// short data
	if err := decodeBMPBitfields([]byte{1}, img, 1, 2, 32, true, 0xFF0000, 0xFF00, 0xFF, 0, false); err != errBMPInvalid {
		t.Fatalf("short: %v", err)
	}
}

// ---------- decodeBMPRLE ----------

func TestDIBRLE8(t *testing.T) {
	pal := []color.RGBA{
		{R: 10, A: 255},
		{R: 20, A: 255},
		{R: 30, A: 255},
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	stream := []byte{
		2, 1, // run: two pixels of index 1
		0, 0, // end of line
		0, 3, 0, 1, 2, 0, // absolute run of 3: indices 0,1,2 -> then align (i even now)
		0, 1, // end of bitmap
	}
	if err := decodeBMPRLE(stream, img, 4, 4, pal, false); err != nil {
		t.Fatalf("rle8: %v", err)
	}
	if img.RGBAAt(0, 3).R != 20 || img.RGBAAt(1, 3).R != 20 {
		t.Fatalf("run row3: %v %v", img.RGBAAt(0, 3), img.RGBAAt(1, 3))
	}
	// absolute run is on row 1 (written to h-1-y = 3-1 = 2)
	if img.RGBAAt(0, 2).R != 10 || img.RGBAAt(1, 2).R != 20 || img.RGBAAt(2, 2).R != 30 {
		t.Fatalf("abs row1: %v %v %v", img.RGBAAt(0, 2), img.RGBAAt(1, 2), img.RGBAAt(2, 2))
	}

	// delta instruction
	img = image.NewRGBA(image.Rect(0, 0, 4, 4))
	if err := decodeBMPRLE([]byte{0, 2, 1, 2, 1, 0}, img, 4, 4, pal, false); err != nil {
		t.Fatalf("delta: %v", err)
	}
	// delta truncated
	if err := decodeBMPRLE([]byte{0, 2, 0}, img, 4, 4, pal, false); err != nil {
		t.Fatalf("delta short: %v", err)
	}
	// out of range palette index + set out of bounds
	img = image.NewRGBA(image.Rect(0, 0, 2, 2))
	if err := decodeBMPRLE([]byte{5, 9, 0, 0, 0, 1}, img, 2, 2, pal, false); err != nil {
		t.Fatalf("oob: %v", err)
	}
	// absolute run truncated
	if err := decodeBMPRLE([]byte{0, 5, 1}, img, 4, 4, pal, false); err != nil {
		t.Fatalf("abs truncated: %v", err)
	}
	// absolute run with odd i requiring word align; i becomes even already; craft odd i
	// start with an absolute run at odd i is impossible because instructions consume 2 bytes;
	// instead absolute run of odd length: 0,3,a,b,c  -> i=5 -> align -> i=6 -> need len>=6
	img = image.NewRGBA(image.Rect(0, 0, 4, 1))
	if err := decodeBMPRLE([]byte{0, 3, 0, 1, 2, 99, 0, 1}, img, 4, 1, pal, false); err != nil {
		t.Fatalf("align: %v", err)
	}
	// loop stops on y >= h
	img = image.NewRGBA(image.Rect(0, 0, 2, 1))
	if err := decodeBMPRLE([]byte{1, 0, 0, 0, 1, 0}, img, 2, 1, pal, false); err != nil {
		t.Fatalf("y limit: %v", err)
	}
}

func TestDIBRLE4(t *testing.T) {
	pal := []color.RGBA{
		{R: 10, A: 255}, {R: 20, A: 255}, {R: 30, A: 255}, {R: 40, A: 255},
		{R: 50, A: 255},
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	// run of 4 pixels with val 0x12: even->1, odd->2
	// absolute run n=4 -> nb=2 bytes
	stream := []byte{
		4, 0x12,
		0, 0,
		0, 4, 0x34, 0x40,
		0, 1,
	}
	if err := decodeBMPRLE(stream, img, 4, 2, pal, true); err != nil {
		t.Fatalf("rle4: %v", err)
	}
	if img.RGBAAt(0, 1).R != 20 || img.RGBAAt(1, 1).R != 30 || img.RGBAAt(2, 1).R != 20 || img.RGBAAt(3, 1).R != 30 {
		t.Fatalf("rle4 run: %v %v %v %v", img.RGBAAt(0, 1), img.RGBAAt(1, 1), img.RGBAAt(2, 1), img.RGBAAt(3, 1))
	}
	// absolute run row 1
	if img.RGBAAt(0, 0).R != 40 || img.RGBAAt(1, 0).R != 50 || img.RGBAAt(2, 0).R != 50 || img.RGBAAt(3, 0).R != 10 {
		t.Fatalf("rle4 abs: %v %v %v %v", img.RGBAAt(0, 0), img.RGBAAt(1, 0), img.RGBAAt(2, 0), img.RGBAAt(3, 0))
	}
	// absolute run truncated
	if err := decodeBMPRLE([]byte{0, 4, 0x12}, img, 4, 2, pal, true); err != nil {
		t.Fatalf("rle4 abs truncated: %v", err)
	}
	// out-of-range palette index in rle4 run
	img = image.NewRGBA(image.Rect(0, 0, 2, 1))
	if err := decodeBMPRLE([]byte{2, 0x99, 0, 1}, img, 2, 1, pal, true); err != nil {
		t.Fatalf("rle4 oob: %v", err)
	}
}

func TestDIBRowStride(t *testing.T) {
	if got := rowStride(1, 1); got != 4 {
		t.Fatalf("stride 1x1: %d", got)
	}
	if got := rowStride(3, 24); got != 12 {
		t.Fatalf("stride 3x24: %d", got)
	}
	if got := rowStride(2, 32); got != 8 {
		t.Fatalf("stride 2x32: %d", got)
	}
}

// ---------- dibBitfieldsToImage / maskChannel ----------

func TestDIBBitfieldsToImage(t *testing.T) {
	if dibBitfieldsToImage(make([]byte, 10), nil) != nil {
		t.Fatal("short bmi should be nil")
	}
	// wrong compression / bpp / w
	bmi := bih(1, 1, 32, biRGB, 0)
	if dibBitfieldsToImage(bmi, nil) != nil {
		t.Fatal("non-bitfields should be nil")
	}
	bmi = bih(1, 1, 8, biBitfields, 0)
	if dibBitfieldsToImage(bmi, nil) != nil {
		t.Fatal("bpp8 should be nil")
	}
	bmi = bih(0, 1, 32, biBitfields, 0)
	if dibBitfieldsToImage(bmi, nil) != nil {
		t.Fatal("w0 should be nil")
	}
	// zero h
	bmi = bih(1, 0, 32, biBitfields, 0)
	if dibBitfieldsToImage(bmi, nil) != nil {
		t.Fatal("h0 should be nil")
	}
	// h too big
	bmi = bih(10000, 10000, 32, biBitfields, 0)
	if dibBitfieldsToImage(bmi, nil) != nil {
		t.Fatal("huge should be nil")
	}
	// top-down negative height
	bmi = bCat(bih(1, -1, 32, biBitfields, 0), bU32(0xFF0000), bU32(0xFF00), bU32(0xFF))
	bits := []byte{3, 2, 1, 0}
	img := dibBitfieldsToImage(bmi, bits)
	if img == nil {
		t.Fatal("top-down expected image")
	}
	if c := img.At(0, 0).(color.RGBA); c.R != 1 || c.G != 2 || c.B != 3 || c.A != 255 {
		t.Fatalf("pixel: %v", c)
	}
	// bottom-up 16bpp
	bmi = bCat(bih(1, 2, 16, biBitfields, 0), bU32(0xF800), bU32(0x07E0), bU32(0x001F))
	bits = make([]byte, 8)
	binary.LittleEndian.PutUint16(bits[0:], 0xF800) // bottom row -> red
	binary.LittleEndian.PutUint16(bits[4:], 0x001F) // top row -> blue
	img = dibBitfieldsToImage(bmi, bits)
	if img == nil {
		t.Fatal("16bpp expected image")
	}
	if c := img.At(0, 0).(color.RGBA); c.R != 0 || c.B != 255 {
		t.Fatalf("top row: %v", c)
	}
	if c := img.At(0, 1).(color.RGBA); c.B != 0 || c.R != 255 {
		t.Fatalf("bottom row: %v", c)
	}
	// biSize == 40 and len(bmi) < 52
	bmiShort := bih(1, 1, 32, biBitfields, 0)
	if dibBitfieldsToImage(bmiShort, bits) != nil {
		t.Fatal("biSize40 short should be nil")
	}
	// biSize == 56 in-header masks
	bmi56 := make([]byte, 56)
	binary.LittleEndian.PutUint32(bmi56[0:], 56)
	binary.LittleEndian.PutUint32(bmi56[4:], 1)
	binary.LittleEndian.PutUint32(bmi56[8:], 1)
	binary.LittleEndian.PutUint16(bmi56[14:], 32)
	binary.LittleEndian.PutUint32(bmi56[16:], biBitfields)
	binary.LittleEndian.PutUint32(bmi56[40:], 0xFF0000)
	binary.LittleEndian.PutUint32(bmi56[44:], 0xFF00)
	binary.LittleEndian.PutUint32(bmi56[48:], 0xFF)
	if img := dibBitfieldsToImage(bmi56, []byte{3, 2, 1, 0}); img == nil {
		t.Fatal("biSize56 expected image")
	}
	// biSize == 48 unsupported
	bmi48 := make([]byte, 48)
	binary.LittleEndian.PutUint32(bmi48[0:], 48)
	binary.LittleEndian.PutUint32(bmi48[4:], 1)
	binary.LittleEndian.PutUint32(bmi48[8:], 1)
	binary.LittleEndian.PutUint16(bmi48[14:], 32)
	binary.LittleEndian.PutUint32(bmi48[16:], biBitfields)
	if dibBitfieldsToImage(bmi48, []byte{1, 2, 3, 0}) != nil {
		t.Fatal("biSize48 should be nil")
	}
	// zero mask
	bmiZero := bCat(bih(1, 1, 32, biBitfields, 0), bU32(0), bU32(0), bU32(0))
	if dibBitfieldsToImage(bmiZero, []byte{1, 2, 3, 0}) != nil {
		t.Fatal("zero mask should be nil")
	}
	// pix == nil and maskOff >= len(bmi)
	bmiNoPix := bCat(bih(1, 1, 32, biBitfields, 0), bU32(0xFF0000), bU32(0xFF00), bU32(0xFF))
	// here maskOff=52 == len(bmi)=52, no bits
	if dibBitfieldsToImage(bmiNoPix, nil) != nil {
		t.Fatal("no pixel data should be nil")
	}
	// pix == nil but maskOff < len(bmi): append pixel data inside bmi
	bmiInline := bCat(bmiNoPix, []byte{3, 2, 1, 0})
	if img := dibBitfieldsToImage(bmiInline, nil); img == nil {
		t.Fatal("inline pixel data expected image")
	}
	// insufficient pixel data
	if dibBitfieldsToImage(bmiNoPix, []byte{1}) != nil {
		t.Fatal("short pixel data should be nil")
	}
}

func TestDIBMaskChannel(t *testing.T) {
	if maskChannel(0xFF, 0) != 0 {
		t.Fatal("zero mask")
	}
	if got := maskChannel(0x0F, 0x0F); got != 255 {
		t.Fatalf("nibble: %d", got)
	}
	if got := maskChannel(0x7, 0x0F); got != 119 {
		t.Fatalf("nibble mid: %d", got)
	}
	if got := maskChannel(0x1200, 0xFF00); got != 0x12 {
		t.Fatalf("byte channel: %d", got)
	}
	if got := maskChannel(0xAB00, 0xFF00); got != 0xAB {
		t.Fatalf("byte channel 2: %d", got)
	}
	if got := maskChannel(0x7F0000, 0x7C0000); got != 255 {
		t.Fatalf("5bit channel: %d", got)
	}
}

// ---------- dibToBMP / decodeRasterBlob ----------

func TestDIBToBMPVariants(t *testing.T) {
	if dibToBMP(make([]byte, 10)) != nil {
		t.Fatal("short should be nil")
	}
	// 1bpp, 4bpp, 8bpp (clrUsed 0 and non-zero), 16/24/32bpp, bitfields
	cases := []struct {
		dib     []byte
		wantOff uint32
	}{
		{bih(1, 1, 1, biRGB, 0), 14 + 40 + 8},
		{bih(1, 1, 4, biRGB, 0), 14 + 40 + 64},
		{bih(1, 1, 8, biRGB, 0), 14 + 40 + 1024},
		{bih(1, 1, 8, biRGB, 4), 14 + 40 + 16},
		{bih(1, 1, 24, biRGB, 0), 14 + 40},
		{bih(1, 1, 32, biRGB, 3), 14 + 40 + 12},
		{bCat(bih(1, 1, 32, biBitfields, 0), make([]byte, 12)), 14 + 40 + 12},
		{bih(1, 1, 32, biBitfields, 0), 14 + 40 + 12},
		{bih(1, 1, 7, biRGB, 0), 14 + 40},
	}
	for i, c := range cases {
		out := dibToBMP(c.dib)
		if out == nil || out[0] != 'B' || out[1] != 'M' {
			t.Fatalf("case %d: bad output", i)
		}
		if got := binary.LittleEndian.Uint32(out[10:14]); got != c.wantOff {
			t.Fatalf("case %d: off=%d want %d", i, got, c.wantOff)
		}
	}
}

func TestDIBDecodeRasterBlob(t *testing.T) {
	// BMP
	if img := decodeRasterBlob(grayBMP()); img == nil {
		t.Fatal("BMP blob")
	}
	// invalid BM (falls through to image.Decode and DIB)
	bad := make([]byte, 30)
	bad[0], bad[1] = 'B', 'M'
	if img := decodeRasterBlob(bad); img != nil {
		t.Fatal("invalid BM should be nil")
	}
	// PNG
	if img := decodeRasterBlob(encodePNG(t)); img == nil {
		t.Fatal("PNG blob")
	}
	// JPEG
	if img := decodeRasterBlob(encodeJPEG(t)); img == nil {
		t.Fatal("JPEG blob")
	}
	// GIF
	if img := decodeRasterBlob(encodeGIF(t)); img == nil {
		t.Fatal("GIF blob")
	}
	// raw DIB (>= 40 bytes)
	if img := decodeRasterBlob(bCat(bih(1, 1, 24, biRGB, 0), []byte{1, 2, 3, 0})); img == nil {
		t.Fatal("raw DIB blob")
	}
	// too short
	if img := decodeRasterBlob([]byte{1, 2, 3}); img != nil {
		t.Fatal("short blob should be nil")
	}
}

// ---------- scanEmbeddedRaster / ExtractLargestBitmap / recordBitmap / extractRecordDIB ----------

func TestScanEmbeddedRasterFormats(t *testing.T) {
	// PNG
	if img := scanEmbeddedRaster(bCat([]byte{0, 1, 2}, encodePNG(t))); img == nil {
		t.Fatal("PNG scan")
	}
	// JPEG
	if img := scanEmbeddedRaster(bCat([]byte{9, 9}, encodeJPEG(t))); img == nil {
		t.Fatal("JPEG scan")
	}
	// BMP
	if img := scanEmbeddedRaster(bCat([]byte{7, 7}, grayBMP())); img == nil {
		t.Fatal("BM scan")
	}
	// DIB with biSize 40 (len >= 40 so i+4<len triggers)
	dib := bCat(bih(1, 1, 24, biRGB, 0), []byte{1, 2, 3, 0})
	if img := scanEmbeddedRaster(dib); img == nil {
		t.Fatal("DIB40 scan")
	}
	// DIB with biSize 108 and 124: build a valid 40-byte-compatible header with biSize claim;
	// for the scan to decode, dibToImage needs len>=40 and valid fields.
	for _, sz := range []uint32{108, 124} {
		d := bCat(bih(1, 1, 24, biRGB, 0), make([]byte, 200))
		binary.LittleEndian.PutUint32(d[0:], sz)
		if img := scanEmbeddedRaster(d); img != nil {
			// dibToImage may fail due to unknown biSize -> acceptable path.
			_ = img
		}
	}
	// invalid blobs only -> nil
	if img := scanEmbeddedRaster(make([]byte, 64)); img != nil {
		t.Fatal("invalid scan should be nil")
	}
	// largest wins
	small := encodePNG(t)
	large := func() []byte {
		img := image.NewRGBA(image.Rect(0, 0, 4, 4))
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatalf("png: %v", err)
		}
		return buf.Bytes()
	}()
	got := scanEmbeddedRaster(bCat(small, []byte{0, 0, 0, 0}, large))
	if got == nil || got.Bounds().Dx() != 4 {
		t.Fatalf("expected largest 4x4, got %v", got)
	}
}

func TestDIBRecordBitmapAndExtract(t *testing.T) {
	if img := recordBitmap(nil, EMR_COMMENT); img != nil {
		t.Fatal("non-bitmap record should be nil")
	}
	// short record but len > 8 -> scanEmbeddedRaster
	shortRec := bCat(make([]byte, 8), encodePNG(t))
	if img := recordBitmap(shortRec, EMR_STRETCHDIBITS); img == nil {
		t.Fatal("short record scan")
	}
	// short record with len <= 8
	if img := recordBitmap(make([]byte, 8), EMR_STRETCHDIBITS); img != nil {
		t.Fatal("tiny record should be nil")
	}
	// invalid BM signature inside scan -> try sees nil and returns
	if img := scanEmbeddedRaster(bCat([]byte{'B', 'M'}, make([]byte, 64))); img != nil {
		t.Fatalf("invalid BM should not decode: %v", img)
	}
	// record with 8 < len < 64 falls back to scanning rec[8:]
	rawDIB := bCat(bih(1, 1, 24, biRGB, 0), []byte{1, 2, 3, 0})
	shortMid := bCat(make([]byte, 8), rawDIB)
	if len(shortMid) >= 64 {
		t.Fatalf("test assumption: dib too large (%d)", len(shortMid))
	}
	if img := extractRecordDIB(shortMid); img == nil {
		t.Fatal("mid-size record scan expected image")
	}
	// long record with valid embedded DIB offsets (48/52/56/60)
	bmi := bih(1, 1, 24, biRGB, 0)
	bits := []byte{1, 2, 3, 0}
	rec := make([]byte, 64)
	offBmi := 64
	offBits := offBmi + len(bmi)
	rec = append(rec, bmi...)
	rec = append(rec, bits...)
	binary.LittleEndian.PutUint32(rec[48:], uint32(offBmi))
	binary.LittleEndian.PutUint32(rec[52:], uint32(len(bmi)))
	binary.LittleEndian.PutUint32(rec[56:], uint32(offBits))
	binary.LittleEndian.PutUint32(rec[60:], uint32(len(bits)))
	img := extractRecordDIB(rec)
	if img == nil || img.Bounds().Dx() != 1 {
		t.Fatalf("embedded DIB: %v", img)
	}
	// invalid offsets -> fallback scan of rec[8:]
	if img := extractRecordDIB(make([]byte, 64)); img != nil {
		t.Fatal("zero offsets should be nil")
	}
	// valid bmi but missing bits fields
	rec2 := append([]byte(nil), rec...)
	rec2[56], rec2[57], rec2[58], rec2[59] = 0, 0, 0, 0
	rec2[60], rec2[61], rec2[62], rec2[63] = 0, 0, 0, 0
	// bits missing -> dibToImage expects pixel data inside bmi; likely nil -> fallback
	_ = extractRecordDIB(rec2)
	// bmi out of range
	rec3 := append([]byte(nil), rec...)
	binary.LittleEndian.PutUint32(rec3[48:], 9999)
	_ = extractRecordDIB(rec3)
	// out of range offsets fall back to scope scan; rec4 has valid bmi inside so it still decodes
	rec4 := append([]byte(nil), rec...)
	binary.LittleEndian.PutUint32(rec4[48:], 0)
	_ = extractRecordDIB(rec4)
}

func TestDIBExtractLargestBitmap(t *testing.T) {
	// non EMF
	if img := ExtractLargestBitmap([]byte{1, 2, 3}); img != nil {
		t.Fatal("non-EMF")
	}
	// EMF with a bitmap record
	bmi := bih(1, 1, 24, biRGB, 0)
	bits := []byte{1, 2, 3, 0}
	recBody := make([]byte, 64)
	offBmi := 64
	offBits := offBmi + len(bmi)
	recBody = append(recBody, bmi...)
	recBody = append(recBody, bits...)
	binary.LittleEndian.PutUint32(recBody[48:], uint32(offBmi))
	binary.LittleEndian.PutUint32(recBody[52:], uint32(len(bmi)))
	binary.LittleEndian.PutUint32(recBody[56:], uint32(offBits))
	binary.LittleEndian.PutUint32(recBody[60:], uint32(len(bits)))
	rec := emfRec(EMR_STRETCHDIBITS, recBody)
	data := buildEMF(rec)
	if img := ExtractLargestBitmap(data); img == nil {
		t.Fatal("expected embedded bitmap")
	}
	// size < 8 -> break, then fallback scan
	broken := buildEMF()
	binary.LittleEndian.PutUint32(broken[88+4:], 4)
	if img := ExtractLargestBitmap(broken); img != nil {
		t.Fatal("broken size should yield nil")
	}
	// off+size > len -> break
	overflow := buildEMF()
	binary.LittleEndian.PutUint32(overflow[88+4:], 99999)
	if img := ExtractLargestBitmap(overflow); img != nil {
		t.Fatal("overflow size should yield nil")
	}
	// two bitmaps: largest selected
	small := encodePNG(t)
	big := func() []byte {
		img := image.NewRGBA(image.Rect(0, 0, 6, 6))
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatalf("png: %v", err)
		}
		return buf.Bytes()
	}()
	comm := emfRec(EMR_COMMENT, big)
	data2 := buildEMF(comm)
	// put PNG inside a comment payload: records are scanned by type; comment is not bitmap -> fallback scan
	if img := ExtractLargestBitmap(data2); img == nil || img.Bounds().Dx() != 6 {
		t.Fatalf("fallback scan expected 6x6, got %v", img)
	}
	_ = small
}

// ---------- dibToImage ----------

func TestDIBToImageBranches(t *testing.T) {
	if dibToImage(make([]byte, 10), nil) != nil {
		t.Fatal("short bmi should be nil")
	}
	// bitfields fast path
	bmi := bCat(bih(1, 1, 32, biBitfields, 0), bU32(0xFF0000), bU32(0xFF00), bU32(0xFF))
	if img := dibToImage(bmi, []byte{3, 2, 1, 0}); img == nil {
		t.Fatal("bitfields path")
	}
	// bits non-empty, uncompressed 24bpp
	bmi24 := bih(1, 1, 24, biRGB, 0)
	if img := dibToImage(bmi24, []byte{1, 2, 3, 0}); img == nil {
		t.Fatal("with bits")
	}
	// bits empty, uncompressed 24bpp with pixel data embedded in bmi
	inline := bCat(bmi24, []byte{1, 2, 3, 0})
	if img := dibToImage(inline, nil); img == nil {
		t.Fatal("inline pixels")
	}
	// decodeBMP fails -> nil
	if img := dibToImage(bih(0, 0, 24, biRGB, 0), nil); img != nil {
		t.Fatal("invalid bmi should be nil")
	}
}

func TestDIBLimitsEnforcement(t *testing.T) {
	// extractLargestBitmap breaks when MaxRecords is exceeded.
	bmi := bih(1, 1, 24, biRGB, 0)
	bits := []byte{1, 2, 3, 0}
	body := make([]byte, 64)
	offBmi := 64
	offBits := offBmi + len(bmi)
	body = append(body, bmi...)
	body = append(body, bits...)
	binary.LittleEndian.PutUint32(body[48:], uint32(offBmi))
	binary.LittleEndian.PutUint32(body[52:], uint32(len(bmi)))
	binary.LittleEndian.PutUint32(body[56:], uint32(offBits))
	binary.LittleEndian.PutUint32(body[60:], uint32(len(bits)))
	data := buildEMF(emfRec(EMR_STRETCHDIBITS, body), emfRec(EMR_STRETCHDIBITS, body))
	if img := extractLargestBitmap(data, Limits{MaxRecords: 1}); img != nil {
		t.Fatalf("MaxRecords break should yield nil, got %v", img)
	}
	if img := extractLargestBitmap(data, Limits{MaxRecords: 2}); img == nil {
		t.Fatal("MaxRecords=2 should decode")
	}

	// scanEmbeddedRasterLimits honours MaxRecords as attempt cap.
	png := encodePNG(t)
	badSig := []byte{0x89, 'P', 'N', 'G', 0, 0, 0, 0, 0, 0}
	if img := scanEmbeddedRasterLimits(bCat(badSig, png), Limits{MaxRecords: 1}); img != nil {
		t.Fatal("attempt scan with MaxRecords=1 should stop after failed first blob")
	}
	if img := scanEmbeddedRasterLimits(bCat(badSig, png), DefaultLimits()); img == nil {
		t.Fatal("default attempts should find later PNG")
	}
	// First attempt at offset 0 succeeds within MaxRecords=1.
	if img := scanEmbeddedRasterLimits(png, Limits{MaxRecords: 1}); img == nil {
		t.Fatal("MaxRecords=1 should decode PNG at offset 0")
	}

	// dibBitfieldsToImageLimits pixel cap (stride*h > MaxImagePixels but <= MaxImageBytes).
	bmiBF := bCat(bih(4, 4, 32, biBitfields, 0), bU32(0xFF0000), bU32(0xFF00), bU32(0xFF))
	if img := dibBitfieldsToImageLimits(bmiBF, make([]byte, 4*4*4), Limits{MaxImagePixels: 4, MaxImageBytes: 1 << 20}); img != nil {
		t.Fatal("bitfields pixel cap not enforced")
	}
	if img := dibBitfieldsToImageLimits(bmiBF, make([]byte, 4*4*4), Limits{MaxImagePixels: 16, MaxImageBytes: 1 << 20}); img != nil {
		t.Fatal("bitfields stride pixel cap not enforced")
	}
	if img := dibBitfieldsToImageLimits(bmiBF, make([]byte, 4*4*4), Limits{MaxImagePixels: 1 << 20, MaxImageBytes: 16}); img != nil {
		t.Fatal("bitfields byte cap not enforced")
	}
	if img := dibBitfieldsToImageLimits(bmiBF, make([]byte, 4*4*4), DefaultLimits()); img == nil {
		t.Fatal("bitfields default should decode")
	}

	// dibToBMPLimits MaxImageBytes.
	if out := dibToBMPLimits(bih(1, 1, 24, biRGB, 0), Limits{MaxImageBytes: 40}); out != nil {
		t.Fatal("dibToBMP should reject oversized dib")
	}
	if out := dibToBMPLimits(bih(1, 1, 24, biRGB, 0), DefaultLimits()); out == nil {
		t.Fatal("dibToBMP default should succeed")
	}

	// dibToBMPLimits rejects bfOffBits beyond uint32 range.
	hugeClr := bih(1, 1, 8, biRGB, 0x40000000)
	if out := dibToBMPLimits(hugeClr, DefaultLimits()); out != nil {
		t.Fatal("huge clrUsed should overflow bfOffBits -> nil")
	}

	// decodeRasterBlobLimits PNG config pixel cap.
	if img := decodeRasterBlobLimits(png, Limits{MaxImagePixels: 1}); img != nil {
		t.Fatal("PNG pixel cap not enforced")
	}
	if img := decodeRasterBlobLimits(png, Limits{MaxImageBytes: 4}); img != nil {
		t.Fatal("PNG byte cap not enforced")
	}
	if img := decodeRasterBlobLimits(png, DefaultLimits()); img == nil {
		t.Fatal("PNG default should decode")
	}
}
