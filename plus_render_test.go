package emf

import (
	"image"
	"image/color"
	"testing"
)

func plusRenderEMF() *EMF {
	return &EMF{plus: newPlusState(), dc: *newDeviceContext()}
}

func TestPlusLerpAndStops(t *testing.T) {
	a := color.RGBA{R: 0, G: 100, B: 200, A: 255}
	b := color.RGBA{R: 200, G: 100, B: 0, A: 0}
	if got := plusLerpColor(a, b, -1); got != a {
		t.Fatalf("t<0: %#v", got)
	}
	if got := plusLerpColor(a, b, 2); got != b {
		t.Fatalf("t>1: %#v", got)
	}
	mid := plusLerpColor(a, b, 0.5)
	if mid.R != 100 || mid.B != 100 || mid.A != 128 {
		t.Fatalf("mid: %#v", mid)
	}

	if got := plusStopsColor(nil, nil, 0.5); got != (color.RGBA{A: 255}) {
		t.Fatalf("empty stops: %#v", got)
	}
	one := []color.RGBA{{R: 7, A: 255}}
	if got := plusStopsColor(one, []float64{0}, 0.5); got != one[0] {
		t.Fatalf("single stop: %#v", got)
	}
	// Mismatched position length returns first stop.
	if got := plusStopsColor(one, []float64{0, 1}, 0.5); got != one[0] {
		t.Fatalf("mismatched pos: %#v", got)
	}
	stops := []color.RGBA{{R: 0, A: 255}, {R: 100, A: 255}, {R: 200, A: 255}}
	pos := []float64{0, 0.5, 1}
	if got := plusStopsColor(stops, pos, -1); got != stops[0] {
		t.Fatalf("t<=pos[0]: %#v", got)
	}
	if got := plusStopsColor(stops, pos, 0.25); got.R != 50 {
		t.Fatalf("interp: %#v", got)
	}
	if got := plusStopsColor(stops, pos, 2); got != stops[2] {
		t.Fatalf("past end: %#v", got)
	}
}

