package emf

import (
	"image/color"
	"math"
	"testing"
)

func TestEMFPlusTypeEnumerations(t *testing.T) {
	tests := []struct {
		name string
		got  int
		want int
	}{
		{"BrushTypeSolid", plusBrushSolid, 0},
		{"BrushTypeHatch", plusBrushHatch, 1},
		{"BrushTypeTexture", plusBrushTexture, 2},
		{"BrushTypePathGradient", plusBrushPathGradient, 3},
		{"BrushTypeLinearGradient", plusBrushLinearGradient, 4},
		{"BitmapDataTypePixel", plusBitmapDataPixel, 0},
		{"BitmapDataTypeCompressed", plusBitmapDataCompressed, 1},
		{"ImageDataTypeUnknown", plusImageDataUnknown, 0},
		{"ImageDataTypeBitmap", plusImageDataBitmap, 1},
		{"ImageDataTypeMetafile", plusImageDataMetafile, 2},
		{"MetafileDataTypeWmf", plusMetafileDataWmf, 1},
		{"MetafileDataTypeWmfPlaceable", plusMetafileDataWmfPlaceable, 2},
		{"MetafileDataTypeEmf", plusMetafileDataEmf, 3},
		{"MetafileDataTypeEmfPlusOnly", plusMetafileDataEmfPlusOnly, 4},
		{"MetafileDataTypeEmfPlusDual", plusMetafileDataEmfPlusDual, 5},
		{"PaletteStyleHasAlpha", plusPaletteStyleHasAlpha, 1},
		{"PaletteStyleGrayScale", plusPaletteStyleGrayScale, 2},
		{"PaletteStyleHalftone", plusPaletteStyleHalftone, 4},
		{"PaletteStyleMask", plusPaletteStyleMask, 7},
		{"CombineModeReplace", plusCombineReplace, 0},
		{"CombineModeIntersect", plusCombineIntersect, 1},
		{"CombineModeUnion", plusCombineUnion, 2},
		{"CombineModeXor", plusCombineXor, 3},
		{"CombineModeExclude", plusCombineExclude, 4},
		{"CombineModeComplement", plusCombineComplement, 5},
		{"UnitTypeWorld", plusUnitWorld, 0},
		{"UnitTypeDisplay", plusUnitDisplay, 1},
		{"UnitTypePixel", plusUnitPixel, 2},
		{"UnitTypePoint", plusUnitPoint, 3},
		{"UnitTypeInch", plusUnitInch, 4},
		{"UnitTypeDocument", plusUnitDocument, 5},
		{"UnitTypeMillimeter", plusUnitMillimeter, 6},
		{"RegionNodeDataTypeAnd", plusRegionAnd, 1},
		{"RegionNodeDataTypeOr", plusRegionOr, 2},
		{"RegionNodeDataTypeXor", plusRegionXor, 3},
		{"RegionNodeDataTypeExclude", plusRegionExclude, 4},
		{"RegionNodeDataTypeComplement", plusRegionComplement, 5},
		{"RegionNodeDataTypeRect", plusRegionRect, 0x10000000},
		{"RegionNodeDataTypePath", plusRegionPath, 0x10000001},
		{"RegionNodeDataTypeEmpty", plusRegionEmpty, 0x10000002},
		{"RegionNodeDataTypeInfinite", plusRegionInfinite, 0x10000003},
		{"PathPointTypeStart", plusPathPointTypeStart, 0},
		{"PathPointTypeLine", plusPathPointTypeLine, 1},
		{"PathPointTypeBezier", plusPathPointTypeBezier, 3},
		{"PathPointTypeDashMode", plusPathPointTypeDashMode, 0x10},
		{"PathPointTypeMarker", plusPathPointTypeMarker, 0x20},
		{"PathPointTypeClose", plusPathPointTypeClose, 0x80},
		{"PathPointTypeMask", plusPathPointTypeTypeMask, 0x0F},
		{"BrushDataPath", plusBrushDataPath, 0x001},
		{"BrushDataTransform", plusBrushDataTransform, 0x002},
		{"BrushDataPreset", plusBrushDataPreset, 0x004},
		{"BrushDataBlendH", plusBrushDataBlendH, 0x008},
		{"BrushDataBlendV", plusBrushDataBlendV, 0x010},
		{"BrushDataFocus", plusBrushDataFocus, 0x040},
		{"BrushDataGamma", plusBrushDataGamma, 0x080},
		{"BrushDataNoTransform", plusBrushDataNoTransform, 0x100},
		{"PenDataTransform", plusPenDataTransform, 0x0001},
		{"PenDataStartCap", plusPenDataStartCap, 0x0002},
		{"PenDataEndCap", plusPenDataEndCap, 0x0004},
		{"PenDataJoin", plusPenDataJoin, 0x0008},
		{"PenDataMiterLimit", plusPenDataMiterLimit, 0x0010},
		{"PenDataLineStyle", plusPenDataLineStyle, 0x0020},
		{"PenDataDashedCap", plusPenDataDashedCap, 0x0040},
		{"PenDataDashOffset", plusPenDataDashOffset, 0x0080},
		{"PenDataDashLine", plusPenDataDashLine, 0x0100},
		{"PenDataAlignment", plusPenDataAlignment, 0x0200},
		{"PenDataCompoundLine", plusPenDataCompoundLine, 0x0400},
		{"PenDataCustomStart", plusPenDataCustomStart, 0x0800},
		{"PenDataCustomEnd", plusPenDataCustomEnd, 0x1000},
		{"RecordFlagS", plusFlagS, 0x8000},
		{"RecordFlagC", plusFlagC, 0x4000},
		{"RecordFlagW", plusFlagW, 0x2000},
		{"RecordFlagL", plusFlagL, 0x2000},
		{"RecordFlagE", plusFlagE, 0x2000},
		{"RecordFlagReserve", plusFlagReserve, 0x1000},
		{"RecordFlagP", plusFlagP, 0x0800},
		{"RecordFlagObjectMask", plusFlagObjMask, 0x00FF},
		{"RecordFlagPostMultiply", plusFlagPostMultiply, 0x2000},
		{"PathFlagR", plusPathFlagR, 0x2000},
		{"PathFlagC", plusPathFlagC, 0x4000},
		{"SmoothingModeDefault", plusSmoothingDefault, 0},
		{"SmoothingModeAntiAlias", plusSmoothingAntiAlias, 4},
		{"SmoothingModeAntiAlias8x8", plusSmoothingAntiAlias8x8, 5},
		{"CompositingModeSourceOver", plusCompositingSourceOver, 0},
		{"CompositingModeSourceCopy", plusCompositingSourceCopy, 1},
		{"LineCapFlat", plusCapFlat, 0},
		{"LineCapSquare", plusCapSquare, 1},
		{"LineCapRound", plusCapRound, 2},
		{"LineCapTriangle", plusCapTriangle, 3},
		{"LineCapNoAnchor", plusCapNoAnchor, 0x10},
		{"LineCapArrowAnchor", plusCapArrowAnchor, 0x14},
		{"LineJoinMiter", plusJoinMiter, 0},
		{"LineJoinBevel", plusJoinBevel, 1},
		{"LineJoinRound", plusJoinRound, 2},
		{"LineJoinMiterClipped", plusJoinMiterClipped, 3},
		{"PixelFormatUndefined", plusPixelUndefined, 0x00000000},
		{"PixelFormat1bppIndexed", plusPixel1bppIndexed, 0x00030101},
		{"PixelFormat4bppIndexed", plusPixel4bppIndexed, 0x00030402},
		{"PixelFormat8bppIndexed", plusPixel8bppIndexed, 0x00030803},
		{"PixelFormat16bppGray", plusPixel16bppGray, 0x00101004},
		{"PixelFormat16bppRGB555", plusPixel16bppRGB555, 0x00021005},
		{"PixelFormat16bppRGB565", plusPixel16bppRGB565, 0x00021006},
		{"PixelFormat16bppARGB1555", plusPixel16bppARGB1555, 0x00061007},
		{"PixelFormat24bppRGB", plusPixel24bppRGB, 0x00021808},
		{"PixelFormat32bppRGB", plusPixel32bppRGB, 0x00022009},
		{"PixelFormat32bppARGB", plusPixel32bppARGB, 0x0026200A},
		{"PixelFormat32bppPARGB", plusPixel32bppPARGB, 0x000E200B},
		{"PixelFormat48bppRGB", plusPixel48bppRGB, 0x0010300C},
		{"PixelFormat64bppARGB", plusPixel64bppARGB, 0x0034400D},
		{"PixelFormat64bppPARGB", plusPixel64bppPARGB, 0x001A400E},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("%s = %#x, want %#x", tt.name, tt.got, tt.want)
			}
		})
	}
}

