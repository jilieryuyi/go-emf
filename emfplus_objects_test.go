package emf

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

func TestEMFPlusObjectTypeEnumeration(t *testing.T) {
	types := []int{
		plusObjInvalid,
		plusObjBrush,
		plusObjPen,
		plusObjPath,
		plusObjRegion,
		plusObjImage,
		plusObjFont,
		plusObjStringFormat,
		plusObjImageAttrs,
		plusObjCustomLineCap,
	}
	for want, typ := range types {
		if typ != want {
			t.Fatalf("MS-EMFPLUS ObjectType[%d] = %d, want %d", want, typ, want)
		}
	}
	if _, ok := parsePlusObject(bU32(0), plusObjInvalid); ok {
		t.Fatal("ObjectTypeInvalid must not decode as a valid object")
	}
}

func TestParsePlusObjectDispatch(t *testing.T) {
	if _, ok := parsePlusObject([]byte{1, 2}, plusObjBrush); ok {
		t.Fatal("short data should fail")
	}
	if _, ok := parsePlusObject(bU32(0), 99); ok {
		t.Fatal("unknown type should fail")
	}
	cases := []struct {
		typ  int
		data []byte
	}{
		{plusObjBrush, plusSolidBrushData(0x11223344)},
		{plusObjPen, plusPenData(0, plusUnitPixel, 2, 0xFF0000FF)},
		{plusObjPath, plusPathData([]uint8{0, 1}, [][2]float32{{0, 0}, {5, 6}})},
		{plusObjRegion, plusRegionRectData(0, 0, 10, 10)},
		{plusObjImage, plusBitmapObjectData(1, 1, 4, plusPixel32bppARGB, 0, []byte{0, 0, 255, 255})},
		{plusObjFont, plusFontObjectData(12, plusUnitPoint, 0, "Arial")},
		{plusObjStringFormat, plusStringFormatData()},
		{plusObjImageAttrs, plusImageAttrsData(1, 0xFFFFFFFF)},
		{plusObjCustomLineCap, bCat(bU32(0), bU32(0), make([]byte, 60))},
	}
	for _, c := range cases {
		o, ok := parsePlusObject(c.data, c.typ)
		if !ok {
			t.Fatalf("type %d failed", c.typ)
		}
		if o.kind != c.typ {
			t.Fatalf("kind=%d want %d", o.kind, c.typ)
		}
	}
	// Each object kind must populate the right member.
	if o, ok := parsePlusObject(plusSolidBrushData(1), plusObjBrush); !ok || o.brush == nil {
		t.Fatal("brush member")
	}
	if o, ok := parsePlusObject(plusPenData(0, plusUnitPixel, 1, 0), plusObjPen); !ok || o.pen == nil {
		t.Fatal("pen member")
	}
	if o, ok := parsePlusObject(plusPathData([]uint8{0}, [][2]float32{{1, 2}}), plusObjPath); !ok || o.path == nil {
		t.Fatal("path member")
	}
	if o, ok := parsePlusObject(plusRegionRectData(0, 0, 1, 1), plusObjRegion); !ok || o.region == nil {
		t.Fatal("region member")
	}
	if o, ok := parsePlusObject(plusBitmapObjectData(1, 1, 4, plusPixel32bppARGB, 0, []byte{1, 2, 3, 4}), plusObjImage); !ok || o.image == nil {
		t.Fatal("image member")
	}
	if o, ok := parsePlusObject(plusFontObjectData(12, plusUnitPoint, 0, "F"), plusObjFont); !ok || o.font == nil {
		t.Fatal("font member")
	}
	if o, ok := parsePlusObject(plusStringFormatData(), plusObjStringFormat); !ok || o.fmt == nil {
		t.Fatal("format member")
	}
	if o, ok := parsePlusObject(plusImageAttrsData(0, 0), plusObjImageAttrs); !ok || o.imgAttr == nil {
		t.Fatal("attrs member")
	}
	if o, ok := parsePlusObject(bCat(bU32(0), bU32(0), make([]byte, 60)), plusObjCustomLineCap); !ok || o.cap == nil {
		t.Fatal("cap member")
	}
	// Failed decodes inside each case.
	bad := []struct {
		typ  int
		data []byte
	}{
		{plusObjBrush, bU32(0)},
		{plusObjPen, bU32(0)},
		{plusObjPath, bU32(0)},
		{plusObjRegion, bU32(0)},
		{plusObjImage, bU32(0)},
		{plusObjFont, bU32(0)},
		{plusObjStringFormat, bU32(0)},
		{plusObjImageAttrs, bU32(0)},
		{plusObjCustomLineCap, bU32(0)},
	}
	for _, c := range bad {
		if _, ok := parsePlusObject(c.data, c.typ); ok {
			t.Fatalf("type %d short should fail", c.typ)
		}
	}
}

func TestParsePlusBrushAllKinds(t *testing.T) {
	// Short header.
	if _, _, ok := parsePlusBrush(bU32(0), 0); ok {
		t.Fatal("short header")
	}
	// Unknown kind.
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(99)), 0); ok {
		t.Fatal("unknown kind")
	}
	// Solid.
	br, no, ok := parsePlusBrush(plusSolidBrushData(0x11223344), 0)
	if !ok || br.kind != plusBrushSolid || no != 12 {
		t.Fatalf("solid ok=%v kind=%d no=%d", ok, br.kind, no)
	}
	if br.solid.A != 0x11 || br.solid.R != 0x22 || br.solid.G != 0x33 || br.solid.B != 0x44 {
		t.Fatalf("solid color %+v", br.solid)
	}
	// Solid truncated.
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(plusBrushSolid)), 0); ok {
		t.Fatal("solid trunc")
	}
	// Hatch.
	br, no, ok = parsePlusBrush(plusHatchBrushData(3, 0xFF112233, 0xFF445566), 0)
	if !ok || br.kind != plusBrushHatch || br.hatchStyle != 3 || no != 20 {
		t.Fatalf("hatch ok=%v kind=%d style=%d no=%d", ok, br.kind, br.hatchStyle, no)
	}
	if br.hatchFg.R != 0x11 || br.hatchBg.B != 0x66 {
		t.Fatalf("hatch colors %+v %+v", br.hatchFg, br.hatchBg)
	}
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(1), make([]byte, 8)), 0); ok {
		t.Fatal("hatch trunc")
	}
	// Texture without transform: flags, wrap, then image.
	tex := bCat(bU32(0), bU32(plusBrushTexture), bU32(0), bU32(1),
		plusBitmapObjectData(1, 1, 4, plusPixel32bppARGB, 0, []byte{10, 20, 30, 255}))
	br, _, ok = parsePlusBrush(tex, 0)
	if !ok || br.kind != plusBrushTexture || br.wrapMode != 1 || br.image == nil || br.hasMatrix {
		t.Fatalf("texture ok=%v %+v", ok, br)
	}
	// Texture with transform.
	texM := bCat(bU32(0), bU32(plusBrushTexture), bU32(plusBrushDataTransform), bU32(0),
		plusMatrixData(plusScale(3, 3)),
		plusBitmapObjectData(1, 1, 4, plusPixel32bppARGB, 0, []byte{10, 20, 30, 255}))
	br, _, ok = parsePlusBrush(texM, 0)
	if !ok || !br.hasMatrix || br.matrix.M11 != 3 {
		t.Fatalf("texture matrix ok=%v %+v", ok, br)
	}
	// NoTransform suppresses use of the transform, but the matrix is still present.
	texN := bCat(bU32(0), bU32(plusBrushTexture), bU32(plusBrushDataTransform|plusBrushDataNoTransform), bU32(0),
		plusMatrixData(plusScale(3, 3)),
		plusBitmapObjectData(1, 1, 4, plusPixel32bppARGB, 0, []byte{10, 20, 30, 255}))
	if br, _, ok = parsePlusBrush(texN, 0); !ok || !br.hasMatrix || !br.noTransform || br.matrix.M11 != 3 {
		t.Fatalf("texture noTransform ok=%v %+v", ok, br)
	}
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(plusBrushTexture), bU32(0x200), bU32(0)), 0); ok {
		t.Fatal("texture unknown flags")
	}
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(plusBrushTexture), bU32(0), bU32(5)), 0); ok {
		t.Fatal("texture invalid wrap mode")
	}
	// Texture transform truncated matrix.
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(plusBrushTexture), bU32(plusBrushDataTransform), bU32(0), make([]byte, 4)), 0); ok {
		t.Fatal("texture trunc matrix")
	}
	// Texture truncated header.
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(plusBrushTexture), make([]byte, 4)), 0); ok {
		t.Fatal("texture trunc hdr")
	}
	// Texture bad image.
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(plusBrushTexture), bU32(0), bU32(0), bU32(0)), 0); ok {
		t.Fatal("texture bad image")
	}
}

func plusPathGradientPrefix(flags uint32) []byte {
	return bCat(bU32(0), bU32(plusBrushPathGradient),
		bU32(flags), bU32(0), // flags, wrapMode
		bU32(0xFF00FF00), // center color
		bF32(1), bF32(2), // center point
		bI32(0), // surround count
	)
}

