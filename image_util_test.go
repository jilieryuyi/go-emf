package emf

import (
	"image"
	"image/color"
	"testing"
)

func TestBlendOverBranches(t *testing.T) {
	// src alpha 255 over opaque destination -> source color, alpha 255.
	r, g, b, a := blendOver(color.RGBA{10, 20, 30, 255}, color.RGBA{200, 200, 200, 255})
	if r != 10 || g != 20 || b != 30 || a != 255 {
		t.Fatalf("opaque over: got %d,%d,%d,%d", r, g, b, a)
	}
	// src alpha 0 -> destination color.
	r, g, b, a = blendOver(color.RGBA{10, 20, 30, 0}, color.RGBA{200, 100, 50, 255})
	if r != 200 || g != 100 || b != 50 || a != 255 {
		t.Fatalf("zero over: got %d,%d,%d,%d", r, g, b, a)
	}
	// mid alpha blend.
	r, g, b, a = blendOver(color.RGBA{255, 0, 0, 128}, color.RGBA{0, 0, 255, 255})
	if a != 255 || r == 0 || b == 0 {
		t.Fatalf("mid blend: got %d,%d,%d,%d", r, g, b, a)
	}
	// destination alpha 0 is treated as opaque (da fallback branch).
	r, g, b, a = blendOver(color.RGBA{100, 100, 100, 128}, color.RGBA{0, 0, 0, 0})
	if a != 255 || r != 50 {
		t.Fatalf("dst alpha 0 fallback: got %d,%d,%d,%d", r, g, b, a)
	}
}

func TestSampleBilinearBranches(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	img.SetRGBA(1, 0, color.RGBA{0, 255, 0, 255})
	img.SetRGBA(0, 1, color.RGBA{0, 0, 255, 255})
	img.SetRGBA(1, 1, color.RGBA{255, 255, 255, 255})

	// Degenerate source rectangle yields opaque white.
	c := sampleBilinear(img, image.Rect(0, 0, 0, 0), 0.5, 0.5)
	if c != (color.RGBA{A: 255}) {
		t.Fatalf("empty src: got %#v", c)
	}
	// Lower clamp branches: u=v=0 samples x0=-1,y0=-1.
	c = sampleBilinear(img, image.Rect(0, 0, 2, 2), 0, 0)
	if c.A != 255 {
		t.Fatalf("u=v=0: got %#v", c)
	}
	// Upper clamp branches: u=v=1 samples x0=1 -> x0+1=2.
	c = sampleBilinear(img, image.Rect(0, 0, 2, 2), 1, 1)
	if c.A != 255 {
		t.Fatalf("u=v=1: got %#v", c)
	}
	// Center samples all four corners.
	c = sampleBilinear(img, image.Rect(0, 0, 2, 2), 0.5, 0.5)
	if c.A != 255 || c.R == 0 || c.G == 0 || c.B == 0 {
		t.Fatalf("center: got %#v", c)
	}
}

func TestToRGBAConvertsAndPassesThrough(t *testing.T) {
	rgba := image.NewRGBA(image.Rect(0, 0, 1, 1))
	rgba.SetRGBA(0, 0, color.RGBA{1, 2, 3, 4})
	if got := toRGBA(rgba); got != rgba {
		t.Fatal("expected *image.RGBA passthrough")
	}
	nrgba := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	nrgba.SetNRGBA(0, 0, color.NRGBA{10, 20, 30, 255})
	nrgba.SetNRGBA(1, 1, color.NRGBA{40, 50, 60, 255})
	got := toRGBA(nrgba)
	if got.Bounds() != nrgba.Bounds() {
		t.Fatalf("bounds = %v, want %v", got.Bounds(), nrgba.Bounds())
	}
	if c := got.RGBAAt(0, 0); c != (color.RGBA{10, 20, 30, 255}) {
		t.Fatalf("pixel (0,0) = %#v", c)
	}
	if c := got.RGBAAt(1, 1); c != (color.RGBA{40, 50, 60, 255}) {
		t.Fatalf("pixel (1,1) = %#v", c)
	}
}

func TestScaleBilinearOverBranches(t *testing.T) {
	dst := image.NewRGBA(image.Rect(0, 0, 4, 4))
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	src.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	src.SetRGBA(1, 0, color.RGBA{255, 0, 0, 255})
	src.SetRGBA(0, 1, color.RGBA{255, 0, 0, 255})
	src.SetRGBA(1, 1, color.RGBA{255, 0, 0, 255})

	// Early returns.
	scaleBilinearOver(nil, image.Rect(0, 0, 1, 1), src, image.Rect(0, 0, 2, 2))
	scaleBilinearOver(dst, image.Rect(0, 0, 1, 1), nil, image.Rect(0, 0, 2, 2))
	scaleBilinearOver(dst, image.Rect(0, 0, 0, 0), src, image.Rect(0, 0, 2, 2))
	scaleBilinearOver(dst, image.Rect(0, 0, 1, 1), src, image.Rect(0, 0, 0, 0))
	// srcRect completely outside the source image.
	scaleBilinearOver(dst, image.Rect(0, 0, 1, 1), src, image.Rect(10, 10, 12, 12))
	// Destination rectangle outside the destination.
	scaleBilinearOver(dst, image.Rect(10, 10, 12, 12), src, image.Rect(0, 0, 2, 2))

	// Opaque source (A==255 direct set path).
	scaleBilinearOver(dst, image.Rect(0, 0, 2, 2), src, image.Rect(0, 0, 2, 2))
	if c := dst.RGBAAt(1, 1); c != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("opaque over pixel = %#v", c)
	}

	// Transparent source (A==0 skip path).
	clear := image.NewRGBA(image.Rect(0, 0, 2, 2))
	scaleBilinearOver(dst, image.Rect(0, 0, 2, 2), clear, image.Rect(0, 0, 2, 2))
	if c := dst.RGBAAt(0, 0); c != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("transparent over changed pixel: %#v", c)
	}

	// Semi-transparent source (blendOver path).
	semi := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			semi.SetRGBA(x, y, color.RGBA{0, 0, 255, 128})
		}
	}
	scaleBilinearOver(dst, image.Rect(0, 0, 2, 2), semi, image.Rect(0, 0, 2, 2))
	if c := dst.RGBAAt(0, 0); c.R == 255 || c.B == 0 {
		t.Fatalf("semi over pixel = %#v, want blended", c)
	}

	// Non-RGBA source exercises toRGBA conversion inside scaleBilinearOver.
	nrgba := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	nrgba.SetNRGBA(0, 0, color.NRGBA{0, 255, 0, 255})
	scaleBilinearOver(dst, image.Rect(0, 0, 1, 1), nrgba, image.Rect(0, 0, 1, 1))
	if c := dst.RGBAAt(0, 0); c != (color.RGBA{0, 255, 0, 255}) {
		t.Fatalf("nrgba over pixel = %#v", c)
	}
}

