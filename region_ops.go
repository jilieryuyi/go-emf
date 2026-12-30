package emf

import (
	"encoding/binary"
	"errors"
	"math"
)

// regionOp is a validated FILLRGN/FRAMERGN/INVERTRGN/PAINTRGN record.
// rec.Bounds is a logical destination enclosure; playback draws the source
// RegionData geometry, gated by the effective device clip.
type regionOp struct {
	typ           uint32
	bounds        RectL
	region        *regionObj
	brush         uint32
	width, height int32
}

// regionRecordError validates variable region payloads for both strict stream
// scanning and playback. A record must contain exactly its fixed fields plus
// RgnDataSize bytes; RegionData itself is validated by parseRegionData.
func regionRecordError(typ uint32, rec []byte, lim Limits) (error, string) {
	_, kind, msg := decodeRegionOp(typ, rec, lim)
	return kind, msg
}

func decodeRegionOp(typ uint32, rec []byte, lim Limits) (*regionOp, error, string) {
	fixed := 28
	switch typ {
	case EMR_FILLRGN:
		fixed = 32
	case EMR_FRAMERGN:
		fixed = 40
	case EMR_INVERTRGN, EMR_PAINTRGN:
	default:
		return nil, nil, ""
	}
	if len(rec) < fixed {
		return nil, ErrTruncated, "region record truncated"
	}
	if uint64(binary.LittleEndian.Uint32(rec[4:8])) != uint64(len(rec)) {
		return nil, ErrInvalidEMF, "region record Size does not match record bytes"
	}
	dataSize := uint64(binary.LittleEndian.Uint32(rec[24:28]))
	want := uint64(fixed) + dataSize
	if want > uint64(len(rec)) {
		return nil, ErrTruncated, "region record truncated before end of RgnData"
	}
	if want < uint64(len(rec)) {
		return nil, ErrInvalidEMF, "region record has bytes beyond RgnDataSize"
	}
	op := &regionOp{
		typ:    typ,
		bounds: RectL{Left: int32(binary.LittleEndian.Uint32(rec[8:12])), Top: int32(binary.LittleEndian.Uint32(rec[12:16])), Right: int32(binary.LittleEndian.Uint32(rec[16:20])), Bottom: int32(binary.LittleEndian.Uint32(rec[20:24]))},
	}
	if typ == EMR_FILLRGN || typ == EMR_FRAMERGN {
		op.brush = binary.LittleEndian.Uint32(rec[28:32])
	}
	if typ == EMR_FRAMERGN {
		op.width = int32(binary.LittleEndian.Uint32(rec[32:36]))
		op.height = int32(binary.LittleEndian.Uint32(rec[36:40]))
	}
	budget := lim.normalized().MaxRegionRects
	reg, err := parseRegionData(rec[fixed:], budget)
	if err != nil {
		if errors.Is(err, ErrResourceLimit) {
			return nil, ErrResourceLimit, "region geometry exceeds MaxRegionRects or the canonical grid budget"
		}
		return nil, ErrInvalidEMF, "invalid RegionData: " + err.Error()
	}
	op.region = reg
	// Local untrusted-input policy, like RegionData validation: an empty
	// region has no record Bounds restriction; a non-empty region needs a
	// positive-area logical enclosure of the whole source. Accept a looser
	// enclosure but do not silently crop region geometry to Bounds. The
	// resulting target is a subset of Bounds, so the Raster clip gate already
	// gives no effect when Bounds is disjoint from that effective clip.
	if len(reg.rects) != 0 {
		need := regionBounds(reg.rects)
		if op.bounds.Left >= op.bounds.Right || op.bounds.Top >= op.bounds.Bottom ||
			op.bounds.Left > need.Left || op.bounds.Top > need.Top || op.bounds.Right < need.Right || op.bounds.Bottom < need.Bottom {
			return nil, ErrInvalidEMF, "region record Bounds do not enclose the non-empty RegionData"
		}
	}
	return op, nil, ""
}

// resolveRegionBrush resolves an explicit EMR_FILLRGN/EMR_FRAMERGN brush
// without changing the selected DC brush. Stock brushes 0..5 are the brush
// stock range; other object handles must reference a live brushObj.
func (dc *deviceContext) resolveRegionBrush(ih uint32) (*brushObj, bool) {
	if ih&stockObjectFlag != 0 {
		id := ih &^ stockObjectFlag
		if id > 5 {
			return nil, false
		}
		return stockBrush(id), true
	}
	b, ok := dc.objects[ih].(*brushObj)
	return b, ok
}

// regionRasterMapping is an exact positive integer affine map from logical
// coordinates to Raster pixels. Non-integer, negative, rotated and skewed
// mappings are deliberately left to UnsupportedPolicy.
type regionRasterMapping struct {
	ox, oy, sx, sy int64
}

