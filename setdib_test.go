package emf

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"
)

// ---------- EMR_SETDIBITSTODEVICE (type 80) 契约测试辅助 ----------

// sdSpec 描述一条 EMR_SETDIBITSTODEVICE 的头部字段与 DIB 负载。
type sdSpec struct {
	Bounds       RectL
	XDest, YDest int32
	XSrc, YSrc   int32
	CX, CY       int32
	Usage        uint32
	Start, Scans int32
	Bmi, Bits    []byte
}

// sdRecord 按 MS-EMF §2.3.11 布局编码：76 字节固定头 + 4 对齐的 DIB 头 + 位数据。
func sdRecord(sp sdSpec) []byte {
	bmi := bPad4(append([]byte(nil), sp.Bmi...))
	bits := sp.Bits
	const offBmi = 76
	offBits := offBmi + len(bmi)
	total := offBits + len(bits)
	body := bCat(
		bI32(sp.Bounds.Left), bI32(sp.Bounds.Top), bI32(sp.Bounds.Right), bI32(sp.Bounds.Bottom),
		bI32(sp.XDest), bI32(sp.YDest), bI32(sp.XSrc), bI32(sp.YSrc), bI32(sp.CX), bI32(sp.CY),
		bU32(offBmi), bU32(uint32(len(sp.Bmi))), bU32(uint32(offBits)), bU32(uint32(len(bits))),
		bU32(sp.Usage), bI32(sp.Start), bI32(sp.Scans),
	)
	if len(body) != 68 {
		panic("sdRecord: header body must be 68 bytes")
	}
	return bCat(bU32(80), bU32(uint32(total)), body, bmi, bits)
}

func sdPut(rec []byte, off int, v uint32) {
	binary.LittleEndian.PutUint32(rec[off:off+4], v)
}

// sdHeader 构造 BITMAPINFOHEADER 家族（biSize=size，其余字节为零）。
func sdHeader(size uint32, w, h int32, planes, bpp uint16, comp, clrUsed uint32) []byte {
	n := int(size)
	if n < 36 {
		// 仅用于构造被拒绝的非标准 biSize，保证头部本身可写下通用字段。
		n = 36
	}
	hdr := make([]byte, n)
	binary.LittleEndian.PutUint32(hdr[0:4], size)
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(w))
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(h))
	binary.LittleEndian.PutUint16(hdr[12:14], planes)
	binary.LittleEndian.PutUint16(hdr[14:16], bpp)
	binary.LittleEndian.PutUint32(hdr[16:20], comp)
	binary.LittleEndian.PutUint32(hdr[32:36], clrUsed)
	return hdr
}

// sdCoreHeader 构造 12 字节 BITMAPCOREHEADER。
func sdCoreHeader(w, h int16, planes, bpp uint16) []byte {
	hdr := make([]byte, 12)
	binary.LittleEndian.PutUint32(hdr[0:4], 12)
	binary.LittleEndian.PutUint16(hdr[4:6], uint16(w))
	binary.LittleEndian.PutUint16(hdr[6:8], uint16(h))
	binary.LittleEndian.PutUint16(hdr[8:10], planes)
	binary.LittleEndian.PutUint16(hdr[10:12], bpp)
	return hdr
}

// sdWithMasks 在头部后追加 3 个颜色掩码（BI_BITFIELDS 的 40 字节头写法）。
func sdWithMasks(hdr []byte, r, g, b uint32) []byte {
	return bCat(hdr, bU32(r), bU32(g), bU32(b))
}

// sdSetMasks 在头部偏移 40 处就地写入颜色掩码（52/56/108/124 头）。
func sdSetMasks(hdr []byte, r, g, b uint32) []byte {
	binary.LittleEndian.PutUint32(hdr[40:44], r)
	binary.LittleEndian.PutUint32(hdr[44:48], g)
	binary.LittleEndian.PutUint32(hdr[48:52], b)
	return hdr
}

// sdPalette 生成 n 个调色板项：B=i*7+1, G=i*5+2, R=i*11+3, 保留字节 0x5A。
func sdPalette(n int) []byte {
	out := make([]byte, 0, n*4)
	for i := 0; i < n; i++ {
		out = append(out, byte(i*7+1), byte(i*5+2), byte(i*11+3), 0x5A)
	}
	return out
}

func sdPalRGBA(i int) color.RGBA {
	return color.RGBA{R: byte(i*11 + 3), G: byte(i*5 + 2), B: byte(i*7 + 1), A: 255}
}

func sdStride(w, bpp int) int { return sdAlign(w * bpp) }

func sdAlign(bits int) int { return ((bits + 31) / 32) * 4 }

// sdPack24 把 RGB 行打包为 BGR 存储序的 24bpp 位数据，行间距 4 字节对齐。
func sdPack24(w int, rows [][][3]byte) []byte {
	stride := sdStride(w, 24)
	out := make([]byte, stride*len(rows))
	for y, row := range rows {
		base := y * stride
		for x := 0; x < w && x < len(row); x++ {
			o := base + x*3
			out[o], out[o+1], out[o+2] = row[x][2], row[x][1], row[x][0]
		}
	}
	return out
}

func sdBGRA(b, g, r, fourth byte) uint32 {
	return uint32(b) | uint32(g)<<8 | uint32(r)<<16 | uint32(fourth)<<24
}

func sdPack32(w int, rows [][]uint32) []byte {
	stride := sdStride(w, 32)
	out := make([]byte, stride*len(rows))
	for y, row := range rows {
		for x := 0; x < w && x < len(row); x++ {
			binary.LittleEndian.PutUint32(out[y*stride+x*4:], row[x])
		}
	}
	return out
}

func sdPack16(w int, rows [][]uint16) []byte {
	stride := sdStride(w, 16)
	out := make([]byte, stride*len(rows))
	for y, row := range rows {
		for x := 0; x < w && x < len(row); x++ {
			binary.LittleEndian.PutUint16(out[y*stride+x*2:], row[x])
		}
	}
	return out
}

// sdPackIndexed 把调色板索引行按 1/2/4/8bpp 行内高位在前的位序打包。
func sdPackIndexed(w, bpp int, rows [][]int) []byte {
	stride := sdStride(w, bpp)
	out := make([]byte, stride*len(rows))
	for y, row := range rows {
		base := y * stride
		for x := 0; x < w && x < len(row); x++ {
			idx := row[x]
			switch bpp {
			case 8:
				out[base+x] = byte(idx)
			case 4:
				if x%2 == 0 {
					out[base+x/2] |= byte(idx&0x0F) << 4
				} else {
					out[base+x/2] |= byte(idx & 0x0F)
				}
			case 2:
				out[base+x/4] |= byte(idx&3) << uint(6-2*(x%4))
			case 1:
				out[base+x/8] |= byte(idx&1) << uint(7-x%8)
			}
		}
	}
	return out
}

func sdLim() Limits { return DefaultLimits() }

func sdCheckRows(t *testing.T, label string, got, want []dibScanRow) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %d rows %s, want %d rows %s", label, len(got), sdRowsBrief(got), len(want), sdRowsBrief(want))
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.X != w.X || g.Y != w.Y {
			t.Fatalf("%s: row %d at (%d,%d), want (%d,%d)", label, i, g.X, g.Y, w.X, w.Y)
		}
		if len(g.Pix) != len(w.Pix) {
			t.Fatalf("%s: row %d has %d pixels, want %d", label, i, len(g.Pix), len(w.Pix))
		}
		for j := range w.Pix {
			if g.Pix[j] != w.Pix[j] {
				t.Fatalf("%s: row %d pixel %d = %+v, want %+v", label, i, j, g.Pix[j], w.Pix[j])
			}
		}
	}
}

func sdRowsBrief(rows []dibScanRow) string {
	s := "["
	for i, r := range rows {
		if i > 0 {
			s += " "
		}
		s += fmt.Sprintf("(%d,%d)x%d", r.X, r.Y, len(r.Pix))
	}
	return s + "]"
}

func sdRGBRow(x, y int32, row [][3]byte) dibScanRow {
	pix := make([]color.RGBA, len(row))
	for i, c := range row {
		pix[i] = color.RGBA{R: c[0], G: c[1], B: c[2], A: 255}
	}
	return dibScanRow{X: x, Y: y, Pix: pix}
}

// sdSampleRows 是 3 行 5 列的 24bpp 样例图（行序即存储序，行 0 在内存最前）。
func sdSampleRows() [][][3]byte {
	return [][][3]byte{
		{{241, 17, 19}, {37, 207, 65}, {84, 109, 199}, {233, 181, 41}, {51, 47, 223}},
		{{29, 61, 235}, {149, 187, 77}, {7, 103, 139}, {219, 11, 167}, {91, 211, 113}},
		{{201, 79, 29}, {69, 229, 149}, {121, 17, 211}, {17, 191, 235}, {191, 67, 107}},
	}
}

func sdBaseSpec() sdSpec {
	return sdSpec{
		Bounds: RectL{1, 2, 21, 12},
		XDest:  7, YDest: 8, CX: 5, CY: 3,
		Bmi:   sdHeader(40, 5, 3, 1, 24, biRGB, 0),
		Bits:  sdPack24(5, sdSampleRows()),
		Scans: 3,
	}
}

type sdRowWant struct {
	Src int
	J   int32
	SX  int
	N   int
}

// sdWantBU3 是 3×5 样例行在向上位图下按行号放置的期望：存储行 k 放到 j=2-k。
func sdWantBU3(sx, n int) []sdRowWant {
	return []sdRowWant{{0, 2, sx, n}, {1, 1, sx, n}, {2, 0, sx, n}}
}

// sdWantBU24 是 sdBaseSpec 的 3×5 样例在向上位图下的期望行：存储行 k 落在
// Y=bt+(2-k)=4-k，X 取 rclBounds.Left。
func sdWantBU24(sx, n int) []dibScanRow {
	rows := sdSampleRows()
	return []dibScanRow{
		sdRGBRow(1, 4, rows[0][sx:sx+n]),
		sdRGBRow(1, 3, rows[1][sx:sx+n]),
		sdRGBRow(1, 2, rows[2][sx:sx+n]),
	}
}

func TestSetDIBDecodeScanlinePlacement(t *testing.T) {
	rows := sdSampleRows()
	const bt = int32(3)
	for _, tc := range []struct {
		name         string
		h            int32
		cys, ys      int32
		start, scans int32
		xs, cxs      int32
		bitRows      int
		bl           int32
		want         []sdRowWant
	}{
		{"bottom-up rows start at bt+cySrc-1", 3, 3, 0, 0, 3, 0, 5, 3, 2, sdWantBU3(0, 5)},
		{"top-down rows start at bt", -3, 3, 0, 0, 3, 0, 5, 3, 2, []sdRowWant{{0, 0, 0, 5}, {1, 1, 0, 5}, {2, 2, 0, 5}}},
		{"bottom-up start scan selects storage rows", 3, 3, 0, 1, 2, 0, 5, 3, 2, []sdRowWant{{0, 1, 0, 5}, {1, 0, 0, 5}}},
		{"top-down start scan skips storage rows", -3, 3, 0, 1, 2, 0, 5, 3, 2, []sdRowWant{{1, 0, 0, 5}}},
		{"top-down start beyond scans draws nothing", -3, 3, 0, 2, 2, 0, 5, 3, 2, nil},
		{"bottom-up start beyond scans clamps at top", 3, 3, 0, 2, 2, 0, 5, 3, 2, []sdRowWant{{0, 0, 0, 5}}},
		{"scan count limits stored rows", 3, 3, 0, 0, 1, 0, 5, 3, 2, []sdRowWant{{0, 2, 0, 5}}},
		{"scans above supplied rows are truncated", 3, 3, 0, 0, 5, 0, 5, 2, 2, []sdRowWant{{0, 2, 0, 5}, {1, 1, 0, 5}}},
		{"larger cySrc shifts bottom-up rows up", 3, 5, 0, 0, 3, 0, 5, 3, 2, []sdRowWant{{0, 4, 0, 5}, {1, 3, 0, 5}, {2, 2, 0, 5}}},
		{"smaller cySrc drops rows above fold", 3, 2, 0, 0, 3, 0, 5, 3, 2, []sdRowWant{{0, 1, 0, 5}, {1, 0, 0, 5}}},
		{"positive ySrc shifts bottom-up rows up", 3, 3, 1, 0, 3, 0, 5, 3, 2, []sdRowWant{{1, 2, 0, 5}, {2, 1, 0, 5}}},
		{"negative ySrc shifts bottom-up rows down", 3, 3, -1, 0, 3, 0, 5, 3, 2, []sdRowWant{{0, 1, 0, 5}, {1, 0, 0, 5}}},
		{"larger cySrc shifts top-down rows down", -3, 5, 0, 0, 3, 0, 5, 3, 2, []sdRowWant{{0, 2, 0, 5}, {1, 3, 0, 5}, {2, 4, 0, 5}}},
		{"top-down start scans combine with cySrc offset", -3, 5, 0, 1, 3, 0, 5, 3, 2, []sdRowWant{{1, 2, 0, 5}, {2, 3, 0, 5}}},
		{"top-down clip at top of destination", -3, 2, 0, 0, 3, 0, 5, 3, 2, []sdRowWant{{1, 0, 0, 5}, {2, 1, 0, 5}}},
		{"negative bounds left moves bottom-up down one row", 3, 3, 0, 0, 3, 0, 5, 3, -4, []sdRowWant{{1, 2, 0, 5}, {2, 1, 0, 5}}},
		{"negative bounds left shift with larger cySrc", 3, 5, 0, 0, 3, 0, 5, 3, -1, []sdRowWant{{1, 4, 0, 5}, {2, 3, 0, 5}}},
		{"negative bounds left leaves top-down rows alone", -3, 3, 0, 0, 3, 0, 5, 3, -4, []sdRowWant{{0, 0, 0, 5}, {1, 1, 0, 5}, {2, 2, 0, 5}}},
		{"xSrc interior window", 3, 3, 0, 0, 3, 2, 2, 3, 2, sdWantBU3(2, 2)},
		{"negative xSrc trims left columns", 3, 3, 0, 0, 3, -1, 3, 3, 2, sdWantBU3(0, 2)},
		{"negative xSrc wider than cxSrc", 3, 3, 0, 0, 3, -1, 2, 3, 2, sdWantBU3(0, 1)},
		{"cxSrc larger than bitmap with positive xSrc", 3, 3, 0, 0, 3, 1, 10, 3, 2, sdWantBU3(1, 4)},
		{"cxSrc larger than bitmap with negative xSrc", 3, 3, 0, 0, 3, -1, 10, 3, 2, sdWantBU3(0, 5)},
		{"cxSrc larger than bitmap from origin", 3, 3, 0, 0, 3, 0, 10, 3, 2, sdWantBU3(0, 5)},
		{"xSrc near right edge truncates to width", 3, 3, 0, 0, 3, 4, 2, 3, 2, sdWantBU3(4, 1)},
		{"xSrc at width draws nothing", 3, 3, 0, 0, 3, 5, 2, 3, 2, nil},
		{"xSrc past width draws nothing", 3, 3, 0, 0, 3, 6, 2, 3, 2, nil},
		{"negative xSrc beyond cxSrc draws nothing", 3, 3, 0, 0, 3, -3, 2, 3, 2, nil},
		{"deeply negative xSrc draws nothing", 3, 3, 0, 0, 3, -10, 3, 3, 2, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := sdRecord(sdSpec{
				Bounds: RectL{Left: tc.bl, Top: bt, Right: tc.bl + 100, Bottom: bt + 100},
				XDest:  77, YDest: -66, XSrc: tc.xs, YSrc: tc.ys, CX: tc.cxs, CY: tc.cys,
				Bmi:   sdHeader(40, 5, tc.h, 1, 24, biRGB, 0),
				Bits:  sdPack24(5, rows[:tc.bitRows]),
				Scans: tc.scans, Start: tc.start,
			})
			got := decodeSetDIBRows(rec, sdLim())
			dxStart := 0
			if tc.xs < 0 {
				dxStart = int(-tc.xs)
			}
			want := make([]dibScanRow, 0, len(tc.want))
			for _, w := range tc.want {
				want = append(want, sdRGBRow(tc.bl+int32(dxStart), bt+w.J, rows[w.Src][w.SX:w.SX+w.N]))
			}
			sdCheckRows(t, tc.name, got, want)
		})
	}
}

