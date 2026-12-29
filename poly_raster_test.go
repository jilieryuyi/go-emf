package emf

import (
	"image"
	"testing"
)

func polyTRaster(t *testing.T, recs ...[]byte) *RasterDevice {
	t.Helper()
	dev := NewRasterDevice(200, 200)
	data := buildEMF(recs...)
	e, err := Parse(data, dev)
	if err != nil {
		t.Fatalf("strict Parse: %v", err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("Play: %v", err)
	}
	if dev.img == nil || dev.img.Bounds() != image.Rect(0, 0, 200, 200) {
		t.Fatalf("raster image bounds=%v, want 200x200", dev.img.Bounds())
	}
	return dev
}

func polyTIsGreen(c ColorRef) bool { return c.Green > 100 && c.Red < 80 && c.Blue < 80 }

func polyTWantRGB(t *testing.T, img image.Image, x, y int, want ColorRef) {
	t.Helper()
	if got := rasterColorAt(img, x, y); got != want {
		t.Fatalf("pixel (%d,%d)=%v, want %v", x, y, got, want)
	}
}

func TestPolyRasterPolygonFillAndOutline(t *testing.T) {
	red := ColorRef{Red: 255}
	white := ColorRef{Red: 255, Green: 255, Blue: 255}
	green := ColorRef{Green: 255}
	square := []PointL{{20, 20}, {180, 20}, {180, 180}, {20, 180}}
	paint := [][]byte{polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2)}

	t.Run("solid fill followed by closed outline", func(t *testing.T) {
		dev := polyTRaster(t, append(append([][]byte(nil), paint...), polyRec(EMR_POLYGON, square...))...)
		polyTWantRGB(t, dev.img, 100, 100, red)
		polyTWantRGB(t, dev.img, 30, 170, red)
		polyTWantRGB(t, dev.img, 5, 5, white)
		polyTWantRGB(t, dev.img, 100, 20, green)
		polyTWantRGB(t, dev.img, 180, 100, green)
	})

	t.Run("null pen only fills", func(t *testing.T) {
		recs := append(append([][]byte(nil), paint...), polyTSelect(8|stockObjectFlag), polyRec(EMR_POLYGON, square...))
		dev := polyTRaster(t, recs...)
		polyTWantRGB(t, dev.img, 100, 100, red)
		polyTWantRGB(t, dev.img, 100, 20, red)
		polyTWantRGB(t, dev.img, 5, 5, white)
		if rasterScan(dev.img, image.Rect(15, 15, 185, 185), polyTIsGreen) {
			t.Fatal("null pen produced green outline pixels")
		}
	})

	t.Run("null brush only strokes", func(t *testing.T) {
		recs := append(append([][]byte(nil), paint...), polyTSelect(5|stockObjectFlag), polyRec(EMR_POLYGON, square...))
		dev := polyTRaster(t, recs...)
		polyTWantRGB(t, dev.img, 100, 100, white)
		polyTWantRGB(t, dev.img, 100, 20, green)
		polyTWantRGB(t, dev.img, 20, 100, green)
		if rasterScan(dev.img, image.Rect(0, 0, 200, 200), isRasterRed) {
			t.Fatal("null brush produced red fill pixels")
		}
	})

	t.Run("both stock objects null", func(t *testing.T) {
		recs := append(append([][]byte(nil), paint...), polyTSelect(5|stockObjectFlag), polyTSelect(8|stockObjectFlag), polyRec(EMR_POLYGON, square...))
		dev := polyTRaster(t, recs...)
		if rasterHasNonWhite(dev.img, image.Rect(0, 0, 200, 200)) {
			t.Fatal("null brush and pen changed the canvas")
		}
	})
}

