package emf

import (
	"encoding/binary"
	"image"
	"image/color"
	"strings"
	"testing"
)

// regionWireSet is the independent oracle's view of a rectangular region.
// Unbounded is the implementation default (nil clip); a bounded set is an
// immutable membership predicate over logical cell coordinates.
type regionWireSet struct {
	unbounded bool
	contains  func(lx, ly int64) bool
}

func regionWireUnbounded() regionWireSet { return regionWireSet{unbounded: true} }

func regionWireRegion(rs []RectL) regionWireSet {
	return regionWireSet{contains: func(lx, ly int64) bool { return regionOracleContains(rs, lx, ly) }}
}

func regionWireRect(r RectL) regionWireSet { return regionWireRegion([]RectL{r}) }

func (s regionWireSet) has(lx, ly int64) bool {
	if s.unbounded {
		return true
	}
	return s.contains(lx, ly)
}

// union is used only where the wire format accepts a finite operand. An
// unbounded operand absorbs it, matching a union with the whole plane.
func (s regionWireSet) union(t regionWireSet) regionWireSet {
	if s.unbounded || t.unbounded {
		return regionWireUnbounded()
	}
	a, b := s.contains, t.contains
	return regionWireSet{contains: func(lx, ly int64) bool { return a(lx, ly) || b(lx, ly) }}
}

func (s regionWireSet) intersect(t regionWireSet) regionWireSet {
	if s.unbounded {
		return t
	}
	if t.unbounded {
		return s
	}
	a, b := s.contains, t.contains
	return regionWireSet{contains: func(lx, ly int64) bool { return a(lx, ly) && b(lx, ly) }}
}

func (s regionWireSet) xor(t regionWireSet) regionWireSet {
	switch {
	case s.unbounded && t.unbounded:
		return regionWireSet{contains: func(int64, int64) bool { return false }}
	case s.unbounded:
		other := t.contains
		return regionWireSet{contains: func(lx, ly int64) bool { return !other(lx, ly) }}
	case t.unbounded:
		other := s.contains
		return regionWireSet{contains: func(lx, ly int64) bool { return !other(lx, ly) }}
	}
	a, b := s.contains, t.contains
	return regionWireSet{contains: func(lx, ly int64) bool {
		av, bv := a(lx, ly), b(lx, ly)
		return av != bv
	}}
}

func (s regionWireSet) subtract(t regionWireSet) regionWireSet {
	switch {
	case t.unbounded:
		return regionWireSet{contains: func(int64, int64) bool { return false }}
	case s.unbounded:
		other := t.contains
		return regionWireSet{contains: func(lx, ly int64) bool { return !other(lx, ly) }}
	}
	a, b := s.contains, t.contains
	return regionWireSet{contains: func(lx, ly int64) bool { return a(lx, ly) && !b(lx, ly) }}
}

func (s regionWireSet) offset(dx, dy int32) regionWireSet {
	if s.unbounded {
		return s
	}
	original := s.contains
	shiftX, shiftY := int64(dx), int64(dy)
	return regionWireSet{contains: func(lx, ly int64) bool { return original(lx-shiftX, ly-shiftY) }}
}

// regionWireOracle models the wire drawing records and DC state used by the
// integration streams. Pixels are evaluated independently by regionOracleApply
// using the derived positive integer mapping and the current effective clip.
type regionWireOracle struct {
	img           *image.RGBA
	ox, oy        int64
	sx, sy        int64
	selected      color.RGBA
	patternActive bool
	pattern       [][][3]byte
	brushOrg      PointL
	rop           uint32
	clip          regionWireSet
	metaSet       bool
	meta          regionWireSet
}