func TestParsePlusBrushPathGradient(t *testing.T) {
	// Basic with boundary points and no optional data.
	base := bCat(plusPathGradientPrefix(0),
		bI32(2), bF32(10), bF32(20), bF32(30), bF32(40))
	br, _, ok := parsePlusBrush(base, 0)
	if !ok || br.kind != plusBrushPathGradient || len(br.boundaryPts) != 2 {
		t.Fatalf("pathgrad ok=%v %+v", ok, br)
	}
	if br.boundaryPts[0].X != 10 || br.boundaryPts[1].Y != 40 || br.centerPt.X != 1 || br.centerCol.G != 0xFF {
		t.Fatalf("pathgrad fields %+v", br)
	}
	// Surround colors.
	sur := bCat(bU32(0), bU32(plusBrushPathGradient), bU32(0), bU32(0), bU32(0), bF32(0), bF32(0),
		bI32(2), bU32(0xFFFF0000), bU32(0xFF00FF00),
		bI32(1), bF32(1), bF32(1))
	br, _, ok = parsePlusBrush(sur, 0)
	if !ok || len(br.surround) != 2 || br.surround[0].R != 0xFF || br.surround[1].G != 0xFF {
		t.Fatalf("surround ok=%v %+v", ok, br.surround)
	}
	// Negative surround count.
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(plusBrushPathGradient), bU32(0), bU32(0), bU32(0), bF32(0), bF32(0), bI32(-1)), 0); ok {
		t.Fatal("negative surround")
	}
	// Truncated surround data.
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(plusBrushPathGradient), bU32(0), bU32(0), bU32(0), bF32(0), bF32(0), bI32(2), bU32(0)), 0); ok {
		t.Fatal("trunc surround")
	}
	// Path boundary.
	pathData := plusPathData([]uint8{0, 1}, [][2]float32{{0, 0}, {1, 1}})
	withPath := bCat(plusPathGradientPrefix(plusBrushDataPath),
		bU32(uint32(len(pathData))), pathData)
	br, _, ok = parsePlusBrush(withPath, 0)
	if !ok || br.boundaryPath == nil || len(br.boundaryPath.pts) != 2 {
		t.Fatalf("path boundary ok=%v %+v", ok, br)
	}
	// Path boundary truncated size field.
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataPath), bU32(0)), 0); ok {
		t.Fatal("path boundary size trunc")
	}
	// Path boundary size beyond buffer.
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataPath), bU32(100), bU32(0)), 0); ok {
		t.Fatal("path boundary overrun")
	}
	// Path boundary bad path data.
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataPath), bU32(4), bU32(0)), 0); ok {
		t.Fatal("path boundary bad path")
	}
	// Points boundary truncated / negative.
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(0), bI32(-1)), 0); ok {
		t.Fatal("neg boundary count")
	}
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(0), bI32(3), bF32(1)), 0); ok {
		t.Fatal("trunc boundary count")
	}
	// Header truncated before nSur.
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(plusBrushPathGradient), make([]byte, 12)), 0); ok {
		t.Fatal("trunc header")
	}
	// Transform matrix.
	withT := bCat(plusPathGradientPrefix(plusBrushDataTransform), bI32(0), plusMatrixData(plusScale(4, 4)))
	br, _, ok = parsePlusBrush(withT, 0)
	if !ok || !br.hasMatrix || br.matrix.M11 != 4 {
		t.Fatalf("transform ok=%v %+v", ok, br)
	}
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataTransform), bI32(0), make([]byte, 8)), 0); ok {
		t.Fatal("trunc transform")
	}
	// Preset blend.
	preset := bCat(plusPathGradientPrefix(plusBrushDataPreset), bI32(0),
		bI32(2),
		bF32(0), bF32(1),
		bU32(0xFFFF0000), bU32(0xFF0000FF))
	br, _, ok = parsePlusBrush(preset, 0)
	if !ok || len(br.blendPos) != 2 || len(br.presetCols) != 2 || br.blendPos[1] != 1 || br.presetCols[1].B != 0xFF {
		t.Fatalf("preset ok=%v %+v", ok, br)
	}
	// Preset header truncated.
	if _, _, ok := parsePlusBrush(plusPathGradientPrefix(plusBrushDataPreset), 0); ok {
		t.Fatal("preset trunc hdr")
	}
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataPreset), bI32(-1)), 0); ok {
		t.Fatal("preset neg count")
	}
	// Preset over limit.
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataPreset), bI32(1<<21)), 0); ok {
		t.Fatal("preset over limit")
	}
	// Preset count field missing after the boundary section.
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataPreset), bI32(0)), 0); ok {
		t.Fatal("preset count missing")
	}
	// Preset count field present but out of range.
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataPreset), bI32(0), bI32(-1)), 0); ok {
		t.Fatal("preset neg count after boundary")
	}
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataPreset), bI32(0), bI32(1<<21)), 0); ok {
		t.Fatal("preset over limit after boundary")
	}
	for _, v := range []float32{-0.1, 1.1, float32(math.NaN())} {
		invalidPreset := bCat(plusPathGradientPrefix(plusBrushDataPreset), bI32(0),
			bI32(2), bF32(v), bF32(1), bU32(0xFFFF0000), bU32(0xFF0000FF))
		if _, _, ok := parsePlusBrush(invalidPreset, 0); ok {
			t.Fatalf("path preset position %v accepted", v)
		}
	}
	// BoundaryData without the path flag: neither a path nor points size fits.
	noBoundary := bCat(bU32(0), bU32(plusBrushPathGradient),
		bU32(0), bU32(0), bU32(0), bF32(0), bF32(0), bI32(0))
	if _, _, ok := parsePlusBrush(noBoundary, 0); ok {
		t.Fatal("boundary trunc")
	}
	// Path boundary with no size field available.
	truncPath := plusPathGradientPrefix(plusBrushDataPath)
	if _, _, ok := parsePlusBrush(truncPath, 0); ok {
		t.Fatal("path boundary size field trunc")
	}
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataPreset), bI32(2), make([]byte, 12)), 0); ok {
		t.Fatal("preset trunc data")
	}
	// PathGradient supports horizontal blend data only.
	blendV := bCat(bI32(2), bF32(0), bF32(1), bF32(0.25), bF32(0.75))
	blendH := bCat(bI32(2), bF32(0), bF32(1), bF32(0.25), bF32(0.75))
	withBlend := bCat(plusPathGradientPrefix(plusBrushDataBlendH), bI32(0), blendH)
	br, _, ok = parsePlusBrush(withBlend, 0)
	if !ok || len(br.blendFacV) != 0 || len(br.blendFac) != 2 || br.blendFac[1] != 0.75 {
		t.Fatalf("blendH ok=%v %+v", ok, br)
	}
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataBlendV), bI32(0), blendV), 0); ok {
		t.Fatal("path gradient blendV")
	}
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataBlendH), bI32(0)), 0); ok {
		t.Fatal("blendH trunc")
	}
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataPreset|plusBrushDataBlendH)), 0); ok {
		t.Fatal("path gradient preset and blend flags")
	}
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(0x200), bI32(0)), 0); ok {
		t.Fatal("path gradient unknown flags")
	}
	// Focus.
	focus := bCat(plusPathGradientPrefix(plusBrushDataFocus), bI32(0), bU32(2), bF32(0.25), bF32(0.75))
	br, _, ok = parsePlusBrush(focus, 0)
	if !ok || br.focusX != 0.25 || br.focusY != 0.75 {
		t.Fatalf("focus ok=%v %+v", ok, br)
	}
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataFocus), bI32(0), bU32(1), bF32(0), bF32(0)), 0); ok {
		t.Fatal("focus bad size")
	}
	if _, _, ok := parsePlusBrush(bCat(plusPathGradientPrefix(plusBrushDataFocus), bI32(0), bU32(2)), 0); ok {
		t.Fatal("focus trunc")
	}
	for _, v := range []float32{0, 1, -0.1, 1.1, float32(math.NaN())} {
		invalidFocus := bCat(plusPathGradientPrefix(plusBrushDataFocus), bI32(0), bU32(2), bF32(v), bF32(0.5))
		if _, _, ok := parsePlusBrush(invalidFocus, 0); ok {
			t.Fatalf("focus x=%v accepted", v)
		}
	}
	invalidWrap := bCat(bU32(0), bU32(plusBrushPathGradient), bU32(0), bU32(5),
		bU32(0), bF32(0), bF32(0), bI32(0), bI32(0))
	if _, _, ok := parsePlusBrush(invalidWrap, 0); ok {
		t.Fatal("path gradient invalid wrap mode")
	}
}

func TestParsePlusBlendFactors(t *testing.T) {
	data := bCat(bI32(2), bF32(0), bF32(1), bF32(0.1), bF32(0.9))
	pos, fac, no, ok := parsePlusBlendFactors(data, 0)
	if !ok || len(pos) != 2 || len(fac) != 2 || no != len(data) {
		t.Fatalf("blend ok=%v %v %v %d", ok, pos, fac, no)
	}
	if pos[1] != 1 || math.Abs(fac[0]-0.1) > 1e-6 || math.Abs(fac[1]-0.9) > 1e-6 {
		t.Fatalf("blend values %v %v", pos, fac)
	}
	if _, _, _, ok := parsePlusBlendFactors([]byte{1, 2}, 0); ok {
		t.Fatal("short header")
	}
	if _, _, _, ok := parsePlusBlendFactors(bI32(-1), 0); ok {
		t.Fatal("negative count")
	}
	if _, _, _, ok := parsePlusBlendFactors(bCat(bI32(3), bF32(0)), 0); ok {
		t.Fatal("truncated data")
	}
	if _, _, _, ok := parsePlusBlendFactors(bCat(bI32(1<<21)), 0); ok {
		t.Fatal("over limit")
	}
	if _, _, _, ok := parsePlusBlendFactors(bCat(bI32(1), bF32(0), bF32(1)), 0); ok {
		t.Fatal("blend factors require at least two positions")
	}
	invalidBlend := func(p0, p1, f0, f1 float32) []byte {
		return bCat(bI32(2), bF32(p0), bF32(p1), bF32(f0), bF32(f1))
	}
	for _, data := range [][]byte{
		invalidBlend(0.1, 1, 0, 1),
		invalidBlend(0, 0.9, 0, 1),
		invalidBlend(-0.1, 1, 0, 1),
		invalidBlend(0, 1.1, 0, 1),
		invalidBlend(0, 1, -0.1, 1),
		invalidBlend(0, 1, 0, 1.1),
		invalidBlend(0, 1, float32(math.NaN()), 1),
	} {
		if _, _, _, ok := parsePlusBlendFactors(data, 0); ok {
			t.Fatalf("invalid blend factors %v accepted", data)
		}
	}
}

func TestParsePlusBrushLinearGradient(t *testing.T) {
	prefix := func(flags uint32) []byte {
		return bCat(bU32(0), bU32(plusBrushLinearGradient),
			bU32(flags), bU32(2), // flags, wrap
			rectFData(1, 2, 3, 4),
			bU32(0xFFFF0000), bU32(0xFF00FF00),
			bU32(0), bU32(0)) // Reserved1, Reserved2
	}
	br, _, ok := parsePlusBrush(prefix(0), 0)
	if !ok || br.kind != plusBrushLinearGradient || br.wrapMode != 2 || br.rect.W != 3 {
		t.Fatalf("linear ok=%v %+v", ok, br)
	}
	if br.startCol.R != 0xFF || br.endCol.G != 0xFF {
		t.Fatalf("linear colors %+v %+v", br.startCol, br.endCol)
	}
	// Header truncated.
	if _, _, ok := parsePlusBrush(bCat(bU32(0), bU32(plusBrushLinearGradient), make([]byte, 20)), 0); ok {
		t.Fatal("linear trunc")
	}
	// Transform.
	br, _, ok = parsePlusBrush(bCat(prefix(plusBrushDataTransform), plusMatrixData(plusScale(5, 5))), 0)
	if !ok || !br.hasMatrix || br.matrix.M11 != 5 {
		t.Fatalf("linear transform ok=%v %+v", ok, br)
	}
	if _, _, ok := parsePlusBrush(bCat(prefix(plusBrushDataTransform), make([]byte, 4)), 0); ok {
		t.Fatal("linear transform trunc")
	}
	// Preset: PositionCount + positions + colors.
	preset := bCat(prefix(plusBrushDataPreset), bI32(2),
		bF32(0.25), bF32(0.75),
		bU32(0xFF112233), bU32(0xFF445566))
	br, _, ok = parsePlusBrush(preset, 0)
	if !ok || len(br.blendPos) != 2 || br.blendPos[0] != 0.25 || br.blendPos[1] != 0.75 {
		t.Fatalf("linear preset ok=%v %+v", ok, br.blendPos)
	}
	if len(br.presetCols) != 2 || br.presetCols[0].R != 0x11 || br.presetCols[1].R != 0x44 {
		t.Fatalf("linear preset cols %+v", br.presetCols)
	}
	if _, _, ok := parsePlusBrush(prefix(plusBrushDataPreset), 0); ok {
		t.Fatal("linear preset trunc hdr")
	}
	if _, _, ok := parsePlusBrush(bCat(prefix(plusBrushDataPreset), bI32(-1)), 0); ok {
		t.Fatal("linear preset neg")
	}
	if _, _, ok := parsePlusBrush(bCat(prefix(plusBrushDataPreset), bI32(2), make([]byte, 12)), 0); ok {
		t.Fatal("linear preset trunc data")
	}
	for _, v := range []float32{-0.1, 1.1, float32(math.NaN())} {
		invalidPreset := bCat(prefix(plusBrushDataPreset), bI32(2), bF32(v), bF32(1),
			bU32(0xFF112233), bU32(0xFF445566))
		if _, _, ok := parsePlusBrush(invalidPreset, 0); ok {
			t.Fatalf("linear preset position %v accepted", v)
		}
	}
	// Blend V + H.
	bv := bCat(bI32(2), bF32(0), bF32(1), bF32(0.2), bF32(0.3))
	bh := bCat(bI32(2), bF32(0), bF32(1), bF32(0.4), bF32(0.5))
	br, _, ok = parsePlusBrush(bCat(prefix(plusBrushDataBlendV|plusBrushDataBlendH), bv, bh), 0)
	if !ok || len(br.blendFacV) != 2 || len(br.blendFac) != 2 {
		t.Fatalf("linear blend ok=%v %+v", ok, br)
	}
	if math.Abs(br.blendFacV[1]-0.3) > 1e-6 || math.Abs(br.blendFac[1]-0.5) > 1e-6 {
		t.Fatalf("linear blend factors %v %v", br.blendFacV, br.blendFac)
	}
	if _, _, ok := parsePlusBrush(bCat(prefix(plusBrushDataBlendV)), 0); ok {
		t.Fatal("linear blendV trunc")
	}
	if _, _, ok := parsePlusBrush(bCat(prefix(plusBrushDataBlendH)), 0); ok {
		t.Fatal("linear blendH trunc")
	}
	if _, _, ok := parsePlusBrush(bCat(prefix(plusBrushDataPreset|plusBrushDataBlendH)), 0); ok {
		t.Fatal("linear preset and blend flags")
	}
	if _, _, ok := parsePlusBrush(prefix(0x200), 0); ok {
		t.Fatal("linear unknown flags")
	}
	invalidWrap := bCat(bU32(0), bU32(plusBrushLinearGradient), bU32(0), bU32(5),
		rectFData(1, 2, 3, 4), bU32(0), bU32(0), bU32(0), bU32(0))
	if _, _, ok := parsePlusBrush(invalidWrap, 0); ok {
		t.Fatal("linear invalid wrap mode")
	}
	// Unknown kind after linear handled earlier.
}