func TestPlusRectHelpers(t *testing.T) {
	r := plusRectF{X: 1, Y: 2, W: 3, H: 4}
	if r.empty() {
		t.Fatal("expected non-empty")
	}
	if (plusRectF{}).empty() != true {
		t.Fatal("expected empty")
	}
	p := r.poly()
	if len(p) != 4 || p[0] != (plusPt{1, 2}) || p[2] != (plusPt{4, 6}) {
		t.Fatalf("poly=%v", p)
	}
	c := r.center()
	if c != (plusPt{2.5, 4}) {
		t.Fatalf("center=%v", c)
	}
}

func TestPlusMatrixOps(t *testing.T) {
	id := plusIdent()
	if !id.isIdent() {
		t.Fatal("ident")
	}
	if (plusScale(2, 3)).isIdent() {
		t.Fatal("scale not ident")
	}
	tr := plusTranslate(10, 20)
	q := tr.apply(plusPt{1, 2})
	if q != (plusPt{11, 22}) {
		t.Fatalf("apply=%v", q)
	}
	sc := plusScale(2, 4)
	// mul: m鈭榦 applies o first
	comb := tr.mul(sc)
	if got := comb.apply(plusPt{1, 1}); got != (plusPt{12, 24}) {
		t.Fatalf("mul apply=%v", got)
	}
	// pre vs post multiply
	pre := id.transformBy(tr, false)
	post := id.transformBy(tr, true)
	if pre != tr || post != tr {
		t.Fatalf("transformBy=%v %v", pre, post)
	}
	// inverse round-trip
	inv, ok := comb.inv()
	if !ok {
		t.Fatal("invertible")
	}
	rt := inv.apply(comb.apply(plusPt{3, 5}))
	if math.Abs(rt.X-3) > 1e-9 || math.Abs(rt.Y-5) > 1e-9 {
		t.Fatalf("roundtrip=%v", rt)
	}
	// singular matrix
	if _, ok := (plusMatrix{}).inv(); ok {
		t.Fatal("singular should fail")
	}
	// rotate 90 degrees
	rot := plusRotate(90)
	rr := rot.apply(plusPt{1, 0})
	if math.Abs(rr.X-0) > 1e-9 || math.Abs(rr.Y-1) > 1e-9 {
		t.Fatalf("rotate=%v", rr)
	}
}

