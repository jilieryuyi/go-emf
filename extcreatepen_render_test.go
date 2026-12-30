package emf

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func extRenderBounds(data []byte, l, top, r, b int32) []byte {
	out := append([]byte(nil), data...)
	for i, v := range []int32{l, top, r, b} {
		binary.LittleEndian.PutUint32(out[8+i*4:], uint32(v))
	}
	return out
}

func extRenderProbe(t *testing.T, data []byte, maxW, maxH float64) *renderProbe {
	t.Helper()
	p := &renderProbe{}
	if err := PlayOnDevice(data, p, maxW, maxH); err != nil {
		t.Fatalf("PlayOnDevice: %v", err)
	}
	return p
}

func extRenderRasterRaw(t *testing.T, data []byte, ss float64) *image.RGBA {
	t.Helper()
	dev := NewRasterDevice(2048, 2048)
	dev.ssScale = ss
	e, err := Parse(data, dev)
	if err != nil {
		t.Fatalf("Parse raster: %v", err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("Play raster: %v", err)
	}
	img, ok := dev.Image().(*image.RGBA)
	if !ok || img == nil {
		t.Fatalf("RasterDevice image=%T", dev.Image())
	}
	return img
}

func extRenderInkCount(img image.Image) int {
	b := img.Bounds()
	n := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			if c.R != 255 || c.G != 255 || c.B != 255 {
				n++
			}
		}
	}
	return n
}

func extRenderHasDarkPixel(img image.Image) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			if c.R < 80 && c.G < 80 && c.B < 80 {
				return true
			}
		}
	}
	return false
}

func extRenderRect(l, top, r, b int32) []byte {
	return rawRec(EMR_RECTANGLE, bCat(bI32(l), bI32(top), bI32(r), bI32(b)))
}

func extRenderWorld(m11, m12, m21, m22, dx, dy float32) []byte {
	return rawRec(EMR_SETWORLDTRANSFORM, bCat(
		bF32(m11), bF32(m12), bF32(m21), bF32(m22), bF32(dx), bF32(dy),
	))
}

