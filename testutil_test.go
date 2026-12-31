package emf

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"testing"
	"unicode/utf16"
)

// ---------- byte builders ----------

func bU16(v uint16) []byte {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], v)
	return b[:]
}

func bU32(v uint32) []byte {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	return b[:]
}

func bI32(v int32) []byte { return bU32(uint32(v)) }

func bF32(v float32) []byte { return bU32(math.Float32bits(v)) }

func bCat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func bPad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// emfRec encodes a single EMR record with a 4-byte aligned size.
func emfRec(typ uint32, payload []byte) []byte {
	body := bPad4(append([]byte(nil), payload...))
	return bCat(bU32(typ), bU32(uint32(8+len(body))), body)
}

// commentRec encodes EMR_COMMENT carrying payload.
func commentRec(payload []byte) []byte {
	body := bPad4(bCat(bU32(uint32(len(payload))), append([]byte(nil), payload...)))
	return bCat(bU32(EMR_COMMENT), bU32(uint32(8+len(body))), body)
}

// plusRec encodes a single EMF+ record: Type(2) Flags(2) Size(4) DataSize(4).
func plusRec(typ, flags uint16, data []byte) []byte {
	body := bPad4(append([]byte(nil), data...))
	return bCat(bU16(typ), bU16(flags), bU32(uint32(12+len(data))), bU32(uint32(len(data))), body)
}

// plusRecRaw encodes a record with explicit size/datasize fields (for malformed cases).
func plusRecRaw(typ, flags uint16, size, dataSize uint32, body []byte) []byte {
	return bCat(bU16(typ), bU16(flags), bU32(size), bU32(dataSize), body)
}

// plusHeaderData builds the payload of EmfPlusHeader (16 bytes).
func plusHeaderData(version uint32, dual bool, dpiX, dpiY int32) []byte {
	var flags uint32
	if dual {
		flags = 1
	}
	return bCat(bU32(version), bU32(flags), bI32(dpiX), bI32(dpiY))
}

// plusHeaderRec builds a standard EmfPlusHeader record (version 0xDBC01000, 96 dpi).
func plusHeaderRec() []byte {
	return plusRec(EmfPlusRecordTypeHeader, 0, plusHeaderData(0xDBC01000, false, 96, 96))
}

// plusStream wraps EMF+ records (starting with the "EMF+" signature).
func plusStream(recs ...[]byte) []byte {
	return bCat(bU32(emfPlusCommentID), bCat(recs...))
}

// buildEMF builds a valid minimal-length EMF whose record stream is
// EMR_HEADER (88 bytes) + recs + EMR_EOF.
func buildEMF(recs ...[]byte) []byte {
	bounds := bCat(bI32(0), bI32(0), bI32(200), bI32(200))
	frame := bCat(bI32(0), bI32(0), bI32(2000), bI32(2000))
	head := bCat(
		bU32(EMR_HEADER), bU32(88),
		bounds, frame,
		bU32(emfSignature), bU32(0x10000),
		bU32(0), bU32(0), // nBytes, nRecords patched later
		bU16(1), bU16(0),
		bU32(0), bU32(0), bU32(0), // nDescription, offDescription, nPalEntries
	)
	head = bCat(head, bI32(200), bI32(200), bI32(100), bI32(100))
	for len(head) < 88 {
		head = append(head, 0)
	}
	eof := emfRec(EMR_EOF, bCat(bU32(0), bU32(16), bU32(20)))
	body := bCat(head, bCat(recs...), eof)
	n := uint32(0)
	for off := 0; off+8 <= len(body); {
		size := int(binary.LittleEndian.Uint32(body[off+4:]))
		if size < 8 {
			break
		}
		n++
		off += size
	}
	binary.LittleEndian.PutUint32(body[48:], uint32(len(body)))
	binary.LittleEndian.PutUint32(body[52:], n)
	return body
}

