package emf

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"
)

// rp3* 是本文件的独立 ROP3 契约套件：期望像素由下面的布尔公式、画刷采样模型
// 与映射模型算出，不调用生产的 rop3*/hatchMask/sampleBrushAt/patBlitOracle。

const (
	rp3SRCCOPY     = 0x00CC0020
	rp3SRCPAINT    = 0x00EE0086
	rp3SRCAND      = 0x008800C6
	rp3SRCINVERT   = 0x00660046
	rp3SRCERASE    = 0x00440328
	rp3NOTSRCCOPY  = 0x00330008
	rp3NOTSRCERASE = 0x001100A6
	rp3MERGECOPY   = 0x00C000CA
	rp3MERGEPAINT  = 0x00BB0226
	rp3PATCOPY     = 0x00F00021
	rp3PATPAINT    = 0x00FB0A09
	rp3PATINVERT   = 0x005A0049
	rp3DSTINVERT   = 0x00550009
	rp3BLACKNESS   = 0x00000042
	rp3WHITENESS   = 0x00FF0062
	rp3DSTCOPY     = 0x00AA0029
)

type rp3Formula func(p, s, d bool) bool

// rp3Named 给出命名 ROP 的布尔定义（MS-WMF Binary Raster Operation）。
var rp3Named = map[uint8]struct {
	name string
	f    rp3Formula
}{
	0x00: {"BLACKNESS", func(p, s, d bool) bool { return false }},
	0xFF: {"WHITENESS", func(p, s, d bool) bool { return true }},
	0xAA: {"DSTCOPY", func(p, s, d bool) bool { return d }},
	0xCC: {"SRCCOPY", func(p, s, d bool) bool { return s }},
	0xF0: {"PATCOPY", func(p, s, d bool) bool { return p }},
	0x0F: {"NOTPATCOPY", func(p, s, d bool) bool { return !p }},
	0x33: {"NOTSRCCOPY", func(p, s, d bool) bool { return !s }},
	0x55: {"DSTINVERT", func(p, s, d bool) bool { return !d }},
	0x66: {"SRCINVERT", func(p, s, d bool) bool { return s != d }},
	0x88: {"SRCAND", func(p, s, d bool) bool { return s && d }},
	0xEE: {"SRCPAINT", func(p, s, d bool) bool { return s || d }},
	0x5A: {"PATINVERT", func(p, s, d bool) bool { return p != d }},
	0x44: {"SRCERASE", func(p, s, d bool) bool { return s && !d }},
	0x11: {"NOTSRCERASE", func(p, s, d bool) bool { return !(s || d) }},
	0xC0: {"MERGECOPY", func(p, s, d bool) bool { return p && s }},
	0xBB: {"MERGEPAINT", func(p, s, d bool) bool { return !s || d }},
	0xFB: {"PATPAINT", func(p, s, d bool) bool { return p || !s || d }},
}

// rp3Truth 按位索引定义求值：index = P<<2 | S<<1 | D，输出位 = (op>>index)&1。
func rp3Truth(op, p, s, d uint8) uint8 {
	var out uint8
	for bit := uint(0); bit < 8; bit++ {
		idx := ((p>>bit)&1)<<2 | ((s>>bit)&1)<<1 | ((d >> bit) & 1)
		out |= ((op >> idx) & 1) << bit
	}
	return out
}

func rp3FormulaByte(f rp3Formula, p, s, d uint8) uint8 {
	var out uint8
	for bit := uint(0); bit < 8; bit++ {
		if f((p>>bit)&1 != 0, (s>>bit)&1 != 0, (d>>bit)&1 != 0) {
			out |= 1 << bit
		}
	}
	return out
}

func rp3Combine(op uint8, p, s, d color.RGBA) color.RGBA {
	return color.RGBA{
		R: rp3Truth(op, p.R, s.R, d.R),
		G: rp3Truth(op, p.G, s.G, d.G),
		B: rp3Truth(op, p.B, s.B, d.B),
		A: 255,
	}
}

// rp3DependsOnP/S 用枚举法判断真值表输出是否随 P/S 变化。
func rp3DependsOnP(op uint8) bool {
	for s := 0; s < 2; s++ {
		for d := 0; d < 2; d++ {
			if rp3Truth(op, 0, uint8(s), uint8(d)) != rp3Truth(op, 1, uint8(s), uint8(d)) {
				return true
			}
		}
	}
	return false
}

func rp3DependsOnS(op uint8) bool {
	for p := 0; p < 2; p++ {
		for d := 0; d < 2; d++ {
			if rp3Truth(op, uint8(p), 0, uint8(d)) != rp3Truth(op, uint8(p), 1, uint8(d)) {
				return true
			}
		}
	}
	return false
}

func TestRop3ByteTable(t *testing.T) {
	values := []uint8{0x00, 0x01, 0x02, 0x04, 0x08, 0x10, 0x20, 0x40, 0x80, 0xFF, 0xA5, 0x5A, 0x3C, 0xC3, 0x81, 0x7E, 0x96, 0x69}
	for oi := 0; oi < 256; oi++ {
		op := uint8(oi)
		named, isNamed := rp3Named[op]
		for _, p := range values {
			for _, s := range values {
				for _, d := range values {
					want := rp3Truth(op, p, s, d)
					if isNamed {
						if fw := rp3FormulaByte(named.f, p, s, d); fw != want {
							t.Fatalf("oracle disagreement for %s: formula=%#02x table=%#02x", named.name, fw, want)
						}
						want = rp3FormulaByte(named.f, p, s, d)
					}
					if got := rop3Byte(op, p, s, d); got != want {
						t.Fatalf("rop3Byte(%#02x, %#02x, %#02x, %#02x) = %#02x, want %#02x", op, p, s, d, got, want)
					}
				}
			}
		}
	}
}

func TestRop3NamedOperations(t *testing.T) {
	p, s, d := uint8(0x3C), uint8(0xA5), uint8(0x69)
	cases := []struct {
		name string
		rop  uint32
		op   uint8
		want uint8
	}{
		{"SRCCOPY", rp3SRCCOPY, 0xCC, s},
		{"SRCPAINT", rp3SRCPAINT, 0xEE, s | d},
		{"SRCAND", rp3SRCAND, 0x88, s & d},
		{"SRCINVERT", rp3SRCINVERT, 0x66, s ^ d},
		{"SRCERASE", rp3SRCERASE, 0x44, s &^ d},
		{"NOTSRCCOPY", rp3NOTSRCCOPY, 0x33, ^s},
		{"NOTSRCERASE", rp3NOTSRCERASE, 0x11, ^(s | d)},
		{"MERGECOPY", rp3MERGECOPY, 0xC0, p & s},
		{"MERGEPAINT", rp3MERGEPAINT, 0xBB, (^s) | d},
		{"PATCOPY", rp3PATCOPY, 0xF0, p},
		{"PATPAINT", rp3PATPAINT, 0xFB, p | (^s) | d},
		{"PATINVERT", rp3PATINVERT, 0x5A, p ^ d},
		{"DSTINVERT", rp3DSTINVERT, 0x55, ^d},
		{"BLACKNESS", rp3BLACKNESS, 0x00, 0},
		{"WHITENESS", rp3WHITENESS, 0xFF, 0xFF},
		{"DSTCOPY", rp3DSTCOPY, 0xAA, d},
	}
	for _, tc := range cases {
		if got := rop3Op(tc.rop); got != tc.op {
			t.Errorf("%s rop3Op(%#08x) = %#02x, want %#02x", tc.name, tc.rop, got, tc.op)
		}
		if got := rop3Byte(tc.op, p, s, d); got != tc.want {
			t.Errorf("%s rop3Byte = %#02x, want %#02x", tc.name, got, tc.want)
		}
		if got := rop3Byte(rop3Op(tc.rop), p, s, d); got != tc.want {
			t.Errorf("%s full-code rop3Byte = %#02x, want %#02x", tc.name, got, tc.want)
		}
	}

	// rop3RGB 只组合 RGB 三通道，结果恒不透明，与目标 alpha 无关。
	pc := color.RGBA{R: 0x3C, G: 0xF0, B: 0x0F, A: 0x11}
	sc := color.RGBA{R: 0xA5, G: 0x5A, B: 0xCC, A: 0x22}
	dc := color.RGBA{R: 0x69, G: 0x96, B: 0x33, A: 0x00}
	for _, tc := range cases {
		got := rop3RGB(tc.op, pc, sc, dc)
		want := color.RGBA{
			R: rop3Byte(tc.op, pc.R, sc.R, dc.R),
			G: rop3Byte(tc.op, pc.G, sc.G, dc.G),
			B: rop3Byte(tc.op, pc.B, sc.B, dc.B),
			A: 255,
		}
		if got != want || got.A != 255 {
			t.Errorf("%s rop3RGB = %v, want %v", tc.name, got, want)
		}
	}
	// 具体数值抽查：SRCINVERT 逐通道异或且不透明。
	if got := rop3RGB(0x66, pc, sc, dc); got != (color.RGBA{R: sc.R ^ dc.R, G: sc.G ^ dc.G, B: sc.B ^ dc.B, A: 255}) {
		t.Errorf("SRCINVERT rop3RGB = %v", got)
	}
}

func TestRop3NeedsPS(t *testing.T) {
	noP := map[uint8]bool{}
	for hi := 0; hi < 16; hi++ {
		noP[uint8(hi<<4|hi)] = true
	}
	noS := map[uint8]bool{}
	for _, v := range []uint8{0x00, 0x05, 0x0A, 0x0F, 0x50, 0x55, 0x5A, 0x5F, 0xA0, 0xA5, 0xAA, 0xAF, 0xF0, 0xF5, 0xFA, 0xFF} {
		noS[v] = true
	}
	countP, countS := 0, 0
	for oi := 0; oi < 256; oi++ {
		op := uint8(oi)
		if rp3DependsOnP(op) != rop3NeedsP(op) {
			t.Errorf("rop3NeedsP(%#02x) = %v, enumeration says %v", op, rop3NeedsP(op), rp3DependsOnP(op))
		}
		if rp3DependsOnS(op) != rop3NeedsS(op) {
			t.Errorf("rop3NeedsS(%#02x) = %v, enumeration says %v", op, rop3NeedsS(op), rp3DependsOnS(op))
		}
		if rop3NeedsP(op) == noP[op] {
			t.Errorf("rop3NeedsP(%#02x) = %v, want %v", op, rop3NeedsP(op), !noP[op])
		}
		if rop3NeedsS(op) == noS[op] {
			t.Errorf("rop3NeedsS(%#02x) = %v, want %v", op, rop3NeedsS(op), !noS[op])
		}
		if rop3NeedsP(op) {
			countP++
		}
		if rop3NeedsS(op) {
			countS++
		}
	}
	if countP != 240 || countS != 240 {
		t.Fatalf("ops needing P=%d S=%d, want 240/240", countP, countS)
	}
	// 命名 ROP 的依赖关系。
	for _, tc := range []struct {
		name  string
		op    uint8
		needP bool
		needS bool
	}{
		{"BLACKNESS", 0x00, false, false},
		{"WHITENESS", 0xFF, false, false},
		{"DSTINVERT", 0x55, false, false},
		{"DSTCOPY", 0xAA, false, false},
		{"PATCOPY", 0xF0, true, false},
		{"PATINVERT", 0x5A, true, false},
		{"SRCCOPY", 0xCC, false, true},
		{"NOTSRCCOPY", 0x33, false, true},
		{"SRCINVERT", 0x66, false, true},
		{"SRCAND", 0x88, false, true},
		{"SRCPAINT", 0xEE, false, true},
		{"SRCERASE", 0x44, false, true},
		{"NOTSRCERASE", 0x11, false, true},
		{"MERGEPAINT", 0xBB, false, true},
		{"MERGECOPY", 0xC0, true, true},
		{"PATPAINT", 0xFB, true, true},
	} {
		if rop3NeedsP(tc.op) != tc.needP || rop3NeedsS(tc.op) != tc.needS {
			t.Errorf("%s needsP=%v needsS=%v, want %v/%v", tc.name, rop3NeedsP(tc.op), rop3NeedsS(tc.op), tc.needP, tc.needS)
		}
	}
}

func TestRop3OpExtraction(t *testing.T) {
	for _, tc := range []struct {
		rop uint32
		op  uint8
	}{
		{0x00000000, 0x00},
		{0x00000042, 0x00},
		{0x00CC0020, 0xCC},
		{0x00CCBEEF, 0xCC},
		{0x01CC0020, 0xCC},
		{0xFFFFFFFF, 0xFF},
		{0x00FF0062, 0xFF},
		{0x005A0049, 0x5A},
		{0x005A0000, 0x5A},
		{0x12345678, 0x34},
		{0x00AA0029, 0xAA},
		{0x00010000, 0x01},
	} {
		if got := rop3Op(tc.rop); got != tc.op {
			t.Errorf("rop3Op(%#08x) = %#02x, want %#02x", tc.rop, got, tc.op)
		}
	}
}

// ---------- 画刷采样模型 ----------

type rp3BrushKind int

const (
	rp3BrushSolid rp3BrushKind = iota
	rp3BrushNull
	rp3BrushHatch
	rp3BrushPattern
	rp3BrushMono
)

type rp3Brush struct {
	kind       rp3BrushKind
	fg, bk, tx color.RGBA
	hatch      uint32
	tile       [][][4]byte
	mono       [][]byte
	monoW      int
	monoH      int
	orgX, orgY int
}

func rp3Mod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func rp3HatchBit(hatch uint32, dx, dy int) bool {
	switch hatch {
	case HS_HORIZONTAL:
		return dy == 6
	case HS_VERTICAL:
		return dx == 1
	case HS_FDIAGONAL:
		return dx == dy
	case HS_BDIAGONAL:
		return dx+dy == 7
	case HS_CROSS:
		return dx == 1 || dy == 6
	case HS_DIAGCROSS:
		return dx == dy || dx+dy == 7
	}
	return false
}

// sample 返回设备像素 (x, y) 处的不透明画刷采样；ok=false 表示该像素不落笔。
func (b *rp3Brush) sample(x, y int) (color.RGBA, bool) {
	if b == nil || b.kind == rp3BrushNull {
		return color.RGBA{}, false
	}
	switch b.kind {
	case rp3BrushSolid:
		return b.fg, true
	case rp3BrushHatch:
		if b.hatch <= HS_DIAGCROSS {
			dx, dy := rp3Mod(x-b.orgX, 8), rp3Mod(y-b.orgY, 8)
			if rp3HatchBit(b.hatch, dx, dy) {
				return b.fg, true
			}
			return b.bk, true
		}
		return b.fg, true
	case rp3BrushPattern:
		h, w := len(b.tile), len(b.tile[0])
		c := b.tile[rp3Mod(y-b.orgY, h)][rp3Mod(x-b.orgX, w)]
		return color.RGBA{R: c[0], G: c[1], B: c[2], A: c[3]}, true
	case rp3BrushMono:
		dx, dy := rp3Mod(x-b.orgX, b.monoW), rp3Mod(y-b.orgY, b.monoH)
		if b.mono[dy][dx/8]&(0x80>>uint(dx%8)) != 0 {
			return b.bk, true
		}
		return b.tx, true
	}
	return color.RGBA{}, false
}

// rp3Resolve 解析 ColorRef：Reserved==0x01 取调色板索引，越界为不透明黑。
func rp3Resolve(c ColorRef, pal []color.RGBA) color.RGBA {
	if c.Reserved == 0x01 {
		idx := int(c.Red)
		if idx >= 0 && idx < len(pal) {
			e := pal[idx]
			e.A = 255
			return e
		}
		return color.RGBA{A: 255}
	}
	return color.RGBA{R: c.Red, G: c.Green, B: c.Blue, A: 255}
}

// rp3DefaultPalette 是 MS-EMF DEFAULT_PALETTE 的 20 个静态色加黑色填充。
func rp3DefaultPalette() []color.RGBA {
	static := []color.RGBA{
		{0, 0, 0, 255}, {128, 0, 0, 255}, {0, 128, 0, 255}, {128, 128, 0, 255},
		{0, 0, 128, 255}, {128, 0, 128, 255}, {0, 128, 128, 255}, {192, 192, 192, 255},
		{192, 220, 192, 255}, {166, 202, 240, 255}, {255, 251, 240, 255}, {160, 160, 164, 255},
		{128, 128, 128, 255}, {255, 0, 0, 255}, {0, 255, 0, 255}, {255, 255, 0, 255},
		{0, 0, 255, 255}, {255, 0, 255, 255}, {0, 255, 255, 255}, {255, 255, 255, 255},
	}
	out := make([]color.RGBA, 256)
	for i := range out {
		out[i] = color.RGBA{A: 255}
	}
	copy(out, static)
	return out
}