// sdRunRow 解码单行（cys=1、scans=1）并断言其落在 rclBounds 左上角。
func sdRunRow(t *testing.T, name string, bmi, bits []byte, w int, lim Limits, want ...color.RGBA) {
	t.Helper()
	rec := sdRecord(sdSpec{
		Bounds: RectL{4, 5, 60, 60},
		CX:     int32(w), CY: 1,
		Bmi: bmi, Bits: bits, Scans: 1,
	})
	got := decodeSetDIBRows(rec, lim)
	sdCheckRows(t, name, got, []dibScanRow{{X: 4, Y: 5, Pix: want}})
}

// ---------- 像素格式：调色板、16/24/32bpp、BI_BITFIELDS ----------

func TestSetDIBPaletteBitDepths(t *testing.T) {
	c := func(r, g, b uint8) color.RGBA { return color.RGBA{R: r, G: g, B: b, A: 255} }
	t.Run("1bpp msb first", func(t *testing.T) {
		bmi := bCat(sdHeader(40, 5, 1, 1, 1, biRGB, 0), sdPalette(2))
		bits := sdPackIndexed(5, 1, [][]int{{1, 0, 1, 1, 0}})
		if bits[0]&0xF8 != 0xB0 {
			t.Fatalf("packing check: got byte %#02x", bits[0])
		}
		sdRunRow(t, "1bpp", bmi, bits, 5, sdLim(),
			sdPalRGBA(1), sdPalRGBA(0), sdPalRGBA(1), sdPalRGBA(1), sdPalRGBA(0))
	})
	t.Run("2bpp two bits per pixel", func(t *testing.T) {
		bmi := bCat(sdHeader(40, 5, 1, 1, 2, biRGB, 0), sdPalette(4))
		bits := sdPackIndexed(5, 2, [][]int{{0, 1, 2, 3, 2}})
		sdRunRow(t, "2bpp", bmi, bits, 5, sdLim(),
			sdPalRGBA(0), sdPalRGBA(1), sdPalRGBA(2), sdPalRGBA(3), sdPalRGBA(2))
	})
	t.Run("4bpp high nibble first", func(t *testing.T) {
		bmi := bCat(sdHeader(40, 7, 1, 1, 4, biRGB, 16), sdPalette(16))
		bits := sdPackIndexed(7, 4, [][]int{{0, 15, 1, 14, 2, 7, 8}})
		sdRunRow(t, "4bpp", bmi, bits, 7, sdLim(),
			sdPalRGBA(0), sdPalRGBA(15), sdPalRGBA(1), sdPalRGBA(14), sdPalRGBA(2), sdPalRGBA(7), sdPalRGBA(8))
	})
	t.Run("4bpp default palette size", func(t *testing.T) {
		bmi := bCat(sdHeader(40, 3, 1, 1, 4, biRGB, 0), sdPalette(16))
		bits := sdPackIndexed(3, 4, [][]int{{9, 10, 15}})
		sdRunRow(t, "4bpp clrUsed=0", bmi, bits, 3, sdLim(), sdPalRGBA(9), sdPalRGBA(10), sdPalRGBA(15))
	})
	t.Run("8bpp full default palette", func(t *testing.T) {
		bmi := bCat(sdHeader(40, 5, 1, 1, 8, biRGB, 0), sdPalette(256))
		bits := sdPackIndexed(5, 8, [][]int{{0, 1, 127, 128, 255}})
		sdRunRow(t, "8bpp", bmi, bits, 5, sdLim(),
			sdPalRGBA(0), sdPalRGBA(1), sdPalRGBA(127), sdPalRGBA(128), sdPalRGBA(255))
	})
	t.Run("palette reserved byte ignored", func(t *testing.T) {
		pal := []byte{0x30, 0x20, 0x10, 0x00, 0x01, 0x02, 0x03, 0xFF}
		bmi := bCat(sdHeader(40, 2, 1, 1, 8, biRGB, 2), pal)
		bits := sdPackIndexed(2, 8, [][]int{{0, 1}})
		sdRunRow(t, "reserved", bmi, bits, 2, sdLim(), c(0x10, 0x20, 0x30), c(0x03, 0x02, 0x01))
	})
}

func TestSetDIBPaletteClampAndTruncation(t *testing.T) {
	black := color.RGBA{A: 255}
	t.Run("clrUsed below power of two clamps entries", func(t *testing.T) {
		bmi := bCat(sdHeader(40, 5, 1, 1, 8, biRGB, 5), sdPalette(16))
		bits := sdPackIndexed(5, 8, [][]int{{0, 4, 5, 6, 255}})
		sdRunRow(t, "clrUsed=5", bmi, bits, 5, sdLim(),
			sdPalRGBA(0), sdPalRGBA(4), black, black, black)
	})
	t.Run("non power of two clrUsed 8", func(t *testing.T) {
		bmi := bCat(sdHeader(40, 4, 1, 1, 8, biRGB, 8), sdPalette(8))
		bits := sdPackIndexed(4, 8, [][]int{{7, 8, 9, 3}})
		sdRunRow(t, "clrUsed=8", bmi, bits, 4, sdLim(), sdPalRGBA(7), black, black, sdPalRGBA(3))
	})
	t.Run("clrUsed above bit depth is capped", func(t *testing.T) {
		bmi := bCat(sdHeader(40, 4, 1, 1, 8, biRGB, 300), sdPalette(256))
		bits := sdPackIndexed(4, 8, [][]int{{255, 128, 0, 1}})
		sdRunRow(t, "clrUsed=300", bmi, bits, 4, sdLim(), sdPalRGBA(255), sdPalRGBA(128), sdPalRGBA(0), sdPalRGBA(1))
	})
	t.Run("4bpp clrUsed clamps nibble index", func(t *testing.T) {
		bmi := bCat(sdHeader(40, 4, 1, 1, 4, biRGB, 3), sdPalette(16))
		bits := sdPackIndexed(4, 4, [][]int{{2, 3, 0, 15}})
		sdRunRow(t, "4bpp clrUsed=3", bmi, bits, 4, sdLim(), sdPalRGBA(2), black, sdPalRGBA(0), black)
	})
	t.Run("missing palette entries keep zero alpha", func(t *testing.T) {
		bmi := sdHeader(40, 4, 1, 1, 8, biRGB, 0)
		bits := sdPackIndexed(4, 8, [][]int{{0, 1, 2, 255}})
		zero := color.RGBA{}
		sdRunRow(t, "header only", bmi, bits, 4, sdLim(), zero, zero, zero, zero)
	})
	t.Run("partially supplied palette leaves holes transparent", func(t *testing.T) {
		bmi := bCat(sdHeader(40, 4, 1, 1, 8, biRGB, 8), sdPalette(2))
		bits := sdPackIndexed(4, 8, [][]int{{0, 1, 2, 7}})
		zero := color.RGBA{}
		sdRunRow(t, "two entries", bmi, bits, 4, sdLim(), sdPalRGBA(0), sdPalRGBA(1), zero, zero)
	})
	t.Run("4bpp single palette entry", func(t *testing.T) {
		bmi := bCat(sdHeader(40, 2, 1, 1, 4, biRGB, 4), sdPalette(1))
		bits := sdPackIndexed(2, 4, [][]int{{0, 3}})
		sdRunRow(t, "one entry", bmi, bits, 2, sdLim(), sdPalRGBA(0), color.RGBA{})
	})
	t.Run("two bytes palette entry is not decoded", func(t *testing.T) {
		pal := []byte{0x30, 0x20, 0x10, 0x00, 0x03, 0x02, 0x01}
		bmi := bCat(sdHeader(40, 2, 1, 1, 8, biRGB, 3), pal)
		bits := sdPackIndexed(2, 8, [][]int{{0, 1}})
		sdRunRow(t, "partial entry", bmi, bits, 2, sdLim(), color.RGBA{R: 0x10, G: 0x20, B: 0x30, A: 255}, color.RGBA{})
	})
}

func TestSetDIBPaletteCoreHeader(t *testing.T) {
	t.Run("8bpp core header uses 4 byte palette stride", func(t *testing.T) {
		bmi := bCat(sdCoreHeader(5, 1, 1, 8), sdPalette(8))
		bits := sdPackIndexed(5, 8, [][]int{{0, 1, 2, 7, 9}})
		// 8bpp 核心头没有 clrUsed：逻辑调色板恒为 256 项，只填充记录内实际存在的
		// 8 项（每项按 4 字节步长读取），其余保持零值 RGBA。
		sdRunRow(t, "core 8bpp", bmi, bits, 5, sdLim(),
			sdPalRGBA(0), sdPalRGBA(1), sdPalRGBA(2), sdPalRGBA(7), color.RGBA{})
	})
	t.Run("core header default palette leaves missing entries transparent", func(t *testing.T) {
		bmi := bCat(sdCoreHeader(5, 1, 1, 8), sdPalette(8))
		bits := sdPackIndexed(5, 8, [][]int{{0, 1, 2, 7, 9}})
		sdRunRow(t, "core 8bpp default", bmi, bits, 5, sdLim(),
			sdPalRGBA(0), sdPalRGBA(1), sdPalRGBA(2), sdPalRGBA(7), color.RGBA{})
	})
	t.Run("4bpp core header", func(t *testing.T) {
		bmi := bCat(sdCoreHeader(7, 1, 1, 4), sdPalette(16))
		bits := sdPackIndexed(7, 4, [][]int{{0, 15, 1, 14, 2, 7, 8}})
		sdRunRow(t, "core 4bpp", bmi, bits, 7, sdLim(),
			sdPalRGBA(0), sdPalRGBA(15), sdPalRGBA(1), sdPalRGBA(14), sdPalRGBA(2), sdPalRGBA(7), sdPalRGBA(8))
	})
}

func TestSetDIB24BitRGB(t *testing.T) {
	row := sdSampleRows()[0]
	want := make([]color.RGBA, len(row))
	for i, c := range row {
		want[i] = color.RGBA{R: c[0], G: c[1], B: c[2], A: 255}
	}
	bmi := sdHeader(40, 5, 1, 1, 24, biRGB, 0)
	sdRunRow(t, "24bpp BGR storage", bmi, sdPack24(5, sdSampleRows()[:1]), 5, sdLim(), want...)
}

func TestSetDIB32BitRGB(t *testing.T) {
	bmi := sdHeader(40, 4, 1, 1, 32, biRGB, 0)
	bits := sdPack32(4, [][]uint32{
		{sdBGRA(10, 20, 30, 0x80), sdBGRA(1, 2, 3, 0x00), sdBGRA(255, 128, 64, 0x7F), sdBGRA(0, 0, 0, 0xFF)},
	})
	sdRunRow(t, "32bpp BI_RGB ignores fourth byte", bmi, bits, 4, sdLim(),
		color.RGBA{R: 30, G: 20, B: 10, A: 255},
		color.RGBA{R: 3, G: 2, B: 1, A: 255},
		color.RGBA{R: 64, G: 128, B: 255, A: 255},
		color.RGBA{R: 0, G: 0, B: 0, A: 255})
}

func TestSetDIB16Bit555(t *testing.T) {
	bmi := sdHeader(40, 8, 1, 1, 16, biRGB, 0)
	bits := sdPack16(8, [][]uint16{{0x7FFF, 0x0000, 0x0001, 0x7C00, 0x03E0, 0x001F, 0x4210, 0x8010}})
	sdRunRow(t, "16bpp 555", bmi, bits, 8, sdLim(),
		color.RGBA{R: 255, G: 255, B: 255, A: 255},
		color.RGBA{R: 0, G: 0, B: 0, A: 255},
		color.RGBA{R: 0, G: 0, B: 8, A: 255},
		color.RGBA{R: 255, G: 0, B: 0, A: 255},
		color.RGBA{R: 0, G: 255, B: 0, A: 255},
		color.RGBA{R: 0, G: 0, B: 255, A: 255},
		color.RGBA{R: 131, G: 131, B: 131, A: 255},
		color.RGBA{R: 0, G: 0, B: 131, A: 255})
}

func TestSetDIBBitfields16(t *testing.T) {
	t.Run("565 masks", func(t *testing.T) {
		bmi := sdWithMasks(sdHeader(40, 6, 1, 1, 16, biBitfields, 0), 0xF800, 0x07E0, 0x001F)
		bits := sdPack16(6, [][]uint16{{0xF800, 0x07E0, 0x001F, 0xFFFF, 0x8410, 0x0000}})
		sdRunRow(t, "565", bmi, bits, 6, sdLim(),
			color.RGBA{R: 255, G: 0, B: 0, A: 255},
			color.RGBA{R: 0, G: 255, B: 0, A: 255},
			color.RGBA{R: 0, G: 0, B: 255, A: 255},
			color.RGBA{R: 255, G: 255, B: 255, A: 255},
			color.RGBA{R: 131, G: 129, B: 131, A: 255},
			color.RGBA{R: 0, G: 0, B: 0, A: 255})
	})
	t.Run("narrow four bit masks scale to eight bits", func(t *testing.T) {
		bmi := sdWithMasks(sdHeader(40, 2, 1, 1, 16, biBitfields, 0), 0x0F00, 0x00F0, 0x000F)
		bits := sdPack16(2, [][]uint16{{0x0F83, 0x0120}})
		sdRunRow(t, "4bit masks", bmi, bits, 2, sdLim(),
			color.RGBA{R: 255, G: 136, B: 51, A: 255},
			color.RGBA{R: 17, G: 34, B: 0, A: 255})
	})
	t.Run("zero mask channel reads black", func(t *testing.T) {
		bmi := sdWithMasks(sdHeader(40, 3, 1, 1, 16, biBitfields, 0), 0xF800, 0, 0x001F)
		bits := sdPack16(3, [][]uint16{{0xFFFF, 0x07E0, 0x001F}})
		sdRunRow(t, "gMask zero", bmi, bits, 3, sdLim(),
			color.RGBA{R: 255, G: 0, B: 255, A: 255},
			color.RGBA{R: 0, G: 0, B: 0, A: 255},
			color.RGBA{R: 0, G: 0, B: 255, A: 255})
	})
}