// buildEMFPlus builds an EMF with a single EMF+ comment that starts with a
// valid EmfPlusHeader followed by recs.
func buildEMFPlus(recs ...[]byte) []byte {
	all := append([][]byte{plusHeaderRec()}, recs...)
	return buildEMF(commentRec(plusStream(all...)))
}

// playPlus plays an EMF+ record sequence on dev and returns the EMF and error.
func playPlus(t *testing.T, dev Device, recs ...[]byte) (*EMF, error) {
	t.Helper()
	data := buildEMFPlus(recs...)
	e, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedIgnored})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return e, e.Play()
}

// ---------- test devices ----------

// recDevice records every Device call and optionally implements plusCanvas.
type recDevice struct {
	emptyDevice
	fills        [][]PointL
	strokes      [][]PointL
	beziers      [][]PointL
	rects        []RectL
	texts        []string
	pixels       []ColorRef
	paths        int
	pathData     [][]pathPoint
	arcs         []int
	arcCalls     []recArcCall
	dibs         []image.Image
	inverts      int
	xors         int
	solids       []color.RGBA
	rops         []recPatBlt
	blits        []recROPBlit
	dibScanCalls int
	dibScanRows  int
	plusFills    [][][]plusPt
	plusStrokes  [][]plusCurve
	plusImages   []plusRectF
	plusTexts    []string
	plusClears   []color.RGBA
	plusClipArgs []*plusClip
	beginCalls   int
	endCalls     int
	lastFont     *plusFont
	lastFormat   *plusStringFormat
	matrices     []plusMatrix
	lastLayout   plusRectF

	plusFillEvenOdd []bool
	plusFillBrushes []*plusBrush
	plusStrokePens  []*plusPen
	plusImageDst    [][4]plusPt
	plusImageAttrs  []*plusImageAttrs
	plusImageImg    []image.Image
	plusImageClip   []*plusClip
	lastBrush       *plusBrush
	lastClip        *plusClip
}

func (d *recDevice) beginPlayback(_ *EMF)                       { d.beginCalls++ }
func (d *recDevice) endPlayback()                               { d.endCalls++ }
func (d *recDevice) fillPolygon(p []PointL)                     { d.fills = append(d.fills, p) }
func (d *recDevice) strokePolyline(p []PointL)                  { d.strokes = append(d.strokes, p) }
func (d *recDevice) strokeBezier(p []PointL)                    { d.beziers = append(d.beziers, p) }
func (d *recDevice) fillRect(r RectL)                           { d.rects = append(d.rects, r) }
func (d *recDevice) strokeRect(r RectL)                         { d.rects = append(d.rects, r) }
func (d *recDevice) fillEllipse(r RectL)                        { d.rects = append(d.rects, r) }
func (d *recDevice) strokeEllipse(r RectL)                      { d.rects = append(d.rects, r) }
func (d *recDevice) fillRoundRect(r RectL, _ SizeL)             { d.rects = append(d.rects, r) }
func (d *recDevice) strokeRoundRect(r RectL, _ SizeL)           { d.rects = append(d.rects, r) }
type recArcCall struct {
	Box   RectL
	Start PointL
	End   PointL
	Kind  int
}

func (d *recDevice) drawArc(r RectL, start, end PointL, kind int) {
	d.arcs = append(d.arcs, kind)
	d.arcCalls = append(d.arcCalls, recArcCall{Box: r, Start: start, End: end, Kind: kind})
}
func (d *recDevice) fillPath(_ *deviceContext)                  { d.paths++ }
func (d *recDevice) strokePath(dc *deviceContext) {
	d.paths++
	d.pathData = append(d.pathData, append([]pathPoint(nil), dc.path.pts...))
}
func (d *recDevice) drawDIB(_ PointL, _ SizeL, img image.Image) { d.dibs = append(d.dibs, img) }
func (d *recDevice) drawText(_ float64, _ float64, s string, _ *deviceContext) {
	d.texts = append(d.texts, s)
}
func (d *recDevice) drawPixel(_ float64, _ float64, c ColorRef) { d.pixels = append(d.pixels, c) }
func (d *recDevice) fillRectSolid(_ RectL, c color.RGBA)        { d.solids = append(d.solids, c) }
func (d *recDevice) invertRect(_ RectL)                         { d.inverts++ }
func (d *recDevice) xorRect(_ RectL, _ color.RGBA)              { d.xors++ }