// ---------- PatBlt 模型 ----------

// rp3ClipMask 把逻辑裁剪矩形映射为设备包围盒，再按像素中心判定命中。
func rp3ClipMask(mp crdMap, clip RectL, bounds image.Rectangle) func(x, y int) bool {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, cx := range []float64{float64(clip.Left), float64(clip.Right)} {
		for _, cy := range []float64{float64(clip.Top), float64(clip.Bottom)} {
			dx, dy := mp.point(cx, cy)
			minX, maxX = math.Min(minX, dx), math.Max(maxX, dx)
			minY, maxY = math.Min(minY, dy), math.Max(maxY, dy)
		}
	}
	r := crdBoundsOfPixels(minX, minY, maxX, maxY, bounds)
	return func(x, y int) bool {
		px, py := float64(x)+0.5, float64(y)+0.5
		return px >= float64(r.Min.X) && px < float64(r.Max.X) && py >= float64(r.Min.Y) && py < float64(r.Max.Y)
	}
}

// rp3PatBltOracle 在 dst 上独立执行一次 PatBlt：P 为画刷不透明采样，S 为纯白，
// D 为目标像素；逻辑矩形经映射后取 floor(min)..ceil(max) 的设备覆盖。
func rp3PatBltOracle(dst *image.RGBA, mp crdMap, r RectL, rop uint32, br *rp3Brush, allow func(x, y int) bool) {
	op := uint8(rop >> 16)
	needP := rp3DependsOnP(op)
	x1, y1 := mp.point(float64(r.Left), float64(r.Top))
	x2, y2 := mp.point(float64(r.Right), float64(r.Bottom))
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	b := dst.Bounds()
	ix1, iy1, ix2, iy2 := int(math.Floor(x1)), int(math.Floor(y1)), int(math.Ceil(x2)), int(math.Ceil(y2))
	if ix1 < b.Min.X {
		ix1 = b.Min.X
	}
	if iy1 < b.Min.Y {
		iy1 = b.Min.Y
	}
	if ix2 > b.Max.X {
		ix2 = b.Max.X
	}
	if iy2 > b.Max.Y {
		iy2 = b.Max.Y
	}
	if ix2 < ix1 {
		ix2 = ix1
	}
	if iy2 < iy1 {
		iy2 = iy1
	}
	if needP && (br == nil || br.kind == rp3BrushNull) {
		return
	}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for y := iy1; y < iy2; y++ {
		for x := ix1; x < ix2; x++ {
			if allow != nil && !allow(x, y) {
				continue
			}
			var p color.RGBA
			if needP {
				var ok bool
				p, ok = br.sample(x, y)
				if !ok {
					continue
				}
			}
			dst.SetRGBA(x, y, rp3Combine(op, p, white, dst.RGBAAt(x, y)))
		}
	}
}

// rp3SeedImage 生成带通道差异与变化 alpha 的目标底图。
func rp3SeedImage(b image.Rectangle) *image.RGBA {
	img := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(17 + x*19 + y*3),
				G: uint8(203 - x*7 + y*29),
				B: uint8(97 + x*11 - y*13),
				A: uint8(255 - (x+y)%5*40),
			})
		}
	}
	return img
}

func TestRop3PatBltSolidExhaustive(t *testing.T) {
	const w, h = 13, 9
	dev, e, img := crdHarness(t, w, h, 1)
	seed := rp3SeedImage(img.Bounds())
	mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
	rect := RectL{Left: 0, Top: 0, Right: w, Bottom: h}
	fg := color.RGBA{R: 0x3C, G: 0xA5, B: 0x69, A: 255}
	e.dc.brush = rasterSolidBrush(ffRef(fg))
	br := &rp3Brush{kind: rp3BrushSolid, fg: fg}

	for oi := 0; oi < 256; oi++ {
		op := uint8(oi)
		rop := uint32(op)<<16 | 0x0000BEEF
		copy(img.Pix, seed.Pix)
		want := image.NewRGBA(img.Bounds())
		copy(want.Pix, seed.Pix)
		dev.patBltROP3(rect, rop)
		rp3PatBltOracle(want, mp, rect, rop, br, nil)
		crdCheck(t, fmt.Sprintf("solid op=%#02x", op), img, want)
	}

	// 无画刷：依赖 P 的 ROP 整块跳过，其余照常以 P=0 求值。
	for _, brush := range []*brushObj{nil, stockBrush(5), {brush: LogBrush{Style: BS_NULL}}} {
		e.dc.brush = brush
		for oi := 0; oi < 256; oi++ {
			op := uint8(oi)
			rop := uint32(op)<<16 | 0x00001234
			copy(img.Pix, seed.Pix)
			want := image.NewRGBA(img.Bounds())
			copy(want.Pix, seed.Pix)
			dev.patBltROP3(rect, rop)
			rp3PatBltOracle(want, mp, rect, rop, nil, nil)
			crdCheck(t, fmt.Sprintf("null brush op=%#02x", op), img, want)
		}
	}

	// 经典完整 32 位码与低 16 位变体等价。
	e.dc.brush = rasterSolidBrush(ffRef(fg))
	for _, tc := range []struct {
		name string
		rop  uint32
	}{
		{"SRCCOPY", rp3SRCCOPY},
		{"SRCCOPY low bits", rp3SRCCOPY | 0x0000BEEF},
		{"PATCOPY", rp3PATCOPY},
		{"PATCOPY low byte", 0x00F00121},
		{"PATINVERT", rp3PATINVERT},
		{"PATINVERT low bits", 0x005AFFFF},
		{"BLACKNESS", rp3BLACKNESS},
		{"BLACKNESS high byte", 0x01000042},
		{"WHITENESS", rp3WHITENESS},
		{"DSTINVERT", rp3DSTINVERT},
		{"DSTCOPY", rp3DSTCOPY},
		{"MERGECOPY", rp3MERGECOPY},
		{"MERGEPAINT", rp3MERGEPAINT},
		{"PATPAINT", rp3PATPAINT},
		{"SRCAND", rp3SRCAND},
		{"SRCERASE", rp3SRCERASE},
		{"SRCINVERT", rp3SRCINVERT},
		{"SRCPAINT", rp3SRCPAINT},
		{"NOTSRCCOPY", rp3NOTSRCCOPY},
		{"NOTSRCERASE", rp3NOTSRCERASE},
		{"zero rop", 0},
		{"unknown", 0x12345678},
	} {
		copy(img.Pix, seed.Pix)
		want := image.NewRGBA(img.Bounds())
		copy(want.Pix, seed.Pix)
		dev.patBltROP3(rect, tc.rop)
		rp3PatBltOracle(want, mp, rect, tc.rop, br, nil)
		crdCheck(t, tc.name, img, want)
	}
}