func TestPlusBrushColorAtKinds(t *testing.T) {
	e := plusRenderEMF()
	if got := plusBrushColorAt(e, nil, 0, 0); got != (color.RGBA{}) {
		t.Fatalf("nil brush: %#v", got)
	}

	solid := &plusBrush{kind: plusBrushSolid, solid: color.RGBA{R: 9, G: 8, B: 7, A: 255}}
	if got := plusBrushColorAt(e, solid, 0, 0); got != solid.solid {
		t.Fatalf("solid: %#v", got)
	}

	fg, bg := color.RGBA{R: 1, A: 255}, color.RGBA{B: 2, A: 255}
	hatch := &plusBrush{kind: plusBrushHatch, hatchFg: fg, hatchBg: bg}
	if got := plusBrushColorAt(e, hatch, 0.2, 0.2); got != fg {
		t.Fatalf("hatch even: %#v", got)
	}
	if got := plusBrushColorAt(e, hatch, 1.2, 0.2); got != bg {
		t.Fatalf("hatch odd: %#v", got)
	}

	// Texture with nil image / nil pixel data.
	tex := &plusBrush{kind: plusBrushTexture}
	if got := plusBrushColorAt(e, tex, 0, 0); got != (color.RGBA{}) {
		t.Fatalf("texture nil image: %#v", got)
	}
	tex.image = &plusImage{}
	if got := plusBrushColorAt(e, tex, 0, 0); got != (color.RGBA{}) {
		t.Fatalf("texture nil img: %#v", got)
	}

	// Texture with a zero-sized image.
	zero := &plusImage{img: image.NewRGBA(image.Rect(0, 0, 0, 0))}
	tex.image = zero
	if got := plusBrushColorAt(e, tex, 0, 0); got != (color.RGBA{}) {
		t.Fatalf("texture empty img: %#v", got)
	}

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{R: 10, A: 255})
	img.SetRGBA(1, 0, color.RGBA{R: 20, A: 255})
	img.SetRGBA(0, 1, color.RGBA{R: 30, A: 255})
	img.SetRGBA(1, 1, color.RGBA{R: 40, A: 255})
	tex.image = &plusImage{img: img}

	// Repeat (wrap) mode with negative coordinates.
	if got := plusBrushColorAt(e, tex, -1, -1); got.R != 40 {
		t.Fatalf("texture wrap (-1,-1): %#v", got)
	}
	if got := plusBrushColorAt(e, tex, 3, 0); got.R != 20 {
		t.Fatalf("texture wrap (3,0): %#v", got)
	}
	for _, tc := range []struct {
		mode int
		x, y float64
		want uint8
	}{
		{plusWrapModeTileFlipX, 2, 0, 20},
		{plusWrapModeTileFlipY, 0, 2, 30},
		{plusWrapModeTileFlipXY, 2, 2, 40},
		{plusWrapModeTileFlipX, -1, 0, 10},
	} {
		tex.wrapMode = tc.mode
		if got := plusBrushColorAt(e, tex, tc.x, tc.y); got.R != tc.want {
			t.Errorf("texture wrap mode %d at (%v,%v): %#v, want R=%d", tc.mode, tc.x, tc.y, got, tc.want)
		}
	}

	// Clamp mode with each out-of-range branch.
	tex.wrapMode = plusWrapModeClamp
	if got := plusBrushColorAt(e, tex, -5, -5); got.R != 10 {
		t.Fatalf("clamp low: %#v", got)
	}
	if got := plusBrushColorAt(e, tex, 9, 9); got.R != 40 {
		t.Fatalf("clamp high: %#v", got)
	}
	if got := plusBrushColorAt(e, tex, 1, 0); got.R != 20 {
		t.Fatalf("clamp in-range: %#v", got)
	}

	// Matrix transform with inverse.
	tex.wrapMode = plusWrapModeTile
	tex.hasMatrix = true
	tex.matrix = plusTranslate(1, 1)
	if got := plusBrushColorAt(e, tex, 1, 1); got.R != 10 {
		t.Fatalf("matrix texture: %#v", got)
	}
	tex.noTransform = true
	if got := plusBrushColorAt(e, tex, 1, 1); got.R != 40 {
		t.Fatalf("noTransform texture: %#v", got)
	}
	tex.noTransform = false
	// Singular matrix leaves coordinates unchanged.
	tex.matrix = plusMatrix{}
	if got := plusBrushColorAt(e, tex, 1, 0); got.R != 20 {
		t.Fatalf("singular matrix texture: %#v", got)
	}

	// Gradient delegations.
	lin := &plusBrush{kind: plusBrushLinearGradient, startCol: color.RGBA{R: 10, A: 255}, endCol: color.RGBA{R: 20, A: 255}, rect: plusRectF{X: 0, Y: 0, W: 10, H: 0}}
	if c := plusBrushColorAt(e, lin, 0, 0); c.R != 10 {
		t.Fatalf("linear via dispatch: %#v", c)
	}
	pathG := &plusBrush{kind: plusBrushPathGradient, centerCol: color.RGBA{R: 50, A: 255}, surround: []color.RGBA{{R: 60, A: 255}}}
	if c := plusBrushColorAt(e, pathG, 0, 0); c.R != 50 {
		t.Fatalf("path gradient via dispatch: %#v", c)
	}

	// Unknown kind falls through.
	if got := plusBrushColorAt(e, &plusBrush{kind: 99}, 0, 0); got != (color.RGBA{}) {
		t.Fatalf("unknown kind: %#v", got)
	}
}

