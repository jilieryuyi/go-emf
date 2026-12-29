package emf

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"math"
	"unicode/utf16"
)

// playRecord dispatches one record. Unsupported records consult the
// UnsupportedPolicy; structural problems in strict mode return ParseError.
func (e *EMF) playRecord(typ uint32, rec []byte) error {
	lim := e.opts.Limits.normalized()
	switch typ {
	case EMR_HEADER, EMR_EOF:
		return nil
	case EMR_COMMENT:
		return e.playComment(rec)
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
		if len(rec) < 12 {
			if e.opts.Strict {
				return malformed(ErrTruncated, e.off, e.idx, EMR_SETARCDIRECTION, "SETARCDIRECTION record truncated")
			}
			e.addDiagnostic(EMR_SETARCDIRECTION, "SETARCDIRECTION record truncated")
			break
		}
		dir := binary.LittleEndian.Uint32(rec[8:12])
		if dir != AD_COUNTERCLOCKWISE && dir != AD_CLOCKWISE {
			if e.opts.Strict {
				return malformed(ErrInvalidEMF, e.off, e.idx, EMR_SETARCDIRECTION, "invalid ArcDirection")
			}
			e.addDiagnostic(EMR_SETARCDIRECTION, "invalid ArcDirection")
			break
		}
		e.dc.arcDir = dir
	case EMR_SETMITERLIMIT:
		if len(rec) >= 12 {
			e.dc.miterLimit = float64(math.Float32frombits(binary.LittleEndian.Uint32(rec[8:12])))
		}
	case EMR_SETMAPPERFLAGS:
		if len(rec) >= 12 {
			e.dc.mapperFlags = binary.LittleEndian.Uint32(rec[8:12])
		}
	case EMR_SETCOLORADJUSTMENT:
		return e.playSetColorAdjustment(rec)
	case EMR_SETBRUSHORGEX:
		if len(rec) >= 16 {
			e.dc.brushOrg = readPointL(rec, 8)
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
			e.dc.clip = intersectRegionRect(e.dc.clip, r)
		}
	case EMR_EXCLUDECLIPRECT:
		if len(rec) >= 24 {
			r := readRectL(rec, 8)
			e.dc.clip = excludeClipRect(e.dc.clip, r)
		}
	case EMR_OFFSETCLIPRGN:
		if len(rec) >= 16 {
			off := readPointL(rec, 8)
			if e.dc.clip != nil {
				shifted := &regionObj{}
				for _, r := range e.dc.clip.rects {
					shifted.rects = append(shifted.rects, RectL{
						Left: r.Left + off.X, Top: r.Top + off.Y,
						Right: r.Right + off.X, Bottom: r.Bottom + off.Y,
					})
				}
				e.dc.clip = shifted
			}
		}
	case EMR_SETMETARGN:
		// Metaregion is not modeled; keep the current clip.
	case EMR_SELECTCLIPPATH:
		if len(rec) >= 12 {
			e.playSelectClipPath(binary.LittleEndian.Uint32(rec[8:12]))
		}
	case EMR_EXTSELECTCLIPRGN:
		e.playExtSelectClipRgn(rec)
	case EMR_CREATEBRUSHINDIRECT:
		if len(rec) >= 24 {
			ih := binary.LittleEndian.Uint32(rec[8:12])
			if err := e.dc.createObject(ih, &brushObj{brush: LogBrush{
				Style: binary.LittleEndian.Uint32(rec[12:16]),
				Color: readColorRef(rec, 16),
				Hatch: binary.LittleEndian.Uint32(rec[20:24]),
			}}, lim.MaxObjects); err != nil {
				return e.limitError(typ, "MaxObjects exceeded")
			}
		}
	case EMR_CREATEPEN:
		if err := e.playCreatePen(rec, lim.MaxObjects); err != nil {
			return e.limitError(typ, "MaxObjects exceeded")
		}
	case EMR_EXTCREATEPEN:
		if err := e.playExtCreatePen(rec, lim.MaxObjects); err != nil {
			if errors.Is(err, ErrResourceLimit) {
				return e.limitError(typ, "MaxObjects exceeded")
			}
			return err
		}
	case EMR_CREATEDIBPATTERNBRUSHPT:
		if err := e.playCreateDIBPatternBrushPT(rec, lim.MaxObjects); err != nil {
			return e.limitError(typ, "MaxObjects exceeded")
		}
	case EMR_CREATEMONOBRUSH:
		if err := e.playCreateMonoBrush(rec, lim.MaxObjects); err != nil {
			return e.limitError(typ, "MaxObjects exceeded")
		}
	case EMR_EXTCREATEFONTINDIRECTW:
		return e.playExtCreateFont(rec, lim)
	case EMR_SELECTOBJECT:
		if len(rec) >= 12 {
			e.dc.selectObject(binary.LittleEndian.Uint32(rec[8:12]))
		}
	case EMR_DELETEOBJECT:
		if len(rec) >= 12 {
			e.dc.deleteObject(binary.LittleEndian.Uint32(rec[8:12]))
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
	case EMR_FLATTENPATH:
		e.playFlattenPath()
	case EMR_WIDENPATH:
		e.playWidenPath()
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
		return e.playArc(rec, arcOpen)
	case EMR_CHORD:
		return e.playArc(rec, arcChord)
	case EMR_PIE:
		return e.playArc(rec, arcPie)
	case EMR_ARCTO:
		return e.playArcTo(rec)
	case EMR_ANGLEARC:
		return e.playAngleArc(rec)
	case EMR_POLYGON:
		return e.playPolyL(rec, true)
	case EMR_POLYLINE:
		return e.playPolyL(rec, false)
	case EMR_POLYBEZIER:
		return e.playPolyBezierL(rec, false)
	case EMR_POLYBEZIERTO:
		return e.playPolyBezierL(rec, true)
	case EMR_POLYLINETO:
		return e.playPolyLineToL(rec)
	case EMR_POLYPOLYGON:
		return e.playPolyPolyL(rec, true)
	case EMR_POLYPOLYLINE:
		return e.playPolyPolyL(rec, false)
	case EMR_POLYGON16, EMR_POLYLINE16, EMR_POLYBEZIER16, EMR_POLYBEZIERTO16, EMR_POLYLINETO16:
		return e.playPoly16(rec, typ)
	case EMR_POLYPOLYGON16, EMR_POLYPOLYLINE16:
		return e.playPolyPoly16(rec, typ == EMR_POLYPOLYGON16)
	case EMR_POLYDRAW:
		return e.playPolyDraw(rec, false)
	case EMR_POLYDRAW16:
		return e.playPolyDraw(rec, true)
	case EMR_STRETCHDIBITS, EMR_SETDIBITSTODEVICE, EMR_STRETCHBLT, EMR_BITBLT,
		EMR_MASKBLT, EMR_ALPHABLEND, EMR_TRANSPARENTBLT:
		e.playBitmapRecord(typ, rec)
	case EMR_PLGBLT:
		e.playPlgBlt(rec)
	case EMR_EXTTEXTOUTW, EMR_EXTTEXTOUTA:
		e.playExtTextOut(rec, typ == EMR_EXTTEXTOUTW)
	case EMR_POLYTEXTOUTA, EMR_POLYTEXTOUTW:
		e.playPolyTextOut(rec, typ == EMR_POLYTEXTOUTW)
	case EMR_SMALLTEXTOUT:
		e.playSmallTextOut(rec)
	case EMR_SETPIXELV:
		if len(rec) >= 20 {
			pt := readPointL(rec, 8)
			col := readColorRef(rec, 16)
			x, y := e.dc.toDevicePoint(pt)
			e.dev.drawPixel(x, y, col)
		}
	case EMR_EXTFLOODFILL:
		return e.playExtFloodFill(rec)
	case EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN:
		e.playRegionOp(typ, rec)
	case EMR_CREATEPALETTE:
		if len(rec) >= 24 {
			ih := binary.LittleEndian.Uint32(rec[8:12])
			if err := e.dc.createObject(ih, &paletteObj{}, lim.MaxObjects); err != nil {
				return e.limitError(typ, "MaxObjects exceeded")
			}
		}
	case EMR_SELECTPALETTE:
		if len(rec) >= 12 {
			e.dc.selectObject(binary.LittleEndian.Uint32(rec[8:12]))
		}
	case EMR_SETPALETTEENTRIES:
		e.playSetPaletteEntries(rec)
	case EMR_RESIZEPALETTE:
		if len(rec) >= 16 {
			e.playResizePalette(rec)
		}
	case EMR_REALIZEPALETTE:
		// Palette realization only maps logical to system palette; no-op.
	case EMR_COLORCORRECTPALETTE:
		// Color correction ignored (no ICM); structurally accepted.
	case EMR_SETLAYOUT:
		if len(rec) >= 12 {
			e.dc.layout = binary.LittleEndian.Uint32(rec[8:12])
		}
	case EMR_SETTEXTJUSTIFICATION:
		if len(rec) >= 16 {
			e.dc.textJustification = binary.LittleEndian.Uint32(rec[12:16])
		}
	case EMR_SETICMMODE:
		if len(rec) >= 12 {
			e.dc.icmMode = binary.LittleEndian.Uint32(rec[8:12])
		}
	case EMR_CREATECOLORSPACE, EMR_CREATECOLORSPACEW:
		if len(rec) >= 20 {
			ih := binary.LittleEndian.Uint32(rec[8:12])
			if err := e.dc.createObject(ih, &colorSpaceObj{kind: typ}, lim.MaxObjects); err != nil {
				return e.limitError(typ, "MaxObjects exceeded")
			}
		}
	case EMR_SETCOLORSPACE:
		if len(rec) >= 12 {
			e.dc.selectObject(binary.LittleEndian.Uint32(rec[8:12]))
		}
	case EMR_DELETECOLORSPACE:
		if len(rec) >= 12 {
			e.dc.deleteObject(binary.LittleEndian.Uint32(rec[8:12]))
		}
	case EMR_GRADIENTFILL:
		e.playGradientFill(rec)
	case EMR_NAMEDESCAPE, EMR_DRAWESCAPE, EMR_EXTESCAPE:
		// Printer escapes have no rendering effect; structurally accepted.
	case EMR_GLSRECORD, EMR_GLSBOUNDEDRECORD, EMR_PIXELFORMAT:
		// OpenGL / pixel format negotiation; accepted structurally.
	case EMR_FORCEUFIMAPPING, EMR_SETLINKEDUFIS, EMR_COLORMATCHTOTARGETW,
		EMR_SETICMPROFILEA, EMR_SETICMPROFILEW:
		// Font linking / color matching; accepted structurally.
	default:
		return e.unsupported(typ)
	}
	return nil
}

func (e *EMF) limitError(typ uint32, msg string) error {
	if !e.opts.Strict {
		return nil
	}
	return malformed(ErrResourceLimit, e.off, e.idx, typ, msg)
}

// playSetColorAdjustment parses the fixed 32-byte EMR_SETCOLORADJUSTMENT record
// (MS-EMF §2.3.11.13). Malformed sizes leave the current adjustment untouched.
// Numeric fields use SHOULD-level ranges in §2.2.2 and are preserved as received.
func (e *EMF) playSetColorAdjustment(rec []byte) error {
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(EMR_SETCOLORADJUSTMENT, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, EMR_SETCOLORADJUSTMENT, msg)
	}
	if len(rec) < 32 {
		return fail(ErrTruncated, "SETCOLORADJUSTMENT record truncated")
	}
	if len(rec) != 32 {
		return fail(ErrInvalidEMF, "invalid SETCOLORADJUSTMENT record size")
	}
	adj := readColorAdjustment(rec, 8)
	if adj.Size != 0x0018 {
		return fail(ErrInvalidEMF, "invalid ColorAdjustment size")
	}
	e.dc.colorAdjustment = adj
	return nil
}

