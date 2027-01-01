package emf

import (
	"image"
	"image/color"
	"testing"
)

// ffBrushPlayback replays a complete EMR stream through Parse/Play on the
// Raster device so brush creation, DC state records and EXTFLOODFILL wire
// fields are exercised together.
func ffBrushPlayback(t *testing.T, w, h int, recs ...[]byte) *image.RGBA {
	t.Helper()
	_, _, img := crdPlay(t, crdBounds(buildEMF(recs...), int32(w), int32(h)), 1)
	return img
}

func ffFloodRecord(start PointL, area ColorRef, mode uint32) []byte {
	return emfRec(EMR_EXTFLOODFILL, bCat(
		bI32(start.X), bI32(start.Y),
		[]byte{area.Red, area.Green, area.Blue, area.Reserved}, bU32(mode),
	))
}

func ffBrushWithReserved(id, style uint32, c ColorRef, hatch uint32) []byte {
	return emfRec(EMR_CREATEBRUSHINDIRECT, bCat(
		bU32(id), bU32(style), []byte{c.Red, c.Green, c.Blue, c.Reserved}, bU32(hatch),
	))
}

// TestExtFloodFillPlaybackResolvesBrushAndAreaPaletteIndex locks the s9
// behaviour that both the area colour and the painting brush are resolved
// through the DC palette when ColorRef.Reserved is PALETTEINDEX (0x01).
func TestExtFloodFillPlaybackResolvesBrushAndAreaPaletteIndex(t *testing.T) {
	const w, h = 6, 4
	pal := stockDefaultPalette().entries
	surface, paint := pal[9], pal[1]
	if surface == paint || surface == ffWhite {
		t.Fatalf("unexpected default palette entries: surface=%v paint=%v", surface, paint)
	}
	img := ffBrushPlayback(t, w, h,
		crdSolidBrush(1, surface.R, surface.G, surface.B),
		crdSelect(1), hxNullPen(),
		crdRect(RectL{Left: 0, Top: 0, Right: w, Bottom: h}),
		ffBrushWithReserved(2, BS_SOLID, ColorRef{Red: 1, Reserved: 0x01}, 0),
		crdSelect(2),
		ffFloodRecord(PointL{2, 1}, ColorRef{Red: 9, Reserved: 0x01}, FLOODFILLSURFACE),
	)
	want := color.RGBA{R: paint.R, G: paint.G, B: paint.B, A: 255}
	hxCheckPixels(t, "palette-index flood", img, func(x, y int) color.RGBA {
		return want
	})
}

// TestExtFloodFillPlaybackHatchBrushUsesBackgroundColorAndOrigin checks that a
// hatched brush paints foreground/background colours from the DC at paint time,
// honours the brush origin, and leaves pixels outside the discovered region
// untouched.
func TestExtFloodFillPlaybackHatchBrushUsesBackgroundColorAndOrigin(t *testing.T) {
	const w, h = 16, 12
	fg := color.RGBA{R: 16, G: 128, B: 16, A: 255}
	bk := color.RGBA{R: 255, G: 240, B: 160, A: 255}
	const orgX, orgY = 1, 2
	img := ffBrushPlayback(t, w, h,
		crdSolidBrush(1, ffBlue.R, ffBlue.G, ffBlue.B),
		crdSelect(1), hxNullPen(),
		crdRect(RectL{Left: 2, Top: 2, Right: 14, Bottom: 10}),
		hxVisible(bk.R, bk.G, bk.B),
		hxBrush(2, BS_HATCHED, fg.R, fg.G, fg.B, HS_FDIAGONAL),
		hxOrg(orgX, orgY),
		crdSelect(2),
		ffFloodRecord(PointL{3, 3}, ffRef(ffWhite), FLOODFILLBORDER),
	)
	hxCheckPixels(t, "hatch flood", img, func(x, y int) color.RGBA {
		if x < 2 || x >= 14 || y < 2 || y >= 10 {
			return hxWhite
		}
		if hatchMask(HS_FDIAGONAL, modPositive(x-orgX, 8), modPositive(y-orgY, 8)) {
			return fg
		}
		return bk
	})
}

// TestExtFloodFillPlaybackMonoBrushUsesBackgroundAndTextColors locks the
// EMR_CREATEMONOBRUSH colour mapping observed in pattern-fill-*-mono: a set bit
// selects the DC background colour and a clear bit the DC text colour, or
// leaves the destination untouched under BK_TRANSPARENT.
func TestExtFloodFillPlaybackMonoBrushUsesBackgroundAndTextColors(t *testing.T) {
	const w, h = 24, 20
	const orgX, orgY = 2, 5
	bk, text := hxBk, hxText
	setup := func() [][]byte {
		return [][]byte{
			crdSolidBrush(1, ffBlue.R, ffBlue.G, ffBlue.B),
			crdSelect(1), hxNullPen(),
			crdRect(RectL{Left: 2, Top: 2, Right: 22, Bottom: 18}),
			hxVisible(bk.R, bk.G, bk.B),
			hxTextColor(text.R, text.G, text.B),
			hxMonoBrush(3, 8, 8, hxMonoRows, false, 2),
			hxOrg(orgX, orgY),
			crdSelect(3),
		}
	}
	inRect := func(x, y int) bool { return x >= 2 && x < 22 && y >= 2 && y < 18 }

	t.Run("opaque", func(t *testing.T) {
		img := ffBrushPlayback(t, w, h, append(setup(),
			ffFloodRecord(PointL{3, 3}, ffRef(ffWhite), FLOODFILLBORDER),
		)...)
		hxCheckPixels(t, "mono opaque flood", img, func(x, y int) color.RGBA {
			if !inRect(x, y) {
				return hxWhite
			}
			return hxMonoColor(hxMonoRows, bk, text, orgX, orgY, x, y)
		})
	})

	t.Run("transparent", func(t *testing.T) {
		img := ffBrushPlayback(t, w, h, append(setup(),
			crdBkMode(BK_TRANSPARENT),
			ffFloodRecord(PointL{3, 3}, ffRef(ffWhite), FLOODFILLBORDER),
		)...)
		hxCheckPixels(t, "mono transparent flood", img, func(x, y int) color.RGBA {
			if !inRect(x, y) {
				return hxWhite
			}
			if hxMonoAt(hxMonoRows, x-orgX, y-orgY) {
				return bk
			}
			return ffBlue
		})
	})
}
