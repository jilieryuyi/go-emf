package emf

import (
	"image"
	"image/color"
	"math"
	"unicode/utf16"
)

// plusCanvas is the optional drawing interface implemented by renderers that
// support EMF+ primitives (alpha, gradients, clip expressions, float coords).
// All coordinates are already in metafile device pixels.
type plusCanvas interface {
	plusFillPolys(polys [][]plusPt, evenOdd bool, br *plusBrush, clip *plusClip)
	plusStrokeCurves(segs []plusCurve, pen *plusPen, clip *plusClip, matrix plusMatrix)
	plusDrawImage(img image.Image, dst [4]plusPt, src plusRectF, attrs *plusImageAttrs, clip *plusClip)
	plusDrawString(text string, font *plusFont, br *plusBrush, layout plusRectF, format *plusStringFormat, clip *plusClip)
	plusClear(clip *plusClip, c color.RGBA)
}

// plusCanvas returns the configured device if it supports EMF+ drawing.
func (e *EMF) plusCanvas() plusCanvas {
	if c, ok := e.dev.(plusCanvas); ok {
		return c
	}
	return nil
}

// plusPixelScale returns the device pixel scale (supersampling factor) as a
// value >= 1.
func (e *EMF) plusPixelScale() float64 {
	if e.dc.pixelScale > 1 {
		return e.dc.pixelScale
	}
	return 1
}

// plusDevClip returns the current clip transformed into device pixels.
func (e *EMF) plusDevClip() *plusClip {
	clip := e.ensurePlus().clip
	scale := e.plusPixelScale()
	if scale == 1 {
		return clip
	}
	return transformClip(clip, plusScale(scale, scale))
}

// plusDevRect maps an EMF+ logical rectangle into device pixels (including
// the raster supersampling scale).
func (e *EMF) plusDevRect(r plusRectF) plusRectF {
	p := e.ensurePlus()
	scale := e.plusPixelScale()
	a := p.dev(plusPt{r.X, r.Y})
	b := p.dev(plusPt{r.X + r.W, r.Y + r.H})
	x0, x1 := math.Min(a.X, b.X), math.Max(a.X, b.X)
	y0, y1 := math.Min(a.Y, b.Y), math.Max(a.Y, b.Y)
	return plusRectF{X: x0 * scale, Y: y0 * scale, W: (x1 - x0) * scale, H: (y1 - y0) * scale}
}

// playEMFPlus processes an EMF+ comment payload. payload starts with the
// "EMF+" signature followed by zero or more EMF+ records; records may be
// split across multiple EMR_COMMENT records.
func (e *EMF) playEMFPlus(payload []byte) error {
	p := e.ensurePlus()
	if len(payload) < 4 || pU32(payload, 0) != emfPlusCommentID {
		return nil
	}
	lim := e.opts.Limits.normalized()
	if len(p.streamBuf)+len(payload)-4 > lim.MaxRecordBytes {
		return e.plusLimitMalformed(EmfPlusRecordTypeObject, "EMF+ stream buffer exceeds MaxRecordBytes")
	}
	p.streamBuf = append(p.streamBuf, payload[4:]...)
	buf := p.streamBuf
	off := 0
	for off+12 <= len(buf) {
		typ := uint16(pU16(buf, off))
		flags := pU16(buf, off+2)
		size := uint64(pU32(buf, off+4))
		dataSize := uint64(pU32(buf, off+8))
		if size < 12 {
			return e.plusMalformed(typ, "EMF+ record size smaller than 12")
		}
		if size%4 != 0 {
			return e.plusMalformed(typ, "EMF+ record size not 4-byte aligned")
		}
		if size > uint64(len(buf)-off) {
			// Record continues in the next EMF+ comment.
			break
		}
		if dataSize+12 != size || dataSize > uint64(len(buf)) {
			return e.plusMalformed(typ, "EMF+ record DataSize does not match Size")
		}
		data := buf[off+12 : off+int(size)]
		p.recordCount++
		if lim := e.opts.Limits.MaxEMFPlusRecords; lim > 0 && p.recordCount > lim {
			return e.plusLimitMalformed(typ, "EMF+ record count exceeds MaxEMFPlusRecords")
		}
		if err := e.playEMFPlusRecord(typ, flags, data); err != nil {
			return err
		}
		off += int(size)
	}
	if off < len(buf) {
		p.streamBuf = append(p.streamBuf[:0], buf[off:]...)
	} else {
		p.streamBuf = p.streamBuf[:0]
	}
	return nil
}

func (e *EMF) plusMalformed(typ uint16, msg string) error {
	if !e.opts.Strict {
		e.addDiagnostic(uint32(typ), msg)
		return nil
	}
	return malformed(ErrInvalidEMF, e.off, e.idx, uint32(typ), msg)
}

func (e *EMF) plusLimitMalformed(typ uint16, msg string) error {
	if !e.opts.Strict {
		e.addDiagnostic(uint32(typ), msg)
		return nil
	}
	return malformed(ErrResourceLimit, e.off, e.idx, uint32(typ), msg)
}

