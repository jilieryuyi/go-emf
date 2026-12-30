package emf

import (
	"image"
	"image/color"
	"testing"
)

// wireGridSeed paints an opaque ground using only wire SETPIXELV records. At
// supersampling the logical points land on a sparse device lattice; gaps stay
// white. The expected image is built from the same logical point colours.
func wireGridSeed(logicalW, logicalH int, scale float64) ([][]byte, *image.RGBA) {
	base := crdColor(198, 90, 51, 255)
	dw, dh := logicalW, logicalH
	if scale > 1 {
		dw, dh = int(float64(dw)*scale), int(float64(dh)*scale)
	}
	want := image.NewRGBA(image.Rect(0, 0, dw, dh))
	crdPaint(want, crdColor(255, 255, 255, 255))
	recs := make([][]byte, 0, logicalW*logicalH)
	for y := 0; y < logicalH; y++ {
		for x := 0; x < logicalW; x++ {
			dx, dy := x, y
			if scale > 1 {
				dx, dy = int(float64(x)*scale), int(float64(y)*scale)
			}
			r := uint8(int(base.R) + dx*7)
			g := uint8(int(base.G) + dy*11)
			b := uint8(int(base.B) + dx*3 + dy*5)
			want.SetRGBA(dx, dy, crdColor(r, g, b, 255))
			recs = append(recs, emfRec(EMR_SETPIXELV, bCat(bI32(int32(x)), bI32(int32(y)), []byte{r, g, b, 0})))
		}
	}
	return recs, want
}

func wireNullBrush(id uint32) []byte {
	return emfRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(id), bU32(BS_NULL), []byte{0, 0, 0, 0}, bU32(0)))
}

// patBlitOracle applies the fallback PATBLT subset to the expected ground.
// box is already the normalized raw rectangle. Only integer logical extents at
// identity mapping are modeled.
func patBlitOracle(dst *image.RGBA, box RectL, rop uint32, kind string, color color.RGBA,
	tile [][][3]byte, org PointL, rop2 uint32, allow func(x, y int) bool) {
	hasBrush := kind == "solid" || kind == "pattern"
	if rop == ropD || !hasBrush && (rop == ropPATINVERT || rop == ropPATCOPY || rop != ropBLACKNESS && rop != ropWHITENESS && rop != ropDSTINVERT) {
		return
	}
	if rop2 == 0 {
		rop2 = R2_COPYPEN
	}
	left, top := int(box.Left), int(box.Top)
	right, bottom := int(box.Right), int(box.Bottom)
	if left < dst.Bounds().Min.X {
		left = dst.Bounds().Min.X
	}
	if top < dst.Bounds().Min.Y {
		top = dst.Bounds().Min.Y
	}
	if right > dst.Bounds().Max.X {
		right = dst.Bounds().Max.X
	}
	if bottom > dst.Bounds().Max.Y {
		bottom = dst.Bounds().Max.Y
	}
	for y := top; y < bottom; y++ {
		for x := left; x < right; x++ {
			ix, iy := x, y
			if allow != nil && !allow(ix, iy) {
				continue
			}
			d := dst.RGBAAt(ix, iy)
			switch rop {
			case ropBLACKNESS:
				dst.SetRGBA(ix, iy, crdColor(0, 0, 0, 255))
			case ropWHITENESS:
				dst.SetRGBA(ix, iy, crdColor(255, 255, 255, 255))
			case ropDSTINVERT:
				dst.SetRGBA(ix, iy, crdColor(255-d.R, 255-d.G, 255-d.B, d.A))
			case ropPATINVERT:
				// This ROP3 spelling samples LogBrush.Color only, never the
				// pattern bitmap. The pattern wire path stores a zero colour.
				c := color
				if kind == "pattern" {
					c = crdColor(0, 0, 0, 0)
				}
				dst.SetRGBA(ix, iy, crdColor(d.R^c.R, d.G^c.G, d.B^c.B, d.A))
			default:
				// PATCOPY and unrecognised ROP3 values fall through to the
				// selected brush and the current ROP2, including DIB tiling.
				if kind == "pattern" {
					rows := len(tile)
					cols := len(tile[0])
					u := ((ix-int(org.X))%cols + cols) % cols
					v := ((iy-int(org.Y))%rows + rows) % rows
					c := tile[v][u]
					t := crdColor(c[0], c[1], c[2], 255)
					if rop2 == R2_COPYPEN {
						dst.SetRGBA(ix, iy, t)
					} else {
						dst.SetRGBA(ix, iy, crdRop2Oracle(rop2, t, d))
					}
				} else if rop2 == R2_COPYPEN {
					dst.SetRGBA(ix, iy, crdColor(color.R, color.G, color.B, 255))
				} else {
					dst.SetRGBA(ix, iy, crdRop2Oracle(rop2, color, d))
				}
			}
		}
	}
}