func TestRop3RasterNilGuards(t *testing.T) {
	var zero RasterDevice
	zero.patBltROP3(RectL{Left: 0, Top: 0, Right: 4, Bottom: 4}, rp3PATCOPY)
	zero.stretchROP(PointL{}, SizeL{CX: 4, CY: 4}, PointL{}, SizeL{}, rp3SRCAND, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	zero.drawDIBScanlines([]dibScanRow{{Pix: []color.RGBA{{A: 255}}}})

	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	crdPaint(img, color.RGBA{R: 9, G: 8, B: 7, A: 255})
	before := crdSnapshot(img)
	onlyImg := &RasterDevice{img: img}
	onlyImg.patBltROP3(RectL{Left: 0, Top: 0, Right: 4, Bottom: 4}, rp3BLACKNESS)
	onlyImg.stretchROP(PointL{}, SizeL{CX: 4, CY: 4}, PointL{}, SizeL{}, rp3BLACKNESS, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	onlyImg.drawDIBScanlines([]dibScanRow{{Pix: []color.RGBA{{A: 255}}}})
	crdCheck(t, "nil emf leaves image untouched", img, before)

	dev, e, img2 := crdHarness(t, 4, 4, 1)
	before = crdSnapshot(img2)
	dev.stretchROP(PointL{}, SizeL{CX: 4, CY: 4}, PointL{}, SizeL{}, rp3BLACKNESS, nil)
	dev.drawDIBScanlines(nil)
	dev.drawDIBScanlines([]dibScanRow{})
	crdCheck(t, "nil source and empty scanlines leave image untouched", img2, before)

	// 空画刷指针与空画刷对象对依赖 P 的 ROP 等价。
	e.dc.brush = nil
	dev.patBltROP3(RectL{Left: 0, Top: 0, Right: 4, Bottom: 4}, rp3PATCOPY)
	crdCheck(t, "nil brush skips PATCOPY", img2, before)
	dev.patBltROP3(RectL{Left: 0, Top: 0, Right: 4, Bottom: 4}, rp3WHITENESS)
	want := crdSnapshot(before)
	crdPaint(want, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	crdCheck(t, "nil brush still applies WHITENESS", img2, want)
}

// ---------- PatBlt：画刷、映射与裁剪 ----------

func rp3SeedCopy(seed *image.RGBA) (*image.RGBA, *image.RGBA) {
	got := image.NewRGBA(seed.Bounds())
	copy(got.Pix, seed.Pix)
	want := image.NewRGBA(seed.Bounds())
	copy(want.Pix, seed.Pix)
	return got, want
}

func TestRop3PatBltHatchBrushes(t *testing.T) {
	const w, h = 26, 21
	dev, e, img := crdHarness(t, w, h, 1)
	seed := rp3SeedImage(img.Bounds())
	mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
	rect := RectL{Left: -2, Top: -1, Right: w + 2, Bottom: h + 1}
	fg := color.RGBA{R: 16, G: 32, B: 128, A: 255}
	bk := color.RGBA{R: 255, G: 240, B: 192, A: 255}
	e.dc.bkColor = ffRef(bk)
	e.dc.rop2 = R2_XORPEN

	ops := []uint32{rp3PATCOPY, rp3PATINVERT, rp3MERGECOPY, rp3PATPAINT, rp3BLACKNESS, rp3WHITENESS, rp3DSTINVERT, rp3SRCCOPY, rp3SRCINVERT, 0x12345678}
	for hatch := uint32(0); hatch <= HS_DITHEREDBKCLR; hatch++ {
		e.dc.brush = &brushObj{brush: LogBrush{Style: BS_HATCHED, Color: ffRef(fg), Hatch: hatch}}
		br := &rp3Brush{kind: rp3BrushHatch, hatch: hatch, fg: fg, bk: bk}
		for _, org := range [][2]int{{0, 0}, {3, -2}, {-5, 9}} {
			e.dc.brushOrg = PointL{X: int32(org[0]), Y: int32(org[1])}
			br.orgX, br.orgY = org[0], org[1]
			for _, mode := range []uint32{0, BK_TRANSPARENT} {
				e.dc.bkMode = mode
				for _, rop := range ops {
					copy(img.Pix, seed.Pix)
					want := image.NewRGBA(img.Bounds())
					copy(want.Pix, seed.Pix)
					dev.patBltROP3(rect, rop)
					rp3PatBltOracle(want, mp, rect, rop, br, nil)
					crdCheck(t, fmt.Sprintf("hatch=%d org=%v bkMode=%d rop=%#08x", hatch, org, mode, rop), img, want)
				}
			}
		}
	}

	// 透明的 BK_TRANSPARENT 对 PatBlt 仍不透明；目标 alpha 被归一为 255。
	e.dc.brush = &brushObj{brush: LogBrush{Style: BS_HATCHED, Color: ffRef(fg), Hatch: HS_CROSS}}
	e.dc.brushOrg = PointL{}
	e.dc.bkMode = BK_TRANSPARENT
	copy(img.Pix, seed.Pix)
	dev.patBltROP3(rect, rp3PATCOPY)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			want := bk
			if rp3HatchBit(HS_CROSS, rp3Mod(x, 8), rp3Mod(y, 8)) {
				want = fg
			}
			if got := img.RGBAAt(x, y); got != want || got.A != 255 {
				t.Fatalf("transparent hatch at (%d,%d) = %v, want opaque %v", x, y, got, want)
			}
		}
	}
}

func TestRop3PatBltColorRefsAndPalette(t *testing.T) {
	const w, h = 12, 10
	dev, e, img := crdHarness(t, w, h, 1)
	seed := rp3SeedImage(img.Bounds())
	mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
	rect := RectL{Left: 0, Top: 0, Right: w, Bottom: h}

	// 直色：Reserved=0x00/0x02/0x10 都按 RGB 解释。
	for _, reserved := range []uint8{0x00, 0x02, 0x10} {
		c := ColorRef{Red: 0x12, Green: 0x9A, Blue: 0xE1, Reserved: reserved}
		e.dc.brush = rasterSolidBrush(c)
		br := &rp3Brush{kind: rp3BrushSolid, fg: color.RGBA{0x12, 0x9A, 0xE1, 255}}
		for _, rop := range []uint32{rp3PATCOPY, rp3PATINVERT, rp3MERGECOPY} {
			copy(img.Pix, seed.Pix)
			want := image.NewRGBA(img.Bounds())
			copy(want.Pix, seed.Pix)
			dev.patBltROP3(rect, rop)
			rp3PatBltOracle(want, mp, rect, rop, br, nil)
			crdCheck(t, fmt.Sprintf("reserved=%#02x rop=%#08x", reserved, rop), img, want)
		}
	}

	// 调色板索引：未选调色板时使用 DEFAULT_PALETTE；越界索引为不透明黑。
	e.dc.palette = nil
	pal := rp3DefaultPalette()
	for _, idx := range []uint8{0, 1, 7, 9, 13, 19, 20, 128, 255} {
		e.dc.brush = rasterSolidBrush(ColorRef{Red: idx, Reserved: 0x01})
		br := &rp3Brush{kind: rp3BrushSolid, fg: rp3Resolve(ColorRef{Red: idx, Reserved: 0x01}, pal)}
		copy(img.Pix, seed.Pix)
		want := image.NewRGBA(img.Bounds())
		copy(want.Pix, seed.Pix)
		dev.patBltROP3(rect, rp3PATCOPY)
		rp3PatBltOracle(want, mp, rect, rp3PATCOPY, br, nil)
		crdCheck(t, fmt.Sprintf("default palette idx=%d", idx), img, want)
	}
	// 具体色：索引 1 深红、9 天蓝、越界黑、全 255 白。
	for _, tc := range []struct {
		idx  uint8
		want color.RGBA
	}{
		{1, color.RGBA{128, 0, 0, 255}},
		{9, color.RGBA{166, 202, 240, 255}},
		{19, color.RGBA{255, 255, 255, 255}},
		{200, color.RGBA{0, 0, 0, 255}},
	} {
		e.dc.brush = rasterSolidBrush(ColorRef{Red: tc.idx, Reserved: 0x01})
		copy(img.Pix, seed.Pix)
		dev.patBltROP3(rect, rp3PATCOPY)
		if got := img.RGBAAt(5, 4); got != tc.want {
			t.Errorf("palette idx=%d = %v, want %v", tc.idx, got, tc.want)
		}
	}

	// 自定义调色板（含 alpha 的条目仍按不透明处理）。
	custom := []color.RGBA{{R: 10, G: 20, B: 30, A: 255}, {R: 200, G: 100, B: 50, A: 255}, {R: 1, G: 2, B: 3, A: 255}}
	e.dc.palette = &paletteObj{entries: custom}
	for _, idx := range []uint8{0, 1, 2, 3, 77} {
		e.dc.brush = rasterSolidBrush(ColorRef{Red: idx, Reserved: 0x01})
		br := &rp3Brush{kind: rp3BrushSolid, fg: rp3Resolve(ColorRef{Red: idx, Reserved: 0x01}, custom)}
		copy(img.Pix, seed.Pix)
		want := image.NewRGBA(img.Bounds())
		copy(want.Pix, seed.Pix)
		dev.patBltROP3(rect, rp3PATINVERT)
		rp3PatBltOracle(want, mp, rect, rp3PATINVERT, br, nil)
		crdCheck(t, fmt.Sprintf("custom palette idx=%d", idx), img, want)
	}

	// 图案画刷的 Color 为零值：不论选了什么颜色，图案像素直接作为 P。
	e.dc.palette = nil
	customTile := &image.RGBA{Pix: []uint8{
		17, 227, 117, 255, 39, 43, 173, 128, 227, 13, 61, 64,
		111, 37, 209, 255, 63, 173, 19, 0, 29, 117, 211, 200,
	}, Stride: 12, Rect: image.Rect(0, 0, 3, 2)}
	e.dc.brush = &brushObj{brush: LogBrush{Style: BS_DIBPATTERNPT, Color: ColorRef{Red: 250, Green: 4, Blue: 9}}, pattern: customTile}
	e.dc.brushOrg = PointL{X: -1, Y: 2}
	br := &rp3Brush{kind: rp3BrushPattern, orgX: -1, orgY: 2}
	br.tile = [][][4]byte{
		{{17, 227, 117, 255}, {39, 43, 173, 128}, {227, 13, 61, 64}},
		{{111, 37, 209, 255}, {63, 173, 19, 0}, {29, 117, 211, 200}},
	}
	for _, rop := range []uint32{rp3PATCOPY, rp3PATINVERT, rp3MERGECOPY, rp3PATPAINT, rp3BLACKNESS, rp3SRCCOPY} {
		copy(img.Pix, seed.Pix)
		want := image.NewRGBA(img.Bounds())
		copy(want.Pix, seed.Pix)
		dev.patBltROP3(rect, rop)
		rp3PatBltOracle(want, mp, rect, rop, br, nil)
		crdCheck(t, fmt.Sprintf("pattern rop=%#08x", rop), img, want)
	}
}

func rp3MonoRows() [][]byte {
	return [][]byte{{0x81}, {0x42}, {0x24}, {0x18}, {0x18}, {0x24}, {0x42}, {0x81}}
}

func TestRop3PatBltMonoBrush(t *testing.T) {
	const w, h = 17, 13
	dev, e, img := crdHarness(t, w, h, 1)
	seed := rp3SeedImage(img.Bounds())
	mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
	rect := RectL{Left: 0, Top: 0, Right: w, Bottom: h}
	bk := color.RGBA{R: 255, G: 240, B: 192, A: 255}
	tx := color.RGBA{R: 17, G: 34, B: 51, A: 255}
	e.dc.bkColor = ffRef(bk)
	e.dc.textColor = ffRef(tx)

	for _, topDown := range []bool{true, false} {
		for _, usage := range []uint32{0, 1} {
			bm := &EMF{dev: dev, dc: *newDeviceContext(), plus: newPlusState(), header: EmrHeader{Bounds: RectL{Right: w, Bottom: h}}}
			// patBltROP3 读取 dev.emf.dc，把设备指向本次独立播放的 EMF。
			dev.emf = bm
			// hxMonoBrush 的 rows 为显示序（顶行在前）：top-down DIB 原序存放，
			// bottom-up DIB 由 helper 倒序存放，播放器读回时都应还原为同一显示序。
			rec := hxMonoBrush(31, 8, 8, rp3MonoRows(), topDown, usage)
			if err := bm.playRecord(EMR_CREATEMONOBRUSH, rec); err != nil {
				t.Fatalf("play mono brush topDown=%v usage=%d: %v", topDown, usage, err)
			}
			if err := bm.playRecord(EMR_SELECTOBJECT, crdSelect(31)); err != nil {
				t.Fatalf("select mono brush: %v", err)
			}
			// 单色画刷在绘制时取 DC 的背景色与文字色。
			bm.dc.bkColor = ffRef(bk)
			bm.dc.textColor = ffRef(tx)
			br := &rp3Brush{kind: rp3BrushMono, bk: bk, tx: tx, mono: rp3MonoRows(), monoW: 8, monoH: 8}
			for _, org := range [][2]int{{0, 0}, {5, -3}, {-7, 11}} {
				bm.dc.brushOrg = PointL{X: int32(org[0]), Y: int32(org[1])}
				br.orgX, br.orgY = org[0], org[1]
				for _, mode := range []uint32{BK_TRANSPARENT, BK_OPAQUE} {
					bm.dc.bkMode = mode
					for _, rop := range []uint32{rp3PATCOPY, rp3PATINVERT, rp3MERGECOPY, rp3PATPAINT, rp3DSTINVERT, rp3SRCINVERT} {
						copy(img.Pix, seed.Pix)
						want := image.NewRGBA(img.Bounds())
						copy(want.Pix, seed.Pix)
						dev.patBltROP3(rect, rop)
						rp3PatBltOracle(want, mp, rect, rop, br, nil)
						crdCheck(t, fmt.Sprintf("mono topDown=%v usage=%d org=%v bkMode=%d rop=%#08x", topDown, usage, org, mode, rop), img, want)
					}
				}
			}
			// 图案本身置位/清零与 alpha 归一的抽查。
			bm.dc.brushOrg = PointL{}
			copy(img.Pix, seed.Pix)
			dev.patBltROP3(rect, rp3PATCOPY)
			if got := img.RGBAAt(0, 0); got != bk {
				t.Errorf("mono topDown=%v usage=%d bit(0,0) should be bk, got %v", topDown, usage, got)
			}
			if got := img.RGBAAt(1, 0); got != tx {
				t.Errorf("mono topDown=%v usage=%d bit(1,0) should be text color, got %v", topDown, usage, got)
			}
		}
	}
}

func TestRop3PatBltMappingClipScale(t *testing.T) {
	type step struct {
		name   string
		scale  float64
		world  *XForm
		winOrg [2]int32
		viewEx [2]int32
		viewOr [2]int32
		rect   RectL
	}
	world := XForm{M11: 1, M22: 1, Dx: 0.4, Dy: 0.3}
	rot := XForm{M11: 0.6, M12: 0.2, M21: -0.1, M22: 0.7, Dx: 1.5, Dy: 0.25}
	steps := []step{
		{"fractional translation", 1, &world, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: 1, Right: 5, Top: 2, Bottom: 4}},
		{"fractional rect within one pixel", 1, nil, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: 2, Right: 3, Top: 2, Bottom: 3}},
		{"negative origin rect", 1, nil, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: -5, Right: 3, Top: -4, Bottom: 2}},
		{"out of bounds positive", 1, nil, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: 10, Right: 100, Top: 8, Bottom: 100}},
		{"entirely outside", 1, nil, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: 50, Right: 60, Top: 50, Bottom: 60}},
		{"zero width", 1, nil, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: 2, Right: 2, Top: 2, Bottom: 5}},
		{"zero height", 1, nil, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: 2, Right: 5, Top: 3, Bottom: 3}},
		{"reversed corners", 1, nil, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: 6, Right: 1, Top: 7, Bottom: 2}},
		{"scale 2", 2, nil, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: 1, Right: 5, Top: 1, Bottom: 4}},
		{"scale 1.5", 1.5, nil, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: 0, Right: 4, Top: 1, Bottom: 4}},
		{"scale 2 negative origin", 2, nil, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: -2, Right: 4, Top: -1, Bottom: 3}},
		{"world rotation", 1, &rot, [2]int32{}, [2]int32{}, [2]int32{}, RectL{Left: 0, Right: 9, Top: 0, Bottom: 8}},
		{"window viewport mapping", 1, &world, [2]int32{1, 1}, [2]int32{8, 6}, [2]int32{3, 2}, RectL{Left: 0, Right: 9, Top: 0, Bottom: 8}},
	}
	for _, st := range steps {
		t.Run(st.name, func(t *testing.T) {
			dev, e, img := crdHarness(t, 12, 10, st.scale)
			seed := rp3SeedImage(img.Bounds())
			if st.world != nil {
				e.dc.world = *st.world
				e.dc.hasWorld = true
			}
			if st.winOrg != ([2]int32{}) || st.viewEx != ([2]int32{}) || st.viewOr != ([2]int32{}) {
				e.dc.windowOrg = PointL{X: st.winOrg[0], Y: st.winOrg[1]}
				e.dc.viewExt = SizeL{CX: st.viewEx[0], CY: st.viewEx[1]}
				e.dc.viewOrg = PointL{X: st.viewOr[0], Y: st.viewOr[1]}
			}
			// crdMapFor 参数序：windowOrg、windowExt（默认 {1,1}）、viewOrg、viewExt。
			mp := crdMapFor(st.scale, st.world, st.winOrg[0], st.winOrg[1], 1, 1, st.viewOr[0], st.viewOr[1], st.viewEx[0], st.viewEx[1])
			fg := color.RGBA{R: 60, G: 165, B: 105, A: 255}
			e.dc.brush = rasterSolidBrush(ffRef(fg))
			br := &rp3Brush{kind: rp3BrushSolid, fg: fg}
			for _, rop := range []uint32{rp3PATCOPY, rp3PATINVERT, rp3BLACKNESS, rp3WHITENESS, rp3DSTINVERT, rp3MERGECOPY, rp3PATPAINT} {
				copy(img.Pix, seed.Pix)
				want := image.NewRGBA(img.Bounds())
				copy(want.Pix, seed.Pix)
				dev.patBltROP3(st.rect, rop)
				rp3PatBltOracle(want, mp, st.rect, rop, br, nil)
				crdCheck(t, fmt.Sprintf("rop=%#08x rect=%+v", rop, st.rect), img, want)
			}
		})
	}
}

func TestRop3PatBltClipRegions(t *testing.T) {
	const w, h = 20, 16
	clip := &regionObj{rects: []RectL{{Left: 4, Top: 3, Right: 15, Bottom: 14}, {Left: 1, Top: 11, Right: 6, Bottom: 15}}}
	for _, scale := range []float64{1, 2} {
		dev, e, img := crdHarness(t, w, h, scale)
		seed := rp3SeedImage(img.Bounds())
		e.dc.brush = rasterSolidBrush(ffRef(color.RGBA{R: 67, G: 181, B: 211, A: 255}))
		e.dc.brushOrg = PointL{X: -2, Y: 3}
		e.dc.bkColor = ffRef(color.RGBA{R: 255, G: 240, B: 192, A: 255})
		e.dc.brush = &brushObj{brush: LogBrush{Style: BS_HATCHED, Color: ffRef(color.RGBA{R: 67, G: 181, B: 211, A: 255}), Hatch: HS_DIAGCROSS}}
		e.dc.clip = clip
		mp := crdMapFor(scale, nil, 0, 0, 1, 1, 0, 0, 1, 1)
		bounds := img.Bounds()
		m1 := rp3ClipMask(mp, clip.rects[0], bounds)
		m2 := rp3ClipMask(mp, clip.rects[1], bounds)
		allow := func(x, y int) bool { return m1(x, y) || m2(x, y) }
		br := &rp3Brush{kind: rp3BrushHatch, hatch: HS_DIAGCROSS, orgX: -2, orgY: 3,
			fg: color.RGBA{67, 181, 211, 255}, bk: color.RGBA{255, 240, 192, 255}}
		rect := RectL{Left: -3, Top: -3, Right: w + 3, Bottom: h + 3}
		for _, rop := range []uint32{rp3PATCOPY, rp3PATINVERT, rp3BLACKNESS, rp3WHITENESS, rp3DSTINVERT, rp3MERGECOPY, rp3PATPAINT, rp3SRCCOPY} {
			copy(img.Pix, seed.Pix)
			want := image.NewRGBA(bounds)
			copy(want.Pix, seed.Pix)
			dev.patBltROP3(rect, rop)
			rp3PatBltOracle(want, mp, rect, rop, br, allow)
			crdCheck(t, fmt.Sprintf("scale=%v rop=%#08x", scale, rop), img, want)
		}
		// 裁剪外像素保持原样（含 alpha）。
		copy(img.Pix, seed.Pix)
		dev.patBltROP3(rect, rp3PATCOPY)
		for y := 0; y < int(h*scale); y++ {
			for x := 0; x < int(w*scale); x++ {
				if !allow(x, y) && img.RGBAAt(x, y) != seed.RGBAAt(x, y) {
					t.Fatalf("scale=%v clipped pixel (%d,%d) changed", scale, x, y)
				}
			}
		}
	}

	// metaClip 与 clip 同时生效时取交集。
	dev, e, img := crdHarness(t, w, h, 1)
	seed := rp3SeedImage(img.Bounds())
	mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
	meta := RectL{Left: 2, Top: 2, Right: 10, Bottom: 10}
	e.dc.clip = &regionObj{rects: []RectL{{Left: 6, Top: 0, Right: 18, Bottom: 12}}}
	e.dc.metaSet = true
	e.dc.metaClip = &regionObj{rects: []RectL{meta}}
	m1 := rp3ClipMask(mp, meta, img.Bounds())
	m2 := rp3ClipMask(mp, e.dc.clip.rects[0], img.Bounds())
	allow := func(x, y int) bool { return m1(x, y) && m2(x, y) }
	e.dc.brush = rasterSolidBrush(ffRef(color.RGBA{R: 200, G: 10, B: 90, A: 255}))
	br := &rp3Brush{kind: rp3BrushSolid, fg: color.RGBA{200, 10, 90, 255}}
	rect := RectL{Left: 0, Top: 0, Right: w, Bottom: h}
	for _, rop := range []uint32{rp3PATCOPY, rp3PATINVERT} {
		copy(img.Pix, seed.Pix)
		want := image.NewRGBA(img.Bounds())
		copy(want.Pix, seed.Pix)
		dev.patBltROP3(rect, rop)
		rp3PatBltOracle(want, mp, rect, rop, br, allow)
		crdCheck(t, fmt.Sprintf("metaClip∩clip rop=%#08x", rop), img, want)
	}
}