// playEMFPlusRecord dispatches a single EMF+ record.
func (e *EMF) playEMFPlusRecord(typ uint16, flags uint16, data []byte) error {
	p := e.ensurePlus()
	if typ != EmfPlusRecordTypeHeader && typ != EmfPlusRecordTypeGetDC {
		// Any other EMF+ record resumes EMF+ processing and suspends GDI.
		p.emfRecordsEnabled = false
	}
	switch typ {
	case EmfPlusRecordTypeHeader:
		return e.plusHeader(flags, data)
	case EmfPlusRecordTypeEndOfFile:
		p.emfRecordsEnabled = false
		return nil
	case EmfPlusRecordTypeComment:
		return nil
	case EmfPlusRecordTypeGetDC:
		// Dual mode: process subsequent EMF records until the next EMF+ record.
		p.emfRecordsEnabled = true
		return nil
	case EmfPlusRecordTypeMultiFormatStart, EmfPlusRecordTypeMultiFormatSection, EmfPlusRecordTypeMultiFormatEnd:
		return nil
	case EmfPlusRecordTypeObject:
		return e.plusObject(flags, data)
	case EmfPlusRecordTypeSerializableObject:
		return nil
	case EmfPlusRecordTypeClear:
		e.plusClear(data)
		return nil
	case EmfPlusRecordTypeFillRects:
		return e.plusFillRects(flags, data)
	case EmfPlusRecordTypeDrawRects:
		return e.plusDrawRects(flags, data)
	case EmfPlusRecordTypeFillPolygon:
		return e.plusFillPolygon(flags, data)
	case EmfPlusRecordTypeDrawLines:
		return e.plusDrawLines(flags, data)
	case EmfPlusRecordTypeFillEllipse:
		return e.plusFillEllipse(flags, data)
	case EmfPlusRecordTypeDrawEllipse:
		return e.plusDrawEllipse(flags, data)
	case EmfPlusRecordTypeFillPie:
		return e.plusFillPie(flags, data)
	case EmfPlusRecordTypeDrawPie:
		return e.plusDrawPie(flags, data, false)
	case EmfPlusRecordTypeDrawArc:
		return e.plusDrawPie(flags, data, true)
	case EmfPlusRecordTypeFillRegion:
		return e.plusFillPathObject(flags, data, true)
	case EmfPlusRecordTypeFillPath:
		return e.plusFillPathObject(flags, data, false)
	case EmfPlusRecordTypeDrawPath:
		return e.plusDrawPath(flags, data)
	case EmfPlusRecordTypeStrokeFillPath:
		return e.plusStrokeFillPath(flags, data)
	case EmfPlusRecordTypeFillClosedCurve:
		return e.plusFillClosedCurve(flags, data)
	case EmfPlusRecordTypeDrawClosedCurve:
		return e.plusDrawClosedCurve(flags, data)
	case EmfPlusRecordTypeDrawCurve:
		return e.plusDrawCurve(flags, data)
	case EmfPlusRecordTypeDrawBeziers:
		return e.plusDrawBeziers(flags, data)
	case EmfPlusRecordTypeDrawImage:
		return e.plusDrawImage(flags, data)
	case EmfPlusRecordTypeDrawImagePoints:
		return e.plusDrawImagePoints(flags, data)
	case EmfPlusRecordTypeDrawString:
		return e.plusDrawString(flags, data)
	case EmfPlusRecordTypeDrawDriverString:
		return e.plusDrawDriverString(flags, data)
	case EmfPlusRecordTypeSetRenderingOrigin:
		if len(data) >= 8 {
			p.originX = int(pI32(data, 0))
			p.originY = int(pI32(data, 4))
		}
		return nil
	case EmfPlusRecordTypeSetAntiAliasMode:
		p.smoothing = int(flags & 0x7F)
		return nil
	case EmfPlusRecordTypeSetTextRenderingHint:
		p.textHint = int(flags & 0xFF)
		return nil
	case EmfPlusRecordTypeSetTextContrast:
		v := int(flags & 0x0FFF)
		if v > 12 {
			e.addDiagnostic(uint32(typ), "EmfPlusSetTextContrast out of range 0..12")
		}
		p.textContrast = clampInt(v, 0, 12)
		return nil
	case EmfPlusRecordTypeSetInterpolationMode:
		p.interp = int(flags & 0xFF)
		return nil
	case EmfPlusRecordTypeSetPixelOffsetMode:
		p.pixelOffset = int(flags & 0xFF)
		return nil
	case EmfPlusRecordTypeSetCompositingMode:
		p.compositing = int(flags & 0xFF)
		return nil
	case EmfPlusRecordTypeSetCompositingQuality:
		p.compQuality = int(flags & 0xFF)
		return nil
	case EmfPlusRecordTypeSave:
		e.plusSave(data)
		return nil
	case EmfPlusRecordTypeRestore:
		e.plusRestore(data)
		return nil
	case EmfPlusRecordTypeBeginContainer:
		return e.plusBeginContainer(data)
	case EmfPlusRecordTypeBeginContainerNoParams:
		return e.plusBeginContainerNoParams(data)
	case EmfPlusRecordTypeEndContainer:
		e.plusEndContainer(data)
		return nil
	case EmfPlusRecordTypeSetWorldTransform:
		if len(data) >= 24 {
			p.world = pMatrix(data, 0)
		}
		return nil
	case EmfPlusRecordTypeResetWorldTransform:
		p.world = plusIdent()
		return nil
	case EmfPlusRecordTypeMultiplyWorldTransform:
		if len(data) >= 24 {
			p.world = p.world.transformBy(pMatrix(data, 0), flags&plusFlagPostMultiply != 0)
		}
		return nil
	case EmfPlusRecordTypeTranslateWorldTransform:
		if len(data) >= 8 {
			dx, dy := pF32(data, 0), pF32(data, 4)
			p.world = p.world.transformBy(plusTranslate(dx, dy), flags&plusFlagPostMultiply != 0)
		}
		return nil
	case EmfPlusRecordTypeScaleWorldTransform:
		if len(data) >= 8 {
			sx, sy := pF32(data, 0), pF32(data, 4)
			p.world = p.world.transformBy(plusScale(sx, sy), flags&plusFlagPostMultiply != 0)
		}
		return nil
	case EmfPlusRecordTypeRotateWorldTransform:
		if len(data) >= 4 {
			p.world = p.world.transformBy(plusRotate(pF32(data, 0)), flags&plusFlagPostMultiply != 0)
		}
		return nil
	case EmfPlusRecordTypeSetPageTransform:
		if len(data) >= 4 {
			p.pageUnit = int(flags & 0xFF)
			p.pageScale = pF32(data, 0)
			if p.pageScale <= 0 {
				p.pageScale = 1
			}
		}
		return nil
	case EmfPlusRecordTypeResetClip:
		p.clip = clipInfinite()
		return nil
	case EmfPlusRecordTypeSetClipRect:
		if len(data) >= 16 {
			mode := int(flags>>8) & 0x0F
			r := pRectF(data, 0)
			poly := r.poly()
			m := p.matrix()
			for i := range poly {
				poly[i] = m.apply(poly[i])
			}
			p.clip = combineClip(p.clip, mode, clipShape([][]plusPt{poly}, false))
		}
		return nil
	case EmfPlusRecordTypeSetClipPath:
		mode := int(flags>>8) & 0x0F
		id := int(flags & plusFlagObjMask)
		obj, ok := p.objects[id]
		if ok && obj.path != nil {
			polys := pathPolys(obj.path)
			m := p.matrix()
			for i := range polys {
				for j := range polys[i] {
					polys[i][j] = m.apply(polys[i][j])
				}
			}
			p.clip = combineClip(p.clip, mode, clipShape(polys, false))
		}
		return nil
	case EmfPlusRecordTypeSetClipRegion:
		mode := int(flags>>8) & 0x0F
		id := int(flags & plusFlagObjMask)
		obj, ok := p.objects[id]
		if ok && obj.region != nil {
			p.clip = combineClip(p.clip, mode, regionClipFromNode(obj.region, p.matrix()))
		}
		return nil
	case EmfPlusRecordTypeOffsetClip:
		if len(data) >= 8 {
			dx, dy := pF32(data, 0), pF32(data, 4)
			// OffsetClip translates the clip in world space.
			d := p.matrix().apply(plusPt{dx, dy})
			o := p.matrix().apply(plusPt{})
			p.clip = translateClip(p.clip, d.X-o.X, d.Y-o.Y)
		}
		return nil
	case EmfPlusRecordTypeSetTSGraphics:
		e.plusSetTSGraphics(flags, data)
		return nil
	case EmfPlusRecordTypeSetTSClip:
		e.plusSetTSClip(flags, data)
		return nil
	default:
		e.addDiagnostic(uint32(typ), "unknown EMF+ record 0x"+formatHex16(typ))
		return nil
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func formatHex16(v uint16) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[(v>>12)&0xF], digits[(v>>8)&0xF], digits[(v>>4)&0xF], digits[v&0xF]})
}

