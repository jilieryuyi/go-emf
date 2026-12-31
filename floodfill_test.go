package emf

import (
	"errors"
	"image"
	"image/color"
	"math"
	"math/rand"
	"testing"
)

var (
	ffRed   = color.RGBA{200, 30, 40, 255}
	ffGreen = color.RGBA{30, 180, 60, 255}
	ffBlue  = color.RGBA{20, 40, 200, 255}
	ffWhite = color.RGBA{255, 255, 255, 255}
	ffBlack = color.RGBA{0, 0, 0, 255}
	ffPaint = color.RGBA{240, 210, 20, 255}
)

var ffSymbols = map[byte]color.RGBA{
	'R': ffRed,
	'G': ffGreen,
	'B': ffBlue,
	'W': ffWhite,
	'K': ffBlack,
	'P': ffPaint,
}

func ffGrid(t *testing.T, rows ...string) [][]color.RGBA {
	t.Helper()
	if len(rows) == 0 || len(rows[0]) == 0 {
		t.Fatal("empty flood grid")
	}
	out := make([][]color.RGBA, len(rows))
	for y, row := range rows {
		if len(row) != len(rows[0]) {
			t.Fatalf("row %d has width %d, want %d", y, len(row), len(rows[0]))
		}
		out[y] = make([]color.RGBA, len(row))
		for x := 0; x < len(row); x++ {
			c, ok := ffSymbols[row[x]]
			if !ok {
				t.Fatalf("unknown grid symbol %q", row[x])
			}
			out[y][x] = c
		}
	}
	return out
}

func ffNew(t *testing.T, rows [][]color.RGBA) (*RasterDevice, *EMF) {
	t.Helper()
	dev, e := newRasterHarness(len(rows[0]), len(rows))
	dev.img = image.NewRGBA(image.Rect(0, 0, len(rows[0]), len(rows)))
	for y, row := range rows {
		for x, c := range row {
			dev.img.SetRGBA(x, y, c)
		}
	}
	return dev, e
}

func ffExpect(t *testing.T, img *image.RGBA, want [][]color.RGBA) {
	t.Helper()
	if img == nil {
		t.Fatal("nil raster image")
	}
	if b := img.Bounds(); b != image.Rect(0, 0, len(want[0]), len(want)) {
		t.Fatalf("image bounds=%v, want %dx%d", b, len(want[0]), len(want))
	}
	for y := range want {
		for x := range want[y] {
			if got := img.RGBAAt(x, y); got != want[y][x] {
				t.Errorf("pixel (%d,%d)=%v, want %v", x, y, got, want[y][x])
			}
		}
	}
}

func ffRef(c color.RGBA) ColorRef {
	return ColorRef{c.R, c.G, c.B, 0}
}

func ffSolid(c color.RGBA) *brushObj { return rasterSolidBrush(ffRef(c)) }

func ffNormalizeTransparent(c color.RGBA) color.RGBA {
	if c.A == 0 {
		c.A = 255
	}
	return c
}

func ffAreaRGBA(c ColorRef) color.RGBA {
	return color.RGBA{R: c.Red, G: c.Green, B: c.Blue, A: 255}
}

func ffMatch(c color.RGBA, area color.RGBA, mode uint32) bool {
	c = ffNormalizeTransparent(c)
	if mode == FLOODFILLSURFACE {
		return c == area
	}
	return c != area
}

func ffExpectedROP(rop uint32, brush, dest color.RGBA) color.RGBA {
	switch rop {
	case 0, R2_COPYPEN:
		return color.RGBA{R: brush.R, G: brush.G, B: brush.B, A: 255}
	case R2_XORPEN:
		return color.RGBA{R: brush.R ^ dest.R, G: brush.G ^ dest.G, B: brush.B ^ dest.B, A: 255}
	case R2_BLACK:
		return color.RGBA{A: 255}
	case R2_WHITE:
		return ffWhite
	case R2_NOP:
		return dest
	case R2_NOT:
		return color.RGBA{R: 255 - dest.R, G: 255 - dest.G, B: 255 - dest.B, A: dest.A}
	case R2_NOTCOPYPEN:
		return color.RGBA{R: 255 - brush.R, G: 255 - brush.G, B: 255 - brush.B, A: 255}
	default:
		panic("unexpected ROP in reference")
	}
}

// ffReference is a queue-based four-neighbor flood used as an independent
// oracle for span discovery, clipping, and single-pass painting.
func ffReference(initial [][]color.RGBA, start image.Point, area color.RGBA, mode uint32, brush ColorRef, rop uint32, visible func(x, y int) bool) [][]color.RGBA {
	h, w := len(initial), len(initial[0])
	out := make([][]color.RGBA, h)
	for y := range initial {
		out[y] = append([]color.RGBA(nil), initial[y]...)
	}
	inBounds := func(x, y int) bool { return x >= 0 && y >= 0 && x < w && y < h }
	if !inBounds(start.X, start.Y) || (visible != nil && !visible(start.X, start.Y)) {
		return out
	}
	if !ffMatch(initial[start.Y][start.X], area, mode) {
		return out
	}
	type point struct{ x, y int }
	visited := make([][]bool, h)
	for y := range visited {
		visited[y] = make([]bool, w)
	}
	queue := []point{{start.X, start.Y}}
	visited[start.Y][start.X] = true
	for head := 0; head < len(queue); head++ {
		p := queue[head]
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := p.x+d[0], p.y+d[1]
			if !inBounds(nx, ny) || visited[ny][nx] || !ffMatch(initial[ny][nx], area, mode) {
				continue
			}
			visited[ny][nx] = true
			queue = append(queue, point{nx, ny})
		}
	}
	brushRGBA := brush.RGBA()
	for _, p := range queue {
		if visible != nil && !visible(p.x, p.y) {
			continue
		}
		out[p.y][p.x] = ffExpectedROP(rop, brushRGBA, initial[p.y][p.x])
	}
	return out
}