func TestExtCreatePenRenderSVGUserStyleDPI(t *testing.T) {
	line := []PointL{{20, 40}, {100, 40}, {100, 120}}
	data := extRenderBounds(buildEMF(
		extPenFields{
			ih: 1, style: PS_USERSTYLE | PS_GEOMETRIC | PS_ENDCAP_SQUARE | PS_JOIN_BEVEL,
			width: 4, brushStyle: BS_SOLID, colorR: 255, colorG: 0, colorB: 128,
			styleEntries: []uint32{6, 2, 3},
		}.bytes(),
		polyTSelect(1),
		polyRec(EMR_POLYLINE, line...),
	), 0, 0, 400, 400)

	// maxW 只限制输出尺寸；这里把 400 设备单位映射到 200 输出像素，DPI 缩放为 0.5。
	svg, err := RenderToSVG(data, 200, 200)
	if err != nil {
		t.Fatalf("RenderToSVG: %v", err)
	}
	doc := polyTDecodeSVG(t, svg)
	if doc.root["width"] != "200" || doc.root["height"] != "200" || doc.root["viewBox"] != "0 0 200 200" {
		t.Fatalf("root=%v", doc.root)
	}
	if len(doc.paths) != 1 {
		t.Fatalf("paths=%d want 1: %s", len(doc.paths), svg)
	}
	attrs := doc.paths[0]
	for key, want := range map[string]string{
		"stroke": "rgb(255,0,128)", "stroke-width": "2",
		"stroke-linecap": "square", "stroke-linejoin": "bevel",
		"stroke-dasharray": "3 1 1.5", "stroke-dashoffset": "0",
	} {
		if attrs[key] != want {
			t.Fatalf("RenderToSVG attr %s=%q want %q: %s", key, attrs[key], want, svg)
		}
	}
	if _, exists := attrs["stroke-miterlimit"]; exists {
		t.Fatalf("default miter limit should be omitted: %v", attrs)
	}

	// 后端向设备发送设备单位；SVGDevice 的 DPI scale 只应用一次。
	p := extRenderProbe(t, data, 400, 400)
	if !reflect.DeepEqual(p.lineWidths, []float64{4}) || len(p.dashes) != 1 ||
		!reflect.DeepEqual(p.dashes[0], []float64{6, 2, 3}) || !reflect.DeepEqual(p.dashPhases, []float64{0}) {
		t.Fatalf("probe widths=%v dashes=%v phases=%v", p.lineWidths, p.dashes, p.dashPhases)
	}
	if !reflect.DeepEqual(p.lineCaps, []int{2}) || !reflect.DeepEqual(p.lineJoins, []int{2}) ||
		!reflect.DeepEqual(p.miterLimits, []float64{10}) || p.strokes != 1 || len(p.fills) != 0 {
		t.Fatalf("probe caps=%v joins=%v miter=%v strokes=%d fills=%v", p.lineCaps, p.lineJoins, p.miterLimits, p.strokes, p.fills)
	}
	if len(p.strokeRGBs) != 1 || p.strokeRGBs[0] != [3]float64{1, 0, 128.0 / 255.0} {
		t.Fatalf("probe stroke rgb=%v", p.strokeRGBs)
	}

	// 调用方已打开的 144-DPI 页面得到 2x scale；输出属性随之翻倍而非重复叠加 DC 变换。
	dev := NewSVGDevice()
	dev.BeginPage(400, 400, 144)
	if err := PlayOnDevice(data, dev, 400, 400); err != nil {
		t.Fatalf("PlayOnDevice SVG: %v", err)
	}
	dev.EndPage()
	doc = polyTDecodeSVG(t, dev.Bytes())
	if len(doc.paths) != 1 {
		t.Fatalf("144dpi paths=%d want 1: %s", len(doc.paths), dev.Bytes())
	}
	attrs = doc.paths[0]
	if attrs["stroke-width"] != "8" || attrs["stroke-dasharray"] != "12 4 6" || attrs["stroke-dashoffset"] != "0" {
		t.Fatalf("144dpi path attrs=%v", attrs)
	}
}