func TestPlusLogicalPoint(t *testing.T) {
	if p := plusLogicalPoint(nil, 3, 4); p != (plusPt{3, 4}) {
		t.Fatalf("nil emf: %#v", p)
	}
	e := plusRenderEMF()
	e.plus.pageUnit = plusUnitPixel
	e.plus.world = plusTranslate(10, 20)
	if p := plusLogicalPoint(e, 15, 25); !epdPtNear(p, 5, 5) {
		t.Fatalf("translated inverse: %#v", p)
	}
	// Singular world matrix triggers the scale-only fallback.
	e.plus.world = plusMatrix{}
	e.plus.world.M11, e.plus.world.M22 = 0, 0
	if p := plusLogicalPoint(e, 8, 6); !epdPtNear(p, 8, 6) {
		t.Fatalf("singular fallback: %#v", p)
	}
	// pixelScale participates in the transform.
	e.plus.world = plusIdent()
	e.dc.pixelScale = 2
	if p := plusLogicalPoint(e, 8, 6); !epdPtNear(p, 4, 3) {
		t.Fatalf("pixel scale inverse: %#v", p)
	}
}

func TestPlusLinearGradientAt(t *testing.T) {
	e := plusRenderEMF()
	e.plus.pageUnit = plusUnitPixel

	br := &plusBrush{
		kind:     plusBrushLinearGradient,
		rect:     plusRectF{X: 0, Y: 0, W: 10, H: 0},
		startCol: color.RGBA{R: 0, A: 255},
		endCol:   color.RGBA{R: 100, A: 255},
	}
	if c := plusLinearGradientAt(nil, br, 5, 0); c.R != 50 {
		t.Fatalf("mid gradient: %#v", c)
	}
	// Zero denominator rect yields t=0.
	zeroRect := *br
	zeroRect.rect = plusRectF{}
	if c := plusLinearGradientAt(nil, &zeroRect, 5, 0); c.R != 0 {
		t.Fatalf("zero rect: %#v", c)
	}
	// Preset colors path.
	preset := *br
	preset.presetCols = []color.RGBA{{B: 255, A: 255}, {G: 255, A: 255}}
	preset.blendPos = []float64{0, 1}
	if c := plusLinearGradientAt(nil, &preset, 5, 0); c.G == 0 || c.B == 0 {
		t.Fatalf("preset mid: %#v", c)
	}
	// Brush matrix with inverse and with singular matrix.
	mat := *br
	mat.wrapMode = plusWrapModeClamp
	mat.hasMatrix = true
	mat.matrix = plusTranslate(-5, 0)
	if c := plusLinearGradientAt(nil, &mat, 5, 0); c.R != 100 {
		t.Fatalf("matrix gradient: %#v", c)
	}
	mat.matrix = plusMatrix{}
	if c := plusLinearGradientAt(nil, &mat, 5, 0); c.R != 50 {
		t.Fatalf("singular matrix gradient: %#v", c)
	}

	// Blend factors: mismatched positions leave f=t.
	mismatch := *br
	mismatch.blendFac = []float64{0.5, 0.5}
	mismatch.blendPos = []float64{0}
	if c := plusLinearGradientAt(nil, &mismatch, 5, 0); c.A != 127 {
		t.Fatalf("blend mismatch alpha: %#v", c)
	}
	// Equal-length with a single position keeps f=0.
	singlePos := *br
	singlePos.blendFac = []float64{0.5}
	singlePos.blendPos = []float64{0}
	if c := plusLinearGradientAt(nil, &singlePos, 5, 0); c.A != 0 {
		t.Fatalf("blend single pos alpha: %#v", c)
	}
	// Interpolation with t inside second interval.
	interp := *br
	interp.blendFac = []float64{0, 1}
	interp.blendPos = []float64{0, 1}
	if c := plusLinearGradientAt(nil, &interp, 5, 0); c.A != 127 {
		t.Fatalf("blend interp alpha: %#v", c)
	}
	// Equal positions make d<=0 skip the interval leaving f=0.
	dupPos := *br
	dupPos.blendFac = []float64{1, 1}
	dupPos.blendPos = []float64{0.5, 0.5}
	if c := plusLinearGradientAt(nil, &dupPos, 5, 0); c.A != 0 {
		t.Fatalf("blend duplicate pos alpha: %#v", c)
	}
	// t beyond last position breaks out of the loop with f=0.
	beyond := *br
	beyond.blendFac = []float64{1, 1}
	beyond.blendPos = []float64{0, 0.25}
	if c := plusLinearGradientAt(nil, &beyond, 5, 0); c.A != 0 {
		t.Fatalf("blend beyond alpha: %#v", c)
	}
}