// capArrowData builds an AdjustableArrowCap payload (8 + 60 bytes).
func capArrowData() []byte {
	body := bCat(
		bF32(10), bF32(8), bF32(2), // width, height, middle inset
		bU32(1), bU32(0), bU32(0), bU32(1), // fillState, startCap, endCap, join
		bF32(4), bF32(1.5), // miter limit, width scale
		bF32(1), bF32(2), // fill hot spot
		bF32(3), bF32(4), // line hot spot
	)
	for len(body) < 60 {
		body = append(body, 0)
	}
	return bCat(bU32(0), bU32(0), body)
}

// capCustomData builds a CustomLineCap payload (8 + 48 bytes) with optional paths.
func capCustomData(flags int, fill, line []byte) []byte {
	head := bCat(
		bU32(uint32(flags)), bU32(1), // dataFlags, baseCap
		bF32(2),                   // base inset
		bU32(0), bU32(0), bU32(1), // stroke caps, join
		bF32(3), bF32(1.25), // miter, widthScale
		bF32(1), bF32(1), bF32(2), bF32(2), // hot spots
	)
	body := bCat(bU32(1), bU32(1), head)
	if flags&1 != 0 {
		body = bCat(body, bU32(uint32(len(fill))), fill)
	}
	if flags&2 != 0 {
		body = bCat(body, bU32(uint32(len(line))), line)
	}
	return body
}

func TestParsePlusCustomCap(t *testing.T) {
	if _, _, ok := parsePlusCustomCap([]byte{1, 2, 3}, 0, 3); ok {
		t.Fatal("short header")
	}
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(99)), 0, 8); ok {
		t.Fatal("unknown cap type")
	}
	c, no, ok := parsePlusCustomCap(capArrowData(), 0, 68)
	if !ok || c.capType != 0 || c.width != 10 || c.height != 8 || c.middleInset != 2 || no != 68 {
		t.Fatalf("arrow ok=%v %+v no=%d", ok, c, no)
	}
	if c.fillState != 1 || c.lineJoin != 1 || c.lineMiterLimit != 4 || c.widthScale != 1.5 || c.fillHotSpot.X != 1 || c.lineHotSpot.Y != 4 {
		t.Fatalf("arrow fields %+v", c)
	}
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(0), make([]byte, 20)), 0, 28); ok {
		t.Fatal("arrow trunc")
	}

	pathData := plusPathData([]uint8{0, 1}, [][2]float32{{0, 0}, {1, 1}})
	both := capCustomData(3, pathData, pathData)
	c, _, ok = parsePlusCustomCap(both, 0, len(both))
	if !ok || c.capType != 1 || c.dataFlags != 3 || c.baseCap != 1 || c.baseInset != 2 {
		t.Fatalf("custom ok=%v %+v", ok, c)
	}
	if c.fillPath == nil || c.linePath == nil || len(c.fillPath.pts) != 2 {
		t.Fatalf("custom paths %+v %+v", c.fillPath, c.linePath)
	}
	// Only fill path.
	onlyFill := capCustomData(1, pathData, nil)
	c, _, ok = parsePlusCustomCap(onlyFill, 0, len(onlyFill))
	if !ok || c.fillPath == nil || c.linePath != nil {
		t.Fatalf("fill-only ok=%v %+v", ok, c)
	}
	// Only line path.
	onlyLine := capCustomData(2, nil, pathData)
	c, _, ok = parsePlusCustomCap(onlyLine, 0, len(onlyLine))
	if !ok || c.fillPath != nil || c.linePath == nil {
		t.Fatalf("line-only ok=%v %+v", ok, c)
	}
	// No paths.
	none := capCustomData(0, nil, nil)
	c, _, ok = parsePlusCustomCap(none, 0, len(none))
	if !ok || c.fillPath != nil || c.linePath != nil {
		t.Fatalf("no-path ok=%v %+v", ok, c)
	}
	// Truncated fixed part.
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(1), make([]byte, 10)), 0, 18); ok {
		t.Fatal("custom trunc fixed")
	}
	// Path size missing (dataFlags has fill path but no size field).
	sizeMissing := make([]byte, 48)
	copy(sizeMissing, bU32(1))
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(1), sizeMissing), 0, 8+48); ok {
		t.Fatal("custom path size missing")
	}
	// Path size truncated.
	if _, _, ok := parsePlusCustomCap(capCustomData(1, pathData, nil)[:8+48+2], 0, 8+48+2); ok {
		t.Fatal("custom path size trunc")
	}
	// Path overruns buffer.
	bad := bCat(bU32(0), bU32(1), capCustomHead(1), bU32(100), bU32(0))
	if _, _, ok := parsePlusCustomCap(bad, 0, len(bad)); ok {
		t.Fatal("custom path overrun")
	}
	// Bad fill path data.
	badFill := bCat(bU32(0), bU32(1), capCustomHead(1), bU32(4), bU32(0))
	if _, _, ok := parsePlusCustomCap(badFill, 0, len(badFill)); ok {
		t.Fatal("custom fill bad path")
	}
	// Line path missing size.
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(1), capCustomHead(2), bU32(1), bU32(0)), 0, 8+48+8); ok {
		t.Fatal("custom line missing")
	}
	// Line path size trunc.
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(1), capCustomHead(2), bU32(2), bU32(0), bU32(0)), 0, 8+48+12); ok {
		t.Fatal("custom line trunc size")
	}
	// Line path overrun.
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(1), capCustomHead(2), bU32(2), bU32(0), bU32(100), bU32(0)), 0, 8+48+16); ok {
		t.Fatal("custom line overrun")
	}
	// Line path bad data.
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(1), capCustomHead(2), bU32(2), bU32(0), bU32(4), bU32(0)), 0, 8+48+16); ok {
		t.Fatal("custom line bad path")
	}
	// Line path size field missing (dataFlags only selects the line path).
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(1), capCustomHead(2)), 0, 8+48); ok {
		t.Fatal("custom line size missing")
	}
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(1), capCustomHead(2), bU32(0)), 0, 8+48+2); ok {
		t.Fatal("custom line size trunc field")
	}
	// Line path size overruns the buffer.
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(1), capCustomHead(2), bU32(100), bU32(0)), 0, 8+48+8); ok {
		t.Fatal("custom line size overrun")
	}
	if _, _, ok := parsePlusCustomCap(bCat(bU32(0), bU32(1), capCustomHead(2), bU32(0xFFFFFFFF), bU32(0)), 0, 8+48+8); ok {
		t.Fatal("custom line negative size")
	}
	// end beyond the buffer is clamped.
	bothData := capCustomData(3, pathData, pathData)
	if _, _, ok := parsePlusCustomCap(bothData, 0, len(bothData)+100); !ok {
		t.Fatal("custom cap clamped end")
	}
}

// capCustomHead builds the 48-byte fixed part of a CustomLineCap with the
// given dataFlags.
func capCustomHead(flags int) []byte {
	head := make([]byte, 48)
	copy(head, bU32(uint32(flags)))
	return head
}