func TestExtCreatePenRenderSVGLineStylesCapsJoins(t *testing.T) {
	for _, tc := range []struct {
		name      string
		entries   []uint32
		cap       uint32
		join      uint32
		miter     string
		wantCap   string
		wantJoin  string
		wantLimit string
	}{
		{"round round", []uint32{4, 2}, PS_ENDCAP_ROUND, PS_JOIN_ROUND, "", "round", "round", ""},
		{"flat miter custom limit", nil, PS_ENDCAP_FLAT, PS_JOIN_MITER, "3.5", "butt", "miter", "3.5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			style := uint32(PS_SOLID|PS_GEOMETRIC) | tc.cap | tc.join
			if tc.entries != nil {
				style = (style &^ PS_STYLE_MASK) | PS_USERSTYLE
			}
			recs := [][]byte{extPenFields{
				ih: 1, style: style, width: 3, brushStyle: BS_SOLID, colorB: 200, styleEntries: tc.entries,
			}.bytes()}
			if tc.miter != "" {
				recs = append(recs, rawRec(EMR_SETMITERLIMIT, bF32(3.5)))
			}
			recs = append(recs, polyTSelect(1), polyRec(EMR_POLYLINE, PointL{10, 20}, PointL{80, 20}, PointL{80, 90}))
			svg, err := RenderToSVG(buildEMF(recs...), 200, 200)
			if err != nil {
				t.Fatalf("RenderToSVG: %v", err)
			}
			doc := polyTDecodeSVG(t, svg)
			if len(doc.paths) != 1 {
				t.Fatalf("paths=%d: %s", len(doc.paths), svg)
			}
			attrs := doc.paths[0]
			if attrs["stroke-width"] != "3" || attrs["stroke-linecap"] != tc.wantCap || attrs["stroke-linejoin"] != tc.wantJoin {
				t.Fatalf("path attrs=%v", attrs)
			}
			if attrs["stroke-miterlimit"] != tc.wantLimit {
				t.Fatalf("miterlimit attr=%q want %q: %v", attrs["stroke-miterlimit"], tc.wantLimit, attrs)
			}
			if tc.entries == nil {
				if _, exists := attrs["stroke-dasharray"]; exists {
					t.Fatalf("solid pen unexpectedly dashed: %v", attrs)
				}
			}
		})
	}

	for _, entries := range [][]uint32{nil, {0}, {0, 0, 0}} {
		data := buildEMF(
			extPenFields{
				ih: 1, style: PS_USERSTYLE | PS_GEOMETRIC | PS_ENDCAP_ROUND | PS_JOIN_ROUND,
				width: 3, brushStyle: BS_SOLID, styleEntries: entries,
			}.bytes(),
			polyTSelect(1),
			polyRec(EMR_POLYLINE, PointL{10, 20}, PointL{120, 20}),
		)
		svg, err := RenderToSVG(data, 200, 200)
		if err != nil {
			t.Fatalf("entries=%v RenderToSVG: %v", entries, err)
		}
		doc := polyTDecodeSVG(t, svg)
		if len(doc.paths) != 1 {
			t.Fatalf("entries=%v paths=%d", entries, len(doc.paths))
		}
		attrs := doc.paths[0]
		if attrs["stroke-width"] != "3" || attrs["stroke-linecap"] != "round" || attrs["stroke-linejoin"] != "round" {
			t.Fatalf("entries=%v attrs=%v", entries, attrs)
		}
		if attrs["stroke-dasharray"] != "" || attrs["stroke-dashoffset"] != "" {
			t.Fatalf("entries=%v zero USERSTYLE must be solid, attrs=%v", entries, attrs)
		}
		p := extRenderProbe(t, data, 200, 200)
		if len(p.dashes) != 1 || len(p.dashes[0]) != 0 || p.dashPhases[0] != 0 {
			t.Fatalf("entries=%v probe dashes=%v phases=%v", entries, p.dashes, p.dashPhases)
		}
	}
}

func TestExtCreatePenRenderExtremeWidthsStayFinite(t *testing.T) {
	line := polyRec(EMR_POLYLINE, PointL{10, 20}, PointL{80, 70})
	for _, tc := range []struct {
		name       string
		width      uint32
		world      []byte
		wantDevice float64
	}{
		{"uint32 max", 0xFFFFFFFF, nil, float64(0xFFFFFFFF)},
		{"world scale overflow saturates", 5, extRenderWorld(math.MaxFloat32, 0, 0, math.MaxFloat32, 0, 0), float64(math.MaxFloat32)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recs := [][]byte{}
			if tc.world != nil {
				recs = append(recs, tc.world)
			}
			recs = append(recs,
				extPenFields{ih: 1, style: PS_SOLID | PS_GEOMETRIC, width: tc.width, brushStyle: BS_SOLID}.bytes(),
				polyTSelect(1), line,
			)
			data := buildEMF(recs...)
			svg, err := RenderToSVG(data, 200, 200)
			if err != nil {
				t.Fatalf("RenderToSVG: %v", err)
			}
			doc := polyTDecodeSVG(t, svg)
			if len(doc.paths) != 1 {
				t.Fatalf("paths=%d: %s", len(doc.paths), svg)
			}
			raw := doc.paths[0]["stroke-width"]
			w, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
				t.Fatalf("stroke-width=%q err=%v", raw, err)
			}
			if strings.ContainsAny(doc.paths[0]["d"], "NnI") {
				t.Fatalf("non-finite path data: %q", doc.paths[0]["d"])
			}
			p := extRenderProbe(t, data, 200, 200)
			if len(p.lineWidths) != 1 || p.lineWidths[0] != tc.wantDevice {
				t.Fatalf("probe lineWidths=%v want %v", p.lineWidths, tc.wantDevice)
			}
		})
	}
}