func TestRop3PatBltWireRecords(t *testing.T) {
	const w, h = 22, 17
	fg := color.RGBA{R: 67, G: 181, B: 211, A: 255}
	bk := color.RGBA{R: 255, G: 240, B: 192, A: 255}
	mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)

	// 种子图由 SETPIXELV 网格产生，并作为期望底图复用。
	var seedRecs [][]byte
	seed := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{R: uint8(17 + x*19 + y*3), G: uint8(203 - x*7 + y*29), B: uint8(97 + x*11 - y*13), A: 255}
			seed.SetRGBA(x, y, c)
			seedRecs = append(seedRecs, emfRec(EMR_SETPIXELV, bCat(bI32(int32(x)), bI32(int32(y)), []byte{c.R, c.G, c.B, 0})))
		}
	}
	// withSeed 复制底层切片，避免 append 污染 seedRecs 的容量区。
	withSeed := func(extra ...[]byte) [][]byte {
		return append(append([][]byte{}, seedRecs...), extra...)
	}

	type wireCase struct {
		name  string
		setup [][]byte
		// draw 为被测 ROP 记录；rop/rect/brush/clip 是独立模型所需参数。
		draw  [][]byte
		rop   uint32
		rect  RectL
		brush *rp3Brush
		clip  []RectL
		check func(t *testing.T, got *image.RGBA)
	}
	noClip := func(t *testing.T, got *image.RGBA) {}
	cases := []wireCase{
		{
			name:  "solid PATCOPY",
			setup: [][]byte{crdSolidBrush(41, fg.R, fg.G, fg.B), crdSelect(41)},
			draw:  [][]byte{crdBitBlt(2, 3, 12, 9, rp3PATCOPY)},
			rop:   rp3PATCOPY, rect: RectL{2, 3, 14, 12},
			brush: &rp3Brush{kind: rp3BrushSolid, fg: fg}, check: noClip,
		},
		{
			name:  "solid PATINVERT",
			setup: [][]byte{crdSolidBrush(41, fg.R, fg.G, fg.B), crdSelect(41)},
			draw:  [][]byte{crdBitBlt(1, 1, 15, 11, rp3PATINVERT)},
			rop:   rp3PATINVERT, rect: RectL{1, 1, 16, 12},
			brush: &rp3Brush{kind: rp3BrushSolid, fg: fg}, check: noClip,
		},
		{
			name:  "solid MERGECOPY",
			setup: [][]byte{crdSolidBrush(41, fg.R, fg.G, fg.B), crdSelect(41)},
			draw:  [][]byte{crdBitBlt(0, 0, w, h, rp3MERGECOPY)},
			rop:   rp3MERGECOPY, rect: RectL{0, 0, w, h},
			brush: &rp3Brush{kind: rp3BrushSolid, fg: fg}, check: noClip,
		},
		{
			name:  "solid PATPAINT with ROP2 noise",
			setup: [][]byte{crdSolidBrush(41, fg.R, fg.G, fg.B), crdSelect(41), crdROP2(R2_XORPEN), crdBkMode(BK_TRANSPARENT)},
			draw:  [][]byte{crdBitBlt(3, 2, 9, 13, rp3PATPAINT)},
			rop:   rp3PATPAINT, rect: RectL{3, 2, 12, 15},
			brush: &rp3Brush{kind: rp3BrushSolid, fg: fg}, check: noClip,
		},
		{
			name:  "hatch PATCOPY with origin",
			setup: [][]byte{hxVisible(bk.R, bk.G, bk.B), hxBrush(42, BS_HATCHED, fg.R, fg.G, fg.B, HS_BDIAGONAL), crdSelect(42), hxOrg(3, -2)},
			draw:  [][]byte{crdBitBlt(0, 0, w, h, rp3PATCOPY)},
			rop:   rp3PATCOPY, rect: RectL{0, 0, w, h},
			brush: &rp3Brush{kind: rp3BrushHatch, hatch: HS_BDIAGONAL, fg: fg, bk: bk, orgX: 3, orgY: -2}, check: noClip,
		},
		{
			name:  "hatch PATINVERT transparent bk",
			setup: [][]byte{hxVisible(bk.R, bk.G, bk.B), hxBrush(42, BS_HATCHED, fg.R, fg.G, fg.B, HS_DIAGCROSS), crdSelect(42), crdBkMode(BK_TRANSPARENT), hxOrg(-3, 5)},
			draw:  [][]byte{crdBitBlt(-1, 2, 16, 12, rp3PATINVERT)},
			rop:   rp3PATINVERT, rect: RectL{-1, 2, 15, 14},
			brush: &rp3Brush{kind: rp3BrushHatch, hatch: HS_DIAGCROSS, fg: fg, bk: bk, orgX: -3, orgY: 5}, check: noClip,
		},
		{
			name:  "hatch style above DIAGCROSS paints solid fg",
			setup: [][]byte{hxVisible(bk.R, bk.G, bk.B), hxBrush(42, BS_HATCHED, fg.R, fg.G, fg.B, 7), crdSelect(42)},
			draw:  [][]byte{crdBitBlt(2, 2, 8, 8, rp3PATCOPY)},
			rop:   rp3PATCOPY, rect: RectL{2, 2, 10, 10},
			brush: &rp3Brush{kind: rp3BrushHatch, hatch: 7, fg: fg, bk: bk}, check: noClip,
		},
		{
			name:  "null brush skips PATCOPY",
			setup: [][]byte{wireNullBrush(45), crdSelect(45)},
			draw:  [][]byte{crdBitBlt(0, 0, w, h, rp3PATCOPY)},
			rop:   rp3PATCOPY, rect: RectL{0, 0, w, h}, brush: nil,
			check: func(t *testing.T, got *image.RGBA) { crdCheck(t, "null brush", got, seed) },
		},
		{
			name: "no brush selected WHITENESS",
			draw: [][]byte{crdBitBlt(2, 2, 8, 8, rp3WHITENESS)},
			rop:  rp3WHITENESS, rect: RectL{2, 2, 10, 10}, brush: nil, check: noClip,
		},
		{
			name: "no brush selected DSTINVERT",
			draw: [][]byte{crdBitBlt(2, 2, 8, 8, rp3DSTINVERT)},
			rop:  rp3DSTINVERT, rect: RectL{2, 2, 10, 10}, brush: nil, check: noClip,
		},
		{
			name: "no brush selected SRCCOPY",
			draw: [][]byte{crdBitBlt(2, 2, 8, 8, rp3SRCCOPY)},
			rop:  rp3SRCCOPY, rect: RectL{2, 2, 10, 10}, brush: nil, check: noClip,
		},
		{
			name:  "clipped hatch",
			setup: [][]byte{hxVisible(bk.R, bk.G, bk.B), hxBrush(42, BS_HATCHED, fg.R, fg.G, fg.B, HS_FDIAGONAL), crdSelect(42), hxOrg(1, 1), clipRectRec(EMR_INTERSECTCLIPRECT, RectL{Left: 4, Top: 3, Right: 15, Bottom: 14})},
			draw:  [][]byte{crdBitBlt(0, 0, w, h, rp3PATINVERT)},
			rop:   rp3PATINVERT, rect: RectL{0, 0, w, h},
			brush: &rp3Brush{kind: rp3BrushHatch, hatch: HS_FDIAGONAL, fg: fg, bk: bk, orgX: 1, orgY: 1},
			clip:  []RectL{{4, 3, 15, 14}},
		},
		{
			name:  "long ROP code PATPAINT",
			setup: [][]byte{crdSolidBrush(41, fg.R, fg.G, fg.B), crdSelect(41)},
			draw:  [][]byte{crdBitBlt(2, 3, 12, 9, 0x00FB0A09|0x00000055)},
			rop:   0x00FB0A09 | 0x00000055, rect: RectL{2, 3, 14, 12},
			brush: &rp3Brush{kind: rp3BrushSolid, fg: fg}, check: noClip,
		},
		{
			name:  "negative extents",
			setup: [][]byte{crdSolidBrush(41, fg.R, fg.G, fg.B), crdSelect(41)},
			draw:  [][]byte{crdBitBlt(14, 12, -10, -7, rp3MERGECOPY)},
			rop:   rp3MERGECOPY, rect: RectL{4, 5, 14, 12},
			brush: &rp3Brush{kind: rp3BrushSolid, fg: fg}, check: noClip,
		},
		{
			name:  "zero extents ignored",
			setup: [][]byte{crdSolidBrush(41, fg.R, fg.G, fg.B), crdSelect(41)},
			draw:  [][]byte{crdBitBlt(2, 2, 0, 9, rp3PATCOPY), crdBitBlt(2, 2, 9, 0, rp3PATINVERT)},
			rop:   rp3PATCOPY, rect: RectL{2, 2, 2, 11}, brush: nil,
			check: func(t *testing.T, got *image.RGBA) { crdCheck(t, "zero extents", got, seed) },
		},
		{
			name:  "unknown op paints through truth table",
			setup: [][]byte{crdSolidBrush(41, fg.R, fg.G, fg.B), crdSelect(41)},
			draw:  [][]byte{crdBitBlt(2, 3, 12, 9, 0x12345678)},
			rop:   0x12345678, rect: RectL{2, 3, 14, 12},
			brush: &rp3Brush{kind: rp3BrushSolid, fg: fg}, check: noClip,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := hxRun(t, w, h, withSeed(append(append([][]byte{}, tc.setup...), tc.draw...)...)...)
			got := crdSnapshot(out)
			if tc.check != nil && tc.brush == nil {
				tc.check(t, got)
			}
			want := image.NewRGBA(seed.Bounds())
			copy(want.Pix, seed.Pix)
			var allow func(x, y int) bool
			if len(tc.clip) > 0 {
				allow = rp3ClipMask(mp, tc.clip[0], want.Bounds())
			}
			rp3PatBltOracle(want, mp, tc.rect, tc.rop, tc.brush, allow)
			crdCheck(t, tc.name, got, want)
		})
	}

	// 调色板索引画笔与调色板索引背景色。
	idxBrush := rawRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(50), bU32(BS_HATCHED), []byte{9, 0, 0, 0x01}, bU32(HS_VERTICAL)))
	idxBk := emfRec(EMR_SETBKCOLOR, []byte{1, 0, 0, 0x01})
	out2 := hxRun(t, w, h, withSeed(idxBrush, crdSelect(50), idxBk, crdBitBlt(1, 1, 14, 10, rp3PATCOPY), crdBitBlt(4, 4, 9, 6, rp3PATINVERT))...)
	got2 := crdSnapshot(out2)
	pal := rp3DefaultPalette()
	want2 := image.NewRGBA(seed.Bounds())
	copy(want2.Pix, seed.Pix)
	br2 := &rp3Brush{kind: rp3BrushHatch, hatch: HS_VERTICAL, fg: pal[9], bk: pal[1]}
	rp3PatBltOracle(want2, mp, RectL{1, 1, 15, 11}, rp3PATCOPY, br2, nil)
	rp3PatBltOracle(want2, mp, RectL{4, 4, 13, 10}, rp3PATINVERT, br2, nil)
	crdCheck(t, "palette-indexed hatch brush and bk color", got2, want2)

	// mono 图案画刷：背景色走调色板索引，文字色为直色且忽略 BG 通道，BK_TRANSPARENT 仍不透明。
	monoIdx := hxMonoBrush(51, 8, 8, rp3MonoRows(), true, 0)
	out3 := hxRun(t, w, h, withSeed(monoIdx, crdSelect(51), idxBk, hxTextColor(1, 0, 0), crdBkMode(BK_TRANSPARENT), crdBitBlt(0, 0, w, h, rp3PATINVERT))...)
	got3 := crdSnapshot(out3)
	want3 := image.NewRGBA(seed.Bounds())
	copy(want3.Pix, seed.Pix)
	txDirect := color.RGBA{R: 1, G: 0, B: 0, A: 255}
	br3 := &rp3Brush{kind: rp3BrushMono, bk: pal[1], tx: txDirect, mono: rp3MonoRows(), monoW: 8, monoH: 8}
	rp3PatBltOracle(want3, mp, RectL{0, 0, w, h}, rp3PATINVERT, br3, nil)
	crdCheck(t, "palette-indexed bk with direct text color on mono brush", got3, want3)

	// 文字色同样为调色板索引（Reserved=0x01）：两者都取默认调色板项。
	txOther := &rp3Brush{kind: rp3BrushMono, bk: pal[1], tx: pal[13], mono: rp3MonoRows(), monoW: 8, monoH: 8}
	out3b := hxRun(t, w, h, withSeed(monoIdx, crdSelect(51), idxBk, emfRec(EMR_SETTEXTCOLOR, []byte{13, 0, 0, 0x01}), crdBkMode(BK_OPAQUE), crdBitBlt(0, 0, w, h, rp3PATINVERT))...)
	got3b := crdSnapshot(out3b)
	want3b := image.NewRGBA(seed.Bounds())
	copy(want3b.Pix, seed.Pix)
	rp3PatBltOracle(want3b, mp, RectL{0, 0, w, h}, rp3PATINVERT, txOther, nil)
	crdCheck(t, "palette-indexed text color on mono brush", got3b, want3b)

	// 图案画刷（24bpp DIB 图案）与笔刷原点。
	rows := [][][3]byte{
		{{17, 227, 117}, {39, 43, 173}, {227, 13, 61}},
		{{111, 37, 209}, {63, 173, 19}, {29, 117, 211}},
	}
	patRec := crdBrushPatternRecord(52, rows, false)
	out4 := hxRun(t, w, h, withSeed(patRec, crdSelect(52), crdBrushOrg(-2, 3), crdBitBlt(1, 2, 15, 11, rp3MERGECOPY), crdBitBlt(3, 4, 10, 8, rp3PATINVERT))...)
	got4 := crdSnapshot(out4)
	want4 := image.NewRGBA(seed.Bounds())
	copy(want4.Pix, seed.Pix)
	tile := [][][4]byte{}
	for _, r := range rows {
		tr := [][4]byte{}
		for _, c := range r {
			// crdBrushPatternRecord 的 rows 为显示序 RGB，helper 写入 DIB 时转为 BGR；
			// 解码后应还原为原始 RGB。
			tr = append(tr, [4]byte{c[0], c[1], c[2], 255})
		}
		tile = append(tile, tr)
	}
	br4 := &rp3Brush{kind: rp3BrushPattern, tile: tile, orgX: -2, orgY: 3}
	rp3PatBltOracle(want4, mp, RectL{1, 2, 16, 13}, rp3MERGECOPY, br4, nil)
	rp3PatBltOracle(want4, mp, RectL{3, 4, 13, 12}, rp3PATINVERT, br4, nil)
	crdCheck(t, "DIB pattern brush", got4, want4)

	// 未选画刷（默认 stock 白）配合 PATPAINT 以 P=255 求值。
	out5 := hxRun(t, w, h, withSeed(crdBitBlt(2, 2, 8, 8, rp3PATPAINT))...)
	got5 := crdSnapshot(out5)
	want5 := image.NewRGBA(seed.Bounds())
	copy(want5.Pix, seed.Pix)
	white := &rp3Brush{kind: rp3BrushSolid, fg: color.RGBA{255, 255, 255, 255}}
	rp3PatBltOracle(want5, mp, RectL{2, 2, 10, 10}, rp3PATPAINT, white, nil)
	crdCheck(t, "default stock white brush", got5, want5)
}

var _ = binary.LittleEndian

// ---------- stretchROP 模型 ----------

// rp3Snap 把任意 image.Image 转成独立的 RGBA 快照（含 alpha，不预乘）。
func rp3Snap(src image.Image) *image.RGBA {
	if r, ok := src.(*image.RGBA); ok {
		out := image.NewRGBA(r.Rect)
		copy(out.Pix, r.Pix)
		return out
	}
	b := src.Bounds()
	out := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.SetRGBA(x, y, color.RGBAModel.Convert(src.At(x, y)).(color.RGBA))
		}
	}
	return out
}

// rp3StretchOracle 独立执行一次带源 ROP3 拉伸位块：
//   - rop==0 或 op==0xCC 时退化为纯双线性覆盖（保留源 alpha 的 over 合成），
//     直接复用已有 crdExpectDIB 模型，忽略画刷与全部 ROP3 规则；
//   - 否则目标框为零尺寸时不落笔；目标像素为设备像素中心覆盖；
//   - srcRect 仅在 srcSize 两分量均非零时取 src 与源矩形的规范化交集；
//   - needS 时以快照双线性采样并把 alpha 强制为 255；needS=false 时不采样；
//   - needP 时取画刷不透明采样，不落笔像素跳过;结果恒不透明。
func rp3StretchOracle(dst *image.RGBA, mp crdMap, dest PointL, destSize SizeL, src PointL, srcSize SizeL, rop uint32, img image.Image, br *rp3Brush, allow func(x, y int) bool) {
	if dst == nil || img == nil {
		return
	}
	op := uint8(rop >> 16)
	if rop == 0 || op == 0xCC {
		crdExpectDIB(dst, mp, dest, destSize, img, allow)
		return
	}
	if destSize.CX == 0 || destSize.CY == 0 {
		return
	}
	x, y := mp.point(float64(dest.X), float64(dest.Y))
	x1, y1 := mp.point(float64(dest.X), float64(dest.Y))
	x2, y2 := mp.point(float64(dest.X)+float64(destSize.CX), float64(dest.Y)+float64(destSize.CY))
	dx, dy := x2-x1, y2-y1
	b := dst.Bounds()
	r := crdBoundsOfPixels(math.Min(x, x+dx), math.Min(y, y+dy), math.Max(x, x+dx), math.Max(y, y+dy), b).Intersect(b)
	if r.Empty() {
		return
	}
	needP := rp3DependsOnP(op)
	needS := rp3DependsOnS(op)
	if needP && (br == nil || br.kind == rp3BrushNull) {
		return
	}
	snap := rp3Snap(img)
	srcRect := snap.Bounds()
	if srcSize.CX != 0 && srcSize.CY != 0 {
		sr := image.Rect(int(src.X), int(src.Y), int(src.X+srcSize.CX), int(src.Y+srcSize.CY)).Canon()
		srcRect = sr.Intersect(srcRect)
	}
	if needS && srcRect.Empty() {
		return
	}
	dw, dh := r.Dx(), r.Dy()
	for py := r.Min.Y; py < r.Max.Y; py++ {
		v := (float64(py-r.Min.Y) + 0.5) / float64(dh)
		for px := r.Min.X; px < r.Max.X; px++ {
			if allow != nil && !allow(px, py) {
				continue
			}
			var s color.RGBA
			if needS {
				u := (float64(px-r.Min.X) + 0.5) / float64(dw)
				s = crdSample(snap, srcRect, u, v)
				s.A = 255
			}
			var p color.RGBA
			if needP {
				var ok bool
				p, ok = br.sample(px, py)
				if !ok {
					continue
				}
			}
			dst.SetRGBA(px, py, rp3Combine(op, p, s, dst.RGBAAt(px, py)))
		}
	}
}

