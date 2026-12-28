package emf

import (
	"image"
	"image/color"
	"os"
	"testing"
)

// Package-level sinks keep benchmark results observable to the compiler.
var (
	benchBytes   []byte
	benchErr     error
	benchEMF     *EMF
	benchSummary Summary
	benchInfos   []RecordInfo
	benchImage   image.Image
	benchRect    RectL
	benchFlts    []float64
)

// benchPolygonEMF builds a small EMF drawing a handful of filled polygons.
func benchPolygonEMF(n int) []byte {
	var recs [][]byte
	for i := 0; i < n; i++ {
		x := int32(i % 40)
		y := int32((i * 3) % 40)
		body := bCat(make([]byte, 16), bU32(3),
			ptsL(PointL{x, y}, PointL{x + 60, y + 10}, PointL{x + 10, y + 70}))
		recs = append(recs, emfRec(EMR_POLYGON, body))
	}
	return buildEMF(recs...)
}

func benchTextEMF() []byte {
	text := []byte("Hello benchmark EMF text")
	// EMR_EXTTEXTOUTA: Bounds(16) + iGraphicsMode(4) + exScale(4) + eyScale(4)
	// + EmrText(40) + payload；offString 相对记录起点 = 8+68 = 76。
	body := bCat(make([]byte, 16), bU32(0), bF32(1), bF32(1),
		emrTextBytes(PointL{10, 20}, uint32(len(text)), 76, 0, RectL{}, 0),
		text)
	return buildEMF(emfRec(EMR_EXTTEXTOUTA, body))
}

func benchPlusEMF() []byte {
	// EmfPlusFillRects: brush id + count + 2 rects.
	data := bCat(bU32(0), bU32(2), bF32(0), bF32(0), bF32(50), bF32(50), bF32(10), bF32(10), bF32(20), bF32(20))
	return buildEMFPlus(plusRec(EmfPlusRecordTypeFillRects, 0, data))
}

func benchDIBImage() image.Image {
	rec := dibBitmapRec(96)
	img := DIBImage(rec)
	if img == nil {
		panic("benchDIBImage: DIBImage returned nil")
	}
	return img
}

func BenchmarkIsEMF(b *testing.B) {
	data := benchPolygonEMF(8)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !IsEMF(data) {
			b.Fatal("IsEMF false")
		}
	}
}

func BenchmarkParse(b *testing.B) {
	data := benchPolygonEMF(32)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e, err := Parse(data, nil)
		if err != nil {
			b.Fatal(err)
		}
		benchEMF = e
	}
}

func BenchmarkParseWithOptions(b *testing.B) {
	data := benchPolygonEMF(32)
	opts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e, err := ParseWithOptions(data, nil, opts)
		if err != nil {
			b.Fatal(err)
		}
		benchEMF = e
	}
}

func BenchmarkValidate(b *testing.B) {
	data := benchPolygonEMF(32)
	opts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchErr = Validate(data, opts)
	}
}

func BenchmarkInspect(b *testing.B) {
	data := benchPolygonEMF(32)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, err := Inspect(data)
		if err != nil {
			b.Fatal(err)
		}
		benchSummary = s
	}
}

func BenchmarkRecords(b *testing.B) {
	data := benchPolygonEMF(32)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		infos, err := Records(data)
		if err != nil {
			b.Fatal(err)
		}
		benchInfos = infos
	}
}

func BenchmarkIterate(b *testing.B) {
	data := benchPolygonEMF(32)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchErr = Iterate(data, func(_ RecordInfo, _ []byte) error { return nil })
	}
}

func BenchmarkPlayRecDevice(b *testing.B) {
	data := benchPolygonEMF(32)
	opts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dev := &recDevice{}
		e, err := ParseWithOptions(data, dev, opts)
		if err != nil {
			b.Fatal(err)
		}
		if err := e.Play(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPlayText(b *testing.B) {
	data := benchTextEMF()
	opts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dev := &recDevice{}
		e, err := ParseWithOptions(data, dev, opts)
		if err != nil {
			b.Fatal(err)
		}
		if err := e.Play(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPlayRaster(b *testing.B) {
	data := benchPolygonEMF(32)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dev := NewRasterDevice(256, 256)
		e, err := Parse(data, dev)
		if err != nil {
			b.Fatal(err)
		}
		if err := e.Play(); err != nil {
			b.Fatal(err)
		}
		benchImage = dev.Image()
	}
}

func BenchmarkPlayRasterText(b *testing.B) {
	data := benchTextEMF()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dev := NewRasterDevice(256, 256)
		e, err := Parse(data, dev)
		if err != nil {
			b.Fatal(err)
		}
		if err := e.Play(); err != nil {
			b.Fatal(err)
		}
		benchImage = dev.Image()
	}
}

func BenchmarkPlayEMFPlus(b *testing.B) {
	data := benchPlusEMF()
	opts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dev := &recDevice{}
		e, err := ParseWithOptions(data, dev, opts)
		if err != nil {
			b.Fatal(err)
		}
		if err := e.Play(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPlayEMFPlusRaster(b *testing.B) {
	data := benchPlusEMF()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dev := NewRasterDevice(256, 256)
		e, err := Parse(data, dev)
		if err != nil {
			b.Fatal(err)
		}
		if err := e.Play(); err != nil {
			b.Fatal(err)
		}
		benchImage = dev.Image()
	}
}

func BenchmarkRenderToImage(b *testing.B) {
	data := benchPolygonEMF(16)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		img, err := RenderToImage(data, 256, 256)
		if err != nil {
			b.Fatal(err)
		}
		benchImage = img
	}
}

func BenchmarkRenderToSVG(b *testing.B) {
	data := benchPolygonEMF(16)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := RenderToSVG(data, 256, 256)
		if err != nil {
			b.Fatal(err)
		}
		benchBytes = out
	}
}

func BenchmarkPlayOnDevice(b *testing.B) {
	data := benchPolygonEMF(16)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dev := NewSVGDevice()
		benchErr = PlayOnDevice(data, dev, 256, 256)
	}
}