// plusHeader handles EmfPlusHeader (MS-EMFPLUS 2.3.3.3).
func (e *EMF) plusHeader(flags uint16, data []byte) error {
	p := e.ensurePlus()
	if len(data) < 16 {
		return e.plusMalformed(EmfPlusRecordTypeHeader, "EmfPlusHeader truncated")
	}
	p.headerSeen = true
	p.dual = flags&0x0001 != 0
	p.emfRecordsEnabled = false
	p.version = pU32(data, 0)
	plusFlags := pU32(data, 4)
	p.video = plusFlags&0x0001 != 0
	p.dpiX = float64(pI32(data, 8))
	p.dpiY = float64(pI32(data, 12))
	if p.dpiX <= 0 {
		p.dpiX = 96
	}
	if p.dpiY <= 0 {
		p.dpiY = 96
	}
	const sig = 0xDBC01
	if p.version>>12 != sig {
		e.addDiagnostic(uint32(EmfPlusRecordTypeHeader), "unexpected EmfPlusHeader version signature")
	}
	return nil
}

// plusObject handles EmfPlusObject (MS-EMFPLUS 2.3.5.1).
func (e *EMF) plusObject(flags uint16, data []byte) error {
	p := e.ensurePlus()
	objID := int(flags & plusFlagObjMask)
	typ := int((flags >> 8) & 0x7F)
	cont := flags&0x8000 != 0
	if cont {
		// First fragment: TotalObjectSize precedes the payload.
		if len(data) < 4 {
			return e.plusMalformed(EmfPlusRecordTypeObject, "continued object missing TotalObjectSize")
		}
		total := uint64(pU32(data, 0))
		if total > uint64(e.opts.Limits.normalized().MaxRecordBytes) {
			return e.plusLimitMalformed(EmfPlusRecordTypeObject, "continued object TotalObjectSize exceeds limit")
		}
		p.pending = &plusPendingObj{typ: typ, flags: flags, id: objID, total: int(total)}
		if uint64(len(data)-4) > total {
			data = data[:4+int(total)]
		}
		p.pending.data = append(p.pending.data, data[4:]...)
	} else if p.pending != nil {
		// Continuation fragment: raw bytes appended to the pending payload,
		// bounded by the declared TotalObjectSize.
		remaining := p.pending.total - len(p.pending.data)
		if remaining > 0 && len(data) > remaining {
			data = data[:remaining]
		}
		p.pending.data = append(p.pending.data, data...)
	} else {
		// Complete single-record object payload.
		data = append([]byte(nil), data...)
	}
	if p.pending != nil {
		if len(p.pending.data) < p.pending.total {
			return nil
		}
		objID = p.pending.id
		typ = p.pending.typ
		data = p.pending.data[:p.pending.total]
		p.pending = nil
	}
	if len(data) < 4 {
		return e.plusMalformed(EmfPlusRecordTypeObject, "object payload truncated")
	}
	if lim := e.opts.Limits.MaxEMFPlusObjects; lim > 0 && typ != plusObjInvalid {
		if _, exists := p.objects[objID]; !exists && p.objCount >= lim {
			return e.plusLimitMalformed(EmfPlusRecordTypeObject, "EMF+ object count exceeds MaxEMFPlusObjects")
		}
	}
	obj, ok := parsePlusObjectLimits(data, typ, e.opts.Limits.normalized())
	if !ok {
		e.addDiagnostic(uint32(EmfPlusRecordTypeObject), "unable to decode EMF+ object type "+itoa(typ))
		p.pending = nil
		return nil
	}
	if _, exists := p.objects[objID]; !exists {
		p.objCount++
	}
	p.objects[objID] = obj
	p.pending = nil
	return nil
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// plusSaveDepthLimit bounds the EmfPlusSave stack so a stream that pushes
// without ever restoring cannot exhaust memory.
const plusSaveDepthLimit = 1024

// plusSave pushes the current graphics state (MS-EMFPLUS 2.3.7.5). The
// StackIndex payload is an arbitrary producer-assigned level, not a stack
// depth; a short payload defaults to the next stack position.
func (e *EMF) plusSave(data []byte) {
	p := e.ensurePlus()
	if len(p.saves) >= plusSaveDepthLimit {
		e.addDiagnostic(uint32(EmfPlusRecordTypeSave), "EmfPlusSave stack depth limit exceeded")
		return
	}
	level := uint32(len(p.saves))
	if len(data) >= 4 {
		level = pU32(data, 0)
	}
	p.saves = append(p.saves, plusSaveEntry{level: level, state: p.clone()})
}

func (e *EMF) plusRestore(data []byte) {
	p := e.ensurePlus()
	if len(data) < 4 || len(p.saves) == 0 {
		return
	}
	// StackIndex is the level that a previous EmfPlusSave assigned to the
	// graphics state (MS-EMFPLUS 2.3.7.4). Levels are producer-chosen: common
	// writers emit 0 for every Save/Restore pair, so look the level up from the
	// top of the stack instead of treating it as a 1-based position.
	level := pU32(data, 0)
	idx := len(p.saves) - 1
	for i := idx; i >= 0; i-- {
		if p.saves[i].level == level {
			idx = i
			break
		}
	}
	// The restored state is popped off the stack together with every state
	// saved above it. An unknown level still pops the most recent state.
	saved := p.saves[idx].state
	saves := p.saves[:idx]
	containers := p.containers
	objs := p.objects
	cnt := p.objCount
	*p = saved
	p.objects = objs
	p.objCount = cnt
	p.saves = saves
	p.containers = containers
}

func (e *EMF) plusBeginContainer(data []byte) error {
	p := e.ensurePlus()
	if len(data) < 36 {
		return e.plusMalformed(EmfPlusRecordTypeBeginContainer, "EmfPlusBeginContainer truncated")
	}
	dst := pRectF(data, 0)
	src := pRectF(data, 16)
	idx := pU32(data, 32)
	// Transform maps the destination rectangle onto the source rectangle.
	m := plusIdent()
	if dst.W != 0 && dst.H != 0 && src.W != 0 && src.H != 0 {
		sx := src.W / dst.W
		sy := src.H / dst.H
		m = plusTranslate(src.X, src.Y).mul(
			plusScale(sx, sy).mul(plusTranslate(-dst.X, -dst.Y)))
	}
	cp := p.clone()
	cp.world = m.mul(cp.world)
	p.containers = append(p.containers, plusContainer{index: idx, state: cp})
	p.world = cp.world
	return nil
}

func (e *EMF) plusBeginContainerNoParams(data []byte) error {
	p := e.ensurePlus()
	idx := pU32(data, 0)
	cp := p.clone()
	p.containers = append(p.containers, plusContainer{index: idx, state: cp})
	return nil
}

func (e *EMF) plusEndContainer(data []byte) {
	p := e.ensurePlus()
	idx := pU32(data, 0)
	for i := len(p.containers) - 1; i >= 0; i-- {
		if p.containers[i].index == idx {
			restoreFromContainer(p, i)
			return
		}
	}
	if len(p.containers) > 0 {
		restoreFromContainer(p, len(p.containers)-1)
	}
}

func restoreFromContainer(p *plusState, i int) {
	st := p.containers[i].state
	containers := p.containers[:i]
	objs := p.objects
	cnt := p.objCount
	saves := p.saves
	pending := p.pending
	*p = st
	p.objects = objs
	p.objCount = cnt
	p.saves = saves
	p.containers = containers
	p.pending = pending
}

// plusSetTSGraphics applies EmfPlusSetTSGraphics (MS-EMFPLUS 2.3.8.2).
func (e *EMF) plusSetTSGraphics(flags uint16, data []byte) {
	p := e.ensurePlus()
	p.tsActive = true
	if len(data) < 12 {
		return
	}
	p.tsAntiAlias = int(data[0])
	p.tsTextHint = int(data[1])
	p.tsCompositing = int(data[2])
	p.tsCompQuality = int(data[3])
	p.originX = int(int16(pU16(data, 4)))
	p.originY = int(int16(pU16(data, 6)))
	contrast := int(pU16(data, 8))
	if contrast > 12 {
		contrast = 12
	}
	p.tsTextContrast = contrast
	p.tsFilter = int(data[10])
	p.tsPixelOffset = int(data[11])
	// Per MS-EMFPLUS 2.3.8.2 the WorldToDevice matrix starts at offset 12.
	// Some real-world encoders emit 4 extra header bytes making the block
	// 40 bytes with the matrix at offset 16; detect that layout when no
	// palette flag is present.
	mOff := 12
	if len(data) == 40 && flags&0x0001 == 0 {
		mOff = 16
	}
	if len(data) >= mOff+24 {
		p.tsWorld = pMatrix(data, mOff)
	}
}

// plusSetTSClip applies EmfPlusSetTSClip (MS-EMFPLUS 2.3.8.1).
func (e *EMF) plusSetTSClip(flags uint16, data []byte) {
	p := e.ensurePlus()
	compressed := flags&0x8000 != 0
	numRects := int(flags & 0x7FFF)
	if numRects <= 0 {
		p.tsClip = &plusClip{op: clipOpEmpty}
		p.tsHasClip = true
		return
	}
	rects, ok := parseTSClipRects(data, numRects, compressed)
	if !ok {
		e.addDiagnostic(uint32(EmfPlusRecordTypeSetTSClip), "EmfPlusSetTSClip payload does not match NumRects")
		return
	}
	var polys [][]plusPt
	m := p.matrix()
	for _, r := range rects {
		poly := r.poly()
		for i := range poly {
			poly[i] = m.apply(poly[i])
		}
		polys = append(polys, poly)
	}
	p.tsClip = clipShape(polys, false)
	p.tsHasClip = true
	p.clip = p.tsClip
}

// parseTSClipRects decodes the rectangle array of EmfPlusSetTSClip
// (MS-EMFPLUS 2.3.8.1). The C bit selects compact 4-byte (variable-length
// differential) rectangles versus 8-byte rectangles; an absolute int32 layout
// (16 bytes per rectangle) and int8 absolute layout are also accepted for
// compatibility with real-world encoders.
func parseTSClipRects(data []byte, numRects int, compressed bool) ([]plusRectF, bool) {
	if numRects <= 0 {
		return nil, true
	}
	n64 := uint64(numRects)
	if !compressed {
		if uint64(len(data)) == n64*16 {
			return parseTSClipRectsAbsolute(data, numRects)
		}
		if uint64(len(data)) < n64*8 {
			return nil, false
		}
		rects := make([]plusRectF, 0, numRects)
		for i := 0; i < numRects; i++ {
			o := i * 8
			left := float64(int16(pU16(data, o)))
			top := float64(int16(pU16(data, o+2)))
			right := float64(int16(pU16(data, o+4)))
			bottom := float64(int16(pU16(data, o+6)))
			rects = append(rects, plusRectF{X: left, Y: top, W: right - left, H: bottom - top})
		}
		return rects, true
	}
	if rects, ok := parseTSClipRectsDelta(data, numRects); ok {
		return rects, true
	}
	if uint64(len(data)) < n64*4 {
		return nil, false
	}
	rects := make([]plusRectF, 0, numRects)
	for i := 0; i < numRects; i++ {
		o := i * 4
		left := float64(int8(data[o]))
		top := float64(int8(data[o+1]))
		right := float64(int8(data[o+2]))
		bottom := float64(int8(data[o+3]))
		rects = append(rects, plusRectF{X: left, Y: top, W: right - left, H: bottom - top})
	}
	return rects, true
}

// parseTSClipRectsDelta decodes rows of differential coordinates: each value is
// 1 byte (high bit 0x80 set, signed 7-bit) or 2 bytes (15-bit signed); each
// rectangle is left/top/right deltas from the previous rectangle, and bottom is
// a delta from the rectangle's top.
func parseTSClipRectsDelta(data []byte, numRects int) ([]plusRectF, bool) {
	o := 0
	var prevLeft, prevTop, prevRight float64
	rects := make([]plusRectF, 0, numRects)
	read := func() (float64, bool) {
		if o >= len(data) {
			return 0, false
		}
		c := data[o]
		if c&0x80 != 0 {
			o++
			v := int32(c & 0x7F)
			if v >= 64 {
				v -= 128
			}
			return float64(v), true
		}
		if o+2 > len(data) {
			return 0, false
		}
		v := int32(uint32(c&0x7F)<<8 | uint32(data[o+1]))
		o += 2
		if v >= 16384 {
			v -= 32768
		}
		return float64(v), true
	}
	for i := 0; i < numRects; i++ {
		dl, ok1 := read()
		dt, ok2 := read()
		dr, ok3 := read()
		db, ok4 := read()
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return nil, false
		}
		left, top, right := prevLeft+dl, prevTop+dt, prevRight+dr
		bottom := top + db
		rects = append(rects, plusRectF{X: left, Y: top, W: right - left, H: bottom - top})
		prevLeft, prevTop, prevRight = left, top, right
	}
	return rects, true
}