func TestExtCreatePenRenderNullSupplementSVGAndRaster(t *testing.T) {
	ink := func(style, brush uint32) []byte {
		return buildEMF(
			polyTRedBrush(1), polyTSelect(1),
			extPenFields{
				ih: 2, style: style, width: 4, brushStyle: brush,
				colorR: 0, colorG: 0, colorB: 0, hatch: HS_SOLIDCLR,
			}.bytes(),
			polyTSelect(2),
			extRenderRect(8, 8, 56, 56),
		)
	}
	nullData := ink(PS_NULL|PS_GEOMETRIC, BS_NULL)
	svg, err := RenderToSVG(nullData, 200, 200)
	if err != nil {
		t.Fatalf("RenderToSVG: %v", err)
	}
	doc := polyTDecodeSVG(t, svg)
	if len(doc.paths) != 1 {
		t.Fatalf("null pen paths=%d want fill only: %s", len(doc.paths), svg)
	}
	attrs := doc.paths[0]
	if attrs["fill"] != "rgb(255,0,0)" || attrs["stroke"] != "none" {
		t.Fatalf("null pen fill/stroke attrs=%v", attrs)
	}
	for _, key := range []string{"stroke-width", "stroke-linecap", "stroke-linejoin", "stroke-dasharray"} {
		if _, exists := attrs[key]; exists {
			t.Fatalf("null pen emitted %s: %v", key, attrs)
		}
	}
	p := extRenderProbe(t, nullData, 200, 200)
	if p.strokes != 0 || len(p.strokeRGBs) != 0 || len(p.lineWidths) != 0 || !reflect.DeepEqual(p.fills, []bool{false}) {
		t.Fatalf("null pen probe strokes=%d rgb=%v widths=%v fills=%v", p.strokes, p.strokeRGBs, p.lineWidths, p.fills)
	}

	// 同一红色填充改用有效扩展笔时会产生黑色描边；空笔不得污染后续填充或留下暗边。
	filled, err := RenderToImage(nullData, 64, 64)
	if err != nil {
		t.Fatalf("RenderToImage null: %v", err)
	}
	if b := filled.Bounds(); b.Dx() != 64 || b.Dy() != 64 || !rasterHasNonWhite(toRGBA(filled), b) {
		t.Fatalf("red fill missing: bounds=%v", b)
	}
	if extRenderHasDarkPixel(filled) {
		t.Fatal("null pen left dark outline pixels")
	}
	visible := ink(PS_SOLID|PS_GEOMETRIC, BS_SOLID)
	solidImg, err := RenderToImage(visible, 64, 64)
	if err != nil {
		t.Fatalf("RenderToImage solid: %v", err)
	}
	if !extRenderHasDarkPixel(solidImg) {
		t.Fatal("control solid pen did not draw an outline")
	}
}