func BenchmarkDecode(b *testing.B) {
	data := benchPolygonEMF(16)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchImage = Decode(data, 256, 256)
	}
}

func BenchmarkExtractLargestBitmap(b *testing.B) {
	data := buildEMF(dibBitmapRec(96))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchImage = ExtractLargestBitmap(data)
	}
}

func BenchmarkDIBImage(b *testing.B) {
	rec := dibBitmapRec(96)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchImage = DIBImage(rec)
	}
}

func BenchmarkDecodeBMP(b *testing.B) {
	bmp := makeBMP(bih(32, 32, 24, biRGB, 0), make([]byte, 32*32*3))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		img, err := decodeBMP(bmp)
		if err != nil {
			b.Fatal(err)
		}
		benchImage = img
	}
}

func BenchmarkPathPolys(b *testing.B) {
	p := &plusPath{pts: []plusPathPoint{
		{P: plusPt{0, 0}, Type: 0},
		{P: plusPt{10, 0}, Type: 1},
		{P: plusPt{10, 10}, Type: 1},
		{P: plusPt{0, 10}, Type: 1},
		{P: plusPt{0, 0}, Type: 0x80 | 1},
		{P: plusPt{2, 2}, Type: 0},
		{P: plusPt{4, 2}, Type: 1},
		{P: plusPt{4, 4}, Type: 1},
	}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		polys := pathPolys(p)
		if len(polys) != 2 {
			b.Fatalf("polys = %d", len(polys))
		}
	}
}

func BenchmarkFlattenCubicF(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pts := flattenCubicF(plusPt{0, 0}, plusPt{10, 40}, plusPt{40, 40}, plusPt{50, 0})
		if len(pts) < 2 {
			b.Fatal("flatten returned too few points")
		}
	}
}

func BenchmarkBlendOver(b *testing.B) {
	src := color.RGBA{R: 200, G: 100, B: 50, A: 128}
	dst := color.RGBA{R: 10, G: 20, B: 30, A: 255}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r, g, bl, a := blendOver(src, dst)
		benchRect = RectL{int32(r), int32(g), int32(bl), int32(a)}
	}
}

func BenchmarkApplyROP2(b *testing.B) {
	brush := color.RGBA{R: 30, G: 60, B: 90, A: 255}
	dest := color.RGBA{R: 120, G: 130, B: 140, A: 255}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := applyROP2(R2_XORPEN, brush, dest)
		benchRect = RectL{int32(c.R), int32(c.G), int32(c.B), int32(c.A)}
	}
}

func BenchmarkToDevicePoint(b *testing.B) {
	dc := newDeviceContext()
	dc.mapMode = MM_ANISOTROPIC
	dc.windowExt = SizeL{CX: 1000, CY: 1000}
	dc.viewExt = SizeL{CX: 500, CY: 500}
	dc.windowOrg = PointL{X: 10, Y: 10}
	dc.viewOrg = PointL{X: 5, Y: 5}
	p := PointL{X: 123, Y: 456}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x, y := dc.toDevicePoint(p)
		benchRect = RectL{int32(x), int32(y), 0, 0}
	}
}

func BenchmarkTextWidth(b *testing.B) {
	const s = "The quick brown fox jumps over the lazy dog"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchRect = RectL{int32(textWidth(s, 16)), 0, 0, 0}
	}
}

func BenchmarkDrawStringRGBA(b *testing.B) {
	dev := NewRasterDevice(256, 64)
	dev.beginPlayback(&EMF{header: EmrHeader{Bounds: RectL{Right: 256, Bottom: 64}}})
	c := color.RGBA{R: 10, G: 20, B: 30, A: 255}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		drawStringRGBA(dev, 4, 30, "Hello EMF", 16, c)
	}
}

func BenchmarkUsageAllocation(b *testing.B) {
	// Reports the total heap allocated per decode of a mid-sized document.
	data := benchPolygonEMF(64)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		img, err := RenderToImage(data, 512, 512)
		if err != nil {
			b.Fatal(err)
		}
		benchImage = img
	}
}

// BenchmarkRealFiles runs the render benchmarks over any EMF fixtures found
// next to the repository; it skips silently when none are present.
func BenchmarkRealFiles(b *testing.B) {
	var files [][]byte
	for _, p := range []string{"../.cache/image2.emf", "../plugins/1.docx"} {
		data, err := os.ReadFile(p)
		if err != nil || !IsEMF(data) {
			continue
		}
		files = append(files, data)
	}
	if len(files) == 0 {
		b.Skip("no EMF fixtures available")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, data := range files {
			img, err := RenderToImage(data, 512, 512)
			if err != nil {
				b.Fatal(err)
			}
			benchImage = img
		}
	}
}