func TestClipRasterDIRECTWirePATBLT(t *testing.T) {
	const w, h = 24, 18
	clip := RectL{4, 3, 15, 14}
	inClip := func(x, y int) bool {
		return float64(x)+0.5 >= float64(clip.Left) && float64(x)+0.5 < float64(clip.Right) &&
			float64(y)+0.5 >= float64(clip.Top) && float64(y)+0.5 < float64(clip.Bottom)
	}
	tile := [][][3]byte{
		{{17, 227, 117}, {39, 43, 173}, {227, 13, 61}},
		{{111, 37, 209}, {63, 173, 19}, {29, 117, 211}},
	}
	solid := crdColor(67, 181, 211, 255)
	org := PointL{X: -2, Y: 3}
	for _, tc := range []struct {
		name            string
		kind            string
		rop             uint32
		rop2            uint32
		x, y, cx, cy    int32
		clipped         bool
		useOrg          bool
		overlayAfterSel bool
	}{
		{"solid patcopy clipped", "solid", ropPATCOPY, R2_COPYPEN, 16, 12, -14, -10, true, false, false},
		{"solid patcopy negative origin", "solid", ropPATCOPY, 0, 5, 4, 12, 9, true, false, false},
		{"solid patcopy outside", "solid", ropPATCOPY, R2_COPYPEN, -20, -9, 12, 8, false, false, false},
		{"solid whiteness ignores rop2", "solid", ropWHITENESS, R2_XORPEN, 10, 6, 20, 20, true, false, false},
		{"solid blackness clipped", "solid", ropBLACKNESS, R2_NOP, 1, -2, 22, 8, true, false, false},
		{"solid dstinvert clipped", "solid", ropDSTINVERT, R2_BLACK, 8, 8, -18, 14, true, false, false},
		{"solid patinvert clipped", "solid", ropPATINVERT, R2_WHITE, 6, 2, 12, 10, true, true, false},
		{"solid ropD noop", "solid", ropD, R2_XORPEN, 0, 0, 30, 30, false, false, false},
		{"solid unknown rop uses COPY", "solid", 0x00112233, R2_COPYPEN, 10, 5, 4, 7, false, false, false},
		{"solid patcopy follows XOR rop2", "solid", ropPATCOPY, R2_XORPEN, 12, 11, -11, -8, true, false, false},
		{"solid patcopy follows NOT rop2", "solid", ropPATCOPY, R2_NOT, 10, 5, 4, 7, false, false, false},
		{"solid patcopy follows MASKPEN rop2", "solid", ropPATCOPY, R2_MASKPEN, 0, 0, 24, 18, true, false, false},
		{"solid unknown rop follows NOTCOPYPEN", "solid", 0x00112233, R2_NOTCOPYPEN, 7, 6, 14, 7, true, false, false},
		{"solid zero width skips black", "solid", ropBLACKNESS, R2_COPYPEN, 6, 6, 0, 9, false, false, false},
		{"solid zero height skips invert", "solid", ropDSTINVERT, R2_COPYPEN, 6, 6, 9, 0, false, false, false},
		{"solid huge extent clipped", "solid", ropPATCOPY, R2_COPYPEN, 4, 5, 0x7FFFF000, 0x7FFFF000, true, false, false},
		{"null patcopy guard", "null", ropPATCOPY, R2_COPYPEN, 0, 0, 24, 18, false, false, false},
		{"null unknown guard", "null", 0x00112233, R2_COPYPEN, 0, 0, 24, 18, false, false, false},
		{"null patinvert guard", "null", ropPATINVERT, R2_COPYPEN, 0, 0, 24, 18, false, false, false},
		{"null whiteness still applies", "null", ropWHITENESS, R2_COPYPEN, 8, 4, 9, 12, true, false, false},
		{"null blackness still applies", "null", ropBLACKNESS, R2_COPYPEN, 0, -6, 13, 12, true, false, false},
		{"pattern patcopy tiled and clipped", "pattern", ropPATCOPY, R2_COPYPEN, 15, 11, -17, -13, true, true, false},
		{"pattern patcopy negative origin", "pattern", ropPATCOPY, 0, 3, 2, 16, 12, false, true, false},
		{"pattern patinvert flat colour", "pattern", ropPATINVERT, 0, 4, 3, 14, 10, true, true, false},
		{"pattern dstinvert ignores texture", "pattern", ropDSTINVERT, R2_COPYPEN, 8, 5, 10, 10, true, true, false},
		{"pattern ropD noop", "pattern", ropD, R2_COPYPEN, 0, 0, 24, 18, false, false, false},
		{"pattern unknown uses current rop2", "pattern", 0x00112233, R2_MASKPENNOT, 14, 10, -18, -12, true, true, false},
		{"pattern patcopy follows XOR rop2", "pattern", ropPATCOPY, R2_XORPEN, 2, 1, 19, 15, true, true, false},
		{"pattern patcopy follows NOP rop2", "pattern", ropPATCOPY, R2_NOP, 5, 4, 15, 12, true, true, false},
		{"pattern blackness independent", "pattern", ropBLACKNESS, R2_NOP, 4, 5, 14, 9, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bg, want := wireGridSeed(w, h, 1)
			wire := append([][]byte{}, bg...)
			switch tc.kind {
			case "solid":
				wire = append(wire, crdSolidBrush(41, solid.R, solid.G, solid.B))
			case "pattern":
				wire = append(wire, crdBrushPatternRecord(42, tile, false))
			case "null":
				wire = append(wire, wireNullBrush(45))
			}
			id := uint32(41)
			if tc.kind == "pattern" {
				id = 42
			} else if tc.kind == "null" {
				id = 45
			}
			wire = append(wire, crdSelect(id))
			if tc.useOrg {
				wire = append(wire, crdBrushOrg(org.X, org.Y))
			}
			if tc.clipped {
				wire = append(wire, clipRectRec(EMR_INTERSECTCLIPRECT, clip))
			}
			if tc.rop2 != R2_COPYPEN {
				wire = append(wire, crdROP2(tc.rop2))
			}
			wire = append(wire, crdBitBlt(tc.x, tc.y, tc.cx, tc.cy, tc.rop))
			_, _, got := crdPlay(t, crdBounds(buildEMF(wire...), w, h), 1)

			l, top, r, b := tc.x, tc.y, tc.x+tc.cx, tc.y+tc.cy
			if r < l {
				l, r = r, l
			}
			if b < top {
				top, b = b, top
			}
			var allow func(x, y int) bool
			if tc.clipped {
				allow = inClip
			}
			if tc.cx != 0 && tc.cy != 0 {
				patBlitOracle(want, RectL{Left: l, Top: top, Right: r, Bottom: b}, tc.rop, tc.kind, solid, tile, org, tc.rop2, allow)
			}
			crdCheck(t, tc.name, got, want)
		})
	}
}