// parseTSClipRectsAbsolute accepts the non-standard absolute int32 rectangle
// layout emitted by some encoders for EmfPlusSetTSClip.
func parseTSClipRectsAbsolute(data []byte, numRects int) ([]plusRectF, bool) {
	if numRects <= 0 || uint64(len(data)) < uint64(numRects)*16 {
		return nil, false
	}
	rects := make([]plusRectF, 0, numRects)
	for i := 0; i < numRects; i++ {
		o := i * 16
		left := float64(pI32(data, o))
		top := float64(pI32(data, o+4))
		right := float64(pI32(data, o+8))
		bottom := float64(pI32(data, o+12))
		rects = append(rects, plusRectF{X: left, Y: top, W: right - left, H: bottom - top})
	}
	return rects, true
}

// ----- Drawing record handlers -----

func (e *EMF) plusBrushFor(flags uint16, id int) *plusBrush {
	p := e.ensurePlus()
	obj, ok := p.objects[id]
	if ok && obj.brush != nil {
		return obj.brush
	}
	return &plusBrush{kind: plusBrushSolid, solid: color.RGBA{A: 0}}
}

func (e *EMF) plusColorBrush(flags uint16, id int) *plusBrush {
	if flags&plusFlagS != 0 {
		return &plusBrush{kind: plusBrushSolid, solid: pARGB(uint32(id))}
	}
	return e.plusBrushFor(flags, id)
}