func TestExtCreatePenRenderPatternAndHatchStaySolid(t *testing.T) {
	bmi := bCat(bih(2, 2, 32, biBitfields, 0), bU32(0xFF0000), bU32(0xFF00), bU32(0xFF))
	bits := bCat(bU32(0x00112233), bU32(0x00445566), bU32(0x00778899), bU32(0x00AABBCC))
	line := polyRec(EMR_POLYLINE, PointL{12, 32}, PointL{52, 32})
	for _, tc := range []struct {
		name    string
		penRec  []byte
		compare []byte
	}{
		{
			name:    "DIB pattern retained but painted solid",
			penRec:  extPenDIBRecord(PS_SOLID|PS_COSMETIC, BS_DIBPATTERN, uint32(DibRGBColors), bmi, bits),
			compare: extPenFields{ih: 1, style: PS_SOLID | PS_COSMETIC, width: 1, brushStyle: BS_SOLID, hatch: HS_SOLIDCLR}.bytes(),
		},
		{
			name: "hatched geometric painted solid",
			penRec: extPenFields{
				ih: 1, style: PS_SOLID | PS_GEOMETRIC, width: 6, brushStyle: BS_HATCHED,
				colorG: 40, colorB: 200, hatch: HS_DITHEREDBKCLR,
			}.bytes(),
			compare: extPenFields{
				ih: 1, style: PS_SOLID | PS_GEOMETRIC, width: 6, brushStyle: BS_SOLID,
				colorG: 40, colorB: 200,
			}.bytes(),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patternData := extRenderBounds(buildEMF(tc.penRec, polyTSelect(1), line), 0, 0, 64, 64)
			solidData := extRenderBounds(buildEMF(tc.compare, polyTSelect(1), line), 0, 0, 64, 64)

			patSVG, err := RenderToSVG(patternData, 64, 64)
			if err != nil {
				t.Fatalf("pattern RenderToSVG: %v", err)
			}
			solSVG, err := RenderToSVG(solidData, 64, 64)
			if err != nil {
				t.Fatalf("solid RenderToSVG: %v", err)
			}
			if string(patSVG) != string(solSVG) {
				t.Fatalf("pattern/hatch output differs from solid stroke:\npattern=%s\nsolid=%s", patSVG, solSVG)
			}
			if strings.Contains(string(patSVG), "<image") {
				t.Fatalf("extended pen pattern must not emit an image: %s", patSVG)
			}
			p := extRenderProbe(t, patternData, 64, 64)
			if p.strokes != 1 || len(p.images) != 0 || len(p.fills) != 0 {
				t.Fatalf("pattern probe strokes=%d images=%d fills=%v", p.strokes, len(p.images), p.fills)
			}

			patImg, err := RenderToImage(patternData, 64, 64)
			if err != nil {
				t.Fatalf("pattern RenderToImage: %v", err)
			}
			solImg, err := RenderToImage(solidData, 64, 64)
			if err != nil {
				t.Fatalf("solid RenderToImage: %v", err)
			}
			patRGBA, ok := patImg.(*image.RGBA)
			if !ok {
				t.Fatalf("pattern image=%T", patImg)
			}
			solRGBA, ok := solImg.(*image.RGBA)
			if !ok {
				t.Fatalf("solid image=%T", solImg)
			}
			if !bytes.Equal(patRGBA.Pix, solRGBA.Pix) {
				t.Fatal("pattern/hatch raster differs from solid pen color approximation")
			}
			if !rasterHasNonWhite(patRGBA, patRGBA.Bounds()) {
				t.Fatal("pattern/hatch pen drew no ink")
			}
		})
	}
}