func TestSetDIBBitfields32(t *testing.T) {
	t.Run("bgra masks ignore fourth byte", func(t *testing.T) {
		bmi := sdWithMasks(sdHeader(40, 3, 1, 1, 32, biBitfields, 0), 0x00FF0000, 0x0000FF00, 0x000000FF)
		bits := sdPack32(3, [][]uint32{{sdBGRA(0xD4, 0xC3, 0xB2, 0xA1), sdBGRA(0, 0, 0, 0xFF), sdBGRA(0xFF, 0x80, 0x01, 0x55)}})
		sdRunRow(t, "32bpp bitfields", bmi, bits, 3, sdLim(),
			color.RGBA{R: 0xB2, G: 0xC3, B: 0xD4, A: 255},
			color.RGBA{R: 0, G: 0, B: 0, A: 255},
			color.RGBA{R: 0x01, G: 0x80, B: 0xFF, A: 255})
	})
	t.Run("ten bit masks truncate instead of scaling", func(t *testing.T) {
		bmi := sdWithMasks(sdHeader(40, 2, 1, 1, 32, biBitfields, 0), 0x3FF00000, 0x000FFC00, 0x000003FF)
		bits := sdPack32(2, [][]uint32{{0x004FA007, 0xFFFFFFFF}})
		sdRunRow(t, "10bit masks", bmi, bits, 2, sdLim(),
			color.RGBA{R: 4, G: 232, B: 7, A: 255},
			color.RGBA{R: 255, G: 255, B: 255, A: 255})
	})
	t.Run("eight bit masks use raw byte", func(t *testing.T) {
		bmi := sdWithMasks(sdHeader(40, 2, 1, 1, 32, biBitfields, 0), 0x00FF0000, 0x0000FF00, 0x000000FF)
		bits := sdPack32(2, [][]uint32{{0x00FF8001, 0x00010203}})
		sdRunRow(t, "8bit masks", bmi, bits, 2, sdLim(),
			color.RGBA{R: 255, G: 128, B: 1, A: 255},
			color.RGBA{R: 1, G: 2, B: 3, A: 255})
	})
}

func TestSetDIBBitfieldsHeaderSizes(t *testing.T) {
	for _, size := range []uint32{52, 56, 108, 124} {
		t.Run(fmt.Sprintf("biSize %d masks at offset 40", size), func(t *testing.T) {
			hdr := sdHeader(size, 2, 1, 1, 16, biBitfields, 0)
			hdr = sdSetMasks(hdr, 0xF800, 0x07E0, 0x001F)
			bits := sdPack16(2, [][]uint16{{0xF800, 0x001F}})
			sdRunRow(t, fmt.Sprintf("biSize=%d", size), hdr, bits, 2, sdLim(),
				color.RGBA{R: 255, G: 0, B: 0, A: 255},
				color.RGBA{R: 0, G: 0, B: 255, A: 255})
		})
	}
	t.Run("40 byte header without masks is rejected", func(t *testing.T) {
		hdr := sdHeader(40, 2, 1, 1, 16, biBitfields, 0)
		bits := sdPack16(2, [][]uint16{{0xF800, 0x001F}})
		sdExpectNoRows(t, "short bitfields header", sdSpec{
			Bounds: RectL{4, 5, 60, 60}, CX: 2, CY: 1, Scans: 1, Bmi: hdr, Bits: bits,
		}, sdLim())
	})
	t.Run("all zero masks are rejected", func(t *testing.T) {
		hdr := sdWithMasks(sdHeader(40, 2, 1, 1, 16, biBitfields, 0), 0, 0, 0)
		bits := sdPack16(2, [][]uint16{{0xF800, 0x001F}})
		sdExpectNoRows(t, "zero masks", sdSpec{
			Bounds: RectL{4, 5, 60, 60}, CX: 2, CY: 1, Scans: 1, Bmi: hdr, Bits: bits,
		}, sdLim())
	})
}
func sdExpectNoRows(t *testing.T, name string, sp sdSpec, lim Limits) {
	t.Helper()
	rec := sdRecord(sp)
	if got := decodeSetDIBRows(rec, lim); len(got) != 0 {
		t.Fatalf("%s: expected no rows, got %s", name, sdRowsBrief(got))
	}
}

// ---------- 非法输入与限额 ----------

func TestSetDIBDecodeRejectsMalformedRecords(t *testing.T) {
	base := func() sdSpec {
		sp := sdBaseSpec()
		return sp
	}
	t.Run("truncated generic header", func(t *testing.T) {
		rec := sdRecord(base())
		for _, n := range []int{0, 8, 40, 76, 79} {
			if got := decodeSetDIBRows(rec[:n], sdLim()); len(got) != 0 {
				t.Fatalf("len %d: got %d rows, want none", n, len(got))
			}
		}
	})
	t.Run("zero offBmi", func(t *testing.T) {
		rec := sdRecord(base())
		sdPut(rec, 48, 0)
		if got := decodeSetDIBRows(rec, sdLim()); len(got) != 0 {
			t.Fatalf("got %d rows", len(got))
		}
	})
	t.Run("cbBmi below 40", func(t *testing.T) {
		rec := sdRecord(base())
		sdPut(rec, 52, 36)
		if got := decodeSetDIBRows(rec, sdLim()); len(got) != 0 {
			t.Fatalf("got %d rows", len(got))
		}
	})
	t.Run("bmi past record end", func(t *testing.T) {
		rec := sdRecord(base())
		sdPut(rec, 52, uint32(len(rec)))
		if got := decodeSetDIBRows(rec, sdLim()); len(got) != 0 {
			t.Fatalf("got %d rows", len(got))
		}
	})
	t.Run("bmi offset past record end", func(t *testing.T) {
		rec := sdRecord(base())
		sdPut(rec, 48, uint32(len(rec)))
		if got := decodeSetDIBRows(rec, sdLim()); len(got) != 0 {
			t.Fatalf("got %d rows", len(got))
		}
	})
	t.Run("bmi offset plus size wraps", func(t *testing.T) {
		rec := sdRecord(base())
		sdPut(rec, 48, 0xFFFFFFF0)
		sdPut(rec, 52, 0x40)
		if got := decodeSetDIBRows(rec, sdLim()); len(got) != 0 {
			t.Fatalf("got %d rows", len(got))
		}
	})
	t.Run("bit data past record end", func(t *testing.T) {
		rec := sdRecord(base())
		sdPut(rec, 60, uint32(len(rec)))
		if got := decodeSetDIBRows(rec, sdLim()); len(got) != 0 {
			t.Fatalf("got %d rows", len(got))
		}
	})
	t.Run("bit data offset past record end", func(t *testing.T) {
		rec := sdRecord(base())
		sdPut(rec, 56, uint32(len(rec)))
		if got := decodeSetDIBRows(rec, sdLim()); len(got) != 0 {
			t.Fatalf("got %d rows", len(got))
		}
	})
	t.Run("bit data offset plus size wraps", func(t *testing.T) {
		rec := sdRecord(base())
		sdPut(rec, 56, 0xFFFFFFFC)
		sdPut(rec, 60, 8)
		if got := decodeSetDIBRows(rec, sdLim()); len(got) != 0 {
			t.Fatalf("got %d rows", len(got))
		}
	})
	t.Run("zero offBits", func(t *testing.T) {
		rec := sdRecord(base())
		sdPut(rec, 56, 0)
		if got := decodeSetDIBRows(rec, sdLim()); len(got) != 0 {
			t.Fatalf("got %d rows", len(got))
		}
	})
	t.Run("zero cbBits", func(t *testing.T) {
		rec := sdRecord(base())
		sdPut(rec, 60, 0)
		if got := decodeSetDIBRows(rec, sdLim()); len(got) != 0 {
			t.Fatalf("got %d rows", len(got))
		}
	})
	t.Run("biSize outside supported set", func(t *testing.T) {
		for _, size := range []uint32{0, 4, 16, 64, 100, 128} {
			sp := base()
			sp.Bmi = sdHeader(size, 5, 3, 1, 24, 0, 0)
			sdExpectNoRows(t, fmt.Sprintf("biSize=%d", size), sp, sdLim())
		}
	})
	t.Run("core header wrong planes", func(t *testing.T) {
		sp := base()
		sp.Bmi = bCat(sdCoreHeader(5, 3, 2, 8), sdPalette(256))
		sp.Bits = sdPackIndexed(5, 8, [][]int{{0, 1, 2, 3, 4}, {4, 3, 2, 1, 0}, {1, 1, 1, 1, 1}})
		sdExpectNoRows(t, "core planes", sp, sdLim())
	})
	t.Run("info header wrong planes", func(t *testing.T) {
		for _, planes := range []uint16{0, 2, 3, 0xFFFF} {
			sp := base()
			sp.Bmi = sdHeader(40, 5, 3, planes, 24, 0, 0)
			sdExpectNoRows(t, fmt.Sprintf("planes=%d", planes), sp, sdLim())
		}
	})
	t.Run("unsupported bit depth", func(t *testing.T) {
		for _, bpp := range []uint16{0, 3, 7, 12, 15, 30, 48, 64} {
			sp := base()
			sp.Bmi = sdHeader(40, 5, 3, 1, bpp, 0, 0)
			sp.Bits = make([]byte, 4096)
			sdExpectNoRows(t, fmt.Sprintf("bpp=%d", bpp), sp, sdLim())
		}
	})
	t.Run("unsupported compression", func(t *testing.T) {
		for _, comp := range []uint32{1, 2, 4, 5, 6, 0xFFFFFFFF} {
			sp := base()
			sp.Bmi = sdHeader(40, 5, 3, 1, 24, comp, 0)
			sdExpectNoRows(t, fmt.Sprintf("comp=%d", comp), sp, sdLim())
		}
	})
	t.Run("bitfields with non 16 or 32 bpp", func(t *testing.T) {
		for _, bpp := range []uint16{1, 4, 8, 24} {
			sp := base()
			sp.Bmi = sdSetMasks(sdHeader(56, 5, 3, 1, bpp, biBitfields, 0), 0xF800, 0x07E0, 0x001F)
			// 重新填充与位深匹配的调色板/位数据，确保拒绝来自压缩类型而非短缺。
			if bpp <= 8 {
				sp.Bmi = append(sp.Bmi, sdPalette(256)...)
			}
			sp.Bits = make([]byte, 4096)
			sdExpectNoRows(t, fmt.Sprintf("bitfields bpp=%d", bpp), sp, sdLim())
		}
	})
	t.Run("non positive dimensions", func(t *testing.T) {
		for _, w := range []int32{0, -1, -5} {
			sp := base()
			sp.Bmi = sdHeader(40, w, 3, 1, 24, 0, 0)
			sdExpectNoRows(t, fmt.Sprintf("width=%d", w), sp, sdLim())
		}
		sp := base()
		sp.Bmi = sdHeader(40, 5, 0, 1, 24, 0, 0)
		sdExpectNoRows(t, "height zero", sp, sdLim())
		for _, v := range []int32{0, -1, -100} {
			sp := base()
			sp.CX = v
			sdExpectNoRows(t, fmt.Sprintf("cx=%d", v), sp, sdLim())
			sp = base()
			sp.CY = v
			sdExpectNoRows(t, fmt.Sprintf("cy=%d", v), sp, sdLim())
			sp = base()
			sp.Scans = v
			sdExpectNoRows(t, fmt.Sprintf("scans=%d", v), sp, sdLim())
		}
	})
	t.Run("negative cySrc or xSrc draws nothing", func(t *testing.T) {
		for _, cy := range []int32{-1, -100} {
			sp := base()
			sp.CY = cy
			sdExpectNoRows(t, fmt.Sprintf("cy=%d", cy), sp, sdLim())
		}
		for _, cx := range []int32{-1, -100} {
			sp := base()
			sp.CX = cx
			sdExpectNoRows(t, fmt.Sprintf("cx=%d", cx), sp, sdLim())
		}
	})
	t.Run("bit data shorter than one scanline", func(t *testing.T) {
		for _, n := range []int{0, 1, 15} {
			sp := base()
			sp.Bits = make([]byte, n)
			sdExpectNoRows(t, fmt.Sprintf("bits=%d", n), sp, sdLim())
		}
	})
	t.Run("biSize larger than supplied bmi still reads common fields", func(t *testing.T) {
		rec := sdRecord(base())
		// biSize 声称 108 字节头，而 cbBmi 只覆盖 40 字节；通用字段都在前 40 字节内，
		// 24bpp 又不依赖调色板/掩码，故照常解码。
		sdPut(rec, int(binary.LittleEndian.Uint32(rec[48:52])), 108)
		sdCheckRows(t, "oversized biSize", decodeSetDIBRows(rec, sdLim()), sdWantBU24(0, 5))
	})

	t.Run("core header zero width", func(t *testing.T) {
		sp := base()
		sp.Bmi = bCat(sdCoreHeader(0, 3, 1, 8), sdPalette(8))
		sp.Bits = make([]byte, 32)
		sdExpectNoRows(t, "core zero width", sp, sdLim())
	})
	t.Run("core header total below 40 bytes is rejected", func(t *testing.T) {
		// cbBmi < 40 的整条记录被前置校验拒绝，即使 12 字节核心头加 4 项调色板
		// 本身已足以解码。
		sp := base()
		sp.Bmi = bCat(sdCoreHeader(5, 1, 1, 8), sdPalette(4))
		sp.CX, sp.CY = 5, 1
		sp.Bits = sdPackIndexed(5, 8, [][]int{{0, 1, 2, 3, 4}})
		if len(sp.Bmi) >= 40 {
			t.Fatalf("test setup: bmi length %d", len(sp.Bmi))
		}
		sdExpectNoRows(t, "short core bmi", sp, sdLim())
	})
}