func readColorAdjustment(b []byte, off int) ColorAdjustment {
	u16 := func(at int) uint16 { return binary.LittleEndian.Uint16(b[off+at:]) }
	return ColorAdjustment{
		Size:            u16(0),
		Values:          u16(2),
		IlluminantIndex: u16(4),
		RedGamma:        u16(6),
		GreenGamma:      u16(8),
		BlueGamma:       u16(10),
		ReferenceBlack:  u16(12),
		ReferenceWhite:  u16(14),
		Contrast:        int16(u16(16)),
		Brightness:      int16(u16(18)),
		Colorfulness:    int16(u16(20)),
		RedGreenTint:    int16(u16(22)),
	}
}

// rasterFloodFillDevice is implemented only by devices that can determine a
// connected area of their output pixels. DrawPixel alone cannot represent it.
type rasterFloodFillDevice interface {
	floodFill(start PointL, areaColor ColorRef, mode uint32)
}

// playExtFloodFill validates and dispatches EMR_EXTFLOODFILL (MS-EMF §2.3.5.6).
// Color selects the area with FloodFillMode; painting uses the current brush.
func (e *EMF) playExtFloodFill(rec []byte) error {
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(EMR_EXTFLOODFILL, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, EMR_EXTFLOODFILL, msg)
	}
	if len(rec) < 24 {
		return fail(ErrTruncated, "EXTFLOODFILL record truncated")
	}
	mode := binary.LittleEndian.Uint32(rec[20:24])
	if mode != FLOODFILLBORDER && mode != FLOODFILLSURFACE {
		return fail(ErrInvalidEMF, "invalid FloodFillMode")
	}
	dev, ok := e.dev.(rasterFloodFillDevice)
	if !ok {
		return e.unsupported(EMR_EXTFLOODFILL)
	}
	dev.floodFill(readPointL(rec, 16), readColorRef(rec, 8), mode)
	return nil
}

// playComment handles EMR_COMMENT records: EMF+ payloads and plain comments.
func (e *EMF) playComment(rec []byte) error {
	if len(rec) < 16 {
		return nil
	}
	dataSize := uint64(binary.LittleEndian.Uint32(rec[8:12]))
	payload := rec[12:]
	if dataSize > uint64(len(payload)) {
		dataSize = uint64(len(payload))
	}
	if dataSize < 4 {
		return nil
	}
	if binary.LittleEndian.Uint32(payload[:4]) == emfPlusCommentID {
		return e.playEMFPlus(payload[:dataSize])
	}
	return nil
}