func TestPlusLinearGradientWrapModes(t *testing.T) {
	makeBrush := func(mode int, rect plusRectF) *plusBrush {
		return &plusBrush{
			kind:     plusBrushLinearGradient,
			wrapMode: mode,
			rect:     rect,
			startCol: color.RGBA{R: 0, A: 255},
			endCol:   color.RGBA{R: 100, A: 255},
		}
	}
	for _, tc := range []struct {
		mode int
		x    float64
		want uint8
	}{
		{plusWrapModeTile, 12, 20},
		{plusWrapModeTileFlipX, 12, 80},
		{plusWrapModeTileFlipY, 12, 20},
		{plusWrapModeTileFlipXY, 12, 80},
		{plusWrapModeClamp, 12, 100},
		{plusWrapModeTileFlipX, -2, 20},
	} {
		br := makeBrush(tc.mode, plusRectF{W: 10})
		if got := plusLinearGradientAt(nil, br, tc.x, 0); got.R != tc.want {
			t.Errorf("wrap mode %d at x=%v: %#v, want R=%d", tc.mode, tc.x, got, tc.want)
		}
	}
	vertical := makeBrush(plusWrapModeTileFlipY, plusRectF{H: 10})
	if got := plusLinearGradientAt(nil, vertical, 0, 12); got.R != 80 {
		t.Fatalf("vertical flip: %#v", got)
	}
	bothAxes := makeBrush(plusWrapModeTileFlipXY, plusRectF{W: 10, H: 10})
	if got := plusLinearGradientAt(nil, bothAxes, 12, 12); got.R != 80 {
		t.Fatalf("two-axis flip: %#v", got)
	}
}

func TestPlusPathGradientAt(t *testing.T) {
	e := plusRenderEMF()
	e.plus.pageUnit = plusUnitPixel

	// No surround stops -> white fallback; no boundary -> radius 0 -> t=0.
	br := &plusBrush{kind: plusBrushPathGradient, centerCol: color.RGBA{R: 10, A: 255}}
	if c := plusPathGradientAt(nil, br, 0, 0); c.R != 10 || c.A != 255 {
		t.Fatalf("center only: %#v", c)
	}

	withSurround := *br
	withSurround.surround = []color.RGBA{{R: 200, A: 255}}
	if c := plusPathGradientAt(nil, &withSurround, 0, 0); c.R != 10 {
		t.Fatalf("at center: %#v", c)
	}

	// Boundary points define a radius.
	pts := *br
	pts.surround = []color.RGBA{{R: 100, A: 255}}
	pts.centerCol = color.RGBA{R: 0, A: 255}
	pts.centerPt = plusPt{5, 5}
	pts.boundaryPts = []plusPt{{0, 0}, {10, 0}, {10, 10}, {0, 10}}
	if c := plusPathGradientAt(nil, &pts, 10, 5); c.R != 100 {
		t.Fatalf("edge of gradient: %#v", c)
	}
	if c := plusPathGradientAt(nil, &pts, 5, 5); c.R != 0 {
		t.Fatalf("center of gradient: %#v", c)
	}

	// Degenerate boundary yields radius 1.
	deg := *br
	deg.surround = []color.RGBA{{R: 200, A: 255}}
	deg.centerCol = color.RGBA{R: 0, A: 255}
	deg.centerPt = plusPt{5, 5}
	deg.boundaryPts = []plusPt{{5, 5}}
	if c := plusPathGradientAt(nil, &deg, 5, 5); c.R != 0 {
		t.Fatalf("degenerate center: %#v", c)
	}
	if c := plusPathGradientAt(nil, &deg, 6, 5); c.R != 200 {
		t.Fatalf("degenerate 1px away: %#v", c)
	}

	// Boundary path is used to compute the extent.
	bp := *br
	bp.surround = []color.RGBA{{R: 100, A: 255}}
	bp.centerCol = color.RGBA{R: 0, A: 255}
	bp.centerPt = plusPt{5, 5}
	bp.boundaryPath = &plusPath{pts: []plusPathPoint{
		{P: plusPt{0, 0}, Type: plusPathPointTypeStart},
		{P: plusPt{10, 0}, Type: plusPathPointTypeLine},
		{P: plusPt{10, 10}, Type: plusPathPointTypeLine | plusPathPointTypeClose},
	}}
	if c := plusPathGradientAt(nil, &bp, 10, 5); c.R != 100 {
		t.Fatalf("boundary path edge: %#v", c)
	}
}