func regionRasterMappingFor(dc *deviceContext) (regionRasterMapping, bool) {
	ox, oy := dc.toDevice(0, 0)
	ux, uy := dc.toDevice(1, 0)
	vx, vy := dc.toDevice(0, 1)
	vals := []float64{ox, oy, ux, uy, vx, vy}
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return regionRasterMapping{}, false
		}
	}
	// uy/vx include the origin; only the shear terms are off-diagonal.
	if uy-oy != 0 || vx-ox != 0 {
		return regionRasterMapping{}, false
	}
	sx, sy := ux-ox, vy-oy
	if sx < 1 || sy < 1 || sx > math.MaxInt32 || sy > math.MaxInt32 || sx != math.Trunc(sx) || sy != math.Trunc(sy) {
		return regionRasterMapping{}, false
	}
	if ox < math.MinInt32 || ox > math.MaxInt32 || oy < math.MinInt32 || oy > math.MaxInt32 || ox != math.Trunc(ox) || oy != math.Trunc(oy) {
		return regionRasterMapping{}, false
	}
	return regionRasterMapping{ox: int64(ox), oy: int64(oy), sx: int64(sx), sy: int64(sy)}, true
}

// frameRegion computes the frame as R minus the intersection of R shifted by
// the four diagonal offsets (±cx, ±cy). This reproduces the reference
// ReactOS algorithm for positive widths, including its simple-rectangle and
// zero-thickness outcomes, while returning a canonical immutable region.
// Out-of-range shifted bounds cannot intersect R and are treated as empty.
func frameRegion(src *regionObj, width, height int32, budget int) (*regionObj, error) {
	budget = regionBudget(budget)
	abs32 := func(v int32) (int32, bool) {
		if v == math.MinInt32 {
			return 0, false
		}
		if v < 0 {
			v = -v
		}
		return v, true
	}
	cx, ok := abs32(width)
	if !ok {
		return nil, errors.New("invalid frame width")
	}
	cy, ok := abs32(height)
	if !ok {
		return nil, errors.New("invalid frame height")
	}
	empty := &regionObj{canonical: true}
	if len(src.rects) == 0 || (cx == 0 && cy == 0) {
		return empty, nil
	}
	interior := src
	seen := map[[2]int32]bool{}
	for _, dx := range []int32{cx, -cx} {
		for _, dy := range []int32{cy, -cy} {
			key := [2]int32{dx, dy}
			if seen[key] {
				continue
			}
			seen[key] = true
			ib, sb := interior.bounds(), src.bounds()
			sl, sr := int64(sb.Left)+int64(dx), int64(sb.Right)+int64(dx)
			st, sbot := int64(sb.Top)+int64(dy), int64(sb.Bottom)+int64(dy)
			if sl >= int64(ib.Right) || sr <= int64(ib.Left) || st >= int64(ib.Bottom) || sbot <= int64(ib.Top) {
				interior = empty
				break
			}
			shifted, err := offsetRegion(src, dx, dy, budget)
			if err != nil {
				return nil, err
			}
			interior, err = combineRegion(interior, shifted, uint32(RgnAnd), budget)
			if err != nil {
				return nil, err
			}
			if len(interior.rects) == 0 {
				interior = empty
				break
			}
		}
		if len(interior.rects) == 0 {
			break
		}
	}
	return combineRegion(src, interior, uint32(RgnDiff), budget)
}

// playRegionOp validates the full record, resolves its brush and backend, and
// draws only canonical RegionData geometry. Malformed, over-budget, invalid
// brush and unsupported operations are atomic: diagnostics instead of drawing,
// and no DC state changes. Resource failures are diagnosed in lenient mode
// too, because silently continuing would commit part of the operation.
func (e *EMF) playRegionOp(typ uint32, rec []byte) error {
	lim := e.opts.Limits.normalized()
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(typ, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, typ, msg)
	}
	op, kind, msg := decodeRegionOp(typ, rec, lim)
	if msg != "" {
		return fail(kind, msg)
	}
	var brush *brushObj
	switch typ {
	case EMR_FILLRGN, EMR_FRAMERGN:
		var ok bool
		brush, ok = e.dc.resolveRegionBrush(op.brush)
		if !ok {
			return fail(ErrInvalidEMF, "region record refers to an unknown or non-brush object")
		}
	case EMR_PAINTRGN:
		brush = e.dc.brush
	}
	if typ == EMR_FRAMERGN {
		if op.width == math.MinInt32 || op.height == math.MinInt32 {
			return fail(ErrInvalidEMF, "framed region thickness cannot be represented as a positive magnitude")
		}
	}
	dev, ok := e.dev.(rasterRegionDevice)
	if !ok {
		return e.clipUnsupported(typ, "this device cannot draw canonical region geometry")
	}
	mapping, ok := regionRasterMappingFor(&e.dc)
	if !ok {
		return e.clipUnsupported(typ, "Raster region playback requires an axis-aligned positive integer scale and integer translation")
	}
	rs := op.region.rects
	if typ == EMR_FRAMERGN {
		framed, err := frameRegion(op.region, op.width, op.height, lim.MaxRegionRects)
		if err != nil {
			if errors.Is(err, ErrResourceLimit) {
				return fail(ErrResourceLimit, "framed region exceeds MaxRegionRects or the canonical grid budget")
			}
			return fail(ErrInvalidEMF, "invalid framed region geometry")
		}
		rs = framed.rects
	}
	style := regionRasterStyle{brush: brush, brushOrg: e.dc.brushOrg, rop: e.dc.rop2, mapping: mapping, invert: typ == EMR_INVERTRGN}
	dev.drawRegion(rs, style)
	return nil
}