func (e *EMF) plusPenFor(id int) *plusPen {
	p := e.ensurePlus()
	obj, ok := p.objects[id]
	if ok && obj.pen != nil {
		return obj.pen
	}
	return &plusPen{width: 1, brush: plusBrush{kind: plusBrushSolid, solid: color.RGBA{0, 0, 0, 255}}}
}

func (e *EMF) plusPathFor(id int) *plusPath {
	p := e.ensurePlus()
	obj, ok := p.objects[id]
	if ok && obj.path != nil {
		return obj.path
	}
	return nil
}

func (e *EMF) plusImageFor(id int) *plusImage {
	p := e.ensurePlus()
	obj, ok := p.objects[id]
	if ok && obj.image != nil {
		return obj.image
	}
	return nil
}

func (e *EMF) resizeOf(flags uint16, data []byte, off int) plusRectF {
	if flags&plusFlagC != 0 {
		return pRect(data, off)
	}
	return pRectF(data, off)
}

func (e *EMF) plusClear(data []byte) {
	if len(data) < 4 {
		return
	}
	c := pColor(data, 0)
	if cv := e.plusCanvas(); cv != nil {
		cv.plusClear(e.plusDevClip(), c)
		return
	}
	// Fallback: clear is not applicable to GDI devices.
}

func (e *EMF) plusFillRects(flags uint16, data []byte) error {
	if len(data) < 8 {
		return nil
	}
	id := int(pU32(data, 0))
	count := int(pU32(data, 4))
	if count < 0 || count > e.opts.Limits.normalized().MaxPoints {
		return nil
	}
	br := e.plusColorBrush(flags, id)
	var polys [][]plusPt
	o := 8
	for i := 0; i < count; i++ {
		var r plusRectF
		if flags&plusFlagC != 0 {
			if o+8 > len(data) {
				break
			}
			r = pRect(data, o)
			o += 8
		} else {
			if o+16 > len(data) {
				break
			}
			r = pRectF(data, o)
			o += 16
		}
		polys = append(polys, r.poly())
	}
	e.fillPlus(polys, false, br)
	return nil
}

func (e *EMF) fillPlus(polys [][]plusPt, evenOdd bool, br *plusBrush) {
	p := e.ensurePlus()
	if cv := e.plusCanvas(); cv != nil {
		_ = p
		cv.plusFillPolys(e.plusDevPolys(polys), evenOdd, br, e.plusDevClip())
		return
	}
	// Fallback to GDI device polygon fill using the GDI DC brush.
	dev := e.device()
	for _, poly := range polys {
		if len(poly) < 3 {
			continue
		}
		pts := make([]PointL, len(poly))
		for i, q := range poly {
			pts[i] = PointL{X: int32(math.Round(q.X)), Y: int32(math.Round(q.Y))}
		}
		dev.fillPolygon(pts)
	}
}

func (e *EMF) plusDevPolys(polys [][]plusPt) [][]plusPt {
	p := e.ensurePlus()
	out := make([][]plusPt, len(polys))
	scale := e.plusPixelScale()
	for i, poly := range polys {
		np := make([]plusPt, len(poly))
		for j, q := range poly {
			d := p.dev(q)
			np[j] = plusPt{d.X * scale, d.Y * scale}
		}
		out[i] = np
	}
	return out
}

func (e *EMF) plusDevSegs(segs []plusCurve) []plusCurve {
	p := e.ensurePlus()
	scale := e.plusPixelScale()
	out := make([]plusCurve, len(segs))
	for i, s := range segs {
		mapPt := func(q plusPt) plusPt {
			d := p.dev(q)
			return plusPt{d.X * scale, d.Y * scale}
		}
		out[i] = plusCurve{start: mapPt(s.start), c1: mapPt(s.c1), c2: mapPt(s.c2), end: mapPt(s.end), isCurve: s.isCurve}
	}
	return out
}

func (e *EMF) plusDrawRects(flags uint16, data []byte) error {
	if len(data) < 4 {
		return nil
	}
	pen := e.plusPenFor(int(flags & plusFlagObjMask))
	count := int(pU32(data, 0))
	if count < 0 || count > e.opts.Limits.normalized().MaxPoints {
		return nil
	}
	o := 4
	var segs []plusCurve
	for i := 0; i < count; i++ {
		var r plusRectF
		if flags&plusFlagC != 0 {
			if o+8 > len(data) {
				break
			}
			r = pRect(data, o)
			o += 8
		} else {
			if o+16 > len(data) {
				break
			}
			r = pRectF(data, o)
			o += 16
		}
		pts := r.poly()
		for j := 0; j < 4; j++ {
			segs = append(segs, plusCurve{start: pts[j], end: pts[(j+1)%4]})
		}
	}
	e.strokePlus(segs, pen)
	return nil
}

func (e *EMF) strokePlus(segs []plusCurve, pen *plusPen) {
	p := e.ensurePlus()
	if cv := e.plusCanvas(); cv != nil {
		cv.plusStrokeCurves(e.plusDevSegs(segs), pen, e.plusDevClip(), p.matrix())
		return
	}
	dev := e.device()
	// Flatten into polylines and draw through GDI device.
	var pts []PointL
	for _, s := range segs {
		a := p.dev(s.start)
		b := p.dev(s.end)
		pts = append(pts, PointL{X: int32(math.Round(a.X)), Y: int32(math.Round(a.Y))},
			PointL{X: int32(math.Round(b.X)), Y: int32(math.Round(b.Y))})
	}
	if len(pts) >= 2 {
		dev.strokePolyline(pts)
	}
}

func (e *EMF) plusPointsAt(flags uint16, data []byte, off, count int) ([]plusPt, int) {
	if count < 0 || count > e.opts.Limits.normalized().MaxPoints {
		return nil, off
	}
	return pPoints(data, off, count, flags)
}

func (e *EMF) plusFillPolygon(flags uint16, data []byte) error {
	if len(data) < 8 {
		return nil
	}
	br := e.plusColorBrush(flags, int(pU32(data, 0)))
	count := int(pU32(data, 4))
	pts, _ := e.plusPointsAt(flags, data, 8, count)
	if len(pts) < 3 {
		return nil
	}
	e.fillPlus([][]plusPt{pts}, false, br)
	return nil
}

