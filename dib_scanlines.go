package emf

import (
	"encoding/binary"
	"image/color"
)

// dibScanRow 是 EMR_SETDIBITSTODEVICE 解码出的一条逻辑扫描线片段：逻辑坐标
// (X, Y) 起 len(Pix) 个不透明像素。Pix 可能是记录内位图的一行裁剪后的子段
// （xSrc 越界部分被丢弃）。
type dibScanRow struct {
	X, Y int32
	Pix  []color.RGBA
}

// dibScanlineDevice 是逐扫描线写入的私有可选能力，供 RasterDevice 精确放置
// SETDIBITSTODEVICE 的行（GM_COMPATIBLE 语义：rclBounds 决定落点，iStartScan
// 与 cScans 选取位图行，xSrc/ySrc 平移裁剪）。未实现该接口的设备退化为整图
// drawDIB 近似。
type dibScanlineDevice interface {
	drawDIBScanlines(rows []dibScanRow)
}

// playSetDIBitsToDevice 播放 EMR_SETDIBITSTODEVICE（MS-EMF §2.3.11）。
func (e *EMF) playSetDIBitsToDevice(rec []byte) {
	if len(rec) < 80 {
		return
	}
	lim := e.opts.Limits.normalized()
	rows := decodeSetDIBRows(rec, lim)
	if len(rows) == 0 {
		return
	}
	if dev, ok := e.dev.(dibScanlineDevice); ok {
		dev.drawDIBScanlines(rows)
		return
	}
	// 矢量/记录后端：退化为整图近似。
	if img := extractRecordDIBLimits(rec, lim); img != nil {
		dest := PointL{X: int32(binary.LittleEndian.Uint32(rec[24:28])), Y: int32(binary.LittleEndian.Uint32(rec[28:32]))}
		cx := int32(binary.LittleEndian.Uint32(rec[40:44]))
		cy := int32(binary.LittleEndian.Uint32(rec[44:48]))
		e.dev.drawDIB(dest, SizeL{CX: cx, CY: cy}, img)
	}
}

