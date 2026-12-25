package emf

import (
	"encoding/binary"
	"image/color"
	"math"
	"unicode/utf16"
)

func (e *EMF) playRecord(typ uint32, rec []byte) {
	if e.dev == nil {
		return
	}
	switch typ {
	case EMR_HEADER, EMR_EOF, EMR_COMMENT:
		return
	case EMR_SETMAPMODE:
		if len(rec) >= 12 {
			e.dc.mapMode = binary.LittleEndian.Uint32(rec[8:12])
		}
	case EMR_SETWINDOWEXTEX:
		if len(rec) >= 16 {
			e.dc.windowExt = readSizeL(rec, 8)
		}
	case EMR_SETWINDOWORGEX:
		if len(rec) >= 16 {
			e.dc.windowOrg = readPointL(rec, 8)
		}
	case EMR_SETVIEWPORTEXTEX:
		if len(rec) >= 16 {
			e.dc.viewExt = readSizeL(rec, 8)
		}
	case EMR_SETVIEWPORTORGEX:
		if len(rec) >= 16 {
			e.dc.viewOrg = readPointL(rec, 8)
		}
	case EMR_SCALEWINDOWEXTEX:
		if len(rec) >= 24 {
			xNum := int32(binary.LittleEndian.Uint32(rec[8:12]))
			xDenom := int32(binary.LittleEndian.Uint32(rec[12:16]))
			yNum := int32(binary.LittleEndian.Uint32(rec[16:20]))
			yDenom := int32(binary.LittleEndian.Uint32(rec[20:24]))
			if xDenom != 0 {
				e.dc.windowExt.CX = e.dc.windowExt.CX * xNum / xDenom
			}
			if yDenom != 0 {
				e.dc.windowExt.CY = e.dc.windowExt.CY * yNum / yDenom
			}
		}
	case EMR_SCALEVIEWPORTEXTEX:
		if len(rec) >= 24 {
			xNum := int32(binary.LittleEndian.Uint32(rec[8:12]))
			xDenom := int32(binary.LittleEndian.Uint32(rec[12:16]))
			yNum := int32(binary.LittleEndian.Uint32(rec[16:20]))
			yDenom := int32(binary.LittleEndian.Uint32(rec[20:24]))
			if xDenom != 0 {
				e.dc.viewExt.CX = e.dc.viewExt.CX * xNum / xDenom
			}
			if yDenom != 0 {
				e.dc.viewExt.CY = e.dc.viewExt.CY * yNum / yDenom
			}
		}
	case EMR_SETBKCOLOR:
		if len(rec) >= 12 {
			e.dc.bkColor = readColorRef(rec, 8)
		}
	case EMR_SETTEXTCOLOR:
		if len(rec) >= 12 {
			e.dc.textColor = readColorRef(rec, 8)
		}
	case EMR_SETBKMODE:
		if len(rec) >= 12 {
			e.dc.bkMode = binary.LittleEndian.Uint32(rec[8:12])
		}
	case EMR_SETPOLYFILLMODE:
		if len(rec) >= 12 {
			e.dc.polyFillMode = binary.LittleEndian.Uint32(rec[8:12])
		}
	case EMR_SETTEXTALIGN:
		if len(rec) >= 12 {
			e.dc.textAlign = binary.LittleEndian.Uint32(rec[8:12])
		}
	case EMR_SETROP2:
		if len(rec) >= 12 {
			e.dc.rop2 = binary.LittleEndian.Uint32(rec[8:12])
		}
	case EMR_SETSTRETCHBLTMODE:
		if len(rec) >= 12 {
			e.dc.stretchMode = binary.LittleEndian.Uint32(rec[8:12])
		}
	case EMR_SETARCDIRECTION:
		if len(rec) >= 12 {
			e.dc.arcDir = binary.LittleEndian.Uint32(rec[8:12])
		}
	case EMR_SETMITERLIMIT:
		if len(rec) >= 12 {
			e.dc.miterLimit = float64(math.Float32frombits(binary.LittleEndian.Uint32(rec[8:12])))
		}
	case EMR_SETWORLDTRANSFORM:
		if len(rec) >= 32 {
			e.dc.world = readXForm(rec, 8)
			e.dc.hasWorld = true
		}
	case EMR_MODIFYWORLDTRANSFORM:
		if len(rec) >= 36 {
			xf := readXForm(rec, 8)
			mode := binary.LittleEndian.Uint32(rec[32:36])
			e.applyModifyWorld(xf, mode)
		}
	case EMR_SAVEDC:
		e.dc.saveDC()
	case EMR_RESTOREDC:
		if len(rec) >= 12 {
			e.dc.restoreDC(int32(binary.LittleEndian.Uint32(rec[8:12])))
		}
	case EMR_INTERSECTCLIPRECT:
		if len(rec) >= 24 {
			r := readRectL(rec, 8)
			e.dc.clip = intersectRectL(e.dc.clip, &r)
		}
	case EMR_EXCLUDECLIPRECT:
		// Region-difference clip not fully modeled.
	case EMR_CREATEBRUSHINDIRECT:
		// MS-EMF EMR_CREATEBRUSHINDIRECT 定长 24：Type+Size+ihBrush+LogBrush(12)。
		// 旧条件 >=28 导致画刷未入库，随后 BITBLT/PATCOPY 无色（图例表头底色丢失）。
		if len(rec) >= 24 {
			ih := binary.LittleEndian.Uint32(rec[8:12])
			e.dc.objects[ih] = &brushObj{brush: LogBrush{
				Style: binary.LittleEndian.Uint32(rec[12:16]),
				Color: readColorRef(rec, 16),
				Hatch: binary.LittleEndian.Uint32(rec[20:24]),
			}}
		}
	case EMR_CREATEPEN:
		e.playCreatePen(rec)
	case EMR_EXTCREATEPEN:
		e.playExtCreatePen(rec)
	case EMR_CREATEDIBPATTERNBRUSHPT:
		// MS-EMF EMR_CREATEDIBPATTERNBRUSHPT：以嵌入 DIB 定义图案画刷；
		// 表1 camera 折线阴影用 8×8 1bpp 网点 + R2_MASKPEN，缺此记录则实心灰经二次 PATINVERT 变黑。
		e.playCreateDIBPatternBrushPT(rec)
	case EMR_EXTCREATEFONTINDIRECTW:
		e.playExtCreateFont(rec)
	case EMR_SELECTOBJECT:
		if len(rec) >= 12 {
			e.dc.selectObject(binary.LittleEndian.Uint32(rec[8:12]))
		}
	case EMR_DELETEOBJECT:
		if len(rec) >= 12 {
			delete(e.dc.objects, binary.LittleEndian.Uint32(rec[8:12]))
		}
	case EMR_MOVETOEX:
		if len(rec) >= 16 {
			e.dc.current = readPointL(rec, 8)
			if e.dc.inPath {
				e.dc.path.moveTo(e.dc.current)
			}
		}
	case EMR_LINETO:
		if len(rec) >= 16 {
			pt := readPointL(rec, 8)
			if e.dc.inPath {
				e.dc.path.lineTo(pt)
			} else {
				e.dev.strokePolyline([]PointL{e.dc.current, pt})
			}
			e.dc.current = pt
		}
	case EMR_BEGINPATH:
		e.dc.inPath = true
		e.dc.path.reset()
	case EMR_ENDPATH:
		e.dc.inPath = false
	case EMR_ABORTPATH:
		e.dc.path.reset()
		e.dc.inPath = false
	case EMR_CLOSEFIGURE:
		e.dc.path.closeFigure()
	case EMR_FILLPATH:
		e.dev.fillPath(&e.dc)
		e.dc.path.reset()
		e.dc.inPath = false
	case EMR_STROKEANDFILLPATH:
		e.dev.fillPath(&e.dc)
		e.dev.strokePath(&e.dc)
		e.dc.path.reset()
		e.dc.inPath = false
	case EMR_STROKEPATH:
		e.dev.strokePath(&e.dc)
		e.dc.path.reset()
		e.dc.inPath = false
	case EMR_RECTANGLE:
		if len(rec) >= 24 {
			r := readRectL(rec, 8)
			if e.dc.hasBrush() {
				e.dev.fillRect(r)
			}
			if e.dc.hasPen() {
				e.dev.strokeRect(r)
			}
		}
	case EMR_ELLIPSE:
		if len(rec) >= 24 {
			r := readRectL(rec, 8)
			if e.dc.hasBrush() {
				e.dev.fillEllipse(r)
			}
			if e.dc.hasPen() {
				e.dev.strokeEllipse(r)
			}
		}
	case EMR_ROUNDRECT:
		if len(rec) >= 32 {
			r := readRectL(rec, 8)
			c := readSizeL(rec, 24)
			if e.dc.hasBrush() {
				e.dev.fillRoundRect(r, c)
			}
			if e.dc.hasPen() {
				e.dev.strokeRoundRect(r, c)
			}
		}
	case EMR_ARC:
		e.playArc(rec, arcOpen)
	case EMR_CHORD:
		e.playArc(rec, arcChord)
	case EMR_PIE:
		e.playArc(rec, arcPie)
	case EMR_ARCTO:
		e.playArcTo(rec)
	case EMR_ANGLEARC:
		e.playAngleArc(rec)
	case EMR_POLYGON:
		e.playPolyL(rec, true)
	case EMR_POLYLINE:
		e.playPolyL(rec, false)
	case EMR_POLYBEZIER:
		e.playPolyBezierL(rec, false)
	case EMR_POLYBEZIERTO:
		e.playPolyBezierL(rec, true)
	case EMR_POLYLINETO:
		e.playPolyLineToL(rec)
	case EMR_POLYPOLYGON:
		e.playPolyPolyL(rec, true)
	case EMR_POLYPOLYLINE:
		e.playPolyPolyL(rec, false)
	case EMR_POLYGON16, EMR_POLYLINE16, EMR_POLYBEZIER16, EMR_POLYBEZIERTO16, EMR_POLYLINETO16:
		e.playPoly16(rec, typ)
	case EMR_POLYPOLYGON16, EMR_POLYPOLYLINE16:
		e.playPolyPoly16(rec, typ == EMR_POLYPOLYGON16)
	case EMR_STRETCHDIBITS, EMR_SETDIBITSTODEVICE, EMR_STRETCHBLT:
		e.playStretchDIB(rec)
	case EMR_BITBLT:
		// MS-EMF EMR_BITBLT：无源 DIB 时按画刷+ROP 做 PatBlt（图例 camera 表头底色/边框）。
		e.playBitBlt(rec)
	case EMR_EXTTEXTOUTW, EMR_EXTTEXTOUTA:
		e.playExtTextOut(rec, typ == EMR_EXTTEXTOUTW)
	case EMR_SETPIXELV:
		if len(rec) >= 20 {
			pt := readPointL(rec, 8)
			col := readColorRef(rec, 16)
			x, y := e.dc.toDevicePoint(pt)
			e.dev.drawPixel(x, y, col)
		}
	}
}