func TestFloodFillPatternTilingAndAlpha(t *testing.T) {
	areaAbsent := ffRef(ffGreen)
	t.Run("pattern tiles from brush origin", func(t *testing.T) {
		for _, org := range []PointL{{0, 0}, {1, 0}, {-1, 1}, {3, -2}} {
			dev, e := ffNew(t, [][]color.RGBA{
				{ffWhite, ffWhite, ffWhite, ffWhite},
				{ffWhite, ffWhite, ffWhite, ffWhite},
				{ffWhite, ffWhite, ffWhite, ffWhite},
				{ffWhite, ffWhite, ffWhite, ffWhite},
			})
			pattern := rasterPattern(ffRed, ffBlue)
			e.dc.brush = pattern
			e.dc.brushOrg = org
			e.dc.rop2 = R2_COPYPEN
			dev.floodFill(PointL{0, 0}, areaAbsent, FLOODFILLBORDER)
			for y := 0; y < 4; y++ {
				for x := 0; x < 4; x++ {
					px := ((x-int(org.X))%2 + 2) % 2
					py := ((y-int(org.Y))%2 + 2) % 2
					want := ffBlue
					if px == py {
						want = ffRed
					}
					if got := dev.img.RGBAAt(x, y); got != want {
						t.Errorf("origin=%v pixel(%d,%d)=%v, want %v", org, x, y, got, want)
					}
				}
			}
			if e.dc.brush != pattern || e.dc.brushOrg != org || e.dc.rop2 != R2_COPYPEN {
				t.Fatalf("flood changed brush state: brush=%p org=%v rop=%#x", e.dc.brush, e.dc.brushOrg, e.dc.rop2)
			}
		}
	})
	t.Run("transparent pattern pixels keep zero alpha under COPY", func(t *testing.T) {
		dev, e := ffNew(t, [][]color.RGBA{
			{ffBlue, ffBlue},
			{ffBlue, ffBlue},
		})
		e.dc.brush = rasterPattern(color.RGBA{}, ffWhite)
		dev.floodFill(PointL{0, 0}, areaAbsent, FLOODFILLBORDER)
		// setPixel would turn alpha 0 opaque; flood COPY preserves the pattern.
		ffExpect(t, dev.img, [][]color.RGBA{
			{{}, ffWhite},
			{ffWhite, {}},
		})
	})
	t.Run("translucent pattern pixels are not forced opaque under COPY", func(t *testing.T) {
		dev, e := ffNew(t, [][]color.RGBA{
			{ffBlue, ffBlue},
			{ffBlue, ffBlue},
		})
		e.dc.brush = rasterPattern(color.RGBA{200, 100, 50, 128}, ffWhite)
		dev.floodFill(PointL{0, 0}, areaAbsent, FLOODFILLBORDER)
		fg := dev.img.RGBAAt(0, 0)
		if fg.A != 128 || fg.R != 200 || fg.G != 100 || fg.B != 50 {
			t.Fatalf("translucent pattern pixel=%v, want {200 100 50 128}", fg)
		}
		if got := dev.img.RGBAAt(1, 0); got != ffWhite {
			t.Fatalf("opaque pattern pixel=%v, want white", got)
		}
	})
	t.Run("pattern presence wins over null or hollow style", func(t *testing.T) {
		for _, style := range []uint32{BS_NULL, BS_HOLLOW} {
			dev, e := ffNew(t, [][]color.RGBA{
				{ffBlue, ffBlue},
				{ffBlue, ffBlue},
			})
			pattern := rasterPattern(ffRed, ffWhite)
			pattern.brush.Style = style
			pattern.brush.Color = ColorRef{}
			e.dc.brush = pattern
			dev.floodFill(PointL{0, 0}, areaAbsent, FLOODFILLBORDER)
			ffExpect(t, dev.img, [][]color.RGBA{
				{ffRed, ffWhite},
				{ffWhite, ffRed},
			})
		}
	})
}

func TestFloodFillNullBrushDoesNotPaint(t *testing.T) {
	white := ffGrid(t,
		"WWW",
		"WWW",
		"WWW",
	)
	for name, brush := range map[string]*brushObj{
		"nil":     nil,
		"BS_NULL": {brush: LogBrush{Style: BS_NULL, Color: ffRef(ffRed)}},
		"hollow":  {brush: LogBrush{Style: BS_HOLLOW, Color: ffRef(ffRed)}},
	} {
		t.Run(name, func(t *testing.T) {
			dev, e := ffNew(t, white)
			e.dc.brush = brush
			e.dc.rop2 = R2_XORPEN
			dev.floodFill(PointL{1, 1}, ffRef(ffGreen), FLOODFILLBORDER)
			ffExpect(t, dev.img, white)
		})
	}
}