func TestParsePlusPenFull(t *testing.T) {
	capBytes := capArrowData()
	if _, _, ok := parsePlusPen([]byte{1, 2, 3}, 0); ok {
		t.Fatal("short pen")
	}
	flags := uint16(plusPenDataTransform | plusPenDataStartCap | plusPenDataEndCap | plusPenDataJoin |
		plusPenDataMiterLimit | plusPenDataLineStyle | plusPenDataDashedCap | plusPenDataDashOffset |
		plusPenDataDashLine | plusPenDataAlignment | plusPenDataCompoundLine)
	data := plusPenData(flags, plusUnitInch, 2.5, 0xFF112233)
	// plusPenData has pre-header before flags: parsePlusPen expects
	// Version(0), Type(0), flags, unit, width. plusPenData now emits that.
	p, _, ok := parsePlusPen(data, 0)
	if !ok {
		t.Fatalf("full pen failed")
	}
	if p.width != 2.5 || p.unit != plusUnitInch || !p.hasMatrix || p.matrix.M11 != 2 {
		t.Fatalf("pen fields %+v", p)
	}
	if p.startCap != 0 || p.endCap != 0 || p.join != 2 || p.miterLimit != 4 || p.lineStyle != 1 || p.dashCap != 0 || p.dashOffset != 1 {
		t.Fatalf("pen caps %+v", p)
	}
	if len(p.dash) != 2 || p.dash[0] != 2 || p.dash[1] != 3 ||
		len(p.compound) != 2 || p.compound[0] != 0.5 || p.compound[1] != 1 || p.alignment != 1 {
		t.Fatalf("pen arrays %+v %+v align=%d", p.dash, p.compound, p.alignment)
	}
	if p.brush.kind != plusBrushSolid || p.brush.solid.B != 0x33 {
		t.Fatalf("pen brush %+v", p.brush)
	}
	// Full pen with custom start/end caps.
	var withCaps []byte
	withCaps = append(withCaps, bU32(0)...)
	withCaps = append(withCaps, bU32(0)...)
	withCaps = append(withCaps, bU32(uint32(plusPenDataCustomStart|plusPenDataCustomEnd))...)
	withCaps = append(withCaps, bU32(plusUnitPixel)...)
	withCaps = append(withCaps, bF32(1)...)
	withCaps = append(withCaps, bU32(uint32(len(capBytes)))...)
	withCaps = append(withCaps, capBytes...)
	withCaps = append(withCaps, bU32(uint32(len(capBytes)))...)
	withCaps = append(withCaps, capBytes...)
	withCaps = append(withCaps, plusSolidBrushData(0xFFFFFFFF)...)
	p, _, ok = parsePlusPen(withCaps, 0)
	if !ok || p.customStart == nil || p.customEnd == nil {
		t.Fatalf("pen custom caps ok=%v", ok)
	}
	// Trailing brush that fails to parse.
	badBrush := bCat(bU32(0), bU32(0), bU32(0), bU32(plusUnitPixel), bF32(1), bU32(0), bU32(99))
	if _, _, ok := parsePlusPen(badBrush, 0); ok {
		t.Fatal("pen bad brush")
	}
	// Prefix helper for truncation tests.
	mk := func(flags uint16, rest []byte) []byte {
		return bCat(bU32(0), bU32(0), bU32(uint32(flags)), bU32(plusUnitPixel), bF32(1), rest)
	}
	badType := mk(0, nil)
	copy(badType[4:8], bU32(1))
	if _, _, ok := parsePlusPen(badType, 0); ok {
		t.Fatal("pen nonzero type")
	}
	if _, _, ok := parsePlusPen(mk(0x2000, nil), 0); ok {
		t.Fatal("pen unknown flags")
	}
	badUnit := mk(0, nil)
	copy(badUnit[12:16], bU32(7))
	if _, _, ok := parsePlusPen(badUnit, 0); ok {
		t.Fatal("pen invalid unit")
	}
	parseOptional := func(flag uint16, value uint32) bool {
		data := bCat(mk(flag, bU32(value)), plusSolidBrushData(0xFF112233))
		_, _, ok := parsePlusPen(data, 0)
		return ok
	}
	validEnums := []struct {
		name   string
		flag   uint16
		values []uint32
	}{
		{"start cap", plusPenDataStartCap, []uint32{0, 1, 2, 3, 0x10, 0x11, 0x12, 0x13, 0x14, 0xF0, 0xFF}},
		{"end cap", plusPenDataEndCap, []uint32{0, 0x14, 0xFF}},
		{"join", plusPenDataJoin, []uint32{0, 1, 2, 3}},
		{"line style", plusPenDataLineStyle, []uint32{0, 1, 2, 3, 4, 5}},
		{"dashed cap", plusPenDataDashedCap, []uint32{0, 2, 3}},
		{"alignment", plusPenDataAlignment, []uint32{0, 1, 2, 3, 4}},
	}
	for _, tc := range validEnums {
		for _, value := range tc.values {
			if !parseOptional(tc.flag, value) {
				t.Errorf("%s enum value %#x rejected", tc.name, value)
			}
		}
	}
	invalidEnums := []struct {
		name  string
		flag  uint16
		value uint32
	}{
		{"start cap", plusPenDataStartCap, 0x15},
		{"end cap", plusPenDataEndCap, 0x20},
		{"join", plusPenDataJoin, 4},
		{"line style", plusPenDataLineStyle, 6},
		{"dashed cap", plusPenDataDashedCap, 1},
		{"alignment", plusPenDataAlignment, 5},
	}
	for _, tc := range invalidEnums {
		if parseOptional(tc.flag, tc.value) {
			t.Errorf("%s enum value %#x accepted", tc.name, tc.value)
		}
	}
	parseCompound := func(values ...float32) bool {
		payload := bI32(int32(len(values)))
		for _, v := range values {
			payload = append(payload, bF32(v)...)
		}
		data := bCat(mk(plusPenDataCompoundLine, payload), plusSolidBrushData(0xFF112233))
		_, _, ok := parsePlusPen(data, 0)
		return ok
	}
	if !parseCompound(0, 0.5, 1) || !parseCompound() {
		t.Fatal("valid compound line values rejected")
	}
	for _, values := range [][]float32{
		{0.5, 0.4},
		{0.5, 0.5},
		{-0.1, 0.5},
		{0.5, 1.1},
		{float32(math.NaN())},
		{float32(math.Inf(1))},
	} {
		if parseCompound(values...) {
			t.Errorf("invalid compound line values %v accepted", values)
		}
	}
	// Each optional field truncation.
	trunc := []struct {
		flag uint16
		pre  []byte
	}{
		{plusPenDataTransform, make([]byte, 8)},
		{plusPenDataStartCap, nil},
		{plusPenDataEndCap, nil},
		{plusPenDataJoin, nil},
		{plusPenDataMiterLimit, nil},
		{plusPenDataLineStyle, nil},
		{plusPenDataDashedCap, nil},
		{plusPenDataDashOffset, nil},
		{plusPenDataDashLine, nil},
		{plusPenDataDashLine, bI32(-1)},
		{plusPenDataDashLine, bCat(bI32(2), bF32(1))},
		{plusPenDataAlignment, nil},
		{plusPenDataCompoundLine, nil},
		{plusPenDataCompoundLine, bI32(-1)},
		{plusPenDataCompoundLine, bCat(bI32(2), bF32(1))},
		{plusPenDataCustomStart, nil},
		{plusPenDataCustomStart, bI32(1000)},
		{plusPenDataCustomStart, bCat(bI32(4), bU32(0))},
		{plusPenDataCustomEnd, nil},
		{plusPenDataCustomEnd, bI32(1000)},
		{plusPenDataCustomEnd, bCat(bI32(4), bU32(0))},
	}
	for i, tc := range trunc {
		if _, _, ok := parsePlusPen(mk(tc.flag, tc.pre), 0); ok {
			t.Fatalf("trunc case %d flag=0x%x should fail", i, tc.flag)
		}
	}
	// Missing brush at the end.
	if _, _, ok := parsePlusPen(mk(0, nil), 0); ok {
		t.Fatal("pen missing brush")
	}
	// Malformed brush at the end.
	if _, _, ok := parsePlusPen(mk(0, bU32(0)), 0); ok {
		t.Fatal("pen bad brush")
	}
}

func TestParsePlusPathVariants(t *testing.T) {
	if _, _, ok := parsePlusPath(make([]byte, 8), 0, 8); ok {
		t.Fatal("short header")
	}
	// Negative count.
	if _, _, ok := parsePlusPath(bCat(bU32(2), bI32(-1), bU32(0)), 0, 12); ok {
		t.Fatal("negative count")
	}
	// Count over the limit.
	if _, _, ok := parsePlusPath(bCat(bU32(2), bI32(1<<21), bU32(0)), 0, 12); ok {
		t.Fatal("count over limit")
	}
	// Float points (version 2, no flags).
	data := plusPathData([]uint8{plusPathPointTypeStart, plusPathPointTypeLine}, [][2]float32{{1, 2}, {3, 4}})
	p, no, ok := parsePlusPath(data, 0, len(data))
	if !ok || len(p.pts) != 2 || p.pts[0].P.X != 1 || p.pts[1].P.Y != 4 || no != (12+16+2+3)&^3 {
		t.Fatalf("float path ok=%v no=%d pts=%+v", ok, no, p.pts)
	}
	// 16-bit points (flag C set, version 1).
	data16 := plusPathData16([]uint8{plusPathPointTypeStart, plusPathPointTypeLine}, [][2]int16{{-1, 2}, {3, -4}})
	p, _, ok = parsePlusPath(data16, 0, len(data16))
	if !ok || len(p.pts) != 2 || p.pts[0].P.X != -1 || p.pts[1].P.Y != -4 {
		t.Fatalf("16-bit path ok=%v pts=%+v", ok, p.pts)
	}
	// Version 1 without C flag forces 16-bit points.
	v1 := bCat(bU32(1), bI32(1), bU32(0), bU16(7), bU16(8), []byte{plusPathPointTypeStart})
	p, _, ok = parsePlusPath(v1, 0, len(v1))
	if !ok || len(p.pts) != 1 || p.pts[0].P.X != 7 || p.pts[0].P.Y != 8 {
		t.Fatalf("v1 path ok=%v pts=%+v", ok, p.pts)
	}
	// Count 0 is allowed.
	zero := bCat(bU32(2), bI32(0), bU32(0))
	p, _, ok = parsePlusPath(zero, 0, len(zero))
	if !ok || len(p.pts) != 0 {
		t.Fatalf("zero path ok=%v", ok)
	}
	// Truncated points.
	if _, _, ok := parsePlusPath(bCat(bU32(2), bI32(2), bU32(0), make([]byte, 8)), 0, 28); ok {
		t.Fatal("trunc points")
	}
	// Truncated types.
	if _, _, ok := parsePlusPath(bCat(bU32(2), bI32(1), bU32(0), pointBytes([2]float32{1, 2})), 0, 20); ok {
		t.Fatal("trunc types")
	}
	// Relative points with RLE types (R flag).
	rle := bCat(bU32(2), bI32(2), bU32(plusPathFlagR),
		[]byte{1, 2, 3, 4}, // two 1-byte deltas per point
		[]byte{0x42, 0x01}, // run of 2 line types
		make([]byte, 4))
	p, _, ok = parsePlusPath(rle, 0, len(rle))
	if !ok || len(p.pts) != 2 || p.pts[0].P.X != 1 || p.pts[0].P.Y != 2 || p.pts[1].P.X != 4 || p.pts[1].P.Y != 6 {
		t.Fatalf("rle path ok=%v pts=%+v", ok, p.pts)
	}
	if p.pts[0].Type != 0x01 || p.pts[1].Type != 0x01 {
		t.Fatalf("rle types %+v", p.pts)
	}
	// Relative truncation: points short.
	if _, _, ok := parsePlusPath(bCat(bU32(2), bI32(4), bU32(plusPathFlagR), []byte{1}), 0, 17); ok {
		t.Fatal("rle trunc points")
	}
	// Relative truncation: types short (two points but 1 type).
	shortTypes := bCat(bU32(2), bI32(2), bU32(plusPathFlagR), []byte{1, 1, 1, 1}, []byte{0x41, 0x01})
	if _, _, ok := parsePlusPath(shortTypes, 0, len(shortTypes)); ok {
		t.Fatal("rle trunc types")
	}
	// Offset takes a slice.
	data = plusPathData([]uint8{0}, [][2]float32{{1, 2}})
	if _, _, ok := parsePlusPath(append([]byte{0xAA, 0xBB}, data...), 2, 2+len(data)); !ok {
		t.Fatal("offset path failed")
	}
	// end beyond len is clamped.
	if _, _, ok := parsePlusPath(data, 0, len(data)+100); !ok {
		t.Fatal("clamped end failed")
	}
}