func TestSetDIBDecodeLimits(t *testing.T) {
	// decodeSetDIBRows 由播放路径传入 normalized 后的限额；零值字段回退默认值。
	t.Run("bitmap area over pixel limit", func(t *testing.T) {
		sp := sdBaseSpec()
		sdExpectNoRows(t, "w*h", sp, Limits{MaxImagePixels: 14}.normalized())
		if got := decodeSetDIBRows(sdRecord(sp), Limits{MaxImagePixels: 15}.normalized()); len(got) != 3 {
			t.Fatalf("exact pixel limit: got %d rows, want 3", len(got))
		}
	})
	t.Run("destination area over pixel limit", func(t *testing.T) {
		sp := sdBaseSpec()
		// 5×3 位图合规，但目标 5×4 超限。
		sp.CY = 4
		sdExpectNoRows(t, "cx*cy", sp, Limits{MaxImagePixels: 15}.normalized())
	})
	t.Run("bitmap bytes over byte limit", func(t *testing.T) {
		sp := sdBaseSpec()
		// stride 16 × 3 行 = 48 字节。
		sdExpectNoRows(t, "stride*h", sp, Limits{MaxImageBytes: 47}.normalized())
		if got := decodeSetDIBRows(sdRecord(sp), Limits{MaxImageBytes: 48}.normalized()); len(got) != 3 {
			t.Fatalf("exact byte limit: got %d rows, want 3", len(got))
		}
	})
	t.Run("large dimensions rejected without allocation blowup", func(t *testing.T) {
		sp := sdBaseSpec()
		sp.Bmi = sdHeader(40, 1<<20, 1<<20, 1, 32, 0, 0)
		sp.CX, sp.CY = 1, 1
		sp.Bits = make([]byte, 16)
		sdExpectNoRows(t, "huge", sp, Limits{MaxImagePixels: 1 << 24}.normalized())
	})
	t.Run("zero value limits fall back to defaults", func(t *testing.T) {
		sp := sdBaseSpec()
		got := decodeSetDIBRows(sdRecord(sp), Limits{}.normalized())
		if len(got) != 3 {
			t.Fatalf("zero limits: got %d rows, want 3", len(got))
		}
	})
	t.Run("un-normalized zero limits reject everything", func(t *testing.T) {
		// 契约：decodeSetDIBRows 要求已归一化的限额（播放入口会先归一化）。
		sp := sdBaseSpec()
		sdExpectNoRows(t, "raw zero limits", sp, Limits{})
	})
}

// ---------- 播放层：分派、非扫描线设备回退、编译期接口 ----------

var (
	_ dibScanlineDevice = (*RasterDevice)(nil)
	_ dibScanlineDevice = (*RenderBackend)(nil)
	_ dibScanlineDevice = (*recDevice)(nil)
)

func TestSetDIBPlaybackDispatch(t *testing.T) {
	good := sdRecord(sdBaseSpec())
	t.Run("short record is ignored", func(t *testing.T) {
		e := playHarness(ParseOptions{Strict: true})
		rd := e.dev.(*recDevice)
		e.playSetDIBitsToDevice(good[:79])
		e.playSetDIBitsToDevice(rawRec(EMR_SETDIBITSTODEVICE, make([]byte, 60)))
		if rd.dibScanCalls != 0 || len(rd.dibs) != 0 {
			t.Fatalf("short record reached device: scanCalls=%d dibs=%d", rd.dibScanCalls, len(rd.dibs))
		}
	})
	t.Run("malformed payload is ignored", func(t *testing.T) {
		sp := sdBaseSpec()
		sp.Bmi = sdHeader(40, 5, 3, 1, 3, biRGB, 0)
		e := playHarness(ParseOptions{Strict: true})
		rd := e.dev.(*recDevice)
		e.playSetDIBitsToDevice(sdRecord(sp))
		if rd.dibScanCalls != 0 || len(rd.dibs) != 0 {
			t.Fatalf("malformed record reached device: scanCalls=%d dibs=%d", rd.dibScanCalls, len(rd.dibs))
		}
	})
	t.Run("scanline capability receives decoded rows only", func(t *testing.T) {
		e := playHarness(ParseOptions{Strict: true})
		rd := e.dev.(*recDevice)
		e.playSetDIBitsToDevice(good)
		if rd.dibScanCalls != 1 || rd.dibScanRows != 3 || len(rd.dibs) != 0 {
			t.Fatalf("scanCalls=%d scanRows=%d dibs=%d, want 1/3/0", rd.dibScanCalls, rd.dibScanRows, len(rd.dibs))
		}
	})
	t.Run("playRecord and playBitmapRecord dispatch to the same path", func(t *testing.T) {
		for _, call := range []struct {
			name string
			fn   func(e *EMF) error
			want bool
		}{
			{"playRecord", func(e *EMF) error { return e.playRecord(EMR_SETDIBITSTODEVICE, good) }, false},
			{"playBitmapRecord", func(e *EMF) error { e.playBitmapRecord(EMR_SETDIBITSTODEVICE, good); return nil }, false},
		} {
			e := playHarness(ParseOptions{Strict: true})
			rd := e.dev.(*recDevice)
			if err := call.fn(e); err != nil {
				t.Fatalf("%s: %v", call.name, err)
			}
			if rd.dibScanCalls != 1 || rd.dibScanRows != 3 {
				t.Fatalf("%s: scanCalls=%d scanRows=%d, want 1/3", call.name, rd.dibScanCalls, rd.dibScanRows)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("%s diagnostics: %+v", call.name, ds)
			}
		}
	})
	t.Run("full stream playback", func(t *testing.T) {
		e := playHarness(ParseOptions{Strict: true})
		rd := e.dev.(*recDevice)
		e.data = buildEMF(good)
		if err := e.Play(); err != nil {
			t.Fatalf("Play: %v", err)
		}
		if ds := e.Diagnostics(); len(ds) != 0 {
			t.Fatalf("diagnostics: %+v", ds)
		}
		if rd.beginCalls != 1 || rd.endCalls != 1 || rd.dibScanCalls != 1 || rd.dibScanRows != 3 || len(rd.dibs) != 0 {
			t.Fatalf("begin=%d end=%d scanCalls=%d scanRows=%d dibs=%d", rd.beginCalls, rd.endCalls, rd.dibScanCalls, rd.dibScanRows, len(rd.dibs))
		}
	})
}

// sdImagePixel 读取 image.RGBA 的原始通道（不经过颜色模型转换）。
func sdImagePixel(img image.Image, x, y int) color.RGBA {
	return img.(*image.RGBA).RGBAAt(x, y)
}

func TestSetDIBFallbackSinkWholeImage(t *testing.T) {
	good := sdRecord(sdBaseSpec())
	t.Run("non-scanline sink gets one whole DIB", func(t *testing.T) {
		s := &rp3Sink{}
		e := playHarnessWithDevice(ParseOptions{Strict: true}, s)
		if _, ok := any(s).(dibScanlineDevice); ok {
			t.Fatal("rp3Sink must not implement dibScanlineDevice")
		}
		e.playSetDIBitsToDevice(good)
		if len(s.dibs) != 1 {
			t.Fatalf("drawDIB calls = %d, want 1", len(s.dibs))
		}
		blit := s.dibs[0]
		if blit.Dest != (PointL{X: 7, Y: 8}) || blit.DestSize != (SizeL{CX: 5, CY: 3}) {
			t.Fatalf("dest=%+v size=%+v, want (7,8) 5x3", blit.Dest, blit.DestSize)
		}
		if blit.Img == nil {
			t.Fatal("drawDIB image is nil")
		}
		// extractRecordDIBLimits 产出已按向上 DIB 翻转的正立 RGBA：第 0 行是存储中最后一行。
		if got := blit.Img.Bounds(); got != image.Rect(0, 0, 5, 3) {
			t.Fatalf("image bounds = %v, want (0,0)-(5,3)", got)
		}
		rows := sdSampleRows()
		for y := 0; y < 3; y++ {
			src := rows[2-y]
			for x := 0; x < 5; x++ {
				want := color.RGBA{R: src[x][0], G: src[x][1], B: src[x][2], A: 255}
				if got := sdImagePixel(blit.Img, x, y); got != want {
					t.Fatalf("fallback image (%d,%d) = %+v, want %+v", x, y, got, want)
				}
			}
		}
		if len(s.solidRects)+len(s.invRects)+len(s.rects) != 0 || len(s.xorColors) != 0 {
			t.Fatalf("fallback touched unrelated sink state: %+v", s)
		}
	})
	t.Run("fallback uses xDest/yDest and cxDst/cyDst destination fields", func(t *testing.T) {
		sp := sdBaseSpec()
		sp.Bounds = RectL{-20, -30, 40, 50}
		sp.XDest, sp.YDest = -3, 11
		sp.CX, sp.CY = 9, 4
		s := &rp3Sink{}
		e := playHarnessWithDevice(ParseOptions{Strict: true}, s)
		e.playSetDIBitsToDevice(sdRecord(sp))
		if len(s.dibs) != 1 {
			t.Fatalf("drawDIB calls = %d, want 1", len(s.dibs))
		}
		if got := s.dibs[0]; got.Dest != (PointL{X: -3, Y: 11}) || got.DestSize != (SizeL{CX: 9, CY: 4}) {
			t.Fatalf("dest=%+v size=%+v, want (-3,11) 9x4", got.Dest, got.DestSize)
		}
	})
	t.Run("malformed or short record never reaches fallback", func(t *testing.T) {
		s := &rp3Sink{}
		e := playHarnessWithDevice(ParseOptions{Strict: true}, s)
		e.playSetDIBitsToDevice(good[:79])
		sp := sdBaseSpec()
		sp.Bmi = sdHeader(40, 5, 3, 1, 3, biRGB, 0)
		e.playSetDIBitsToDevice(sdRecord(sp))
		sp = sdBaseSpec()
		sp.CY = 0
		e.playSetDIBitsToDevice(sdRecord(sp))
		if len(s.dibs) != 0 {
			t.Fatalf("malformed records reached drawDIB: %d calls", len(s.dibs))
		}
	})
	t.Run("render backend is a scanline sink and stays silent", func(t *testing.T) {
		b, p := newBackendProbe()
		b.drawDIBScanlines(nil)
		b.drawDIBScanlines([]dibScanRow{})
		b.drawDIBScanlines([]dibScanRow{{X: 1, Y: 2, Pix: []color.RGBA{{R: 1, A: 255}}}})
		if len(p.images) != 0 || len(p.fillRGBs) != 0 {
			t.Fatalf("RenderBackend scanlines emitted output: images=%d fills=%d", len(p.images), len(p.fillRGBs))
		}
		var zero RenderBackend
		zero.drawDIBScanlines([]dibScanRow{{X: 0, Y: 0, Pix: []color.RGBA{{A: 255}}}})
		e := &EMF{
			dev:    b,
			dc:     *newDeviceContext(),
			plus:   newPlusState(),
			header: EmrHeader{Bounds: RectL{Right: 100, Bottom: 80}},
			opts:   ParseOptions{Strict: true},
		}
		e.playSetDIBitsToDevice(sdRecord(sdBaseSpec()))
		if len(p.images) != 0 || len(p.fillRGBs) != 0 {
			t.Fatalf("SETDIBITSTODEVICE emitted vector output on RenderBackend: images=%d fills=%d", len(p.images), len(p.fillRGBs))
		}
	})
}

// ---------- 光栅设备端到端：独立 oracle、裁剪与坐标变换 ----------

// sdWhite 是 RasterDevice 初始画布的颜色（不透明白底）。
var sdWhite = color.RGBA{R: 255, G: 255, B: 255, A: 255}

// sdSamplePix 返回样例位图存储行 k、列 i 的不透明 RGBA。
func sdSamplePix(k, i int) color.RGBA {
	c := sdSampleRows()[k][i]
	return color.RGBA{R: c[0], G: c[1], B: c[2], A: 255}
}

// sdAnchor 是一个硬编码的期望设备像素，用来锚定 oracle 自身没有算错。
type sdAnchor struct {
	X, Y int
	Want color.RGBA
}