func (e *EMF) plusDrawLines(flags uint16, data []byte) error {
	if len(data) < 4 {
		return nil
	}
	pen := e.plusPenFor(int(flags & plusFlagObjMask))
	count := int(pU32(data, 0))
	pts, _ := e.plusPointsAt(flags, data, 4, count)
	if len(pts) < 2 {
		return nil
	}
	var segs []plusCurve
	for i := 1; i < len(pts); i++ {
		segs = append(segs, plusCurve{start: pts[i-1], end: pts[i]})
	}
	if flags&plusFlagL != 0 {
		segs = append(segs, plusCurve{start: pts[len(pts)-1], end: pts[0]})
	}
	e.strokePlus(segs, pen)
	return nil
}

func (e *EMF) plusFillEllipse(flags uint16, data []byte) error {
	need := 4 + 16
	if flags&plusFlagC != 0 {
		need = 4 + 8
	}
	if len(data) < need {
		return nil
	}
	br := e.plusColorBrush(flags, int(pU32(data, 0)))
	r := e.resizeOf(flags, data, 4)
	poly := ellipsePlusPoly(r, 72)
	e.fillPlus([][]plusPt{poly}, false, br)
	return nil
}

func (e *EMF) plusDrawEllipse(flags uint16, data []byte) error {
	need := 16
	if flags&plusFlagC != 0 {
		need = 8
	}
	if len(data) < need {
		return nil
	}
	pen := e.plusPenFor(int(flags & plusFlagObjMask))
	r := e.resizeOf(flags, data, 0)
	poly := ellipsePlusPoly(r, 72)
	var segs []plusCurve
	for i := 1; i < len(poly); i++ {
		segs = append(segs, plusCurve{start: poly[i-1], end: poly[i]})
	}
	e.strokePlus(segs, pen)
	return nil
}

func ellipsePlusPoly(r plusRectF, segs int) []plusPt {
	if segs < 8 {
		segs = 8
	}
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	rx := math.Abs(r.W) / 2
	ry := math.Abs(r.H) / 2
	out := make([]plusPt, 0, segs+1)
	for i := 0; i <= segs; i++ {
		t := 2 * math.Pi * float64(i) / float64(segs)
		out = append(out, plusPt{cx + rx*math.Cos(t), cy + ry*math.Sin(t)})
	}
	return out
}

func (e *EMF) plusFillPie(flags uint16, data []byte) error {
	need := 12 + 16
	if flags&plusFlagC != 0 {
		need = 12 + 8
	}
	if len(data) < need {
		return nil
	}
	br := e.plusColorBrush(flags, int(pU32(data, 0)))
	start := math.Mod(pF32(data, 4), 360)
	sweep := clampFloat(pF32(data, 8), -360, 360)
	r := e.resizeOf(flags, data, 12)
	poly := piePlusPoly(r, start, sweep, 72)
	e.fillPlus([][]plusPt{poly}, false, br)
	return nil
}

func piePlusPoly(r plusRectF, start, sweep float64, segs int) []plusPt {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	rx := math.Abs(r.W) / 2
	ry := math.Abs(r.H) / 2
	norm := func(a float64) float64 {
		a = math.Mod(a, 360)
		if a < 0 {
			a += 360
		}
		return a
	}
	a0 := norm(start)
	// Positive angles sweep clockwise in EMF+ (Y-down space).
	steps := int(math.Ceil(math.Abs(sweep) / 360 * float64(segs)))
	if steps < 2 {
		steps = 2
	}
	out := make([]plusPt, 0, steps+2)
	out = append(out, plusPt{cx, cy})
	for i := 0; i <= steps; i++ {
		ang := (a0 + sweep*float64(i)/float64(steps)) * math.Pi / 180
		out = append(out, plusPt{cx + rx*math.Cos(ang), cy + ry*math.Sin(ang)})
	}
	return out
}

func (e *EMF) plusDrawPie(flags uint16, data []byte, arcOnly bool) error {
	need := 8 + 16
	if flags&plusFlagC != 0 {
		need = 8 + 8
	}
	if len(data) < need {
		return nil
	}
	pen := e.plusPenFor(int(flags & plusFlagObjMask))
	start := math.Mod(pF32(data, 0), 360)
	sweep := clampFloat(pF32(data, 4), -360, 360)
	r := e.resizeOf(flags, data, 8)
	segs := pieArcSegs(r, start, sweep, 72)
	if !arcOnly {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		segs = append([]plusCurve{{start: plusPt{cx, cy}, end: segs[0].start}}, segs...)
		segs = append(segs, plusCurve{start: segs[len(segs)-1].end, end: plusPt{cx, cy}})
	}
	e.strokePlus(segs, pen)
	return nil
}

func pieArcSegs(r plusRectF, start, sweep float64, segs int) []plusCurve {
	poly := piePlusPoly(r, start, sweep, segs)
	// skip center point
	pts := poly[1:]
	out := make([]plusCurve, 0, len(pts)-1)
	for i := 1; i < len(pts); i++ {
		out = append(out, plusCurve{start: pts[i-1], end: pts[i]})
	}
	return out
}

func (e *EMF) plusFillPathObject(flags uint16, data []byte, isRegion bool) error {
	p := e.ensurePlus()
	if len(data) < 4 {
		return nil
	}
	br := e.plusColorBrush(flags, int(pU32(data, 0)))
	id := int(flags & plusFlagObjMask)
	obj, ok := p.objects[id]
	if !ok {
		return nil
	}
	if isRegion {
		if obj.region != nil {
			cl := regionClipFromNode(obj.region, plusIdent())
			e.fillPlus(cl.polys, cl.evenOdd, br)
		}
		return nil
	}
	if obj.path != nil {
		e.fillPlus(pathPolys(obj.path), false, br)
	}
	return nil
}

func (e *EMF) plusDrawPath(flags uint16, data []byte) error {
	p := e.ensurePlus()
	if len(data) < 4 {
		return nil
	}
	// MS-EMFPLUS 2.3.4.11: PenId at offset 0, Path ObjectID in flags low byte.
	pen := e.plusPenFor(int(pU32(data, 0)))
	id := int(flags & plusFlagObjMask)
	if obj, ok := p.objects[id]; ok && obj.path != nil {
		e.strokePlus(pathSegments(obj.path), pen)
	}
	return nil
}