func TestParsePlusRegionTree(t *testing.T) {
	if _, _, ok := parsePlusRegion(make([]byte, 6), 0, 6); ok {
		t.Fatal("short region")
	}
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(-1)), 0, 8); ok {
		t.Fatal("negative count")
	}
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(1<<21)), 0, 8); ok {
		t.Fatal("count limit")
	}
	// Rect.
	n, _, ok := parsePlusRegion(plusRegionRectData(0, 0, 10, 20), 0, 28)
	if !ok || n.Type != plusRegionRect || n.Rect.W != 10 || n.Rect.H != 20 {
		t.Fatalf("rect region ok=%v %+v", ok, n)
	}
	// Empty and infinite.
	n, _, ok = parsePlusRegion(bCat(bU32(0), bI32(0), bU32(plusRegionEmpty)), 0, 12)
	if !ok || n.Type != plusRegionEmpty {
		t.Fatalf("empty region ok=%v %+v", ok, n)
	}
	n, _, ok = parsePlusRegion(bCat(bU32(0), bI32(0), bU32(plusRegionInfinite)), 0, 12)
	if !ok || n.Type != plusRegionInfinite {
		t.Fatalf("infinite region ok=%v %+v", ok, n)
	}
	// Path.
	pd := plusPathData([]uint8{0, 1}, [][2]float32{{0, 0}, {5, 5}})
	regionPath := bCat(bU32(0), bI32(0), bU32(plusRegionPath), bU32(uint32(len(pd))), pd)
	n, _, ok = parsePlusRegion(regionPath, 0, len(regionPath))
	if !ok || n.Type != plusRegionPath || n.Path == nil || len(n.Path.pts) != 2 {
		t.Fatalf("path region ok=%v %+v", ok, n)
	}
	// Path size 0 (must be > 0).
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(0), bU32(plusRegionPath), bU32(0)), 0, 16); ok {
		t.Fatal("path region size 0")
	}
	// Path truncated size field.
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(0), bU32(plusRegionPath), []byte{1}), 0, 13); ok {
		t.Fatal("path region trunc size")
	}
	// Path overrun.
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(0), bU32(plusRegionPath), bU32(100), bU32(0)), 0, 20); ok {
		t.Fatal("path region overrun")
	}
	// Path invalid data.
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(0), bU32(plusRegionPath), bU32(4), bU32(0)), 0, 20); ok {
		t.Fatal("path region bad path")
	}
	// Rect truncated.
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(0), bU32(plusRegionRect), make([]byte, 8)), 0, 20); ok {
		t.Fatal("rect region trunc")
	}
	// Unknown node type.
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(0), bU32(99)), 0, 12); ok {
		t.Fatal("unknown node")
	}
	// Combine node with two rect leaves: count=2 means 3 nodes (1 + 2).
	rect := bCat(bU32(plusRegionRect), bF32(0), bF32(0), bF32(4), bF32(4))
	tree := bCat(bU32(0), bI32(2), bU32(plusRegionAnd), rect, rect)
	n, _, ok = parsePlusRegion(tree, 0, len(tree))
	if !ok || n.Type != plusRegionAnd || n.Left == nil || n.Right == nil || n.Left.Type != plusRegionRect {
		t.Fatalf("combine region ok=%v %+v", ok, n)
	}
	// Remaining count mismatch (declared 2, only root given).
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(2), bU32(plusRegionRect), bF32(0), bF32(0), bF32(4), bF32(4)), 0, 28); ok {
		t.Fatal("remaining count mismatch")
	}
	// Combine truncated left.
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(2), bU32(plusRegionAnd)), 0, 12); ok {
		t.Fatal("combine no children")
	}
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(2), bU32(plusRegionAnd), bU32(plusRegionRect), make([]byte, 4)), 0, 24); ok {
		t.Fatal("combine trunc left")
	}
	// Combine truncated right (left complete, right header incomplete).
	leftRect := bCat(bU32(plusRegionRect), bF32(0), bF32(0), bF32(4), bF32(4))
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(2), bU32(plusRegionOr), leftRect, make([]byte, 2)), 0, 4+4+20+2); ok {
		t.Fatal("combine trunc right")
	}
	// Region node with less remaining than needed.
	if _, _, ok := parsePlusRegion(bCat(bU32(0), bI32(0), bU32(plusRegionRect)), 0, 12); ok {
		t.Fatal("leaf trunc")
	}
	// Combine truncated right where the right node header itself is cut short
	// but the root still has room for one node header.
	shortRight := bCat(bU32(0), bI32(2), bU32(plusRegionAnd), leftRect, bU32(plusRegionRect), make([]byte, 4))
	if _, _, ok := parsePlusRegion(shortRight, 0, len(shortRight)); ok {
		t.Fatal("combine right node trunc")
	}
	// Offset variant.
	full := plusRegionRectData(0, 0, 3, 3)
	if _, _, ok := parsePlusRegion(append([]byte{0, 0, 0, 0}, full...), 4, 4+len(full)); !ok {
		t.Fatal("offset region")
	}
}

// indexedBitmapData builds an EmfPlusImage of type Bitmap with I flag and palette.
func indexedBitmapData(w, h, stride int, pf uint32, pal []uint32, bits []byte) []byte {
	head := bCat(bU32(0), bU32(1),
		bI32(int32(w)), bI32(int32(h)), bI32(int32(stride)),
		bU32(pf), bU32(0))
	if pf&0x10000 != 0 {
		head = bCat(head, bU32(0), bI32(int32(len(pal))))
		for _, c := range pal {
			head = bCat(head, bU32(c))
		}
	}
	return bCat(head, bits)
}

func TestParsePlusImageBitmap(t *testing.T) {
	if _, _, ok := parsePlusImage(make([]byte, 6), 0, 6); ok {
		t.Fatal("short image")
	}
	if _, _, ok := parsePlusImage(bCat(bU32(0), bU32(99)), 0, 8); ok {
		t.Fatal("unknown image type")
	}
	if _, _, ok := parsePlusImage(bCat(bU32(0), bU32(plusImageDataUnknown)), 0, 8); ok {
		t.Fatal("unknown image data type")
	}
	// Bitmap header truncated.
	if _, _, ok := parsePlusImage(bCat(bU32(0), bU32(1), make([]byte, 8)), 0, 16); ok {
		t.Fatal("bitmap header trunc")
	}
	// Invalid dimensions.
	badDims := []struct{ w, h int }{{0, 1}, {1, 0}, {-1, 1}, {70000, 1}, {1, 70000}}
	for _, d := range badDims {
		if _, _, ok := parsePlusImage(plusBitmapObjectData(d.w, d.h, 4, plusPixel32bppARGB, 0, nil), 0, 64); ok {
			t.Fatalf("dims %d x %d should fail", d.w, d.h)
		}
	}
	// Plain 32bpp bitmap, stride 0 (auto).
	im, _, ok := parsePlusImage(plusBitmapObjectData(2, 1, 0, plusPixel32bppARGB, 0,
		[]byte{1, 2, 3, 4, 5, 6, 7, 8}), 0, 64)
	if !ok || !im.isBitmap || im.img == nil || im.width != 2 || im.height != 1 {
		t.Fatalf("bitmap ok=%v %+v", ok, im)
	}
	// Compressed bitmap (PNG).
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	comp := plusBitmapObjectData(2, 2, 0, plusPixel32bppARGB, plusBitmapDataCompressed, buf.Bytes())
	im, _, ok = parsePlusImage(comp, 0, len(comp))
	if !ok || im.img == nil || im.bitmapType != plusBitmapDataCompressed {
		t.Fatalf("compressed ok=%v %+v", ok, im)
	}
	// Compressed bitmap header dimensions, stride, and pixel format are undefined.
	compIgnored := plusBitmapObjectData(0, -1, -1, plusPixelUndefined, plusBitmapDataCompressed, buf.Bytes())
	im, _, ok = parsePlusImage(compIgnored, 0, len(compIgnored))
	if !ok || im.width != 2 || im.height != 2 || im.img == nil {
		t.Fatalf("compressed ignored fields ok=%v %+v", ok, im)
	}
	// Compressed invalid data.
	badComp := plusBitmapObjectData(2, 2, 0, plusPixel32bppARGB, plusBitmapDataCompressed, []byte{1, 2, 3})
	if _, _, ok := parsePlusImage(badComp, 0, len(badComp)); ok {
		t.Fatal("compressed bad data")
	}
	// Undefined bitmap data types must not be interpreted as pixel data.
	unknownType := plusBitmapObjectData(1, 1, 4, plusPixel32bppARGB, 2, []byte{1, 2, 3, 4})
	if _, _, ok := parsePlusImage(unknownType, 0, len(unknownType)); ok {
		t.Fatal("unknown bitmap data type")
	}
	// Palette: missing count.
	palTrunc := bCat(bU32(0), bU32(1), bI32(1), bI32(1), bI32(0), bU32(plusPixel8bppIndexed), bU32(0), bU32(0))
	if _, _, ok := parsePlusImage(palTrunc[:24], 0, 24); ok {
		t.Fatal("palette header trunc")
	}
	if _, _, ok := parsePlusImage(palTrunc[:28], 0, 28); ok {
		t.Fatal("palette count field trunc")
	}
	// Palette count negative / over 256.
	for _, n := range []int32{-1, 300} {
		bad := bCat(plusBitmapObjectData(1, 1, 0, plusPixel8bppIndexed, 0, nil), bU32(0), bI32(n))
		if _, _, ok := parsePlusImage(bad, 0, len(bad)); ok {
			t.Fatalf("palette count %d should fail", n)
		}
	}
	// Palette data truncated.
	palShort := bCat(plusBitmapObjectData(1, 1, 0, plusPixel8bppIndexed, 0, nil), bU32(0), bI32(2), bU32(1))
	if _, _, ok := parsePlusImage(palShort, 0, len(palShort)); ok {
		t.Fatal("palette data trunc")
	}
	badPaletteStyle := indexedBitmapData(1, 1, 4, plusPixel8bppIndexed, []uint32{0xFF010203}, []byte{0, 0, 0, 0})
	badPaletteStyle[28] = 0x08
	if _, _, ok := parsePlusImage(badPaletteStyle, 0, len(badPaletteStyle)); ok {
		t.Fatal("unknown palette style flag")
	}
	missingPalette := plusBitmapObjectData(2, 1, 4, plusPixel8bppIndexed, plusBitmapDataPixel, []byte{0, 1, 0, 0})
	if _, _, ok := parsePlusImage(missingPalette, 0, len(missingPalette)); ok {
		t.Fatal("indexed bitmap without required palette")
	}
	// Palette present and valid, 8bpp indexed with 0-index pixel.
	pal := []uint32{0xFF00FF00, 0xFF0000FF}
	okData := indexedBitmapData(2, 1, 4, plusPixel8bppIndexed, pal, []byte{0, 1, 0, 0})
	im, _, ok = parsePlusImage(okData, 0, len(okData))
	if !ok || im.img == nil {
		t.Fatalf("indexed ok=%v", ok)
	}
	// Empty palette uses the current default palette fallback.
	emptyPal := indexedBitmapData(2, 1, 4, plusPixel8bppIndexed, nil, []byte{0, 1, 0, 0})
	if im, _, ok = parsePlusImage(emptyPal, 0, len(emptyPal)); !ok || im.img == nil {
		t.Fatalf("indexed default palette ok=%v", ok)
	}
	// Unsupported bpp -> decodePlusBitmap false.
	badPF := plusBitmapObjectData(1, 1, 0, 3<<8, 0, make([]byte, 4))
	if _, _, ok := parsePlusImage(badPF, 0, len(badPF)); ok {
		t.Fatal("unsupported bpp")
	}
	// Decode failure propagates.
	trunc := plusBitmapObjectData(2, 2, 8, plusPixel32bppARGB, 0, make([]byte, 4))
	if _, _, ok := parsePlusImage(trunc, 0, len(trunc)); ok {
		t.Fatal("truncated bits")
	}
	// Metafile image.
	meta := bCat(bU32(0), bU32(plusImageDataMetafile), bU32(plusMetafileDataWmf), bU32(4), []byte{1, 2, 3, 4})
	im, _, ok = parsePlusImage(meta, 0, len(meta))
	if !ok || !im.isMeta || im.metaType != plusMetafileDataWmf || len(im.metaData) != 4 || im.width != 1 {
		t.Fatalf("meta ok=%v %+v", ok, im)
	}
	for _, typ := range []int{plusMetafileDataWmfPlaceable, plusMetafileDataEmf, plusMetafileDataEmfPlusOnly, plusMetafileDataEmfPlusDual} {
		meta = bCat(bU32(0), bU32(plusImageDataMetafile), bU32(uint32(typ)), bU32(0))
		if got, _, ok := parsePlusImage(meta, 0, len(meta)); !ok || got.metaType != typ {
			t.Fatalf("metafile type %d ok=%v meta=%+v", typ, ok, got)
		}
	}
	for _, typ := range []uint32{0, 6, 0xFFFFFFFF} {
		meta = bCat(bU32(0), bU32(plusImageDataMetafile), bU32(typ), bU32(0))
		if _, _, ok := parsePlusImage(meta, 0, len(meta)); ok {
			t.Fatalf("invalid metafile data type %d accepted", typ)
		}
	}
	// Meta header truncated.
	if _, _, ok := parsePlusImage(bCat(bU32(0), bU32(2), bU32(1)), 0, 12); ok {
		t.Fatal("meta trunc")
	}
	// Meta size beyond end.
	if _, _, ok := parsePlusImage(bCat(bU32(0), bU32(2), bU32(1), bU32(100), bU32(0)), 0, 20); ok {
		t.Fatal("meta overrun")
	}
}

