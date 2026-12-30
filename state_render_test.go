package emf

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"strings"
	"testing"
)

// stateRenderSVG first confirms the exact same records with the strict wire
// player, then renders them through the real SVG backend and parses its bytes.
func stateRenderSVG(t *testing.T, recs ...[]byte) (polyTSVG, []byte) {
	t.Helper()
	stateTestWire(t, recs...)
	svg, err := RenderToSVG(buildEMF(recs...), 200, 200)
	if err != nil {
		t.Fatalf("RenderToSVG: %v", err)
	}
	doc := polyTDecodeSVG(t, svg)
	if doc.root["width"] != "200" || doc.root["height"] != "200" || doc.root["viewBox"] != "0 0 200 200" || doc.rects != 1 {
		t.Fatalf("SVG page root=%v rects=%d", doc.root, doc.rects)
	}
	return doc, svg
}

func stateRenderFillPath(d, fill, rule string) map[string]string {
	return map[string]string{"d": d, "fill": fill, "fill-rule": rule, "stroke": "none"}
}

func stateRenderStrokePath(d, stroke, width, cap, join, miter string) map[string]string {
	attrs := map[string]string{
		"d": d, "fill": "none", "stroke": stroke, "stroke-width": width,
		"stroke-linecap": cap, "stroke-linejoin": join,
	}
	if miter != "" {
		attrs["stroke-miterlimit"] = miter
	}
	return attrs
}

// TestStateRecordsRenderSVGStyleSaveRestore draws the same polygon before
// SAVE, after changing brush, pen, fill rule and miter limit, and after
// RESTORE. Expected path data and attributes are written from the logical
// vertices and the paint values of each stage, not from SVGDevice state.
func TestStateRecordsRenderSVGStyleSaveRestore(t *testing.T) {
	pts := []PointL{{8, 16}, {24, 8}, {16, 32}}
	brush := func(id uint32, r, g, b uint8) []byte {
		return rawRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(id), bU32(BS_SOLID), []byte{r, g, b, 0}, bU32(0)))
	}
	pen := func(id uint32, style, width uint32, r, g, b uint8) []byte {
		return extPenFields{ih: id, style: style, width: width, brushStyle: BS_SOLID, colorR: r, colorG: g, colorB: b}.bytes()
	}
	recs := [][]byte{
		brush(1, 18, 52, 86), pen(2, PS_GEOMETRIC|PS_ENDCAP_SQUARE|PS_JOIN_MITER, 4, 200, 30, 70),
		crdSelect(1), crdSelect(2), polyTFillMode(WINDING), rawRec(EMR_SETMITERLIMIT, bU32(math.Float32bits(2.5))),
		polyRec(EMR_POLYGON, pts...),
		clipRecordExact(EMR_SAVEDC, nil),
		brush(3, 240, 200, 10), pen(4, PS_GEOMETRIC|PS_ENDCAP_ROUND|PS_JOIN_ROUND, 6, 10, 200, 220),
		crdSelect(3), crdSelect(4), polyTFillMode(ALTERNATE), rawRec(EMR_SETMITERLIMIT, bU32(math.Float32bits(4.5))),
		polyRec(EMR_POLYGON, pts...),
		clipRestoreRec(-1),
		polyRec(EMR_POLYGON, pts...),
	}
	doc, svg := stateRenderSVG(t, recs...)
	const (
		fillD     = "M8 16 L24 8 L16 32 Z"
		outlineD  = "M8 16 L24 8 L16 32 L8 16"
		firstPen  = "rgb(200,30,70)"
		secondPen = "rgb(10,200,220)"
	)
	savedFill := stateRenderFillPath(fillD, "rgb(18,52,86)", "nonzero")
	savedStroke := stateRenderStrokePath(outlineD, firstPen, "4", "square", "miter", "2.5")
	midFill := stateRenderFillPath(fillD, "rgb(240,200,10)", "evenodd")
	midStroke := stateRenderStrokePath(outlineD, secondPen, "6", "round", "round", "4.5")
	want := []map[string]string{savedFill, savedStroke, midFill, midStroke, savedFill, savedStroke}
	if !reflect.DeepEqual(doc.paths, want) {
		t.Fatalf("SVG paths after SAVE/modify/RESTORE:\n got  %v\n want %v\n SVG: %s", doc.paths, want, svg)
	}
}

