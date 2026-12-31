package emf

import (
	"image"
	"image/color"
)

// ROP3（Ternary Raster Operation）按位真值。GDI 的 32 位 ROP3 码取高字节
// （(rop >> 16) & 0xFF）作为 8 行真值表：对每个位平面，索引为
// (P<<2)|(S<<1)|D，P=画刷（图案）、S=源位图、D=目标像素。低 16 位仅用于
// 图案画刷的颜色位选择，对逐像素运算无影响。
func rop3Op(rop uint32) uint8 {
	return uint8(rop >> 16)
}

// rop3Byte 对单个字节的三个位平面逐位应用 ROP3 真值表 op。
func rop3Byte(op, p, s, d uint8) uint8 {
	var out uint8
	for b := uint(0); b < 8; b++ {
		i := ((p>>b)&1)<<2 | ((s>>b)&1)<<1 | (d >> b & 1)
		out |= ((op >> i) & 1) << b
	}
	return out
}

// rop3RGB 对 RGB 三通道应用 op；结果恒为不透明。
func rop3RGB(op uint8, p, s, d color.RGBA) color.RGBA {
	return color.RGBA{
		R: rop3Byte(op, p.R, s.R, d.R),
		G: rop3Byte(op, p.G, s.G, d.G),
		B: rop3Byte(op, p.B, s.B, d.B),
		A: 255,
	}
}

// rop3NeedsP 报告真值表 op 的输出是否依赖图案位 P。
func rop3NeedsP(op uint8) bool {
	return (op >> 4) != (op & 0x0F)
}

// rop3NeedsS 报告真值表 op 的输出是否依赖源位 S。
func rop3NeedsS(op uint8) bool {
	return (op & 0xCC) != ((op & 0x33) << 2)
}

// rop3Device 是 RasterDevice 等像素后端的私有可选能力：按完整 ROP3 执行
// PatBlt 以及带源的拉伸位块传送。未实现该接口的 Device 仍走旧的近似路径，
// 公共 Device / RenderDevice 接口保持不变。
type rop3Device interface {
	// patBltROP3 以当前画刷为 P、不透明纯白为 S、目标像素为 D，在逻辑矩形
	// r 内逐像素执行 rop。
	patBltROP3(r RectL, rop uint32)
	// stretchROP 把 img 的 src/srcSize 区域双线性拉伸到 dest/destSize，
	// 以拉伸后的像素为 S、当前画刷为 P、目标像素为 D 执行 rop。
	stretchROP(dest PointL, destSize SizeL, src PointL, srcSize SizeL, rop uint32, img image.Image)
}