func TestDecodePlusBitmapFormats(t *testing.T) {
	// bpp==0.
	if _, _, ok := decodePlusBitmap(nil, 0, 0, 1, 1, 0, 0, nil); ok {
		t.Fatal("bpp 0")
	}
	if _, _, ok := decodePlusBitmapLimits(nil, -1, 0, 1, 1, 0, plusPixel32bppARGB, nil, DefaultLimits()); ok {
		t.Fatal("negative bitmap data offset")
	}
	if _, _, ok := decodePlusBitmapLimits(make([]byte, 4), 0, 8, 1, 1, 0, plusPixel32bppARGB, nil, DefaultLimits()); ok {
		t.Fatal("bitmap data end exceeds input")
	}
	if _, _, ok := decodePlusBitmapLimits(nil, 0, 0, 1, 2, 4, plusPixel32bppARGB, nil, Limits{
		MaxImagePixels: 2,
		MaxImageBytes:  4,
	}); ok {
		t.Fatal("bitmap rows exceed byte limit")
	}
	if ^uint(0)>>63 != 0 {
		maxInt := int(^uint(0) >> 1)
		maxUint64 := ^uint64(0)
		width := int((maxUint64-31)/64 + 1)
		if _, _, ok := decodePlusBitmapLimits(nil, 0, 0, width, 1, 0, plusPixel64bppARGB, nil, Limits{
			MaxImagePixels: int64(maxInt),
			MaxImageBytes:  maxInt,
		}); ok {
			t.Fatal("overflowing bitmap row size")
		}
		minInt := -maxInt - 1
		if _, _, ok := decodePlusBitmapLimits(nil, 0, 0, 1, 1, minInt, plusPixel32bppARGB, nil, DefaultLimits()); ok {
			t.Fatal("minimum integer stride")
		}
	}
	if _, _, ok := decodePlusBitmap(make([]byte, 8), 0, 8, 2, 1, 4, plusPixel32bppARGB, nil); ok {
		t.Fatal("stride shorter than pixel row")
	}
	if _, _, ok := decodePlusBitmap(make([]byte, 8), 0, 8, 1, 1, 6, plusPixel32bppARGB, nil); ok {
		t.Fatal("stride not DWORD aligned")
	}
	// 1bpp with default palette.
	bits := []byte{0x80, 0x00, 0x00, 0x00} // 2 pixels: index 1 then index 0
	img, no, ok := decodePlusBitmap(bits, 0, len(bits), 2, 1, 0, plusPixel1bppIndexed, nil)
	if !ok || no != 4 {
		t.Fatalf("1bpp ok=%v no=%d", ok, no)
	}
	rgba := img.(*image.RGBA)
	if rgba.RGBAAt(0, 0).R != 255 || rgba.RGBAAt(1, 0).R != 0 {
		t.Fatalf("1bpp pixels %+v %+v", rgba.RGBAAt(0, 0), rgba.RGBAAt(1, 0))
	}
	// 4bpp with default palette: pixel0 index 0, pixel1 index 15.
	bits4 := []byte{0x0F, 0x00, 0x00, 0x00}
	img, _, ok = decodePlusBitmap(bits4, 0, len(bits4), 2, 1, 0, plusPixel4bppIndexed, nil)
	if !ok {
		t.Fatal("4bpp")
	}
	rgba = img.(*image.RGBA)
	if rgba.RGBAAt(0, 0).R != 0 || rgba.RGBAAt(1, 0).R != 255 {
		t.Fatalf("4bpp pixels %+v %+v", rgba.RGBAAt(0, 0), rgba.RGBAAt(1, 0))
	}
	// 8bpp with explicit palette and third pixel index 5 out of palette bounds.
	pal := color.Palette{color.RGBA{10, 20, 30, 255}}
	bits8 := []byte{0, 5, 0, 0}
	img, _, ok = decodePlusBitmap(bits8, 0, len(bits8), 2, 1, 0, plusPixel8bppIndexed, pal)
	if !ok {
		t.Fatal("8bpp")
	}
	rgba = img.(*image.RGBA)
	if rgba.RGBAAt(0, 0).R != 10 || rgba.RGBAAt(1, 0).G != 0 {
		t.Fatalf("8bpp pixels %+v %+v", rgba.RGBAAt(0, 0), rgba.RGBAAt(1, 0))
	}
	// 16bpp gray.
	gray := []byte{0x40, 0x00, 0x80, 0x00}
	img, _, ok = decodePlusBitmap(gray, 0, len(gray), 2, 1, 0, plusPixel16bppGray, nil)
	if !ok {
		t.Fatal("16 gray")
	}
	rgba = img.(*image.RGBA)
	if rgba.RGBAAt(0, 0).R != 0x40 || rgba.RGBAAt(1, 0).R != 0x80 {
		t.Fatalf("16 gray pixels %+v", rgba.RGBAAt(0, 0))
	}
	// 16bpp RGB555: red 31 -> 255.
	// 0x7C00 = R=31, G=0, B=0
	v555 := uint16(31 << 10)
	rgb555 := []byte{byte(v555), byte(v555 >> 8), 0, 0}
	img, _, ok = decodePlusBitmap(rgb555, 0, len(rgb555), 1, 1, 0, plusPixel16bppRGB555, nil)
	if !ok {
		t.Fatal("555")
	}
	rgba = img.(*image.RGBA)
	if rgba.RGBAAt(0, 0).R != 255 || rgba.RGBAAt(0, 0).G != 0 {
		t.Fatalf("555 pixel %+v", rgba.RGBAAt(0, 0))
	}
	// 16bpp RGB565: green 63 -> 255.
	v565 := uint16(63 << 5)
	rgb565 := []byte{byte(v565), byte(v565 >> 8), 0, 0}
	img, _, ok = decodePlusBitmap(rgb565, 0, len(rgb565), 1, 1, 0, plusPixel16bppRGB565, nil)
	if !ok {
		t.Fatal("565")
	}
	if img.(*image.RGBA).RGBAAt(0, 0).G != 255 {
		t.Fatalf("565 pixel %+v", img.(*image.RGBA).RGBAAt(0, 0))
	}
	// 16bpp ARGB1555 opaque blue.
	vA := uint16(0x8000 | 31)
	argb1555 := []byte{byte(vA), byte(vA >> 8), 0, 0}
	img, _, ok = decodePlusBitmap(argb1555, 0, len(argb1555), 1, 1, 0, plusPixel16bppARGB1555, nil)
	if !ok {
		t.Fatal("1555")
	}
	px := img.(*image.RGBA).RGBAAt(0, 0)
	if px.B != 255 || px.A != 255 {
		t.Fatalf("1555 pixel %+v", px)
	}
	// 16bpp ARGB1555 transparent.
	vA0 := uint16(0x0000)
	argb1555t := []byte{byte(vA0), byte(vA0 >> 8), 0, 0}
	img, _, ok = decodePlusBitmap(argb1555t, 0, len(argb1555t), 1, 1, 0, plusPixel16bppARGB1555, nil)
	if !ok {
		t.Fatal("1555 transparent")
	}
	if img.(*image.RGBA).RGBAAt(0, 0).A != 0 {
		t.Fatalf("1555 transparent alpha")
	}
	// 24bpp BGR memory order -> RGBA.
	bgr := []byte{10, 20, 30, 0}
	img, _, ok = decodePlusBitmap(bgr, 0, len(bgr), 1, 1, 0, plusPixel24bppRGB, nil)
	if !ok {
		t.Fatal("24bpp")
	}
	px = img.(*image.RGBA).RGBAAt(0, 0)
	if px.R != 30 || px.G != 20 || px.B != 10 || px.A != 255 {
		t.Fatalf("24bpp pixel %+v", px)
	}
	// 32bpp ARGB straight.
	argb := []byte{1, 2, 3, 4}
	img, _, ok = decodePlusBitmap(argb, 0, len(argb), 1, 1, 0, plusPixel32bppARGB, nil)
	if !ok {
		t.Fatal("32bpp")
	}
	px = img.(*image.RGBA).RGBAAt(0, 0)
	if px.R != 3 || px.G != 2 || px.B != 1 || px.A != 4 {
		t.Fatalf("32bpp pixel %+v", px)
	}
	// 32bpp PARGB premultiplied: A=128, R=128 -> 255 (clamped), G=64 -> 127, B=0.
	pargb := []byte{0, 64, 128, 128}
	img, _, ok = decodePlusBitmap(pargb, 0, len(pargb), 1, 1, 0, plusPixel32bppPARGB, nil)
	if !ok {
		t.Fatal("pargb")
	}
	px = img.(*image.RGBA).RGBAAt(0, 0)
	if px.R != 255 || px.G != 127 || px.B != 0 || px.A != 128 {
		t.Fatalf("pargb pixel %+v", px)
	}
	// 32bpp PARGB with A=0 stays untouched.
	pargb0 := []byte{10, 20, 30, 0}
	img, _, ok = decodePlusBitmap(pargb0, 0, len(pargb0), 1, 1, 0, plusPixel32bppPARGB, nil)
	if !ok {
		t.Fatal("pargb zero alpha")
	}
	px = img.(*image.RGBA).RGBAAt(0, 0)
	if px.A != 0 || px.R != 30 {
		t.Fatalf("pargb zero alpha pixel %+v", px)
	}
	// 32bpp PARGB clamping all three channels when premultiplied values exceed alpha.
	pargbClamp := []byte{200, 200, 200, 100}
	img, _, ok = decodePlusBitmap(pargbClamp, 0, len(pargbClamp), 1, 1, 0, plusPixel32bppPARGB, nil)
	if !ok {
		t.Fatal("pargb clamp")
	}
	px = img.(*image.RGBA).RGBAAt(0, 0)
	if px.R != 255 || px.G != 255 || px.B != 255 || px.A != 100 {
		t.Fatalf("pargb clamp pixel %+v", px)
	}
	// 48bpp: bytes in pairs; R at +4, G at +2, B at +0 (high byte of each 16-bit).
	b48 := []byte{0x00, 0x10, 0x00, 0x20, 0x00, 0x30, 0, 0}
	img, _, ok = decodePlusBitmap(b48, 0, len(b48), 1, 1, 0, plusPixel48bppRGB, nil)
	if !ok {
		t.Fatal("48bpp")
	}
	px = img.(*image.RGBA).RGBAAt(0, 0)
	if px.R != 0x30 || px.G != 0x20 || px.B != 0x10 || px.A != 255 {
		t.Fatalf("48bpp pixel %+v", px)
	}
	// 64bpp: R at +4, G at +2, B at +0, A at +6.
	b64 := []byte{0, 0x10, 0, 0x20, 0, 0x30, 0, 0x40}
	img, _, ok = decodePlusBitmap(b64, 0, len(b64), 1, 1, 0, plusPixel64bppARGB, nil)
	if !ok {
		t.Fatal("64bpp")
	}
	px = img.(*image.RGBA).RGBAAt(0, 0)
	if px.R != 0x30 || px.G != 0x20 || px.B != 0x10 || px.A != 0x40 {
		t.Fatalf("64bpp pixel %+v", px)
	}
	// 64bpp PARGB: unpremultiplies when alpha != 0.
	// A=128, R=128 -> 255, G=64 -> 127, B=0.
	b64p := []byte{0, 0x10, 0, 0x20, 0, 0x30, 0, 0x40}
	_ = b64p
	pargb64 := make([]byte, 8)
	pargb64[3] = 0x80 // G = 128 (high byte of the 16-bit channel)
	pargb64[7] = 0x80 // A = 128
	img, _, ok = decodePlusBitmap(pargb64, 0, len(pargb64), 1, 1, 0, plusPixel64bppPARGB, nil)
	if !ok {
		t.Fatal("64 pargb")
	}
	px = img.(*image.RGBA).RGBAAt(0, 0)
	if px.G != 255 || px.A != 128 {
		t.Fatalf("64 pargb pixel %+v", px)
	}
	// 64bpp PARGB with A=0 leaves channels intact.
	pargb64z := make([]byte, 8)
	pargb64z[3] = 0x55
	img, _, ok = decodePlusBitmap(pargb64z, 0, len(pargb64z), 1, 1, 0, plusPixel64bppPARGB, nil)
	if !ok {
		t.Fatal("64 pargb zero alpha")
	}
	px = img.(*image.RGBA).RGBAAt(0, 0)
	if px.A != 0 || px.G != 0x55 {
		t.Fatalf("64 pargb zero alpha pixel %+v", px)
	}
	// Negative stride is normalised.
	img, _, ok = decodePlusBitmap([]byte{1, 2, 3, 4}, 0, 4, 1, 1, -4, plusPixel32bppARGB, nil)
	if !ok || img == nil {
		t.Fatal("negative stride")
	}
	// Insufficient data.
	if _, _, ok := decodePlusBitmap([]byte{1, 2}, 0, 2, 2, 2, 8, plusPixel32bppARGB, nil); ok {
		t.Fatal("insufficient data")
	}
	// Multiple rows with stride padding.
	rows := make([]byte, 2*8)
	rows[8+2] = 200
	img, _, ok = decodePlusBitmap(rows, 0, len(rows), 1, 2, 8, plusPixel32bppARGB, nil)
	if !ok {
		t.Fatal("rows")
	}
	if img.(*image.RGBA).RGBAAt(0, 1).R != 200 {
		t.Fatalf("row 1 pixel %+v", img.(*image.RGBA).RGBAAt(0, 1))
	}
	// 8bpp default palette path inside decoder (isIndexed + empty palette).
	img, _, ok = decodePlusBitmap([]byte{128, 0, 0, 0}, 0, 4, 1, 1, 0, plusPixel8bppIndexed, nil)
	if !ok || img.(*image.RGBA).RGBAAt(0, 0).R != 128 {
		t.Fatal("8bpp default palette in decoder")
	}
}