// excludeClipRect removes r from the clip region (which becomes a set of
// rectangles surrounding r).
func excludeClipRect(clip *regionObj, r RectL) *regionObj {
	if clip == nil {
		return nil
	}
	out := &regionObj{}
	for _, c := range clip.rects {
		ir := intersectRect(&c, &r)
		if ir.Empty() {
			out.rects = append(out.rects, c)
			continue
		}
		if ir.Top > c.Top {
			out.rects = append(out.rects, RectL{Left: c.Left, Top: c.Top, Right: c.Right, Bottom: ir.Top})
		}
		if ir.Bottom < c.Bottom {
			out.rects = append(out.rects, RectL{Left: c.Left, Top: ir.Bottom, Right: c.Right, Bottom: c.Bottom})
		}
		if ir.Left > c.Left {
			out.rects = append(out.rects, RectL{Left: c.Left, Top: ir.Top, Right: ir.Left, Bottom: ir.Bottom})
		}
		if ir.Right < c.Right {
			out.rects = append(out.rects, RectL{Left: ir.Right, Top: ir.Top, Right: c.Right, Bottom: ir.Bottom})
		}
	}
	return out
}

// pathRegionRects approximates the current path as clipping rectangles.
func (e *EMF) pathRegionRects() *regionObj {
	out := &regionObj{}
	for _, poly := range e.dc.path.polygons() {
		r := RectL{Left: poly[0].X, Top: poly[0].Y, Right: poly[0].X, Bottom: poly[0].Y}
		for _, p := range poly[1:] {
			if p.X < r.Left {
				r.Left = p.X
			}
			if p.Y < r.Top {
				r.Top = p.Y
			}
			if p.X > r.Right {
				r.Right = p.X
			}
			if p.Y > r.Bottom {
				r.Bottom = p.Y
			}
		}
		if !r.Empty() {
			out.rects = append(out.rects, r)
		}
	}
	return out
}

func combineRegion(a, b *regionObj, mode uint32) *regionObj {
	if a == nil {
		a = &regionObj{}
	}
	if b == nil {
		b = &regionObj{}
	}
	switch RegionCombineMode(mode) {
	case RgnAnd:
		out := &regionObj{}
		for _, ra := range a.rects {
			for _, rb := range b.rects {
				if ir := intersectRect(&ra, &rb); !ir.Empty() {
					out.rects = append(out.rects, *ir)
				}
			}
		}
		return out
	case RgnOr:
		return &regionObj{rects: append(append([]RectL(nil), a.rects...), b.rects...)}
	case RgnXor, RgnDiff:
		out := &regionObj{rects: append([]RectL(nil), a.rects...)}
		for _, rb := range b.rects {
			out = excludeClipRect(out, rb)
		}
		return out
	default: // RgnCopy / unknown
		return &regionObj{rects: append([]RectL(nil), b.rects...)}
	}
}

func (e *EMF) playSelectClipPath(mode uint32) {
	pr := e.pathRegionRects()
	e.dc.clip = combineRegion(e.dc.clip, pr, mode)
}

func (e *EMF) playExtSelectClipRgn(rec []byte) {
	if len(rec) < 16 {
		return
	}
	mode := binary.LittleEndian.Uint32(rec[8:12])
	cb := uint64(binary.LittleEndian.Uint32(rec[12:16]))
	if cb == 0 || 16+cb > uint64(len(rec)) {
		if RegionCombineMode(mode) == RgnCopy {
			e.dc.clip = nil
		}
		return
	}
	data := rec[16 : 16+cb]
	if len(data) < 32 {
		if len(data) < 20 {
			return
		}
		r := readRectL(data, 4)
		e.dc.clip = combineRegion(e.dc.clip, &regionObj{rects: []RectL{r}}, mode)
		return
	}
	r := readRectL(data, 4)
	reg := &regionObj{}
	if len(data) >= 40 {
		n := uint64(binary.LittleEndian.Uint32(data[32:36]))
		mode2 := binary.LittleEndian.Uint32(data[36:40])
		if mode2 == 1 { // RDH_RECTANGLES
			lim := e.opts.Limits.normalized().MaxPoints
			for i := uint64(0); i < n; i++ {
				if lim > 0 && len(reg.rects) >= lim {
					break
				}
				off := 40 + i*16
				if off+16 > uint64(len(data)) {
					break
				}
				reg.rects = append(reg.rects, readRectL(data, int(off)))
			}
		}
	}
	if len(reg.rects) == 0 {
		reg.rects = []RectL{r}
	}
	e.dc.clip = combineRegion(e.dc.clip, reg, mode)
}

func (e *EMF) playFlattenPath() {
	// Flattening can expand each cubic to 8 points; stop at MaxPathPoints.
	maxPath := e.opts.Limits.normalized().MaxPathPoints
	old := append([]pathPoint(nil), e.dc.path.pts...)
	e.dc.path.reset()
	var cur PointL
	for _, pt := range old {
		if len(e.dc.path.pts) >= maxPath {
			break
		}
		switch {
		case pt.Move:
			e.dc.path.pts = append(e.dc.path.pts, pt)
			cur = pt.P
		case pt.Close:
			e.dc.path.closeFigure()
		case pt.Curve:
			flat := flattenCubic(cur, pt.C1, pt.C2, pt.P)
			for _, q := range flat {
				if len(e.dc.path.pts) >= maxPath {
					break
				}
				e.dc.path.lineTo(q)
			}
			cur = pt.P
		default:
			e.dc.path.lineTo(pt.P)
			cur = pt.P
		}
	}
}

func (e *EMF) playWidenPath() {
	w := e.dc.penWidth()
	segs := e.dc.path.lineSegments()
	maxSegs := e.opts.Limits.normalized().MaxPathPoints / 5
	var out []pathPoint
	for _, seg := range segs {
		if len(out)/5 >= maxSegs {
			break
		}
		x1, y1 := float64(seg[0].X), float64(seg[0].Y)
		x2, y2 := float64(seg[1].X), float64(seg[1].Y)
		dx, dy := x2-x1, y2-y1
		l := math.Hypot(dx, dy)
		if l < 1e-6 {
			continue
		}
		nx, ny := -dy/l*w/2, dx/l*w/2
		out = append(out,
			pathPoint{Move: true, P: PointL{X: int32(x1 + nx), Y: int32(y1 + ny)}},
			pathPoint{P: PointL{X: int32(x2 + nx), Y: int32(y2 + ny)}},
			pathPoint{P: PointL{X: int32(x2 - nx), Y: int32(y2 - ny)}},
			pathPoint{P: PointL{X: int32(x1 - nx), Y: int32(y1 - ny)}},
			pathPoint{Close: true},
		)
	}
	e.dc.path.pts = out
}

