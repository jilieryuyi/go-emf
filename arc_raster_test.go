package emf

import (
	"image"
	"math"
	"testing"
)

func rasterResetWhite(d *RasterDevice) {
	for i := range d.img.Pix {
		d.img.Pix[i] = 255
	}
}

func rasterColorAt(img image.Image, x, y int) ColorRef {
	r, g, b, _ := img.At(x, y).RGBA()
	return ColorRef{Red: uint8(r >> 8), Green: uint8(g >> 8), Blue: uint8(b >> 8)}
}

func rasterScan(img image.Image, r image.Rectangle, pred func(ColorRef) bool) bool {
	if img == nil {
		return false
	}
	b := img.Bounds()
	if r.Empty() {
		r = b
	}
	r = r.Intersect(b)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if pred(rasterColorAt(img, x, y)) {
				return true
			}
		}
	}
	return false
}

func isRasterBlue(c ColorRef) bool {
	return c.Blue > 100 && c.Red < 80 && c.Green < 80
}

func isRasterRed(c ColorRef) bool {
	return c.Red > 100 && c.Green < 80 && c.Blue < 80
}

func rasterHasBlue(img image.Image, r image.Rectangle) bool {
	return rasterScan(img, r, isRasterBlue)
}

func rasterHasRed(img image.Image, r image.Rectangle) bool {
	return rasterScan(img, r, isRasterRed)
}

func rasterChecksum(img *image.RGBA) uint64 {
	var h uint64 = 14695981039346656037
	for _, b := range img.Pix {
		h ^= uint64(b)
		h *= 1099511628211
	}
	return h
}

func newArcRaster(t *testing.T, w, h int) (*RasterDevice, *EMF) {
	t.Helper()
	dev, e := newRasterHarness(w, h)
	e.dev = dev
	e.dc.brush = rasterSolidBrush(ColorRef{Red: 255, Reserved: 255})
	e.dc.pen = &penObj{width: 1, color: ColorRef{Blue: 255, Reserved: 255}, style: PS_SOLID}
	return dev, e
}

func TestRasterArcDirectionAndOnlyPensBrush(t *testing.T) {
	box := RectL{10, 10, 90, 90}
	right := PointL{90, 50}
	bottom := PointL{50, 90}

	// Clockwise open arc from the right to the bottom stays in the bottom-right quadrant.
	dev, e := newArcRaster(t, 100, 100)
	e.dc.arcDir = AD_CLOCKWISE
	dev.drawArc(box, right, bottom, arcOpen)
	if rasterHasRed(dev.img, image.Rectangle{}) {
		t.Fatal("open arc with red brush must not fill")
	}
	if !rasterHasBlue(dev.img, image.Rectangle{}) {
		t.Fatal("open arc with blue pen drew no stroke")
	}
	outerTopLeft := image.Rect(10, 10, 49, 49)
	if rasterHasBlue(dev.img, outerTopLeft) {
		t.Fatal("clockwise short arc painted the top-left quadrant")
	}
	lowerRight := image.Rect(50, 50, 91, 91)
	if !rasterHasBlue(dev.img, lowerRight) {
		t.Fatal("clockwise short arc missing from bottom-right quadrant")
	}

	// Default counterclockwise: long path passes top and left, off the bottom-right quadrant.
	rasterResetWhite(dev)
	e.dc.arcDir = AD_COUNTERCLOCKWISE
	dev.drawArc(box, right, bottom, arcOpen)
	if rasterHasRed(dev.img, image.Rectangle{}) {
		t.Fatal("open counterclockwise arc with red brush must not fill")
	}
	if !rasterHasBlue(dev.img, image.Rect(15, 15, 45, 45)) {
		t.Fatal("counterclockwise long arc missing from top-left interior")
	}
	if rasterHasBlue(dev.img, image.Rect(62, 62, 80, 80)) {
		t.Fatal("counterclockwise long arc unexpectedly drew in bottom-right interior")
	}
}