func TestPlusClipShapeAndBounds(t *testing.T) {
	poly := []plusPt{{0, 0}, {10, 0}, {10, 10}, {0, 10}}
	c := clipShape([][]plusPt{poly}, false)
	if c.minX != 0 || c.minY != 0 || c.maxX != 10 || c.maxY != 10 {
		t.Fatalf("bounds=%v", c)
	}
	if !c.contains(5, 5) {
		t.Fatal("contains inside")
	}
	if c.contains(20, 5) {
		t.Fatal("bbox reject")
	}
	if c.contains(-1, 5) {
		t.Fatal("bbox reject2")
	}
	// empty polys 鈫?zero bounds
	ce := clipShape(nil, false)
	if ce.minX != 0 || ce.maxX != 0 {
		t.Fatalf("empty bounds=%v", ce)
	}
	// clone
	cl := c.clone()
	if cl == c || cl.minX != 0 {
		t.Fatal("clone")
	}
	if (*plusClip)(nil).clone() != nil {
		t.Fatal("nil clone")
	}
	// infinite/empty bounds
	inf := clipInfinite()
	if _, _, _, _, ok := inf.bounds(); ok {
		t.Fatal("infinite bounds ok")
	}
	if _, _, _, _, ok := (*plusClip)(nil).bounds(); ok {
		t.Fatal("nil bounds ok")
	}
	em := &plusClip{op: clipOpEmpty}
	if x0, y0, x1, y1, ok := em.bounds(); !ok || x0 != 0 || y1 != 0 || y0 != 0 || x1 != 0 {
		t.Fatal("empty bounds")
	}
	if _, _, _, _, ok := ce.bounds(); !ok {
		t.Fatal("empty polys bounds ok")
	}
	// union / xor / exclude / complement / intersect bounds
	big := clipShape([][]plusPt{{{0, 0}, {20, 0}, {20, 20}, {0, 20}}}, false)
	inter := &plusClip{op: clipOpIntersect, a: c, b: big}
	x0, y0, x1, y1, ok := inter.bounds()
	if !ok || x0 != 0 || x1 != 10 {
		t.Fatalf("intersect bounds=%v", []float64{x0, y0, x1, y1})
	}
	uni := &plusClip{op: clipOpUnion, a: c, b: big}
	x0, y0, x1, y1, ok = uni.bounds()
	if !ok || x0 != 0 || x1 != 20 {
		t.Fatalf("union bounds=%v", []float64{x0, y0, x1, y1})
	}
	if y0 != 0 || y1 != 20 {
		t.Fatalf("union bounds y=%v,%v", y0, y1)
	}
	// only one side has bounds
	one := &plusClip{op: clipOpUnion, a: c, b: inf}
	if _, _, _, _, ok := one.bounds(); !ok {
		t.Fatal("one side bounds")
	}
	one2 := &plusClip{op: clipOpUnion, a: inf, b: c}
	if _, _, _, _, ok := one2.bounds(); !ok {
		t.Fatal("one side bounds2")
	}
	none := &plusClip{op: clipOpUnion, a: inf, b: inf}
	if _, _, _, _, ok := none.bounds(); ok {
		t.Fatal("none bounds")
	}
	// exclude uses a; complement uses b
	ex := &plusClip{op: clipOpExclude, a: c, b: big}
	if x0, _, x1, _, ok := ex.bounds(); !ok || x0 != 0 || x1 != 10 {
		t.Fatal("exclude bounds")
	}
	co := &plusClip{op: clipOpComplement, a: c, b: big}
	if _, _, x1, _, ok := co.bounds(); !ok || x1 != 20 {
		t.Fatal("complement bounds")
	}
	// contains for ops
	if !inf.contains(0, 0) {
		t.Fatal("infinite contains")
	}
	if (&plusClip{op: clipOpEmpty}).contains(0, 0) {
		t.Fatal("empty contains")
	}
	if !(&plusClip{op: clipOpIntersect, a: c, b: big}).contains(5, 5) {
		t.Fatal("intersect contains inside both")
	}
	if (&plusClip{op: clipOpIntersect, a: c, b: big}).contains(15, 15) {
		t.Fatal("intersect contains outside a")
	}
	if !(&plusClip{op: clipOpUnion, a: c, b: big}).contains(15, 15) {
		t.Fatal("union contains")
	}
	if (&plusClip{op: clipOpXor, a: c, b: big}).contains(5, 5) {
		t.Fatal("xor contains inside both")
	}
	if !(&plusClip{op: clipOpXor, a: c, b: big}).contains(15, 15) {
		t.Fatal("xor contains only b")
	}
	if (&plusClip{op: clipOpExclude, a: c, b: big}).contains(5, 5) {
		t.Fatal("exclude contains b")
	}
	if !(&plusClip{op: clipOpExclude, a: c, b: big}).contains(5, 5) == false &&
		!(&plusClip{op: clipOpExclude, a: big, b: c}).contains(15, 15) {
		t.Fatal("exclude contains a only")
	}
	if (&plusClip{op: clipOpComplement, a: c, b: big}).contains(5, 5) {
		t.Fatal("complement contains a")
	}
	if !(&plusClip{op: clipOpComplement, a: c, b: big}).contains(15, 15) {
		t.Fatal("complement contains b outside a")
	}
	// unknown op 鈫?true
	if !(&plusClip{op: 99}).contains(0, 0) {
		t.Fatal("unknown op true")
	}
	// shape contains with evenOdd
	sq := []plusPt{{0, 0}, {10, 0}, {10, 10}, {0, 10}}
	inner := []plusPt{{2, 2}, {8, 6}, {2, 6}}
	eo := clipShape([][]plusPt{sq, inner}, true)
	if eo.contains(1, 1) != true {
		t.Fatal("evenodd outer")
	}
	if eo.contains(3, 4) {
		t.Fatal("evenodd hole")
	}
}

