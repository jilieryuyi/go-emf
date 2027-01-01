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
	case EMR_SETPIXELV, EMR_MOVETOEX, EMR_LINETO, EMR_ELLIPSE, EMR_RECTANGLE,
		EMR_ROUNDRECT, EMR_FILLPATH, EMR_STROKEANDFILLPATH, EMR_STROKEPATH,
		EMR_BEGINPATH, EMR_ENDPATH, EMR_CLOSEFIGURE, EMR_FLATTENPATH,
		EMR_WIDENPATH, EMR_ABORTPATH:
		return e.playFixedGeomRecord(typ, rec)
	case EMR_SETMAPMODE, EMR_SETWINDOWEXTEX, EMR_SETWINDOWORGEX,
		EMR_SETVIEWPORTEXTEX, EMR_SETVIEWPORTORGEX, EMR_SCALEWINDOWEXTEX,
		EMR_SCALEVIEWPORTEXTEX, EMR_SETBKCOLOR, EMR_SETTEXTCOLOR,
		EMR_SETBKMODE, EMR_SETPOLYFILLMODE, EMR_SETTEXTALIGN, EMR_SETROP2,
		EMR_SETSTRETCHBLTMODE, EMR_SETARCDIRECTION, EMR_SETMITERLIMIT,
		EMR_SETMAPPERFLAGS, EMR_SETBRUSHORGEX, EMR_SETWORLDTRANSFORM,
		EMR_MODIFYWORLDTRANSFORM, EMR_SETLAYOUT, EMR_SETTEXTJUSTIFICATION,
		EMR_SETICMMODE:
		return e.playStateRecord(typ, rec)
	case EMR_SETCOLORADJUSTMENT:
		return e.playSetColorAdjustment(rec)
	case EMR_SAVEDC:
		return e.playRestoreDC(EMR_SAVEDC, rec)
	case EMR_RESTOREDC:
		return e.playRestoreDC(EMR_RESTOREDC, rec)
	case EMR_INTERSECTCLIPRECT, EMR_EXCLUDECLIPRECT, EMR_OFFSETCLIPRGN,
		EMR_SETMETARGN, EMR_EXTSELECTCLIPRGN:
		return e.playClipRecord(typ, rec)
	case EMR_SELECTCLIPPATH:
		if len(rec) < 12 {
			return e.clipSemanticFailure(typ, ErrTruncated, "SELECTCLIPPATH record truncated")
		}
		if len(rec) != 12 {
			return e.clipSemanticFailure(typ, ErrInvalidEMF, "SELECTCLIPPATH must have exactly a 12-byte header and mode")
		}
		if binary.LittleEndian.Uint32(rec[4:8]) != uint32(len(rec)) {
			return e.clipSemanticFailure(typ, ErrInvalidEMF, "SELECTCLIPPATH Size does not match record length")
		}
		mode := binary.LittleEndian.Uint32(rec[8:12])
		if mode < uint32(RgnAnd) || mode > uint32(RgnCopy) {
			return e.clipSemanticFailure(typ, ErrInvalidEMF, "invalid SELECTCLIPPATH RegionCombineMode")
		}
		// MS-EMF §2.3.5.27 SELECTCLIPPATH: converts the current path to a
		// region and combines it with the DC clipping region using mode.
		// The path itself is not consumed or cleared.
		return e.selectClipPath(mode)
	case EMR_CREATEBRUSHINDIRECT, EMR_CREATEPEN, EMR_SELECTOBJECT, EMR_DELETEOBJECT:
		return e.playObjectRecord(typ, rec)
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
	case EMR_EXTFLOODFILL:
		return e.playExtFloodFill(rec)
	case EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN:
		return e.playRegionOp(typ, rec)
	case EMR_CREATEPALETTE:
		return e.playCreatePalette(rec, lim.MaxObjects)
	case EMR_SELECTPALETTE:
		return e.playSelectPalette(rec)
	case EMR_SETPALETTEENTRIES:
		return e.playSetPaletteEntries(rec)
	case EMR_RESIZEPALETTE:
		return e.playResizePalette(rec)
	case EMR_REALIZEPALETTE, EMR_COLORCORRECTPALETTE:
		return e.playPaletteEffectRecord(typ, rec)
	case EMR_CREATECOLORSPACE, EMR_CREATECOLORSPACEW:
		if len(rec) >= 20 {
			ih := binary.LittleEndian.Uint32(rec[8:12])
			// 仅登记有限的颜色空间对象身份；不解析 LogColorSpace/W 或 ICC profile。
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
	case EMR_NAMEDESCAPE, EMR_DRAWESCAPE, EMR_EXTESCAPE,
		EMR_GLSRECORD, EMR_GLSBOUNDEDRECORD, EMR_PIXELFORMAT,
		EMR_FORCEUFIMAPPING, EMR_SETLINKEDUFIS, EMR_COLORMATCHTOTARGETW,
		EMR_SETICMPROFILEA, EMR_SETICMPROFILEW:
		return e.playEscapeEffectRecord(typ, rec)
	default:
		return e.unsupported(typ)
	}
	return nil
}