func TestPaletteHelpers(t *testing.T) {
	for _, bpp := range []int{1, 4, 8} {
		p := defaultPlusPalette(bpp)
		want := map[int]int{1: 2, 4: 16, 8: 256}[bpp]
		if len(p) != want {
			t.Fatalf("palette %d: len=%d want %d", bpp, len(p), want)
		}
	}
	if defaultPlusPalette(3) != nil {
		t.Fatal("unknown bpp should return nil palette")
	}
	// paletteColor in range.
	c := paletteColor(color.Palette{color.RGBA{1, 2, 3, 4}}, 0)
	if c.R != 1 || c.G != 2 || c.B != 3 || c.A != 4 {
		t.Fatalf("paletteColor in-range %+v", c)
	}
	// paletteColor out of range (negative and too large).
	if c = paletteColor(color.Palette{color.RGBA{1, 2, 3, 4}}, -1); c != (color.RGBA{0, 0, 0, 255}) {
		t.Fatalf("paletteColor negative %+v", c)
	}
	if c = paletteColor(color.Palette{color.RGBA{1, 2, 3, 4}}, 5); c != (color.RGBA{0, 0, 0, 255}) {
		t.Fatalf("paletteColor too large %+v", c)
	}
	// unpremultiply branches.
	if r, g, b := unpremultiply(color.RGBA{10, 20, 30, 0}); r != 0 || g != 0 || b != 0 {
		t.Fatal("unpremultiply A=0")
	}
	if r, g, b := unpremultiply(color.RGBA{10, 20, 30, 255}); r != 10 || g != 20 || b != 30 {
		t.Fatal("unpremultiply A=255")
	}
	if r, g, b := unpremultiply(color.RGBA{100, 50, 0, 200}); r != 127 || g != 63 || b != 0 {
		t.Fatalf("unpremultiply mid %d %d %d", r, g, b)
	}
	if r, g, b := unpremultiply(color.RGBA{200, 100, 255, 100}); r != 255 || g != 255 || b != 255 {
		t.Fatalf("unpremultiply clamp %d %d %d", r, g, b)
	}
}

func TestParsePlusFontObject(t *testing.T) {
	if _, _, ok := parsePlusFont(make([]byte, 12), 0, 12); ok {
		t.Fatal("short font")
	}
	// Negative length.
	if _, _, ok := parsePlusFont(bCat(bU32(0), bF32(12), bU32(0), bU32(0), bU32(0), bI32(-1)), 0, 24); ok {
		t.Fatal("negative length")
	}
	// Length beyond buffer.
	if _, _, ok := parsePlusFont(bCat(bU32(0), bF32(12), bU32(0), bU32(0), bU32(0), bI32(5), bU16('a')), 0, 28); ok {
		t.Fatal("length overrun")
	}
	// Normal font: family padded to 4 bytes.
	data := plusFontObjectData(14.5, plusUnitInch, 3, "Arial")
	f, no, ok := parsePlusFont(data, 0, len(data))
	if !ok || f.emSize != 14.5 || f.unit != plusUnitInch || f.style != 3 || f.family != "Arial" {
		t.Fatalf("font ok=%v %+v", ok, f)
	}
	if no != (24+5*2+3)&^3 {
		t.Fatalf("font no=%d", no)
	}
	// Empty family.
	data = plusFontObjectData(9, plusUnitPixel, 0, "")
	f, no, ok = parsePlusFont(data, 0, len(data))
	if !ok || f.family != "" || no != 24 {
		t.Fatalf("empty family ok=%v %+v no=%d", ok, f, no)
	}
	// Wide characters (UTF-16 surrogate pair / BMP char).
	data = plusFontObjectData(9, plusUnitPixel, 0, "寰蒋闆呴粦")
	f, _, ok = parsePlusFont(data, 0, len(data))
	if !ok || f.family != "寰蒋闆呴粦" {
		t.Fatalf("unicode family ok=%v %+v", ok, f)
	}
	// Offset and end clamped.
	data = append(bU32(0xFFFFFFFF), plusFontObjectData(9, plusUnitPixel, 0, "X")...)
	f, _, ok = parsePlusFont(data, 4, len(data)+50)
	if !ok || f.family != "X" {
		t.Fatalf("offset font ok=%v %+v", ok, f)
	}
}

func TestParsePlusStringFormatObject(t *testing.T) {
	if _, _, ok := parsePlusStringFormat(make([]byte, 30), 0, 30); ok {
		t.Fatal("short format")
	}
	// end beyond the buffer is clamped.
	if _, _, ok := parsePlusStringFormat(make([]byte, 30), 0, 60); ok {
		t.Fatal("short format clamped")
	}
	// Base format with no tabs/ranges.
	f, no, ok := parsePlusStringFormat(plusStringFormatData(), 0, 60)
	if !ok || f.language != 1 || math.Abs(f.leading-1.2) > 1e-6 || no != 60 {
		t.Fatalf("format ok=%v %+v no=%d", ok, f, no)
	}
	// Full fields with tab stops and ranges.
	full := bCat(
		bU32(0), bU32(0x10), bI32(0x409), bU32(1), bU32(2), bU32(3), bI32(4),
		bF32(5), bI32(6), bF32(7), bF32(8), bF32(9), bU32(10),
		bI32(2), bI32(1),
		bF32(11), bF32(12), // tab stops
		bI32(3), bI32(4), // char range
	)
	f, no, ok = parsePlusStringFormat(full, 0, len(full))
	if !ok || no != len(full) {
		t.Fatalf("full format ok=%v no=%d", ok, no)
	}
	if f.flags != 0x10 || f.language != 0x409 || f.align != 1 || f.lineAlign != 2 || f.digitSub != 3 ||
		f.digitLang != 4 || f.tabOffset != 5 || f.hotkey != 6 || f.leading != 7 || f.trailing != 8 ||
		f.tracking != 9 || f.trimming != 10 {
		t.Fatalf("full format fields %+v", f)
	}
	if len(f.tabStops) != 2 || f.tabStops[0] != 11 || f.tabStops[1] != 12 {
		t.Fatalf("tab stops %v", f.tabStops)
	}
	if len(f.ranges) != 1 || f.ranges[0].first != 3 || f.ranges[0].length != 4 {
		t.Fatalf("ranges %+v", f.ranges)
	}
	// Negative counts / over-limit / truncated.
	neg := bCat(bU32(0), bU32(0), bI32(0), bU32(0), bU32(0), bU32(0), bU32(0),
		bF32(0), bI32(0), bF32(0), bF32(0), bF32(0), bU32(0), bI32(-1), bI32(0))
	if _, _, ok := parsePlusStringFormat(neg, 0, len(neg)); ok {
		t.Fatal("negative tab count")
	}
	neg2 := bCat(bU32(0), bU32(0), bI32(0), bU32(0), bU32(0), bU32(0), bU32(0),
		bF32(0), bI32(0), bF32(0), bF32(0), bF32(0), bU32(0), bI32(0), bI32(-1))
	if _, _, ok := parsePlusStringFormat(neg2, 0, len(neg2)); ok {
		t.Fatal("negative range count")
	}
	big := bCat(bU32(0), bU32(0), bI32(0), bU32(0), bU32(0), bU32(0), bU32(0),
		bF32(0), bI32(0), bF32(0), bF32(0), bF32(0), bU32(0), bI32(1<<17), bI32(0))
	if _, _, ok := parsePlusStringFormat(big, 0, len(big)); ok {
		t.Fatal("tab count over limit")
	}
	big2 := bCat(bU32(0), bU32(0), bI32(0), bU32(0), bU32(0), bU32(0), bU32(0),
		bF32(0), bI32(0), bF32(0), bF32(0), bF32(0), bU32(0), bI32(0), bI32(1<<17))
	if _, _, ok := parsePlusStringFormat(big2, 0, len(big2)); ok {
		t.Fatal("range count over limit")
	}
	trunc := bCat(bU32(0), bU32(0), bI32(0), bU32(0), bU32(0), bU32(0), bU32(0),
		bF32(0), bI32(0), bF32(0), bF32(0), bF32(0), bU32(0), bI32(2), bI32(0), bF32(1))
	if _, _, ok := parsePlusStringFormat(trunc, 0, len(trunc)); ok {
		t.Fatal("tab data trunc")
	}
}

func TestParsePlusImageAttrsObject(t *testing.T) {
	if _, _, ok := parsePlusImageAttrs(make([]byte, 12), 0); ok {
		t.Fatal("short attrs")
	}
	a, no, ok := parsePlusImageAttrs(plusImageAttrsData(2, 0xFF112233), 0)
	if !ok || no != 24 || a.wrapMode != 2 || a.clampColor.R != 0x11 || a.objectClamp != 0 {
		t.Fatalf("attrs ok=%v %+v %d", ok, a, no)
	}
	// ObjectClamp set.
	data := bCat(bU32(0), bU32(0), bU32(1), bU32(0xFF000000), bU32(1), bU32(0))
	a, _, ok = parsePlusImageAttrs(data, 0)
	if !ok || a.objectClamp != 1 {
		t.Fatalf("objectClamp %+v", a)
	}
}