func newRegionWireOracle(w, h int32) *regionWireOracle {
	o := &regionWireOracle{
		img:      image.NewRGBA(image.Rect(0, 0, int(w), int(h))),
		sx:       1,
		sy:       1,
		selected: color.RGBA{R: 255, G: 255, B: 255, A: 255},
		rop:      R2_COPYPEN,
		clip:     regionWireUnbounded(),
		meta:     regionWireUnbounded(),
	}
	crdPaint(o.img, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	return o
}

func (o *regionWireOracle) allow(x, y int) bool {
	// This is the oracle's own floor mapping for positive integer scales.
	// Clipping is applied at device pixels, just like region geometry.
	lx := regionOracleFloorDiv(int64(x)-o.ox, o.sx)
	ly := regionOracleFloorDiv(int64(y)-o.oy, o.sy)
	if !o.clip.has(lx, ly) {
		return false
	}
	return !o.metaSet || o.meta.has(lx, ly)
}

func (o *regionWireOracle) drawWith(rs []RectL, brush func(x, y int) color.RGBA, ink, invert, frame bool, width, height int32) {
	st := regionOracleStyle{
		ox: o.ox, oy: o.oy, sx: o.sx, sy: o.sy,
		ink: ink, brush: brush, rop: o.rop, invert: invert, frame: frame,
		allow: o.allow,
	}
	if frame {
		st.cx, st.cy = int64(width), int64(height)
		if st.cx < 0 {
			st.cx = -st.cx
		}
		if st.cy < 0 {
			st.cy = -st.cy
		}
	}
	regionOracleApply(o.img, rs, st)
}

func (o *regionWireOracle) draw(rs []RectL, c color.RGBA, ink, invert, frame bool, width, height int32) {
	var brush func(x, y int) color.RGBA
	if ink {
		brush = regionSolidBrush(c)
	}
	o.drawWith(rs, brush, ink, invert, frame, width, height)
}

// patternColor samples the decoded 24-bpp DIB at device coordinates. The
// brush origin is in device space and is not scaled by the world mapping.
func (o *regionWireOracle) patternColor(x, y int) color.RGBA {
	px := regionOracleMod(int64(x)-int64(o.brushOrg.X), int64(len(o.pattern[0])))
	py := regionOracleMod(int64(y)-int64(o.brushOrg.Y), int64(len(o.pattern)))
	rgb := o.pattern[py][px]
	return color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}
}

// drawCurrent paints with the selected brush, which may be a DIB pattern.
func (o *regionWireOracle) drawCurrent(rs []RectL, invert bool) {
	brush := regionSolidBrush(o.selected)
	if o.patternActive {
		brush = o.patternColor
	}
	o.drawWith(rs, brush, true, invert, false, 0, 0)
}

// clipExt applies EXTSELECTCLIPRGN to the oracle state. The supported modes
// with an unbounded current clip follow the documented finite outcomes.
func (o *regionWireOracle) clipExt(mode uint32, rs []RectL) {
	reg := regionWireRegion(rs)
	switch mode {
	case uint32(RgnCopy):
		o.clip = reg
	case uint32(RgnAnd):
		o.clip = o.clip.intersect(reg)
	case uint32(RgnOr):
		o.clip = o.clip.union(reg)
	case uint32(RgnXor):
		o.clip = o.clip.xor(reg)
	case uint32(RgnDiff):
		o.clip = o.clip.subtract(reg)
	default:
		panic("regionWireOracle: invalid combine mode")
	}
}

func (o *regionWireOracle) intersectClipRect(r RectL) { o.clip = o.clip.intersect(regionWireRect(r)) }
func (o *regionWireOracle) excludeClipRect(r RectL)   { o.clip = o.clip.subtract(regionWireRect(r)) }
func (o *regionWireOracle) offsetClip(dx, dy int32)   { o.clip = o.clip.offset(dx, dy) }

func (o *regionWireOracle) setMetargn() {
	if !o.metaSet {
		o.metaSet = true
		o.meta = o.clip
		o.clip = regionWireUnbounded()
		return
	}
	// Both unbounded stays unbounded. An unbounded meta adopts a finite clip;
	// an unbounded clip does not shrink finite meta; finite pairs intersect.
	switch {
	case o.meta.unbounded && o.clip.unbounded:
	case o.meta.unbounded:
		o.meta = o.clip
	case o.clip.unbounded:
	default:
		o.meta = o.meta.intersect(o.clip)
	}
	o.clip = regionWireUnbounded()
}