func TestPlusClipCombine(t *testing.T) {
	cur := &plusClip{op: clipOpEmpty}
	add := clipShape([][]plusPt{{{0, 0}, {1, 0}, {1, 1}}}, false)
	if combineClip(cur, 0, nil) != cur {
		t.Fatal("nil add")
	}
	if combineClip(cur, plusCombineReplace, add) != add {
		t.Fatal("replace")
	}
	for mode, op := range map[int]byte{
		plusCombineIntersect: clipOpIntersect, plusCombineUnion: clipOpUnion,
		plusCombineXor: clipOpXor, plusCombineExclude: clipOpExclude, plusCombineComplement: clipOpComplement,
	} {
		c := combineClip(cur, mode, add)
		if c.op != op || c.a != cur || c.b != add {
			t.Fatalf("mode %d op %d", mode, c.op)
		}
	}
	if combineClip(cur, 99, add) != add {
		t.Fatal("default mode")
	}
}

func TestPlusClipTranslateTransform(t *testing.T) {
	inf := clipInfinite()
	if translateClip(inf, 1, 2) != inf {
		t.Fatal("translate infinite")
	}
	em := &plusClip{op: clipOpEmpty}
	if translateClip(em, 1, 2) != em {
		t.Fatal("translate empty")
	}
	poly := []plusPt{{0, 0}, {10, 0}, {10, 10}}
	c := clipShape([][]plusPt{poly}, false)
	tc := translateClip(c, 5, 6)
	if tc.polys[0][0] != (plusPt{5, 6}) || tc.minX != 5 || tc.maxY != 16 {
		t.Fatalf("translate=%v", tc)
	}
	// compound clip translate preserves a/b
	compound := &plusClip{op: clipOpUnion, a: c, b: c}
	ct := translateClip(compound, 1, 1)
	if ct.a.minX != 1 || ct.b.minY != 1 {
		t.Fatal("translate compound")
	}
	// nil clip
	if translateClip(nil, 1, 1) != nil {
		t.Fatal("nil translate")
	}

	// transformClip early returns
	m := plusScale(2, 2)
	if transformClip(inf, m) != inf {
		t.Fatal("transform infinite")
	}
	if transformClip(em, m) != em {
		t.Fatal("transform empty")
	}
	if transformClip(c, plusIdent()) != c {
		t.Fatal("transform ident")
	}
	if transformClip(nil, m) != nil {
		t.Fatal("transform nil")
	}
	tm := transformClip(c, m)
	if tm.polys[0][0] != (plusPt{0, 0}) || tm.maxX != 20 || tm.maxY != 20 {
		t.Fatalf("transform=%v", tm)
	}
	tcomp := transformClip(compound, m)
	if tcomp.a.maxX != 20 || tcomp.b.maxY != 20 {
		t.Fatal("transform compound")
	}
}