// rp3StretchSeed 是 stretchROP 的底图：纯不透明并与种子图同样具有通道差异。
func rp3StretchSeed(b image.Rectangle) *image.RGBA {
	img := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(17 + x*19 + y*3),
				G: uint8(203 - x*7 + y*29),
				B: uint8(97 + x*11 - y*13),
				A: 255,
			})
		}
	}
	return img
}

// 覆盖 P、S、D 三类输入依赖的 16 个 ROP3 op（含 SRCCOPY 0xCC 走特例之外的组合）。
var rp3StretchOps = []uint32{rp3PATCOPY, rp3PATINVERT, rp3PATPAINT, rp3MERGECOPY, rp3MERGEPAINT, rp3SRCAND, rp3SRCINVERT, rp3SRCPAINT, rp3SRCERASE, rp3NOTSRCERASE, rp3NOTSRCCOPY, rp3DSTINVERT, rp3BLACKNESS, rp3WHITENESS, rp3DSTCOPY, 0x001100F0}

func TestRop3StretchROPDevice(t *testing.T) {
	const w, h = 24, 18
	alphaSrcs := func() map[string]image.Image {
		return map[string]image.Image{
			"rgba-with-alpha": crdAlphaStripes(image.Rect(0, 0, 7, 5)),
			"rgba-with-alpha-origin": func() image.Image {
				return crdAlphaStripes(image.Rect(3, -2, 8, 3))
			}(),
			"gray-foreign": func() image.Image {
				g := image.NewGray(image.Rect(2, 4, 7, 7))
				for y := 4; y < 7; y++ {
					for x := 2; x < 7; x++ {
						g.SetGray(x, y, color.Gray{Y: uint8(24 + (x-2)*31 + (y-4)*59)})
					}
				}
				return g
			}(),
			"opaque-rgb": rp3StretchSeed(image.Rect(0, 0, 5, 4)),
		}
	}

	t.Run("src sampling and alpha are forced opaque", func(t *testing.T) {
		for name, src := range alphaSrcs() {
			for _, rop := range []uint32{rp3SRCCOPY, rp3SRCAND, rp3SRCINVERT, rp3SRCPAINT, rp3SRCERASE, rp3MERGEPAINT, rp3PATINVERT, rp3PATPAINT} {
				dev, e, img := crdHarness(t, w, h, 1)
				seed := rp3StretchSeed(img.Bounds())
				copy(img.Pix, seed.Pix)
				mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
				fg := color.RGBA{67, 181, 211, 255}
				e.dc.brush = rasterSolidBrush(ffRef(fg))
				br := &rp3Brush{kind: rp3BrushSolid, fg: fg}
				dest, size := PointL{-2, 1}, SizeL{18, 13}
				dev.stretchROP(dest, size, PointL{0, 0}, SizeL{int32(src.Bounds().Dx()), int32(src.Bounds().Dy())}, rop, src)
				want := image.NewRGBA(img.Bounds())
				copy(want.Pix, seed.Pix)
				rp3StretchOracle(want, mp, dest, size, PointL{0, 0}, SizeL{int32(src.Bounds().Dx()), int32(src.Bounds().Dy())}, rop, src, br, nil)
				crdCheck(t, fmt.Sprintf("%s rop=%#08x", name, rop), img, want)
				if rop == rp3SRCCOPY {
					crdCheck(t, "srcdisplay SRCCOPY must preserve alpha over", img, want)
				}
			}
		}
	})

	t.Run("op without P ignores brush; with P requires usable brush", func(t *testing.T) {
		src := crdAlphaStripes(image.Rect(0, 0, 6, 4))
		for _, rop := range rp3StretchOps {
			for _, withBrush := range []bool{true, false} {
				dev, e, img := crdHarness(t, w, h, 1)
				seed := rp3StretchSeed(img.Bounds())
				copy(img.Pix, seed.Pix)
				mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
				var br *rp3Brush
				if withBrush {
					fg := color.RGBA{31, 149, 73, 255}
					e.dc.brush = rasterSolidBrush(ffRef(fg))
					br = &rp3Brush{kind: rp3BrushSolid, fg: fg}
				} else {
					e.dc.brush = nil
				}
				dest, size := PointL{1, 2}, SizeL{20, 14}
				dev.stretchROP(dest, size, PointL{0, 0}, SizeL{6, 4}, rop, src)
				want := image.NewRGBA(img.Bounds())
				copy(want.Pix, seed.Pix)
				rp3StretchOracle(want, mp, dest, size, PointL{0, 0}, SizeL{6, 4}, rop, src, br, nil)
				crdCheck(t, fmt.Sprintf("rop=%#08x withBrush=%v", rop, withBrush), img, want)
				if rop == rp3BLACKNESS || rop == rp3WHITENESS || rop == rp3DSTINVERT {
					if img.RGBAAt(5, 5) == seed.RGBAAt(5, 5) {
						t.Errorf("rop=%#08x withBrush=%v did not modify destination", rop, withBrush)
					}
				}
				if !withBrush && rp3DependsOnP(uint8(rop>>16)) {
					crdCheck(t, fmt.Sprintf("needP op=%#08x without brush must not modify", rop), img, seed)
				}
			}
		}
	})

	t.Run("zero extents, negative extents and out-of-bounds", func(t *testing.T) {
		src := crdAlphaStripes(image.Rect(0, 0, 7, 5))
		mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
		type geo struct {
			name string
			dest PointL
			size SizeL
		}
		geos := []geo{
			{"zero cx", PointL{2, 2}, SizeL{0, 9}},
			{"zero cy", PointL{2, 2}, SizeL{9, 0}},
			{"both zero", PointL{2, 2}, SizeL{0, 0}},
			{"negative both", PointL{18, 13}, SizeL{-15, -10}},
			{"negative cx only", PointL{18, 2}, SizeL{-15, 10}},
			{"negative cy only", PointL{2, 13}, SizeL{15, -10}},
			{"fractional negative origin", PointL{-3, -2}, SizeL{14, 9}},
			{"partially below-right", PointL{15, 10}, SizeL{20, 15}},
			{"entirely outside", PointL{40, 40}, SizeL{8, 8}},
			{"entirely negative", PointL{-20, -20}, SizeL{8, 8}},
		}
		for _, g := range geos {
			for _, rop := range []uint32{rp3SRCCOPY, rp3SRCAND, rp3PATCOPY, rp3PATINVERT, rp3PATPAINT, rp3NOTSRCERASE, 0} {
				dev, e, img := crdHarness(t, w, h, 1)
				seed := rp3StretchSeed(img.Bounds())
				copy(img.Pix, seed.Pix)
				fg := color.RGBA{67, 181, 211, 255}
				e.dc.brush = rasterSolidBrush(ffRef(fg))
				br := &rp3Brush{kind: rp3BrushSolid, fg: fg}
				dev.stretchROP(g.dest, g.size, PointL{0, 0}, SizeL{7, 5}, rop, src)
				want := image.NewRGBA(img.Bounds())
				copy(want.Pix, seed.Pix)
				rp3StretchOracle(want, mp, g.dest, g.size, PointL{0, 0}, SizeL{7, 5}, rop, src, br, nil)
				crdCheck(t, fmt.Sprintf("%s rop=%#08x", g.name, rop), img, want)
			}
		}
	})

	t.Run("source rectangle cropping", func(t *testing.T) {
		src := crdAlphaStripes(image.Rect(0, 0, 9, 7))
		mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
		type crop struct {
			name    string
			src     PointL
			srcSize SizeL
		}
		crops := []crop{
			{"full", PointL{0, 0}, SizeL{9, 7}},
			{"sub rect", PointL{2, 1}, SizeL{5, 4}},
			{"partially outside right/bottom", PointL{6, 4}, SizeL{8, 8}},
			{"negative origin", PointL{-2, -1}, SizeL{6, 5}},
			{"reversed corners", PointL{7, 5}, SizeL{-5, -4}},
			{"zero cx means whole source", PointL{2, 1}, SizeL{0, 4}},
			{"zero cy means whole source", PointL{2, 1}, SizeL{5, 0}},
			{"negative size both", PointL{4, 3}, SizeL{-4, -3}},
			{"entirely outside", PointL{20, 20}, SizeL{4, 4}},
			{"entirely negative", PointL{-9, -9}, SizeL{4, 4}},
		}
		for _, c := range crops {
			for _, rop := range []uint32{rp3SRCAND, rp3PATINVERT, rp3NOTSRCCOPY, rp3SRCCOPY, 0} {
				dev, e, img := crdHarness(t, w, h, 1)
				seed := rp3StretchSeed(img.Bounds())
				copy(img.Pix, seed.Pix)
				fg := color.RGBA{67, 181, 211, 255}
				e.dc.brush = rasterSolidBrush(ffRef(fg))
				br := &rp3Brush{kind: rp3BrushSolid, fg: fg}
				dest, size := PointL{1, 1}, SizeL{17, 12}
				dev.stretchROP(dest, size, c.src, c.srcSize, rop, src)
				want := image.NewRGBA(img.Bounds())
				copy(want.Pix, seed.Pix)
				rp3StretchOracle(want, mp, dest, size, c.src, c.srcSize, rop, src, br, nil)
				crdCheck(t, fmt.Sprintf("%s rop=%#08x", c.name, rop), img, want)
			}
		}
	})

	t.Run("mapping, pixelScale and clip regions", func(t *testing.T) {
		src := crdAlphaStripes(image.Rect(0, 0, 6, 4))
		world := XForm{M11: 1, M22: 1, Dx: 0.4, Dy: 0.3}
		rot := XForm{M11: 0.6, M12: 0.2, M21: -0.1, M22: 0.7, Dx: 1.5, Dy: 0.25}
		type step struct {
			name   string
			scale  float64
			world  *XForm
			winOrg [2]int32
			viewEx [2]int32
			viewOr [2]int32
			dest   PointL
			size   SizeL
			clip   []RectL
		}
		steps := []step{
			{name: "scale 2", scale: 2, dest: PointL{-2, 1}, size: SizeL{9, 7}},
			{name: "scale 1.5", scale: 1.5, dest: PointL{1, 0}, size: SizeL{10, 8}},
			{name: "scale 2 negative extents", scale: 2, dest: PointL{9, 6}, size: SizeL{-8, -5}},
			{name: "fractional world translation", scale: 1, world: &world, dest: PointL{0, 0}, size: SizeL{16, 11}},
			{name: "world rotation", scale: 1, world: &rot, dest: PointL{1, 1}, size: SizeL{14, 12}},
			{name: "window viewport mapping", scale: 1, world: &world, winOrg: [2]int32{1, 1}, viewEx: [2]int32{8, 6}, viewOr: [2]int32{3, 2}, dest: PointL{-1, 0}, size: SizeL{15, 10}},
			{name: "clip rect scale 1", scale: 1, dest: PointL{-2, -1}, size: SizeL{22, 16}, clip: []RectL{{3, 2, 14, 11}}},
			{name: "clip rect scale 2", scale: 2, dest: PointL{-1, -1}, size: SizeL{11, 8}, clip: []RectL{{3, 2, 9, 7}}},
		}
		for _, st := range steps {
			t.Run(st.name, func(t *testing.T) {
				dev, e, img := crdHarness(t, w, h, st.scale)
				seed := rp3StretchSeed(img.Bounds())
				if st.world != nil {
					e.dc.world = *st.world
					e.dc.hasWorld = true
				}
				if st.winOrg != ([2]int32{}) || st.viewEx != ([2]int32{}) || st.viewOr != ([2]int32{}) {
					e.dc.windowOrg = PointL{X: st.winOrg[0], Y: st.winOrg[1]}
					e.dc.viewExt = SizeL{CX: st.viewEx[0], CY: st.viewEx[1]}
					e.dc.viewOrg = PointL{X: st.viewOr[0], Y: st.viewOr[1]}
				}
				if len(st.clip) > 0 {
					e.dc.clip = &regionObj{rects: st.clip}
				}
				fg := color.RGBA{67, 181, 211, 255}
				e.dc.brush = rasterSolidBrush(ffRef(fg))
				br := &rp3Brush{kind: rp3BrushSolid, fg: fg}
				mp := crdMapFor(st.scale, st.world, st.winOrg[0], st.winOrg[1], 1, 1, st.viewOr[0], st.viewOr[1], st.viewEx[0], st.viewEx[1])
				var allow func(x, y int) bool
				if len(st.clip) > 0 {
					allow = rp3ClipMask(mp, st.clip[0], img.Bounds())
				}
				for _, rop := range []uint32{rp3SRCAND, rp3SRCCOPY, rp3PATINVERT, rp3NOTSRCERASE, rp3PATCOPY} {
					copy(img.Pix, seed.Pix)
					want := image.NewRGBA(img.Bounds())
					copy(want.Pix, seed.Pix)
					dev.stretchROP(st.dest, st.size, PointL{0, 0}, SizeL{6, 4}, rop, src)
					rp3StretchOracle(want, mp, st.dest, st.size, PointL{0, 0}, SizeL{6, 4}, rop, src, br, allow)
					crdCheck(t, fmt.Sprintf("rop=%#08x", rop), img, want)
				}
			})
		}
		// 裁剪只过滤写入：裁剪孔内像素与未裁剪时的采样一致。
		dev, e, img := crdHarness(t, w, h, 1)
		seed := rp3StretchSeed(img.Bounds())
		copy(img.Pix, seed.Pix)
		full, _, _ := crdHarness(t, w, h, 1)
		copy(full.img.Pix, seed.Pix)
		e.dc.clip = &regionObj{rects: []RectL{{2, 1, 5, 17}, {11, 3, 19, 9}}}
		fg := color.RGBA{67, 181, 211, 255}
		e.dc.brush = rasterSolidBrush(ffRef(fg))
		full.emf.dc.brush = rasterSolidBrush(ffRef(fg))
		dev.stretchROP(PointL{-2, 1}, SizeL{22, 15}, PointL{0, 0}, SizeL{6, 4}, rp3SRCAND, src)
		full.stretchROP(PointL{-2, 1}, SizeL{22, 15}, PointL{0, 0}, SizeL{6, 4}, rp3SRCAND, src)
		visible := 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				in := (x >= 2 && x < 5 && y >= 1 && y < 17) || (x >= 11 && x < 19 && y >= 3 && y < 9)
				if in {
					visible++
					if img.RGBAAt(x, y) != full.img.RGBAAt(x, y) {
						t.Fatalf("clip hole (%d,%d): clipped=%v full=%v", x, y, img.RGBAAt(x, y), full.img.RGBAAt(x, y))
					}
				} else if img.RGBAAt(x, y) != seed.RGBAAt(x, y) {
					t.Fatalf("outside clip (%d,%d) changed to %v", x, y, img.RGBAAt(x, y))
				}
			}
		}
		if visible == 0 {
			t.Fatal("clip mask visible no pixels")
		}
	})

	t.Run("raster nil guards", func(t *testing.T) {
		var zero RasterDevice
		zero.stretchROP(PointL{2, 2}, SizeL{5, 5}, PointL{}, SizeL{2, 2}, rp3SRCAND, crdAlphaStripes(image.Rect(0, 0, 3, 2)))
		dev, e, img := crdHarness(t, w, h, 1)
		seed := rp3StretchSeed(img.Bounds())
		copy(img.Pix, seed.Pix)
		e.dc.brush = rasterSolidBrush(ffRef(color.RGBA{67, 181, 211, 255}))
		dev.stretchROP(PointL{2, 2}, SizeL{5, 5}, PointL{}, SizeL{2, 2}, rp3SRCAND, nil)
		crdCheck(t, "nil source", img, seed)
		dev.stretchROP(PointL{2, 2}, SizeL{5, 5}, PointL{}, SizeL{2, 2}, rp3SRCAND, image.NewRGBA(image.Rectangle{}))
		crdCheck(t, "empty source bounds", img, seed)
		dev.img = nil
		dev.stretchROP(PointL{2, 2}, SizeL{5, 5}, PointL{}, SizeL{2, 2}, rp3SRCAND, crdAlphaStripes(image.Rect(0, 0, 3, 2)))
		dev.emf = nil
	})

	t.Run("op that needs neither P nor S ignores nil source sampling", func(t *testing.T) {
		// rp3DSTCOPY/DSTINVERT 等不依赖源：即使源完全落在源矩形之外也照常执行。
		dev, _, img := crdHarness(t, w, h, 1)
		seed := rp3StretchSeed(img.Bounds())
		mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
		src := crdAlphaStripes(image.Rect(0, 0, 4, 3))
		for _, rop := range []uint32{rp3DSTINVERT, rp3BLACKNESS, rp3WHITENESS, rp3DSTCOPY} {
			copy(img.Pix, seed.Pix)
			dev.stretchROP(PointL{2, 2}, SizeL{12, 9}, PointL{40, 40}, SizeL{4, 3}, rop, src)
			want := image.NewRGBA(img.Bounds())
			copy(want.Pix, seed.Pix)
			rp3StretchOracle(want, mp, PointL{2, 2}, SizeL{12, 9}, PointL{40, 40}, SizeL{4, 3}, rop, src, nil, nil)
			crdCheck(t, fmt.Sprintf("empty source crop rop=%#08x", rop), img, want)
		}
	})

	t.Run("brush kinds sample at device pixels with brush origin", func(t *testing.T) {
		src := crdAlphaStripes(image.Rect(0, 0, 5, 4))
		bk := color.RGBA{255, 240, 192, 255}
		fg := color.RGBA{16, 32, 128, 255}
		for _, kind := range []struct {
			name string
			br   *rp3Brush
			set  func(e *EMF)
		}{
			{"hatch", &rp3Brush{kind: rp3BrushHatch, hatch: HS_DIAGCROSS, fg: fg, bk: bk, orgX: 3, orgY: -2}, func(e *EMF) {
				e.dc.brushOrg = PointL{3, -2}
				e.dc.bkColor = ffRef(bk)
				e.dc.brush = &brushObj{brush: LogBrush{Style: BS_HATCHED, Color: ffRef(fg), Hatch: HS_DIAGCROSS}}
				e.dc.bkMode = BK_TRANSPARENT
			}},
			{"mono", &rp3Brush{kind: rp3BrushMono, bk: bk, tx: fg, mono: rp3MonoRows(), monoW: 8, monoH: 8, orgX: -3, orgY: 5}, func(e *EMF) {
				e.dc.brushOrg = PointL{-3, 5}
				e.dc.bkColor = ffRef(bk)
				e.dc.textColor = ffRef(fg)
				e.dc.bkMode = BK_TRANSPARENT
				e.dc.brush = &brushObj{mono: decodeMonoPattern(bih(8, -8, 1, biRGB, 0), hxPackRows(8, rp3MonoRows()), DefaultLimits())}
			}},
			{"pattern", &rp3Brush{kind: rp3BrushPattern, tile: [][][4]byte{{{17, 227, 117, 255}, {39, 43, 173, 255}, {227, 13, 61, 255}}, {{111, 37, 209, 255}, {63, 173, 19, 255}, {29, 117, 211, 255}}}, orgX: -1, orgY: 2}, func(e *EMF) {
				e.dc.brushOrg = PointL{-1, 2}
				t := image.NewRGBA(image.Rect(0, 0, 3, 2))
				for y, row := range [][3][3]byte{{{17, 227, 117}, {39, 43, 173}, {227, 13, 61}}, {{111, 37, 209}, {63, 173, 19}, {29, 117, 211}}} {
					for x, c := range row {
						t.SetRGBA(x, y, color.RGBA{c[0], c[1], c[2], 255})
					}
				}
				e.dc.brush = &brushObj{brush: LogBrush{Style: BS_DIBPATTERNPT}, pattern: t}
			}},
		} {
			for _, rop := range []uint32{rp3PATCOPY, rp3PATINVERT, rp3PATPAINT, rp3MERGECOPY, rp3SRCAND} {
				dev, e, img := crdHarness(t, w, h, 1)
				seed := rp3StretchSeed(img.Bounds())
				copy(img.Pix, seed.Pix)
				kind.set(e)
				dev.stretchROP(PointL{1, 2}, SizeL{19, 13}, PointL{0, 0}, SizeL{5, 4}, rop, src)
				mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
				want := image.NewRGBA(img.Bounds())
				copy(want.Pix, seed.Pix)
				rp3StretchOracle(want, mp, PointL{1, 2}, SizeL{19, 13}, PointL{0, 0}, SizeL{5, 4}, rop, src, kind.br, nil)
				crdCheck(t, fmt.Sprintf("%s rop=%#08x", kind.name, rop), img, want)
			}
		}
	})

	t.Run("op 0xCC outside low byte still takes SRCCOPY shortcut; non-0xCC low byte does not", func(t *testing.T) {
		src := crdAlphaStripes(image.Rect(0, 0, 5, 4))
		mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
		for _, rop := range []uint32{0x00CC0020 | 0x00050000, rp3SRCCOPY | 0x00010000, rp3SRCCOPY | 0x01000000, 0x00CC1234, 0x00000001} {
			dev, e, img := crdHarness(t, w, h, 1)
			seed := rp3StretchSeed(img.Bounds())
			copy(img.Pix, seed.Pix)
			fg := color.RGBA{67, 181, 211, 255}
			e.dc.brush = rasterSolidBrush(ffRef(fg))
			br := &rp3Brush{kind: rp3BrushSolid, fg: fg}
			dev.stretchROP(PointL{-2, 1}, SizeL{20, 14}, PointL{0, 0}, SizeL{5, 4}, rop, src)
			want := image.NewRGBA(img.Bounds())
			copy(want.Pix, seed.Pix)
			rp3StretchOracle(want, mp, PointL{-2, 1}, SizeL{20, 14}, PointL{0, 0}, SizeL{5, 4}, rop, src, br, nil)
			crdCheck(t, fmt.Sprintf("rop=%#010x", rop), img, want)
		}
	})
}