// resetClip models zero-data RGN_COPY: the unbounded default, not an empty set.
func (o *regionWireOracle) resetClip() { o.clip = regionWireUnbounded() }

type regionWireSaved struct {
	selected       color.RGBA
	patternActive  bool
	pattern        [][][3]byte
	brushOrg       PointL
	rop            uint32
	ox, oy, sx, sy int64
	clip           regionWireSet
	metaSet        bool
	meta           regionWireSet
}

func (o *regionWireOracle) snapshot() regionWireSaved {
	return regionWireSaved{
		selected: o.selected, patternActive: o.patternActive, pattern: o.pattern, brushOrg: o.brushOrg,
		rop: o.rop, ox: o.ox, oy: o.oy, sx: o.sx, sy: o.sy,
		clip: o.clip, metaSet: o.metaSet, meta: o.meta,
	}
}

func (o *regionWireOracle) restore(saved regionWireSaved) {
	o.selected, o.patternActive, o.pattern, o.brushOrg = saved.selected, saved.patternActive, saved.pattern, saved.brushOrg
	o.rop, o.ox, o.oy, o.sx, o.sy = saved.rop, saved.ox, saved.oy, saved.sx, saved.sy
	o.clip, o.metaSet, o.meta = saved.clip, saved.metaSet, saved.meta
}

// degenerateRegionBounds is a zero-area record Bounds for a non-empty source.
// GDI writes the record Bounds from the device-space region box, so a merely
// non-enclosing positive-area box is legal; only a degenerate one is rejected.
func badRegionBounds(tight RectL) RectL {
	return RectL{Left: tight.Left, Top: tight.Top, Right: tight.Left, Bottom: tight.Bottom}
}

func regionWireImage(t *testing.T, dev *RasterDevice) *image.RGBA {
	t.Helper()
	img, ok := dev.Image().(*image.RGBA)
	if !ok || img == nil {
		t.Fatalf("RasterDevice image = %T", dev.Image())
	}
	return img
}