func (e *EMF) plusStrokeFillPath(flags uint16, data []byte) error {
	// MS-EMFPLUS 2.3.4.22: the record data holds up to three EmfPlusARGB-indexed
	// arguments (PenId, BrushId, PathId); 0xFFFFFFFF marks an unused slot.
	// DataSize 8 carries pen+brush; DataSize 12 carries pen+brush+path.
	if len(data) < 4 {
		return nil
	}
	var argPen, argBrush, argPath = -1, -1, -1
	argPen = int(int32(pU32(data, 0)))
	if len(data) >= 8 {
		argBrush = int(int32(pU32(data, 4)))
	}
	if len(data) >= 12 {
		argPath = int(int32(pU32(data, 8)))
	}
	_ = flags
	// Path object: prefer explicit PathId argument, then flags ObjectID.
	var path *plusPath
	if argPath >= 0 {
		path = e.plusPathFor(argPath)
	}
	if path == nil {
		path = e.plusPathFor(int(flags & plusFlagObjMask))
	}
	if path == nil {
		return nil
	}
	var br *plusBrush
	switch {
	case argBrush >= 0:
		br = e.plusBrushFor(flags, argBrush)
	case argBrush == -1 && argPen >= 0:
		// Single-argument form: BrushId shares the pen slot only when the
		// flags S bit marks an inline ARGB value.
		if flags&plusFlagS != 0 {
			br = &plusBrush{kind: plusBrushSolid, solid: pARGB(uint32(argPen))}
		}
	}
	if br == nil {
		br = e.plusBrushFor(flags, argBrush)
	}
	var pen *plusPen
	if argPen >= 0 {
		pen = e.plusPenFor(argPen)
	} else {
		pen = e.plusPenFor(int(flags & plusFlagObjMask))
	}
	e.fillPlus(pathPolys(path), false, br)
	e.strokePlus(pathSegments(path), pen)
	return nil
}

func (e *EMF) plusFillClosedCurve(flags uint16, data []byte) error {
	if len(data) < 12 {
		return nil
	}
	br := e.plusColorBrush(flags, int(pU32(data, 0)))
	tension := pF32(data, 4)
	count := int(pU32(data, 8))
	pts, _ := e.plusPointsAt(flags, data, 12, count)
	if len(pts) < 3 || !splineOutputWithinLimit(len(pts), e.opts.Limits.normalized().MaxPathPoints) {
		return nil
	}
	poly := closedCardinal(pts, tension)
	e.fillPlus([][]plusPt{poly}, flags&plusFlagW == 0, br)
	return nil
}

func closedCardinal(pts []plusPt, tension float64) []plusPt {
	return cardinalSpline(pts, tension, true)
}

func cardinalSpline(pts []plusPt, tension float64, closed bool) []plusPt {
	n := len(pts)
	if n < 2 {
		return pts
	}
	// GDI+ tension: 0.5 = standard cardinal, 0 = straight lines.
	t := tension * 0.5
	if t < 0 {
		t = 0
	}
	if t > 0.5 {
		t = 0.5
	}
	out := make([]plusPt, 0, n*8)
	at := func(i int) plusPt {
		if closed {
			i = ((i % n) + n) % n
			return pts[i]
		}
		if i < 0 {
			return pts[0]
		}
		if i >= n {
			return pts[n-1]
		}
		return pts[i]
	}
	last := n - 1
	if closed {
		last = n
	}
	for i := 0; i < last; i++ {
		p0 := at(i - 1)
		p1 := at(i)
		p2 := at(i + 1)
		p3 := at(i + 2)
		c1 := plusPt{p1.X + t*(p2.X-p0.X), p1.Y + t*(p2.Y-p0.Y)}
		c2 := plusPt{p2.X - t*(p3.X-p1.X), p2.Y - t*(p3.Y-p1.Y)}
		out = append(out, flattenCubicF(p1, c1, c2, p2)...)
	}
	return out
}

// splineOutputWithinLimit reports whether a cardinal spline over count input
// points (at most 8 output points per input point) fits in maxPts.
func splineOutputWithinLimit(count, maxPts int) bool {
	return maxPts <= 0 || count <= maxPts/8
}

func (e *EMF) plusDrawClosedCurve(flags uint16, data []byte) error {
	if len(data) < 8 {
		return nil
	}
	pen := e.plusPenFor(int(flags & plusFlagObjMask))
	tension := pF32(data, 0)
	count := int(pU32(data, 4))
	pts, _ := e.plusPointsAt(flags, data, 8, count)
	if len(pts) < 3 || !splineOutputWithinLimit(len(pts), e.opts.Limits.normalized().MaxPathPoints) {
		return nil
	}
	poly := closedCardinal(pts, tension)
	var segs []plusCurve
	for i := 1; i < len(poly); i++ {
		segs = append(segs, plusCurve{start: poly[i-1], end: poly[i]})
	}
	e.strokePlus(segs, pen)
	return nil
}

func (e *EMF) plusDrawCurve(flags uint16, data []byte) error {
	if len(data) < 16 {
		return nil
	}
	pen := e.plusPenFor(int(flags & plusFlagObjMask))
	tension := pF32(data, 0)
	offset := int(pU32(data, 4))
	numSegments := int(pU32(data, 8))
	count := int(pU32(data, 12))
	if count < 2 || offset < 0 || numSegments < 1 || count > e.opts.Limits.normalized().MaxPoints {
		return nil
	}
	pts, _ := e.plusPointsAt(flags, data, 16, count)
	if len(pts) < 2 {
		return nil
	}
	// Offset selects the element of PointData that begins the spline.
	if offset > 0 {
		if offset < len(pts) {
			pts = pts[offset:]
		} else {
			return nil
		}
	}
	if numSegments+1 < len(pts) {
		pts = pts[:numSegments+1]
	}
	if !splineOutputWithinLimit(len(pts), e.opts.Limits.normalized().MaxPathPoints) {
		return nil
	}
	open := cardinalSpline(pts, tension, false)
	var segs []plusCurve
	for i := 1; i < len(open); i++ {
		segs = append(segs, plusCurve{start: open[i-1], end: open[i]})
	}
	e.strokePlus(segs, pen)
	return nil
}

func (e *EMF) plusDrawBeziers(flags uint16, data []byte) error {
	if len(data) < 4 {
		return nil
	}
	pen := e.plusPenFor(int(flags & plusFlagObjMask))
	count := int(pU32(data, 0))
	if count < 4 || count > e.opts.Limits.normalized().MaxPoints {
		return nil
	}
	pts, _ := e.plusPointsAt(flags, data, 4, count)
	if len(pts) < 4 || len(pts)%3 != 1 {
		return nil
	}
	var segs []plusCurve
	for i := 0; i+3 < len(pts); i += 3 {
		segs = append(segs, plusCurve{start: pts[i], c1: pts[i+1], c2: pts[i+2], end: pts[i+3], isCurve: true})
	}
	e.strokePlus(segs, pen)
	return nil
}

func imageFromPlus(im *plusImage) image.Image {
	if im == nil {
		return nil
	}
	return im.img
}