func TestFloodFillROPAndSnapshotSinglePass(t *testing.T) {
	initial := [][]color.RGBA{
		{ffRed, ffGreen, ffBlue},
		{ffWhite, {}, ffBlack},
	}
	areaAbsent := ffRef(ffPaint)
	brushRGB := color.RGBA{15, 240, 51, 255}
	brushRef := ColorRef{15, 240, 51, 0}
	for _, rop := range []uint32{R2_COPYPEN, 0, R2_XORPEN, R2_BLACK, R2_WHITE, R2_NOP, R2_NOT, R2_NOTCOPYPEN} {
		dev, e := ffNew(t, initial)
		brush := rasterSolidBrush(brushRef)
		e.dc.brush = brush
		e.dc.brushOrg = PointL{4, -3}
		e.dc.rop2 = rop
		dev.floodFill(PointL{1, 0}, areaAbsent, FLOODFILLBORDER)
		want := make([][]color.RGBA, len(initial))
		for y := range initial {
			want[y] = make([]color.RGBA, len(initial[y]))
			for x, c := range initial[y] {
				want[y][x] = ffExpectedROP(rop, brushRGB, c)
			}
		}
		for y := range want {
			for x := range want[y] {
				if got := dev.img.RGBAAt(x, y); got != want[y][x] {
					t.Errorf("rop=%#x pixel(%d,%d)=%v, want %v", rop, x, y, got, want[y][x])
				}
			}
		}
		if e.dc.brush != brush || e.dc.rop2 != rop || e.dc.brushOrg != (PointL{4, -3}) {
			t.Errorf("rop=%#x flood mutated DC brush/rop/origin", rop)
		}
	}

	// Under XOR, set brush = C xor A so every painted region pixel becomes the
	// boundary color A. Discovery uses the pre-fill image: painting must not
	// stop at newly area-colored pixels (which would leave a black pixel), and
	// no pixel may be visited twice (a second XOR would give C again).
	barrier := ffGreen
	regionColor := ffRed
	brushRGB = color.RGBA{regionColor.R ^ barrier.R, regionColor.G ^ barrier.G, regionColor.B ^ barrier.B, 255}
	dev, e := ffNew(t, [][]color.RGBA{{regionColor, regionColor, barrier, regionColor, barrier}})
	e.dc.brush = rasterSolidBrush(ColorRef{brushRGB.R, brushRGB.G, brushRGB.B, 0})
	e.dc.rop2 = R2_XORPEN
	dev.floodFill(PointL{0, 0}, ffRef(barrier), FLOODFILLBORDER)
	ffExpect(t, dev.img, [][]color.RGBA{{barrier, barrier, barrier, regionColor, barrier}})
}

func TestFloodFillTransparentAndTranslucentMatching(t *testing.T) {
	black := ColorRef{0, 0, 0, 0xff} // Reserved is ignored for matching
	paint := ffSolid(ffRed)

	t.Run("transparent pixels match opaque area color", func(t *testing.T) {
		initial := [][]color.RGBA{
			{{}, ffWhite, {}},
			{ffWhite, {}, ffWhite},
		}
		dev, e := ffNew(t, initial)
		e.dc.brush = paint
		dev.floodFill(PointL{0, 0}, black, FLOODFILLSURFACE)
		// Transparent (0,0)-(1,1) touch only diagonally; alpha 0 is compared
		// as opaque black for matching, and the filled result is opaque red.
		ffExpect(t, dev.img, [][]color.RGBA{
			{ffRed, ffWhite, {}},
			{ffWhite, {}, ffWhite},
		})
		// BORDER with black area: transparent pixels normalize to black and
		// therefore equal the area (not fillable). Starting at white (1,0)
		// reaches only (0,1), since the remaining white pixels touch it
		// only diagonally.
		dev2, e2 := ffNew(t, initial)
		e2.dc.brush = paint
		dev2.floodFill(PointL{1, 0}, black, FLOODFILLBORDER)
		ffExpect(t, dev2.img, [][]color.RGBA{
			{{}, ffRed, {}},
			{ffWhite, {}, ffWhite},
		})
	})

	t.Run("semi-transparent pixels do not equal opaque area color", func(t *testing.T) {
		dev, e := ffNew(t, [][]color.RGBA{
			{ffBlack, ffBlack, ffBlack},
		})
		semi := color.RGBA{ffBlack.R, ffBlack.G, ffBlack.B, 128}
		dev.img.SetRGBA(1, 0, semi)
		original := dev.img.RGBAAt(1, 0)
		if original.A != 128 {
			t.Fatalf("fixture alpha=%d, want 128", original.A)
		}
		e.dc.brush = paint
		// SURFACE with opaque black does not match the semi-transparent pixel.
		dev.floodFill(PointL{1, 0}, black, FLOODFILLSURFACE)
		if got := dev.img.RGBAAt(1, 0); got != original {
			t.Fatalf("SURFACE treated semi-transparent pixel as area color: got %v", got)
		}
		// BORDER selects the semi-transparent pixel alone; opaque black
		// neighbors are the boundary and stay unchanged.
		dev.floodFill(PointL{1, 0}, black, FLOODFILLBORDER)
		ffExpect(t, dev.img, [][]color.RGBA{{ffBlack, ffRed, ffBlack}})
	})
}