func TestRegionClipFromNode(t *testing.T) {
	// nil -> infinite clip.
	c := regionClipFromNode(nil, plusIdent())
	if c.op != clipOpInfinite {
		t.Fatalf("nil op=%d", c.op)
	}
	if c = regionClipFromNode(&plusRegionNode{Type: plusRegionInfinite}, plusIdent()); c.op != clipOpInfinite {
		t.Fatalf("infinite op=%d", c.op)
	}
	if c = regionClipFromNode(&plusRegionNode{Type: plusRegionEmpty}, plusIdent()); c.op != clipOpEmpty {
		t.Fatalf("empty op=%d", c.op)
	}
	// Rect is transformed by the matrix.
	m := plusTranslate(10, 20)
	c = regionClipFromNode(&plusRegionNode{Type: plusRegionRect, Rect: plusRectF{0, 0, 5, 5}}, m)
	if c.op != clipOpShape || len(c.polys) != 1 || len(c.polys[0]) != 4 {
		t.Fatalf("rect clip %+v", c)
	}
	if c.minX != 10 || c.minY != 20 || c.maxX != 15 || c.maxY != 25 {
		t.Fatalf("rect clip bounds %v %v %v %v", c.minX, c.minY, c.maxX, c.maxY)
	}
	// Path node.
	p := &plusPath{pts: []plusPathPoint{
		{P: plusPt{0, 0}, Type: plusPathPointTypeStart},
		{P: plusPt{4, 0}, Type: plusPathPointTypeLine},
		{P: plusPt{4, 4}, Type: plusPathPointTypeLine},
		{P: plusPt{0, 4}, Type: plusPathPointTypeLine},
		{Type: plusPathPointTypeClose},
	}}
	m = plusTranslate(2, 3)
	c = regionClipFromNode(&plusRegionNode{Type: plusRegionPath, Path: p}, m)
	if c.op != clipOpShape || len(c.polys) != 1 || c.minX != 2 || c.minY != 3 || c.maxX != 6 || c.maxY != 7 {
		t.Fatalf("path clip %+v", c)
	}
	// Path node with nil path -> empty.
	if c = regionClipFromNode(&plusRegionNode{Type: plusRegionPath}, plusIdent()); c.op != clipOpEmpty {
		t.Fatalf("nil path op=%d", c.op)
	}
	// Unknown node type -> infinite.
	if c = regionClipFromNode(&plusRegionNode{Type: 0x9999}, plusIdent()); c.op != clipOpInfinite {
		t.Fatalf("unknown node op=%d", c.op)
	}
	// Combine nodes map to clip ops.
	rect := func() *plusRegionNode { return &plusRegionNode{Type: plusRegionRect, Rect: plusRectF{0, 0, 1, 1}} }
	pairs := []struct {
		t  uint32
		op byte
	}{
		{plusRegionAnd, clipOpIntersect},
		{plusRegionOr, clipOpUnion},
		{plusRegionXor, clipOpXor},
		{plusRegionExclude, clipOpExclude},
		{plusRegionComplement, clipOpComplement},
	}
	for _, pr := range pairs {
		n := &plusRegionNode{Type: pr.t, Left: rect(), Right: rect()}
		c = regionClipFromNode(n, plusIdent())
		if c.op != pr.op || c.a == nil || c.b == nil {
			t.Fatalf("combine %d op=%d want %d", pr.t, c.op, pr.op)
		}
		if regionOpToClipOp(pr.t) != pr.op {
			t.Fatalf("regionOpToClipOp(%d)=%d", pr.t, regionOpToClipOp(pr.t))
		}
	}
	if regionOpToClipOp(0x9999) != clipOpShape {
		t.Fatal("unknown region op")
	}
}

func TestPathPolysAndSegments(t *testing.T) {
	if pathPolys(nil) != nil {
		t.Fatal("nil path polys")
	}
	if pathSegments(nil) != nil {
		t.Fatal("nil path segments")
	}
	// Start + lines + close.
	p := &plusPath{pts: []plusPathPoint{
		{P: plusPt{0, 0}, Type: plusPathPointTypeStart},
		{P: plusPt{10, 0}, Type: plusPathPointTypeLine},
		{P: plusPt{10, 10}, Type: plusPathPointTypeLine},
		{P: plusPt{0, 0}, Type: plusPathPointTypeLine | plusPathPointTypeClose},
		{P: plusPt{20, 20}, Type: plusPathPointTypeStart},
		{P: plusPt{30, 30}, Type: plusPathPointTypeLine},
	}}
	polys := pathPolys(p)
	if len(polys) != 2 || len(polys[0]) != 4 || len(polys[1]) != 2 {
		t.Fatalf("polys %+v", polys)
	}
	// Degenerate sub-path (single point) is dropped on flush.
	short := &plusPath{pts: []plusPathPoint{
		{P: plusPt{1, 1}, Type: plusPathPointTypeStart},
		{P: plusPt{2, 2}, Type: plusPathPointTypeStart},
	}}
	if polys = pathPolys(short); len(polys) != 0 {
		t.Fatalf("single-point paths should be dropped: %+v", polys)
	}
	// Bezier segment (3 bezier points) flattens into the polygon.
	bez := &plusPath{pts: []plusPathPoint{
		{P: plusPt{0, 0}, Type: plusPathPointTypeStart},
		{P: plusPt{0, 0}, Type: plusPathPointTypeBezier},
		{P: plusPt{10, 0}, Type: plusPathPointTypeBezier},
		{P: plusPt{10, 10}, Type: plusPathPointTypeBezier},
	}}
	polys = pathPolys(bez)
	if len(polys) != 1 || len(polys[0]) != 1+8 {
		t.Fatalf("bezier polys %d len=%d", len(polys), len(polys[0]))
	}
	// Bezier points with no preceding start are ignored.
	orphan := &plusPath{pts: []plusPathPoint{
		{P: plusPt{1, 1}, Type: plusPathPointTypeBezier},
	}}
	if polys = pathPolys(orphan); polys != nil {
		t.Fatalf("orphan bezier polys %+v", polys)
	}
	// Bezier that is interrupted: only two bezier points, so the partial
	// curve is discarded and the degenerate sub-path is dropped.
	partial := &plusPath{pts: []plusPathPoint{
		{P: plusPt{0, 0}, Type: plusPathPointTypeStart},
		{P: plusPt{1, 0}, Type: plusPathPointTypeBezier},
		{P: plusPt{2, 0}, Type: plusPathPointTypeBezier},
	}}
	if polys = pathPolys(partial); len(polys) != 0 {
		t.Fatalf("partial bezier polys %+v", polys)
	}
	// Close flag on a start point flushes immediately.
	closingStart := &plusPath{pts: []plusPathPoint{
		{P: plusPt{1, 1}, Type: plusPathPointTypeStart},
		{P: plusPt{2, 2}, Type: plusPathPointTypeLine | plusPathPointTypeClose},
	}}
	if polys = pathPolys(closingStart); len(polys) != 1 || len(polys[0]) != 2 {
		t.Fatalf("closing start polys %+v", polys)
	}

	// pathSegments: start, line, close, new sub-path line.
	segs := pathSegments(p)
	if len(segs) != 4 {
		t.Fatalf("segments %d %+v", len(segs), segs)
	}
	if segs[0].start.X != 0 || segs[0].end.X != 10 || segs[1].end.Y != 10 || segs[2].end.X != 0 || segs[3].end.X != 30 {
		t.Fatalf("segment values %+v", segs)
	}
	// Segment data from bezier path.
	segs = pathSegments(bez)
	if len(segs) != 1 || !segs[0].isCurve || segs[0].c1.X != 0 || segs[0].end.Y != 10 {
		t.Fatalf("bezier segments %+v", segs)
	}
	// Line with no preceding start is ignored.
	lineOnly := &plusPath{pts: []plusPathPoint{
		{P: plusPt{1, 1}, Type: plusPathPointTypeLine},
	}}
	if segs = pathSegments(lineOnly); len(segs) != 0 {
		t.Fatalf("line-only segments %+v", segs)
	}
	// Close when cursor equals last start adds no extra segment.
	closed := &plusPath{pts: []plusPathPoint{
		{P: plusPt{0, 0}, Type: plusPathPointTypeStart},
		{P: plusPt{5, 0}, Type: plusPathPointTypeLine},
		{P: plusPt{0, 0}, Type: plusPathPointTypeLine},
		{P: plusPt{0, 0}, Type: plusPathPointTypeClose},
	}}
	if segs = pathSegments(closed); len(segs) != 2 {
		t.Fatalf("closed segments %+v", segs)
	}
	// Close when cursor differs from the last start adds a closing segment.
	closing := &plusPath{pts: []plusPathPoint{
		{P: plusPt{0, 0}, Type: plusPathPointTypeStart},
		{P: plusPt{5, 0}, Type: plusPathPointTypeLine},
		{P: plusPt{5, 0}, Type: plusPathPointTypeLine | plusPathPointTypeClose},
	}}
	segs = pathSegments(closing)
	if len(segs) != 3 || segs[2].end.X != 0 || segs[2].start.X != 5 {
		t.Fatalf("closing segments %+v", segs)
	}

	incomplete := &plusPath{pts: []plusPathPoint{
		{P: plusPt{0, 0}, Type: plusPathPointTypeStart},
		{P: plusPt{1, 0}, Type: plusPathPointTypeBezier},
		{Type: plusPathPointTypeClose},
	}}
	if segs = pathSegments(incomplete); len(segs) != 0 {
		t.Fatalf("incomplete bezier segments %+v", segs)
	}
	// Start resets bezier accumulator.
	resetBez := &plusPath{pts: []plusPathPoint{
		{P: plusPt{0, 0}, Type: plusPathPointTypeStart},
		{P: plusPt{1, 0}, Type: plusPathPointTypeBezier},
		{P: plusPt{2, 0}, Type: plusPathPointTypeStart},
		{P: plusPt{3, 0}, Type: plusPathPointTypeBezier},
		{P: plusPt{4, 0}, Type: plusPathPointTypeBezier},
		{P: plusPt{5, 0}, Type: plusPathPointTypeBezier},
	}}
	segs = pathSegments(resetBez)
	if len(segs) != 1 || !segs[0].isCurve || segs[0].start.X != 2 {
		t.Fatalf("reset bezier segments %+v", segs)
	}
	// Start point does not create segments; bezier after line uses current cursor.
	lineBez := &plusPath{pts: []plusPathPoint{
		{P: plusPt{0, 0}, Type: plusPathPointTypeStart},
		{P: plusPt{5, 0}, Type: plusPathPointTypeLine},
		{P: plusPt{5, 0}, Type: plusPathPointTypeBezier},
		{P: plusPt{10, 0}, Type: plusPathPointTypeBezier},
		{P: plusPt{10, 5}, Type: plusPathPointTypeBezier},
	}}
	segs = pathSegments(lineBez)
	if len(segs) != 2 || !segs[1].isCurve || segs[1].start.X != 5 || segs[1].end.Y != 5 {
		t.Fatalf("line+bezier segments %+v", segs)
	}
}

func TestFlattenCubicAndUnitScale(t *testing.T) {
	out := flattenCubicF(plusPt{0, 0}, plusPt{0, 10}, plusPt{10, 10}, plusPt{10, 0})
	if len(out) != 8 {
		t.Fatalf("flatten len=%d", len(out))
	}
	if out[7].X != 10 || out[7].Y != 0 {
		t.Fatalf("flatten end %+v", out[7])
	}
	// Monotonic X for a symmetric curve.
	for i := 1; i < len(out); i++ {
		if out[i].X < out[i-1].X {
			t.Fatalf("non-monotonic x at %d: %+v", i, out)
		}
	}
	// plusUnitScale ignores unit/sy and returns abs(sx).
	if s := plusUnitScale(plusUnitWorld, -2.5, 100); s != 2.5 {
		t.Fatalf("scale=%v", s)
	}
	if s := plusUnitScale(plusUnitInch, 3, -7); s != 3 {
		t.Fatalf("scale=%v", s)
	}
}