func TestPlusPathGradientBoundaryColorsAndWrap(t *testing.T) {
	br := &plusBrush{
		kind:      plusBrushPathGradient,
		centerCol: color.RGBA{A: 255},
		centerPt:  plusPt{5, 5},
		surround: []color.RGBA{
			{R: 10, A: 255},
			{R: 110, A: 255},
			{R: 210, A: 255},
			{R: 250, A: 255},
		},
		boundaryPts: []plusPt{{0, 0}, {10, 0}, {10, 10}, {0, 10}},
	}
	if got := plusPathGradientAt(nil, br, 10, 5); got.R != 160 {
		t.Fatalf("interpolated boundary color: %#v, want R=160", got)
	}

	for _, tc := range []struct {
		mode int
		x, y float64
		want uint8
	}{
		{plusWrapModeTile, 15, 5, 0},
		{plusWrapModeTile, 12, 5, 78},
		{plusWrapModeTile, -2, 5, 96},
		{plusWrapModeTile, 5, -2, 138},
		{plusWrapModeTileFlipX, 12, 5, 96},
		{plusWrapModeTileFlipY, 5, 12, 138},
		{plusWrapModeTileFlipXY, 12, 12, 126},
		{plusWrapModeClamp, 12, 5, 160},
	} {
		wrapped := *br
		wrapped.wrapMode = tc.mode
		if got := plusPathGradientAt(nil, &wrapped, tc.x, tc.y); got.R != tc.want {
			t.Errorf("wrap mode %d at (%v,%v): %#v, want R=%d", tc.mode, tc.x, tc.y, got, tc.want)
		}
	}
}