func TestPlusStateCloneUnitMatrixDev(t *testing.T) {
	s := newPlusState()
	s.clip = clipShape([][]plusPt{{{0, 0}, {1, 0}, {1, 1}}}, false)
	s.world = plusTranslate(1, 2)
	s.saves = []plusState{*newPlusState()}
	s.containers = []plusContainer{{index: 1, state: *newPlusState()}}
	s.pending = &plusPendingObj{typ: 1, id: 2}
	cl := s.clone()
	if cl.clip == s.clip {
		t.Fatal("clip not cloned")
	}
	if len(cl.saves) != 1 || len(cl.containers) != 1 {
		t.Fatal("stacks not cloned")
	}
	if cl.pending != nil {
		t.Fatal("pending should be nil")
	}
	// empty stacks clone
	s2 := newPlusState()
	s2.saves = nil
	s2.containers = nil
	cl2 := s2.clone()
	if len(cl2.saves) != 0 || len(cl2.containers) != 0 {
		t.Fatal("empty clone")
	}

	// unitScale all units
	cases := []struct {
		unit int
		want float64
	}{
		{plusUnitWorld, 1}, {plusUnitDisplay, 1}, {plusUnitPixel, 1},
		{plusUnitPoint, 96.0 / 72}, {plusUnitInch, 96}, {plusUnitDocument, 96.0 / 300},
		{plusUnitMillimeter, 96 / 25.4},
	}
	for _, c := range cases {
		st := newPlusState()
		st.pageUnit = c.unit
		st.pageScale = 1
		sx, sy := st.unitScale()
		if math.Abs(sx-c.want) > 1e-9 || math.Abs(sy-c.want) > 1e-9 {
			t.Fatalf("unit %d got %v,%v want %v", c.unit, sx, sy, c.want)
		}
	}
	// pageScale <= 0 鈫?no multiply; default unit
	st := newPlusState()
	st.pageUnit = plusUnitPoint
	st.pageScale = 0
	sx, _ := st.unitScale()
	if math.Abs(sx-96.0/72) > 1e-9 {
		t.Fatalf("scale<=0 got %v", sx)
	}
	st2 := newPlusState()
	st2.pageScale = 2
	st2.pageUnit = plusUnitPoint
	sx, sy := st2.unitScale()
	if math.Abs(sx-2*96.0/72) > 1e-9 || math.Abs(sy-2*96.0/72) > 1e-9 {
		t.Fatal("scale multiply")
	}

	// matrix with ts active
	st3 := newPlusState()
	st3.world = plusTranslate(10, 0)
	st3.tsActive = true
	st3.tsWorld = plusTranslate(0, 5)
	m := st3.matrix()
	q := m.apply(plusPt{0, 0})
	if q != (plusPt{10, 5}) {
		t.Fatalf("ts matrix=%v", q)
	}
	// ts active but identity
	st3.tsWorld = plusIdent()
	if q := st3.matrix().apply(plusPt{0, 0}); q != (plusPt{10, 0}) {
		t.Fatalf("ts ident=%v", q)
	}
	// dev
	if d := st3.dev(plusPt{1, 1}); d != (plusPt{11, 1}) {
		t.Fatalf("dev=%v", d)
	}
	// applyTo with nil dc and scale
	if q := st3.applyTo(nil, plusPt{1, 1}); q != (plusPt{11, 1}) {
		t.Fatalf("applyTo nil=%v", q)
	}
	dc := newDeviceContext()
	dc.pixelScale = 2
	if q := st3.applyTo(dc, plusPt{1, 1}); q != (plusPt{22, 2}) {
		t.Fatalf("applyTo scale=%v", q)
	}
}