// ---------- 记录层与 wire ----------

func rp3EqualImages(a, b image.Image) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	x, y := rp3Snap(a), rp3Snap(b)
	if x.Rect != y.Rect {
		return false
	}
	for i := range x.Pix {
		if x.Pix[i] != y.Pix[i] {
			return false
		}
	}
	return true
}

// rp3BltRecord 构造带嵌入源 DIB 的 EMR_BITBLT / EMR_STRETCHBLT 记录。
// legacyDIB 为真时把 DIB 偏移写入 48/52/56/60（旧式回退布局），否则写入
// MS-EMF 规定的 84/88/92/96，并填充 64..71 的源尺寸与 100/104 的 cxSrc/cySrc。
func rp3BltRecord(typ uint32, legacyDIB bool, dest PointL, destSize SizeL, rop uint32, src PointL, srcSize SizeL, rows [][][3]byte) []byte {
	width, height := len(rows[0]), len(rows)
	stride := (3*width + 3) &^ 3
	bmi := bih(int32(width), int32(height), 24, biRGB, 0)
	// 正高度 DIB 按底行在前存储，解码后显示序回到 rows。
	bits := make([]byte, 0, stride*height)
	for y := height - 1; y >= 0; y-- {
		for x := 0; x < width; x++ {
			bits = append(bits, rows[y][x][2], rows[y][x][1], rows[y][x][0])
		}
		bits = append(bits, make([]byte, stride-3*width)...)
	}
	head := 100
	if typ == EMR_STRETCHBLT {
		head = 108
	}
	rec := make([]byte, head)
	binary.LittleEndian.PutUint32(rec[24:], uint32(dest.X))
	binary.LittleEndian.PutUint32(rec[28:], uint32(dest.Y))
	binary.LittleEndian.PutUint32(rec[32:], uint32(destSize.CX))
	binary.LittleEndian.PutUint32(rec[36:], uint32(destSize.CY))
	binary.LittleEndian.PutUint32(rec[40:], rop)
	if legacyDIB {
		// 旧式回退：DIB 偏移占用 48/52/56/60，无法同时携带源坐标。
		binary.LittleEndian.PutUint32(rec[48:], uint32(head))
		binary.LittleEndian.PutUint32(rec[52:], uint32(len(bmi)))
		binary.LittleEndian.PutUint32(rec[56:], uint32(head+len(bmi)))
		binary.LittleEndian.PutUint32(rec[60:], uint32(len(bits)))
	} else {
		binary.LittleEndian.PutUint32(rec[44:], uint32(src.X))
		binary.LittleEndian.PutUint32(rec[48:], uint32(src.Y))
		binary.LittleEndian.PutUint32(rec[64:], uint32(srcSize.CX))
		binary.LittleEndian.PutUint32(rec[68:], uint32(srcSize.CY))
		binary.LittleEndian.PutUint32(rec[84:], uint32(head))
		binary.LittleEndian.PutUint32(rec[88:], uint32(len(bmi)))
		binary.LittleEndian.PutUint32(rec[92:], uint32(head+len(bmi)))
		binary.LittleEndian.PutUint32(rec[96:], uint32(len(bits)))
	}
	if typ == EMR_STRETCHBLT {
		binary.LittleEndian.PutUint32(rec[100:], uint32(srcSize.CX))
		binary.LittleEndian.PutUint32(rec[104:], uint32(srcSize.CY))
	}
	rec = append(rec, bmi...)
	rec = append(rec, bits...)
	return rawRec(typ, rec[8:])
}

// rp3StretchDIBRecord 构造 EMR_STRETCHDIBITS；withSource 为假时只保留 80 字节头。
func rp3StretchDIBRecord(withSource bool, dest PointL, destSize SizeL, src PointL, srcSize SizeL, rop uint32, rows [][][3]byte, topDown bool) []byte {
	width, height := len(rows[0]), len(rows)
	stride := (3*width + 3) &^ 3
	bmi := bih(int32(width), int32(height), 24, biRGB, 0)
	if topDown {
		binary.LittleEndian.PutUint32(bmi[8:], uint32(int32(-height)))
	}
	bits := make([]byte, 0, stride*height)
	for i := 0; i < height; i++ {
		row := rows[i]
		if !topDown {
			row = rows[height-1-i]
		}
		for x := 0; x < width; x++ {
			bits = append(bits, row[x][2], row[x][1], row[x][0])
		}
		bits = append(bits, make([]byte, stride-3*width)...)
	}
	rec := make([]byte, 80)
	binary.LittleEndian.PutUint32(rec[24:], uint32(dest.X))
	binary.LittleEndian.PutUint32(rec[28:], uint32(dest.Y))
	binary.LittleEndian.PutUint32(rec[32:], uint32(src.X))
	binary.LittleEndian.PutUint32(rec[36:], uint32(src.Y))
	binary.LittleEndian.PutUint32(rec[40:], uint32(srcSize.CX))
	binary.LittleEndian.PutUint32(rec[44:], uint32(srcSize.CY))
	binary.LittleEndian.PutUint32(rec[56:], 80)
	binary.LittleEndian.PutUint32(rec[68:], rop)
	binary.LittleEndian.PutUint32(rec[72:], uint32(destSize.CX))
	binary.LittleEndian.PutUint32(rec[76:], uint32(destSize.CY))
	if !withSource {
		return rawRec(EMR_STRETCHDIBITS, rec[8:])
	}
	binary.LittleEndian.PutUint32(rec[48:], 80)
	binary.LittleEndian.PutUint32(rec[52:], uint32(len(bmi)))
	binary.LittleEndian.PutUint32(rec[56:], uint32(80+len(bmi)))
	binary.LittleEndian.PutUint32(rec[60:], uint32(len(bits)))
	rec = append(rec, bmi...)
	rec = append(rec, bits...)
	return rawRec(EMR_STRETCHDIBITS, rec[8:])
}

// rp3DecodeRows 把显示序 RGB 行（顶行在前）转为不透明 RGBA 图。
func rp3DecodeRows(rows [][][3]byte) *image.RGBA {
	h, w := len(rows), len(rows[0])
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := rows[y][x]
			img.SetRGBA(x, y, color.RGBA{R: c[0], G: c[1], B: c[2], A: 255})
		}
	}
	return img
}

var rp3Rows = [][][3]byte{
	{{17, 227, 117}, {39, 43, 173}, {227, 13, 61}, {5, 9, 13}},
	{{111, 37, 209}, {63, 173, 19}, {29, 117, 211}, {71, 83, 97}},
	{{200, 100, 50}, {25, 75, 125}, {175, 225, 15}, {99, 33, 77}},
}

func TestRop3StretchWireRecords(t *testing.T) {
	const w, h = 24, 18
	fg := color.RGBA{67, 181, 211, 255}
	br := &rp3Brush{kind: rp3BrushSolid, fg: fg}
	white := color.RGBA{255, 255, 255, 255}
	mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
	brushRecs := [][]byte{crdSolidBrush(41, fg.R, fg.G, fg.B), crdSelect(41)}
	play := func(t *testing.T, rec []byte) (*image.RGBA, *image.RGBA) {
		t.Helper()
		got := crdSnapshot(hxRun(t, w, h, append(append([][]byte(nil), brushRecs...), rec)...))
		want := image.NewRGBA(got.Bounds())
		crdPaint(want, white)
		return got, want
	}

	for _, typ := range []uint32{EMR_BITBLT, EMR_STRETCHBLT} {
		for _, rop := range []uint32{rp3SRCAND, rp3PATINVERT, rp3NOTSRCERASE, rp3PATPAINT, rp3MERGECOPY, rp3SRCCOPY, 0, 0x00CC1234} {
			t.Run(fmt.Sprintf("type%d/rop=%#010x", typ, rop), func(t *testing.T) {
				dest, size, src := PointL{1, 2}, SizeL{19, 14}, PointL{1, 0}
				srcSize := SizeL{3, 2}
				rec := rp3BltRecord(typ, false, dest, size, rop, src, srcSize, rp3Rows)
				got, want := play(t, rec)
				use := srcSize
				if typ == EMR_BITBLT {
					use = SizeL{CX: int32(len(rp3Rows[0])), CY: int32(len(rp3Rows))}
				}
				rp3StretchOracle(want, mp, dest, size, src, use, rop, rp3DecodeRows(rp3Rows), br, nil)
				crdCheck(t, fmt.Sprintf("type=%d rop=%#010x", typ, rop), got, want)
			})
		}
	}

	t.Run("STRETCHBLT non-positive srcSize uses decoded image bounds", func(t *testing.T) {
		full := SizeL{CX: 4, CY: 3}
		for _, in := range []SizeL{{CX: 0, CY: 2}, {CX: 3, CY: 0}, {CX: -2, CY: -2}, {CX: 0, CY: 0}} {
			dest, size, src := PointL{1, 2}, SizeL{21, 15}, PointL{1, 0}
			rec := rp3BltRecord(EMR_STRETCHBLT, false, dest, size, rp3PATPAINT, src, in, rp3Rows)
			got, want := play(t, rec)
			rp3StretchOracle(want, mp, dest, size, src, full, rp3PATPAINT, rp3DecodeRows(rp3Rows), br, nil)
			crdCheck(t, fmt.Sprintf("srcSize=%+v", in), got, want)
		}
	})

	// 旧式布局（DIB 偏移在 48/52/56/60）下 44/48 被源坐标与偏移复用：旧回退路径
	// 仍能解码出源图并交给 rop3Device，此时读到的 src.Y 是 offBmi 值，与位图无交集，
	// 因此只需验证源图确实来自旧布局且不依赖 S 的 ROP 正常落笔。
	t.Run("legacy embedded DIB layout still decoded", func(t *testing.T) {
		dest, size := PointL{2, 2}, SizeL{18, 12}
		rec := rp3BltRecord(EMR_BITBLT, true, dest, size, rp3PATCOPY, PointL{}, SizeL{}, rp3Rows)
		srcOffBmi := PointL{X: int32(binary.LittleEndian.Uint32(rec[44:])), Y: int32(binary.LittleEndian.Uint32(rec[48:]))}
		got, want := play(t, rec)
		rp3StretchOracle(want, mp, dest, size, srcOffBmi, SizeL{CX: 4, CY: 3}, rp3PATCOPY, rp3DecodeRows(rp3Rows), br, nil)
		crdCheck(t, "legacy DIB layout", got, want)
		if got.RGBAAt(5, 5) != fg {
			t.Fatalf("legacy PATCOPY at (5,5)=%v want %v", got.RGBAAt(5, 5), fg)
		}
		// 需要 S 的 ROP：源矩形落在位图之外，整块保持原样。
		rec2 := rp3BltRecord(EMR_BITBLT, true, dest, size, rp3SRCAND, PointL{}, SizeL{}, rp3Rows)
		got2, want2 := play(t, rec2)
		crdCheck(t, "legacy DIB layout with S-dependent ROP", got2, want2)
	})

	t.Run("no source falls back to PatBlt with full ROP3", func(t *testing.T) {
		for _, typ := range []uint32{EMR_BITBLT, EMR_STRETCHBLT} {
			for _, rop := range []uint32{rp3PATCOPY, rp3PATINVERT, rp3PATPAINT, rp3SRCAND, rp3BLACKNESS, rp3WHITENESS, rp3DSTINVERT, rp3MERGECOPY, rp3DSTCOPY} {
				dest, size := PointL{12, 10}, SizeL{-9, -6}
				var rec []byte
				if typ == EMR_BITBLT {
					rec = crdBitBlt(dest.X, dest.Y, size.CX, size.CY, rop)
				} else {
					r := make([]byte, 108)
					binary.LittleEndian.PutUint32(r[24:], uint32(dest.X))
					binary.LittleEndian.PutUint32(r[28:], uint32(dest.Y))
					binary.LittleEndian.PutUint32(r[32:], uint32(size.CX))
					binary.LittleEndian.PutUint32(r[36:], uint32(size.CY))
					binary.LittleEndian.PutUint32(r[40:], rop)
					rec = rawRec(EMR_STRETCHBLT, r[8:])
				}
				got, want := play(t, rec)
				rp3PatBltOracle(want, mp, RectL{Left: 3, Top: 4, Right: 12, Bottom: 10}, rop, br, nil)
				crdCheck(t, fmt.Sprintf("type=%d rop=%#010x", typ, rop), got, want)
			}
		}
	})

	t.Run("unreadable source DIB falls back to PatBlt", func(t *testing.T) {
		rec := rp3BltRecord(EMR_BITBLT, false, PointL{1, 1}, SizeL{10, 8}, rp3PATPAINT, PointL{0, 0}, SizeL{4, 3}, rp3Rows)
		body := append([]byte(nil), rec[8:]...)
		binary.LittleEndian.PutUint32(body[96:], 0xFFFF)
		got, want := play(t, rawRec(EMR_BITBLT, body))
		rp3PatBltOracle(want, mp, RectL{Left: 1, Top: 1, Right: 11, Bottom: 9}, rp3PATPAINT, br, nil)
		crdCheck(t, "truncated source bits", got, want)
	})

	t.Run("zero destination extent leaves image untouched", func(t *testing.T) {
		for _, size := range []SizeL{{CX: 0, CY: 5}, {CX: 5, CY: 0}} {
			for _, typ := range []uint32{EMR_BITBLT, EMR_STRETCHBLT} {
				rec := rp3BltRecord(typ, false, PointL{1, 1}, size, rp3SRCAND, PointL{0, 0}, SizeL{4, 3}, rp3Rows)
				got, want := play(t, rec)
				crdCheck(t, fmt.Sprintf("type=%d size=%+v", typ, size), got, want)
			}
		}
	})
}