// playRestoreDC requires SAVEDC to have exactly its 8-byte generic header and
// RESTOREDC to supply the signed negative relative selector mandated by MS-EMF.
func (e *EMF) playRestoreDC(typ uint32, rec []byte) error {
	if typ == EMR_SAVEDC {
		if len(rec) != 8 {
			return e.clipSemanticFailure(typ, ErrInvalidEMF, "SAVEDC must have an 8-byte header and no parameters")
		}
		e.dc.saveDC()
		return nil
	}
	if len(rec) < 12 {
		return e.clipSemanticFailure(typ, ErrTruncated, "RESTOREDC record truncated")
	}
	if len(rec) != 12 {
		return e.clipSemanticFailure(typ, ErrInvalidEMF, "RESTOREDC must have exactly its 12-byte header and selector")
	}
	n := int32(binary.LittleEndian.Uint32(rec[8:12]))
	// MS-EMF §2.3.11.6 RESTOREDC: SavedDC is a signed relative selector.
	// The local DC stack accepts negative relative and negative absolute
	// selectors; non-negative values are rejected here to avoid mixing the
	// two conventions so that -1 always means the most recent saved state.
	if n >= 0 {
		return e.clipSemanticFailure(typ, ErrInvalidEMF, "RESTOREDC SavedDC must be negative")
	}
	if n == math.MinInt32 {
		// Avoid int overflow on 32-bit targets while still rejecting it as a
		// missing saved state below.
		return e.clipSemanticFailure(typ, ErrInvalidEMF, "RESTOREDC refers to a missing saved state")
	}
	if !e.dc.restoreDC(n) {
		return e.clipSemanticFailure(typ, ErrInvalidEMF, "RESTOREDC refers to a missing saved state")
	}
	return nil
}

func (e *EMF) clipSemanticFailure(typ uint32, kind error, msg string) error {
	if !e.opts.Strict {
		e.addDiagnostic(typ, msg)
		return nil
	}
	return malformed(kind, e.off, e.idx, typ, msg)
}

// clipUnsupported reports a clipping operation this rectangular region model
// cannot perform exactly. Unlike a malformed record, it follows the caller's
// UnsupportedPolicy. Rejected operations never change the DC clip/meta state.
func (e *EMF) clipUnsupported(typ uint32, msg string) error {
	ue := &UnsupportedError{Feature: RecordName(typ), Offset: e.off, RecordIndex: e.idx, RecordType: typ}
	switch e.opts.UnsupportedPolicy {
	case UnsupportedFail:
		return ue
	case UnsupportedWarn:
		e.addDiagnostic(typ, msg)
	default:
		// Ignored: unsupported clipping is not applied and leaves prior state.
	}
	return nil
}