func sdCheckAnchors(t *testing.T, got *image.RGBA, colored []sdAnchor, white ...[2]int) {
	t.Helper()
	for _, a := range colored {
		if px := got.RGBAAt(a.X, a.Y); px != a.Want {
			t.Errorf("pixel (%d,%d) = %v, want %v", a.X, a.Y, px, a.Want)
		}
	}
	for _, p := range white {
		if px := got.RGBAAt(p[0], p[1]); px != sdWhite {
			t.Errorf("pixel (%d,%d) = %v, want white", p[0], p[1], px)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
}

// sdOracleRow 是测试 oracle 独立推导出的逻辑扫描线片段（不调用生产解码器）。
type sdOracleRow struct {
	X, Y int32
	Pix  []color.RGBA
}

// sdWhiteCanvas 返回给定边界的全白 RGBA 画布。
func sdWhiteCanvas(b image.Rectangle) *image.RGBA {
	img := image.NewRGBA(b)
	crdPaint(img, sdWhite)
	return img
}

// sdDeviceCanvas 按 RasterDevice.beginPlayback 的规则给出 ss 倍设备画布：
// 逻辑 w×h、ss<1 时夹到 1、尺寸 Round(w*ss) × Round(h*ss)、初始全白。
func sdDeviceCanvas(w, h int32, scale float64) *image.RGBA {
	ss := scale
	if ss < 1 {
		ss = 1
	}
	return sdWhiteCanvas(image.Rect(0, 0, int(math.Round(float64(w)*ss)), int(math.Round(float64(h)*ss))))
}

// sdWire 把若干记录包成 Bounds 为 [0,w)×[0,h) 的完整 EMF 流。
func sdWire(w, h int32, recs ...[]byte) []byte {
	return crdBounds(buildEMF(recs...), w, h)
}

// sdRGBAOf 把 BGR/字节三元组样例行转为存储序的不透明 RGBA。
func sdRGBAOf(rgb [][][3]byte) [][]color.RGBA {
	out := make([][]color.RGBA, len(rgb))
	for y, row := range rgb {
		out[y] = make([]color.RGBA, len(row))
		for x, c := range row {
			out[y][x] = color.RGBA{R: c[0], G: c[1], B: c[2], A: 255}
		}
	}
	return out
}

// sdExpectedRows 按 GDI GM_COMPATIBLE 下 EMR_SETDIBITSTODEVICE 的放置规则推导
// 逻辑扫描线片段。stored 按位图存储序给出（索引 0 是记录里最前面的那一行），
// biHeight 是头部里的有符号值（负值表示向下位图）。
//   - 源列 sx 取 [max(0, xSrc), min(w, xSrc+cxSrc))，落在逻辑列
//     rclBounds.Left + sx - xSrc；被裁掉的左侧源列不占用逻辑列。
//   - 向上位图：存储行 k 落在 j = cySrc-1+ySrc-iStartScan-k（参考实现实测在
//     rclBounds.Left < 0 时整体再下移一行）。
//   - 向下位图：存储行 k 落在 j = cySrc-hh+ySrc+k-iStartScan，且只取
//     k ≥ iStartScan 的存储行。
//   - 只写出 0 ≤ j < cySrc 的行；最多处理 min(cScans, 已提供行数, hh) 行；
//     rclBounds 的 Right/Bottom 与 xDest/yDest 不参与落点。
func sdExpectedRows(sp sdSpec, w, biHeight int, stored [][]color.RGBA) []sdOracleRow {
	topDown := biHeight < 0
	hh := biHeight
	if topDown {
		hh = -hh
	}
	sx0 := sp.XSrc
	if sx0 < 0 {
		sx0 = 0
	}
	sx1 := sp.XSrc + sp.CX
	if sx1 > int32(w) {
		sx1 = int32(w)
	}
	if sx0 >= sx1 || sp.Scans <= 0 || sp.CY <= 0 {
		return nil
	}
	count := int(sp.Scans)
	if len(stored) < count {
		count = len(stored)
	}
	if hh < count {
		count = hh
	}
	if count <= 0 {
		return nil
	}
	delta := int(sp.CY) - hh + int(sp.YSrc)
	var out []sdOracleRow
	for k := 0; k < count; k++ {
		var j int
		if topDown {
			if int32(k) < sp.Start {
				continue
			}
			j = delta + k - int(sp.Start)
		} else {
			j = int(sp.CY) - 1 + int(sp.YSrc) - int(sp.Start) - k
			if sp.Bounds.Left < 0 {
				j++
			}
		}
		if j < 0 || j >= int(sp.CY) {
			continue
		}
		pix := make([]color.RGBA, 0, sx1-sx0)
		for sx := sx0; sx < sx1; sx++ {
			pix = append(pix, stored[k][sx])
		}
		out = append(out, sdOracleRow{X: sp.Bounds.Left + (sx0 - sp.XSrc), Y: sp.Bounds.Top + int32(j), Pix: pix})
	}
	return out
}

// sdOracleClipBounds 把逻辑裁剪矩形映射到设备后的包围盒按“像素中心覆盖”的
// 半开规则量化为整数范围，并夹到画布 b。
func sdOracleClipBounds(mp crdMap, r RectL, b image.Rectangle) image.Rectangle {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, x := range []float64{float64(r.Left), float64(r.Right)} {
		for _, y := range []float64{float64(r.Top), float64(r.Bottom)} {
			dx, dy := mp.point(x, y)
			minX, maxX = math.Min(minX, dx), math.Max(maxX, dx)
			minY, maxY = math.Min(minY, dy), math.Max(maxY, dy)
		}
	}
	return crdBoundsOfPixels(minX, minY, maxX, maxY, b)
}

// sdOraclePaint 在 dst 上按文档化契约重放 SETDIBITSTODEVICE 的扫描线：
// 每个逻辑像素 (row.X+i, row.Y) 经 mp 映射；设备列取 floor(dx)、设备行取
// round(dy)；每个采样点覆盖 cell = floor(max(1,ss)+0.5) 的方块；命中画布且
// 落在半开裁剪包围盒内时原样覆写 RGBA 通道（不混合 alpha，也不跳过 A=0）。
func sdOraclePaint(dst *image.RGBA, mp crdMap, ss float64, clip *RectL, rows []sdOracleRow) {
	if dst == nil {
		return
	}
	cell := int(math.Floor(math.Max(1, ss) + 0.5))
	var cover image.Rectangle
	if clip != nil {
		cover = sdOracleClipBounds(mp, *clip, dst.Bounds())
	}
	for _, row := range rows {
		for i, c := range row.Pix {
			dx, dy := mp.point(float64(row.X)+float64(i), float64(row.Y))
			if math.IsNaN(dx) || math.IsNaN(dy) || math.IsInf(dx, 0) || math.IsInf(dy, 0) {
				continue
			}
			px, py := int(math.Floor(dx)), int(math.Round(dy))
			for oy := 0; oy < cell; oy++ {
				for ox := 0; ox < cell; ox++ {
					x, y := px+ox, py+oy
					if !image.Pt(x, y).In(dst.Bounds()) {
						continue
					}
					if clip != nil && !(x >= cover.Min.X && x < cover.Max.X && y >= cover.Min.Y && y < cover.Max.Y) {
						continue
					}
					dst.SetRGBA(x, y, c)
				}
			}
		}
	}
}

func TestSetDIBRasterDeviceScanlines(t *testing.T) {
	sample := sdSampleRows()
	const cw, ch int32 = 10, 8

	t.Run("identity placement uses rclBounds and ignores xDest/yDest", func(t *testing.T) {
		sp := sdBaseSpec() // XDest=7、YDest=8 故意与 rclBounds 不同
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		if got.Bounds() != image.Rect(0, 0, int(cw), int(ch)) {
			t.Fatalf("device bounds = %v", got.Bounds())
		}
		// 硬编码锚点：存储行 k 落在设备 (1+i, 4-k)。
		var colored []sdAnchor
		for k := 0; k < 3; k++ {
			for i := 0; i < 5; i++ {
				colored = append(colored, sdAnchor{X: 1 + i, Y: 4 - k, Want: sdSamplePix(k, i)})
			}
		}
		sdCheckAnchors(t, got, colored, [2]int{0, 4}, [2]int{6, 4}, [2]int{5, 5}, [2]int{1, 5}, [2]int{1, 1}, [2]int{5, 1}, [2]int{0, 0}, [2]int{9, 7})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdExpectedRows(sp, 5, 3, sdRGBAOf(sample)))
		crdCheck(t, "identity", got, want)
	})

	t.Run("2x supersampling fills each ss by ss cell", func(t *testing.T) {
		sp := sdBaseSpec()
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 2)
		if got.Bounds() != image.Rect(0, 0, int(cw)*2, int(ch)*2) {
			t.Fatalf("device bounds = %v", got.Bounds())
		}
		for k := 0; k < 3; k++ {
			for i := 0; i < 5; i++ {
				want := sdSamplePix(k, i)
				for _, o := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					x, y := 2*(1+i)+o[0], 2*(4-k)+o[1]
					if px := got.RGBAAt(x, y); px != want {
						t.Fatalf("device (%d,%d) = %v, want %v (logical (%d,%d) delta %v)", x, y, px, want, 1+i, 4-k, o)
					}
				}
			}
		}
		// 逻辑 y=0,1 与列 0、列 ≥6 的设备区域保持白底：放大只复制采样点，不插值。
		for y := 0; y < 16; y++ {
			for x := 0; x < 20; x++ {
				painted := y >= 4 && y < 10 && x >= 2 && x < 12
				if px := got.RGBAAt(x, y); !painted && px != sdWhite {
					t.Fatalf("device (%d,%d) = %v, want white", x, y, px)
				}
			}
		}
		want := sdDeviceCanvas(cw, ch, 2)
		sdOraclePaint(want, crdIdentity(2), 2, nil, sdExpectedRows(sp, 5, 3, sdRGBAOf(sample)))
		crdCheck(t, "2x", got, want)
	})

	t.Run("later records overwrite earlier scanlines", func(t *testing.T) {
		first := sdBaseSpec()
		first.Bounds = RectL{2, 1, 30, 20}
		rows2 := [][][3]byte{
			{{10, 20, 30}, {200, 100, 50}},
			{{40, 50, 60}, {70, 80, 90}},
		}
		second := sdSpec{
			Bounds: RectL{3, 3, 30, 20},
			CX:     2, CY: 2,
			Bmi:   sdHeader(40, 2, 2, 1, 24, biRGB, 0),
			Bits:  sdPack24(2, rows2),
			Scans: 2,
		}
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(first), sdRecord(second)), 1)
		want := sdDeviceCanvas(cw, ch, 1)
		mp := crdIdentity(1)
		sdOraclePaint(want, mp, 1, nil, sdExpectedRows(first, 5, 3, sdRGBAOf(sample)))
		afterFirst := crdSnapshot(want)
		sdOraclePaint(want, mp, 1, nil, sdExpectedRows(second, 2, 2, sdRGBAOf(rows2)))
		// 硬编码锚点：first 的 k=0 落在 Y=3、X=2..6；second 的 k=1 覆盖 (3,3)、(4,3)，
		// k=0 落在 first 上方的 Y=4，因此 (2,3) 保留 first 的颜色，(2,4) 仍为白底。
		var colored []sdAnchor
		for i, c := range [][3]byte{{40, 50, 60}, {70, 80, 90}} {
			colored = append(colored, sdAnchor{X: 3 + i, Y: 3, Want: color.RGBA{R: c[0], G: c[1], B: c[2], A: 255}})
		}
		for i, c := range [][3]byte{{10, 20, 30}, {200, 100, 50}} {
			colored = append(colored, sdAnchor{X: 3 + i, Y: 4, Want: color.RGBA{R: c[0], G: c[1], B: c[2], A: 255}})
		}
		colored = append(colored, sdAnchor{X: 2, Y: 3, Want: sdSamplePix(0, 0)})
		sdCheckAnchors(t, got, colored, [2]int{2, 4}, [2]int{5, 4}, [2]int{6, 4}, [2]int{3, 5})
		if afterFirst.RGBAAt(3, 3) == want.RGBAAt(3, 3) || afterFirst.RGBAAt(3, 4) != sdWhite {
			t.Fatal("test setup: second record must overwrite (3,3) and be the only writer of (3,4)")
		}
		crdCheck(t, "overwritten", got, want)
	})

	t.Run("truncated palette writes missing entries as raw zero RGBA", func(t *testing.T) {
		// 只有前两项的 8bpp 调色板（clrUsed=8）：索引 2、7 解码为零值 color.RGBA{}。
		// RasterDevice 原样覆写 RGBA 通道，因此这些位置变成全零字节，既不保留
		// 白底也不与白底混合。这是畸形/截断输入下的已知取舍。
		sp := sdSpec{
			Bounds: RectL{1, 1, 30, 20},
			CX:     4, CY: 1,
			Bmi:   bCat(sdHeader(40, 4, 1, 1, 8, biRGB, 8), sdPalette(2)),
			Bits:  sdPackIndexed(4, 8, [][]int{{0, 1, 2, 7}}),
			Scans: 1,
		}
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		stored := [][]color.RGBA{{sdPalRGBA(0), sdPalRGBA(1), {}, {}}}
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 1, Y: 1, Want: sdPalRGBA(0)},
			{X: 2, Y: 1, Want: sdPalRGBA(1)},
			{X: 3, Y: 1, Want: color.RGBA{}},
			{X: 4, Y: 1, Want: color.RGBA{}},
		}, [2]int{0, 1}, [2]int{5, 1}, [2]int{1, 2}, [2]int{1, 0})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdExpectedRows(sp, 4, 1, stored))
		crdCheck(t, "truncated palette", got, want)
	})
}