func TestFloodFillMatchesReferenceBFS(t *testing.T) {
	palette := []color.RGBA{ffRed, ffGreen, ffBlue, ffWhite, ffBlack, {}}
	ropChoices := []uint32{R2_COPYPEN, 0, R2_XORPEN, R2_BLACK, R2_WHITE, R2_NOP, R2_NOT, R2_NOTCOPYPEN}
	rng := rand.New(rand.NewSource(0x5eedf100d))
	for iter := 0; iter < 800; iter++ {
		w, h := 1+rng.Intn(9), 1+rng.Intn(8)
		initial := make([][]color.RGBA, h)
		for y := 0; y < h; y++ {
			initial[y] = make([]color.RGBA, w)
			for x := 0; x < w; x++ {
				initial[y][x] = palette[rng.Intn(len(palette))]
			}
		}
		var clipRects []RectL
		visible := func(x, y int) bool { return true }
		switch rng.Intn(4) {
		case 1, 2:
			x0, y0 := rng.Intn(w+1), rng.Intn(h+1)
			x1, y1 := x0+rng.Intn(w-x0+1), y0+rng.Intn(h-y0+1)
			clipRects = append(clipRects, RectL{int32(x0), int32(y0), int32(x1), int32(y1)})
			if rng.Intn(2) == 0 {
				// A second window with hidden pixels between the windows.
				x2, y2 := rng.Intn(w+1), rng.Intn(h+1)
				x3, y3 := x2+rng.Intn(w-x2+1), y2+rng.Intn(h-y2+1)
				clipRects = append(clipRects, RectL{int32(x2), int32(y2), int32(x3), int32(y3)})
			}
		case 3:
			// May be inverted, empty, or partly outside the image.
			clipRects = append(clipRects, RectL{
				int32(rng.Intn(w+3) - 1), int32(rng.Intn(h+3) - 1),
				int32(rng.Intn(w+3) - 1), int32(rng.Intn(h+3) - 1),
			})
		}
		if len(clipRects) > 0 {
			rects := clipRects
			visible = func(x, y int) bool {
				for _, r := range rects {
					// Existing Raster clip normalization swaps inverted
					// rectangle edges rather than discarding the window.
					left, right := r.Left, r.Right
					if left > right {
						left, right = right, left
					}
					top, bottom := r.Top, r.Bottom
					if top > bottom {
						top, bottom = bottom, top
					}
					if left < right && top < bottom &&
						int32(x) >= left && int32(x) < right && int32(y) >= top && int32(y) < bottom {
						return true
					}
				}
				return false
			}
		}
		start := image.Pt(rng.Intn(w+2)-1, rng.Intn(h+2)-1)
		area := palette[rng.Intn(len(palette))]
		areaColor := ffRef(area)
		if rng.Intn(3) == 0 {
			// Random colors are sometimes absent from the image.
			areaColor = ColorRef{uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256))}
		}
		areaRGBA := ffAreaRGBA(areaColor)
		mode := uint32(rng.Intn(2))
		brushRGBA := palette[rng.Intn(len(palette))]
		brushColor := ffRef(brushRGBA)
		rop := ropChoices[rng.Intn(len(ropChoices))]
		dev, e := ffNew(t, initial)
		e.dc.brush = ffSolid(brushColor.RGBA())
		e.dc.rop2 = rop
		if len(clipRects) > 0 {
			e.dc.clip = &regionObj{rects: clipRects}
		}
		dev.floodFill(PointL{int32(start.X), int32(start.Y)}, areaColor, mode)
		want := ffReference(initial, start, areaRGBA, mode, brushColor, rop, visible)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if got := dev.img.RGBAAt(x, y); got != want[y][x] {
					t.Fatalf("iter=%d size=%dx%d start=%v area=%+v mode=%d brush=%+v rop=%#x clip=%v: pixel(%d,%d)=%v want %v",
						iter, w, h, start, areaColor, mode, brushColor, rop, clipRects, x, y, got, want[y][x])
				}
			}
		}
	}
}

func TestFloodFillClipMasksWritesAndDiscovery(t *testing.T) {
	paintRed := ffSolid(ffRed)
	paintBlue := ffSolid(ffBlue)

	t.Run("hidden start does nothing; visible start writes only visible pixels", func(t *testing.T) {
		white := ffGrid(t,
			"WWWW",
			"WWWW",
			"WWWW",
			"WWWW",
		)
		dev, e := ffNew(t, white)
		e.dc.brush = paintBlue
		e.dc.clip = &regionObj{rects: []RectL{{1, 1, 3, 3}}}
		// ffRed is absent: in BORDER mode every white pixel belongs to the region.
		dev.floodFill(PointL{0, 0}, ffRef(ffRed), FLOODFILLBORDER)
		ffExpect(t, dev.img, white)

		dev.floodFill(PointL{1, 1}, ffRef(ffRed), FLOODFILLBORDER)
		ffExpect(t, dev.img, ffGrid(t,
			"WWWW",
			"WBBW",
			"WBBW",
			"WWWW",
		))
	})
	t.Run("hidden matching pixel still acts as border barrier", func(t *testing.T) {
		dev, e := ffNew(t, ffGrid(t, "BBGBB"))
		e.dc.brush = paintRed
		e.dc.clip = &regionObj{rects: []RectL{{0, 0, 1, 1}, {3, 0, 5, 1}}}
		dev.floodFill(PointL{0, 0}, ffRef(ffGreen), FLOODFILLBORDER)
		// (2,0) is hidden but remains a green boundary, and the hidden
		// pixel (1,0) is not written. The visible blue island at x=3..4 is
		// not connected and must remain untouched.
		ffExpect(t, dev.img, ffGrid(t, "RBGBB"))
	})
	t.Run("hidden matching pixels connect visible surface regions", func(t *testing.T) {
		dev, e := ffNew(t, ffGrid(t, "BBBBB"))
		e.dc.brush = paintRed
		e.dc.clip = &regionObj{rects: []RectL{{0, 0, 1, 1}, {3, 0, 5, 1}}}
		dev.floodFill(PointL{0, 0}, ffRef(ffBlue), FLOODFILLSURFACE)
		// Discovery uses the pre-fill image and ignores the clip: the hidden
		// blue pixels at x=1..2 bridge both visible windows, but only x=0
		// and x=3..4 are written.
		ffExpect(t, dev.img, ffGrid(t, "RBBRR"))
	})
	t.Run("empty or outside clip rejects every start", func(t *testing.T) {
		white := ffGrid(t, "WW", "WW")
		for _, clip := range []*regionObj{{}, {rects: []RectL{{10, 10, 12, 12}}}} {
			dev, e := ffNew(t, white)
			e.dc.brush = paintBlue
			e.dc.clip = clip
			dev.floodFill(PointL{0, 0}, ffRef(ffRed), FLOODFILLBORDER)
			ffExpect(t, dev.img, white)
		}
	})
	t.Run("clip rectangles are transformed to device space", func(t *testing.T) {
		white := ffGrid(t,
			"WWWWWW",
			"WWWWWW",
			"WWWWWW",
			"WWWWWW",
		)
		dev, e := ffNew(t, white)
		e.dc.brush = paintBlue
		e.dc.world = XForm{M11: 0.5, M22: 0.5}
		e.dc.hasWorld = true
		// Logical rect (2,2)-(6,6) covers device pixels x,y in [1,3).
		e.dc.clip = &regionObj{rects: []RectL{{2, 2, 6, 6}}}
		// Logical (0,0) maps to device (0,0), outside the clip.
		dev.floodFill(PointL{0, 0}, ffRef(ffRed), FLOODFILLBORDER)
		ffExpect(t, dev.img, white)
		// Logical (2,2) maps to device (1,1), inside the clipped square.
		dev.floodFill(PointL{2, 2}, ffRef(ffRed), FLOODFILLBORDER)
		ffExpect(t, dev.img, ffGrid(t,
			"WWWWWW",
			"WBBWWW",
			"WBBWWW",
			"WWWWWW",
		))
	})
}

