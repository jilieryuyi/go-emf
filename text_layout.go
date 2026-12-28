package emf

import "math"

// textDefaultStep 返回绘制单字符后推进的步长，与 drawStringRGBA 的
// 字格步进保持一致。
func textDefaultStep(fh float64) float64 {
	cellW := fh / 7
	if cellW < 1 {
		cellW = 1
	}
	return cellW * 6
}

// textLogicalHeight 返回 DC 当前字体的逻辑高度（缺省 12）。
func textLogicalHeight(dc *deviceContext) float64 {
	if dc != nil && dc.font != nil && dc.font.height != 0 {
		return math.Abs(float64(dc.font.height))
	}
	return 12
}

// emrTextAdvance 读取第 idx 个字符的 OutputDx 间距。ETO_PDY 置位时数组按
// (水平, 垂直) 成对存放。
func emrTextAdvance(dx []int32, idx int, pdy bool) (int32, int32, bool) {
	if pdy {
		if idx*2+1 >= len(dx) {
			return 0, 0, false
		}
		return dx[idx*2], dx[idx*2+1], true
	}
	if idx >= len(dx) {
		return 0, 0, false
	}
	return dx[idx], 0, true
}

// textLayout 保存逐字符偏移与整串推进量（单位由调用方缩放决定）。
type textLayout struct {
	xs   []float64
	ys   []float64
	endX float64
	endY float64
}

// textGlyphOffsets 计算每个 rune 相对起点的偏移与整串推进量。
// dxScale/dyScale 把 OutputDx 的逻辑单位换算到目标单位，defaultStep 是
// 无间距数据时每个字符的步进（同样已换算）。ETO_RTLREADING 置位时按镜像
// 布局反向排布。
func textGlyphOffsets(runes []rune, dx []int32, opts uint32, dxScale, dyScale, defaultStep float64) textLayout {
	n := len(runes)
	out := textLayout{
		xs: make([]float64, n),
		ys: make([]float64, n),
	}
	adv := make([]float64, n)
	pdy := opts&ETO_PDY != 0
	curY := 0.0
	for i := 0; i < n; i++ {
		out.ys[i] = curY
		if h, v, ok := emrTextAdvance(dx, i, pdy); ok {
			adv[i] = float64(h) * dxScale
			curY += float64(v) * dyScale
		} else {
			adv[i] = defaultStep
		}
	}
	cur := 0.0
	for i := 0; i < n; i++ {
		out.xs[i] = cur
		cur += adv[i]
	}
	out.endX = cur
	out.endY = curY
	if opts&ETO_RTLREADING != 0 {
		for i := 0; i < n; i++ {
			out.xs[i] = out.endX - out.xs[i] - adv[i]
		}
	}
	return out
}

// textAdvanceSum 汇总整个字符串的逻辑推进量，用于 TA_UPDATECP 更新当前点。
func textAdvanceSum(text string, dx []int32, opts uint32, fh float64) (float64, float64) {
	tl := textGlyphOffsets([]rune(text), dx, opts, 1, 1, textDefaultStep(fh))
	return tl.endX, tl.endY
}

// textLogicalToDeviceDelta 把逻辑偏移量换算到设备坐标增量。
func textLogicalToDeviceDelta(dc *deviceContext, dx, dy float64) (float64, float64) {
	ox, oy := dc.toDevice(0, 0)
	ax, ay := dc.toDevice(dx, dy)
	return ax - ox, ay - oy
}