func TestRegionWireClipAndBoundsRecovery(t *testing.T) {
	const w, h = int32(18), int32(14)
	cA := color.RGBA{R: 37, G: 119, B: 211, A: 255}
	cB := color.RGBA{R: 221, G: 67, B: 29, A: 255}
	cC := color.RGBA{R: 73, G: 193, B: 59, A: 255}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	oracle := newRegionWireOracle(w, h)
	var recs [][]byte
	add := func(rec []byte) int {
		recs = append(recs, rec)
		return len(recs) - 1
	}

	add(crdSolidBrush(21, cA.R, cA.G, cA.B))
	add(crdSolidBrush(22, cB.R, cB.G, cB.B))
	add(crdSolidBrush(23, cC.R, cC.G, cC.B))
	add(crdSelect(22))
	oracle.selected = cB

	// This fill uses its explicit brush and leaves the selected brush alone.
	regionA := []RectL{{1, 1, 4, 4}, {5, 3, 8, 6}}
	add(regionRecordAuto(EMR_FILLRGN, 21, 0, 0, encodeTestRegion(regionA)))
	oracle.draw(regionA, cA, true, false, false, 0, 0)

	// Build a finite clip with a real hole, then shift it.
	clipCopy := []RectL{{0, 1, 12, 10}}
	data := encodeTestRegion(clipCopy)
	add(clipExtSelect(data, uint32(RgnCopy), uint32(len(data)), 0))
	oracle.clipExt(uint32(RgnCopy), clipCopy)
	intersect := RectL{2, 2, 14, 12}
	add(clipRectRec(EMR_INTERSECTCLIPRECT, intersect))
	oracle.intersectClipRect(intersect)
	holes := []RectL{{5, 3, 8, 6}, {10, 8, 12, 10}}
	data = encodeTestRegion(holes)
	add(clipExtSelect(data, uint32(RgnDiff), uint32(len(data)), 0))
	oracle.clipExt(uint32(RgnDiff), holes)
	add(clipOffsetRec(-1, 1))
	oracle.offsetClip(-1, 1)

	// Save before changing brush, ROP2 and clip. The restored state must come
	// back exactly after the intervening records.
	add(emfRec(EMR_SAVEDC, nil))
	saved := oracle.snapshot()

	// FRAMERGN uses brush 23 even though brush 22 is selected, and accepts an
	// enclosure looser than its source without cropping to that enclosure.
	regionB := []RectL{{2, 1, 10, 8}}
	looseB := RectL{Left: -3, Top: -4, Right: 15, Bottom: 14}
	add(regionRecord(EMR_FRAMERGN, looseB, 23, 2, 1, encodeTestRegion(regionB)))
	oracle.draw(regionB, cC, true, false, true, 2, 1)

	// Each bad Bounds record carries a structurally valid payload and would
	// draw if replayed. The first one also fixes the strict error location.
	regionC := []RectL{{-2, 0, 6, 5}}
	data = encodeTestRegion(regionC)
	badFillPos := add(regionRecord(EMR_FILLRGN, badRegionBounds(regionWireTightBounds(data)), 21, 0, 0, data))

	add(crdSelect(21))
	oracle.selected = cA
	add(crdROP2(R2_XORPEN))
	oracle.rop = R2_XORPEN
	regionD := []RectL{{7, 2, 13, 8}}
	data = encodeTestRegion(regionD)
	badFramePos := add(regionRecord(EMR_FRAMERGN, badRegionBounds(regionWireTightBounds(data)), 22, 1, 1, data))
	regionE := []RectL{{3, 3, 12, 9}}
	data = encodeTestRegion(regionE)
	badInvertPos := add(regionRecord(EMR_INVERTRGN, badRegionBounds(regionWireTightBounds(data)), 0, 0, 0, data))

	// Valid PAINT uses the selected brush, current XOR ROP2 and the shifted
	// clip with holes. The skipped records above must not have changed any.
	regionF := []RectL{{6, 1, 12, 12}}
	add(regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(regionF)))
	oracle.draw(regionF, cA, true, false, false, 0, 0)

	// Move the clip again after SAVE. The legal INVERT observes that change,
	// while the following bad PAINT must leave both pixels and clip untouched.
	add(clipOffsetRec(3, -1))
	oracle.offsetClip(3, -1)
	regionG := []RectL{{2, 1, 15, 11}}
	add(regionRecordAuto(EMR_INVERTRGN, 0, 0, 0, encodeTestRegion(regionG)))
	oracle.draw(regionG, color.RGBA{}, false, true, false, 0, 0)
	regionH := []RectL{{0, 0, 18, 14}}
	data = encodeTestRegion(regionH)
	badPaintPos := add(regionRecord(EMR_PAINTRGN, badRegionBounds(regionWireTightBounds(data)), 0, 0, 0, data))

	// RESTOREDC -1 restores selected brush 22, COPY and the earlier shifted
	// clip. Subsequent draws must use that saved state, not the modified one.
	add(emfRec(EMR_RESTOREDC, bI32(-1)))
	oracle.restore(saved)
	regionI := []RectL{{6, 3, 12, 9}}
	add(regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(regionI)))
	oracle.draw(regionI, oracle.selected, true, false, false, 0, 0)
	regionJ := []RectL{{0, 0, 18, 1}, {0, 1, 3, 12}}
	add(regionRecordAuto(EMR_FILLRGN, 23, 0, 0, encodeTestRegion(regionJ)))
	oracle.draw(regionJ, cC, true, false, false, 0, 0)

	// A final unbalanced SAVE checks that each Play starts with an empty user
	// stack even though the previous run ended with one saved state.
	add(emfRec(EMR_SAVEDC, nil))

	data = crdBounds(buildEMF(recs...), w, h)
	badPositions := []int{badFillPos, badFramePos, badInvertPos, badPaintPos}
	badTypes := []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN}
	var wantDiags []regionDiag
	for i, pos := range badPositions {
		off, idx := regionStreamPosition(recs, pos)
		if got := binary.LittleEndian.Uint32(recs[pos][0:4]); got != badTypes[i] {
			t.Fatalf("test construction: bad record %d type=%d, want %d", i, got, badTypes[i])
		}
		wantDiags = append(wantDiags, regionDiag{off, idx, badTypes[i]})
	}

	// Structural validation reports the first bad enclosure and no later one.
	if err := Validate(data, DefaultParseOptions()); err == nil {
		t.Fatal("Validate accepted a stream with invalid region Bounds")
	} else {
		regionNeedBoundsParseError(t, err, wantDiags[0].off, wantDiags[0].idx, wantDiags[0].typ, "Bounds")
	}
	strictOpts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail}
	if e, err := ParseWithOptions(data, &recDevice{}, strictOpts); err == nil || e != nil {
		t.Fatalf("strict Parse = (%v, %v), want located Bounds error", e, err)
	} else {
		regionNeedBoundsParseError(t, err, wantDiags[0].off, wantDiags[0].idx, wantDiags[0].typ, "Bounds")
	}

	whiteImg := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	crdPaint(whiteImg, white)

	t.Run("strict Play preflight leaves a fresh image", func(t *testing.T) {
		render := NewRasterDevice(2048, 2048)
		parsed, err := ParseWithOptions(data, render, ParseOptions{UnsupportedPolicy: UnsupportedFail})
		if err != nil {
			t.Fatalf("lenient structural parse: %v", err)
		}
		// Exercise Play's strict rescan directly. It must reject before the
		// callback reaches even the first valid drawing record.
		parsed.opts.Strict = true
		err = parsed.Play()
		regionNeedBoundsParseError(t, err, wantDiags[0].off, wantDiags[0].idx, wantDiags[0].typ, "Bounds")
		if ds := parsed.Diagnostics(); len(ds) != 0 {
			t.Fatalf("strict preflight diagnostics = %+v", ds)
		}
		crdCheck(t, "strict preflight image", regionWireImage(t, render), whiteImg)
	})

	// A clean strict companion omits only the four bad records. It provides an
	// end-to-end state comparison in addition to the independent pixel oracle.
	drop := map[int]bool{}
	for _, pos := range badPositions {
		drop[pos] = true
	}
	var cleanRecs [][]byte
	for i, rec := range recs {
		if !drop[i] {
			cleanRecs = append(cleanRecs, rec)
		}
	}
	cleanData := crdBounds(buildEMF(cleanRecs...), w, h)
	_, cleanEMF, cleanImg := crdPlay(t, cleanData, 1)
	if ds := cleanEMF.Diagnostics(); len(ds) != 0 {
		t.Fatalf("clean companion diagnostics = %+v", ds)
	}
	crdCheck(t, "clean strict companion", cleanImg, oracle.img)
	if len(cleanEMF.dc.stack) != 1 {
		t.Fatalf("clean final saved stack depth = %d, want 1", len(cleanEMF.dc.stack))
	}

	opts := ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedIgnored}
	dev := NewRasterDevice(2048, 2048)
	parsed, err := ParseWithOptions(data, dev, opts)
	if err != nil {
		t.Fatalf("lenient parse: %v", err)
	}
	firstErr := parsed.Play()
	if firstErr != nil {
		t.Fatalf("lenient Play: %v", firstErr)
	}
	first := parsed.Diagnostics()
	regionNeedDiags(t, first, wantDiags)
	for i, d := range first {
		if !strings.Contains(d.Message, "Bounds") {
			t.Fatalf("diagnostic[%d] = %q, want Bounds explanation", i, d.Message)
		}
	}
	got := regionWireImage(t, dev)
	crdCheck(t, "lenient wire stream pixels", got, oracle.img)
	crdCheck(t, "lenient versus clean strict pixels", got, cleanImg)
	if !regionDCEqual(parsed.dc, cleanEMF.dc) {
		t.Fatal("skipped bad records changed final DC state versus clean companion")
	}

	// A second Play resets pixels, DC and the user stack, then appends the same
	// diagnostics. It must not accumulate clip/brush state from the first run.
	if err := parsed.Play(); err != nil {
		t.Fatalf("second lenient Play: %v", err)
	}
	second := parsed.Diagnostics()
	if len(second) != 2*len(first) {
		t.Fatalf("diagnostics after replay = %d, want %d", len(second), 2*len(first))
	}
	for i := range first {
		if second[i] != first[i] || second[len(first)+i] != first[i] {
			t.Fatalf("diagnostic replay mismatch at %d: first=%+v second=%+v", i, first[i], second)
		}
	}
	replay := regionWireImage(t, dev)
	crdCheck(t, "second Play pixels", replay, oracle.img)
	if len(parsed.dc.stack) != 1 {
		t.Fatalf("replayed final saved stack depth = %d, want 1", len(parsed.dc.stack))
	}
	if !regionDCEqual(parsed.dc, cleanEMF.dc) {
		t.Fatal("replayed DC differs from fresh clean playback")
	}
}