func TestFloodFillBorderAndSurfaceRegions(t *testing.T) {
	// A closed, multicolored interior with a barrier island. The brush color
	// differs from both the area color and the original pixels.
	room := ffGrid(t,
		"BBBBB",
		"BRRGB",
		"BRBGB",
		"BGRRB",
		"BBBBB",
	)
	t.Run("border fills connected non-boundary interior", func(t *testing.T) {
		dev, e := ffNew(t, room)
		brush := ffSolid(ffPaint)
		e.dc.brush = brush
		dev.floodFill(PointL{1, 1}, ffRef(ffBlue), FLOODFILLBORDER)
		ffExpect(t, dev.img, ffGrid(t,
			"BBBBB",
			"BPPPB",
			"BPBPB",
			"BPPPB",
			"BBBBB",
		))
		if e.dc.brush != brush || e.dc.rop2 != R2_COPYPEN || e.dc.brushOrg != (PointL{}) {
			t.Fatalf("flood mutated DC: brush=%p rop=%#x origin=%v", e.dc.brush, e.dc.rop2, e.dc.brushOrg)
		}
	})
	t.Run("surface fills only the start's color component", func(t *testing.T) {
		dev, e := ffNew(t, room)
		e.dc.brush = ffSolid(ffPaint)
		dev.floodFill(PointL{1, 1}, ffRef(ffRed), FLOODFILLSURFACE)
		// (1,1),(2,1),(1,2) are connected. The red cells (2,3),(3,3) are
		// separated by the blue barriers and the green cell at (3,2).
		ffExpect(t, dev.img, ffGrid(t,
			"BBBBB",
			"BPPGB",
			"BPBGB",
			"BGRRB",
			"BBBBB",
		))
	})
	t.Run("start on boundary color is not fillable in border mode", func(t *testing.T) {
		dev, e := ffNew(t, room)
		e.dc.brush = ffSolid(ffPaint)
		dev.floodFill(PointL{2, 2}, ffRef(ffBlue), FLOODFILLBORDER)
		ffExpect(t, dev.img, room)
	})
	t.Run("start color mismatch is rejected in surface mode", func(t *testing.T) {
		dev, e := ffNew(t, room)
		e.dc.brush = ffSolid(ffPaint)
		dev.floodFill(PointL{2, 2}, ffRef(ffRed), FLOODFILLSURFACE)
		ffExpect(t, dev.img, room)
	})
	t.Run("diagonal contact is not connectivity", func(t *testing.T) {
		dev, e := ffNew(t, ffGrid(t,
			"RRW",
			"WRW",
			"WWR",
		))
		e.dc.brush = ffSolid(ffPaint)
		dev.floodFill(PointL{0, 0}, ffRef(ffRed), FLOODFILLSURFACE)
		ffExpect(t, dev.img, ffGrid(t,
			"PPW",
			"WPW",
			"WWR",
		))
	})
	t.Run("diagonal boundary keeps border region components separate", func(t *testing.T) {
		// The four-connected non-blue cells form an upper-right and a
		// lower-left component around the anti-diagonal blue barrier.
		dev, e := ffNew(t, ffGrid(t,
			"BRG",
			"RBR",
			"GRB",
		))
		e.dc.brush = ffSolid(ffPaint)
		dev.floodFill(PointL{0, 1}, ffRef(ffBlue), FLOODFILLBORDER)
		ffExpect(t, dev.img, ffGrid(t,
			"BRG",
			"PBR",
			"PPB",
		))
	})
	t.Run("open boundary leaks to the connected exterior", func(t *testing.T) {
		dev, e := ffNew(t, ffGrid(t,
			"WWWWWWWWW",
			"WWWWWWWWW",
			"WWBBBBBWW",
			"WWBRRRBWW",
			"WWBRGRWWW",
			"WWBRRRBWW",
			"WWBBBBBWW",
			"WWWWWWWWW",
			"WWWWWWWWW",
		))
		e.dc.brush = ffSolid(ffPaint)
		dev.floodFill(PointL{3, 3}, ffRef(ffBlue), FLOODFILLBORDER)
		// The opening at (6,4) connects the interior to the white exterior.
		ffExpect(t, dev.img, ffGrid(t,
			"PPPPPPPPP",
			"PPPPPPPPP",
			"PPBBBBBPP",
			"PPBPPPBPP",
			"PPBPPPPPP",
			"PPBPPPBPP",
			"PPBBBBBPP",
			"PPPPPPPPP",
			"PPPPPPPPP",
		))
	})
	t.Run("absent area color floods every connected pixel", func(t *testing.T) {
		dev, e := ffNew(t, ffGrid(t,
			"RGW",
			"KBG",
		))
		e.dc.brush = ffSolid(ffPaint)
		// ffPaint does not occur in the image, so no pixel equals the area color.
		dev.floodFill(PointL{2, 1}, ffRef(ffPaint), FLOODFILLBORDER)
		ffExpect(t, dev.img, ffGrid(t, "PPP", "PPP"))
	})
	t.Run("single pixel image", func(t *testing.T) {
		for _, tc := range []struct {
			mode uint32
			area color.RGBA
			want color.RGBA
		}{
			{FLOODFILLBORDER, ffRed, ffPaint},
			{FLOODFILLSURFACE, ffWhite, ffPaint},
			{FLOODFILLBORDER, ffWhite, ffWhite},
			{FLOODFILLSURFACE, ffRed, ffWhite},
		} {
			dev, e := ffNew(t, ffGrid(t, "W"))
			e.dc.brush = ffSolid(ffPaint)
			dev.floodFill(PointL{0, 0}, ffRef(tc.area), tc.mode)
			ffExpect(t, dev.img, [][]color.RGBA{{tc.want}})
		}
	})
}