func TestPlusReaders(t *testing.T) {
	b := bCat(bU16(0x1234), bU16(0), bU32(0xDEADBEEF), bF32(1.5))
	if pU16(b, 0) != 0x1234 {
		t.Fatal("pU16")
	}
	if pU16(b, -1) != 0 || pU16(b, 100) != 0 {
		t.Fatal("pU16 bounds")
	}
	if pU32(b, 4) != 0xDEADBEEF {
		t.Fatal("pU32")
	}
	if pU32(b, -1) != 0 || pU32(b, 100) != 0 {
		t.Fatal("pU32 bounds")
	}
	want := int32(-559038737)
	if pI32(b, 4) != want {
		t.Fatal("pI32")
	}
	if pF32(b, 8) != 1.5 {
		t.Fatal("pF32")
	}
	if pARGB(0xFF112233) != (color.RGBA{0x11, 0x22, 0x33, 0xFF}) {
		t.Fatal("pARGB")
	}
	if pColor(b, 4) != pARGB(0xDEADBEEF) {
		t.Fatal("pColor")
	}
	m := pMatrix(bCat(bF32(1), bF32(2), bF32(3), bF32(4), bF32(5), bF32(6)), 0)
	if m.M11 != 1 || m.Dy != 6 {
		t.Fatalf("pMatrix=%v", m)
	}
	rect := pRect(rectData(1, -2, 3, -4), 0)
	if rect.X != 1 || rect.Y != -2 || rect.W != 3 || rect.H != -4 {
		t.Fatalf("pRect=%v", rect)
	}
	rf := pRectF(rectFData(1, 2, 3, 4), 0)
	if rf.X != 1 || rf.H != 4 {
		t.Fatalf("pRectF=%v", rf)
	}
	pf := pPointF(bCat(bF32(7), bF32(8)), 0)
	if pf != (plusPt{7, 8}) {
		t.Fatalf("pPointF=%v", pf)
	}
}