// TestStateRecordsRenderSVGWorldOrder verifies that the SVG consumer emits
// different geometry for the two GDI world-composition orders. The expected
// points are evaluated independently as incoming-then-current for LEFT and
// current-then-incoming for RIGHT. The 200x200 SVG page keeps device Y-down\n// coordinates, so the expected path values are the mapped device points.
func TestStateRecordsRenderSVGWorldOrder(t *testing.T) {
	A := XForm{M11: 0.5, M12: 0.125, M21: 0.25, M22: 0.5, Dx: 6, Dy: 8}
	B := XForm{M11: 0.5, M12: -0.25, M21: 0.125, M22: 1, Dx: 2, Dy: -3}
	pts := []PointL{{8, 16}, {24, 0}, {16, 32}}
	pen := extPenFields{
		ih: 2, style: PS_SOLID | PS_ENDCAP_FLAT | PS_JOIN_MITER, width: 1, brushStyle: BS_SOLID,
		colorR: 0x33, colorG: 0x66, colorB: 0x99,
	}.bytes()
	seen := make(map[string]bool)
	for _, tc := range []struct {
		name          string
		mode          uint32
		first, second XForm
	}{
		{"left/current applied after incoming", stateTestMWT_LEFTMULTIPLY, B, A},
		{"right/incoming applied after current", stateTestMWT_RIGHTMULTIPLY, A, B},
	} {
		recs := [][]byte{pen, crdSelect(2), crdSetWorld(A), crdModifyWorld(B, tc.mode), polyRec(EMR_POLYLINE, pts...)}
		doc, svg := stateRenderSVG(t, recs...)
		var d strings.Builder
		for i, p := range pts {
			x, y := stateTestAffineApply(tc.first, float64(p.X), float64(p.Y))
			x, y = stateTestAffineApply(tc.second, x, y)
			if i == 0 {
				fmt.Fprintf(&d, "M%g %g", x, y)
			} else {
				fmt.Fprintf(&d, " L%g %g", x, y)
			}
		}
		// Cosmetic pen width 1 stays in device units regardless of the world matrix; flat cap and explicit
		// miter join are requested, while miter limit 10 stays omitted.
		want := []map[string]string{
			stateRenderStrokePath(d.String(), "rgb(51,102,153)", "1", "butt", "miter", ""),
		}
		if !reflect.DeepEqual(doc.paths, want) {
			t.Fatalf("%s: SVG paths:\n got  %v\n want %v\n SVG: %s", tc.name, doc.paths, want, svg)
		}
		seen[d.String()] = true
	}
	if len(seen) != 2 {
		t.Fatalf("LEFT and RIGHT produced the same SVG path data: %v", seen)
	}
}

// TestStateRecordsRenderSVGViewportScaleSaveRestore builds a non-uniform
// window/view mapping through both SCALE records. The middle stage replaces
// it, and the last polyline is drawn after RESTORE at different logical
// vertices, so its expected path requires the saved window/view state back.
func TestStateRecordsRenderSVGViewportScaleSaveRestore(t *testing.T) {
	pen := extPenFields{
		ih: 2, style: PS_SOLID | PS_ENDCAP_ROUND | PS_JOIN_ROUND, width: 1, brushStyle: BS_SOLID,
		colorR: 30, colorG: 120, colorB: 200,
	}.bytes()
	pre := []PointL{{4, 6}, {12, 6}, {12, 10}}
	post := []PointL{{6, 8}, {10, 8}, {10, 12}}
	recs := [][]byte{
		stateTestMapModeRec(MM_ANISOTROPIC),
		crdWindowExt(16, 20), crdViewExt(16, 20),
		stateTestScaleRec(EMR_SCALEWINDOWEXTEX, 1, 2, 1, 2),   // window extent (8,10)
		stateTestScaleRec(EMR_SCALEVIEWPORTEXTEX, 3, 2, 3, 2), // view extent (24,30)
		crdWindowOrg(2, 4), crdViewOrg(5, 6),
		pen, crdSelect(2),
		polyRec(EMR_POLYLINE, pre...),
		clipRecordExact(EMR_SAVEDC, nil),
		crdWindowExt(4, 4), crdViewExt(8, 8), crdWindowOrg(0, 0), crdViewOrg(10, 20),
		polyRec(EMR_POLYLINE, pre...),
		clipRestoreRec(-1),
		polyRec(EMR_POLYLINE, post...),
	}
	doc, svg := stateRenderSVG(t, recs...)
	stroke := func(d string) map[string]string {
		return stateRenderStrokePath(d, "rgb(30,120,200)", "1", "round", "round", "")
	}
	// Saved mapping: x=(x-2)*24/8+5, y=(y-4)*30/10+6.
	// Middle mapping: x=2*x+10, y=2*y+20. Restored mapping: same as saved.
	want := []map[string]string{
		stroke("M11 12 L35 12 L35 24"),
		stroke("M18 32 L34 32 L34 40"),
		stroke("M17 18 L29 18 L29 30"),
	}
	if !reflect.DeepEqual(doc.paths, want) {
		t.Fatalf("SVG paths across viewport/window SCALE and RESTORE:\n got  %v\n want %v\n SVG: %s", doc.paths, want, svg)
	}
}

func stateRenderRaster(t *testing.T, w, h int32, recs ...[]byte) *image.RGBA {
	t.Helper()
	_, _, got := crdPlay(t, crdBounds(buildEMF(recs...), w, h), 1)
	return got
}