func TestRegionWireMetaMapPatternRestore(t *testing.T) {
	const w, h = int32(22), int32(20)
	const scale = int32(2)
	// RasterDevice 同时放大位图与逻辑到设备坐标；独立 oracle 直接按 44×40 设备像素评估。
	oracle := newRegionWireOracle(w*scale, h*scale)
	cA := color.RGBA{R: 37, G: 119, B: 211, A: 255}
	cB := color.RGBA{R: 221, G: 67, B: 29, A: 255}
	rows := [][][3]byte{
		{{190, 30, 40}, {21, 180, 69}, {17, 41, 203}},
		{{220, 210, 23}, {90, 27, 177}, {37, 99, 151}},
	}
	var recs [][]byte
	add := func(rec []byte) { recs = append(recs, rec) }

	add(crdSolidBrush(31, cA.R, cA.G, cA.B))
	add(crdSolidBrush(32, cB.R, cB.G, cB.B))
	add(crdBrushPatternRecord(33, rows, false))
	add(crdSelect(33))
	oracle.patternActive = true
	oracle.pattern = rows
	// 图案原点为设备坐标，不随世界或视口映射缩放。
	add(crdBrushOrg(-4, 3))
	oracle.brushOrg = PointL{X: -4, Y: 3}

	// 手算正轴整数映射（像素缩放 2）：
	// x世界=2x+1，dx=((2x+2)*4/2+3)*2=8x+14；
	// y世界=2y-1，dy=((2y-3)*4/2+1)*2=8y-10。
	add(crdSetWorld(XForm{M11: 2, M22: 2, Dx: 1, Dy: -1}))
	add(crdWindowExt(2, 2))
	add(crdWindowOrg(-1, 2))
	add(crdViewExt(4, 4))
	add(crdViewOrg(3, 1))
	oracle.ox, oracle.oy, oracle.sx, oracle.sy = 14, -10, 8, 8

	// 在有限裁剪上依次应用 COPY/OR/XOR/AND。输入 RegionData 各自无重叠，
	// 允许与当前裁剪重叠，从而由 ROP 组合产生真正的合并、镂空与限制。
	s1 := []RectL{{-2, 1, 2, 3}, {0, 3, 3, 5}, {1, 5, 3, 7}}
	add(clipExtSelect(encodeTestRegion(s1), uint32(RgnCopy), uint32(len(encodeTestRegion(s1))), 0))
	oracle.clipExt(uint32(RgnCopy), s1)
	or := []RectL{{-1, 2, 4, 4}, {-2, 4, 1, 6}}
	d := encodeTestRegion(or)
	add(clipExtSelect(d, uint32(RgnOr), uint32(len(d)), 0))
	oracle.clipExt(uint32(RgnOr), or)

	// 先用所选 DIB 图案与 COPY 绘制，裁剪门控与映射后的像素一一核对。
	regionA := []RectL{{-2, 1, 4, 4}, {0, 4, 3, 7}}
	add(regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(regionA)))
	oracle.drawCurrent(regionA, false)

	add(crdROP2(R2_XORPEN))
	oracle.rop = R2_XORPEN
	xor := []RectL{{0, 1, 3, 3}, {-1, 4, 2, 6}}
	d = encodeTestRegion(xor)
	add(clipExtSelect(d, uint32(RgnXor), uint32(len(d)), 0))
	oracle.clipExt(uint32(RgnXor), xor)
	and := []RectL{{-2, 1, 4, 3}, {0, 3, 4, 6}}
	d = encodeTestRegion(and)
	add(clipExtSelect(d, uint32(RgnAnd), uint32(len(d)), 0))
	oracle.clipExt(uint32(RgnAnd), and)

	regionB := []RectL{{-2, 1, 4, 6}}
	add(regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(regionB)))
	oracle.drawCurrent(regionB, false)

	// 保存图案选择、原点、ROP2、完整映射和有限裁剪，再修改当前状态。
	add(emfRec(EMR_SAVEDC, nil))
	saved := oracle.snapshot()
	intersect := RectL{Left: -1, Top: 2, Right: 3, Bottom: 5}
	add(clipRectRec(EMR_INTERSECTCLIPRECT, intersect))
	oracle.intersectClipRect(intersect)
	exclude := RectL{Left: 1, Top: 3, Right: 3, Bottom: 5}
	add(clipRectRec(EMR_EXCLUDECLIPRECT, exclude))
	oracle.excludeClipRect(exclude)
	add(clipOffsetRec(1, -1))
	oracle.offsetClip(1, -1)
	regionC := []RectL{{-2, 1, 4, 6}}
	add(regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(regionC)))
	oracle.drawCurrent(regionC, false)

	// -1 恢复最近快照，包括图案状态与映射；显式 FILLRGN 不改所选画刷。
	add(emfRec(EMR_RESTOREDC, bI32(-1)))
	oracle.restore(saved)
	regionD := []RectL{{-2, 2, 3, 6}}
	add(regionRecordAuto(EMR_FILLRGN, 31, 0, 0, encodeTestRegion(regionD)))
	oracle.draw(regionD, cA, true, false, false, 0, 0)

	// 多层保存：移动视口原点得到 dx=8x+18、dy=8y-8，观察实际移位绘制；
	// 再选实色笔刷与 COPY 绘制，最后以 -2 回到更早的根快照并丢弃全部栈项。
	add(emfRec(EMR_SAVEDC, nil))
	root := oracle.snapshot()
	add(crdViewOrg(5, 2))
	oracle.ox, oracle.oy = 18, -8
	regionE := []RectL{{-2, 1, 3, 6}}
	add(regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(regionE)))
	oracle.drawCurrent(regionE, false)

	add(emfRec(EMR_SAVEDC, nil))
	add(crdSelect(31))
	oracle.selected, oracle.patternActive = cA, false
	add(crdROP2(R2_COPYPEN))
	oracle.rop = R2_COPYPEN
	add(clipOffsetRec(1, 0))
	oracle.offsetClip(1, 0)
	regionF := []RectL{{-2, 1, 4, 6}}
	add(regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(regionF)))
	oracle.drawCurrent(regionF, false)

	add(clipRestoreRec(-2))
	oracle.restore(root)
	regionG := []RectL{{-1, 2, 3, 5}}
	add(regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(regionG)))
	oracle.drawCurrent(regionG, false)

	// 首次 SETMETARGN 从当前有限裁剪播种元区域并解除当前裁剪。
	// 绘制仍须由已保存的元区域门控。
	add(clipSetMetargnRec())
	oracle.setMetargn()
	regionH := []RectL{{-2, 1, 4, 7}}
	add(regionRecordAuto(EMR_PAINTRGN, 0, 0, 0, encodeTestRegion(regionH)))
	oracle.drawCurrent(regionH, false)

	// 从无界当前裁剪按 AND 得到有限区域，再第二次设置元区域：保留交集。
	mclip := []RectL{{-1, 2, 2, 4}, {1, 4, 3, 6}}
	d = encodeTestRegion(mclip)
	add(clipExtSelect(d, uint32(RgnAnd), uint32(len(d)), 0))
	oracle.clipExt(uint32(RgnAnd), mclip)
	add(clipSetMetargnRec())
	oracle.setMetargn()
	regionI := []RectL{{-2, 1, 4, 6}}
	add(regionRecordAuto(EMR_INVERTRGN, 0, 0, 0, encodeTestRegion(regionI)))
	oracle.drawCurrent(regionI, true)

	// 同时存在有限元区域与新有限当前裁剪时，实际绘制取两者交集。
	// 以下 K 与元区域的交集仅保留 (0,3) 与 (1,3) 两个逻辑格。
	kclip := []RectL{{0, 0, 2, 4}, {1, 4, 2, 6}}
	d = encodeTestRegion(kclip)
	add(clipExtSelect(d, uint32(RgnAnd), uint32(len(d)), 0))
	oracle.clipExt(uint32(RgnAnd), kclip)
	regionJ := []RectL{{-2, 1, 4, 6}}
	add(regionRecordAuto(EMR_FILLRGN, 32, 0, 0, encodeTestRegion(regionJ)))
	oracle.draw(regionJ, cB, true, false, false, 0, 0)

	// 只移动当前裁剪，不移动元区域。偏移后有效格为 (1,3)、(2,4)、(2,5)；
	// 1×1 边框蚀刻在给定的裁剪/元区域内只留下 (2,4)、(2,5) 两个边格。
	add(clipOffsetRec(1, 0))
	oracle.offsetClip(1, 0)
	regionK := []RectL{{0, 2, 3, 6}}
	add(regionRecordAuto(EMR_FRAMERGN, 31, 1, 1, encodeTestRegion(regionK)))
	oracle.draw(regionK, cA, true, false, true, 1, 1)

	data := crdBounds(buildEMF(recs...), w, h)
	// Ensure this oracle image actually exercises opaque COPY, XOR and pattern
	// inks; an all-white image would not validate mapping or clipping.
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	colors := map[color.RGBA]bool{}
	for y := 0; y < int(h*scale); y++ {
		for x := 0; x < int(w*scale); x++ {
			colors[oracle.img.RGBAAt(x, y)] = true
		}
	}
	if len(colors) < 4 || !colors[white] {
		t.Fatalf("oracle construction produced only %d colors (white=%v), want nontrivial mapped/clipped output", len(colors), colors[white])
	}
	dev, e, img := crdPlay(t, data, float64(scale))
	crdCheck(t, "mapped pattern/meta/clip wire pixels", img, oracle.img)
	if len(e.dc.stack) != 0 {
		t.Fatalf("final saved stack depth = %d, want 0 after restoring relative -2", len(e.dc.stack))
	}

	// 再次 Play 必须重置 DC/画布/用户栈，不能遗留图案、映射或裁剪状态。
	if err := e.Play(); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if ds := e.Diagnostics(); len(ds) != 0 {
		t.Fatalf("replay diagnostics = %+v", ds)
	}
	replay := regionWireImage(t, dev)
	crdCheck(t, "replayed mapped pattern/meta/clip pixels", replay, oracle.img)
	if len(e.dc.stack) != 0 {
		t.Fatalf("replayed saved stack depth = %d, want 0", len(e.dc.stack))
	}
}