// playClipRecord validates and applies clipping records atomically. Invalid
// records never partially change either clipping or metaregion. In lenient
// mode diagnostics are emitted and the old state survives.
func (e *EMF) playClipRecord(typ uint32, rec []byte) error {
	budget := e.opts.Limits.normalized().MaxRegionRects
	fail := func(kind error, msg string) error { return e.clipSemanticFailure(typ, kind, msg) }
	fixed := func(want int) (bool, error) {
		if len(rec) < want {
			return false, fail(ErrTruncated, "clipping record truncated")
		}
		// MS-EMF §2.3.2 (Clipping Record Buffer): the parameter buffer is
		// 4-byte aligned. These records have fixed-size parameters, and their
		// total Size is also a multiple of 4. Keep strict exact-size validation
		// here rather than inventing an unaligned short padding convention.
		extra := len(rec) - want
		if extra < 0 || extra > 3 || len(rec)%4 != 0 {
			return false, fail(ErrInvalidEMF, "invalid clipping record size or alignment padding")
		}
		return true, nil
	}
	failOp := func(msg string) error { return e.clipUnsupported(typ, msg) }
	switch typ {
	case EMR_EXCLUDECLIPRECT, EMR_INTERSECTCLIPRECT:
		if ok, err := fixed(24); !ok || err != nil {
			return err
		}
		r := readRectL(rec, 8)
		if r.Left >= r.Right || r.Top >= r.Bottom {
			return fail(ErrInvalidEMF, "clipping rectangle is empty or inverted")
		}
		// Implementation boundary: region geometry is half-open
		// [left,right) x [top,bottom). INTERSECT explicitly excludes the
		// lower/right edges. EXCLUDE's prose has conflicting intersection/
		// exclusion wording about those edges, so this model is a documented
		// conservative choice rather than a claim of exact GDI pixel parity.
		// In particular, both operations treat the given rectangle as the
		// half-open cell set above, with EXCLUDE removing exactly that set.
		if typ == EMR_EXCLUDECLIPRECT {
			if e.dc.clipExpr != nil {
				next := &clipNode{op: gdiClipDiff, a: e.dc.clipExpr, b: clipRectsNode([]RectL{r})}
				e.dc.commitClipExpr(next)
				return nil
			}
			if e.dc.clip == nil {
				// The unbounded implementation default has no finite rectangle
				// decomposition; its complement is also unbounded.
				return failOp("excluding from the unbounded default clip is not representable")
			}
			out, err := combineRegion(e.dc.clip, &regionObj{rects: []RectL{r}}, uint32(RgnDiff), budget)
			if err != nil {
				return fail(ErrResourceLimit, "exclude clip exceeds region budget")
			}
			e.dc.clip = out
			return nil
		}
		if e.dc.clipExpr != nil {
			next := &clipNode{op: gdiClipAnd, a: e.dc.clipExpr, b: clipRectsNode([]RectL{r})}
			e.dc.commitClipExpr(next)
			return nil
		}
		// Intersecting the unbounded implementation default with a finite
		// rectangle yields that finite rectangle.
		if e.dc.clip == nil {
			out, err := canonicalRegion([]RectL{r}, budget)
			if err != nil {
				return fail(ErrResourceLimit, "intersect clip exceeds region budget")
			}
			e.dc.clip = out
			return nil
		}
		out, err := combineRegion(e.dc.clip, &regionObj{rects: []RectL{r}}, uint32(RgnAnd), budget)
		if err != nil {
			return fail(ErrResourceLimit, "intersect clip exceeds region budget")
		}
		e.dc.clip = out
		return nil
	case EMR_OFFSETCLIPRGN:
		if ok, err := fixed(16); !ok || err != nil {
			return err
		}
		off := readPointL(rec, 8)
		if e.dc.clipExpr != nil {
			shifted, serr := offsetClipNode(e.dc.clipExpr, off.X, off.Y)
			if serr != nil {
				return fail(ErrResourceLimit, "offset clipping exceeds coordinate or rectangle budget")
			}
			e.dc.commitClipExpr(shifted)
			return nil
		}
		// offsetRegion preserves the unbounded default (nil) and explicit
		// empty state; all coordinates are computed in int64 before commit.
		shifted, err := offsetRegion(e.dc.clip, off.X, off.Y, budget)
		if err != nil {
			return fail(ErrResourceLimit, "offset clipping exceeds coordinate or rectangle budget")
		}
		e.dc.clip = shifted
		return nil
	case EMR_SETMETARGN:
		// MS-EMF §2.3.2 (SETMETARGN): no parameters or alignment padding.
		// Its entire record is the 8-byte header.
		if len(rec) < 8 {
			return fail(ErrTruncated, "SETMETARGN record truncated")
		}
		if len(rec) != 8 {
			return fail(ErrInvalidEMF, "SETMETARGN record must have an 8-byte header and no parameters")
		}
		// The DC metaregion state is not part of MS-EMF Regions state until a
		// record uses it. The first SETMETARGN seeds it from the current clip.
		// Meta and clip are independently nullable (unbounded) or explicit.
		// metaSet=true plus metaClip=nil is an unbounded metaregion.
		if e.dc.clipExpr != nil {
			// The expression is already the effective clip (meta ∩ clip).
			// SETMETARGN moves it into the metaregion and leaves clip
			// unbounded, so the effective region is unchanged.
			return nil
		}
		if !e.dc.metaSet {
			e.dc.metaSet = true
			e.dc.metaClip = e.dc.clip
			e.dc.clip = nil
			return nil
		}
		meta := e.dc.metaClip
		clip := e.dc.clip
		switch {
		case meta == nil && clip == nil:
			// Intersection of two unbounded regions is unbounded: no commit.
		case meta == nil:
			// Unbounded meta requires no representation; keep the finite clip.
			e.dc.metaClip = clip
		case clip == nil:
			// Unbounded clip does not shrink the existing finite meta.
		default:
			out, err := combineRegion(meta, clip, uint32(RgnAnd), budget)
			if err != nil {
				return fail(ErrResourceLimit, "metaregion exceeds MaxRegionRects or region complexity budget")
			}
			e.dc.metaClip = out
		}
		e.dc.clip = nil
		return nil
	case EMR_EXTSELECTCLIPRGN:
		if len(rec) < 16 {
			return fail(ErrTruncated, "EXTSELECTCLIPRGN record truncated")
		}
		// The generic header Size is validated by scanRecords; also check it
		// here so direct playRecord callers receive the same guarantee.
		size := binary.LittleEndian.Uint32(rec[4:8])
		if uint64(size) != uint64(len(rec)) {
			return fail(ErrInvalidEMF, "EXTSELECTCLIPRGN Size does not match record length")
		}
		if len(rec)%4 != 0 {
			return fail(ErrInvalidEMF, "EXTSELECTCLIPRGN size is not 4-byte aligned")
		}
		rgnDataSize := binary.LittleEndian.Uint32(rec[8:12])
		mode := binary.LittleEndian.Uint32(rec[12:16])
		if mode < uint32(RgnAnd) || mode > uint32(RgnCopy) {
			return fail(ErrInvalidEMF, "invalid EXTSELECTCLIPRGN RegionMode")
		}
		payload := rec[16:]
		if rgnDataSize == 0 {
			if mode != uint32(RgnCopy) {
				return fail(ErrInvalidEMF, "empty EXTSELECTCLIPRGN RgnData is valid only with RGN_COPY")
			}
			// RgnData is variable; for an empty variable field, reject nonzero
			// trailing bytes as malformed rather than silently ignoring data.
			if len(payload) != 0 {
				return fail(ErrInvalidEMF, "EXTSELECTCLIPRGN has RgnData bytes with RgnDataSize 0")
			}
			// RGN_COPY with omitted data sets the default clipping region.
			// Here the default is the unbounded implementation region.
			// Other modes require a region to combine; omission is not an empty set.
			e.dc.clipExpr = nil
			e.dc.clip = nil
			return nil
		}
		if uint64(rgnDataSize) > uint64(len(payload)) {
			return fail(ErrTruncated, "EXTSELECTCLIPRGN RgnData is truncated")
		}
		// MS-EMF §2.3.2.6 (EXTSELECTCLIPRGN): the variable RgnData field is
		// aligned to a 4-byte boundary and its length is RgnDataSize. RegionData
		// itself has length 32+16*n, already a multiple of 4, and the fixed
		// prefix is 16 bytes. The strict wire check therefore requires exact
		// lengths here. Any trailing bytes do not silently extend the region.
		trailing := len(payload) - int(rgnDataSize)
		if trailing != 0 {
			return fail(ErrInvalidEMF, "EXTSELECTCLIPRGN invalid RgnDataSize or trailing alignment padding")
		}
		reg, err := parseRegionData(payload, budget)
		if err != nil {
			if errors.Is(err, ErrResourceLimit) {
				return fail(ErrResourceLimit, "EXTSELECTCLIPRGN exceeds MaxRegionRects or region complexity budget")
			}
			return fail(ErrInvalidEMF, "invalid EXTSELECTCLIPRGN RegionData: "+err.Error())
		}
		// A path-clip expression already is the whole effective clip, so the
		// incoming rectangular region is combined directly with it.
		if cur := e.dc.clipExpr; cur != nil {
			if mode == uint32(RgnCopy) {
				e.dc.commitClipExpr(clipRectsNode(reg.rects))
				return nil
			}
			op := gdiClipAnd
			switch mode {
			case uint32(RgnOr):
				op = gdiClipOr
			case uint32(RgnXor):
				op = gdiClipXor
			case uint32(RgnDiff):
				op = gdiClipDiff
			}
			e.dc.commitClipExpr(&clipNode{op: op, a: cur, b: clipRectsNode(reg.rects)})
			return nil
		}
		// Combine against the current finite region. The unbounded default
		// is handled explicitly: AND/Copy produce a finite result; subtract
		// has no finite representation; OR/XOR are unsupported rather than
		// incorrectly treating nil as an empty finite region.
		current := e.dc.clip
		var out *regionObj
		if current == nil {
			switch mode {
			case uint32(RgnAnd), uint32(RgnCopy):
				out = reg
			case uint32(RgnDiff):
				return failOp("subtracting a region from the unbounded default clip is not representable")
			case uint32(RgnOr), uint32(RgnXor):
				return failOp("RGN_OR/RGN_XOR with the unbounded default clip is not representable as a finite rectangular region")
			}
		} else {
			out, err = combineRegion(current, reg, mode, budget)
			if err != nil {
				if errors.Is(err, ErrResourceLimit) {
					return fail(ErrResourceLimit, "EXTSELECTCLIPRGN exceeds MaxRegionRects or region complexity budget")
				}
				return fail(ErrInvalidEMF, "invalid EXTSELECTCLIPRGN RegionMode")
			}
		}
		// Commit only after validation and composition succeed.
		e.dc.clip = out
		return nil
	default:
		return fail(ErrInvalidEMF, "unknown clipping record")
	}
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
	// EMR_EXTFLOODFILL (MS-EMF §2.3.5.6): Start PointL at offset 8, Color
	// ColorRef at offset 16, FloodFillMode at offset 20.
	dev.floodFill(readPointL(rec, 8), readColorRef(rec, 16), mode)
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

// legacyPathRegionRectsBBox approximates the current path as its polygon
// bounding boxes. It is intentionally not used by record playback: it is kept
// only for the historical helper test and must not be treated as geometry.
func (e *EMF) legacyPathRegionRectsBBox() *regionObj {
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

// pathFillEvenOdd reports whether the current path is filled with the
// alternate (even-odd) rule rather than zero-winding.
func (dc *deviceContext) pathFillEvenOdd() bool {
	return dc.polyFillMode != WINDING && !dc.path.widened
}

// combineClipNode 把路径裁剪节点 node 按 mode 与当前有效裁剪 cur 组合。
// cur 为 nil 表示无界裁剪：AND/COPY 直接得到路径区域；OR/XOR/DIFF 对无界
// 裁剪没有有限表示，返回 ErrUnsupported 交给 UnsupportedPolicy 处理。
func combineClipNode(cur, node *clipNode, mode uint32) (*clipNode, error) {
	if mode == uint32(RgnCopy) {
		return node, nil
	}
	if cur == nil {
		if mode == uint32(RgnAnd) {
			return node, nil
		}
		return nil, ErrUnsupported
	}
	var op gdiClipOp
	switch mode {
	case uint32(RgnAnd):
		op = gdiClipAnd
	case uint32(RgnOr):
		op = gdiClipOr
	case uint32(RgnXor):
		op = gdiClipXor
	case uint32(RgnDiff):
		op = gdiClipDiff
	default:
		return nil, ErrUnsupported
	}
	return &clipNode{op: op, a: cur, b: node}, nil
}

// commitClipExpr 用表达式结果替换 DC 的整个裁剪状态（含已并入的元区域）。
func (dc *deviceContext) commitClipExpr(n *clipNode) {
	dc.clipExpr = n
	dc.clip = nil
	dc.metaSet = false
	dc.metaClip = nil
}

// selectClipPath 实现 EMR_SELECTCLIPPATH（MS-EMF §2.3.5.27）：把当前路径按
// DC 的多边形填充模式转为区域，以 mode 与当前裁剪区组合。路径与 inPath 状态
// 保持不变；空路径无法构成区域，GDI 不做任何改变（也不产生诊断）。
func (e *EMF) selectClipPath(mode uint32) error {
	path := &e.dc.path
	polys := path.polygons()
	if len(polys) == 0 {
		return nil
	}
	fill := &clipNode{op: gdiClipPath, path: e.dc.pathClipRegion(polys, e.dc.pathFillEvenOdd())}
	cur := effectiveClipNode(&e.dc)
	next, err := combineClipNode(cur, fill, mode)
	if err != nil {
		return e.clipUnsupported(EMR_SELECTCLIPPATH, "RGN_OR/RGN_XOR/RGN_DIFF with the unbounded default clip is not representable as a finite region")
	}
	// 仅在组合成功后提交；路径本身不被消费。
	e.dc.commitClipExpr(next)
	return nil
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
	// 点集是各线段加宽四边形的并集：填充时按非零环绕求并，不受
	// ALTERNATE 奇偶配对影响（MS-EMF EMR_WIDENPATH 的路径表示笔宽覆盖区域）。
	e.dc.path.widened = true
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
	// EMR_CREATEMONOBRUSH: brush bitmap is 1-bpp and uses the DC text and
	// background colours rather than a palette; decode its bits directly.
	var mono *monoPattern
	if offBmi > 0 && cbBmi > 0 && uint64(offBmi)+uint64(cbBmi) <= uint64(len(rec)) {
		var bits []byte
		if offBits > 0 && cbBits > 0 && uint64(offBits)+uint64(cbBits) <= uint64(len(rec)) {
			bits = rec[offBits : offBits+cbBits]
		}
		mono = decodeMonoPattern(rec[offBmi:offBmi+cbBmi], bits, e.opts.Limits.normalized())
	}
	return e.dc.createObject(ih, &brushObj{
		brush: LogBrush{Style: BS_PATTERN},
		mono:  mono,
	}, maxObjects)
}

func (e *EMF) playCreatePen(rec []byte, maxObjects int) error {
	// EMR_CREATEPEN: ihPen, LogPen{Style ULONG, Width PointL, ColorRef}
	if len(rec) < 28 {
		return nil
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	style := binary.LittleEndian.Uint32(rec[12:16])
	// 传统 CREATEPEN 的真实 GDI 输出会用 Width 绘制相应粗细的线（含非几何
	// 笔），因此按 u32 保留为逻辑宽度；width=0 在 penWidth 中按 1 个逻辑单位处理。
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
	// 装饰笔（cosmetic）的 Width 字段由设备解释、无逻辑含义；语料中 0 表示
	// "1 像素"，其他值同样不改变笔宽，统一归一为 1，不作为畸形记录拒绝。
	width := float64(rawWidth)
	if !geometric {
		width = 1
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
		width:        width,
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
	if e.dc.inPath {
		// 路径录制期间 ARC/CHORD/PIE 只写入路径，不立即描边/填充，也不改变
		// CurrentPosition。ARC 是开放 figure；CHORD 以弦闭合；PIE 连到椭圆中心。
		pts := sampleArcPoints(box, start, end, e.dc.arcDir)
		switch kind {
		case arcPie:
			c := PointL{X: roundClamp((float64(box.Left) + float64(box.Right)) / 2), Y: roundClamp((float64(box.Top) + float64(box.Bottom)) / 2)}
			e.dc.path.appendFigure(append([]PointL{c}, pts...), true)
		case arcChord:
			e.dc.path.appendFigure(pts, true)
		default:
			e.dc.path.appendFigure(pts, false)
		}
		return nil
	}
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

// emitPolygon 处理 POLYGON/POLYLINE/POLYGON16/POLYLINE16 及 PPOLY* 的各组。
// 路径录制期间（BEGINPATH…ENDPATH）它们只把 figure 追加进 DC 路径：
// 闭合多边形追加闭合 figure，折线追加开放 figure，且不立即绘制。
func (e *EMF) emitPolygon(pts []PointL, fill bool) {
	if e.dc.inPath {
		e.dc.path.appendFigure(pts, fill)
		return
	}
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
		e.emitPolygon(pts, false)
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
			if t&0x01 == 0 && i+1 < len(types) && i+2 == len(types) &&
				types[i+1]&0x06 == 0x04 && types[i+1]&^byte(0x07) == 0 {
				// Trailing partial cubic: two BEZIERTO points with no third.
				// GDI-emitted paths contain these; playback drops the curve.
				break
			}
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
			if i+2 >= len(pts) {
				// Incomplete trailing BEZIERTO group: emit no curve.
				i = len(types)
				break
			}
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
	lim := e.opts.Limits.normalized()
	switch typ {
	case EMR_SETDIBITSTODEVICE:
		e.playSetDIBitsToDevice(rec)
		return
	case EMR_STRETCHDIBITS:
		e.playStretchDIBits(rec, lim)
		return
	case EMR_BITBLT, EMR_STRETCHBLT:
		e.playBitBlt(typ, rec, lim)
		return
	}
	if len(rec) < 40 {
		return
	}
	img := extractRecordDIBLimits(rec, lim)
	if img == nil {
		return
	}
	dest := readPointL(rec, 24)
	destSize := SizeL{
		CX: int32(binary.LittleEndian.Uint32(rec[32:36])),
		CY: int32(binary.LittleEndian.Uint32(rec[36:40])),
	}
	e.dev.drawDIB(dest, destSize, img)
}

// playStretchDIBits 播放 EMR_STRETCHDIBITS（MS-EMF §2.3.33）：带 dwRop 的拉伸
// DIB。rop==0 或 SRCCOPY 走旧双线性覆盖；无源（cbBmi/cbBits 缺失）且带图案
// 操作时退化为 PatBlt。
func (e *EMF) playStretchDIBits(rec []byte, lim Limits) {
	if len(rec) < 80 {
		return
	}
	rop := binary.LittleEndian.Uint32(rec[68:72])
	dest := readPointL(rec, 24)
	destSize := readSizeL(rec, 72)
	op := rop3Op(rop)
	if rop == 0 || op == 0xCC {
		if img := extractRecordDIBLimits(rec, lim); img != nil {
			e.dev.drawDIB(dest, destSize, img)
		}
		return
	}
	img := extractRecordDIBLimits(rec, lim)
	if img == nil {
		// 无源位图：xDest/yDest 与 cxDest/cyDest 框定目标区，按 PatBlt 语义执行。
		e.playPatBlt(dest.X, dest.Y, destSize.CX, destSize.CY, rop)
		return
	}
	src := readPointL(rec, 32)
	srcSize := readSizeL(rec, 40)
	if dev, ok := e.dev.(rop3Device); ok {
		dev.stretchROP(dest, destSize, src, srcSize, rop, img)
		return
	}
	e.dev.drawDIB(dest, destSize, img)
}

// playBitBlt 播放 EMR_BITBLT(76) / EMR_STRETCHBLT(77)。带源记录优先按
// MS-EMF 布局从偏移 84/88/92/96 取内嵌 DIB；无源或解析失败时退化为 PatBlt。
// 76 的源尺寸隐含为解码位图尺寸（偏移 100 起是 BMI，不是 cxSrc/cySrc）；
// 77 另有 cxSrc/cySrc 位于 100/104。
func (e *EMF) playBitBlt(typ uint32, rec []byte, lim Limits) {
	var img image.Image
	rop := uint32(0)
	if len(rec) >= 100 {
		rop = binary.LittleEndian.Uint32(rec[40:44])
	}
	if typ == EMR_BITBLT {
		if len(rec) >= 100 {
			img = extractSourceDIBLimits(rec, 100, lim)
		}
	} else if len(rec) >= 108 {
		img = extractSourceDIBLimits(rec, 108, lim)
	}
	if img == nil {
		if typ == EMR_BITBLT {
			if legacy := extractRecordDIBLimits(rec, lim); legacy != nil {
				img = legacy
			}
		} else if len(rec) < 108 {
			if legacy := extractRecordDIBLimits(rec, lim); legacy != nil {
				img = legacy
			}
		}
	}
	if img == nil {
		e.playPatBltFromRecord(rec)
		return
	}
	if len(rec) < 44 {
		return
	}
	dest := readPointL(rec, 24)
	destSize := SizeL{
		CX: int32(binary.LittleEndian.Uint32(rec[32:36])),
		CY: int32(binary.LittleEndian.Uint32(rec[36:40])),
	}
	op := rop3Op(rop)
	if rop == 0 || op == 0xCC {
		e.dev.drawDIB(dest, destSize, img)
		return
	}
	src := readPointL(rec, 44)
	var srcSize SizeL
	if typ == EMR_STRETCHBLT {
		if len(rec) < 108 {
			return
		}
		srcSize = readSizeL(rec, 100)
		if srcSize.CX <= 0 || srcSize.CY <= 0 {
			srcSize = SizeL{CX: int32(img.Bounds().Dx()), CY: int32(img.Bounds().Dy())}
		}
	} else {
		srcSize = SizeL{CX: int32(img.Bounds().Dx()), CY: int32(img.Bounds().Dy())}
	}
	if dev, ok := e.dev.(rop3Device); ok {
		dev.stretchROP(dest, destSize, src, srcSize, rop, img)
		return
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
	op := rop3Op(rop)
	if rop3NeedsP(op) && !e.dc.hasBrush() {
		return
	}
	if dev, ok := e.dev.(rop3Device); ok {
		dev.patBltROP3(rect, rop)
		return
	}
	// 后端未实现完整 ROP3 时保留旧近似分支。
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
		e.dev.fillRectSolid(rect, d.resolveColor(d.bkColor))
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

const maxPaletteEntries = 1 << 16

// Palette limits from MS-EMF §2.3.7.6, §2.3.8.4 and §2.3.8.8.
const (
	logPaletteVersion        = 0x0300
	maxResizePaletteEntries  = 0x00000400
	defaultPaletteStockID    = 0x0F
	logPaletteEntryByteCount = 4
	// stockDCBrushID 和 stockDCPenID 是 DC_BRUSH (0x80000012) 与
	// DC_PEN (0x80000013) 的低位。当前只提供各自默认纯色对象，不保存
	// 可由绘制记录修改的独立画刷/画笔颜色状态。
	stockDCBrushID = 0x12
	stockDCPenID   = 0x13
)

// playCreatePalette parses EMR_CREATEPALETTE (MS-EMF §2.3.7.6) and commits the
// palette only after its LogPalette (Version/NumberOfEntries/entries) is valid.
// playPaletteEffectRecord validates the fixed wire fields of REALIZEPALETTE
// (MS-EMF §2.3.11, 8 bytes) and COLORCORRECTPALETTE (§2.3.8.1, 24 bytes)
// before reporting that their device effects are unimplemented. Neither
// record modifies the palette or DC. nReserved is undefined and unused.
func (e *EMF) playPaletteEffectRecord(typ uint32, rec []byte) error {
	required := 8
	if typ == EMR_COLORCORRECTPALETTE {
		required = 24
	}
	name := RecordName(typ)
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(typ, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, typ, msg)
	}
	if len(rec) < required {
		return fail(ErrTruncated, name+" record truncated")
	}
	declared := binary.LittleEndian.Uint32(rec[4:8])
	if declared%4 != 0 {
		return fail(ErrInvalidEMF, name+" record Size is not 4-byte aligned")
	}
	if declared < uint32(required) {
		return fail(ErrInvalidEMF, name+" record Size is smaller than its fixed fields")
	}
	if uint64(declared) > uint64(len(rec)) {
		return fail(ErrTruncated, name+" record Size exceeds available data")
	}
	if int(declared) != required {
		return fail(ErrInvalidEMF, name+" record has extra declared bytes beyond its fixed fields")
	}
	if typ == EMR_REALIZEPALETTE {
		return e.clipUnsupported(typ, "REALIZEPALETTE device palette mapping is not implemented")
	}
	return e.clipUnsupported(typ, "COLORCORRECTPALETTE WCS color correction is not implemented")
}

func (e *EMF) playCreatePalette(rec []byte, maxObjects int) error {
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(EMR_CREATEPALETTE, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, EMR_CREATEPALETTE, msg)
	}
	if len(rec) < 16 {
		return fail(ErrTruncated, "CREATEPALETTE record truncated")
	}
	declared := binary.LittleEndian.Uint32(rec[4:8])
	if declared%4 != 0 {
		return fail(ErrInvalidEMF, "CREATEPALETTE Size is not 4-byte aligned")
	}
	if declared < 16 {
		return fail(ErrInvalidEMF, "CREATEPALETTE Size is smaller than its fixed fields")
	}
	if uint64(declared) > uint64(len(rec)) {
		return fail(ErrTruncated, "CREATEPALETTE Size exceeds available data")
	}
	rec = rec[:int(declared)]
	ih := binary.LittleEndian.Uint32(rec[8:12])
	// LogPalette §2.2.17: Version (2 bytes), NumberOfEntries (2 bytes), then entries.
	version := binary.LittleEndian.Uint16(rec[12:14])
	n := uint32(binary.LittleEndian.Uint16(rec[14:16]))
	if version != logPaletteVersion {
		return fail(ErrInvalidEMF, "CREATEPALETTE LogPalette Version must be 0x0300")
	}
	if n == 0 {
		return fail(ErrInvalidEMF, "CREATEPALETTE NumberOfEntries must not be zero")
	}
	if avail := uint64(len(rec)-16) / logPaletteEntryByteCount; uint64(n) > avail {
		return fail(ErrTruncated, "CREATEPALETTE entries exceed record data")
	}
	entries := make([]color.RGBA, int(n))
	for i := 0; i < int(n); i++ {
		o := 16 + i*logPaletteEntryByteCount
		// LogPaletteEntry 字节序为 Red, Green, Blue, Flags；Flags/Reserved 忽略。
		entries[i] = color.RGBA{R: rec[o], G: rec[o+1], B: rec[o+2], A: 255}
	}
	if err := e.dc.createObject(ih, &paletteObj{entries: entries}, maxObjects); err != nil {
		if errors.Is(err, ErrResourceLimit) {
			if !e.opts.Strict {
				return nil
			}
			return malformed(ErrResourceLimit, e.off, e.idx, EMR_CREATEPALETTE, "MaxObjects exceeded")
		}
		return fail(ErrInvalidEMF, err.Error())
	}
	return nil
}

// playSelectPalette handles EMR_SELECTPALETTE (MS-EMF §2.3.8.6): exact 12-byte
// record; ihPal is a palette table index or stock DEFAULT_PALETTE.
func (e *EMF) playSelectPalette(rec []byte) error {
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(EMR_SELECTPALETTE, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, EMR_SELECTPALETTE, msg)
	}
	if len(rec) < 12 {
		return fail(ErrTruncated, "SELECTPALETTE record truncated")
	}
	declared := binary.LittleEndian.Uint32(rec[4:8])
	if declared != 12 {
		return fail(ErrInvalidEMF, "SELECTPALETTE Size must be exactly 12 bytes")
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	if ih == 0 {
		return fail(ErrInvalidEMF, "SELECTPALETTE object index must not be zero")
	}
	if ih&stockObjectFlag != 0 {
		if ih&^stockObjectFlag != defaultPaletteStockID {
			return fail(ErrInvalidEMF, "SELECTPALETTE stock object is not DEFAULT_PALETTE")
		}
		e.dc.palette = stockDefaultPalette()
		return nil
	}
	obj, ok := e.dc.objects[ih]
	if !ok {
		return fail(ErrInvalidEMF, "SELECTPALETTE references an unknown object")
	}
	pal, ok := obj.(*paletteObj)
	if !ok {
		return fail(ErrInvalidEMF, "SELECTPALETTE object is not a palette")
	}
	e.dc.palette = pal
	return nil
}

// playSetPaletteEntries handles EMR_SETPALETTEENTRIES (MS-EMF §2.3.8.8): the
// record is validated in full before the target palette is modified.
func (e *EMF) playSetPaletteEntries(rec []byte) error {
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(EMR_SETPALETTEENTRIES, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, EMR_SETPALETTEENTRIES, msg)
	}
	if len(rec) < 20 {
		return fail(ErrTruncated, "SETPALETTEENTRIES record truncated")
	}
	declared := binary.LittleEndian.Uint32(rec[4:8])
	if declared%4 != 0 {
		return fail(ErrInvalidEMF, "SETPALETTEENTRIES Size is not 4-byte aligned")
	}
	if declared < 20 {
		return fail(ErrInvalidEMF, "SETPALETTEENTRIES Size is smaller than its fixed fields")
	}
	if uint64(declared) > uint64(len(rec)) {
		return fail(ErrTruncated, "SETPALETTEENTRIES Size exceeds available data")
	}
	rec = rec[:int(declared)]
	ih := binary.LittleEndian.Uint32(rec[8:12])
	start := uint64(binary.LittleEndian.Uint32(rec[12:16]))
	n := uint64(binary.LittleEndian.Uint32(rec[16:20]))
	if ih == 0 {
		return fail(ErrInvalidEMF, "SETPALETTEENTRIES object index must not be zero")
	}
	if start > maxPaletteEntries || n > maxPaletteEntries || start+n > maxPaletteEntries {
		return fail(ErrResourceLimit, "SETPALETTEENTRIES range exceeds palette limit")
	}
	if avail := uint64(len(rec)-20) / logPaletteEntryByteCount; n > avail {
		return fail(ErrTruncated, "SETPALETTEENTRIES entries exceed record data")
	}
	obj, ok := e.dc.objects[ih]
	if !ok {
		return fail(ErrInvalidEMF, "SETPALETTEENTRIES references an unknown object")
	}
	pal, ok := obj.(*paletteObj)
	if !ok {
		return fail(ErrInvalidEMF, "SETPALETTEENTRIES object is not a palette")
	}
	// 零条设置不改变调色板，包括 Start 超过当前长度时不扩展条目。
	if n == 0 {
		return nil
	}
	need := int(start + n)
	if need > len(pal.entries) {
		growth := need - len(pal.entries)
		entries := append([]color.RGBA(nil), pal.entries...)
		for i := 0; i < growth; i++ {
			entries = append(entries, color.RGBA{A: 255})
		}
		pal.entries = entries
	}
	for i := 0; i < int(n); i++ {
		o := 20 + i*logPaletteEntryByteCount
		// LogPaletteEntry 字节序为 Red, Green, Blue, Flags；Flags/Reserved 忽略。
		pal.entries[int(start)+i] = color.RGBA{R: rec[o], G: rec[o+1], B: rec[o+2], A: 255}
	}
	return nil
}

// playResizePalette handles EMR_RESIZEPALETTE (MS-EMF §2.3.8.4): the new
// NumberOfEntries must be in (0, 0x400]; invalid values are rejected (per the
// local strict policy) and leave the palette unchanged.
func (e *EMF) playResizePalette(rec []byte) error {
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(EMR_RESIZEPALETTE, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, EMR_RESIZEPALETTE, msg)
	}
	if len(rec) < 16 {
		return fail(ErrTruncated, "RESIZEPALETTE record truncated")
	}
	declared := binary.LittleEndian.Uint32(rec[4:8])
	if declared != 16 {
		return fail(ErrInvalidEMF, "RESIZEPALETTE Size must be exactly 16 bytes")
	}
	ih := binary.LittleEndian.Uint32(rec[8:12])
	n := binary.LittleEndian.Uint32(rec[12:16])
	if ih == 0 {
		return fail(ErrInvalidEMF, "RESIZEPALETTE object index must not be zero")
	}
	if n == 0 || n > uint32(maxResizePaletteEntries) {
		return fail(ErrInvalidEMF, "RESIZEPALETTE NumberOfEntries must be within 1..0x400")
	}
	obj, ok := e.dc.objects[ih]
	if !ok {
		return fail(ErrInvalidEMF, "RESIZEPALETTE references an unknown object")
	}
	pal, ok := obj.(*paletteObj)
	if !ok {
		return fail(ErrInvalidEMF, "RESIZEPALETTE object is not a palette")
	}
	entries := append([]color.RGBA(nil), pal.entries...)
	if int(n) <= len(entries) {
		pal.entries = entries[:int(n)]
		return nil
	}
	for len(entries) < int(n) {
		entries = append(entries, color.RGBA{A: 255})
	}
	pal.entries = entries
	return nil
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