func TestExtCreatePenRenderTransformUnitsAndRestore(t *testing.T) {
	line := polyRec(EMR_POLYLINE, PointL{10, 20}, PointL{30, 20})
	transform := [][]byte{
		extRenderWorld(4, 0, 0, 6, 100, -50),
		rawRec(EMR_SETWINDOWEXTEX, bCat(bI32(10), bI32(10))),
		rawRec(EMR_SETVIEWPORTEXTEX, bCat(bI32(30), bI32(30))),
	}
	t.Run("cosmetic ignores world/window/viewport", func(t *testing.T) {
		recs := append(append([][]byte(nil), transform...),
			extPenFields{ih: 1, style: PS_SOLID | PS_COSMETIC, width: 1, brushStyle: BS_SOLID}.bytes(),
			polyTSelect(1), line,
		)
		p := extRenderProbe(t, buildEMF(recs...), 200, 200)
		if !reflect.DeepEqual(p.lineWidths, []float64{1}) || p.strokes != 1 {
			t.Fatalf("cosmetic probe widths=%v strokes=%d", p.lineWidths, p.strokes)
		}
		if len(p.pathOps) != 2 || !reflect.DeepEqual(p.pathOps, []string{"M 420,210", "L 660,210"}) {
			t.Fatalf("cosmetic geometry should follow the DC transform: ops=%v", p.pathOps)
		}
	})
	t.Run("geometric follows composed transform", func(t *testing.T) {
		recs := append(append([][]byte(nil), transform...),
			extPenFields{ih: 1, style: PS_SOLID | PS_GEOMETRIC, width: 10, brushStyle: BS_SOLID}.bytes(),
			polyTSelect(1), line,
		)
		p := extRenderProbe(t, buildEMF(recs...), 200, 200)
		// window 10 → viewport 30（3x），world M11=4（4x），逻辑宽 10 → 设备宽 120。
		if !reflect.DeepEqual(p.lineWidths, []float64{120}) || p.strokes != 1 {
			t.Fatalf("geometric probe widths=%v strokes=%d", p.lineWidths, p.strokes)
		}
	})

	t.Run("raster supersampling scales cosmetic width and coordinates once", func(t *testing.T) {
		data := extRenderBounds(buildEMF(
			extPenFields{ih: 1, style: PS_SOLID | PS_COSMETIC, width: 1, brushStyle: BS_SOLID}.bytes(),
			polyTSelect(1), polyRec(EMR_POLYLINE, PointL{8, 32}, PointL{56, 32}),
		), 0, 0, 64, 64)
		img1 := extRenderRasterRaw(t, data, 1)
		img2 := extRenderRasterRaw(t, data, 2)
		if img1.Bounds().Dx() != 64 || img2.Bounds().Dx() != 128 || img2.Bounds().Dy() != 128 {
			t.Fatalf("raster bounds ss1=%v ss2=%v", img1.Bounds(), img2.Bounds())
		}
		ink1, ink2 := extRenderInkCount(img1), extRenderInkCount(img2)
		if ink1 == 0 || ink2 <= ink1*3/2 {
			t.Fatalf("cosmetic ink ss1=%d ss2=%d did not follow supersampling", ink1, ink2)
		}
		if img1.RGBAAt(32, 32).A != 255 || img2.RGBAAt(64, 64).A != 255 {
			t.Fatal("stroke pixels must be opaque")
		}

		out, err := RenderToImage(data, 64, 64)
		if err != nil {
			t.Fatalf("RenderToImage: %v", err)
		}
		if b := out.Bounds(); b.Dx() != 64 || b.Dy() != 64 || extRenderInkCount(out) == 0 {
			t.Fatalf("public raster output bounds=%v ink missing", b)
		}
	})

	t.Run("save/restore reselects original extended pen", func(t *testing.T) {
		data := buildEMF(
			extPenFields{ih: 1, style: PS_SOLID | PS_GEOMETRIC, width: 3, brushStyle: BS_SOLID, colorR: 255}.bytes(),
			polyTSelect(1), rawRec(EMR_SAVEDC, nil),
			extPenFields{ih: 2, style: PS_SOLID | PS_GEOMETRIC, width: 9, brushStyle: BS_SOLID, colorB: 255}.bytes(),
			polyTSelect(2), rawRec(EMR_RESTOREDC, bI32(-1)), line,
		)
		p := extRenderProbe(t, data, 200, 200)
		if !reflect.DeepEqual(p.lineWidths, []float64{3}) || p.strokes != 1 || len(p.strokeRGBs) != 1 || p.strokeRGBs[0] != [3]float64{1, 0, 0} {
			t.Fatalf("restored probe widths=%v rgb=%v strokes=%d", p.lineWidths, p.strokeRGBs, p.strokes)
		}
		svg, err := RenderToSVG(data, 200, 200)
		if err != nil {
			t.Fatalf("RenderToSVG: %v", err)
		}
		doc := polyTDecodeSVG(t, svg)
		if len(doc.paths) != 1 || doc.paths[0]["stroke"] != "rgb(255,0,0)" || doc.paths[0]["stroke-width"] != "3" {
			t.Fatalf("restored SVG path=%v", doc.paths)
		}
	})

	t.Run("legacy dash formula remains for CREATEPEN", func(t *testing.T) {
		data := buildEMF(
			rawRec(EMR_CREATEPEN, bCat(bU32(1), bU32(PS_DASH|PS_GEOMETRIC), bI32(2), bI32(0), []byte{0, 180, 0, 0})),
			polyTSelect(1), polyRec(EMR_POLYLINE, PointL{10, 20}, PointL{150, 20}),
		)
		p := extRenderProbe(t, data, 200, 200)
		if !reflect.DeepEqual(p.lineWidths, []float64{2}) || len(p.dashes) != 1 || !reflect.DeepEqual(p.dashes[0], []float64{20, 20}) {
			t.Fatalf("legacy dash widths=%v dashes=%v", p.lineWidths, p.dashes)
		}
		svg, err := RenderToSVG(data, 200, 200)
		if err != nil {
			t.Fatalf("RenderToSVG: %v", err)
		}
		doc := polyTDecodeSVG(t, svg)
		if len(doc.paths) != 1 || doc.paths[0]["stroke-dasharray"] != "20 20" {
			t.Fatalf("legacy SVG path=%v", doc.paths)
		}
	})
}