func TestFloodFillCoordinateMappingAndGuards(t *testing.T) {
	t.Run("world transform maps and floors logical start", func(t *testing.T) {
		dev, e := ffNew(t, ffGrid(t,
			"RWW",
			"WRW",
			"WWR",
		))
		e.dc.brush = ffSolid(ffBlue)
		e.dc.world = XForm{M11: 0.5, M22: 0.5, Dx: 1.25, Dy: 1.25}
		e.dc.hasWorld = true
		// (1,1) -> (1.75,1.75) -> floor (1,1), not the diagonal red pixel at (2,2).
		dev.floodFill(PointL{1, 1}, ffRef(ffRed), FLOODFILLSURFACE)
		ffExpect(t, dev.img, ffGrid(t,
			"RWW",
			"WBW",
			"WWR",
		))
	})
	t.Run("viewport origin and extent map logical start", func(t *testing.T) {
		want := make([][]color.RGBA, 5)
		for y := range want {
			want[y] = []color.RGBA{ffWhite, ffWhite, ffWhite, ffWhite, ffWhite}
		}
		want[4][4], want[4][3] = ffRed, ffRed
		dev, e := ffNew(t, want)
		e.dc.brush = ffSolid(ffBlue)
		e.dc.windowOrg = PointL{10, 20}
		e.dc.windowExt = SizeL{10, 10}
		e.dc.viewOrg = PointL{0, 0}
		e.dc.viewExt = SizeL{20, 20}
		// (12,22) -> ((12-10)*20/10, (22-20)*20/10) = (4,4).
		// Only the two-pixel red component is filled.
		dev.floodFill(PointL{12, 22}, ffRef(ffRed), FLOODFILLSURFACE)
		want[4][4], want[4][3] = ffBlue, ffBlue
		ffExpect(t, dev.img, want)
	})
	t.Run("out of bounds and negative logical points are ignored", func(t *testing.T) {
		white := ffGrid(t, "WWWW", "WWWW", "WWWW", "WWWW")
		for _, tc := range []struct {
			name  string
			world XForm
			has   bool
			start PointL
		}{
			{"negative x", XForm{}, false, PointL{-1, 0}},
			{"negative y", XForm{}, false, PointL{0, -1}},
			{"right edge", XForm{}, false, PointL{4, 2}},
			{"bottom edge", XForm{}, false, PointL{2, 4}},
			{"far negative", XForm{}, false, PointL{-2147483648, -2147483648}},
			{"far positive", XForm{}, false, PointL{2147483647, 2147483647}},
			{"fractional negative device", XForm{M22: 1, Dx: -0.25}, true, PointL{0, 0}},
			{"far negative device", XForm{M22: 1, Dx: -1.25}, true, PointL{0, 0}},
		} {
			dev, e := ffNew(t, white)
			e.dc.brush = ffSolid(ffBlue)
			e.dc.world, e.dc.hasWorld = tc.world, tc.has
			dev.floodFill(tc.start, ffRef(ffGreen), FLOODFILLBORDER)
			ffExpect(t, dev.img, white)
		}
	})
	t.Run("non-finite transforms are rejected without panic", func(t *testing.T) {
		white := ffGrid(t, "WWW", "WWW", "WWW")
		for _, world := range []XForm{
			{M11: float32(math.NaN()), M22: 1},
			{M11: 1, M22: float32(math.NaN())},
			{M11: 1, M22: 1, Dx: float32(math.Inf(1))},
			{M11: 1, M22: 1, Dy: float32(math.Inf(-1))},
			{M11: float32(math.MaxFloat32), M22: 1, Dx: float32(math.MaxFloat32)},
		} {
			dev, e := ffNew(t, white)
			e.dc.brush = ffSolid(ffBlue)
			e.dc.world = world
			e.dc.hasWorld = true
			dev.floodFill(PointL{int32(2147483647), -2147483648}, ffRef(ffGreen), FLOODFILLBORDER)
			ffExpect(t, dev.img, white)
		}
	})
	t.Run("positive fraction below one floors to pixel zero", func(t *testing.T) {
		dev, e := ffNew(t, ffGrid(t, "WWW", "WWW", "WWW"))
		e.dc.brush = ffSolid(ffBlue)
		e.dc.world = XForm{M11: 1, M22: 1, Dx: 0.75, Dy: 0.75}
		e.dc.hasWorld = true
		// Logical (-1,-1) maps to (-0.25,-0.25), which floors outside the
		// (0,0)-origin image and is rejected.
		dev.floodFill(PointL{-1, -1}, ffRef(ffRed), FLOODFILLBORDER)
		ffExpect(t, dev.img, ffGrid(t, "WWW", "WWW", "WWW"))
		// Logical (0,0) maps to (0.75,0.75), which floors to pixel (0,0).
		dev.floodFill(PointL{0, 0}, ffRef(ffRed), FLOODFILLBORDER)
		ffExpect(t, dev.img, ffGrid(t, "BBB", "BBB", "BBB"))
	})
	t.Run("missing device state does not panic", func(t *testing.T) {
		(&RasterDevice{}).floodFill(PointL{0, 0}, ffRef(ffGreen), FLOODFILLBORDER)
		dev, e := newRasterHarness(3, 3)
		e.dc.brush = ffSolid(ffBlue)
		dev.emf = nil
		dev.floodFill(PointL{0, 0}, ffRef(ffGreen), FLOODFILLBORDER)
		ffExpect(t, dev.img, ffGrid(t, "WWW", "WWW", "WWW"))

		dev, e = newRasterHarness(3, 3)
		e.dc.brush = ffSolid(ffBlue)
		dev.img = nil
		dev.floodFill(PointL{0, 0}, ffRef(ffGreen), FLOODFILLBORDER)
		if dev.img != nil {
			t.Fatal("nil image should stay nil")
		}

		dev, e = newRasterHarness(3, 3)
		e.dc.brush = ffSolid(ffBlue)
		dev.img = image.NewRGBA(image.Rectangle{})
		dev.floodFill(PointL{0, 0}, ffRef(ffGreen), FLOODFILLBORDER)
		if !dev.img.Bounds().Empty() {
			t.Fatalf("empty image got bounds %v", dev.img.Bounds())
		}
	})
}