// decodeSetDIBRows 解码 EMR_SETDIBITSTODEVICE 的 DIB 并按 GDI 的扫描线语义
// 映射到逻辑坐标。允许位图行数少于 biHeight（只提供 cScans 行），调色板条目
// 数按 clrUsed（可为非 2 的幂）或 1<<bpp 截断。
func decodeSetDIBRows(rec []byte, lim Limits) []dibScanRow {
	u32 := func(off int) uint32 { return binary.LittleEndian.Uint32(rec[off : off+4]) }
	i32 := func(off int) int32 { return int32(u32(off)) }
	xs, ys := i32(32), i32(36)
	cxs, cys := i32(40), i32(44)
	offBmi, cbBmi := uint64(u32(48)), uint64(u32(52))
	offBits, cbBits := uint64(u32(56)), uint64(u32(60))
	start, scans := int(i32(68)), int(i32(72))
	bl, bt := i32(8), i32(12)
	recLen := uint64(len(rec))
	if offBmi == 0 || cbBmi < 40 || offBmi+cbBmi < offBmi || offBmi+cbBmi > recLen {
		return nil
	}
	bmi := rec[offBmi : offBmi+cbBmi]
	var bits []byte
	if offBits > 0 && cbBits > 0 && offBits+cbBits >= offBits && offBits+cbBits <= recLen {
		bits = rec[offBits : offBits+cbBits]
	}
	biSize := binary.LittleEndian.Uint32(bmi[0:4])
	var w, h int
	var bpp int
	var comp uint32
	var clrUsed uint32
	var hdrEnd uint64
	switch biSize {
	case 40, 52, 56, 108, 124:
		if uint64(len(bmi)) < 40 {
			return nil
		}
		w = int(int32(binary.LittleEndian.Uint32(bmi[4:8])))
		h = int(int32(binary.LittleEndian.Uint32(bmi[8:12])))
		planes := binary.LittleEndian.Uint16(bmi[12:14])
		bpp = int(binary.LittleEndian.Uint16(bmi[14:16]))
		comp = binary.LittleEndian.Uint32(bmi[16:20])
		clrUsed = binary.LittleEndian.Uint32(bmi[32:36])
		if planes != 1 {
			return nil
		}
		hdrEnd = uint64(biSize)
	case 12:
		if len(bmi) < 12 {
			return nil
		}
		w = int(int16(binary.LittleEndian.Uint16(bmi[4:6])))
		h = int(int16(binary.LittleEndian.Uint16(bmi[6:8])))
		planes := binary.LittleEndian.Uint16(bmi[8:10])
		bpp = int(binary.LittleEndian.Uint16(bmi[10:12]))
		if planes != 1 {
			return nil
		}
		hdrEnd = 12
	default:
		return nil
	}
	if w <= 0 || h == 0 || cxs <= 0 || cys <= 0 || scans <= 0 {
		return nil
	}
	switch bpp {
	case 1, 2, 4, 8, 16, 24, 32:
	default:
		return nil
	}
	topDown := h < 0
	hh := h
	if topDown {
		hh = -hh
	}
	if comp != biRGB && comp != biBitfields {
		return nil
	}
	if comp == biBitfields && bpp != 16 && bpp != 32 {
		return nil
	}
	if int64(w)*int64(hh) > lim.MaxImagePixels || int64(cxs)*int64(cys) > lim.MaxImagePixels {
		return nil
	}
	stride := rowStride(w, bpp)
	if int64(stride)*int64(hh) > int64(lim.MaxImageBytes) {
		return nil
	}
	// 调色板（bpp<=8）。
	var palette []color.RGBA
	if bpp <= 8 {
		n := 1 << uint(bpp)
		if clrUsed != 0 && uint64(clrUsed) < uint64(n) {
			n = int(clrUsed)
		}
		palOff := hdrEnd
		palette = make([]color.RGBA, n)
		for i := 0; i < n; i++ {
			o := palOff + uint64(i)*4
			if o+4 > uint64(len(bmi)) {
				break
			}
			palette[i] = color.RGBA{R: bmi[o+2], G: bmi[o+1], B: bmi[o], A: 255}
		}
	} else if comp == biBitfields {
		if len(bmi) < 52 {
			return nil
		}
	}
	var rMask, gMask, bMask uint32
	if comp == biBitfields {
		rMask = binary.LittleEndian.Uint32(bmi[40:44])
		gMask = binary.LittleEndian.Uint32(bmi[44:48])
		bMask = binary.LittleEndian.Uint32(bmi[48:52])
		if rMask == 0 && gMask == 0 && bMask == 0 {
			return nil
		}
	}
	nrows := len(bits) / stride
	if nrows > hh {
		nrows = hh
	}
	count := scans
	if count > nrows {
		count = nrows
	}
	if count > hh {
		count = hh
	}
	if count <= 0 {
		return nil
	}
	// GDI 参考渲染器在 GM_COMPATIBLE 下的行映射：向上位图把第 k 条存储行放到
	// bt + (cySrc - biHeight + ySrc) + k - iStartScan；向下位图从目标扫描区底部
	// 倒序放置。rclBounds.Left < 0 且非向下位图时参考实现整体下移一行。
	delta := int(cys) - hh + int(ys)
	if bl < 0 && !topDown {
		delta++
	}
	// xSrc 平移到逻辑列：dx ∈ [0, cxSrc) 且 sx = xSrc + dx ∈ [0, w)。
	dxStart := 0
	if xs < 0 {
		dxStart = int(-int64(xs))
	}
	dxEnd := int(int64(cxs))
	if int64(xs)+int64(dxEnd) > int64(w) {
		dxEnd = w - int(xs)
	}
	if dxStart >= dxEnd {
		return nil
	}
	pixel := func(k, sx int) color.RGBA {
		row := bits[k*stride:]
		switch bpp {
		case 24:
			o := sx * 3
			return color.RGBA{R: row[o+2], G: row[o+1], B: row[o], A: 255}
		case 32:
			o := sx * 4
			if comp == biBitfields {
				v := binary.LittleEndian.Uint32(row[o : o+4])
				return color.RGBA{R: maskChannel(v, rMask), G: maskChannel(v, gMask), B: maskChannel(v, bMask), A: 255}
			}
			return color.RGBA{R: row[o+2], G: row[o+1], B: row[o], A: 255}
		case 16:
			v := uint32(binary.LittleEndian.Uint16(row[sx*2 : sx*2+2]))
			if comp == biBitfields {
				return color.RGBA{R: maskChannel(v, rMask), G: maskChannel(v, gMask), B: maskChannel(v, bMask), A: 255}
			}
			return color.RGBA{R: uint8(uint32((v>>10)&0x1F) * 255 / 31), G: uint8(uint32((v>>5)&0x1F) * 255 / 31), B: uint8(uint32(v&0x1F) * 255 / 31), A: 255}
		}
		var idx int
		switch bpp {
		case 8:
			idx = int(row[sx])
		case 4:
			if sx%2 == 0 {
				idx = int(row[sx/2] >> 4)
			} else {
				idx = int(row[sx/2] & 0x0F)
			}
		case 2:
			idx = int(row[sx/4]>>uint(6-2*(sx%4))) & 3
		case 1:
			idx = int(row[sx/8]>>uint(7-sx%8)) & 1
		}
		if idx >= 0 && idx < len(palette) {
			return palette[idx]
		}
		return color.RGBA{A: 255}
	}
	rows := make([]dibScanRow, 0, count)
	for k := 0; k < count; k++ {
		var j int
		if topDown {
			if k < start {
				continue
			}
			j = delta + k - start
		} else {
			j = hh - 1 - start + delta - k
		}
		if j < 0 || j >= int(cys) {
			continue
		}
		pix := make([]color.RGBA, dxEnd-dxStart)
		for i := range pix {
			pix[i] = pixel(k, int(xs)+dxStart+i)
		}
		rows = append(rows, dibScanRow{X: bl + int32(dxStart), Y: bt + int32(j), Pix: pix})
	}
	return rows
}