func TestRop3StretchDIBitsWire(t *testing.T) {
	const w, h = 24, 18
	fg := color.RGBA{67, 181, 211, 255}
	br := &rp3Brush{kind: rp3BrushSolid, fg: fg}
	white := color.RGBA{255, 255, 255, 255}
	mp := crdMapFor(1, nil, 0, 0, 1, 1, 0, 0, 1, 1)
	brushRecs := [][]byte{crdSolidBrush(41, fg.R, fg.G, fg.B), crdSelect(41)}
	play := func(t *testing.T, rec []byte) (*image.RGBA, *image.RGBA) {
		t.Helper()
		got := crdSnapshot(hxRun(t, w, h, append(append([][]byte(nil), brushRecs...), rec)...))
		want := image.NewRGBA(got.Bounds())
		crdPaint(want, white)
		return got, want
	}

	for _, topDown := range []bool{true, false} {
		for _, rop := range []uint32{rp3SRCAND, rp3PATINVERT, rp3PATPAINT, rp3SRCCOPY, 0, 0x00CC7777, rp3MERGECOPY} {
			dest, size := PointL{-1, 2}, SizeL{21, 14}
			src, srcSize := PointL{1, 0}, SizeL{3, 2}
			rec := rp3StretchDIBRecord(true, dest, size, src, srcSize, rop, rp3Rows, topDown)
			got, want := play(t, rec)
			rp3StretchOracle(want, mp, dest, size, src, srcSize, rop, rp3DecodeRows(rp3Rows), br, nil)
			crdCheck(t, fmt.Sprintf("topDown=%v rop=%#010x", topDown, rop), got, want)
		}
	}

	t.Run("header only falls back to PatBlt", func(t *testing.T) {
		for _, rop := range []uint32{rp3PATCOPY, rp3PATINVERT, rp3PATPAINT, rp3BLACKNESS, rp3WHITENESS, rp3DSTINVERT, rp3MERGECOPY, rp3DSTCOPY} {
			dest, size := PointL{3, 2}, SizeL{14, 10}
			rec := rp3StretchDIBRecord(false, dest, size, PointL{}, SizeL{}, rop, rp3Rows, true)
			got, want := play(t, rec)
			rp3PatBltOracle(want, mp, RectL{Left: 3, Top: 2, Right: 17, Bottom: 12}, rop, br, nil)
			crdCheck(t, fmt.Sprintf("head-only rop=%#010x", rop), got, want)
		}
		// 无源且 rop==0 或高位字节为 SRCCOPY 时保持目标不变。
		for _, rop := range []uint32{0, rp3SRCCOPY, 0x00CC1234} {
			rec := rp3StretchDIBRecord(false, PointL{3, 2}, SizeL{14, 10}, PointL{}, SizeL{}, rop, rp3Rows, true)
			got, want := play(t, rec)
			crdCheck(t, fmt.Sprintf("head-only no-op rop=%#010x", rop), got, want)
		}
	})

	t.Run("negative destination extents", func(t *testing.T) {
		for _, rop := range []uint32{rp3SRCAND, rp3PATPAINT, rp3SRCCOPY} {
			dest, size := PointL{20, 14}, SizeL{-17, -11}
			rec := rp3StretchDIBRecord(true, dest, size, PointL{0, 0}, SizeL{4, 3}, rop, rp3Rows, true)
			got, want := play(t, rec)
			rp3StretchOracle(want, mp, dest, size, PointL{0, 0}, SizeL{4, 3}, rop, rp3DecodeRows(rp3Rows), br, nil)
			crdCheck(t, fmt.Sprintf("neg rop=%#010x", rop), got, want)
		}
	})

	t.Run("long ROP codes keep high byte only for truth table", func(t *testing.T) {
		dest, size := PointL{2, 2}, SizeL{16, 12}
		low := uint32(0x00001234)
		rec := rp3StretchDIBRecord(true, dest, size, PointL{0, 0}, SizeL{4, 3}, rp3SRCINVERT|low, rp3Rows, true)
		got, want := play(t, rec)
		rp3StretchOracle(want, mp, dest, size, PointL{0, 0}, SizeL{4, 3}, rp3SRCINVERT|low, rp3DecodeRows(rp3Rows), br, nil)
		crdCheck(t, "SRCINVERT with low bits", got, want)
	})
}

func TestRop3PlayPatBltRecordLayer(t *testing.T) {
	fg := color.RGBA{67, 181, 211, 255}
	newRec := func() (*EMF, *recDevice) {
		e := playHarness(ParseOptions{Strict: true})
		e.dc.brush = &brushObj{brush: LogBrush{Style: BS_SOLID, Color: ColorRef{Red: fg.R, Green: fg.G, Blue: fg.B}}}
		return e, e.dev.(*recDevice)
	}

	e, dev := newRec()
	for _, rop := range []uint32{0x12345678, rp3PATCOPY | 0x00010000, rp3PATPAINT | 0x00000055, rp3SRCAND | 0xABCD0000} {
		e.playPatBlt(3, 4, 11, 9, rop)
		if len(dev.rops) == 0 {
			t.Fatalf("rop %#010x not logged", rop)
		}
		last := dev.rops[len(dev.rops)-1]
		if last.Rop != rop || last.Rect != (RectL{Left: 3, Top: 4, Right: 14, Bottom: 13}) {
			t.Fatalf("rop %#010x logged as %+v", rop, last)
		}
	}
	// 负尺寸先归一为左上/右下角，再由 rop3Device 按 ROP 高位字节分派。
	e.playPatBlt(14, 13, -11, -9, rp3PATINVERT)
	if dev.xors != 1 {
		t.Fatalf("xors=%d", dev.xors)
	}
	e.playPatBlt(1, 2, 5, 6, ropBLACKNESS)
	e.playPatBlt(1, 2, 5, 6, ropWHITENESS)
	e.playPatBlt(1, 2, 5, 6, ropDSTINVERT)
	e.playPatBlt(1, 2, 5, 6, ropPATCOPY)
	e.playPatBlt(1, 2, 5, 6, ropD)
	e.playPatBlt(1, 2, 5, 6, rp3DSTCOPY)
	if len(dev.solids) != 2 || dev.solids[0] != (color.RGBA{A: 255}) || dev.solids[1] != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("solids=%v", dev.solids)
	}
	if dev.inverts != 1 || len(dev.rects) != 1 || dev.rects[0] != (RectL{Left: 1, Top: 2, Right: 6, Bottom: 8}) || len(dev.rops) != 4 {
		t.Fatalf("inverts=%d rects=%v rops=%d", dev.inverts, dev.rects, len(dev.rops))
	}
	// 低 16 位带噪声的 PATCOPY 变体不再命中旧的 32 位等值判断：高位字节仍是 0xF0，
	// 走 PATCOPY 语义（记录到 rects），而不是通用日志。
	e.playPatBlt(0, 0, 4, 4, 0x00F00121)
	if len(dev.rects) != 2 || len(dev.rops) != 4 {
		t.Fatalf("low-bit PATCOPY rects=%d rops=%d", len(dev.rects), len(dev.rops))
	}
	// 仅依赖 D 的 ROP 在无画刷（BS_NULL）时仍应传递。
	e.dc.brush = stockBrush(5)
	e.playPatBlt(0, 0, 4, 4, ropWHITENESS)
	e.playPatBlt(0, 0, 4, 4, ropDSTINVERT)
	e.playPatBlt(0, 0, 4, 4, rp3DSTCOPY)
	e.playPatBlt(0, 0, 4, 4, ropBLACKNESS)
	e.playPatBlt(0, 0, 4, 4, rp3PATCOPY)
	e.playPatBlt(0, 0, 4, 4, rp3PATPAINT)
	if len(dev.solids) != 4 || dev.inverts != 2 || len(dev.rects) != 2 || len(dev.rops) != 4 {
		t.Fatalf("null brush: solids=%d inverts=%d rects=%d rops=%d", len(dev.solids), dev.inverts, len(dev.rects), len(dev.rops))
	}
	// 零尺寸在进入 rop3Device 之前就被丢弃。
	e.dc.brush = stockBrush(0)
	e.playPatBlt(3, 3, 0, 10, ropDSTINVERT)
	e.playPatBlt(3, 3, 10, 0, ropWHITENESS)
	if dev.inverts != 2 || len(dev.solids) != 4 {
		t.Fatal("zero-sized PatBlt reached device")
	}
}

func TestRop3PlayBitBltRecordDevice(t *testing.T) {
	srcSize := SizeL{CX: 4, CY: 3}
	newE := func() (*EMF, *recDevice) {
		d := &recDevice{}
		e := playHarnessWithDevice(ParseOptions{Strict: true}, d)
		e.dc.brush = &brushObj{brush: LogBrush{Style: BS_SOLID, Color: ColorRef{Red: 67, Green: 181, Blue: 211}}}
		return e, d
	}

	t.Run("BITBLT takes srcSize from decoded image", func(t *testing.T) {
		e, dev := newE()
		var rop uint32 = rp3PATPAINT | 0x00000033
		rec := rp3BltRecord(EMR_BITBLT, false, PointL{2, 1}, SizeL{19, 14}, rop, PointL{7, 5}, srcSize, rp3Rows)
		e.playBitmapRecord(EMR_BITBLT, rec)
		if len(dev.blits) != 1 || len(dev.dibs) != 0 {
			t.Fatalf("blits=%d dibs=%d", len(dev.blits), len(dev.dibs))
		}
		bl := dev.blits[0]
		if bl.Dest != (PointL{2, 1}) || bl.DestSize != (SizeL{19, 14}) || bl.Src != (PointL{7, 5}) || bl.SrcSize != srcSize || bl.Rop != rop {
			t.Fatalf("blit args=%+v", bl)
		}
		if !rp3EqualImages(bl.Img, rp3DecodeRows(rp3Rows)) {
			t.Fatalf("decoded source mismatch: %v", bl.Img.Bounds())
		}
	})
	t.Run("STRETCHBLT explicit srcSize and non-positive fallback", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			in   SizeL
			want SizeL
		}{
			{"explicit", SizeL{3, 2}, SizeL{3, 2}},
			{"zero cx", SizeL{0, 2}, srcSize},
			{"zero cy", SizeL{3, 0}, srcSize},
			{"negative cx", SizeL{-3, 2}, srcSize},
			{"negative cy", SizeL{3, -2}, srcSize},
			{"zero both", SizeL{0, 0}, srcSize},
		} {
			e, dev := newE()
			var rop uint32 = rp3SRCAND
			rec := rp3BltRecord(EMR_STRETCHBLT, false, PointL{1, 2}, SizeL{21, 15}, rop, PointL{1, 0}, tc.in, rp3Rows)
			e.playBitmapRecord(EMR_STRETCHBLT, rec)
			if len(dev.blits) != 1 {
				t.Fatalf("%s: blits=%d", tc.name, len(dev.blits))
			}
			bl := dev.blits[0]
			if bl.SrcSize != tc.want || bl.Rop != rop || bl.Src != (PointL{1, 0}) || bl.Dest != (PointL{1, 2}) || bl.DestSize != (SizeL{21, 15}) {
				t.Fatalf("%s: blit args=%+v", tc.name, bl)
			}
			if !rp3EqualImages(bl.Img, rp3DecodeRows(rp3Rows)) {
				t.Fatalf("%s: decoded source mismatch", tc.name)
			}
		}
	})
	t.Run("rop zero and SRCCOPY draw directly", func(t *testing.T) {
		for _, rop := range []uint32{0, rp3SRCCOPY, 0x00CC1234} {
			for _, typ := range []uint32{EMR_BITBLT, EMR_STRETCHBLT} {
				e, dev := newE()
				rec := rp3BltRecord(typ, false, PointL{2, 1}, SizeL{19, 14}, rop, PointL{0, 0}, srcSize, rp3Rows)
				e.playBitmapRecord(typ, rec)
				if len(dev.blits) != 0 || len(dev.dibs) != 1 {
					t.Fatalf("type=%d rop=%#x blits=%d dibs=%d", typ, rop, len(dev.blits), len(dev.dibs))
				}
			}
		}
	})
	t.Run("non-0xCC low-byte SRCCOPY is not special-cased", func(t *testing.T) {
		e, dev := newE()
		rec := rp3BltRecord(EMR_BITBLT, false, PointL{2, 1}, SizeL{19, 14}, rp3SRCCOPY|0x00010000, PointL{0, 0}, srcSize, rp3Rows)
		e.playBitmapRecord(EMR_BITBLT, rec)
		if len(dev.blits) != 1 || len(dev.dibs) != 0 {
			t.Fatalf("blits=%d dibs=%d", len(dev.blits), len(dev.dibs))
		}
	})
	t.Run("missing source falls back to recDevice patBltROP3", func(t *testing.T) {
		for _, typ := range []uint32{EMR_BITBLT, EMR_STRETCHBLT} {
			rec := make([]byte, 108)
			binary.LittleEndian.PutUint32(rec[24:], 12)
			binary.LittleEndian.PutUint32(rec[28:], 10)
			binary.LittleEndian.PutUint32(rec[32:], ^uint32(8))
			binary.LittleEndian.PutUint32(rec[36:], ^uint32(5))
			binary.LittleEndian.PutUint32(rec[40:], rp3PATINVERT)
			e, dev := newE()
			e.playBitmapRecord(typ, rec)
			if dev.xors != 1 || len(dev.blits) != 0 || len(dev.dibs) != 0 {
				t.Fatalf("type=%d xors=%d blits=%d dibs=%d", typ, dev.xors, len(dev.blits), len(dev.dibs))
			}
		}
		// 未知 ROP3 经 recDevice.patBltROP3 落入 rops，矩形已归一。
		e, dev := newE()
		rec := make([]byte, 108)
		binary.LittleEndian.PutUint32(rec[24:], 12)
		binary.LittleEndian.PutUint32(rec[28:], 10)
		binary.LittleEndian.PutUint32(rec[32:], ^uint32(8))
		binary.LittleEndian.PutUint32(rec[36:], ^uint32(5))
		binary.LittleEndian.PutUint32(rec[40:], rp3MERGECOPY|0x00100000)
		e.playBitmapRecord(EMR_STRETCHBLT, rec)
		if len(dev.rops) != 1 || dev.rops[0].Rop != rp3MERGECOPY|0x00100000 || dev.rops[0].Rect != (RectL{Left: 3, Top: 4, Right: 12, Bottom: 10}) {
			t.Fatalf("rops=%+v", dev.rops)
		}
	})
	t.Run("STRETCHBLT shorter than 108 bytes never reaches stretchROP", func(t *testing.T) {
		// 100 字节头 + 旧式 DIB（偏移 48/52/56/60），截断到 104 字节：源 DIB 不可读，
		// 回退到 PatBlt；因为记录过短，不带源的旧式解码也不会产生 drawDIB。
		e, dev := newE()
		legacy := rp3BltRecord(EMR_BITBLT, true, PointL{12, 10}, SizeL{9, 6}, rp3SRCAND, PointL{}, SizeL{}, rp3Rows)
		short := rawRec(EMR_STRETCHBLT, legacy[8:])
		short = short[:104]
		e.playBitmapRecord(EMR_STRETCHBLT, short)
		if len(dev.blits) != 0 || len(dev.dibs) != 0 || len(dev.rops) != 1 || dev.rops[0].Rop != rp3SRCAND {
			t.Fatalf("short STRETCHBLT: blits=%d dibs=%d rops=%+v", len(dev.blits), len(dev.dibs), dev.rops)
		}
	})

	t.Run("STRETCHDIBITS with and without source", func(t *testing.T) {
		var rop uint32 = rp3SRCAND
		rec := rp3StretchDIBRecord(true, PointL{2, 1}, SizeL{19, 14}, PointL{1, 0}, SizeL{3, 2}, rop, rp3Rows, true)
		e, dev := newE()
		e.playBitmapRecord(EMR_STRETCHDIBITS, rec)
		if len(dev.blits) != 1 {
			t.Fatalf("blits=%d", len(dev.blits))
		}
		bl := dev.blits[0]
		if bl.Src != (PointL{1, 0}) || bl.SrcSize != (SizeL{3, 2}) || bl.Dest != (PointL{2, 1}) || bl.DestSize != (SizeL{19, 14}) || bl.Rop != rop {
			t.Fatalf("blit args=%+v", bl)
		}
		if !rp3EqualImages(bl.Img, rp3DecodeRows(rp3Rows)) {
			t.Fatal("STRETCHDIBITS source mismatch")
		}
		e2, dev2 := newE()
		head := rp3StretchDIBRecord(false, PointL{3, 2}, SizeL{14, 10}, PointL{}, SizeL{}, rp3PATINVERT, rp3Rows, true)
		e2.playBitmapRecord(EMR_STRETCHDIBITS, head)
		if dev2.xors != 1 || len(dev2.blits) != 0 || len(dev2.dibs) != 0 {
			t.Fatalf("head only: xors=%d blits=%d dibs=%d", dev2.xors, len(dev2.blits), len(dev2.dibs))
		}
		e3, dev3 := newE()
		e3.playBitmapRecord(EMR_STRETCHDIBITS, rec[:76])
		if len(dev3.blits)+len(dev3.dibs)+len(dev3.solids)+dev3.xors != 0 {
			t.Fatal("short STRETCHDIBITS reached device")
		}
	})
	t.Run("nil and tiny records are ignored", func(t *testing.T) {
		e, dev := newE()
		for _, typ := range []uint32{EMR_BITBLT, EMR_STRETCHBLT, EMR_STRETCHDIBITS, EMR_SETDIBITSTODEVICE} {
			e.playBitmapRecord(typ, nil)
			e.playBitmapRecord(typ, make([]byte, 12))
			e.playBitmapRecord(typ, make([]byte, 75))
		}
		if len(dev.blits)+len(dev.dibs)+len(dev.solids)+dev.xors+len(dev.rops)+len(dev.rects)+dev.inverts != 0 || dev.dibScanCalls != 0 {
			t.Fatal("tiny records emitted device calls")
		}
	})
}