func TestPlusPathGradientTransformAndBlend(t *testing.T) {
	br := &plusBrush{
		kind:      plusBrushPathGradient,
		centerCol: color.RGBA{A: 255},
		centerPt:  plusPt{5, 5},
		surround:  []color.RGBA{{R: 100, A: 255}},
		boundaryPts: []plusPt{
			{0, 0}, {10, 0}, {10, 10}, {0, 10},
		},
		hasMatrix: true,
		matrix:    plusScale(2, 2),
	}
	if got := plusPathGradientAt(nil, br, 10, 10); got.R != 0 {
		t.Fatalf("transformed center: %#v, want center color", got)
	}

	blended := *br
	blended.hasMatrix = false
	blended.presetCols = []color.RGBA{{R: 20, A: 255}, {R: 220, A: 255}}
	blended.blendPos = []float64{0, 1}
	if got := plusPathGradientAt(nil, &blended, 7.5, 5); got.R != 120 {
		t.Fatalf("preset blend at half radius: %#v, want R=120", got)
	}

	factors := *br
	factors.blendPos = []float64{0, 1}
	factors.blendFac = []float64{0, 1}
	if got := plusPathGradientAt(nil, &factors, 7.5, 5); got.A != 128 {
		t.Fatalf("blend factor at half radius: %#v, want A=128", got)
	}

	noSurround := *br
	noSurround.surround = nil
	if got := plusPathGradientAt(nil, &noSurround, 10, 5); got.A != 255 {
		t.Fatalf("boundary with default surround: %#v, want opaque white", got)
	}

	repeatedDegenerate := &plusBrush{
		kind:        plusBrushPathGradient,
		wrapMode:    plusWrapModeTile,
		centerCol:   color.RGBA{A: 255},
		centerPt:    plusPt{5, 5},
		surround:    []color.RGBA{{R: 200, A: 255}},
		boundaryPts: []plusPt{{6, 5}},
	}
	if got := plusPathGradientAt(nil, repeatedDegenerate, 7, 5); got.R != 0 {
		t.Fatalf("repeated degenerate gradient: %#v, want center color", got)
	}

	centerOutside := &plusBrush{
		kind:        plusBrushPathGradient,
		wrapMode:    plusWrapModeClamp,
		centerCol:   color.RGBA{A: 255},
		centerPt:    plusPt{20, 5},
		surround:    []color.RGBA{{R: 200, A: 255}},
		boundaryPts: []plusPt{{0, 0}, {10, 0}, {10, 10}, {0, 10}},
	}
	if got := plusPathGradientAt(nil, centerOutside, 30, 5); got.R != 97 {
		t.Fatalf("center outside boundary fallback: %#v, want R=97", got)
	}
}

func TestPlusBrushRepresentativeColor(t *testing.T) {
	if got := plusBrushRepresentativeColor(nil); got != (color.RGBA{}) {
		t.Fatalf("nil: %#v", got)
	}
	solid := color.RGBA{R: 5, A: 255}
	if got := plusBrushRepresentativeColor(&plusBrush{kind: plusBrushSolid, solid: solid}); got != solid {
		t.Fatalf("solid: %#v", got)
	}
	if got := plusBrushRepresentativeColor(&plusBrush{kind: plusBrushHatch, hatchFg: solid}); got != solid {
		t.Fatalf("hatch: %#v", got)
	}
	// Texture without image.
	if got := plusBrushRepresentativeColor(&plusBrush{kind: plusBrushTexture}); got != (color.RGBA{}) {
		t.Fatalf("texture nil: %#v", got)
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{G: 7, A: 255})
	if got := plusBrushRepresentativeColor(&plusBrush{kind: plusBrushTexture, image: &plusImage{img: img}}); got.G != 7 {
		t.Fatalf("texture: %#v", got)
	}
	// Linear gradient with preset uses middle stop.
	mid := color.RGBA{B: 9, A: 255}
	if got := plusBrushRepresentativeColor(&plusBrush{
		kind:       plusBrushLinearGradient,
		presetCols: []color.RGBA{{R: 1, A: 255}, mid, {R: 2, A: 255}},
	}); got != mid {
		t.Fatalf("linear preset: %#v", got)
	}
	start := color.RGBA{R: 3, A: 255}
	if got := plusBrushRepresentativeColor(&plusBrush{kind: plusBrushLinearGradient, startCol: start}); got != start {
		t.Fatalf("linear start: %#v", got)
	}
	center := color.RGBA{G: 4, A: 255}
	if got := plusBrushRepresentativeColor(&plusBrush{kind: plusBrushPathGradient, centerCol: center}); got != center {
		t.Fatalf("path gradient: %#v", got)
	}
	if got := plusBrushRepresentativeColor(&plusBrush{kind: 42}); got != (color.RGBA{}) {
		t.Fatalf("unknown: %#v", got)
	}
}