func TestSetDIBRasterDeviceClipAndTransform(t *testing.T) {
	sampleRGBA := sdRGBAOf(sdSampleRows())
	base := sdBaseSpec()
	const cw, ch int32 = 10, 8

	t.Run("intersect clip trims columns and rows at 1x", func(t *testing.T) {
		sp := sdBaseSpec()
		clip := RectL{2, 3, 4, 8}
		_, _, got := crdPlay(t, sdWire(cw, ch, clipRectRec(EMR_INTERSECTCLIPRECT, clip), sdRecord(sp)), 1)
		// 裁剪区 x∈[2,4)、y∈[3,8)：逻辑 x=2,3 与逻辑 Y=3,4 落下的设备像素保留。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 2, Y: 4, Want: sdSamplePix(0, 1)}, {X: 3, Y: 4, Want: sdSamplePix(0, 2)},
			{X: 2, Y: 3, Want: sdSamplePix(1, 1)}, {X: 3, Y: 3, Want: sdSamplePix(1, 2)},
		}, [2]int{1, 4}, [2]int{4, 4}, [2]int{2, 2}, [2]int{3, 2}, [2]int{2, 5}, [2]int{2, 1})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, &clip, sdExpectedRows(sp, 5, 3, sampleRGBA))
		crdCheck(t, "clip 1x", got, want)
	})

	t.Run("intersect clip scales with 2x device", func(t *testing.T) {
		sp := sdBaseSpec()
		clip := RectL{2, 2, 4, 4}
		_, _, got := crdPlay(t, sdWire(cw, ch, clipRectRec(EMR_INTERSECTCLIPRECT, clip), sdRecord(sp)), 2)
		// 逻辑裁剪区映射到设备 [4,8)×[4,8)：只保留逻辑 X∈{2,3}、Y∈{2,3} 的 2×2 块。
		var colored []sdAnchor
		for _, px := range [][2]int{{4, 4}, {5, 4}, {4, 5}, {5, 5}} {
			colored = append(colored, sdAnchor{X: px[0], Y: px[1], Want: sdSamplePix(2, 1)})
		}
		for _, px := range [][2]int{{6, 6}, {7, 6}, {6, 7}, {7, 7}} {
			colored = append(colored, sdAnchor{X: px[0], Y: px[1], Want: sdSamplePix(1, 2)})
		}
		sdCheckAnchors(t, got, colored, [2]int{2, 4}, [2]int{3, 5}, [2]int{4, 8}, [2]int{5, 9}, [2]int{8, 4}, [2]int{9, 5}, [2]int{8, 8}, [2]int{10, 6}, [2]int{4, 3}, [2]int{0, 0})
		want := sdDeviceCanvas(cw, ch, 2)
		sdOraclePaint(want, crdIdentity(2), 2, &clip, sdExpectedRows(sp, 5, 3, sampleRGBA))
		crdCheck(t, "clip 2x", got, want)
	})

	t.Run("clip outside canvas suppresses every write", func(t *testing.T) {
		sp := sdBaseSpec()
		clip := RectL{50, 50, 60, 60}
		_, _, got := crdPlay(t, sdWire(cw, ch, clipRectRec(EMR_INTERSECTCLIPRECT, clip), sdRecord(sp)), 1)
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, &clip, sdExpectedRows(sp, 5, 3, sampleRGBA))
		crdCheck(t, "clip outside canvas", got, want)
	})

	t.Run("clip and canvas trim transformed output", func(t *testing.T) {
		sp := sdBaseSpec()
		clip := RectL{1, 1, 4, 3}
		_, _, got := crdPlay(t, sdWire(cw, ch, crdViewOrg(5, 4), clipRectRec(EMR_INTERSECTCLIPRECT, clip), sdRecord(sp)), 1)
		// 视口原点 (5,4) 把行推到设备 y=8,7,6 与列 6..10：画布只有 10×8，裁掉 y=8 的
		// 整行和列 10；裁剪区映射到设备 [6,9)×[5,7)，再裁掉 y=7 的行与列 9，只剩
		// Y=2 行（k=2）的逻辑列 1..3，即设备 (6..8, 6)。
		if got.Bounds() != image.Rect(0, 0, int(cw), int(ch)) {
			t.Fatalf("device bounds = %v", got.Bounds())
		}
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 6, Y: 6, Want: sdSamplePix(2, 0)}, {X: 7, Y: 6, Want: sdSamplePix(2, 1)}, {X: 8, Y: 6, Want: sdSamplePix(2, 2)},
		}, [2]int{9, 6}, [2]int{6, 7}, [2]int{6, 5}, [2]int{5, 6}, [2]int{0, 0}, [2]int{0, 7}, [2]int{9, 7})
		mp := crdMapFor(1, nil, 0, 0, 0, 0, 5, 4, 0, 0)
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, mp, 1, &clip, sdExpectedRows(sp, 5, 3, sampleRGBA))
		crdCheck(t, "translated clip", got, want)
	})

	w75 := XForm{M11: 1, M22: 1, Dx: 0.75, Dy: 0.75}
	wNeg := XForm{M11: 1, M22: 1, Dx: -0.25, Dy: -0.25}
	wQuarter := XForm{M11: 1, M22: 1, Dx: 0.25, Dy: 0.25}
	withBounds := func(b RectL) sdSpec {
		sp := sdBaseSpec()
		sp.Bounds = b
		return sp
	}
	for _, tc := range []struct {
		name    string
		scale   float64
		cw, ch  int32
		setup   [][]byte
		sp      sdSpec
		mp      crdMap
		anchors []sdAnchor
		white   [][2]int
	}{
		{
			name:  "world translation floors x and rounds y",
			scale: 1, cw: 10, ch: 8,
			setup: [][]byte{crdSetWorld(w75)},
			sp:    base,
			mp:    crdMapFor(1, &w75, 0, 0, 0, 0, 0, 0, 0, 0),
			anchors: []sdAnchor{
				{X: 1, Y: 5, Want: sdSamplePix(0, 0)}, {X: 5, Y: 5, Want: sdSamplePix(0, 4)},
				{X: 1, Y: 4, Want: sdSamplePix(1, 0)}, {X: 1, Y: 3, Want: sdSamplePix(2, 0)}, {X: 5, Y: 3, Want: sdSamplePix(2, 4)},
			},
			white: [][2]int{{0, 5}, {6, 5}, {1, 6}, {1, 2}, {5, 2}, {9, 7}},
		},
		{
			name:  "negative fractional world coordinates use floor for x and round for y",
			scale: 1, cw: 10, ch: 8,
			setup: [][]byte{crdSetWorld(wNeg)},
			sp:    withBounds(RectL{0, -1, 30, 20}),
			mp:    crdMapFor(1, &wNeg, 0, 0, 0, 0, 0, 0, 0, 0),
			anchors: []sdAnchor{
				{X: 0, Y: 1, Want: sdSamplePix(0, 1)}, {X: 3, Y: 1, Want: sdSamplePix(0, 4)},
				{X: 0, Y: 0, Want: sdSamplePix(1, 1)}, {X: 3, Y: 0, Want: sdSamplePix(1, 4)},
			},
			white: [][2]int{{4, 1}, {4, 0}, {0, 2}, {0, 3}, {9, 7}, {3, 2}, {0, 7}},
		},
		{
			name:  "viewport extent doubles logical coordinates",
			scale: 1, cw: 12, ch: 10,
			setup: [][]byte{crdViewExt(2, 2)},
			sp:    base,
			mp:    crdMapFor(1, nil, 0, 0, 0, 0, 0, 0, 2, 2),
			anchors: []sdAnchor{
				{X: 2, Y: 8, Want: sdSamplePix(0, 0)}, {X: 10, Y: 8, Want: sdSamplePix(0, 4)},
				{X: 4, Y: 6, Want: sdSamplePix(1, 1)}, {X: 2, Y: 4, Want: sdSamplePix(2, 0)}, {X: 6, Y: 4, Want: sdSamplePix(2, 2)},
			},
			white: [][2]int{{3, 8}, {2, 7}, {2, 9}, {11, 8}, {0, 8}, {2, 0}, {10, 9}},
		},
		{
			name:  "window extent halves mapped results with overwrite on collisions",
			scale: 1, cw: 8, ch: 6,
			setup: [][]byte{crdWindowExt(2, 2)},
			sp:    base,
			mp:    crdMapFor(1, nil, 0, 0, 2, 2, 0, 0, 0, 0),
			anchors: []sdAnchor{
				{X: 0, Y: 2, Want: sdSamplePix(1, 0)}, {X: 1, Y: 2, Want: sdSamplePix(1, 2)}, {X: 2, Y: 2, Want: sdSamplePix(1, 4)},
				{X: 0, Y: 1, Want: sdSamplePix(2, 0)}, {X: 1, Y: 1, Want: sdSamplePix(2, 2)}, {X: 2, Y: 1, Want: sdSamplePix(2, 4)},
			},
			white: [][2]int{{3, 2}, {3, 1}, {0, 3}, {0, 0}, {7, 5}, {2, 3}},
		},
		{
			name:  "window and viewport origins shift output",
			scale: 1, cw: 12, ch: 10,
			setup: [][]byte{crdWindowOrg(1, 2), crdViewOrg(3, 1)},
			sp:    base,
			mp:    crdMapFor(1, nil, 1, 2, 1, 1, 3, 1, 1, 1),
			anchors: []sdAnchor{
				{X: 3, Y: 3, Want: sdSamplePix(0, 0)}, {X: 7, Y: 3, Want: sdSamplePix(0, 4)},
				{X: 3, Y: 2, Want: sdSamplePix(1, 0)}, {X: 3, Y: 1, Want: sdSamplePix(2, 0)}, {X: 7, Y: 1, Want: sdSamplePix(2, 4)},
			},
			white: [][2]int{{2, 3}, {8, 3}, {3, 4}, {3, 0}, {3, 5}, {11, 9}},
		},
		{
			name:  "scaled device with fractional world offset",
			scale: 2, cw: 10, ch: 8,
			setup: [][]byte{crdSetWorld(wQuarter)},
			sp:    base,
			mp:    crdMapFor(2, &wQuarter, 0, 0, 0, 0, 0, 0, 0, 0),
			anchors: []sdAnchor{
				{X: 2, Y: 9, Want: sdSamplePix(0, 0)}, {X: 3, Y: 9, Want: sdSamplePix(0, 0)}, {X: 2, Y: 10, Want: sdSamplePix(0, 0)}, {X: 3, Y: 10, Want: sdSamplePix(0, 0)},
				{X: 10, Y: 9, Want: sdSamplePix(0, 4)}, {X: 11, Y: 10, Want: sdSamplePix(0, 4)},
				{X: 2, Y: 7, Want: sdSamplePix(1, 0)}, {X: 3, Y: 8, Want: sdSamplePix(1, 0)},
				{X: 2, Y: 5, Want: sdSamplePix(2, 0)}, {X: 3, Y: 6, Want: sdSamplePix(2, 0)}, {X: 10, Y: 5, Want: sdSamplePix(2, 4)}, {X: 11, Y: 6, Want: sdSamplePix(2, 4)},
			},
			white: [][2]int{{0, 9}, {1, 9}, {2, 11}, {3, 11}, {2, 4}, {3, 4}, {12, 9}, {13, 9}, {10, 11}, {0, 0}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recs := append(append([][]byte(nil), tc.setup...), sdRecord(tc.sp))
			_, _, got := crdPlay(t, sdWire(tc.cw, tc.ch, recs...), tc.scale)
			sdCheckAnchors(t, got, tc.anchors, tc.white...)
			want := sdDeviceCanvas(tc.cw, tc.ch, tc.scale)
			sdOraclePaint(want, tc.mp, tc.scale, nil, sdExpectedRows(tc.sp, 5, 3, sampleRGBA))
			crdCheck(t, tc.name, got, want)
		})
	}
}

// ---------- 严格线协议端到端与 RenderToImage ----------

// sdOracleDecode 是独立于生产解码器的扫描线重算：读取完整 EMR_SETDIBITSTODEVICE
// 记录，按 MS-EMF §2.3.11 与 GDI GM_COMPATIBLE 的放置规则得出逻辑扫描线。它只
// 依赖测试内编码器与文档化契约，覆盖 BI_RGB 的 1/2/4/8/16/24/32bpp 与
// BI_BITFIELDS 的 16/32bpp（16bpp BI_RGB 为 555）。
func sdOracleDecode(rec []byte) []sdOracleRow {
	u32 := func(off int) uint32 { return binary.LittleEndian.Uint32(rec[off : off+4]) }
	i32 := func(off int) int32 { return int32(u32(off)) }
	cl, ct := i32(8), i32(12)
	xs, ys := i32(32), i32(36)
	cxs, cys := i32(40), i32(44)
	offBmi, cbBmi := u32(48), u32(52)
	offBits, cbBits := u32(56), u32(60)
	start, scans := i32(68), i32(72)
	bmi := rec[offBmi : offBmi+cbBmi]
	bits := rec[offBits : offBits+cbBits]
	biSize := sdU32At(bmi, 0)
	var w, h int
	var bpp int
	var comp, clrUsed uint32
	hdrEnd := 0
	if biSize == 12 {
		w = int(int16(binary.LittleEndian.Uint16(bmi[4:6])))
		h = int(int16(binary.LittleEndian.Uint16(bmi[6:8])))
		bpp = int(binary.LittleEndian.Uint16(bmi[10:12]))
		hdrEnd = 12
	} else {
		w = int(sdI32At(bmi, 4))
		h = int(sdI32At(bmi, 8))
		bpp = int(binary.LittleEndian.Uint16(bmi[14:16]))
		comp = sdU32At(bmi, 16)
		clrUsed = sdU32At(bmi, 32)
		hdrEnd = int(biSize)
	}
	topDown := h < 0
	hh := h
	if topDown {
		hh = -hh
	}
	stride := sdStride(w, bpp)

	// 调色板：BGRx 四字节项（R=bmi[o+2]、G=bmi[o+1]、B=bmi[o]，A 恒 255），项数
	// 为 clrUsed（非零且小于 2^bpp 时）或 2^bpp；头部在此前结束的项保留零值 RGBA{}。
	var pal []color.RGBA
	if bpp <= 8 {
		n := 1 << uint(bpp)
		if clrUsed != 0 && int(clrUsed) < n {
			n = int(clrUsed)
		}
		pal = make([]color.RGBA, n)
		for i := 0; i < n; i++ {
			o := hdrEnd + i*4
			if o+4 > len(bmi) {
				break
			}
			pal[i] = color.RGBA{R: bmi[o+2], G: bmi[o+1], B: bmi[o], A: 255}
		}
	}
	// 位域通道：v 取掩码内的位段，右移尾随零后若位宽不足 8 位则按 v*255/(2^width-1)
	// 扩展到 0..255；位宽 ≥8 截取低 8 位。掩码为 0 的通道恒为 0。
	expand := func(val, mask uint32) uint8 {
		if mask == 0 {
			return 0
		}
		v := val & mask
		shift := uint(0)
		for mask&1 == 0 {
			mask >>= 1
			shift++
		}
		width := 0
		for m := mask; m != 0; m >>= 1 {
			width++
		}
		v >>= shift
		if width >= 8 {
			return uint8(v)
		}
		return uint8(v * 255 / ((1 << width) - 1))
	}
	var rMask, gMask, bMask uint32
	if comp == biBitfields {
		rMask = sdU32At(bmi, 40)
		gMask = sdU32At(bmi, 44)
		bMask = sdU32At(bmi, 48)
	}
	pixAt := func(row []byte, sx int) color.RGBA {
		switch bpp {
		case 24:
			o := sx * 3
			return color.RGBA{R: row[o+2], G: row[o+1], B: row[o], A: 255}
		case 32:
			o := sx * 4
			if comp == biBitfields {
				v := binary.LittleEndian.Uint32(row[o : o+4])
				return color.RGBA{R: expand(v, rMask), G: expand(v, gMask), B: expand(v, bMask), A: 255}
			}
			// BI_RGB：忽略第四字节，alpha 固定为 255。
			return color.RGBA{R: row[o+2], G: row[o+1], B: row[o], A: 255}
		case 16:
			v := uint32(binary.LittleEndian.Uint16(row[sx*2 : sx*2+2]))
			if comp == biBitfields {
				return color.RGBA{R: expand(v, rMask), G: expand(v, gMask), B: expand(v, bMask), A: 255}
			}
			// BI_RGB 16bpp：高位起 R/G/B 各 5 位，低位空 1 位。
			return color.RGBA{
				R: uint8(uint32((v>>10)&0x1F) * 255 / 31),
				G: uint8(uint32((v>>5)&0x1F) * 255 / 31),
				B: uint8(uint32(v&0x1F) * 255 / 31),
				A: 255,
			}
		}
		// 索引位图：1/2/4bpp 行内高位在前。
		var idx int
		switch bpp {
		case 8:
			idx = int(row[sx])
		case 4:
			idx = int(row[sx/2] >> 4)
			if sx%2 == 1 {
				idx = int(row[sx/2] & 0x0F)
			}
		case 2:
			idx = int(row[sx/4]>>uint(6-2*(sx%4))) & 3
		case 1:
			idx = int(row[sx/8]>>uint(7-sx%8)) & 1
		}
		if idx < len(pal) {
			return pal[idx]
		}
		return color.RGBA{A: 255}
	}

	// 可见源列：逻辑列 dx = sx-xSrc，只保留 sx∈[max(0,xSrc), min(w,xSrc+cxSrc))；
	// 被裁掉的源列不占逻辑列，X = rclBounds.Left + (sx-xSrc)。
	sx0, sx1 := xs, xs+cxs
	if sx0 < 0 {
		sx0 = 0
	}
	if sx1 > int32(w) {
		sx1 = int32(w)
	}
	if sx0 >= sx1 || scans <= 0 || cys <= 0 {
		return nil
	}
	// 行映射：delta 是本段底边相对 cySrc 的偏移。
	//   向上位图（biHeight>0）：j = hh-1+delta-iStartScan-k；rclBounds.Left<0 时参考
	//     实现整体下移一行（delta++）。
	//   向下位图（biHeight<0）：j = delta+k-iStartScan，且 k<iStartScan 的存储行跳过。
	// 只有 0 ≤ j < cySrc 的行被写出。
	delta := int(cys) - hh + int(ys)
	if cl < 0 && !topDown {
		delta++
	}
	nrows := len(bits) / stride
	if nrows > hh {
		nrows = hh
	}
	count := int(scans)
	if count > nrows {
		count = nrows
	}
	var out []sdOracleRow
	for k := 0; k < count; k++ {
		var j int
		if topDown {
			if k < int(start) {
				continue
			}
			j = delta + k - int(start)
		} else {
			j = hh - 1 + delta - int(start) - k
		}
		if j < 0 || j >= int(cys) {
			continue
		}
		row := bits[k*stride:]
		pix := make([]color.RGBA, 0, int(sx1-sx0))
		for sx := sx0; sx < sx1; sx++ {
			pix = append(pix, pixAt(row, int(sx)))
		}
		out = append(out, sdOracleRow{X: cl + (sx0 - xs), Y: ct + int32(j), Pix: pix})
	}
	return out
}