func TestPolyRasterPolylineAndBezier(t *testing.T) {
	white := ColorRef{Red: 255, Green: 255, Blue: 255}
	green := ColorRef{Green: 255}
	pen := [][]byte{polyTGreenPen(2, 4), polyTSelect(2)}
	horizontal := []PointL{{20, 100}, {65, 100}, {120, 100}, {180, 100}}
	checkCurve := func(t *testing.T, dev *RasterDevice) {
		t.Helper()
		polyTWantRGB(t, dev.img, 100, 100, green)
		polyTWantRGB(t, dev.img, 100, 80, white)
		polyTWantRGB(t, dev.img, 100, 120, white)
		polyTWantRGB(t, dev.img, 5, 100, white)
	}

	t.Run("polyline32 is an open green stroke", func(t *testing.T) {
		dev := polyTRaster(t, append(append([][]byte(nil), pen...), polyRec(EMR_POLYLINE, horizontal...))...)
		for _, x := range []int{30, 100, 170} {
			polyTWantRGB(t, dev.img, x, 100, green)
		}
		polyTWantRGB(t, dev.img, 100, 120, white)
	})

	t.Run("polyline16 is an open green stroke", func(t *testing.T) {
		pts16 := []PointL{{20, 100}, {180, 100}}
		dev := polyTRaster(t, append(append([][]byte(nil), pen...), polyRec16(EMR_POLYLINE16, pts16...))...)
		polyTWantRGB(t, dev.img, 100, 100, green)
		polyTWantRGB(t, dev.img, 100, 120, white)
	})

	t.Run("polypolyline32 keeps groups separate", func(t *testing.T) {
		first := []PointL{{20, 70}, {80, 70}}
		second := []PointL{{120, 130}, {180, 130}}
		all := append(append([]PointL(nil), first...), second...)
		dev := polyTRaster(t, append(append([][]byte(nil), pen...), polyPolyRec(EMR_POLYPOLYLINE, []int{2, 2}, false, all...))...)
		polyTWantRGB(t, dev.img, 50, 70, green)
		polyTWantRGB(t, dev.img, 150, 130, green)
		polyTWantRGB(t, dev.img, 50, 130, white)
		polyTWantRGB(t, dev.img, 150, 70, white)
		polyTWantRGB(t, dev.img, 50, 120, white)
	})

	t.Run("polybezier32 flattens flat cubic", func(t *testing.T) {
		dev := polyTRaster(t, append(append([][]byte(nil), pen...), polyRec(EMR_POLYBEZIER, horizontal...))...)
		checkCurve(t, dev)
	})

	t.Run("polybezier16 flattens flat cubic", func(t *testing.T) {
		dev := polyTRaster(t, append(append([][]byte(nil), pen...), polyRec16(EMR_POLYBEZIER16, horizontal...))...)
		checkCurve(t, dev)
	})

	t.Run("polybezierto32 relative curve with ignored partial tail", func(t *testing.T) {
		start := PointL{20, 100}
		pts := []PointL{{60, 100}, {120, 100}, {180, 100}, {5, 5}}
		recs := append(append([][]byte(nil), pen...), rawRec(EMR_MOVETOEX, bCat(bI32(start.X), bI32(start.Y))), polyRec(EMR_POLYBEZIERTO, pts...))
		dev := polyTRaster(t, recs...)
		checkCurve(t, dev)
		polyTWantRGB(t, dev.img, 5, 5, white)
	})

	t.Run("polybezierto16 relative curve", func(t *testing.T) {
		start := PointL{20, 100}
		rel := []PointL{{60, 100}, {120, 100}, {180, 100}}
		recs := append(append([][]byte(nil), pen...), rawRec(EMR_MOVETOEX, bCat(bI32(start.X), bI32(start.Y))), polyRec16(EMR_POLYBEZIERTO16, rel...))
		dev := polyTRaster(t, recs...)
		checkCurve(t, dev)
	})
}

func TestPolyRasterPolyPolyGroupsAndTail(t *testing.T) {
	red := ColorRef{Red: 255}
	white := ColorRef{Red: 255, Green: 255, Blue: 255}
	setup := [][]byte{polyTRedBrush(1), polyTSelect(1), polyTSelect(8 | stockObjectFlag)}

	t.Run("filled groups do not bridge gaps", func(t *testing.T) {
		first := []PointL{{20, 20}, {80, 20}, {80, 80}, {20, 80}}
		second := []PointL{{110, 100}, {180, 100}, {180, 170}, {110, 170}}
		tail := []PointL{{150, 40}, {170, 40}, {160, 70}}
		all := append(append(append([]PointL(nil), first...), second...), tail...)
		dev := polyTRaster(t, append(append([][]byte(nil), setup...), polyPolyRec(EMR_POLYPOLYGON, []int{4, 4}, false, all...))...)
		polyTWantRGB(t, dev.img, 50, 50, red)
		polyTWantRGB(t, dev.img, 140, 130, red)
		polyTWantRGB(t, dev.img, 90, 90, white)
		polyTWantRGB(t, dev.img, 140, 70, white)
		if rasterScan(dev.img, image.Rect(120, 20, 190, 90), isRasterRed) {
			t.Fatal("unreferenced trailing points were filled")
		}
		polyTWantRGB(t, dev.img, 160, 55, white)
	})

	t.Run("zero groups do not paint unreferenced points", func(t *testing.T) {
		extra := ptsL(PointL{20, 20}, PointL{180, 20}, PointL{100, 180})
		recs := append(append([][]byte(nil), setup...),
			rawRec(EMR_POLYPOLYGON, bCat(make([]byte, 16), bU32(0), bU32(3), extra)),
			rawRec(EMR_POLYPOLYGON16, bCat(make([]byte, 16), bU32(0), bU32(3), pts16(PointL{20, 20}, PointL{180, 20}, PointL{100, 180}))),
		)
		dev := polyTRaster(t, recs...)
		if rasterHasNonWhite(dev.img, image.Rect(0, 0, 200, 200)) {
			t.Fatal("empty PolyPolygon groups painted the canvas")
		}
	})
}