func (e *EMF) playCreateDIBPatternBrushPT(rec []byte) {
	// EMR_CREATEDIBPATTERNBRUSHPT：Type+Size+ihBrush+Usage+offBmi+cbBmi+offBits+cbBits (+DIB)。
	if len(rec) < 32 {
		return
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	offBmi := int(binary.LittleEndian.Uint32(rec[16:20]))
	cbBmi := int(binary.LittleEndian.Uint32(rec[20:24]))
	offBits := int(binary.LittleEndian.Uint32(rec[24:28]))
	cbBits := int(binary.LittleEndian.Uint32(rec[28:32]))
	if offBmi <= 0 || cbBmi <= 0 || offBmi+cbBmi > len(rec) {
		return
	}
	bmi := rec[offBmi : offBmi+cbBmi]
	var bits []byte
	if offBits > 0 && cbBits > 0 && offBits+cbBits <= len(rec) {
		bits = rec[offBits : offBits+cbBits]
	}
	img := dibToImage(bmi, bits)
	if img == nil {
		return
	}
	e.dc.objects[ih] = &brushObj{
		brush:   LogBrush{Style: BS_DIBPATTERNPT},
		pattern: img,
	}
}

func (e *EMF) playCreatePen(rec []byte) {
	// EMR_CREATEPEN: ihPen, LogPen{Style, Width(PointL), ColorRef}
	if len(rec) < 28 {
		return
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	style := binary.LittleEndian.Uint32(rec[12:16])
	width := float64(int32(binary.LittleEndian.Uint32(rec[16:20]))) // Width.X
	if width < 1 {
		width = 1
	}
	e.dc.objects[ih] = &penObj{
		width: width,
		color: readColorRef(rec, 24),
		style: style,
	}
}

func (e *EMF) playExtCreatePen(rec []byte) {
	// After ihPen(4)+offBmi+cbBmi+offBits+cbBits (16), elp starts at offset 28.
	if len(rec) < 44 {
		return
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	style := binary.LittleEndian.Uint32(rec[28:32])
	width := float64(binary.LittleEndian.Uint32(rec[32:36]))
	if width < 1 {
		width = 1
	}
	color := readColorRef(rec, 40)
	e.dc.objects[ih] = &penObj{width: width, color: color, style: style}
}

func (e *EMF) playExtCreateFont(rec []byte) {
	// EMR_EXTCREATEFONTINDIRECTW: ihFonts + LOGFONTW (92 bytes minimum)
	if len(rec) < 12+92 {
		return
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	base := 12
	height := int32(binary.LittleEndian.Uint32(rec[base:]))
	weight := int32(binary.LittleEndian.Uint32(rec[base+16:]))
	italic := rec[base+20]
	faceOff := base + 28
	u := make([]uint16, 0, 32)
	for i := 0; i < 32 && faceOff+i*2+1 < len(rec); i++ {
		ch := binary.LittleEndian.Uint16(rec[faceOff+i*2:])
		if ch == 0 {
			break
		}
		u = append(u, ch)
	}
	e.dc.objects[ih] = &fontObj{
		height: height,
		weight: weight,
		italic: italic,
		face:   string(utf16.Decode(u)),
	}
}

func (e *EMF) playArc(rec []byte, kind int) {
	if len(rec) < 40 {
		return
	}
	box := readRectL(rec, 8)
	start := readPointL(rec, 24)
	end := readPointL(rec, 32)
	e.dev.drawArc(box, start, end, kind)
}

func (e *EMF) playArcTo(rec []byte) {
	if len(rec) < 40 {
		return
	}
	box := readRectL(rec, 8)
	start := readPointL(rec, 24)
	end := readPointL(rec, 32)
	if e.dc.inPath {
		// Approximate: line to start then arc as lines in path.
		e.dc.path.lineTo(start)
		pts := sampleArcPoints(box, start, end, e.dc.arcDir)
		for _, p := range pts[1:] {
			e.dc.path.lineTo(p)
		}
	} else {
		e.dev.strokePolyline([]PointL{e.dc.current, start})
		e.dev.drawArc(box, start, end, arcOpen)
	}
	e.dc.current = end
}

func (e *EMF) playAngleArc(rec []byte) {
	// Center PointL, Radius DWORD, StartAngle FLOAT, SweepAngle FLOAT
	if len(rec) < 28 {
		return
	}
	c := readPointL(rec, 8)
	radius := float64(binary.LittleEndian.Uint32(rec[16:20]))
	startDeg := float64(math.Float32frombits(binary.LittleEndian.Uint32(rec[20:24])))
	sweepDeg := float64(math.Float32frombits(binary.LittleEndian.Uint32(rec[24:28])))
	box := RectL{
		Left:   c.X - int32(radius),
		Top:    c.Y - int32(radius),
		Right:  c.X + int32(radius),
		Bottom: c.Y + int32(radius),
	}
	startRad := startDeg * math.Pi / 180
	endRad := (startDeg + sweepDeg) * math.Pi / 180
	start := PointL{X: c.X + int32(radius*math.Cos(startRad)), Y: c.Y + int32(radius*math.Sin(startRad))}
	end := PointL{X: c.X + int32(radius*math.Cos(endRad)), Y: c.Y + int32(radius*math.Sin(endRad))}
	if e.dc.inPath {
		e.dc.path.lineTo(start)
		pts := sampleArcPoints(box, start, end, e.dc.arcDir)
		for _, p := range pts[1:] {
			e.dc.path.lineTo(p)
		}
	} else {
		e.dev.strokePolyline([]PointL{e.dc.current, start})
		e.dev.drawArc(box, start, end, arcOpen)
	}
	e.dc.current = end
}

func sampleArcPoints(box RectL, start, end PointL, arcDir uint32) []PointL {
	cx := float64(box.Left+box.Right) / 2
	cy := float64(box.Top+box.Bottom) / 2
	rx := math.Abs(float64(box.Right-box.Left)) / 2
	ry := math.Abs(float64(box.Bottom-box.Top)) / 2
	if rx < 1 {
		rx = 1
	}
	if ry < 1 {
		ry = 1
	}
	a0 := math.Atan2((float64(start.Y)-cy)/ry, (float64(start.X)-cx)/rx)
	a1 := math.Atan2((float64(end.Y)-cy)/ry, (float64(end.X)-cx)/rx)
	var delta float64
	if arcDir == 2 { // clockwise
		delta = a0 - a1
		for delta <= 0 {
			delta += 2 * math.Pi
		}
		steps := int(delta/(math.Pi/24)) + 1
		out := make([]PointL, 0, steps+1)
		for i := 0; i <= steps; i++ {
			t := a0 - delta*float64(i)/float64(steps)
			out = append(out, PointL{X: int32(cx + rx*math.Cos(t)), Y: int32(cy + ry*math.Sin(t))})
		}
		return out
	}
	delta = a1 - a0
	for delta <= 0 {
		delta += 2 * math.Pi
	}
	steps := int(delta/(math.Pi/24)) + 1
	out := make([]PointL, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := a0 + delta*float64(i)/float64(steps)
		out = append(out, PointL{X: int32(cx + rx*math.Cos(t)), Y: int32(cy + ry*math.Sin(t))})
	}
	return out
}

func (e *EMF) playPolyBezierL(rec []byte, relative bool) {
	if len(rec) < 28 {
		return
	}
	n := int(binary.LittleEndian.Uint32(rec[24:28]))
	base := 28
	if base+n*8 > len(rec) || n < 4 {
		return
	}
	pts := readPointsL(rec, base, n)
	if relative {
		all := make([]PointL, 0, len(pts)+1)
		all = append(all, e.dc.current)
		all = append(all, pts...)
		pts = all
	}
	if e.dc.inPath {
		if !relative && len(pts) > 0 {
			e.dc.path.moveTo(pts[0])
		}
		for i := 1; i+2 < len(pts); i += 3 {
			e.dc.path.curveTo(pts[i], pts[i+1], pts[i+2])
			e.dc.current = pts[i+2]
		}
		return
	}
	e.dev.strokeBezier(pts)
	if len(pts) > 0 {
		e.dc.current = pts[len(pts)-1]
	}
}

func (e *EMF) playPolyLineToL(rec []byte) {
	if len(rec) < 28 {
		return
	}
	n := int(binary.LittleEndian.Uint32(rec[24:28]))
	base := 28
	if base+n*8 > len(rec) || n < 1 {
		return
	}
	pts := readPointsL(rec, base, n)
	if e.dc.inPath {
		for _, p := range pts {
			e.dc.path.lineTo(p)
		}
	} else {
		line := make([]PointL, 0, len(pts)+1)
		line = append(line, e.dc.current)
		line = append(line, pts...)
		e.dev.strokePolyline(line)
	}
	e.dc.current = pts[len(pts)-1]
}

func (e *EMF) playPolyL(rec []byte, fill bool) {
	if len(rec) < 28 {
		return
	}
	n := int(binary.LittleEndian.Uint32(rec[24:28]))
	base := 28
	if base+n*8 > len(rec) {
		return
	}
	pts := readPointsL(rec, base, n)
	if fill {
		if e.dc.hasBrush() {
			e.dev.fillPolygon(pts)
		}
		if e.dc.hasPen() {
			e.dev.strokePolyline(pts)
			if len(pts) > 1 {
				e.dev.strokePolyline([]PointL{pts[len(pts)-1], pts[0]})
			}
		}
	} else {
		e.dev.strokePolyline(pts)
	}
}

func (e *EMF) playPolyPolyL(rec []byte, fill bool) {
	if len(rec) < 32 {
		return
	}
	nPolys := int(binary.LittleEndian.Uint32(rec[24:28]))
	nPts := int(binary.LittleEndian.Uint32(rec[28:32]))
	off := 32 + nPolys*4
	if off+nPts*8 > len(rec) {
		return
	}
	counts := make([]int, nPolys)
	for i := 0; i < nPolys; i++ {
		counts[i] = int(binary.LittleEndian.Uint32(rec[32+i*4:]))
	}
	all := readPointsL(rec, off, nPts)
	idx := 0
	for _, c := range counts {
		if idx+c > len(all) {
			break
		}
		chunk := all[idx : idx+c]
		if fill {
			if e.dc.hasBrush() {
				e.dev.fillPolygon(chunk)
			}
			if e.dc.hasPen() && len(chunk) > 1 {
				e.dev.strokePolyline(chunk)
				e.dev.strokePolyline([]PointL{chunk[len(chunk)-1], chunk[0]})
			}
		} else {
			e.dev.strokePolyline(chunk)
		}
		idx += c
	}
}

func (e *EMF) playPoly16(rec []byte, typ uint32) {
	if len(rec) < 28 {
		return
	}
	n := int(binary.LittleEndian.Uint32(rec[24:28]))
	base := 28
	if base+n*4 > len(rec) {
		return
	}
	pts := readPoints16(rec, base, n)
	switch typ {
	case EMR_POLYBEZIERTO16:
		e.playBezierPts(pts, true)
	case EMR_POLYBEZIER16:
		e.playBezierPts(pts, false)
	case EMR_POLYLINETO16:
		if e.dc.inPath {
			for _, p := range pts {
				e.dc.path.lineTo(p)
			}
		} else if len(pts) > 0 {
			line := append([]PointL{e.dc.current}, pts...)
			e.dev.strokePolyline(line)
		}
		if len(pts) > 0 {
			e.dc.current = pts[len(pts)-1]
		}
	case EMR_POLYGON16:
		if e.dc.hasBrush() {
			e.dev.fillPolygon(pts)
		}
		if e.dc.hasPen() && len(pts) > 1 {
			e.dev.strokePolyline(pts)
			e.dev.strokePolyline([]PointL{pts[len(pts)-1], pts[0]})
		}
	default: // POLYLINE16
		e.dev.strokePolyline(pts)
	}
}

func (e *EMF) playBezierPts(pts []PointL, relative bool) {
	if relative {
		all := make([]PointL, 0, len(pts)+1)
		all = append(all, e.dc.current)
		all = append(all, pts...)
		pts = all
	}
	if len(pts) < 4 {
		return
	}
	if e.dc.inPath {
		if !relative {
			e.dc.path.moveTo(pts[0])
		}
		for i := 1; i+2 < len(pts); i += 3 {
			e.dc.path.curveTo(pts[i], pts[i+1], pts[i+2])
			e.dc.current = pts[i+2]
		}
		return
	}
	e.dev.strokeBezier(pts)
	e.dc.current = pts[len(pts)-1]
}

func (e *EMF) playPolyPoly16(rec []byte, fill bool) {
	if len(rec) < 32 {
		return
	}
	nPolys := int(binary.LittleEndian.Uint32(rec[24:28]))
	nPts := int(binary.LittleEndian.Uint32(rec[28:32]))
	off := 32 + nPolys*4
	if off+nPts*4 > len(rec) {
		return
	}
	counts := make([]int, nPolys)
	for i := 0; i < nPolys; i++ {
		counts[i] = int(binary.LittleEndian.Uint32(rec[32+i*4:]))
	}
	all := readPoints16(rec, off, nPts)
	idx := 0
	for _, c := range counts {
		if idx+c > len(all) {
			break
		}
		chunk := all[idx : idx+c]
		if fill {
			if e.dc.hasBrush() {
				e.dev.fillPolygon(chunk)
			}
			if e.dc.hasPen() && len(chunk) > 1 {
				e.dev.strokePolyline(chunk)
				e.dev.strokePolyline([]PointL{chunk[len(chunk)-1], chunk[0]})
			}
		} else {
			e.dev.strokePolyline(chunk)
		}
		idx += c
	}
}

func (e *EMF) playStretchDIB(rec []byte) {
	img := extractRecordDIB(rec)
	if img == nil {
		return
	}
	if len(rec) < 88 {
		return
	}
	dest := readPointL(rec, 24)
	destSize := readSizeL(rec, 80)
	e.dev.drawDIB(dest, destSize, img)
}

// playBitBlt 回放 MS-EMF EMR_BITBLT。
// 无源位图（cbBitsSrc=0）时等价 GDI PatBlt：用当前画刷按 ROP 铺 dest 矩形。
// 本仓库图例 sheet camera（image9.emf）表头 theme 底色与 1px 边框均为此路径；
// 旧实现走 extractRecordDIB 失败即跳过，导致「25」缺背景、缺左/上框。
func (e *EMF) playBitBlt(rec []byte) {
	if len(rec) < 100 {
		return
	}
	xDest := int32(binary.LittleEndian.Uint32(rec[24:28]))
	yDest := int32(binary.LittleEndian.Uint32(rec[28:32]))
	cx := int32(binary.LittleEndian.Uint32(rec[32:36]))
	cy := int32(binary.LittleEndian.Uint32(rec[36:40]))
	rop := binary.LittleEndian.Uint32(rec[40:44])
	offBits := int(binary.LittleEndian.Uint32(rec[92:96]))
	cbBits := int(binary.LittleEndian.Uint32(rec[96:100]))
	if cbBits > 0 && offBits > 0 {
		if img := extractRecordDIB(rec); img != nil {
			e.dev.drawDIB(PointL{X: xDest, Y: yDest}, SizeL{CX: cx, CY: cy}, img)
		}
		return
	}
	e.playPatBlt(xDest, yDest, cx, cy, rop)
}

// Ternary ROP（MS-EMF / GDI）：仅模式+目标、无需源位图的常用码。
const (
	ropBLACKNESS = 0x00000042
	ropPATCOPY   = 0x00F00021
	ropPATINVERT = 0x005A0049
	ropDSTINVERT = 0x00550009
	ropWHITENESS = 0x00FF0062
	ropD         = 0x00AA0029 // 目标不变（NOP）
)

func (e *EMF) playPatBlt(xDest, yDest, cx, cy int32, rop uint32) {
	if cx == 0 || cy == 0 {
		return
	}
	// 规范化负宽高（GDI 允许）。
	l, t, r, b := xDest, yDest, xDest+cx, yDest+cy
	if r < l {
		l, r = r, l
	}
	if b < t {
		t, b = b, t
	}
	rect := RectL{Left: l, Top: t, Right: r, Bottom: b}
	switch rop {
	case ropD:
		return
	case ropBLACKNESS:
		e.dev.fillRectSolid(rect, color.RGBA{A: 255})
	case ropWHITENESS:
		e.dev.fillRectSolid(rect, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	case ropDSTINVERT:
		e.dev.invertRect(rect)
	case ropPATINVERT:
		if e.dc.hasBrush() {
			e.dev.xorRect(rect, e.dc.brushColor())
		}
	case ropPATCOPY:
		fallthrough
	default:
		// 无源时其它 ROP 退化为画刷覆盖（与 Excel camera 边框/底色一致）。
		if e.dc.hasBrush() {
			e.dev.fillRect(rect)
		}
	}
}

func (e *EMF) playExtTextOut(rec []byte, wide bool) {
	if len(rec) < 56 {
		return
	}
	ref := readPointL(rec, 36)
	nChars := int(binary.LittleEndian.Uint32(rec[44:48]))
	offString := int(binary.LittleEndian.Uint32(rec[48:52]))
	if offString <= 0 || offString >= len(rec) || nChars <= 0 {
		return
	}
	var text string
	if wide {
		u := make([]uint16, 0, nChars)
		for i := 0; i < nChars && offString+i*2+1 < len(rec); i++ {
			u = append(u, binary.LittleEndian.Uint16(rec[offString+i*2:]))
		}
		text = string(utf16.Decode(u))
	} else {
		end := offString + nChars
		if end > len(rec) {
			end = len(rec)
		}
		text = string(rec[offString:end])
	}
	x, y := e.dc.toDevicePoint(ref)
	if e.dc.textAlign&TA_UPDATECP != 0 {
		x, y = e.dc.toDevicePoint(e.dc.current)
	}
	e.dev.drawText(x, y, text, &e.dc)
}