func (e *EMF) plusDrawImage(flags uint16, data []byte) error {
	need := 24 + 16
	if flags&plusFlagC != 0 {
		need = 24 + 8
	}
	if len(data) < need {
		return nil
	}
	if int(pU32(data, 4)) != plusUnitPixel {
		e.addDiagnostic(uint32(EmfPlusRecordTypeDrawImage), "EmfPlusDrawImage SrcUnit must be UnitPixel")
		return nil
	}
	imgID := int(flags & plusFlagObjMask)
	attrsID := int(pU32(data, 0))
	src := plusRectF{X: pF32(data, 8), Y: pF32(data, 12), W: pF32(data, 16), H: pF32(data, 20)}
	dst := e.resizeOf(flags, data, 24)
	im := e.plusImageFor(imgID)
	if im == nil || im.img == nil {
		return nil
	}
	return e.drawPlusImage(im, dst.poly(), src, attrsID)
}

func (e *EMF) drawPlusImage(im *plusImage, dst []plusPt, src plusRectF, attrsID int) error {
	p := e.ensurePlus()
	var attrs *plusImageAttrs
	if obj, ok := p.objects[attrsID]; ok && obj.imgAttr != nil {
		attrs = obj.imgAttr
	}
	cv := e.plusCanvas()
	if cv == nil {
		return nil
	}
	var corners [4]plusPt
	for i := 0; i < 4; i++ {
		d := p.dev(dst[i])
		scale := e.plusPixelScale()
		corners[i] = plusPt{d.X * scale, d.Y * scale}
	}
	cv.plusDrawImage(im.img, corners, src, attrs, e.plusDevClip())
	return nil
}

func (e *EMF) plusDrawImagePoints(flags uint16, data []byte) error {
	if len(data) < 28 {
		return nil
	}
	if int(pU32(data, 4)) != plusUnitPixel {
		e.addDiagnostic(uint32(EmfPlusRecordTypeDrawImagePoints), "EmfPlusDrawImagePoints SrcUnit must be UnitPixel")
		return nil
	}
	attrsID := int(pU32(data, 0))
	src := plusRectF{X: pF32(data, 8), Y: pF32(data, 12), W: pF32(data, 16), H: pF32(data, 20)}
	count := int(pU32(data, 24))
	if count != 3 {
		return nil
	}
	if flags&plusFlagE != 0 {
		// An effect object must have been supplied by EmfPlusSerializableObject;
		// the image is still drawn with the base transform when unavailable.
		e.addDiagnostic(uint32(EmfPlusRecordTypeDrawImagePoints), "EmfPlusDrawImagePoints effect flag set without serialized effect")
	}
	pts, _ := e.plusPointsAt(flags, data, 28, 3)
	if len(pts) < 3 {
		return nil
	}
	// Upper-left, upper-right, lower-left; derive lower-right.
	p0, p1, p2 := pts[0], pts[1], pts[2]
	p3 := plusPt{p1.X + p2.X - p0.X, p1.Y + p2.Y - p0.Y}
	im := e.plusImageFor(int(flags & plusFlagObjMask))
	if im == nil || im.img == nil {
		return nil
	}
	return e.drawPlusImage(im, []plusPt{p0, p1, p3, p2}, src, attrsID)
}

func (e *EMF) plusDrawString(flags uint16, data []byte) error {
	if len(data) < 28 {
		return nil
	}
	p := e.ensurePlus()
	br := e.plusColorBrush(flags, int(pU32(data, 0)))
	formatID := int(pU32(data, 4))
	length := int(pU32(data, 8))
	if length < 0 || length > e.opts.Limits.normalized().MaxStringLen {
		return nil
	}
	if 28+uint64(length)*2 > uint64(len(data)) {
		return nil
	}
	layout := pRectF(data, 12)
	u := make([]uint16, length)
	for i := 0; i < length; i++ {
		u[i] = pU16(data, 28+i*2)
	}
	text := string(utf16.Decode(u))
	fontID := int(flags & plusFlagObjMask)
	font := &plusFont{emSize: 12, family: "Microsoft YaHei"}
	if obj, ok := p.objects[fontID]; ok && obj.font != nil {
		font = obj.font
	}
	var format *plusStringFormat
	if obj, ok := p.objects[formatID]; ok && obj.fmt != nil {
		format = obj.fmt
	}
	cv := e.plusCanvas()
	if cv == nil {
		return nil
	}
	cv.plusDrawString(text, font, br, e.plusDevRect(layout), format, e.plusDevClip())
	return nil
}

func (e *EMF) plusDrawDriverString(flags uint16, data []byte) error {
	if len(data) < 16 {
		return nil
	}
	p := e.ensurePlus()
	br := e.plusColorBrush(flags, int(pU32(data, 0)))
	options := int(pU32(data, 4))
	matrixPresent := pU32(data, 8)
	glyphCount := int(pU32(data, 12))
	lim := e.opts.Limits.normalized()
	if glyphCount < 0 || glyphCount > lim.MaxPoints || glyphCount > lim.MaxStringLen {
		return nil
	}
	if glyphCount == 0 {
		return nil
	}
	glyphOff := 16
	posOff := uint64(glyphOff) + uint64(glyphCount)*2
	if posOff+uint64(glyphCount)*8 < posOff || posOff+uint64(glyphCount)*8 > uint64(len(data)) {
		return nil
	}
	u := make([]uint16, glyphCount)
	for i := 0; i < glyphCount; i++ {
		u[i] = pU16(data, glyphOff+i*2)
	}
	text := string(utf16.Decode(u))
	fontID := int(flags & plusFlagObjMask)
	font := &plusFont{emSize: 12, family: "Microsoft YaHei"}
	if obj, ok := p.objects[fontID]; ok && obj.font != nil {
		font = obj.font
	}
	var m plusMatrix
	if matrixPresent == 1 {
		matOff := posOff + uint64(glyphCount)*8
		if matOff+24 < matOff || matOff+24 > uint64(len(data)) {
			return nil
		}
		m = pMatrix(data, int(matOff))
	}
	pos, _ := pPoints(data, int(posOff), glyphCount, 0)
	origin := pos[0]
	if matrixPresent == 1 {
		origin = m.apply(origin)
		if sc, _, _ := matrixScale(m); sc > 0 && sc != 1 {
			cp := *font
			cp.emSize *= sc
			font = &cp
		}
	}
	_ = options
	// Only the first glyph position is required when the realized-advance
	// option is set; other layouts advance glyph by glyph from the first one.
	cv := e.plusCanvas()
	if cv == nil {
		return nil
	}
	layout := plusRectF{X: origin.X, Y: origin.Y, W: 1e9, H: font.emSize * 1.5}
	sc := e.plusPixelScale()
	layout.X *= sc
	layout.Y *= sc
	layout.W *= sc
	layout.H *= sc
	cv.plusDrawString(text, font, br, layout, nil, e.plusDevClip())
	return nil
}

// matrixScale returns the approximate uniform scale factor of m.
func matrixScale(m plusMatrix) (float64, float64, bool) {
	sx := math.Hypot(m.M11, m.M12)
	sy := math.Hypot(m.M21, m.M22)
	return sx, sy, sx > 0 && sy > 0
}