// recPatBlt 记录一次未能归入旧 recDevice 字段的 PatBlt ROP3 调用。
type recPatBlt struct {
	Rect RectL
	Rop  uint32
}

// recROPBlit 记录一次带源 ROP3 位块传送。
type recROPBlit struct {
	Dest     PointL
	DestSize SizeL
	Src      PointL
	SrcSize  SizeL
	Rop      uint32
	Img      image.Image
}

// patBltROP3 records PatBlt: the classic ROPs keep their historical recDevice
// counters (solids/rects/inverts/xors); every other ROP3 lands in rops.
func (d *recDevice) patBltROP3(r RectL, rop uint32) {
	op := rop3Op(rop)
	switch op {
	case 0x00:
		d.solids = append(d.solids, color.RGBA{A: 255})
	case 0xFF:
		d.solids = append(d.solids, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	case 0x55:
		d.inverts++
	case 0x5A:
		d.xors++
	case 0xAA:
		// DSTCOPY: destination unchanged, nothing to record.
	case 0xF0:
		d.rects = append(d.rects, r)
	default:
		d.rops = append(d.rops, recPatBlt{Rect: r, Rop: rop})
	}
}

func (d *recDevice) stretchROP(dest PointL, destSize SizeL, src PointL, srcSize SizeL, rop uint32, img image.Image) {
	d.blits = append(d.blits, recROPBlit{Dest: dest, DestSize: destSize, Src: src, SrcSize: srcSize, Rop: rop, Img: img})
}

func (d *recDevice) drawDIBScanlines(rows []dibScanRow) {
	d.dibScanCalls++
	d.dibScanRows += len(rows)
}

func (d *recDevice) plusFillPolys(polys [][]plusPt, evenOdd bool, br *plusBrush, clip *plusClip) {
	d.plusFills = append(d.plusFills, polys)
	d.plusFillEvenOdd = append(d.plusFillEvenOdd, evenOdd)
	d.plusFillBrushes = append(d.plusFillBrushes, br)
	d.lastBrush = br
	d.lastClip = clip
	if clip != nil {
		d.plusClipArgs = append(d.plusClipArgs, clip)
	}
}
func (d *recDevice) plusStrokeCurves(segs []plusCurve, pen *plusPen, clip *plusClip, m plusMatrix) {
	d.plusStrokes = append(d.plusStrokes, segs)
	d.plusStrokePens = append(d.plusStrokePens, pen)
	d.lastClip = clip
	d.matrices = append(d.matrices, m)
}
func (d *recDevice) plusDrawImage(img image.Image, dst [4]plusPt, src plusRectF, attrs *plusImageAttrs, clip *plusClip) {
	d.plusImages = append(d.plusImages, src)
	d.plusImageDst = append(d.plusImageDst, dst)
	d.plusImageAttrs = append(d.plusImageAttrs, attrs)
	d.plusImageImg = append(d.plusImageImg, img)
	d.plusImageClip = append(d.plusImageClip, clip)
	d.lastClip = clip
}
func (d *recDevice) plusDrawString(text string, font *plusFont, br *plusBrush, layout plusRectF, format *plusStringFormat, clip *plusClip) {
	d.plusTexts = append(d.plusTexts, text)
	d.lastFont = font
	d.lastFormat = format
	d.lastLayout = layout
	d.lastBrush = br
	d.lastClip = clip
}
func (d *recDevice) plusClear(clip *plusClip, c color.RGBA) { d.plusClears = append(d.plusClears, c) }

// ---------- EMF+ object payload builders ----------

func plusSolidBrushData(argb uint32) []byte {
	return bCat(bU32(0), bU32(plusBrushSolid), bU32(argb))
}

func plusHatchBrushData(style, fg, bg uint32) []byte {
	return bCat(bU32(0), bU32(plusBrushHatch), bU32(style), bU32(fg), bU32(bg))
}

func plusPenData(flags uint16, unit uint32, width float32, brushArgB uint32) []byte {
	var b []byte
	b = append(b, bU32(0)...) // Version
	b = append(b, bU32(0)...) // Type (emfplus version?)
	b = append(b, bU32(uint32(flags))...)
	b = append(b, bU32(unit)...)
	b = append(b, bF32(width)...)
	if flags&plusPenDataTransform != 0 {
		b = append(b, plusMatrixData(plusScale(2, 2))...)
	}
	if flags&plusPenDataStartCap != 0 {
		b = append(b, bU32(0)...)
	}
	if flags&plusPenDataEndCap != 0 {
		b = append(b, bU32(0)...)
	}
	if flags&plusPenDataJoin != 0 {
		b = append(b, bU32(2)...)
	}
	if flags&plusPenDataMiterLimit != 0 {
		b = append(b, bF32(4)...)
	}
	if flags&plusPenDataLineStyle != 0 {
		b = append(b, bU32(1)...)
	}
	if flags&plusPenDataDashedCap != 0 {
		b = append(b, bU32(0)...)
	}
	if flags&plusPenDataDashOffset != 0 {
		b = append(b, bF32(1)...)
	}
	if flags&plusPenDataDashLine != 0 {
		b = append(b, bI32(2)...)
		b = append(b, bF32(2)...)
		b = append(b, bF32(3)...)
	}
	if flags&plusPenDataAlignment != 0 {
		b = append(b, bU32(1)...)
	}
	if flags&plusPenDataCompoundLine != 0 {
		b = append(b, bI32(2)...)
		b = append(b, bF32(0.5)...)
		b = append(b, bF32(1)...)
	}
	b = append(b, plusSolidBrushData(brushArgB)...)
	return b
}

func plusMatrixData(m plusMatrix) []byte {
	return bCat(bF32(float32(m.M11)), bF32(float32(m.M12)), bF32(float32(m.M21)), bF32(float32(m.M22)), bF32(float32(m.Dx)), bF32(float32(m.Dy)))
}

func plusPathData(ids []uint8, points [][2]float32) []byte {
	pts := make([]byte, 0, len(points)*8)
	for _, p := range points {
		pts = append(pts, bF32(p[0])...)
		pts = append(pts, bF32(p[1])...)
	}
	for len(pts)%4 != 0 {
		pts = append(pts, 0)
	}
	out := bCat(bU32(2), bI32(int32(len(points))), bU32(0), pts, ids)
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	return out
}

func plusPathData16(ids []uint8, points [][2]int16) []byte {
	pts := make([]byte, 0, len(points)*4)
	for _, p := range points {
		pts = append(pts, bU16(uint16(p[0]))...)
		pts = append(pts, bU16(uint16(p[1]))...)
	}
	return bCat(bU32(1), bI32(int32(len(points))), bU32(plusPathFlagC), pts, ids)
}

func plusRegionRectData(x, y, w, h float32) []byte {
	return bCat(bU32(0), bI32(0), bU32(plusRegionRect), bF32(x), bF32(y), bF32(w), bF32(h))
}

// plusBitmapObjectData builds an EmfPlusImage of type bitmap (uncompressed).
func plusBitmapObjectData(w, h, stride int, pf, bitmapType uint32, bits []byte) []byte {
	o := bCat(
		bU32(0), bU32(1), // Version, ImageDataTypeBitmap
		bI32(int32(w)), bI32(int32(h)), bI32(int32(stride)),
		bU32(pf), bU32(bitmapType),
	)
	return bCat(o, bits)
}

func plusFontObjectData(emSize float32, unit uint32, style uint32, family string) []byte {
	units := utf16.Encode([]rune(family))
	u := make([]byte, 0, len(units)*2)
	for _, c := range units {
		u = append(u, bU16(c)...)
	}
	return bCat(
		bU32(0),
		bF32(emSize), bU32(unit), bU32(style),
		bU32(0),
		bI32(int32(len(units))), u,
	)
}

func plusStringFormatData() []byte {
	return bCat(
		bU32(0),          // version
		bU32(0),          // flags
		bI32(1),          // language
		bU32(0),          // align
		bU32(0),          // lineAlign
		bU32(0),          // digitSub
		bU32(0),          // digitLang
		bF32(0),          // tabOffset
		bI32(0),          // hotkey
		bF32(1.2),        // leading
		bF32(0),          // trailing
		bF32(0),          // tracking
		bU32(0),          // trimming
		bI32(0), bI32(0), // tabCount, rangeCount
	)
}

func plusImageAttrsData(wrapMode, clamp uint32) []byte {
	return bCat(
		bU32(0), // version
		bU32(0), // reserved
		bU32(wrapMode), bU32(clamp), bU32(0), bU32(0),
	)
}

// plusObjectRec builds an EmfPlusObject record for an object of typ (plusObj*).
func plusObjectRec(objID int, typ int, flags uint16, data []byte) []byte {
	f := uint16(objID) | uint16(typ)<<8 | flags
	return plusRec(EmfPlusRecordTypeObject, f, data)
}

// solidBrushRec is a shorthand for a solid color brush object.
func solidBrushRec(id int, argb uint32) []byte {
	return plusObjectRec(id, plusObjBrush, 0, plusSolidBrushData(argb))
}

// solidPenRec is a shorthand for a solid pen object (unit pixel, width 1).
func solidPenRec(id int, argb uint32) []byte {
	return plusObjectRec(id, plusObjPen, 0, plusPenData(0, plusUnitPixel, 1, argb))
}

// pathObjRec encodes a simple closed path object of the given points.
func pathObjRec(id int, points [][2]float32) []byte {
	ids := make([]uint8, 0, len(points))
	if len(points) > 0 {
		ids = append(ids, plusPathPointTypeStart)
		for i := 1; i < len(points); i++ {
			ids = append(ids, plusPathPointTypeLine)
		}
		ids = append(ids, plusPathPointTypeClose)
	}
	return plusObjectRec(id, plusObjPath, 0, plusPathData(ids, points))
}

// rectFData encodes a plusRectF.
func rectFData(x, y, w, h float32) []byte {
	return bCat(bF32(x), bF32(y), bF32(w), bF32(h))
}

// rectData encodes a plusRect (int16).
func rectData(x, y, w, h int16) []byte {
	return bCat(bU16(uint16(x)), bU16(uint16(y)), bU16(uint16(w)), bU16(uint16(h)))
}

// pointBytes encodes count float32 points.
func pointBytes(pts ...[2]float32) []byte {
	var b []byte
	for _, p := range pts {
		b = append(b, bF32(p[0])...)
		b = append(b, bF32(p[1])...)
	}
	return b
}

// pointBytes16 encodes count int16 points.
func pointBytes16(pts ...[2]int16) []byte {
	var b []byte
	for _, p := range pts {
		b = append(b, bU16(uint16(p[0]))...)
		b = append(b, bU16(uint16(p[1]))...)
	}
	return b
}

// checkDiag reports whether any diagnostic contains substr.
func hasDiag(e *EMF, substr string) bool {
	for _, d := range e.Diagnostics() {
		for i := 0; i+len(substr) <= len(d.Message); i++ {
			if d.Message[i:i+len(substr)] == substr {
				return true
			}
		}
	}
	return false
}