func TestFloodFillSequentialCallsAndStatePreserved(t *testing.T) {
	dev, e := ffNew(t, ffGrid(t,
		"WWWWW",
		"WWWWW",
		"WWWWW",
	))
	red := ffSolid(ffRed)
	blue := ffSolid(ffBlue)
	e.dc.brush = red
	e.dc.rop2 = R2_COPYPEN
	e.dc.brushOrg = PointL{2, -1}
	adjustment := validColorAdjustment()
	e.dc.colorAdjustment = adjustment
	// ffGreen is absent, so BORDER discovers every connected pixel.
	dev.floodFill(PointL{2, 1}, ffRef(ffGreen), FLOODFILLBORDER)
	allRed := ffGrid(t,
		"RRRRR",
		"RRRRR",
		"RRRRR",
	)
	ffExpect(t, dev.img, allRed)
	checkState := func(stage string, want *brushObj) {
		t.Helper()
		if e.dc.brush != want || e.dc.rop2 != R2_COPYPEN || e.dc.brushOrg != (PointL{2, -1}) || e.dc.colorAdjustment != adjustment {
			t.Fatalf("%s mutated device context: brush=%p rop=%#x origin=%v adjustment=%+v",
				stage, e.dc.brush, e.dc.rop2, e.dc.brushOrg, e.dc.colorAdjustment)
		}
	}
	checkState("first flood", red)

	// The second call observes the image produced by the first call.
	e.dc.brush = blue
	dev.floodFill(PointL{0, 0}, ffRef(ffRed), FLOODFILLSURFACE)
	allBlue := ffGrid(t,
		"BBBBB",
		"BBBBB",
		"BBBBB",
	)
	ffExpect(t, dev.img, allBlue)
	checkState("second flood", blue)

	// All pixels now equal the area color: BORDER start is not fillable.
	dev.floodFill(PointL{1, 1}, ffRef(ffBlue), FLOODFILLBORDER)
	ffExpect(t, dev.img, allBlue)
	checkState("no-op flood", blue)
}

func TestExtFloodFillRasterPlayback(t *testing.T) {
	blue := ffRef(ffBlue)
	white := ffRef(ffWhite)
	// MS-EMF §2.3.5.6: Start(PointL), Color(ColorRef), FloodFillMode.
	floodRecord := func(area ColorRef, start PointL, mode uint32, tail []byte) []byte {
		payload := bCat(bI32(start.X), bI32(start.Y), []byte{area.Red, area.Green, area.Blue, area.Reserved}, bU32(mode))
		return emfRec(EMR_EXTFLOODFILL, append(payload, tail...))
	}
	stream := func(brush, area ColorRef, start PointL, mode uint32, tail []byte) []byte {
		return buildEMF(
			emfRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(1), bU32(BS_SOLID), []byte{brush.Red, brush.Green, brush.Blue, brush.Reserved}, bU32(0))),
			emfRec(EMR_SELECTOBJECT, bU32(1)),
			floodRecord(area, start, mode, tail),
		)
	}
	for _, tc := range []struct {
		name        string
		area        ColorRef
		start       PointL
		mode        uint32
		tail        []byte
		want        [][]color.RGBA
		invalidMode bool
	}{
		// The surface is white; blue area is absent, so BORDER selects it.
		{"border", blue, PointL{1, 1}, FLOODFILLBORDER, nil, ffGrid(t, "BBBB", "BBBB", "BBBB", "BBBB"), false},
		// White area is the surface itself: SURFACE selects the white pixels.
		{"surface", white, PointL{2, 2}, FLOODFILLSURFACE, nil, ffGrid(t, "BBBB", "BBBB", "BBBB", "BBBB"), false},
		// Dispatch accepts a padded/extended record and ignores bytes after mode.
		{"extra payload bytes", blue, PointL{0, 3}, FLOODFILLBORDER, bU32(0xdeadbeef), ffGrid(t, "BBBB", "BBBB", "BBBB", "BBBB"), false},
		// White area in BORDER mode: the white start pixel equals the boundary.
		{"white is boundary", white, PointL{1, 1}, FLOODFILLBORDER, nil, ffGrid(t, "WWWW", "WWWW", "WWWW", "WWWW"), false},
		// Mode 3 is invalid: strict playback reports ErrInvalidEMF, compat
		// records a diagnostic, and neither paints.
		{"invalid mode", white, PointL{0, 0}, 3, nil, ffGrid(t, "WWWW", "WWWW", "WWWW", "WWWW"), true},
	} {
		for _, strict := range []bool{true, false} {
			dev := NewRasterDevice(4, 4)
			opts := ParseOptions{UnsupportedPolicy: UnsupportedIgnored}
			if strict {
				opts.Strict = true
			}
			label := tc.name + " strict=" + map[bool]string{true: "true", false: "false"}[strict]
			e, err := ParseWithOptions(stream(blue, tc.area, tc.start, tc.mode, tc.tail), dev, opts)
			if err != nil {
				t.Fatalf("%s Parse: %v", label, err)
			}
			err = e.Play()
			if tc.invalidMode {
				if strict && !errors.Is(err, ErrInvalidEMF) {
					t.Fatalf("%s err=%v, want ErrInvalidEMF", label, err)
				}
				if !strict && err != nil {
					t.Fatalf("%s err=%v, want nil in compat mode", label, err)
				}
			} else {
				if err != nil {
					t.Fatalf("%s Play: %v", label, err)
				}
				if ds := e.Diagnostics(); len(ds) != 0 {
					t.Fatalf("%s diagnostics=%+v", label, ds)
				}
			}
			img, ok := dev.Image().(*image.RGBA)
			if !ok {
				t.Fatalf("%s backend image type %T", label, dev.Image())
			}
			ffExpect(t, img, tc.want)
		}
	}
}