func TestExtCreatePenRenderRasterThicknessAndExtremes(t *testing.T) {
	line := polyRec(EMR_POLYLINE, PointL{8, 32}, PointL{56, 32})
	ink := func(width uint32) image.Image {
		data := extRenderBounds(buildEMF(
			extPenFields{
				ih: 1, style: PS_SOLID | PS_GEOMETRIC, width: width, brushStyle: BS_SOLID,
				colorR: 0, colorG: 0, colorB: 0,
			}.bytes(),
			polyTSelect(1), line,
		), 0, 0, 64, 64)
		img, err := RenderToImage(data, 64, 64)
		if err != nil {
			t.Fatalf("RenderToImage width=%d: %v", width, err)
		}
		return img
	}
	thin := ink(2)
	thick := ink(12)
	if b := thin.Bounds(); b.Dx() != 64 || b.Dy() != 64 {
		t.Fatalf("thin bounds=%v", b)
	}
	thinInk, thickInk := extRenderInkCount(thin), extRenderInkCount(thick)
	if thinInk == 0 || thickInk <= thinInk*3 {
		t.Fatalf("raster ink thin=%d thick=%d, thick geometric stroke not wider", thinInk, thickInk)
	}
	if core := toRGBA(thick).RGBAAt(32, 32); core != (color.RGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("thick opaque black core=%v", core)
	}

	huge := ink(0xFFFFFFFF)
	if b := huge.Bounds(); b.Dx() != 64 || b.Dy() != 64 {
		t.Fatalf("huge bounds=%v", b)
	}
	if got, total := extRenderInkCount(huge), 64*64; got <= total/2 {
		t.Fatalf("huge saturated width should still cover canvas, ink=%d/%d", got, total)
	}

	dev, _ := newRasterHarness(16, 16)
	black := color.RGBA{A: 255}
	for _, coords := range [][4]float64{
		{math.NaN(), 0, 10, 10}, {0, math.NaN(), 10, 10},
		{0, 0, math.Inf(1), 10}, {0, 0, 10, math.Inf(-1)},
		{0, 0, math.Inf(1), math.Inf(1)},
	} {
		dev.fillRectF(coords[0], coords[1], coords[2], coords[3], black)
		if rasterHasNonWhite(dev.img, dev.img.Bounds()) {
			t.Fatalf("non-finite fillRectF %v painted pixels", coords)
		}
	}
	for _, coords := range [][4]float64{
		{math.MaxFloat64, math.MaxFloat64, math.MaxFloat64, math.MaxFloat64},
		{-math.MaxFloat64, -math.MaxFloat64, -math.MaxFloat64, -math.MaxFloat64},
	} {
		dev.fillRectF(coords[0], coords[1], coords[2], coords[3], black)
		if rasterHasNonWhite(dev.img, dev.img.Bounds()) {
			t.Fatalf("off-canvas extreme fillRectF %v painted pixels", coords)
		}
	}
	dev.fillRectF(-math.MaxFloat64, -math.MaxFloat64, math.MaxFloat64, math.MaxFloat64, black)
	if got := extRenderInkCount(dev.img); got != 16*16 {
		t.Fatalf("extreme on-canvas fillRectF ink=%d want %d", got, 16*16)
	}
}