func TestPPointRDelta(t *testing.T) {
	if _, _, ok := pPointRDelta(nil, 0); ok {
		t.Fatal("empty should fail")
	}
	// 1-byte unsigned 7-bit
	v, n, ok := pPointRDelta([]byte{10}, 0)
	if !ok || v != 10 || n != 1 {
		t.Fatalf("v=%v n=%d ok=%v", v, n, ok)
	}
	// 1-byte negative: 0x7F & 0x7F = 127 >= 64 鈫?-1
	v, n, ok = pPointRDelta([]byte{0x7F}, 0)
	if !ok || v != -1 || n != 1 {
		t.Fatalf("neg v=%v", v)
	}
	// 2-byte: high bit set, value 0x80 0x05 = 5
	v, n, ok = pPointRDelta([]byte{0x80, 0x05}, 0)
	if !ok || v != 5 || n != 2 {
		t.Fatalf("2byte v=%v n=%d", v, n)
	}
	// 2-byte negative: 0xBF 0xFF 鈫?0x3FFF = 16383 >= 16384? no 鈫?16383
	// use 0xFF 0xFF 鈫?0x7FFF = 32767 >= 16384 鈫?-1
	v, n, ok = pPointRDelta([]byte{0xFF, 0xFF}, 0)
	if !ok || v != -1 || n != 2 {
		t.Fatalf("2byte neg v=%v", v)
	}
	// truncated 2-byte
	if _, _, ok := pPointRDelta([]byte{0x80}, 0); ok {
		t.Fatal("truncated 2byte should fail")
	}
}

func TestPPoints(t *testing.T) {
	// zero count
	if pts, _ := pPoints(nil, 0, 0, 0); pts != nil {
		t.Fatal("count 0")
	}
	// float absolute
	b := pointBytes([2]float32{1, 2}, [2]float32{3, 4})
	pts, no := pPoints(b, 0, 2, 0)
	if len(pts) != 2 || pts[1] != (plusPt{3, 4}) || no != 16 {
		t.Fatalf("float pts=%v no=%d", pts, no)
	}
	// truncated float: still returns what fits
	pts, _ = pPoints(b, 0, 5, 0)
	if len(pts) != 2 {
		t.Fatalf("partial=%v", pts)
	}
	// short buffer capHint branch (o >= len)
	if pts, _ := pPoints([]byte{1, 2}, 100, 1, 0); len(pts) != 0 {
		t.Fatal("o>=len")
	}
	// 16-bit absolute
	b16 := pointBytes16([2]int16{1, 2}, [2]int16{-3, 4})
	pts, no = pPoints(b16, 0, 2, plusFlagC)
	if len(pts) != 2 || pts[1] != (plusPt{-3, 4}) || no != 8 {
		t.Fatalf("i16 pts=%v no=%d", pts, no)
	}
	// truncated 16-bit
	pts, _ = pPoints(b16, 0, 10, plusFlagC)
	if len(pts) != 2 {
		t.Fatal("partial i16")
	}
	// relative delta P
	rel := []byte{1, 2, 3, 4}
	pts, no = pPoints(rel, 0, 2, plusFlagP)
	if len(pts) != 2 || pts[0] != (plusPt{1, 2}) || pts[1] != (plusPt{4, 6}) || no != 4 {
		t.Fatalf("rel pts=%v no=%d", pts, no)
	}
	// relative with truncated dy (ok1 true, ok2 false)
	pts, _ = pPoints([]byte{1}, 0, 2, plusFlagP)
	if len(pts) != 0 {
		t.Fatal("rel trunc dy")
	}
	// relative truncated dx
	pts, _ = pPoints(nil, 0, 1, plusFlagP)
	if len(pts) != 0 {
		t.Fatal("rel trunc dx")
	}
}