func TestPolyRasterPolyFillMode(t *testing.T) {
	red := ColorRef{Red: 255}
	white := ColorRef{Red: 255, Green: 255, Blue: 255}
	// A self-intersecting pentagram: the central pentagon has winding number 2.
	star := []PointL{{100, 20}, {130, 90}, {40, 40}, {160, 40}, {70, 90}}
	for _, tc := range []struct {
		name       string
		mode       uint32
		centerWant ColorRef
	}{
		{"alternate leaves center hollow", ALTERNATE, white},
		{"winding fills center", WINDING, red},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recs := [][]byte{polyTRedBrush(1), polyTSelect(1), polyTSelect(8 | stockObjectFlag), polyTFillMode(tc.mode), polyRec(EMR_POLYGON, star...)}
			dev := polyTRaster(t, recs...)
			polyTWantRGB(t, dev.img, 100, 30, red)
			polyTWantRGB(t, dev.img, 100, 60, tc.centerWant)
			polyTWantRGB(t, dev.img, 95, 60, tc.centerWant)
			polyTWantRGB(t, dev.img, 5, 5, white)
		})
	}
}

func TestPolyRasterRecordedPaths(t *testing.T) {
	red := ColorRef{Red: 255}
	white := ColorRef{Red: 255, Green: 255, Blue: 255}
	green := ColorRef{Green: 255}
	paint := [][]byte{polyTRedBrush(1), polyTGreenPen(2, 4), polyTSelect(1), polyTSelect(2)}
	pathRecords := func(body ...[]byte) [][]byte {
		out := [][]byte{rawRec(EMR_BEGINPATH, nil)}
		out = append(out, body...)
		return append(out, rawRec(EMR_ENDPATH, nil))
	}

	t.Run("fillpath fills recorded lines", func(t *testing.T) {
		recs := append(append([][]byte(nil), paint...), pathRecords(
			rawRec(EMR_MOVETOEX, bCat(bI32(40), bI32(40))),
			polyRec(EMR_POLYLINETO, PointL{40, 130}, PointL{100, 130}, PointL{100, 40}),
		)...)
		recs = append(recs, rawRec(EMR_FILLPATH, make([]byte, 16)))
		dev := polyTRaster(t, recs...)
		polyTWantRGB(t, dev.img, 70, 100, red)
		polyTWantRGB(t, dev.img, 150, 100, white)
		polyTWantRGB(t, dev.img, 70, 120, red)
	})

	t.Run("strokepath strokes lines from both To families", func(t *testing.T) {
		recs := append(append([][]byte(nil), paint...), pathRecords(
			rawRec(EMR_MOVETOEX, bCat(bI32(20), bI32(100))),
			polyRec(EMR_POLYLINETO, PointL{60, 100}),
			polyRec16(EMR_POLYLINETO16, PointL{180, 100}),
		)...)
		recs = append(recs, rawRec(EMR_STROKEPATH, make([]byte, 16)))
		dev := polyTRaster(t, recs...)
		polyTWantRGB(t, dev.img, 40, 100, green)
		polyTWantRGB(t, dev.img, 100, 100, green)
		polyTWantRGB(t, dev.img, 100, 120, white)
	})

	t.Run("strokepath strokes recorded relative bezier", func(t *testing.T) {
		recs := append(append([][]byte(nil), paint...), pathRecords(
			rawRec(EMR_MOVETOEX, bCat(bI32(20), bI32(100))),
			polyRec(EMR_POLYBEZIERTO, PointL{60, 100}, PointL{120, 100}, PointL{180, 100}),
		)...)
		recs = append(recs, rawRec(EMR_STROKEPATH, make([]byte, 16)))
		dev := polyTRaster(t, recs...)
		polyTWantRGB(t, dev.img, 100, 100, green)
		polyTWantRGB(t, dev.img, 140, 100, green)
		polyTWantRGB(t, dev.img, 100, 120, white)
	})

	t.Run("strokeandfillpath paints interior then closed outline", func(t *testing.T) {
		recs := append(append([][]byte(nil), paint...), pathRecords(
			rawRec(EMR_MOVETOEX, bCat(bI32(40), bI32(40))),
			polyRec(EMR_POLYLINETO, PointL{120, 40}, PointL{120, 140}, PointL{40, 140}),
			rawRec(EMR_CLOSEFIGURE, nil),
		)...)
		recs = append(recs, rawRec(EMR_STROKEANDFILLPATH, make([]byte, 16)))
		dev := polyTRaster(t, recs...)
		polyTWantRGB(t, dev.img, 80, 100, red)
		polyTWantRGB(t, dev.img, 80, 40, green)
		polyTWantRGB(t, dev.img, 40, 100, green)
		polyTWantRGB(t, dev.img, 80, 140, green)
		polyTWantRGB(t, dev.img, 20, 100, white)
		polyTWantRGB(t, dev.img, 100, 100, red)
	})
}