func TestExtFloodFillRasterPlaybackSurfaceUsesImageColor(t *testing.T) {
	// SURFACE selects existing white pixels even when the current brush is red.
	area := ffRef(ffWhite)
	red := ffRef(ffRed)
	flood := emfRec(EMR_EXTFLOODFILL, bCat(
		bI32(1), bI32(1), []byte{area.Red, area.Green, area.Blue, area.Reserved}, bU32(FLOODFILLSURFACE),
	))
	dev := NewRasterDevice(4, 4)
	e, err := Parse(buildEMF(
		emfRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(1), bU32(BS_SOLID), []byte{red.Red, red.Green, red.Blue, red.Reserved}, bU32(0))),
		emfRec(EMR_SELECTOBJECT, bU32(1)),
		flood,
	), dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Play(); err != nil {
		t.Fatalf("Play: %v", err)
	}
	ffExpect(t, dev.Image().(*image.RGBA), ffGrid(t, "RRRR", "RRRR", "RRRR", "RRRR"))
}

func TestFloodFillSparseLargeCanvasDoesNotRecurse(t *testing.T) {
	// A 1024x1024 canvas checks that discovery is iterative and handles many
	// spans without touching unrelated pixels.
	const size = 1024
	dev, e := newRasterHarness(size, size)
	e.dc.brush = ffSolid(ffRed)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if y == 0 || x == 0 || (x+y) == size-1 {
				dev.img.SetRGBA(x, y, ffBlue)
			}
		}
	}
	dev.floodFill(PointL{1, 1}, ffRef(ffBlue), FLOODFILLBORDER)
	// Only pixels strictly below-left of the blue diagonal are non-blue.
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			blue := y == 0 || x == 0 || (x+y) == size-1
			want := ffRed
			if blue {
				want = ffBlue
			} else if (x + y) > size-1 {
				want = ffWhite
			}
			if got := dev.img.RGBAAt(x, y); got != want {
				t.Fatalf("pixel(%d,%d)=%v, want %v", x, y, got, want)
			}
		}
	}
}

// TestExtFloodFillWireFieldOrder pins the MS-EMF §2.3.5.6 field layout:
// Start (PointL) at offset 8, Color (ColorRef) at offset 16, FloodFillMode
// at offset 20. A regression that swaps Start and Color would either target
// the wrong pixel or treat the wrong area color as the surface.
func TestExtFloodFillWireFieldOrder(t *testing.T) {
	// 6x3 canvas: left half red, right half blue; start (1,1) is red.
	rows := [][]color.RGBA{
		{ffRed, ffRed, ffRed, ffBlue, ffBlue, ffBlue},
		{ffRed, ffRed, ffRed, ffBlue, ffBlue, ffBlue},
		{ffRed, ffRed, ffRed, ffBlue, ffBlue, ffBlue},
	}
	rec := func(start PointL, color ColorRef, mode uint32) []byte {
		return emfRec(EMR_EXTFLOODFILL, bCat(bI32(start.X), bI32(start.Y),
			[]byte{color.Red, color.Green, color.Blue, color.Reserved}, bU32(mode)))
	}
	for _, tc := range []struct {
		name  string
		start PointL
		area  ColorRef
		mode  uint32
		want  [][]color.RGBA
	}{
		{
			// SURFACE of the red start pixel recolors only the red half.
			name: "surface red half", start: PointL{1, 1}, area: ffRef(ffRed), mode: FLOODFILLSURFACE,
			want: [][]color.RGBA{
				{ffGreen, ffGreen, ffGreen, ffBlue, ffBlue, ffBlue},
				{ffGreen, ffGreen, ffGreen, ffBlue, ffBlue, ffBlue},
				{ffGreen, ffGreen, ffGreen, ffBlue, ffBlue, ffBlue},
			},
		},
		{
			// BORDER against the absent green color selects the whole canvas.
			name: "border absent color", start: PointL{4, 1}, area: ffRef(ffGreen), mode: FLOODFILLBORDER,
			want: [][]color.RGBA{
				{ffGreen, ffGreen, ffGreen, ffGreen, ffGreen, ffGreen},
				{ffGreen, ffGreen, ffGreen, ffGreen, ffGreen, ffGreen},
				{ffGreen, ffGreen, ffGreen, ffGreen, ffGreen, ffGreen},
			},
		},
		{
			// BORDER against red: start on the blue half fills only blue pixels.
			name: "border red boundary", start: PointL{4, 1}, area: ffRef(ffRed), mode: FLOODFILLBORDER,
			want: [][]color.RGBA{
				{ffRed, ffRed, ffRed, ffGreen, ffGreen, ffGreen},
				{ffRed, ffRed, ffRed, ffGreen, ffGreen, ffGreen},
				{ffRed, ffRed, ffRed, ffGreen, ffGreen, ffGreen},
			},
		},
	} {
		dev, e := ffNew(t, rows)
		e.dev = dev
		e.dc.brush = ffSolid(ffGreen)
		e.dc.rop2 = R2_COPYPEN
		if err := e.playRecord(EMR_EXTFLOODFILL, rec(tc.start, tc.area, tc.mode)); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if ds := e.Diagnostics(); len(ds) != 0 {
			t.Fatalf("%s diagnostics=%+v", tc.name, ds)
		}
		ffExpect(t, dev.img, tc.want)
	}
}