func (e *EMF) playCreateDIBPatternBrushPT(rec []byte, maxObjects int) error {
	if len(rec) < 32 {
		return nil
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	offBmi := int(binary.LittleEndian.Uint32(rec[16:20]))
	cbBmi := int(binary.LittleEndian.Uint32(rec[20:24]))
	offBits := int(binary.LittleEndian.Uint32(rec[24:28]))
	cbBits := int(binary.LittleEndian.Uint32(rec[28:32]))
	var img image.Image
	if offBmi > 0 && cbBmi > 0 && uint64(offBmi)+uint64(cbBmi) <= uint64(len(rec)) {
		var bits []byte
		if offBits > 0 && cbBits > 0 && uint64(offBits)+uint64(cbBits) <= uint64(len(rec)) {
			bits = rec[offBits : offBits+cbBits]
		}
		img = dibToImageLimits(rec[offBmi:offBmi+cbBmi], bits, e.opts.Limits)
	}
	return e.dc.createObject(ih, &brushObj{
		brush:   LogBrush{Style: BS_DIBPATTERNPT},
		pattern: img,
	}, maxObjects)
}

func (e *EMF) playCreateMonoBrush(rec []byte, maxObjects int) error {
	if len(rec) < 32 {
		return nil
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	offBmi := int(binary.LittleEndian.Uint32(rec[16:20]))
	cbBmi := int(binary.LittleEndian.Uint32(rec[20:24]))
	offBits := int(binary.LittleEndian.Uint32(rec[24:28]))
	cbBits := int(binary.LittleEndian.Uint32(rec[28:32]))
	var img image.Image
	if offBmi > 0 && cbBmi > 0 && uint64(offBmi)+uint64(cbBmi) <= uint64(len(rec)) {
		var bits []byte
		if offBits > 0 && cbBits > 0 && uint64(offBits)+uint64(cbBits) <= uint64(len(rec)) {
			bits = rec[offBits : offBits+cbBits]
		}
		img = dibToImageLimits(rec[offBmi:offBmi+cbBmi], bits, e.opts.Limits)
	}
	return e.dc.createObject(ih, &brushObj{
		brush:   LogBrush{Style: BS_DIBPATTERNPT},
		pattern: img,
	}, maxObjects)
}

func (e *EMF) playCreatePen(rec []byte, maxObjects int) error {
	// EMR_CREATEPEN: ihPen, LogPen{Style ULONG, Width PointL, ColorRef}
	if len(rec) < 28 {
		return nil
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	style := binary.LittleEndian.Uint32(rec[12:16])
	width := float64(int32(binary.LittleEndian.Uint32(rec[16:20])))
	if width < 1 {
		width = 1
	}
	return e.dc.createObject(ih, &penObj{
		width: width,
		color: readColorRef(rec, 24),
		style: style,
	}, maxObjects)
}

func (e *EMF) playExtCreatePen(rec []byte, maxObjects int) error {
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(EMR_EXTCREATEPEN, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, EMR_EXTCREATEPEN, msg)
	}
	if len(rec) < 52 {
		return fail(ErrTruncated, "EMR_EXTCREATEPEN record truncated")
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	n := binary.LittleEndian.Uint32(rec[48:52])
	if uint64(n) > uint64(len(rec)-52)/4 {
		return fail(ErrInvalidEMF, "EMR_EXTCREATEPEN style entries exceed record size")
	}
	var entries []uint32
	if n > 0 {
		entries = make([]uint32, n)
		for i := range entries {
			entries[i] = binary.LittleEndian.Uint32(rec[52+i*4:])
		}
	}
	if msg := dibRecordVariableDataError(EMR_EXTCREATEPEN, rec); msg != "" {
		return fail(ErrInvalidEMF, msg)
	}

	// LogPenEx (MS-EMF §2.2.20): validate the documented type/style/brush
	// relationships before touching the object table.
	style := binary.LittleEndian.Uint32(rec[28:32])
	rawWidth := binary.LittleEndian.Uint32(rec[32:36])
	brushStyle := binary.LittleEndian.Uint32(rec[36:40])
	hatch := binary.LittleEndian.Uint32(rec[44:48])
	lineStyle := style & PS_STYLE_MASK
	geometric := style&PS_GEOMETRIC != 0
	if lineStyle > PS_ALTERNATE {
		return fail(ErrInvalidEMF, "invalid EMR_EXTCREATEPEN line style")
	}
	if geometric && lineStyle == PS_ALTERNATE {
		return fail(ErrInvalidEMF, "PS_ALTERNATE requires PS_COSMETIC")
	}
	if brushStyle == BS_NULL {
		if lineStyle != PS_NULL {
			return fail(ErrInvalidEMF, "BS_NULL requires PS_NULL")
		}
	} else if geometric {
		if brushStyle != BS_SOLID && brushStyle != BS_HATCHED {
			return fail(ErrInvalidEMF, "geometric pen requires BS_SOLID, BS_HATCHED or BS_NULL with PS_NULL")
		}
	} else {
		switch brushStyle {
		case BS_SOLID, BS_HATCHED, BS_PATTERN, BS_DIBPATTERN, BS_DIBPATTERNPT:
		default:
			return fail(ErrInvalidEMF, "invalid EMR_EXTCREATEPEN brush style")
		}
	}
	if brushStyle == BS_HATCHED {
		if geometric {
			if hatch > HS_DITHEREDBKCLR {
				return fail(ErrInvalidEMF, "invalid EMR_EXTCREATEPEN hatch style")
			}
		} else if hatch != HS_SOLIDTEXTCLR && hatch != HS_SOLIDBKCLR {
			return fail(ErrInvalidEMF, "cosmetic BS_HATCHED requires HS_SOLIDTEXTCLR or HS_SOLIDBKCLR")
		}
	}
	if brushStyle == BS_PATTERN || brushStyle == BS_DIBPATTERN || brushStyle == BS_DIBPATTERNPT {
		if colorUsage := binary.LittleEndian.Uint16(rec[40:42]); colorUsage > uint16(DibPalIndices) {
			return fail(ErrInvalidEMF, "invalid EMR_EXTCREATEPEN pattern ColorUsage")
		}
	}
	if !geometric && rawWidth != 1 {
		return fail(ErrInvalidEMF, "cosmetic pen width must be 1")
	}
	// Histograms and patterns are optional: a structurally valid DIB that the
	// decoder does not support (or that exceeds its decode limits) is not a
	// malformed pen and leaves pattern nil.
	var pattern image.Image
	if brushStyle == BS_DIBPATTERN || brushStyle == BS_DIBPATTERNPT {
		offBmi := uint64(binary.LittleEndian.Uint32(rec[12:16]))
		cbBmi := uint64(binary.LittleEndian.Uint32(rec[16:20]))
		offBits := uint64(binary.LittleEndian.Uint32(rec[20:24]))
		cbBits := uint64(binary.LittleEndian.Uint32(rec[24:28]))
		var bmi, bits []byte
		if cbBmi > 0 {
			bmi = rec[offBmi : offBmi+cbBmi]
		}
		if cbBits > 0 {
			bits = rec[offBits : offBits+cbBits]
		}
		if len(bmi) > 0 {
			pattern = dibToImageLimits(bmi, bits, e.opts.Limits)
		}
	}
	pen := &penObj{
		width:        float64(rawWidth),
		color:        readColorRef(rec, 40),
		style:        style,
		extended:     true,
		brushStyle:   brushStyle,
		hatch:        hatch,
		styleEntries: entries,
		pattern:      pattern,
	}
	return e.dc.createObject(ih, pen, maxObjects)
}

func (e *EMF) playExtCreateFont(rec []byte, lim Limits) error {
	if len(rec) < 12+92 {
		return nil
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	base := 12
	height := int32(binary.LittleEndian.Uint32(rec[base:]))
	lfWidth := int32(binary.LittleEndian.Uint32(rec[base+4:]))
	weight := int32(binary.LittleEndian.Uint32(rec[base+16:]))
	italic := rec[base+20]
	underline := rec[base+21]
	strikeOut := rec[base+22]
	charset := rec[base+23]
	outPrecision := rec[base+24]
	clipPrecision := rec[base+25]
	quality := rec[base+26]
	pitch := rec[base+27]
	escapement := int32(binary.LittleEndian.Uint32(rec[base+8:]))
	orientation := int32(binary.LittleEndian.Uint32(rec[base+12:]))
	faceOff := base + 28
	maxFace := (len(rec) - faceOff) / 2
	if maxFace > lim.MaxStringLen {
		maxFace = lim.MaxStringLen
	}
	if maxFace > 32 {
		maxFace = 32
	}
	u := make([]uint16, 0, 32)
	for i := 0; i < maxFace; i++ {
		ch := binary.LittleEndian.Uint16(rec[faceOff+i*2:])
		if ch == 0 {
			break
		}
		u = append(u, ch)
	}
	if err := e.dc.createObject(ih, &fontObj{
		height:         height,
		lfWidth:        lfWidth,
		weight:         weight,
		italic:         italic,
		underline:      underline,
		strikeOut:      strikeOut,
		charset:        charset,
		outPrecision:   outPrecision,
		clipPrecision:  clipPrecision,
		quality:        quality,
		pitchAndFamily: pitch,
		escapement:     escapement,
		orientation:    orientation,
		face:           string(utf16.Decode(u)),
	}, lim.MaxObjects); err != nil {
		return e.limitError(EMR_EXTCREATEFONTINDIRECTW, "MaxObjects exceeded")
	}
	return nil
}

func (e *EMF) playArc(rec []byte, kind int) error {
	typ := uint32(EMR_ARC)
	switch kind {
	case arcChord:
		typ = EMR_CHORD
	case arcPie:
		typ = EMR_PIE
	}
	if len(rec) < 40 {
		if e.opts.Strict {
			return malformed(ErrTruncated, e.off, e.idx, typ, "arc record truncated")
		}
		e.addDiagnostic(typ, "arc record truncated")
		return nil
	}
	box := readRectL(rec, 8)
	start := readPointL(rec, 24)
	end := readPointL(rec, 32)
	e.device().drawArc(box, start, end, kind)
	return nil
}

func (e *EMF) playArcTo(rec []byte) error {
	if len(rec) < 40 {
		if e.opts.Strict {
			return malformed(ErrTruncated, e.off, e.idx, EMR_ARCTO, "arc-to record truncated")
		}
		e.addDiagnostic(EMR_ARCTO, "arc-to record truncated")
		return nil
	}
	box := readRectL(rec, 8)
	start := readPointL(rec, 24)
	end := readPointL(rec, 32)
	pts := sampleArcPoints(box, start, end, e.dc.arcDir)
	if e.dc.inPath {
		e.appendArcPath(pts)
	} else {
		line := append([]PointL{e.dc.current}, pts...)
		e.device().strokePolyline(line)
	}
	e.dc.current = pts[len(pts)-1]
	return nil
}

func (e *EMF) playAngleArc(rec []byte) error {
	if len(rec) < 28 {
		if e.opts.Strict {
			return malformed(ErrTruncated, e.off, e.idx, EMR_ANGLEARC, "angle-arc record truncated")
		}
		e.addDiagnostic(EMR_ANGLEARC, "angle-arc record truncated")
		return nil
	}
	c := readPointL(rec, 8)
	radius := binary.LittleEndian.Uint32(rec[16:20])
	startDeg := float64(math.Float32frombits(binary.LittleEndian.Uint32(rec[20:24])))
	sweepDeg := float64(math.Float32frombits(binary.LittleEndian.Uint32(rec[24:28])))
	pts := sampleAngleArc(c, radius, startDeg, sweepDeg)
	if e.dc.inPath {
		e.appendArcPath(pts)
	} else {
		line := append([]PointL{e.dc.current}, pts...)
		e.device().strokePolyline(line)
	}
	e.dc.current = pts[len(pts)-1]
	return nil
}

// appendArcPath appends an arc as a path figure starting at the current point.
func (e *EMF) appendArcPath(pts []PointL) {
	path := &e.dc.path
	if len(path.pts) == 0 || path.pts[len(path.pts)-1].Close {
		path.moveTo(e.dc.current)
	}
	if len(pts) == 0 {
		return
	}
	path.lineTo(pts[0])
	for _, p := range pts[1:] {
		path.lineTo(p)
	}
}

// roundClamp rounds a coordinate to int32, saturating on overflow and mapping
// non-finite values to zero.
func roundClamp(v float64) int32 {
	if math.IsNaN(v) {
		return 0
	}
	if v <= math.MinInt32 {
		return math.MinInt32
	}
	if v >= math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(math.Round(v))
}

// arcSteps 把弧长（弧度或度）换算为离散段数，并夹到 [1, maxArcSegs]。
func arcSteps(len float64, perStep float64) int {
	if !(len > 0) || !(perStep > 0) {
		return 1
	}
	n := len / perStep
	if n >= float64(maxArcSegs-1) {
		return maxArcSegs
	}
	return int(n) + 1
}

func sampleArcPoints(box RectL, start, end PointL, arcDir uint32) []PointL {
	cx := (float64(box.Left) + float64(box.Right)) / 2
	cy := (float64(box.Top) + float64(box.Bottom)) / 2
	rx := math.Abs(float64(box.Right)-float64(box.Left)) / 2
	ry := math.Abs(float64(box.Bottom)-float64(box.Top)) / 2
	if rx < 1 {
		rx = 1
	}
	if ry < 1 {
		ry = 1
	}
	a0 := math.Atan2((float64(start.Y)-cy)/ry, (float64(start.X)-cx)/rx)
	a1 := math.Atan2((float64(end.Y)-cy)/ry, (float64(end.X)-cx)/rx)
	clockwise := arcDir == AD_CLOCKWISE
	var delta float64
	if clockwise {
		delta = a1 - a0
	} else {
		delta = a0 - a1
	}
	for delta <= 0 {
		delta += 2 * math.Pi
	}
	steps := arcSteps(delta, math.Pi/24)
	out := make([]PointL, 0, steps+1)
	for i := 0; i <= steps; i++ {
		var t float64
		if clockwise {
			t = a0 + delta*float64(i)/float64(steps)
		} else {
			t = a0 - delta*float64(i)/float64(steps)
		}
		out = append(out, PointL{
			X: roundClamp(cx + rx*math.Cos(t)),
			Y: roundClamp(cy + ry*math.Sin(t)),
		})
	}
	return out
}

// sampleAngleArc samples EMR_ANGLEARC. Angles are measured in degrees with
// positive sweep toward the top of the screen; the sweep is not truncated to
// one turn and ArcDirection does not affect this record.
func sampleAngleArc(c PointL, radius uint32, startDeg, sweepDeg float64) []PointL {
	steps := arcSteps(math.Abs(sweepDeg), 7.5)
	if math.IsNaN(startDeg) || math.IsInf(startDeg, 0) {
		startDeg = 0
	}
	if math.IsNaN(sweepDeg) || math.IsInf(sweepDeg, 0) {
		sweepDeg = 0
	}
	cx := float64(c.X)
	cy := float64(c.Y)
	r := float64(radius)
	startRad := startDeg * math.Pi / 180
	sweepRad := sweepDeg * math.Pi / 180
	out := make([]PointL, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := startRad + sweepRad*float64(i)/float64(steps)
		out = append(out, PointL{
			X: roundClamp(cx + r*math.Cos(t)),
			Y: roundClamp(cy - r*math.Sin(t)),
		})
	}
	return out
}

func (e *EMF) playPolyBezierL(rec []byte, relative bool) error {
	typ := uint32(EMR_POLYBEZIER)
	if relative {
		typ = EMR_POLYBEZIERTO
	}
	if ok, err := e.checkPolyRecord(typ, rec); !ok {
		return err
	}
	n := uint64(binary.LittleEndian.Uint32(rec[24:28]))
	if relative {
		// MS-EMF ignores trailing points on EMR_POLYBEZIERTO. Drop any partial
		// group so that it neither changes the endpoint nor reaches the device.
		n -= (n - 3) % 3
	}
	pts := readPointsL(rec, 28, int(n))
	e.playBezierPts(pts, relative)
	return nil
}

func (e *EMF) playPolyLineToL(rec []byte) error {
	if ok, err := e.checkPolyRecord(EMR_POLYLINETO, rec); !ok {
		return err
	}
	n := uint64(binary.LittleEndian.Uint32(rec[24:28]))
	pts := readPointsL(rec, 28, int(n))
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
	return nil
}

func (e *EMF) playPolyL(rec []byte, fill bool) error {
	typ := uint32(EMR_POLYLINE)
	if fill {
		typ = EMR_POLYGON
	}
	if ok, err := e.checkPolyRecord(typ, rec); !ok {
		return err
	}
	n := uint64(binary.LittleEndian.Uint32(rec[24:28]))
	pts := readPointsL(rec, 28, int(n))
	e.emitPolygon(pts, fill)
	return nil
}

func (e *EMF) emitPolygon(pts []PointL, fill bool) {
	if fill {
		if e.dc.hasBrush() {
			e.dev.fillPolygon(pts)
		}
		if e.dc.hasPen() && len(pts) > 1 {
			ring := append(append([]PointL(nil), pts...), pts[0])
			e.dev.strokePolyline(ring)
		}
	} else {
		e.dev.strokePolyline(pts)
	}
}

func (e *EMF) playPolyPolyL(rec []byte, fill bool) error {
	typ := uint32(EMR_POLYPOLYLINE)
	if fill {
		typ = EMR_POLYPOLYGON
	}
	if ok, err := e.checkPolyRecord(typ, rec); !ok {
		return err
	}
	nGroups := uint64(binary.LittleEndian.Uint32(rec[24:28]))
	nPts := uint64(binary.LittleEndian.Uint32(rec[28:32]))
	off := 32 + nGroups*4
	counts := make([]int, int(nGroups))
	for i := range counts {
		counts[i] = int(binary.LittleEndian.Uint32(rec[32+i*4:]))
	}
	all := readPointsL(rec, int(off), int(nPts))
	e.emitPolyPolygons(counts, all, fill)
	return nil
}

// emitPolyPolygons draws only after checking every group, so malformed counts
// cannot leave a partially drawn prefix on the device.
func (e *EMF) emitPolyPolygons(counts []int, all []PointL, fill bool) {
	idx := uint64(0)
	total := uint64(len(all))
	for _, c := range counts {
		if c < 2 || uint64(c) > total-idx {
			return
		}
		idx += uint64(c)
	}
	idx = 0
	for _, c := range counts {
		e.emitPolygon(all[idx:idx+uint64(c)], fill)
		idx += uint64(c)
	}
}

func (e *EMF) playPoly16(rec []byte, typ uint32) error {
	if ok, err := e.checkPolyRecord(typ, rec); !ok {
		return err
	}
	n := uint64(binary.LittleEndian.Uint32(rec[24:28]))
	pts := readPoints16(rec, 28, int(n))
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
		} else {
			line := append([]PointL{e.dc.current}, pts...)
			e.dev.strokePolyline(line)
		}
		e.dc.current = pts[len(pts)-1]
	case EMR_POLYGON16:
		e.emitPolygon(pts, true)
	default:
		e.dev.strokePolyline(pts)
	}
	return nil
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

func (e *EMF) playPolyPoly16(rec []byte, fill bool) error {
	typ := uint32(EMR_POLYPOLYLINE16)
	if fill {
		typ = EMR_POLYPOLYGON16
	}
	if ok, err := e.checkPolyRecord(typ, rec); !ok {
		return err
	}
	nGroups := uint64(binary.LittleEndian.Uint32(rec[24:28]))
	nPts := uint64(binary.LittleEndian.Uint32(rec[28:32]))
	off := 32 + nGroups*4
	counts := make([]int, int(nGroups))
	for i := range counts {
		counts[i] = int(binary.LittleEndian.Uint32(rec[32+i*4:]))
	}
	all := readPoints16(rec, int(off), int(nPts))
	e.emitPolyPolygons(counts, all, fill)
	return nil
}

func (e *EMF) playPolyDraw(rec []byte, short bool) error {
	typ := uint32(EMR_POLYDRAW)
	if short {
		typ = EMR_POLYDRAW16
	}
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(typ, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, typ, msg)
	}
	if len(rec) < 28 {
		return fail(ErrTruncated, "POLYDRAW header truncated")
	}
	ptSize := 8
	if short {
		ptSize = 4
	}
	n := uint64(binary.LittleEndian.Uint32(rec[24:28]))
	if n == 0 {
		return nil
	}
	if n > uint64(e.opts.Limits.normalized().MaxPoints) {
		return fail(ErrResourceLimit, "POLYDRAW point count exceeds MaxPoints")
	}
	abTypes := 28 + n*uint64(ptSize)
	if abTypes+n > uint64(len(rec)) {
		return fail(ErrTruncated, "POLYDRAW point/type arrays truncated")
	}
	typeOffset := int(abTypes)
	typeEnd := typeOffset + int(n)
	types := rec[typeOffset:typeEnd]
	for i := 0; i < len(types); {
		t := types[i]
		base := t & 0x06
		if t&^byte(0x07) != 0 || (base != 0x02 && base != 0x04 && base != 0x06) {
			return fail(ErrInvalidEMF, "POLYDRAW contains an invalid point type")
		}
		if base == 0x06 && t&0x01 != 0 {
			return fail(ErrInvalidEMF, "POLYDRAW PT_MOVETO cannot close a figure")
		}
		if base == 0x04 {
			if t&0x01 != 0 || i+2 >= len(types) ||
				types[i+1]&0x06 != 0x04 || types[i+1]&0x01 != 0 ||
				types[i+1]&^byte(0x07) != 0 ||
				types[i+2]&0x06 != 0x04 || types[i+2]&^byte(0x07) != 0 {
				return fail(ErrInvalidEMF, "POLYDRAW BEZIERTO must contain three consecutive points")
			}
			i += 3
			continue
		}
		i++
	}
	var pts []PointL
	if short {
		pts = readPoints16(rec, 28, int(n))
	} else {
		pts = readPointsL(rec, 28, int(n))
	}
	drawDC := e.dc
	drawPath := &e.dc.path
	if !e.dc.inPath {
		drawDC.path = pathBuffer{limit: e.opts.Limits.normalized().MaxPathPoints}
		drawPath = &drawDC.path
	}
	hasDrawOps := false
	figureStart := e.dc.current
	for i := 0; i < len(types); {
		t := types[i]
		pt := pts[i]
		switch t & 0x06 {
		case 0x06:
			figureStart = pt
			drawPath.moveTo(pt)
			e.dc.current = pt
			i++
		case 0x02:
			if len(drawPath.pts) == 0 {
				drawPath.moveTo(e.dc.current)
			}
			drawPath.lineTo(pt)
			hasDrawOps = true
			e.dc.current = pt
			i++
			if t&0x01 != 0 {
				drawPath.closeFigure()
				e.dc.current = figureStart
			}
		case 0x04:
			if len(drawPath.pts) == 0 {
				drawPath.moveTo(e.dc.current)
			}
			end := pts[i+2]
			drawPath.curveTo(pts[i], pts[i+1], end)
			hasDrawOps = true
			e.dc.current = end
			i += 3
			if types[i-1]&0x01 != 0 {
				drawPath.closeFigure()
				e.dc.current = figureStart
			}
		}
	}
	if !e.dc.inPath && hasDrawOps {
		e.dev.strokePath(&drawDC)
	}
	return nil
}

func (e *EMF) playBitmapRecord(typ uint32, rec []byte) {
	img := extractRecordDIBLimits(rec, e.opts.Limits)
	if img == nil {
		if typ == EMR_BITBLT || typ == EMR_STRETCHBLT {
			e.playPatBltFromRecord(rec)
		}
		return
	}
	var dest PointL
	var destSize SizeL
	switch typ {
	case EMR_STRETCHDIBITS, EMR_SETDIBITSTODEVICE:
		if len(rec) < 80 {
			return
		}
		dest = readPointL(rec, 24)
		destSize = readSizeL(rec, 72)
	default:
		if len(rec) < 40 {
			return
		}
		dest = readPointL(rec, 24)
		destSize = SizeL{
			CX: int32(binary.LittleEndian.Uint32(rec[32:36])),
			CY: int32(binary.LittleEndian.Uint32(rec[36:40])),
		}
	}
	e.dev.drawDIB(dest, destSize, img)
}

func (e *EMF) playPatBltFromRecord(rec []byte) {
	if len(rec) < 44 {
		return
	}
	xDest := int32(binary.LittleEndian.Uint32(rec[24:28]))
	yDest := int32(binary.LittleEndian.Uint32(rec[28:32]))
	cx := int32(binary.LittleEndian.Uint32(rec[32:36]))
	cy := int32(binary.LittleEndian.Uint32(rec[36:40]))
	rop := binary.LittleEndian.Uint32(rec[40:44])
	e.playPatBlt(xDest, yDest, cx, cy, rop)
}

func (e *EMF) playPlgBlt(rec []byte) {
	if len(rec) < 32 {
		return
	}
	img := extractRecordDIBLimits(rec, e.opts.Limits)
	if img == nil {
		return
	}
	pts := readPointsL(rec, 8, 3)
	minX, minY := pts[0].X, pts[0].Y
	maxX, maxY := pts[0].X, pts[0].Y
	for _, p := range pts[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	e.dev.drawDIB(PointL{X: minX, Y: minY}, SizeL{CX: maxX - minX, CY: maxY - minY}, img)
}

const (
	ropBLACKNESS = 0x00000042
	ropPATCOPY   = 0x00F00021
	ropPATINVERT = 0x005A0049
	ropDSTINVERT = 0x00550009
	ropWHITENESS = 0x00FF0062
	ropD         = 0x00AA0029
)

func (e *EMF) playPatBlt(xDest, yDest, cx, cy int32, rop uint32) {
	if cx == 0 || cy == 0 {
		return
	}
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
		if e.dc.hasBrush() {
			e.dev.fillRect(rect)
		}
	}
}

func (e *EMF) playExtTextOut(rec []byte, wide bool) {
	if len(rec) < 76 {
		return
	}
	text, opts, rect, dx, ok := e.readEmrText(rec, 36, wide)
	if !ok {
		return
	}
	ref := readPointL(rec, 36)
	gm := binary.LittleEndian.Uint32(rec[24:28])
	ex := math.Float32frombits(binary.LittleEndian.Uint32(rec[28:32]))
	ey := math.Float32frombits(binary.LittleEndian.Uint32(rec[32:36]))
	e.drawTextRecord(text, ref, opts, rect, dx, gm, ex, ey)
}

// readEmrText parses one EmrText structure located at rec[off:].
func (e *EMF) readEmrText(rec []byte, off int, wide bool) (string, uint32, RectL, []int32, bool) {
	nChars := int(binary.LittleEndian.Uint32(rec[off+8:]))
	offString := int(binary.LittleEndian.Uint32(rec[off+12:]))
	opts := binary.LittleEndian.Uint32(rec[off+16:])
	rect := readRectL(rec, off+20)
	offDx := int(binary.LittleEndian.Uint32(rec[off+36:]))
	if nChars <= 0 || offString <= 0 || offString >= len(rec) {
		return "", 0, RectL{}, nil, false
	}
	text := decodeEMFStringLimits(rec, offString, nChars, wide, e.opts.Limits)
	var dx []int32
	if offDx > 0 && offDx < len(rec) {
		need := int64(nChars)
		if opts&ETO_PDY != 0 {
			need *= 2
		}
		if need <= int64(len(rec)-offDx)/4 {
			dx = make([]int32, int(need))
			for i := range dx {
				dx[i] = int32(binary.LittleEndian.Uint32(rec[offDx+i*4:]))
			}
		}
	}
	return text, opts, rect, dx, true
}

// drawTextRecord applies the per-record text state, draws the string and
// advances the current position when TA_UPDATECP is active.
func (e *EMF) drawTextRecord(text string, ref PointL, opts uint32, rect RectL, dx []int32, gm uint32, exScale, eyScale float32) {
	d := &e.dc
	rectValid := opts&ETO_NO_RECT == 0 && !rect.Empty()
	if opts&ETO_OPAQUE != 0 && rectValid {
		e.dev.fillRectSolid(rect, d.bkColor.RGBA())
	}
	if text == "" {
		return
	}
	d.textOpts = opts
	d.textRect = rect
	d.textRectValid = rectValid
	d.textDx = dx
	d.textGraphicsMode = gm
	d.textExScale = exScale
	d.textEyScale = eyScale
	pt := ref
	updateCP := d.textAlign&TA_UPDATECP != 0
	if updateCP {
		pt = d.current
	}
	if opts&ETO_GLYPH_INDEX == 0 {
		x, y := d.toDevicePoint(pt)
		e.dev.drawText(x, y, text, d)
	}
	if updateCP {
		ax, ay := textAdvanceSum(text, dx, opts, textLogicalHeight(d))
		d.current = PointL{
			X: int32(int64(pt.X) + int64(math.Round(ax))),
			Y: int32(int64(pt.Y) + int64(math.Round(ay))),
		}
	}
	d.textOpts = 0
	d.textRect = RectL{}
	d.textRectValid = false
	d.textDx = nil
	d.textGraphicsMode = 0
	d.textExScale = 0
	d.textEyScale = 0
}

// decodeSmallTextLimits decodes EMR_SMALLTEXTOUT characters. With
// ETO_SMALL_CHARS each byte is a Unicode code point whose upper byte is zero.
func decodeSmallTextLimits(rec []byte, off, nChars int, opts uint32, lim Limits) string {
	maxChars := lim.normalized().MaxStringLen
	if maxChars > 0 && nChars > maxChars {
		nChars = maxChars
	}
	if opts&ETO_SMALL_CHARS != 0 {
		if nChars > len(rec)-off {
			nChars = len(rec) - off
		}
		rs := make([]rune, 0, nChars)
		for i := 0; i < nChars; i++ {
			rs = append(rs, rune(rec[off+i]))
		}
		return string(rs)
	}
	return decodeEMFStringLimits(rec, off, nChars, false, lim)
}

func decodeEMFString(rec []byte, offString, nChars int, wide bool) string {
	return decodeEMFStringLimits(rec, offString, nChars, wide, DefaultLimits())
}

func decodeEMFStringLimits(rec []byte, offString, nChars int, wide bool, lim Limits) string {
	if offString < 0 || offString >= len(rec) || nChars <= 0 {
		return ""
	}
	maxChars := lim.normalized().MaxStringLen
	if maxChars > 0 && nChars > maxChars {
		nChars = maxChars
	}
	if wide {
		// 可用长度以记录内实际剩余字节为准，避免声明的 nChars 造成巨额分配。
		if avail := (len(rec) - offString) / 2; nChars > avail {
			nChars = avail
		}
		u := make([]uint16, 0, nChars)
		for i := 0; i < nChars; i++ {
			u = append(u, binary.LittleEndian.Uint16(rec[offString+i*2:]))
		}
		return string(utf16.Decode(u))
	}
	if nChars > len(rec)-offString {
		nChars = len(rec) - offString
	}
	return string(rec[offString : offString+nChars])
}

func (e *EMF) playPolyTextOut(rec []byte, wide bool) {
	if len(rec) < 80 {
		return
	}
	n := int(binary.LittleEndian.Uint32(rec[36:40]))
	if n <= 0 {
		return
	}
	if maxEntries := (len(rec) - 40) / 40; n > maxEntries {
		n = maxEntries
	}
	gm := binary.LittleEndian.Uint32(rec[24:28])
	ex := math.Float32frombits(binary.LittleEndian.Uint32(rec[28:32]))
	ey := math.Float32frombits(binary.LittleEndian.Uint32(rec[32:36]))
	for i := 0; i < n; i++ {
		off := 40 + i*40
		text, opts, rect, dx, ok := e.readEmrText(rec, off, wide)
		if !ok {
			continue
		}
		ref := readPointL(rec, off)
		e.drawTextRecord(text, ref, opts, rect, dx, gm, ex, ey)
	}
}

func (e *EMF) playSmallTextOut(rec []byte) {
	if len(rec) < 36 {
		return
	}
	nChars := int(binary.LittleEndian.Uint32(rec[16:20]))
	opts := binary.LittleEndian.Uint32(rec[20:24])
	gm := binary.LittleEndian.Uint32(rec[24:28])
	ex := math.Float32frombits(binary.LittleEndian.Uint32(rec[28:32]))
	ey := math.Float32frombits(binary.LittleEndian.Uint32(rec[32:36]))
	if nChars <= 0 {
		return
	}
	ref := readPointL(rec, 8)
	rect := RectL{}
	textOff := 36
	if opts&ETO_NO_RECT == 0 {
		if len(rec) < 52 {
			return
		}
		rect = readRectL(rec, 36)
		textOff = 52
	}
	text := decodeSmallTextLimits(rec, textOff, nChars, opts, e.opts.Limits)
	e.drawTextRecord(text, ref, opts, rect, nil, gm, ex, ey)
}

func (e *EMF) playRegionOp(typ uint32, rec []byte) {
	if len(rec) < 36 {
		return
	}
	r := readRectL(rec, 8)
	switch typ {
	case EMR_INVERTRGN:
		e.dev.invertRect(r)
	default:
		if e.dc.hasBrush() {
			e.dev.fillRect(r)
		}
	}
}

const maxPaletteEntries = 1 << 16

func (e *EMF) playSetPaletteEntries(rec []byte) {
	if len(rec) < 20 {
		return
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	start := uint64(binary.LittleEndian.Uint32(rec[12:16]))
	n := uint64(binary.LittleEndian.Uint32(rec[16:20]))
	if start > maxPaletteEntries || n > maxPaletteEntries || start+n > maxPaletteEntries {
		return
	}
	obj, ok := e.dc.objects[ih]
	if !ok {
		return
	}
	pal, ok := obj.(*paletteObj)
	if !ok {
		return
	}
	need := int(start + n)
	for len(pal.entries) < need {
		pal.entries = append(pal.entries, color.RGBA{A: 255})
	}
	maxEntries := uint64(len(rec)-20) / 4
	writeN := n
	if writeN > maxEntries {
		writeN = maxEntries
	}
	for i := uint64(0); i < writeN; i++ {
		o := int(20 + i*4)
		pal.entries[int(start+i)] = color.RGBA{R: rec[o], G: rec[o+1], B: rec[o+2], A: 255}
	}
}

func (e *EMF) playResizePalette(rec []byte) {
	ih := binary.LittleEndian.Uint32(rec[8:12])
	n := int(binary.LittleEndian.Uint32(rec[12:16]))
	if n > maxPaletteEntries {
		return
	}
	obj, ok := e.dc.objects[ih]
	if !ok {
		return
	}
	pal, ok := obj.(*paletteObj)
	if !ok {
		return
	}
	if n <= len(pal.entries) {
		pal.entries = pal.entries[:n]
		return
	}
	for len(pal.entries) < n {
		pal.entries = append(pal.entries, color.RGBA{A: 255})
	}
}

func (e *EMF) playGradientFill(rec []byte) {
	if len(rec) < 44 {
		return
	}
	nTri := uint64(binary.LittleEndian.Uint32(rec[24:28]))
	if nTri == 0 || nTri > uint64(e.opts.Limits.normalized().MaxPoints) {
		return
	}
	avail := uint64(len(rec)-36) / 12
	if nTri > avail {
		nTri = avail
	}
	var poly []PointL
	for i := uint64(0); i < nTri; i++ {
		base := 36 + i*12
		poly = append(poly, PointL{
			X: int32(binary.LittleEndian.Uint32(rec[base : base+4])),
			Y: int32(binary.LittleEndian.Uint32(rec[base+4 : base+8])),
		})
	}
	if len(poly) >= 3 {
		e.dev.fillPolygon(poly)
	}
}