func TestPointInPolys(t *testing.T) {
	poly := []plusPt{{0, 0}, {10, 0}, {10, 10}, {0, 10}}
	if !pointInPolys([][]plusPt{poly}, false, 5, 5) {
		t.Fatal("winding inside")
	}
	if pointInPolys([][]plusPt{poly}, false, 15, 5) {
		t.Fatal("winding outside")
	}
	if !pointInPolys([][]plusPt{poly}, true, 5, 5) {
		t.Fatal("evenodd inside")
	}
	// degenerate poly (<2 points) skipped
	if pointInPolys([][]plusPt{{{0, 0}}}, false, 0, 0) {
		t.Fatal("degenerate")
	}
	// horizontal edge skipped; point at y=5 is inside via the vertical edges
	horiz := []plusPt{{0, 5}, {10, 5}, {10, 10}, {0, 10}}
	if !pointInPolys([][]plusPt{horiz}, false, 5, 5) {
		t.Fatal("at horizontal edge")
	}
	// downward edge decrements winding
	down := []plusPt{{0, 10}, {10, 10}, {10, 0}, {0, 0}}
	if !pointInPolys([][]plusPt{down}, false, 5, 5) {
		t.Fatal("reverse winding inside")
	}
	// evenOdd with two nested squares
	outer := []plusPt{{0, 0}, {10, 0}, {10, 10}, {0, 10}}
	inner := []plusPt{{2, 2}, {8, 2}, {8, 8}, {2, 8}}
	if pointInPolys([][]plusPt{outer, inner}, true, 5, 5) {
		t.Fatal("evenodd hole")
	}
	if !pointInPolys([][]plusPt{outer, inner}, false, 5, 5) {
		t.Fatal("winding both same dir inside")
	}
}

func TestPPathPointTypes(t *testing.T) {
	if tps := pPathPointTypes(nil, 0, 0, false); tps != nil {
		t.Fatal("count 0")
	}
	// non-rle
	types := pPathPointTypes([]byte{1, 2, 3}, 0, 5, false)
	if len(types) != 3 || types[2] != 3 {
		t.Fatalf("non-rle=%v", types)
	}
	// rle: header 0x43 = 0x40 set + count 3
	tps := pPathPointTypes([]byte{0x43, 0x01, 0x42, 0x03}, 0, 5, true)
	if len(tps) != 5 || tps[0] != 1 || tps[3] != 3 {
		t.Fatalf("rle=%v", tps)
	}
	// rle bit 0x80 forces Bezier
	tps = pPathPointTypes([]byte{0xC2, 0x01}, 0, 2, true)
	if len(tps) != 2 || tps[0]&plusPathPointTypeTypeMask != plusPathPointTypeBezier {
		t.Fatalf("rle bezier=%v", tps)
	}
	// rle missing bit 0x40 鈫?stop
	tps = pPathPointTypes([]byte{0x02, 0x01}, 0, 2, true)
	if len(tps) != 0 {
		t.Fatalf("rle stop=%v", tps)
	}
	// rle count 0 鈫?stop
	tps = pPathPointTypes([]byte{0x40, 0x01}, 0, 2, true)
	if len(tps) != 0 {
		t.Fatalf("rle zero count=%v", tps)
	}
	// truncated header
	tps = pPathPointTypes([]byte{0x41}, 0, 2, true)
	if len(tps) != 0 {
		t.Fatalf("rle truncated=%v", tps)
	}
}

func TestPPathPointsR(t *testing.T) {
	b := []byte{1, 2, 3, 4}
	pts, no := pPathPointsR(b, 0, 2)
	if len(pts) != 2 || pts[1] != (plusPt{4, 6}) || no != 4 {
		t.Fatalf("r=%v no=%d", pts, no)
	}
	// truncated
	pts, _ = pPathPointsR([]byte{1}, 0, 2)
	if len(pts) != 0 {
		t.Fatal("trunc")
	}
	pts, _ = pPathPointsR(nil, 0, 1)
	if len(pts) != 0 {
		t.Fatal("empty")
	}
}

func TestMinInt(t *testing.T) {
	if minInt(2, 3) != 2 || minInt(5, 1) != 1 {
		t.Fatal("minInt")
	}
}