func sdI32At(b []byte, off int) int32  { return int32(binary.LittleEndian.Uint32(b[off : off+4])) }
func sdU32At(b []byte, off int) uint32 { return binary.LittleEndian.Uint32(b[off : off+4]) }

// sdRenderToImage 走公开的 RenderToImage(data, 100, 100) 契约：2× 超采样回放后
// 双线性降到 header 尺寸。只把实际输出交给调用方，不参与期望计算。
func sdRenderToImage(t *testing.T, data []byte) *image.RGBA {
	t.Helper()
	img, err := RenderToImage(data, 100, 100)
	if err != nil {
		t.Fatalf("RenderToImage: %v", err)
	}
	out, ok := img.(*image.RGBA)
	if !ok || out == nil {
		t.Fatalf("RenderToImage returned %T", img)
	}
	return out
}

func TestClipRasterDIRECTWireSetDIBitsToDevice(t *testing.T) {
	const cw, ch int32 = 10, 8

	t.Run("bottom-up 24bpp identity", func(t *testing.T) {
		sp := sdBaseSpec()
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		// 存储行 k 落在 Y=rclBounds.Top+(2-k)=4-k、X=rclBounds.Left=1，xDest/yDest 不参与。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 1, Y: 4, Want: sdSamplePix(0, 0)}, {X: 5, Y: 4, Want: sdSamplePix(0, 4)},
			{X: 1, Y: 3, Want: sdSamplePix(1, 0)}, {X: 3, Y: 3, Want: sdSamplePix(1, 2)},
			{X: 1, Y: 2, Want: sdSamplePix(2, 0)}, {X: 5, Y: 2, Want: sdSamplePix(2, 4)},
		}, [2]int{0, 4}, [2]int{6, 4}, [2]int{1, 5}, [2]int{1, 1}, [2]int{0, 0}, [2]int{9, 7})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "bottom-up 24bpp", got, want)
	})

	t.Run("top-down 24bpp identity", func(t *testing.T) {
		sp := sdBaseSpec()
		sp.Bmi = sdHeader(40, 5, -3, 1, 24, biRGB, 0)
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		// delta = cySrc-hh+ySrc = 0：存储行 k 直接落到 Y=rclBounds.Top+k=2+k。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 1, Y: 2, Want: sdSamplePix(0, 0)}, {X: 5, Y: 2, Want: sdSamplePix(0, 4)},
			{X: 1, Y: 3, Want: sdSamplePix(1, 0)}, {X: 3, Y: 3, Want: sdSamplePix(1, 2)},
			{X: 1, Y: 4, Want: sdSamplePix(2, 0)}, {X: 5, Y: 4, Want: sdSamplePix(2, 4)},
		}, [2]int{0, 2}, [2]int{6, 2}, [2]int{1, 5}, [2]int{1, 1}, [2]int{0, 0}, [2]int{9, 7})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "top-down 24bpp", got, want)
	})

	t.Run("xSrc interior window and right clamp", func(t *testing.T) {
		sp := sdBaseSpec()
		sp.XSrc, sp.CX = 2, 6 // sx+cxSrc=8 超出位图宽 5：可见源列仅 sx=2,3,4。
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		// 可见源列 sx 映射到 X=rclBounds.Left+(sx-xSrc)=1..3。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 1, Y: 4, Want: sdSamplePix(0, 2)}, {X: 3, Y: 4, Want: sdSamplePix(0, 4)},
			{X: 1, Y: 3, Want: sdSamplePix(1, 2)}, {X: 3, Y: 3, Want: sdSamplePix(1, 4)},
			{X: 1, Y: 2, Want: sdSamplePix(2, 2)}, {X: 3, Y: 2, Want: sdSamplePix(2, 4)},
		}, [2]int{0, 4}, [2]int{4, 4}, [2]int{0, 3}, [2]int{4, 2}, [2]int{0, 2}, [2]int{9, 7})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "xSrc window", got, want)
	})

	t.Run("negative xSrc discards left columns", func(t *testing.T) {
		sp := sdBaseSpec()
		sp.XSrc, sp.CX = -2, 6 // 逻辑列 dx=0,1 无源；dx=2..5 取 sx=0..3。
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		// 首个可见源列 sx=0 落在 X=rclBounds.Left+(0-(-2))=3，末列 sx=3 落在 X=6。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 3, Y: 4, Want: sdSamplePix(0, 0)}, {X: 6, Y: 4, Want: sdSamplePix(0, 3)},
			{X: 3, Y: 3, Want: sdSamplePix(1, 0)}, {X: 6, Y: 3, Want: sdSamplePix(1, 3)},
			{X: 3, Y: 2, Want: sdSamplePix(2, 0)}, {X: 6, Y: 2, Want: sdSamplePix(2, 3)},
		}, [2]int{2, 4}, [2]int{7, 4}, [2]int{2, 3}, [2]int{7, 2}, [2]int{3, 5}, [2]int{3, 1})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "negative xSrc", got, want)
	})

	t.Run("negative rclBounds shifts bottom-up rows down one", func(t *testing.T) {
		sp := sdBaseSpec()
		sp.Bounds = RectL{-3, -2, 30, 20}
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		// delta 由 0 加一：j=hh-1+delta-k=3-k。k=0 落 j=3 越界；k=1 落 j=2 → Y=-2+2=0，
		// X=-3..1 只有列 0,1 在画布内（对应源列 3,4）；k=2 落 j=1 → Y=-1 不可见。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 0, Y: 0, Want: sdSamplePix(1, 3)}, {X: 1, Y: 0, Want: sdSamplePix(1, 4)},
		}, [2]int{2, 0}, [2]int{0, 1}, [2]int{1, 1}, [2]int{0, 7}, [2]int{9, 0})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "negative bounds bottom-up", got, want)
	})

	t.Run("negative rclBounds leaves top-down rows alone", func(t *testing.T) {
		sp := sdBaseSpec()
		sp.Bmi = sdHeader(40, 5, -3, 1, 24, biRGB, 0)
		sp.Bounds = RectL{-3, -2, 30, 20}
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		// 向下位图不加一：j=k。k=0 → Y=-2、k=1 → Y=-1 均不可见；k=2 → Y=0，
		// X=-3..1 只留列 0,1（源列 3,4）。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 0, Y: 0, Want: sdSamplePix(2, 3)}, {X: 1, Y: 0, Want: sdSamplePix(2, 4)},
		}, [2]int{2, 0}, [2]int{0, 1}, [2]int{1, 1}, [2]int{0, 7}, [2]int{9, 0})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "negative bounds top-down", got, want)
	})

	t.Run("off-canvas rclBounds clip to the device", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			b       RectL
			anchors []sdAnchor
			white   [][2]int
		}{
			{
				name: "right below canvas",
				b:    RectL{8, 6, 30, 20},
				// X=8..12、Y=4+j：k=0→Y=8 越界，k=1→Y=7，k=2→Y=6；每行只留列 8,9（源列 0,1）。
				anchors: []sdAnchor{
					{X: 8, Y: 7, Want: sdSamplePix(1, 0)}, {X: 9, Y: 7, Want: sdSamplePix(1, 1)},
					{X: 8, Y: 6, Want: sdSamplePix(2, 0)}, {X: 9, Y: 6, Want: sdSamplePix(2, 1)},
				},
				white: [][2]int{{7, 7}, {7, 6}, {8, 5}, {9, 5}, {7, 5}},
			},
			{
				name: "straddles right edge",
				b:    RectL{7, 4, 30, 20},
				// X=7..11、Y=4+j：列 7,8,9 可见（源列 0,1,2）；k=0→Y=6，k=1→Y=5，k=2→Y=4。
				anchors: []sdAnchor{
					{X: 7, Y: 6, Want: sdSamplePix(0, 0)}, {X: 9, Y: 6, Want: sdSamplePix(0, 2)},
					{X: 7, Y: 4, Want: sdSamplePix(2, 0)}, {X: 9, Y: 4, Want: sdSamplePix(2, 2)},
				},
				white: [][2]int{{6, 6}, {6, 4}, {7, 7}, {7, 3}, {9, 3}},
			},
			{
				name: "fully left and below",
				b:    RectL{-9, -9, 30, 20},
				// j=3-k：k=0 越界，k=1→Y=-7，k=2→Y=-8，全部在画布外。
				white: [][2]int{{0, 0}, {9, 7}, {0, 7}, {5, 4}, {9, 0}},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				sp := sdBaseSpec()
				sp.Bounds = tc.b
				_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
				sdCheckAnchors(t, got, tc.anchors, tc.white...)
				want := sdDeviceCanvas(cw, ch, 1)
				sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
				crdCheck(t, tc.name, got, want)
			})
		}
	})

	// 6 行同色位图，用于固定 iStartScan/cScans/ySrc/cySrc 的条带落点。
	colors := []color.RGBA{
		{R: 220, G: 20, B: 20, A: 255},  // c0 红
		{R: 20, G: 200, B: 20, A: 255},  // c1 绿
		{R: 20, G: 20, B: 220, A: 255},  // c2 蓝
		{R: 220, G: 220, B: 20, A: 255}, // c3 黄
		{R: 220, G: 20, B: 220, A: 255}, // c4 品红
		{R: 20, G: 220, B: 220, A: 255}, // c5 青
	}
	const bandW = 4
	bandRows := make([][]uint32, len(colors))
	for k, c := range colors {
		bandRows[k] = make([]uint32, bandW)
		for x := 0; x < bandW; x++ {
			bandRows[k][x] = sdBGRA(c.B, c.G, c.R, 0)
		}
	}
	mkBand := func(topDown bool, ys, cy, start, scans int32) sdSpec {
		h := int32(len(colors))
		if topDown {
			h = -h
		}
		return sdSpec{
			Bounds: RectL{1, 0, 30, 20}, CX: bandW, CY: cy, YSrc: ys, Start: start, Scans: scans,
			Bmi: sdHeader(40, bandW, h, 1, 32, biRGB, 0), Bits: sdPack32(bandW, bandRows),
		}
	}
	for _, tc := range []struct {
		name  string
		sp    sdSpec
		y0    int
		bands []color.RGBA // 逻辑 Y=y0 起自下而上每行颜色；列 x∈[1,1+bandW)
	}{
		// 向上位图：j = 5+delta-start-k，delta=cy-6+ys；Y=j。
		{"bottom-up all rows", mkBand(false, 0, 6, 0, 6), 0, []color.RGBA{colors[5], colors[4], colors[3], colors[2], colors[1], colors[0]}},
		// start=2,scans=2：k=0 落 j=3、k=1 落 j=2（start 把整段下移而不是挑选存储行）。
		{"bottom-up start shifts rows down", mkBand(false, 0, 6, 2, 2), 2, []color.RGBA{colors[1], colors[0]}},
		// start=4,scans=4：k=0,1 落 j=1,0；k=2,3 落 j=-1,-2 丢弃。
		{"bottom-up start near top drops rows above", mkBand(false, 0, 6, 4, 4), 0, []color.RGBA{colors[1], colors[0]}},
		{"bottom-up scans limits rows", mkBand(false, 0, 6, 0, 3), 3, []color.RGBA{colors[2], colors[1], colors[0]}},
		// ySrc=2：delta=2，j=7-k：k=0,1 落 j=7,6 越界（cy=6）；k=2..5 落 j=5..2。
		{"bottom-up ySrc pushes rows past bottom", mkBand(false, 2, 6, 0, 6), 2, []color.RGBA{colors[5], colors[4], colors[3], colors[2]}},
		// cy=4：delta=-2，j=3-k：k=0..3 落 j=3..0，k=4,5 落 j=-1,-2 丢弃。
		{"bottom-up smaller cySrc truncates at top", mkBand(false, 0, 4, 0, 6), 0, []color.RGBA{colors[3], colors[2], colors[1], colors[0]}},
		// cy=8：delta=2，j=7-k：k=0,1 落 j=7,6；k=2..5 落 j=5..2（上方 j=0,1 保持空白）。
		{"bottom-up larger cySrc shifts rows up", mkBand(false, 0, 8, 0, 6), 2, []color.RGBA{colors[5], colors[4], colors[3], colors[2], colors[1], colors[0]}},
		// 向下位图：j = delta+k-start，delta=cy-6+ys；Y=j。
		{"top-down all rows", mkBand(true, 0, 6, 0, 6), 0, []color.RGBA{colors[0], colors[1], colors[2], colors[3], colors[4], colors[5]}},
		// start=1,scans=2：k=0 被跳过；k=1 落 j=0（颜色 c1）。
		{"top-down skips storage rows before start", mkBand(true, 0, 6, 1, 2), 0, []color.RGBA{colors[1]}},
		// start=4,scans=6：k=0..3 被跳过，k=4 落 j=0、k=5 落 j=1。
		{"top-down start near end", mkBand(true, 0, 6, 4, 6), 0, []color.RGBA{colors[4], colors[5]}},
		// ySrc=1,cy=8：delta=3，j=3+k−start：k=0 落 j=3；start=0,scans=2 → Y=3,4 为 c0,c1。
		{"top-down ySrc and larger cySrc shift down", mkBand(true, 1, 8, 0, 2), 3, []color.RGBA{colors[0], colors[1]}},
		// cy=4：delta=-2，j=k−2：k=0,1 落 j=-2,-1 丢弃；k=2..5 落 j=0..3。
		{"top-down smaller cySrc drops leading rows", mkBand(true, 0, 4, 0, 6), 0, []color.RGBA{colors[2], colors[3], colors[4], colors[5]}},
	} {
		t.Run("band "+tc.name, func(t *testing.T) {
			_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(tc.sp)), 1)
			// 独立全画布核对：条带外全部白底，条带内 X=1..4 为预期颜色，列 0 与 5..9 为白。
			rowColor := func(y int) (color.RGBA, bool) {
				i := y - tc.y0
				if i < 0 || i >= len(tc.bands) {
					return sdWhite, false
				}
				return tc.bands[i], true
			}
			for y := 0; y < int(ch); y++ {
				c, inBand := rowColor(y)
				for x := 0; x < int(cw); x++ {
					want := sdWhite
					if inBand && x >= 1 && x < 1+bandW {
						want = c
					}
					if px := got.RGBAAt(x, y); px != want {
						t.Fatalf("%s: pixel (%d,%d) = %v, want %v", tc.name, x, y, px, want)
					}
				}
			}
			want := sdDeviceCanvas(cw, ch, 1)
			sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(tc.sp)))
			crdCheck(t, tc.name, got, want)
		})
	}

	t.Run("8bpp palette bitmap", func(t *testing.T) {
		sp := sdSpec{
			Bounds: RectL{1, 1, 30, 20}, CX: 4, CY: 3,
			Bmi:   bCat(sdHeader(40, 4, 3, 1, 8, biRGB, 0), sdPalette(256)),
			Bits:  sdPackIndexed(4, 8, [][]int{{0, 1, 2, 3}, {4, 5, 6, 7}, {1, 3, 5, 7}}),
			Scans: 3,
		}
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		// 向上位图：k=0 → Y=3，k=1 → Y=2，k=2 → Y=1；X=1..4。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 1, Y: 3, Want: sdPalRGBA(0)}, {X: 4, Y: 3, Want: sdPalRGBA(3)},
			{X: 1, Y: 2, Want: sdPalRGBA(4)}, {X: 4, Y: 2, Want: sdPalRGBA(7)},
			{X: 1, Y: 1, Want: sdPalRGBA(1)}, {X: 4, Y: 1, Want: sdPalRGBA(7)},
		}, [2]int{0, 3}, [2]int{5, 3}, [2]int{1, 4}, [2]int{1, 0}, [2]int{9, 7})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "8bpp palette", got, want)
	})

	t.Run("8bpp clrUsed smaller than bit depth", func(t *testing.T) {
		sp := sdSpec{
			Bounds: RectL{2, 2, 30, 20}, CX: 4, CY: 1,
			Bmi:   bCat(sdHeader(40, 4, 1, 1, 8, biRGB, 3), sdPalette(8)),
			Bits:  sdPackIndexed(4, 8, [][]int{{2, 3, 0, 7}}),
			Scans: 1,
		}
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		// 逻辑调色板取 clrUsed=3：索引 3 与 7 越界 → 不透明纯黑 {A:255}（区别于截断项的全零 RGBA{}）。
		black := color.RGBA{A: 255}
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 2, Y: 2, Want: sdPalRGBA(2)}, {X: 3, Y: 2, Want: black},
			{X: 4, Y: 2, Want: sdPalRGBA(0)}, {X: 5, Y: 2, Want: black},
		}, [2]int{1, 2}, [2]int{6, 2}, [2]int{2, 1}, [2]int{2, 3})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "8bpp clrUsed=3", got, want)
	})

	t.Run("32bpp BI_RGB ignores fourth byte", func(t *testing.T) {
		rows32 := [][]uint32{
			{sdBGRA(10, 20, 30, 0xEE), sdBGRA(40, 50, 60, 0xDD), sdBGRA(70, 80, 90, 0xCC), sdBGRA(100, 110, 120, 0xBB)},
			{sdBGRA(130, 140, 150, 0xAA), sdBGRA(160, 170, 180, 0x99), sdBGRA(190, 200, 210, 0x88), sdBGRA(220, 230, 240, 0x77)},
		}
		sp := sdSpec{
			Bounds: RectL{2, 3, 30, 20}, CX: 4, CY: 2,
			Bmi: sdHeader(40, 4, 2, 1, 32, biRGB, 0), Bits: sdPack32(4, rows32), Scans: 2,
		}
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		// k=0 → Y=4，k=1 → Y=3；颜色取低三字节 R,G,B，第四字节被丢弃且不产生半透明。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 2, Y: 4, Want: color.RGBA{R: 30, G: 20, B: 10, A: 255}},
			{X: 5, Y: 4, Want: color.RGBA{R: 120, G: 110, B: 100, A: 255}},
			{X: 2, Y: 3, Want: color.RGBA{R: 150, G: 140, B: 130, A: 255}},
			{X: 5, Y: 3, Want: color.RGBA{R: 240, G: 230, B: 220, A: 255}},
		}, [2]int{1, 4}, [2]int{6, 4}, [2]int{2, 5}, [2]int{2, 2}, [2]int{9, 0})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "32bpp BI_RGB", got, want)
	})

	t.Run("16bpp BI_RGB is 555", func(t *testing.T) {
		v16 := func(r, g, b uint32) uint16 { return uint16(r<<10 | g<<5 | b) }
		rows16 := [][]uint16{
			{v16(31, 0, 0), v16(0, 31, 0), v16(0, 0, 31), v16(31, 31, 31), v16(16, 8, 4)},
			{v16(1, 2, 3), v16(30, 15, 0), v16(0, 0, 0), v16(7, 25, 12), v16(31, 0, 31)},
		}
		sp := sdSpec{
			Bounds: RectL{3, 2, 30, 20}, CX: 5, CY: 2,
			Bmi: sdHeader(40, 5, 2, 1, 16, biRGB, 0), Bits: sdPack16(5, rows16), Scans: 2,
		}
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		exp5 := func(v uint32) uint8 { return uint8(v * 255 / 31) }
		// k=0 → Y=3，k=1 → Y=2；每通道 v*255/31 取整：16→131、8→65、4→32。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 3, Y: 3, Want: color.RGBA{R: 255, A: 255}},
			{X: 4, Y: 3, Want: color.RGBA{G: 255, A: 255}},
			{X: 5, Y: 3, Want: color.RGBA{B: 255, A: 255}},
			{X: 6, Y: 3, Want: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
			{X: 7, Y: 3, Want: color.RGBA{R: exp5(16), G: exp5(8), B: exp5(4), A: 255}},
			{X: 3, Y: 2, Want: color.RGBA{R: exp5(1), G: exp5(2), B: exp5(3), A: 255}},
			{X: 5, Y: 2, Want: color.RGBA{A: 255}},
			{X: 7, Y: 2, Want: color.RGBA{R: 255, G: 0, B: 255, A: 255}},
		}, [2]int{2, 3}, [2]int{8, 3}, [2]int{3, 4}, [2]int{3, 1}, [2]int{9, 7})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "16bpp 555", got, want)
	})

	t.Run("16bpp BI_BITFIELDS 565", func(t *testing.T) {
		v565 := func(r, g, b uint32) uint16 { return uint16(r<<11 | g<<5 | b) }
		rows := [][]uint16{{v565(31, 63, 31), v565(31, 0, 0), v565(0, 63, 0), v565(0, 0, 31), v565(16, 32, 4)}}
		hdr := sdSetMasks(sdHeader(52, 5, 1, 1, 16, biBitfields, 0), 0xF800, 0x07E0, 0x001F)
		sp := sdSpec{
			Bounds: RectL{4, 5, 30, 20}, CX: 5, CY: 1,
			Bmi: hdr, Bits: sdPack16(5, rows), Scans: 1,
		}
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		// R 5 位、G 6 位、B 5 位：G 的满量程 63 映射到 255（不是 5 位的 31）。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 4, Y: 5, Want: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
			{X: 5, Y: 5, Want: color.RGBA{R: 255, A: 255}},
			{X: 6, Y: 5, Want: color.RGBA{G: 255, A: 255}},
			{X: 7, Y: 5, Want: color.RGBA{B: 255, A: 255}},
			{X: 8, Y: 5, Want: color.RGBA{R: uint8(16 * 255 / 31), G: uint8(32 * 255 / 63), B: uint8(4 * 255 / 31), A: 255}},
		}, [2]int{3, 5}, [2]int{9, 5}, [2]int{4, 4}, [2]int{4, 6})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "16bpp 565", got, want)
	})

	t.Run("32bpp BI_BITFIELDS with reordered masks", func(t *testing.T) {
		hdr := sdSetMasks(sdHeader(56, 3, 1, 1, 32, biBitfields, 0), 0x000000FF, 0x0000FF00, 0x00FF0000)
		sp := sdSpec{
			Bounds: RectL{4, 4, 30, 20}, CX: 3, CY: 1,
			Bmi: hdr, Bits: sdPack32(3, [][]uint32{{0x00332211, 0x00FF8040, 0x00010203}}), Scans: 1,
		}
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		// 掩码把 R 放在最低字节、B 放在第三字节：0x00332211 → R=0x11,G=0x22,B=0x33。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 4, Y: 4, Want: color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}},
			{X: 5, Y: 4, Want: color.RGBA{R: 0x40, G: 0x80, B: 0xFF, A: 255}},
			{X: 6, Y: 4, Want: color.RGBA{R: 0x03, G: 0x02, B: 0x01, A: 255}},
		}, [2]int{3, 4}, [2]int{7, 4}, [2]int{4, 3}, [2]int{4, 5})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "32bpp masks", got, want)
	})

	t.Run("truncated palette stays raw zero RGBA end to end", func(t *testing.T) {
		sp := sdSpec{
			Bounds: RectL{1, 1, 30, 20}, CX: 4, CY: 1,
			Bmi:   bCat(sdHeader(40, 4, 1, 1, 8, biRGB, 8), sdPalette(2)),
			Bits:  sdPackIndexed(4, 8, [][]int{{0, 1, 2, 7}}),
			Scans: 1,
		}
		_, _, got := crdPlay(t, sdWire(cw, ch, sdRecord(sp)), 1)
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 1, Y: 1, Want: sdPalRGBA(0)}, {X: 2, Y: 1, Want: sdPalRGBA(1)},
			{X: 3, Y: 1, Want: color.RGBA{}}, {X: 4, Y: 1, Want: color.RGBA{}},
		}, [2]int{0, 1}, [2]int{5, 1}, [2]int{1, 0}, [2]int{1, 2})
		// 生产解码器留零值 RGBA{}，设备再原样覆写 RGBA 通道（含 A=0）；oracle 同样保留零值。
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdIdentity(1), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "truncated palette", got, want)
	})

	t.Run("clip plus viewport origin trims scanlines", func(t *testing.T) {
		sp := sdBaseSpec()
		clip := RectL{1, 1, 4, 3}
		data := sdWire(cw, ch, crdViewOrg(5, 4), clipRectRec(EMR_INTERSECTCLIPRECT, clip), sdRecord(sp))
		_, _, got := crdPlay(t, data, 1)
		// 视口原点 (5,4)：逻辑 (1+i, 4-k) → 设备 (6+i, 8-k)，画布高 8 裁掉 Y=4 行的
		// y=8 与列 x=10；裁剪区映射为设备 [6,9)×[5,7)，再裁掉 y=7 与 x=9。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 6, Y: 6, Want: sdSamplePix(2, 0)}, {X: 7, Y: 6, Want: sdSamplePix(2, 1)}, {X: 8, Y: 6, Want: sdSamplePix(2, 2)},
		}, [2]int{9, 6}, [2]int{6, 7}, [2]int{6, 5}, [2]int{5, 6}, [2]int{0, 0}, [2]int{9, 7}, [2]int{0, 7})
		mp := crdMapFor(1, nil, 0, 0, 0, 0, 5, 4, 0, 0)
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, mp, 1, &clip, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "viewport + clip", got, want)
	})

	t.Run("world scale maps and overwrites scanline pixels", func(t *testing.T) {
		wHalf := XForm{M11: 0.5, M22: 0.5}
		sp := sdBaseSpec()
		data := sdWire(cw, ch, crdSetWorld(wHalf), sdRecord(sp))
		_, _, got := crdPlay(t, data, 1)
		// 逻辑 (1+i, Y) → (0.5*(1+i), 0.5*Y)：设备列 floor(0.5,1,1.5,2,2.5)=0,1,1,2,2；
		// 行为 round(2)=2（Y=4）、round(1.5)=2（Y=3）、round(1)=1（Y=2）。Y=4 的行先写
		// py=2，随后被 Y=3 的行逐列覆盖；碰撞的列取靠后的逻辑 x。
		sdCheckAnchors(t, got, []sdAnchor{
			{X: 0, Y: 2, Want: sdSamplePix(1, 0)}, {X: 1, Y: 2, Want: sdSamplePix(1, 2)}, {X: 2, Y: 2, Want: sdSamplePix(1, 4)},
			{X: 0, Y: 1, Want: sdSamplePix(2, 0)}, {X: 1, Y: 1, Want: sdSamplePix(2, 2)}, {X: 2, Y: 1, Want: sdSamplePix(2, 4)},
		}, [2]int{3, 2}, [2]int{3, 1}, [2]int{0, 3}, [2]int{0, 0}, [2]int{9, 7})
		want := sdDeviceCanvas(cw, ch, 1)
		sdOraclePaint(want, crdMapFor(1, &wHalf, 0, 0, 0, 0, 0, 0, 0, 0), 1, nil, sdOracleDecode(sdRecord(sp)))
		crdCheck(t, "world scale", got, want)
	})

	t.Run("RenderToImage uses 2x supersampling and bilinear downsample", func(t *testing.T) {
		sp := sdBaseSpec()
		data := sdWire(cw, ch, sdRecord(sp))
		out := sdRenderToImage(t, data)
		if out.Bounds() != image.Rect(0, 0, int(cw), int(ch)) {
			t.Fatalf("RenderToImage bounds = %v, want %v", out.Bounds(), image.Rect(0, 0, int(cw), int(ch)))
		}
		// 2× 设备：逻辑 (1+i, 4-k) 的每个采样点铺满 2×2 块，其余保持白底。
		full := sdDeviceCanvas(cw, ch, 2)
		sdOraclePaint(full, crdIdentity(2), 2, nil, sdOracleDecode(sdRecord(sp)))
		_, _, got2 := crdPlay(t, data, 2)
		crdCheck(t, "2x device supersampling", got2, full)
		crdCheck(t, "independent RenderToImage downsample", out, crdRenderExpect(full, out.Bounds()))
	})

	t.Run("RenderToImage with palette and clip", func(t *testing.T) {
		sp := sdSpec{
			Bounds: RectL{1, 1, 30, 20}, CX: 4, CY: 3,
			Bmi:   bCat(sdHeader(40, 4, 3, 1, 8, biRGB, 0), sdPalette(256)),
			Bits:  sdPackIndexed(4, 8, [][]int{{0, 1, 2, 3}, {4, 5, 6, 7}, {1, 3, 5, 7}}),
			Scans: 3,
		}
		clip := RectL{2, 2, 4, 4}
		data := sdWire(cw, ch, clipRectRec(EMR_INTERSECTCLIPRECT, clip), sdRecord(sp))
		out := sdRenderToImage(t, data)
		if out.Bounds() != image.Rect(0, 0, int(cw), int(ch)) {
			t.Fatalf("RenderToImage bounds = %v", out.Bounds())
		}
		full := sdDeviceCanvas(cw, ch, 2)
		sdOraclePaint(full, crdIdentity(2), 2, &clip, sdOracleDecode(sdRecord(sp)))
		_, _, got2 := crdPlay(t, data, 2)
		crdCheck(t, "2x clipped palette", got2, full)
		crdCheck(t, "RenderToImage clipped downsample", out, crdRenderExpect(full, out.Bounds()))
	})
}