func TestRasterArcPieAndChordClosedStrokesAndFills(t *testing.T) {
	box := RectL{10, 10, 90, 90}
	right := PointL{90, 50}
	bottom := PointL{50, 90}

	dev, e := newArcRaster(t, 100, 100)
	e.dc.arcDir = AD_COUNTERCLOCKWISE

	// Stroke-only chord has the straight chord closing edge.
	e.dc.brush = &brushObj{brush: LogBrush{Style: BS_NULL}}
	rasterResetWhite(dev)
	dev.drawArc(box, right, bottom, arcChord)
	if rasterHasRed(dev.img, image.Rectangle{}) {
		t.Fatal("chord with null brush was filled")
	}
	if !rasterHasBlue(dev.img, image.Rect(60, 60, 80, 80)) {
		t.Fatal("chord stroke missing the closing chord edge")
	}

	// Stroke-only pie has both radii from the center.
	rasterResetWhite(dev)
	dev.drawArc(box, right, bottom, arcPie)
	if rasterHasRed(dev.img, image.Rectangle{}) {
		t.Fatal("pie with null brush was filled")
	}
	if !rasterHasBlue(dev.img, image.Rect(60, 48, 75, 52)) {
		t.Fatal("pie stroke missing horizontal radius")
	}
	if !rasterHasBlue(dev.img, image.Rect(48, 60, 52, 80)) {
		t.Fatal("pie stroke missing vertical radius")
	}

	// Brush-only chord fills the region and paints no pen outline.
	e.dc.brush = rasterSolidBrush(ColorRef{Red: 255, Reserved: 255})
	e.dc.pen = &penObj{style: PS_NULL}
	rasterResetWhite(dev)
	dev.drawArc(box, right, bottom, arcChord)
	if rasterHasBlue(dev.img, image.Rectangle{}) {
		t.Fatal("chord with null pen painted a stroke")
	}
	// Counterclockwise from right to bottom follows the major arc; the filled
	// chord is the large segment on the center/top-left side of the diagonal.
	if !rasterHasRed(dev.img, image.Rect(20, 20, 45, 45)) {
		t.Fatal("chord fill missing major segment in top-left region")
	}
	if rasterHasRed(dev.img, image.Rect(82, 82, 90, 90)) {
		t.Fatal("chord fill leaked into minor segment outside the chord")
	}

	// Both pen and brush: fill is covered by the closed outline on all sides.
	e.dc.brush = rasterSolidBrush(ColorRef{Red: 255, Reserved: 255})
	e.dc.pen = &penObj{width: 1, color: ColorRef{Blue: 255, Reserved: 255}, style: PS_SOLID}
	rasterResetWhite(dev)
	dev.drawArc(box, right, bottom, arcPie)
	if !rasterHasRed(dev.img, image.Rect(60, 30, 85, 45)) {
		t.Fatal("pie fill missing upper-right sector")
	}
	if rasterHasRed(dev.img, image.Rect(60, 65, 85, 85)) {
		t.Fatal("counterclockwise pie fill unexpectedly entered lower-right sector")
	}
	if !rasterHasBlue(dev.img, image.Rect(60, 48, 75, 52)) || !rasterHasBlue(dev.img, image.Rect(48, 60, 52, 80)) {
		t.Fatal("filled pie missing stroked radii")
	}
	rasterResetWhite(dev)
	e.dc.arcDir = AD_CLOCKWISE
	dev.drawArc(box, right, bottom, arcPie)
	if !rasterHasRed(dev.img, image.Rect(60, 65, 85, 85)) {
		t.Fatal("clockwise pie fill missing lower-right sector")
	}
	if rasterHasRed(dev.img, image.Rect(30, 30, 45, 45)) {
		t.Fatal("clockwise pie fill entered upper-left sector")
	}
}

func TestRasterArcNullDevicesAndExtremeInputs(t *testing.T) {
	box := RectL{10, 10, 90, 90}
	right := PointL{90, 50}
	bottom := PointL{50, 90}
	dev, e := newArcRaster(t, 100, 100)

	// Null brush and null pen change no pixels for all three arc kinds.
	e.dc.brush = &brushObj{brush: LogBrush{Style: BS_NULL}}
	e.dc.pen = &penObj{style: PS_NULL}
	before := rasterChecksum(dev.img)
	for _, kind := range []int{arcOpen, arcChord, arcPie} {
		dev.drawArc(box, right, bottom, kind)
	}
	if got := rasterChecksum(dev.img); got != before {
		t.Fatalf("null brush+pen changed image checksum %x -> %x", before, got)
	}

	// Defensive nil image/EMF handling must not panic.
	d := &RasterDevice{emf: e}
	d.drawArc(box, right, bottom, arcPie)
	(&RasterDevice{}).drawArc(box, right, bottom, arcChord)
	var nilDev *RasterDevice
	nilDev.drawArc(box, right, bottom, arcOpen)

	// Extreme boxes do not overflow center computation or panic.
	e.dc.brush = rasterSolidBrush(ColorRef{Red: 255, Reserved: 255})
	e.dc.pen = &penObj{width: 1, color: ColorRef{Blue: 255, Reserved: 255}, style: PS_SOLID}
	for _, box := range []RectL{
		{math.MinInt32, math.MinInt32, math.MaxInt32, math.MaxInt32},
		{math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32},
		{10, 10, 10, 10},
	} {
		for _, kind := range []int{arcOpen, arcChord, arcPie} {
			dev.drawArc(box, PointL{math.MinInt32, 0}, PointL{math.MaxInt32, 0}, kind)
		}
	}
}

func TestRasterAngleArcDirectionIndependentOutline(t *testing.T) {
	dev, e := newArcRaster(t, 100, 100)
	e.dc.brush = &brushObj{brush: LogBrush{Style: BS_NULL}}
	e.dc.current = PointL{5, 5}
	e.dc.arcDir = AD_CLOCKWISE
	rec := rawRec(EMR_ANGLEARC, angleArcBody(PointL{50, 50}, 30, 0, 90))
	if err := e.playRecord(EMR_ANGLEARC, rec); err != nil {
		t.Fatal(err)
	}
	// Connector from (5,5) to the arc start (80,50); midpoint is about (42,27).
	// In raster the current point is in logical units like the samples.
	if !rasterHasBlue(dev.img, image.Rect(45, 15, 55, 25)) {
		t.Fatalf("raster ANGLEARC missing arc; blue bounds=%v current=%v", rasterBlueBounds(dev.img), e.dc.current)
	}
	// Top half of the arc is drawn even though the DC direction is clockwise.
	if !rasterHasBlue(dev.img, image.Rect(45, 15, 55, 25)) {
		t.Fatal("raster ANGLEARC did not draw upward arc for positive sweep")
	}
	if rasterHasBlue(dev.img, image.Rect(45, 75, 55, 85)) {
		t.Fatal("raster ANGLEARC drew downward for positive sweep")
	}
}

func rasterBlueBounds(img image.Image) image.Rectangle {
	r := image.Rectangle{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if isRasterBlue(rasterColorAt(img, x, y)) {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}