func stateRenderExpectedCanvas(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	crdPaint(img, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	return img
}

func stateRenderFillPixels(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

// TestStateRecordsRenderRasterROPAndBrushSaveRestore fills white pixels
// through XOR with one brush, changes to COPY with another brush, then
// restores and draws on untouched and already-painted pixels. The expected
// channels are the explicit bitwise results of those fills.
func TestStateRecordsRenderRasterROPAndBrushSaveRestore(t *testing.T) {
	const nullPen = stockObjectFlag | 8
	recs := [][]byte{
		crdSolidBrush(1, 0xAA, 0xCC, 0xF0), crdSelect(1), crdSelect(nullPen),
		crdROP2(R2_XORPEN),
		crdRect(RectL{Left: 0, Top: 0, Right: 4, Bottom: 2}),
		clipRecordExact(EMR_SAVEDC, nil),
		crdSolidBrush(2, 0x12, 0x34, 0x56), crdSelect(2), crdROP2(R2_COPYPEN),
		crdRect(RectL{Left: 0, Top: 2, Right: 4, Bottom: 4}),
		clipRestoreRec(-1),
		crdRect(RectL{Left: 0, Top: 4, Right: 4, Bottom: 6}),
		crdRect(RectL{Left: 0, Top: 0, Right: 2, Bottom: 2}),
	}
	got := stateRenderRaster(t, 8, 8, recs...)
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	// 0xAA^0xFF=0x55, 0xCC^0xFF=0x33, 0xF0^0xFF=0x0F.
	xorOnWhite := color.RGBA{R: 0x55, G: 0x33, B: 0x0F, A: 255}
	midBrush := color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}
	want := stateRenderExpectedCanvas(8, 8)
	// First pass survives on the right half of rows 0..1; the second pass
	// after RESTORE cancels the left half back to white by a second XOR.
	stateRenderFillPixels(want, 2, 0, 4, 2, xorOnWhite)
	stateRenderFillPixels(want, 0, 2, 4, 4, midBrush)
	stateRenderFillPixels(want, 0, 4, 4, 6, xorOnWhite)
	_ = white
	crdCheck(t, "raster ROP/brush save-restore", got, want)
}

// TestStateRecordsRenderRasterMappingSaveRestore fills with a non-diagonal
// world transform and scaled, translated viewport. The middle stage changes
// world, viewport origin and brush; after RESTORE a different logical
// rectangle must appear at the coordinates implied by the saved mapping.
func TestStateRecordsRenderRasterMappingSaveRestore(t *testing.T) {
	const nullPen = stockObjectFlag | 8
	world := XForm{M11: 1, M12: 0.5, M21: 0.25, M22: 1, Dx: 4, Dy: 2}
	midWorld := XForm{M11: 1, M22: 1, Dx: 30, Dy: 4}
	pre := RectL{Left: 4, Top: 8, Right: 12, Bottom: 16}
	mid := RectL{Left: 0, Top: 1, Right: 8, Bottom: 9}
	post := RectL{Left: 24, Top: 8, Right: 32, Bottom: 16}
	recs := [][]byte{
		stateTestMapModeRec(MM_ANISOTROPIC),
		crdSolidBrush(1, 200, 30, 40), crdSolidBrush(2, 10, 90, 230), crdSelect(1), crdSelect(nullPen),
		crdWindowExt(8, 8), crdViewExt(16, 16), crdWindowOrg(1, 1), crdViewOrg(3, 2),
		crdSetWorld(world),
		crdRect(pre),
		clipRecordExact(EMR_SAVEDC, nil),
		crdSelect(2), crdSetWorld(midWorld), crdViewOrg(20, 6),
		crdRect(mid),
		clipRestoreRec(-1),
		crdRect(post),
	}
	got := stateRenderRaster(t, 96, 96, recs...)
	firstBrush := color.RGBA{R: 200, G: 30, B: 40, A: 255}
	secondBrush := color.RGBA{R: 10, G: 90, B: 230, A: 255}
	want := stateRenderExpectedCanvas(96, 96)
	// Saved mapping: world maps logical corners then x=(wx-1)*16/8+3,
	// y=(wy-1)*16/8+2. (4,8)->(21,24), (12,16)->(41,48).
	stateRenderFillPixels(want, 21, 24, 41, 48, firstBrush)
	// Middle mapping: x=x+30,y=y+4; new viewport origin (20,6) gives
	// x=2*(wx-1)+20, y=2*(wy-1)+6. (0,1)->(78,14), (8,9)->(94,30).
	stateRenderFillPixels(want, 78, 14, 94, 30, secondBrush)
	// Restored mapping: (24,8)->(61,44), (32,16)->(81,68).
	stateRenderFillPixels(want, 61, 44, 81, 68, firstBrush)
	crdCheck(t, "raster mapping/brush save-restore", got, want)
}