// rp3Sink 是不实现 rop3Device/dibScanlineDevice 的旧式设备，用于验证旧近似分支。
type rp3Sink struct {
	emptyDevice
	solidRects []RectL
	invRects   []RectL
	xorColors  []color.RGBA
	rects      []RectL
	dibs       []recROPBlit
}

func (s *rp3Sink) fillRectSolid(r RectL, _ color.RGBA) { s.solidRects = append(s.solidRects, r) }
func (s *rp3Sink) invertRect(r RectL)                  { s.invRects = append(s.invRects, r) }
func (s *rp3Sink) xorRect(r RectL, c color.RGBA)       { s.xorColors = append(s.xorColors, c) }
func (s *rp3Sink) fillRect(r RectL)                    { s.rects = append(s.rects, r) }
func (s *rp3Sink) drawDIB(d PointL, sz SizeL, img image.Image) {
	s.dibs = append(s.dibs, recROPBlit{Dest: d, DestSize: sz, Img: img})
}

func TestRop3DeviceInterfaceDispatch(t *testing.T) {
	var _ rop3Device = (*RasterDevice)(nil)
	var _ rop3Device = (*RenderBackend)(nil)
	var _ rop3Device = (*recDevice)(nil)
	if _, ok := any(&rp3Sink{}).(rop3Device); ok {
		t.Fatal("rp3Sink must not implement rop3Device")
	}
	if _, ok := any(&rp3Sink{}).(dibScanlineDevice); ok {
		t.Fatal("rp3Sink must not implement dibScanlineDevice")
	}
}

func TestRop3LegacyDeviceFallback(t *testing.T) {
	fg := color.RGBA{67, 181, 211, 255}
	newE := func() (*EMF, *rp3Sink) {
		s := &rp3Sink{}
		e := playHarnessWithDevice(ParseOptions{Strict: true}, s)
		e.dc.brush = &brushObj{brush: LogBrush{Style: BS_SOLID, Color: ColorRef{Red: fg.R, Green: fg.G, Blue: fg.B}}}
		return e, s
	}
	rect := RectL{Left: 3, Top: 4, Right: 14, Bottom: 13}

	e, s := newE()
	e.playPatBlt(14, 13, -11, -9, ropBLACKNESS)
	e.playPatBlt(3, 4, 11, 9, ropWHITENESS)
	e.playPatBlt(3, 4, 11, 9, ropDSTINVERT)
	if len(s.solidRects) != 2 || s.solidRects[0] != rect || s.solidRects[1] != rect || len(s.invRects) != 1 || s.invRects[0] != rect {
		t.Fatalf("solid=%v inv=%v", s.solidRects, s.invRects)
	}
	// PATINVERT 传画刷颜色；PATCOPY、未知 ROP3 与低字节带噪声的 PATCOPY 均落 fillRect。
	e.playPatBlt(3, 4, 11, 9, ropPATINVERT)
	if len(s.xorColors) != 1 || s.xorColors[0] != fg {
		t.Fatalf("xor=%v", s.xorColors)
	}
	for _, rop := range []uint32{ropPATCOPY, 0x12345678, rp3PATPAINT, rp3BLACKNESS | 0x00010000, ropD &^ 0x00010000} {
		e.playPatBlt(3, 4, 11, 9, rop)
	}
	if len(s.rects) != 4 {
		t.Fatalf("rects=%d", len(s.rects))
	}
	for _, r := range s.rects {
		if r != rect {
			t.Fatalf("rect=%+v", r)
		}
	}
	// ropD（完整 32 位相等）是唯一的空操作。
	e.playPatBlt(3, 4, 11, 9, ropD)
	if len(s.rects) != 4 {
		t.Fatalf("ropD filled: rects=%d", len(s.rects))
	}
	// 需要图案但无画刷：整块跳过。
	e.dc.brush = stockBrush(5)
	e.playPatBlt(3, 4, 11, 9, ropPATINVERT)
	e.playPatBlt(3, 4, 11, 9, ropPATCOPY)
	e.playPatBlt(3, 4, 11, 9, rp3PATPAINT)
	if len(s.xorColors) != 1 || len(s.rects) != 4 {
		t.Fatal("null brush drew")
	}
	// 仅依赖 D 的经典 ROP 在无画刷时仍执行。
	e.playPatBlt(3, 4, 11, 9, ropBLACKNESS)
	e.playPatBlt(3, 4, 11, 9, ropWHITENESS)
	e.playPatBlt(3, 4, 11, 9, ropDSTINVERT)
	if len(s.solidRects) != 4 || len(s.invRects) != 2 {
		t.Fatalf("null brush D-only: solid=%d inv=%d", len(s.solidRects), len(s.invRects))
	}
	// 零尺寸直接忽略。
	e.playPatBlt(3, 4, 0, 9, ropDSTINVERT)
	if len(s.invRects) != 2 {
		t.Fatal("zero-sized PatBlt drew")
	}

	// BITBLT 无源回退在旧设备上同样走 PatBlt 近似。
	e2, s2 := newE()
	e2.playBitmapRecord(EMR_BITBLT, crdBitBlt(3, 4, 11, 9, ropWHITENESS))
	e2.playBitmapRecord(EMR_STRETCHBLT, crdBitBlt(3, 4, 11, 9, ropPATINVERT))
	if len(s2.solidRects) != 1 || s2.solidRects[0] != rect || len(s2.xorColors) != 1 || s2.xorColors[0] != fg {
		t.Fatalf("bitblt fallback solid=%v xor=%v", s2.solidRects, s2.xorColors)
	}

	// 带源的非 SRCCOPY 位块：旧设备直接 drawDIB，参数为目标框而非拉伸裁剪。
	rows := rp3Rows
	rec := rp3BltRecord(EMR_STRETCHBLT, false, PointL{2, 1}, SizeL{19, 14}, rp3SRCAND, PointL{1, 0}, SizeL{3, 2}, rows)
	e3, s3 := newE()
	e3.playBitmapRecord(EMR_STRETCHBLT, rec)
	if len(s3.dibs) != 1 {
		t.Fatalf("legacy stretch dibs=%d", len(s3.dibs))
	}
	if bl := s3.dibs[0]; bl.Dest != (PointL{2, 1}) || bl.DestSize != (SizeL{19, 14}) || bl.Img == nil || bl.Rop != 0 {
		t.Fatalf("legacy stretch args=%+v", bl)
	}
}

func TestRop3RenderBackendDispatch(t *testing.T) {
	b, p := newBackendProbe()
	var dev rop3Device = b
	// patBltROP3：按高位字节把纯色/取反/无操作转发给 RenderBackend 的原语。
	dev.patBltROP3(RectL{Left: 1, Top: 2, Right: 11, Bottom: 9}, ropBLACKNESS)
	if len(p.fillRGBs) != 1 || p.fillRGBs[0] != [3]float64{0, 0, 0} {
		t.Fatalf("blackness fills=%v", p.fillRGBs)
	}
	dev.patBltROP3(RectL{Left: 1, Top: 2, Right: 11, Bottom: 9}, ropWHITENESS)
	if len(p.fillRGBs) != 2 || p.fillRGBs[1] != [3]float64{1, 1, 1} {
		t.Fatalf("whiteness fills=%v", p.fillRGBs)
	}
	dev.patBltROP3(RectL{Left: 1, Top: 2, Right: 11, Bottom: 9}, ropDSTINVERT)
	if len(p.fillRGBs) != 3 || p.fillRGBs[2] != [3]float64{0, 0, 0} {
		t.Fatalf("invert fills=%v", p.fillRGBs)
	}
	for _, rop := range []uint32{ropD, rp3DSTCOPY} {
		dev.patBltROP3(RectL{Left: 1, Top: 2, Right: 11, Bottom: 9}, rop)
	}
	if len(p.fillRGBs) != 3 {
		t.Fatalf("no-op rop filled: %v", p.fillRGBs)
	}
	// 其余 op 在矢量后端统一按 fillRect（仅有画刷时）。
	b.emf.dc.brush = &brushObj{brush: LogBrush{Style: BS_SOLID, Color: ColorRef{Red: 0x33, Green: 0x66, Blue: 0x99}}}
	for _, rop := range []uint32{rp3PATCOPY, rp3PATINVERT, rp3PATPAINT, rp3SRCAND, rp3MERGECOPY, 0x12345678} {
		dev.patBltROP3(RectL{Left: 1, Top: 2, Right: 11, Bottom: 9}, rop)
	}
	if len(p.fillRGBs) != 9 {
		t.Fatalf("pattern rops fills=%d", len(p.fillRGBs))
	}
	for _, c := range p.fillRGBs[3:] {
		if math.Abs(c[0]-0x33/255.0) > 1e-9 || math.Abs(c[1]-0x66/255.0) > 1e-9 || math.Abs(c[2]-0x99/255.0) > 1e-9 {
			t.Fatalf("brush color=%v", c)
		}
	}
	b.emf.dc.brush = stockBrush(5)
	dev.patBltROP3(RectL{Left: 1, Top: 2, Right: 11, Bottom: 9}, rp3PATCOPY)
	if len(p.fillRGBs) != 9 {
		t.Fatalf("null brush filled: %d", len(p.fillRGBs))
	}

	// stretchROP 退化为整图 drawDIB：把目标框映射到设备坐标后交给矢量图像层。
	src := crdAlphaStripes(image.Rect(0, 0, 5, 4))
	dev.stretchROP(PointL{3, 4}, SizeL{10, 8}, PointL{1, 1}, SizeL{2, 2}, rp3SRCAND, src)
	if len(p.images) != 1 || len(p.imageArgs) != 1 {
		t.Fatalf("images=%d args=%d", len(p.images), len(p.imageArgs))
	}
	if got := p.imageArgs[0]; got != [6]float64{10, 0, 0, 8, 3, 4} {
		t.Fatalf("image args=%v", got)
	}
	// 零目标尺寸回退到源图尺寸；负尺寸取绝对值，范围由 min 角点决定。
	dev.stretchROP(PointL{12, 11}, SizeL{-6, -5}, PointL{}, SizeL{}, rp3SRCCOPY, src)
	if got := p.imageArgs[1]; got != [6]float64{6, 0, 0, 5, 6, 6} {
		t.Fatalf("negative args=%v", got)
	}
	// rop=0 / SRCCOPY 走 drawDIB 同一路径；nil 图像或空后端不得 panic。
	dev.stretchROP(PointL{1, 1}, SizeL{0, 0}, PointL{}, SizeL{}, 0, src)
	if got := p.imageArgs[2]; got != [6]float64{5, 0, 0, 4, 1, 1} {
		t.Fatalf("zero size args=%v", got)
	}
	dev.stretchROP(PointL{1, 1}, SizeL{5, 4}, PointL{}, SizeL{}, rp3SRCAND, nil)
	(&RenderBackend{}).stretchROP(PointL{}, SizeL{5, 4}, PointL{}, SizeL{}, rp3SRCAND, src)
	(&RenderBackend{dev: p}).patBltROP3(RectL{Right: 5, Bottom: 5}, ropBLACKNESS)
	if len(p.imageArgs) != 3 || len(p.fillRGBs) != 9 {
		t.Fatalf("nil guards: images=%d fills=%d", len(p.imageArgs), len(p.fillRGBs))
	}
	// 扫描线解码结果在矢量后端被忽略。
	b.drawDIBScanlines([]dibScanRow{{X: 1, Y: 2, Pix: []color.RGBA{{A: 255}}}})
	if len(p.images) != 3 {
		t.Fatal("scanlines drew into vector backend")
	}
}