func TestScaleBilinearCopyBranches(t *testing.T) {
	dst := image.NewRGBA(image.Rect(0, 0, 4, 4))
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	src.SetRGBA(1, 1, color.RGBA{9, 8, 7, 255})

	scaleBilinearCopy(nil, image.Rect(0, 0, 1, 1), src, image.Rect(0, 0, 2, 2))
	scaleBilinearCopy(dst, image.Rect(0, 0, 1, 1), nil, image.Rect(0, 0, 2, 2))
	scaleBilinearCopy(dst, image.Rect(0, 0, 0, 0), src, image.Rect(0, 0, 2, 2))
	scaleBilinearCopy(dst, image.Rect(0, 0, 1, 1), src, image.Rect(0, 0, 0, 0))
	scaleBilinearCopy(dst, image.Rect(0, 0, 1, 1), src, image.Rect(10, 10, 12, 12))
	scaleBilinearCopy(dst, image.Rect(10, 10, 12, 12), src, image.Rect(0, 0, 2, 2))

	scaleBilinearCopy(dst, image.Rect(0, 0, 2, 2), src, image.Rect(0, 0, 2, 2))
	// Bilinear sampling of a 2x2 image into 2x2 picks corners; verify some pixel is non-zero.
	nonZero := false
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			if c := dst.RGBAAt(x, y); c.A != 0 {
				nonZero = true
			}
		}
	}
	if !nonZero {
		t.Fatal("expected bilinear copy to write pixels")
	}
}

func TestTextMetricsAndGlyphs(t *testing.T) {
	ascent, descent := textAscentDescent(0)
	if ascent != 10 || descent != 2 {
		t.Fatalf("fh=0 -> %v/%v", ascent, descent)
	}
	ascent, descent = textAscentDescent(20)
	if ascent != 16 || descent != 4 {
		t.Fatalf("fh=20 -> %v/%v", ascent, descent)
	}
	// Very small font: ascent clamped to 1 and descent clamped to 0.
	ascent, descent = textAscentDescent(0.5)
	if ascent != 1 || descent != 0 {
		t.Fatalf("fh=0.5 -> %v/%v", ascent, descent)
	}

	if g := cellGlyph('A'); g[0] != 0x0E {
		t.Fatalf("cellGlyph('A') = %#v", g)
	}
	if g := cellGlyph('中'); g != ([7]uint8{0x1F, 0x11, 0x11, 0x11, 0x11, 0x11, 0x1F}) {
		t.Fatalf("cellGlyph(CJK) = %#v", g)
	}

	if w := textWidth("AB", 10); w != 12 {
		t.Fatalf("textWidth(AB,10) = %v, want 12", w)
	}
	// tiny font height clamps cellW to 1.
	if w := textWidth("A", 1); w != 1.2 {
		t.Fatalf("textWidth(A,1) = %v, want 1.2", w)
	}
}

func TestDrawStringRGBABranches(t *testing.T) {
	// Nil image early return.
	d := &RasterDevice{}
	drawStringRGBA(d, 0, 10, "A", 10, color.RGBA{R: 255, A: 255})

	// Empty text early return.
	d.img = image.NewRGBA(image.Rect(0, 0, 20, 20))
	drawStringRGBA(d, 0, 10, "", 10, color.RGBA{R: 255, A: 255})
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			if c := d.img.RGBAAt(x, y); c.A != 0 {
				t.Fatalf("empty text drew at (%d,%d): %#v", x, y, c)
			}
		}
	}

	// Normal glyph drawing with large font (cellular > 1).
	d.img = image.NewRGBA(image.Rect(0, 0, 64, 64))
	drawStringRGBA(d, 2, 30, "A", 28, color.RGBA{R: 255, A: 255})
	lit := 0
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if c := d.img.RGBAAt(x, y); c.A != 0 {
				lit++
			}
		}
	}
	if lit == 0 {
		t.Fatal("expected glyph pixels to be drawn")
	}

	// Tiny font height exercises cellW/cellH min-1 clamp.
	d.img = image.NewRGBA(image.Rect(0, 0, 40, 40))
	drawStringRGBA(d, 1, 10, "C", 2, color.RGBA{B: 255, A: 255})
	lit = 0
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			if c := d.img.RGBAAt(x, y); c.A != 0 {
				lit++
			}
		}
	}
	if lit == 0 {
		t.Fatal("expected tiny glyph pixels to be drawn")
	}
}