func TestPlusPenScale(t *testing.T) {
	if got := plusPenScale(nil, nil, plusIdent()); got != 1 {
		t.Fatalf("nil pen: %v", got)
	}
	pen := &plusPen{unit: plusUnitPixel}
	if got := plusPenScale(nil, pen, plusMatrix{}); got != 1 {
		t.Fatalf("zero matrix: %v", got)
	}
	if got := plusPenScale(nil, pen, plusScale(3, 2)); got != 3 {
		t.Fatalf("max diag: %v", got)
	}
	if got := plusPenScale(nil, pen, plusScale(1, 4)); got != 4 {
		t.Fatalf("max diag m22: %v", got)
	}
	if got := plusPenScale(nil, &plusPen{unit: plusUnitWorld}, plusScale(-2, -1)); got != 2 {
		t.Fatalf("world unit: %v", got)
	}
	if got := plusPenScale(nil, &plusPen{unit: 0}, plusScale(2, 2)); got != 2 {
		t.Fatalf("zero unit: %v", got)
	}

	e := plusRenderEMF()
	e.plus.dpiX = 96
	e.plus.dpiY = 96
	e.plus.pageUnit = plusUnitPixel
	e.plus.pageScale = 1
	cases := []struct {
		unit int
		want float64
	}{
		{plusUnitPoint, 96.0 / 72},
		{plusUnitInch, 96},
		{plusUnitDocument, 96.0 / 300},
		{plusUnitMillimeter, 96.0 / 25.4},
		{plusUnitDisplay, 1},
		{plusUnitPixel, 1},
	}
	for _, tc := range cases {
		got := plusPenScale(e, &plusPen{unit: tc.unit}, plusIdent())
		if !epdNear(got, tc.want) {
			t.Fatalf("unit %d: got %v want %v", tc.unit, got, tc.want)
		}
	}
	e.dc.pixelScale = 2
	if got := plusPenScale(e, &plusPen{unit: plusUnitPixel}, plusIdent()); got != 2 {
		t.Fatalf("pixel scale: %v", got)
	}
	// World unit with an EMF present maps to pixel.
	if got := plusPenScale(e, &plusPen{unit: plusUnitWorld}, plusIdent()); got != 2 {
		t.Fatalf("world unit with emf: %v", got)
	}
	// Zero unit with an EMF present maps to pixel.
	if got := plusPenScale(e, &plusPen{unit: 0}, plusIdent()); got != 2 {
		t.Fatalf("zero unit with emf: %v", got)
	}
	// Unknown unit falls through the switch unchanged.
	if got := plusPenScale(e, &plusPen{unit: 99}, plusIdent()); got != 2 {
		t.Fatalf("unknown unit: %v", got)
	}
}

func TestPlusFontPixelSize(t *testing.T) {
	if got := plusFontPixelSize(nil, nil); got != 12 {
		t.Fatalf("nil font: %v", got)
	}
	if got := plusFontPixelSize(nil, &plusFont{emSize: 18, unit: plusUnitPixel}); got != 18 {
		t.Fatalf("nil emf: %v", got)
	}
	if got := plusFontPixelSize(nil, &plusFont{emSize: 0, unit: plusUnitPixel}); got != 12 {
		t.Fatalf("zero emSize: %v", got)
	}
	// Tiny emSize clamps to 1px.
	if got := plusFontPixelSize(nil, &plusFont{emSize: 0.01, unit: plusUnitPixel}); got != 1 {
		t.Fatalf("min clamp: %v", got)
	}

	e := plusRenderEMF()
	e.plus.dpiX = 96
	e.plus.dpiY = 96
	e.plus.pageUnit = plusUnitPixel
	e.plus.pageScale = 1
	cases := []struct {
		unit int
		want float64
	}{
		{plusUnitPoint, 96.0 / 72},
		{plusUnitInch, 96},
		{plusUnitDocument, 96.0 / 300},
		{plusUnitMillimeter, 96.0 / 25.4},
		{plusUnitWorld, 1},
		{plusUnitDisplay, 1},
		{plusUnitPixel, 1},
		{99, 1},
	}
	for _, tc := range cases {
		got := plusFontPixelSize(e, &plusFont{emSize: 10, unit: tc.unit})
		if !epdNear(got, 10*tc.want) {
			t.Fatalf("unit %d: got %v want %v", tc.unit, got, 10*tc.want)
		}
	}
	e.dc.pixelScale = 2
	if got := plusFontPixelSize(e, &plusFont{emSize: 10, unit: plusUnitPixel}); got != 20 {
		t.Fatalf("pixel scale: %v", got)
	}
}

func TestPlusTextOrigin(t *testing.T) {
	layout := plusRectF{X: 10, Y: 20, W: 100, H: 40}
	font := &plusFont{emSize: 10}

	x, baseline, width := plusTextOrigin("AB", font, &layout, nil, 10)
	if !epdNear(width, 12) || x != 10 || baseline != 30 {
		t.Fatalf("nil format: x=%v base=%v w=%v", x, baseline, width)
	}

	center := &plusStringFormat{align: 1, lineAlign: 1}
	x, baseline, _ = plusTextOrigin("AB", font, &layout, center, 10)
	if !epdNear(x, 10+(100-12)/2.0) || !epdNear(baseline, 20+20+4) {
		t.Fatalf("center: x=%v base=%v", x, baseline)
	}
	far := &plusStringFormat{align: 2, lineAlign: 2}
	x, baseline, _ = plusTextOrigin("AB", font, &layout, far, 10)
	if !epdNear(x, 10+100-12) || baseline != 60 {
		t.Fatalf("far: x=%v base=%v", x, baseline)
	}
	plain := &plusStringFormat{align: 0, lineAlign: 0}
	x, baseline, _ = plusTextOrigin("AB", font, &layout, plain, 10)
	if x != 10 || baseline != 30 {
		t.Fatalf("default: x=%v base=%v", x, baseline)
	}
}

func TestPlusGlyphCellsAndSampleImage(t *testing.T) {
	cells := 0
	plusGlyphCells("A", 0, 10, 7, func(x0, y0, x1, y1 float64) {
		if x1 <= x0 || y1 <= y0 {
			t.Fatalf("invalid cell %v,%v,%v,%v", x0, y0, x1, y1)
		}
		cells++
	})
	if cells == 0 {
		t.Fatal("expected glyph cells for 'A'")
	}
	// Tiny fh clamps cellW to 1.
	tiny := 0
	plusGlyphCells("I", 0, 10, 2, func(x0, y0, x1, y1 float64) {
		if x1-x0 != 1 {
			t.Fatalf("tiny cell width = %v, want 1", x1-x0)
		}
		tiny++
	})
	if tiny == 0 {
		t.Fatal("expected tiny glyph cells")
	}

	empty := image.NewRGBA(image.Rect(0, 0, 0, 0))
	clampCol := color.RGBA{R: 99, A: 255}
	if got := samplePlusImage(empty, 0, 0, 0, clampCol); got != clampCol {
		t.Fatalf("empty image: %#v", got)
	}

	img := image.NewRGBA(image.Rect(2, 3, 4, 5))
	img.SetRGBA(2, 3, color.RGBA{R: 1, A: 255})
	img.SetRGBA(3, 3, color.RGBA{R: 3, A: 255})
	img.SetRGBA(2, 4, color.RGBA{R: 4, A: 255})
	img.SetRGBA(3, 4, color.RGBA{R: 2, A: 255})
	// Clamp mode in range.
	if got := samplePlusImage(img, 2, 3, 4, clampCol); got.R != 1 {
		t.Fatalf("clamp in range: %#v", got)
	}
	// Clamp mode out of range.
	if got := samplePlusImage(img, 0, 0, 4, clampCol); got != clampCol {
		t.Fatalf("clamp out of range: %#v", got)
	}
	// Wrap mode.
	if got := samplePlusImage(img, 2, 3, 0, clampCol); got.R != 1 {
		t.Fatalf("wrap in range: %#v", got)
	}
	if got := samplePlusImage(img, 0, 0, 0, clampCol); got.R != 4 {
		t.Fatalf("wrap negative: %#v", got)
	}
}
