package emf

import (
	"image"
	"image/color"
	"testing"
)

func cpsHasInk(img *image.RGBA) bool {
	white := color.RGBA{255, 255, 255, 255}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y) != white {
				return true
			}
		}
	}
	return false
}

func cpsFullRing(w, h int) []PointL {
	return []PointL{{0, 0}, {int32(w), 0}, {int32(w), int32(h)}, {0, int32(h)}}
}

func cpsCpt(pts []PointL) []cptPt {
	out := make([]cptPt, len(pts))
	for i, p := range pts {
		out[i] = cptPt{X: float64(p.X), Y: float64(p.Y)}
	}
	return out
}

func cpsRegionCpt(reg *clipPathRegion) [][]cptPt {
	var out [][]cptPt
	for _, ring := range reg.rings {
		row := make([]cptPt, len(ring))
		for i, p := range ring {
			row[i] = cptPt{X: p.X, Y: p.Y}
		}
		out = append(out, row)
	}
	return out
}

// cpsWantPainted 以独立填充 oracle 画出整幅底色，再用 allow 限定每个像素是否被绘制。
func cpsWantPainted(w, h int, fill color.RGBA, allow func(x, y int) bool) *image.RGBA {
	want := cpWhite(w, h)
	geomFillOracle(want, [][]PointL{cpsFullRing(w, h)}, false, geomBrush{kind: "solid", color: fill}, R2_COPYPEN, allow)
	return want
}

func cpsOpAllow(op gdiClipOp, a, b func(x, y int) bool) func(x, y int) bool {
	switch op {
	case gdiClipAnd:
		return func(x, y int) bool { return a(x, y) && b(x, y) }
	case gdiClipOr:
		return func(x, y int) bool { return a(x, y) || b(x, y) }
	case gdiClipXor:
		return func(x, y int) bool { return a(x, y) != b(x, y) }
	case gdiClipDiff:
		return func(x, y int) bool { return a(x, y) && !b(x, y) }
	}
	panic("cpsOpAllow: not a combining operator")
}

func cpsCombineOp(mode uint32) gdiClipOp {
	switch mode {
	case uint32(RgnAnd):
		return gdiClipAnd
	case uint32(RgnOr):
		return gdiClipOr
	case uint32(RgnXor):
		return gdiClipXor
	case uint32(RgnDiff):
		return gdiClipDiff
	}
	return gdiClipUnbounded
}

// cpsInkRecords 选择一支实心画刷和一支 3 像素宽描边笔，便于验证“录制期间不落笔”。
func cpsInkRecords(fill color.RGBA) [][]byte {
	return [][]byte{
		crdSolidBrush(41, fill.R, fill.G, fill.B),
		crdSelect(41),
		crdPen(42, 3, 30, 140, 70),
		crdSelect(42),
	}
}

func cpsSolidBrush(id uint32, c color.RGBA) [][]byte {
	return [][]byte{crdSolidBrush(id, c.R, c.G, c.B), crdSelect(id)}
}

// cpsPathClipBase 在无界裁剪下用路径矩形 RGN_COPY 安装路径裁剪，并选中红色画刷。
func cpsPathClipBase(t *testing.T, w, h int32, fill color.RGBA, pathRect RectL) (*RasterDevice, *EMF, *image.RGBA) {
	t.Helper()
	dev, e, img := regionHarness(t, w, h, 1)
	recs := append(cpsSolidBrush(41, fill), hxNullPen())
	recs = append(recs, rawRec(EMR_BEGINPATH, nil), crdRect(pathRect), rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnCopy)))
	cpPlay(t, e, recs...)
	if e.dc.clipExpr == nil || e.dc.clipExpr.op != gdiClipPath || e.dc.clipExpr.path == nil {
		t.Fatalf("path clip not installed: %+v", e.dc.clipExpr)
	}
	return dev, e, img
}

func TestClipPathStreamRecordingDrawsNothing(t *testing.T) {
	const w, h int32 = 60, 60
	white := color.RGBA{255, 255, 255, 255}
	fill := crdColor(211, 47, 47, 255)
	ink := func() [][]byte { return cpsInkRecords(fill) }
	poly5 := []PointL{{8, 40}, {18, 12}, {30, 30}, {44, 10}, {50, 42}}
	arcBox := RectL{8, 8, 48, 48}
	arcStart, arcEnd := PointL{48, 28}, PointL{28, 48}

	cases := []struct {
		name string
		rec  []byte
	}{
		{"RECTANGLE", crdRect(RectL{6, 7, 30, 24})},
		{"ELLIPSE", emfRec(EMR_ELLIPSE, rectBody(RectL{6, 6, 30, 28}))},
		{"ROUNDRECT", emfRec(EMR_ROUNDRECT, bCat(rectBody(RectL{5, 8, 34, 27}), bI32(10), bI32(8)))},
		{"POLYGON", polyRec(EMR_POLYGON, poly5...)},
		{"POLYGON16", polyRec16(EMR_POLYGON16, poly5...)},
		{"POLYLINE", polyRec(EMR_POLYLINE, poly5...)},
		{"PIE", emfRec(EMR_PIE, arcBody(arcBox, arcStart, arcEnd))},
		{"CHORD", emfRec(EMR_CHORD, arcBody(arcBox, arcStart, arcEnd))},
		{"ARC", emfRec(EMR_ARC, arcBody(arcBox, arcStart, arcEnd))},
		{"POLYBEZIER", polyRec(EMR_POLYBEZIER, PointL{8, 40}, PointL{16, 8}, PointL{36, 8}, PointL{48, 40})},
		{"POLYDRAW", polyDrawRec(EMR_POLYDRAW, false,
			[]PointL{{8, 42}, {16, 10}, {34, 10}, {48, 40}, {30, 36}},
			[]byte{0x06, 0x02, 0x04, 0x04, 0x04})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, e, img := regionHarness(t, w, h, 1)
			recs := append(ink(), rawRec(EMR_BEGINPATH, nil))
			recs = append(recs, tc.rec)
			cpPlay(t, e, recs...)
			if !e.dc.inPath || len(e.dc.path.pts) == 0 {
				t.Fatalf("record not captured in path: inPath=%v pts=%d", e.dc.inPath, len(e.dc.path.pts))
			}
			crdCheck(t, tc.name+" while recording", img, cpWhite(int(w), int(h)))

			polys := e.dc.path.polygons()
			if len(polys) == 0 || len(polys[0]) < 3 {
				t.Fatalf("record produced no polygon: %v", polys)
			}
			want := cpWhite(int(w), int(h))
			geomFillOracle(want, polys, false, geomBrush{kind: "solid", color: fill}, R2_COPYPEN, nil)
			if !cpsHasInk(want) {
				t.Fatalf("oracle polygon has no ink: %v", polys)
			}

			cpPlay(t, e, rawRec(EMR_ENDPATH, nil))
			if e.dc.inPath || len(e.dc.path.pts) == 0 {
				t.Fatalf("ENDPATH state invalid: inPath=%v pts=%d", e.dc.inPath, len(e.dc.path.pts))
			}
			crdCheck(t, tc.name+" after ENDPATH", img, cpWhite(int(w), int(h)))

			cpPlay(t, e, cpFillPathRec())
			cpNeedState(t, e, false, false, 0)
			crdCheck(t, tc.name+" after FILLPATH", img, want)
		})
	}

	t.Run("full strict playback paints only at FILLPATH", func(t *testing.T) {
		recs := append(ink(), rawRec(EMR_BEGINPATH, nil))
		recs = append(recs, crdRect(RectL{6, 7, 30, 24}), rawRec(EMR_ENDPATH, nil), cpFillPathRec())
		_, e, img := crdPlay(t, crdBounds(buildEMF(recs...), w, h), 1)
		cpNeedState(t, e, false, false, 0)
		want := cpWhite(int(w), int(h))
		geomFillOracle(want, [][]PointL{{{6, 7}, {30, 7}, {30, 24}, {6, 24}}}, false,
			geomBrush{kind: "solid", color: fill}, R2_COPYPEN, nil)
		crdCheck(t, "strict playback", img, want)
		if img.RGBAAt(20, 15) != fill {
			t.Fatalf("interior pixel = %v, want fill %v", img.RGBAAt(20, 15), fill)
		}
		if img.RGBAAt(5, 5) != white {
			t.Fatalf("exterior pixel = %v, want white", img.RGBAAt(5, 5))
		}
	})

	t.Run("SETPIXELV paints immediately while recording", func(t *testing.T) {
		_, e, img := regionHarness(t, 40, 40, 1)
		blue := crdColor(20, 60, 220, 255)
		recs := [][]byte{
			rawRec(EMR_BEGINPATH, nil),
			crdMoveTo(PointL{4, 20}),
			crdLineTo(PointL{30, 20}),
			emfRec(EMR_SETPIXELV, bCat(bI32(20), bI32(6), []byte{blue.R, blue.G, blue.B, 0})),
		}
		cpPlay(t, e, recs...)
		if !e.dc.inPath || len(e.dc.path.pts) != 2 {
			t.Fatalf("SETPIXELV disturbed path recording: inPath=%v pts=%d", e.dc.inPath, len(e.dc.path.pts))
		}
		want := cpWhite(40, 40)
		want.SetRGBA(20, 6, blue)
		crdCheck(t, "SETPIXELV in path", img, want)
	})

	t.Run("ABORTPATH discards recording and widened marker", func(t *testing.T) {
		_, e, img := regionHarness(t, w, h, 1)
		recs := append(ink(), rawRec(EMR_BEGINPATH, nil))
		recs = append(recs, crdRect(RectL{10, 10, 40, 30}), rawRec(EMR_WIDENPATH, nil))
		cpPlay(t, e, recs...)
		cpNeedState(t, e, true, true, 20)
		cpPlay(t, e, rawRec(EMR_ABORTPATH, nil))
		cpNeedState(t, e, false, false, 0)
		crdCheck(t, "after ABORTPATH", img, cpWhite(int(w), int(h)))
		cpPlay(t, e, cpFillPathRec())
		cpNeedState(t, e, false, false, 0)
		crdCheck(t, "FILLPATH after ABORTPATH", img, cpWhite(int(w), int(h)))
	})

	for _, tc := range []struct {
		name     string
		rec      []byte
		wantFill bool
	}{
		{"FILLPATH", cpFillPathRec(), true},
		{"STROKEPATH", cpStrokePathRec(), false},
		{"STROKEANDFILLPATH", cpStrokeAndFillPathRec(), true},
	} {
		t.Run("consuming "+tc.name, func(t *testing.T) {
			_, e, img := regionHarness(t, w, h, 1)
			recs := append(ink(), cpLinePath(PointL{10, 10}, PointL{40, 10}, PointL{40, 40})...)
			recs = append(recs, rawRec(EMR_ENDPATH, nil), tc.rec)
			cpPlay(t, e, recs...)
			cpNeedState(t, e, false, false, 0)
			if !cpsHasInk(img) {
				t.Fatalf("%s painted nothing", tc.name)
			}
			got := img.RGBAAt(35, 15)
			if tc.wantFill {
				if got != fill {
					t.Fatalf("interior pixel = %v, want fill %v", got, fill)
				}
			} else if got != white {
				t.Fatalf("stroke-only pixel = %v, want white", got)
			}
		})
	}
}

func TestClipPathStreamSelectClipPathRaster(t *testing.T) {
	const w, h int32 = 60, 60
	white := color.RGBA{255, 255, 255, 255}
	fill := crdColor(33, 120, 210, 255)

	t.Run("rectangle region clips painted rectangle", func(t *testing.T) {
		dev, e, img := regionHarness(t, w, h, 1)
		recs := append(cpsSolidBrush(41, fill), hxNullPen())
		recs = append(recs, rawRec(EMR_BEGINPATH, nil), crdRect(RectL{10, 12, 40, 38}), rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnCopy)))
		cpPlay(t, e, recs...)

		n := e.dc.clipExpr
		if n == nil || n.op != gdiClipPath || n.path == nil || e.dc.clip != nil || !n.path.evenOdd || len(e.dc.path.pts) == 0 {
			t.Fatalf("unexpected state after SELECTCLIPPATH: expr=%+v clip=%v pts=%d", n, e.dc.clip, len(e.dc.path.pts))
		}
		crdCheck(t, "SELECTCLIPPATH draws nothing", img, cpWhite(int(w), int(h)))

		mask := cptOracle([][]cptPt{cptRect(10, 12, 40, 38)}, true, img.Bounds())
		if got := dev.inClipBounds(); got != mask.ink {
			t.Fatalf("inClipBounds = %v, want %v", got, mask.ink)
		}
		if got := dev.clipBounds(); got != mask.ink {
			t.Fatalf("clipBounds = %v, want %v", got, mask.ink)
		}
		for y := -2; y < int(h)+2; y++ {
			for x := -2; x < int(w)+2; x++ {
				if dev.inClip(x, y) != mask.at(x, y) {
					t.Fatalf("inClip(%d,%d)=%v, want %v", x, y, dev.inClip(x, y), mask.at(x, y))
				}
			}
		}

		cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
		crdCheck(t, "clipped fill", img, cpsWantPainted(int(w), int(h), fill, mask.at))
		for _, p := range [][2]int{{20, 20}, {10, 12}, {39, 37}} {
			if img.RGBAAt(p[0], p[1]) != fill {
				t.Fatalf("pixel %v = %v, want fill", p, img.RGBAAt(p[0], p[1]))
			}
		}
		for _, p := range [][2]int{{5, 5}, {9, 20}, {20, 11}, {40, 20}, {20, 38}} {
			if img.RGBAAt(p[0], p[1]) != white {
				t.Fatalf("pixel %v = %v, want white", p, img.RGBAAt(p[0], p[1]))
			}
		}
	})

	t.Run("SELECTCLIPPATH while recording keeps path state", func(t *testing.T) {
		_, e, img := regionHarness(t, w, h, 1)
		recs := append(cpsSolidBrush(41, fill), hxNullPen())
		recs = append(recs, rawRec(EMR_BEGINPATH, nil), crdRect(RectL{12, 10, 44, 40}), clipSelectPathRec(uint32(RgnCopy)))
		cpPlay(t, e, recs...)

		if !e.dc.inPath {
			t.Fatal("SELECTCLIPPATH cleared inPath")
		}
		recorded := len(e.dc.path.pts)
		if recorded == 0 {
			t.Fatal("recorded path lost")
		}
		if e.dc.clipExpr == nil || e.dc.clipExpr.op != gdiClipPath || e.dc.clipExpr.path == nil {
			t.Fatalf("path clip not installed: %+v", e.dc.clipExpr)
		}
		crdCheck(t, "still recording", img, cpWhite(int(w), int(h)))

		cpPlay(t, e, rawRec(EMR_ENDPATH, nil))
		if e.dc.inPath || len(e.dc.path.pts) != recorded {
			t.Fatalf("ENDPATH state: inPath=%v pts=%d, want false/%d", e.dc.inPath, len(e.dc.path.pts), recorded)
		}
		crdCheck(t, "after ENDPATH", img, cpWhite(int(w), int(h)))

		cpPlay(t, e, cpFillPathRec())
		cpNeedState(t, e, false, false, 0)
		if e.dc.clipExpr == nil || e.dc.clipExpr.op != gdiClipPath {
			t.Fatalf("FILLPATH changed clip: %+v", e.dc.clipExpr)
		}
		mask := cptOracle([][]cptPt{cptRect(12, 10, 44, 40)}, true, img.Bounds())
		want := cpWhite(int(w), int(h))
		ring := []PointL{{12, 10}, {44, 10}, {44, 40}, {12, 40}}
		geomFillOracle(want, [][]PointL{ring}, false, geomBrush{kind: "solid", color: fill}, R2_COPYPEN, mask.at)
		crdCheck(t, "self-clipped fill", img, want)
	})

	outer := []PointL{{8, 8}, {52, 8}, {52, 52}, {8, 52}}
	innerSame := []PointL{{20, 20}, {40, 20}, {40, 40}, {20, 40}}
	innerRev := []PointL{{20, 20}, {20, 40}, {40, 40}, {40, 20}}
	for _, tc := range []struct {
		name  string
		mode  uint32
		inner []PointL
	}{
		{"ALTERNATE-same", uint32(ALTERNATE), innerSame},
		{"ALTERNATE-reversed", uint32(ALTERNATE), innerRev},
		{"WINDING-same", uint32(WINDING), innerSame},
		{"WINDING-reversed", uint32(WINDING), innerRev},
	} {
		t.Run("nested rings "+tc.name, func(t *testing.T) {
			_, e, img := regionHarness(t, w, h, 1)
			evenOdd := tc.mode == uint32(ALTERNATE)
			mask := cptOracle([][]cptPt{cpsCpt(outer), cpsCpt(tc.inner)}, evenOdd, img.Bounds())
			recs := append(cpsSolidBrush(41, fill), hxNullPen(), crdClipPolyFill(tc.mode), rawRec(EMR_BEGINPATH, nil))
			recs = append(recs, geomFigure(outer, true)...)
			recs = append(recs, geomFigure(tc.inner, true)...)
			recs = append(recs, rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnCopy)))
			cpPlay(t, e, recs...)

			n := e.dc.clipExpr
			if n == nil || n.op != gdiClipPath || n.path == nil {
				t.Fatalf("path clip missing: %+v", n)
			}
			if n.path.evenOdd != evenOdd {
				t.Fatalf("snapshot evenOdd=%v, want %v", n.path.evenOdd, evenOdd)
			}
			if len(n.path.rings) != 2 {
				t.Fatalf("snapshot rings=%d, want 2", len(n.path.rings))
			}

			cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
			crdCheck(t, "nested clip fill", img, cpsWantPainted(int(w), int(h), fill, mask.at))
			centerInk := tc.mode == uint32(WINDING) && tc.inner[1].Y == innerSame[1].Y
			if mask.at(30, 30) != centerInk {
				t.Fatalf("oracle center=%v, want %v", mask.at(30, 30), centerInk)
			}
			if got := img.RGBAAt(30, 30) == fill; got != centerInk {
				t.Fatalf("center painted=%v, want %v (%v)", got, centerInk, img.RGBAAt(30, 30))
			}
			if img.RGBAAt(12, 12) != fill {
				t.Fatalf("ring body = %v, want fill", img.RGBAAt(12, 12))
			}
		})
	}

	t.Run("self intersecting star alternate vs winding", func(t *testing.T) {
		const sw, sh int32 = 26, 22
		starFill := crdColor(200, 60, 30, 255)
		star := []PointL{{13, 3}, {17, 19}, {5, 9}, {21, 9}, {9, 19}}
		for _, tc := range []struct {
			name    string
			mode    uint32
			evenOdd bool
			wantInk int
		}{
			{"ALTERNATE", uint32(ALTERNATE), true, 56},
			{"WINDING", uint32(WINDING), false, 80},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dev, e, img := regionHarness(t, sw, sh, 1)
				mask := cptOracle([][]cptPt{cpsCpt(star)}, tc.evenOdd, img.Bounds())
				if len(mask.set) != tc.wantInk {
					t.Fatalf("independent oracle ink=%d, want %d", len(mask.set), tc.wantInk)
				}
				recs := append(cpsSolidBrush(41, starFill), hxNullPen(), crdClipPolyFill(tc.mode), rawRec(EMR_BEGINPATH, nil))
				recs = append(recs, geomFigure(star, true)...)
				recs = append(recs, rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnCopy)))
				cpPlay(t, e, recs...)

				n := e.dc.clipExpr
				if n == nil || n.op != gdiClipPath || n.path == nil || n.path.evenOdd != tc.evenOdd {
					t.Fatalf("unexpected clip snapshot: %+v", n)
				}
				if got := dev.inClipBounds(); got != mask.ink {
					t.Fatalf("inClipBounds = %v, want %v", got, mask.ink)
				}

				cpPlay(t, e, crdRect(RectL{0, 0, sw, sh}))
				crdCheck(t, "star clip fill", img, cpsWantPainted(int(sw), int(sh), starFill, mask.at))
				count := 0
				for y := int32(0); y < sh; y++ {
					for x := int32(0); x < sw; x++ {
						if img.RGBAAt(int(x), int(y)) == starFill {
							count++
						}
					}
				}
				if count != tc.wantInk {
					t.Fatalf("painted ink=%d, want %d", count, tc.wantInk)
				}
				center := img.RGBAAt(13, 10)
				if tc.evenOdd && center != white {
					t.Fatalf("center of alternate star = %v, want white", center)
				}
				if !tc.evenOdd && center != starFill {
					t.Fatalf("center of winding star = %v, want fill", center)
				}
			})
		}
	})

	t.Run("ROUNDRECT path clip", func(t *testing.T) {
		dev, e, img := regionHarness(t, w, h, 1)
		rect := RectL{8, 10, 52, 46}
		rec := emfRec(EMR_ROUNDRECT, bCat(rectBody(rect), bI32(16), bI32(12)))
		recs := append(cpsSolidBrush(41, fill), hxNullPen(), rawRec(EMR_BEGINPATH, nil), rec)
		recs = append(recs, rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnCopy)))
		cpPlay(t, e, recs...)

		polys := e.dc.path.polygons()
		if len(polys) != 1 || len(polys[0]) != 52 {
			t.Fatalf("ROUNDRECT path polygons=%d, first ring=%d points", len(polys), func() int {
				if len(polys) == 0 {
					return 0
				}
				return len(polys[0])
			}())
		}
		n := e.dc.clipExpr
		if n == nil || n.op != gdiClipPath || n.path == nil || !n.path.evenOdd || len(n.path.rings) != 1 {
			t.Fatalf("ROUNDRECT clip snapshot invalid: %+v", n)
		}
		mask := cptOracle([][]cptPt{cpsCpt(polys[0])}, true, img.Bounds())
		if mask.ink.Empty() {
			t.Fatal("ROUNDRECT oracle mask is empty")
		}
		if got := dev.inClipBounds(); got != mask.ink {
			t.Fatalf("inClipBounds = %v, want %v", got, mask.ink)
		}
		cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
		crdCheck(t, "ROUNDRECT clip fill", img, cpsWantPainted(int(w), int(h), fill, mask.at))
		if img.RGBAAt(8, 10) != white {
			t.Fatalf("rounded corner pixel = %v, want white", img.RGBAAt(8, 10))
		}
		if img.RGBAAt(30, 28) != fill {
			t.Fatalf("ROUNDRECT interior pixel = %v, want fill", img.RGBAAt(30, 28))
		}
	})

	t.Run("arc family path clip", func(t *testing.T) {
		arcFill := crdColor(30, 150, 80, 255)
		box := RectL{10, 10, 50, 50}
		start, end := PointL{50, 30}, PointL{30, 50}
		for _, tc := range []struct {
			name string
			rec  []byte
		}{
			{"ELLIPSE", emfRec(EMR_ELLIPSE, rectBody(RectL{8, 6, 52, 44}))},
			{"PIE", emfRec(EMR_PIE, arcBody(box, start, end))},
			{"CHORD", emfRec(EMR_CHORD, arcBody(box, start, end))},
			{"ARC", emfRec(EMR_ARC, arcBody(box, start, end))},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dev, e, img := regionHarness(t, w, h, 1)
				recs := append(cpsSolidBrush(41, arcFill), hxNullPen(), rawRec(EMR_BEGINPATH, nil), tc.rec)
				recs = append(recs, rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnCopy)))
				cpPlay(t, e, recs...)

				polys := e.dc.path.polygons()
				if len(polys) != 1 || len(polys[0]) < 3 {
					t.Fatalf("arc family recorded %d polygons, want 1 closed ring", len(polys))
				}
				n := e.dc.clipExpr
				if n == nil || n.op != gdiClipPath || n.path == nil || !n.path.evenOdd || len(n.path.rings) != 1 {
					t.Fatalf("arc clip snapshot invalid: %+v", n)
				}
				mask := cptOracle([][]cptPt{cpsCpt(polys[0])}, true, img.Bounds())
				if len(mask.set) == 0 || mask.ink.Empty() {
					t.Fatal("arc family oracle mask is empty")
				}
				if got := dev.inClipBounds(); got != mask.ink {
					t.Fatalf("inClipBounds = %v, want %v", got, mask.ink)
				}
				cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
				crdCheck(t, tc.name+" clip fill", img, cpsWantPainted(int(w), int(h), arcFill, mask.at))
			})
		}
	})
}

func TestClipPathStreamClipCombinationAndState(t *testing.T) {
	const w, h int32 = 60, 60
	white := color.RGBA{255, 255, 255, 255}
	fill := crdColor(190, 60, 70, 255)
	pathRect := RectL{10, 12, 44, 40}
	regionRect := RectL{24, 20, 56, 50}

	t.Run("legacy rect then SELECTCLIPPATH modes", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			mode uint32
		}{
			{"AND", uint32(RgnAnd)},
			{"OR", uint32(RgnOr)},
			{"XOR", uint32(RgnXor)},
			{"DIFF", uint32(RgnDiff)},
			{"COPY", uint32(RgnCopy)},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, e, img := regionHarness(t, w, h, 1)
				maskB := cptOracle([][]cptPt{cptRect(10, 12, 44, 40)}, true, img.Bounds())
				recs := append(cpsSolidBrush(41, fill), hxNullPen(), clipRectRec(EMR_INTERSECTCLIPRECT, regionRect))
				recs = append(recs, rawRec(EMR_BEGINPATH, nil), crdRect(pathRect), rawRec(EMR_ENDPATH, nil), clipSelectPathRec(tc.mode))
				cpPlay(t, e, recs...)

				n := e.dc.clipExpr
				if n == nil {
					t.Fatal("clip expression missing")
				}
				var allow func(x, y int) bool
				if tc.mode == uint32(RgnCopy) {
					if n.op != gdiClipPath || n.path == nil {
						t.Fatalf("COPY op=%v, want gdiClipPath", n.op)
					}
					allow = maskB.at
				} else {
					op := cpsCombineOp(tc.mode)
					if n.op != op || n.a == nil || n.b == nil {
						t.Fatalf("op=%v, want %v with two operands", n.op, op)
					}
					allow = cpsOpAllow(op, geomClipAllow(regionRect), maskB.at)
				}
				cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
				crdCheck(t, tc.name, img, cpsWantPainted(int(w), int(h), fill, allow))
			})
		}
	})

	t.Run("path copy then EXTSELECTCLIPRGN modes", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			mode uint32
		}{
			{"AND", uint32(RgnAnd)},
			{"OR", uint32(RgnOr)},
			{"XOR", uint32(RgnXor)},
			{"DIFF", uint32(RgnDiff)},
			{"COPY", uint32(RgnCopy)},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, e, img := cpsPathClipBase(t, w, h, fill, pathRect)
				maskB := cptOracle([][]cptPt{cptRect(10, 12, 44, 40)}, true, img.Bounds())
				data := encodeTestRegion([]RectL{regionRect})
				cpPlay(t, e, clipExtSelect(data, tc.mode, uint32(len(data)), 0))

				n := e.dc.clipExpr
				if n == nil {
					t.Fatal("clip expression missing after EXTSELECTCLIPRGN")
				}
				var allow func(x, y int) bool
				if tc.mode == uint32(RgnCopy) {
					if n.op != gdiClipRects || len(n.rects) != 1 || n.rects[0] != regionRect {
						t.Fatalf("COPY result = %+v, want rects [%v]", n, regionRect)
					}
					allow = geomClipAllow(regionRect)
				} else {
					op := cpsCombineOp(tc.mode)
					if n.op != op || n.a == nil || n.b == nil {
						t.Fatalf("op=%v, want %v with two operands", n.op, op)
					}
					allow = cpsOpAllow(op, maskB.at, geomClipAllow(regionRect))
				}
				cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
				crdCheck(t, tc.name, img, cpsWantPainted(int(w), int(h), fill, allow))
			})
		}
	})

	t.Run("rect records under path expression", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			typ    uint32
			op     gdiClipOp
			invert bool
		}{
			{"INTERSECT", EMR_INTERSECTCLIPRECT, gdiClipAnd, false},
			{"EXCLUDE", EMR_EXCLUDECLIPRECT, gdiClipDiff, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, e, img := cpsPathClipBase(t, w, h, fill, pathRect)
				maskB := cptOracle([][]cptPt{cptRect(10, 12, 44, 40)}, true, img.Bounds())
				cpPlay(t, e, clipRectRec(tc.typ, regionRect))
				n := e.dc.clipExpr
				if n == nil || n.op != tc.op || n.a == nil || n.b == nil {
					t.Fatalf("rect record result = %+v, want op %v", n, tc.op)
				}
				allowA := geomClipAllow(regionRect)
				allow := func(x, y int) bool { return maskB.at(x, y) && allowA(x, y) }
				if tc.invert {
					allow = func(x, y int) bool { return maskB.at(x, y) && !allowA(x, y) }
				}
				cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
				crdCheck(t, tc.name, img, cpsWantPainted(int(w), int(h), fill, allow))
			})
		}
	})

	t.Run("OFFSETCLIPRGN moves rect nodes but not path snapshots", func(t *testing.T) {
		t.Run("rect under path moves", func(t *testing.T) {
			_, e, img := cpsPathClipBase(t, w, h, fill, pathRect)
			maskB := cptOracle([][]cptPt{cptRect(10, 12, 44, 40)}, true, img.Bounds())
			r := RectL{24, 20, 54, 46}
			shifted := RectL{30, 16, 60, 42}
			cpPlay(t, e, clipRectRec(EMR_INTERSECTCLIPRECT, r), clipOffsetRec(6, -4))
			n := e.dc.clipExpr
			if n == nil || n.op != gdiClipAnd || n.a == nil || n.a.op != gdiClipPath || n.b == nil || n.b.op != gdiClipRects {
				t.Fatalf("offset result tree = %+v", n)
			}
			if len(n.b.rects) != 1 || n.b.rects[0] != shifted {
				t.Fatalf("offset rects = %v, want [%v]", n.b.rects, shifted)
			}
			allowA := geomClipAllow(shifted)
			allow := func(x, y int) bool { return maskB.at(x, y) && allowA(x, y) }
			cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
			crdCheck(t, "offset rect under path", img, cpsWantPainted(int(w), int(h), fill, allow))
		})

		t.Run("path only offset keeps mask", func(t *testing.T) {
			_, e, img := cpsPathClipBase(t, w, h, fill, pathRect)
			before := e.dc.clipExpr
			if before == nil || before.path == nil {
				t.Fatalf("missing path node: %+v", before)
			}
			maskB := cptOracle(cpsRegionCpt(before.path), true, img.Bounds())
			cpPlay(t, e, clipOffsetRec(7, -3))
			n := e.dc.clipExpr
			if n == nil || n == before {
				t.Fatal("OFFSETCLIPRGN must publish a new immutable node")
			}
			if n.op != gdiClipPath || n.path != before.path {
				t.Fatalf("path snapshot changed: op=%v samePath=%v", n.op, n.path == before.path)
			}
			cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
			crdCheck(t, "path offset", img, cpsWantPainted(int(w), int(h), fill, maskB.at))
		})

		t.Run("legacy rect offset moves", func(t *testing.T) {
			_, e, img := regionHarness(t, w, h, 1)
			r := RectL{24, 20, 54, 46}
			shifted := RectL{30, 16, 60, 42}
			recs := append(cpsSolidBrush(41, fill), hxNullPen(), clipRectRec(EMR_INTERSECTCLIPRECT, r), clipOffsetRec(6, -4))
			cpPlay(t, e, recs...)
			if e.dc.clipExpr != nil || e.dc.clip == nil || len(e.dc.clip.rects) == 0 {
				t.Fatalf("legacy clip state invalid: expr=%+v clip=%+v", e.dc.clipExpr, e.dc.clip)
			}
			cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
			crdCheck(t, "legacy offset", img, cpsWantPainted(int(w), int(h), fill, geomClipAllow(shifted)))
		})
	})

	t.Run("empty RgnCopy clears expression", func(t *testing.T) {
		_, e, img := cpsPathClipBase(t, w, h, fill, pathRect)
		cpPlay(t, e, clipExtSelect(nil, uint32(RgnCopy), 0, 0))
		if e.dc.clipExpr != nil || e.dc.clip != nil || e.dc.metaSet {
			t.Fatalf("clip not reset: expr=%+v clip=%+v metaSet=%v", e.dc.clipExpr, e.dc.clip, e.dc.metaSet)
		}
		cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
		crdCheck(t, "unclipped fill", img, cpsWantPainted(int(w), int(h), fill, nil))
		if img.RGBAAt(2, 2) != fill {
			t.Fatalf("corner pixel = %v, want fill", img.RGBAAt(2, 2))
		}
	})

	t.Run("SETMETARGN is a no-op under path expression", func(t *testing.T) {
		_, e, img := cpsPathClipBase(t, w, h, fill, pathRect)
		before := e.dc.clipExpr
		maskB := cptOracle([][]cptPt{cptRect(10, 12, 44, 40)}, true, img.Bounds())
		cpPlay(t, e, clipSetMetargnRec())
		if e.dc.clipExpr != before || e.dc.clip != nil || e.dc.metaSet {
			t.Fatalf("SETMETARGN altered path clip: expr=%p before=%p clip=%v metaSet=%v", e.dc.clipExpr, before, e.dc.clip, e.dc.metaSet)
		}
		cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
		crdCheck(t, "after SETMETARGN", img, cpsWantPainted(int(w), int(h), fill, maskB.at))
	})

	t.Run("SAVEDC RESTOREDC restores path clip and brush", func(t *testing.T) {
		red := crdColor(200, 40, 40, 255)
		green := crdColor(40, 170, 70, 255)
		blue := crdColor(50, 80, 210, 255)
		pathP := RectL{10, 8, 50, 50}
		r := RectL{28, 16, 46, 36}
		q := RectL{30, 40, 60, 60}
		_, e, img := regionHarness(t, w, h, 1)
		mask := cptOracle([][]cptPt{cptRect(10, 8, 50, 50)}, true, img.Bounds())

		recs := append(cpsSolidBrush(41, red), hxNullPen())
		recs = append(recs, rawRec(EMR_BEGINPATH, nil), crdRect(pathP), rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnCopy)))
		recs = append(recs, crdRect(RectL{0, 0, 30, 60}))
		cpPlay(t, e, recs...)
		if e.dc.clipExpr == nil || e.dc.clipExpr.op != gdiClipPath {
			t.Fatalf("path clip missing: %+v", e.dc.clipExpr)
		}

		allowRed := func(x, y int) bool { return mask.at(x, y) && x < 30 }
		want := cpsWantPainted(int(w), int(h), red, allowRed)
		crdCheck(t, "stage red", img, want)

		cpPlay(t, e, emfRec(EMR_SAVEDC, nil))
		if len(e.dc.stack) != 1 {
			t.Fatalf("saved DC stack depth = %d, want 1", len(e.dc.stack))
		}
		saved := e.dc.stack[0].clipExpr
		if saved == nil || saved.op != gdiClipPath {
			t.Fatalf("saved clip = %+v, want path node", saved)
		}

		recs = cpsSolidBrush(43, green)
		recs = append(recs, clipRectRec(EMR_INTERSECTCLIPRECT, r), crdRect(RectL{0, 0, w, h}))
		cpPlay(t, e, recs...)
		clipped := e.dc.clipExpr
		if clipped == nil || clipped == saved || clipped.op != gdiClipAnd {
			t.Fatalf("clipped expr = %+v, want new gdiClipAnd node", clipped)
		}
		if e.dc.brushColor() != green {
			t.Fatalf("brush = %v, want green %v", e.dc.brushColor(), green)
		}
		if img.RGBAAt(35, 25) != green || img.RGBAAt(29, 18) != green {
			t.Fatalf("green stage pixels = %v / %v, want green", img.RGBAAt(35, 25), img.RGBAAt(29, 18))
		}
		if img.RGBAAt(15, 20) != red {
			t.Fatalf("red remains pixel = %v, want red", img.RGBAAt(15, 20))
		}

		cpPlay(t, e, clipRestoreRec(-1))
		if len(e.dc.stack) != 0 {
			t.Fatalf("stack depth after restore = %d, want 0", len(e.dc.stack))
		}
		if e.dc.clipExpr != saved {
			t.Fatalf("restored clipExpr=%p, want saved %p", e.dc.clipExpr, saved)
		}
		if e.dc.brushColor() != red {
			t.Fatalf("restored brush = %v, want red %v", e.dc.brushColor(), red)
		}

		recs = cpsSolidBrush(45, blue)
		recs = append(recs, crdRect(q))
		cpPlay(t, e, recs...)

		allowGreen := func(x, y int) bool { return mask.at(x, y) && geomClipAllow(r)(x, y) }
		allowBlue := func(x, y int) bool { return mask.at(x, y) && geomClipAllow(q)(x, y) }
		want = cpsWantPainted(int(w), int(h), red, allowRed)
		geomFillOracle(want, [][]PointL{cpsFullRing(int(w), int(h))}, false, geomBrush{kind: "solid", color: green}, R2_COPYPEN, allowGreen)
		geomFillOracle(want, [][]PointL{cpsFullRing(int(w), int(h))}, false, geomBrush{kind: "solid", color: blue}, R2_COPYPEN, allowBlue)
		crdCheck(t, "after save/restore", img, want)
		if img.RGBAAt(15, 20) != red {
			t.Fatalf("(15,20) = %v, want red", img.RGBAAt(15, 20))
		}
		if img.RGBAAt(35, 25) != green {
			t.Fatalf("(35,25) = %v, want green", img.RGBAAt(35, 25))
		}
		if img.RGBAAt(40, 45) != blue {
			t.Fatalf("(40,45) = %v, want blue", img.RGBAAt(40, 45))
		}
		if img.RGBAAt(48, 12) != white || img.RGBAAt(5, 5) != white {
			t.Fatalf("exterior pixels = %v / %v, want white", img.RGBAAt(48, 12), img.RGBAAt(5, 5))
		}
	})
}

func TestClipPathStreamWidenClip(t *testing.T) {
	const w, h int32 = 60, 60
	white := color.RGBA{255, 255, 255, 255}

	t.Run("WIDENPATH clip snapshot is nonzero winding", func(t *testing.T) {
		fill := crdColor(120, 40, 200, 255)
		quads := []PointL{{10, 12}, {40, 12}, {40, 8}, {10, 8}, {38, 10}, {38, 40}, {42, 40}, {42, 10}}
		dev, e, img := regionHarness(t, w, h, 1)
		recs := [][]byte{
			crdSolidBrush(41, fill.R, fill.G, fill.B),
			crdSelect(41),
			crdPen(42, 4, 9, 9, 9),
			crdSelect(42),
			crdClipPolyFill(ALTERNATE),
			rawRec(EMR_BEGINPATH, nil),
			crdMoveTo(PointL{10, 10}),
			crdLineTo(PointL{40, 10}),
			crdLineTo(PointL{40, 40}),
			rawRec(EMR_ENDPATH, nil),
			rawRec(EMR_WIDENPATH, nil),
			clipSelectPathRec(uint32(RgnCopy)),
		}
		cpPlay(t, e, recs...)

		cpNeedState(t, e, true, false, 10)
		if e.dc.polyFillMode != ALTERNATE {
			t.Fatalf("polyFillMode = %v, want ALTERNATE", e.dc.polyFillMode)
		}
		n := e.dc.clipExpr
		if n == nil || n.op != gdiClipPath || n.path == nil {
			t.Fatalf("widen clip missing: %+v", n)
		}
		if n.path.evenOdd {
			t.Fatal("widened path snapshot must use nonzero winding")
		}
		if len(n.path.rings) != 2 {
			t.Fatalf("widened snapshot rings = %d, want 2", len(n.path.rings))
		}
		cpNeedQuads(t, "widen clip", e.dc.path.pts, quads)
		crdCheck(t, "SELECTCLIPPATH after WIDENPATH draws nothing", img, cpWhite(int(w), int(h)))

		cpPlay(t, e, hxNullPen())
		cpNeedState(t, e, true, false, 10)

		mask := cptOracle([][]cptPt{cpsCpt(quads[:4]), cpsCpt(quads[4:])}, false, img.Bounds())
		if len(mask.set) == 0 {
			t.Fatal("widened oracle mask is empty")
		}
		if got := dev.inClipBounds(); got != mask.ink {
			t.Fatalf("inClipBounds = %v, want %v", got, mask.ink)
		}

		cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
		crdCheck(t, "widened clip fill", img, cpsWantPainted(int(w), int(h), fill, mask.at))
		if img.RGBAAt(39, 11) != fill {
			t.Fatalf("overlap pixel = %v, want fill", img.RGBAAt(39, 11))
		}
		for _, p := range [][2]int{{8, 9}, {40, 7}, {41, 9}, {37, 20}, {43, 20}, {10, 13}} {
			if img.RGBAAt(p[0], p[1]) != white {
				t.Fatalf("exterior pixel %v = %v, want white", p, img.RGBAAt(p[0], p[1]))
			}
		}
		cpNeedState(t, e, true, false, 10)
	})

	t.Run("fill rule is snapshotted at install", func(t *testing.T) {
		fill := crdColor(30, 150, 180, 255)
		outer := []PointL{{8, 8}, {52, 8}, {52, 52}, {8, 52}}
		inner := []PointL{{20, 20}, {40, 20}, {40, 40}, {20, 40}}
		_, e, img := regionHarness(t, w, h, 1)
		recs := append(cpsSolidBrush(41, fill), hxNullPen(), crdClipPolyFill(ALTERNATE), rawRec(EMR_BEGINPATH, nil))
		recs = append(recs, geomFigure(outer, true)...)
		recs = append(recs, geomFigure(inner, true)...)
		recs = append(recs, rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnCopy)))
		cpPlay(t, e, recs...)

		n := e.dc.clipExpr
		if n == nil || n.op != gdiClipPath || n.path == nil || !n.path.evenOdd {
			t.Fatalf("clip snapshot = %+v, want even-odd path", n)
		}
		mask := cptOracle([][]cptPt{cpsCpt(outer), cpsCpt(inner)}, true, img.Bounds())
		if mask.at(30, 30) {
			t.Fatal("even-odd oracle must hollow the center")
		}

		cpPlay(t, e, crdClipPolyFill(WINDING))
		if e.dc.polyFillMode != WINDING {
			t.Fatalf("polyFillMode = %v, want WINDING", e.dc.polyFillMode)
		}
		if e.dc.clipExpr != n || !e.dc.clipExpr.path.evenOdd {
			t.Fatalf("installed snapshot changed after poly fill mode switch: %+v", e.dc.clipExpr)
		}

		cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
		crdCheck(t, "snapshotted even-odd fill", img, cpsWantPainted(int(w), int(h), fill, mask.at))
		if img.RGBAAt(30, 30) != white {
			t.Fatalf("center = %v, want white", img.RGBAAt(30, 30))
		}
		if img.RGBAAt(12, 12) != fill {
			t.Fatalf("ring body = %v, want fill", img.RGBAAt(12, 12))
		}
	})
}

func TestClipPathStreamTransformsAndScale(t *testing.T) {
	const w, h int32 = 60, 60
	white := color.RGBA{255, 255, 255, 255}

	t.Run("path snapshot is fixed when world transform changes", func(t *testing.T) {
		fill := crdColor(210, 120, 30, 255)
		dev, e, img := regionHarness(t, w, h, 1)
		recs := append(cpsSolidBrush(41, fill), hxNullPen())
		recs = append(recs, crdSetWorld(XForm{M11: 1, M22: 1, Dx: 8, Dy: 6}), rawRec(EMR_BEGINPATH, nil), crdRect(RectL{4, 4, 24, 20}), rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnCopy)))
		cpPlay(t, e, recs...)

		n := e.dc.clipExpr
		if n == nil || n.op != gdiClipPath || n.path == nil || !n.path.evenOdd || len(n.path.rings) != 1 {
			t.Fatalf("path clip snapshot invalid: %+v", n)
		}
		mask := cptOracle(cpsRegionCpt(n.path), true, img.Bounds())
		if mask.ink != image.Rect(12, 10, 32, 26) {
			t.Fatalf("device mask ink = %v, want (12,10)-(32,26)", mask.ink)
		}

		cpPlay(t, e, crdModifyWorld(XForm{M11: 1, M22: 1}, 1))
		if e.dc.hasWorld {
			t.Fatal("MODIFYWORLDTRANSFORM identity left hasWorld set")
		}
		if got := dev.inClipBounds(); got != mask.ink {
			t.Fatalf("inClipBounds after transform reset = %v, want %v", got, mask.ink)
		}

		cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
		crdCheck(t, "snapshot fill under identity", img, cpsWantPainted(int(w), int(h), fill, mask.at))
		for _, p := range [][2]int{{15, 15}, {20, 25}, {31, 25}} {
			if img.RGBAAt(p[0], p[1]) != fill {
				t.Fatalf("interior pixel %v = %v, want fill", p, img.RGBAAt(p[0], p[1]))
			}
		}
		for _, p := range [][2]int{{5, 5}, {20, 9}, {20, 26}, {11, 15}, {32, 15}, {35, 15}} {
			if img.RGBAAt(p[0], p[1]) != white {
				t.Fatalf("exterior pixel %v = %v, want white", p, img.RGBAAt(p[0], p[1]))
			}
		}
	})

	t.Run("gdiClipRects follow later transform changes", func(t *testing.T) {
		fill := crdColor(200, 100, 40, 255)
		r := RectL{10, 10, 30, 30}
		for _, tc := range []struct {
			name      string
			transform []byte
			want      RectL
		}{
			{"world-translate", crdSetWorld(XForm{M11: 1, M22: 1, Dx: 15, Dy: 8}), RectL{25, 18, 45, 38}},
			{"world-scale", crdSetWorld(XForm{M11: 2, M22: 2}), RectL{20, 20, 60, 60}},
			{"window-extent", crdWindowExt(2, 2), RectL{5, 5, 15, 15}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dev, e, img := regionHarness(t, w, h, 1)
				recs := append(cpsSolidBrush(41, fill), hxNullPen(), clipRectRec(EMR_INTERSECTCLIPRECT, r), tc.transform)
				cpPlay(t, e, recs...)
				if e.dc.clipExpr != nil {
					t.Fatalf("rect clip unexpectedly became an expression: %+v", e.dc.clipExpr)
				}
				if got, wantBounds := dev.inClipBounds(), image.Rect(int(tc.want.Left), int(tc.want.Top), int(tc.want.Right), int(tc.want.Bottom)); got != wantBounds {
					t.Fatalf("inClipBounds = %v, want %v", got, wantBounds)
				}
				cpPlay(t, e, crdRect(RectL{0, 0, w, h}))
				crdCheck(t, tc.name, img, cpsWantPainted(int(w), int(h), fill, geomClipAllow(tc.want)))
				if got := img.RGBAAt(int(tc.want.Left)+2, int(tc.want.Top)+2); got != fill {
					t.Fatalf("inside pixel = %v, want fill", got)
				}
				if got := img.RGBAAt(int(tc.want.Left)-1, int(tc.want.Top)+2); got != white {
					t.Fatalf("outside pixel = %v, want white", got)
				}
			})
		}
	})

	t.Run("path clip at pixelScale 2", func(t *testing.T) {
		fill := crdColor(70, 170, 90, 255)
		recs := append(cpsSolidBrush(41, fill), hxNullPen())
		recs = append(recs, rawRec(EMR_BEGINPATH, nil), crdRect(RectL{10, 8, 40, 30}), rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnCopy)))
		recs = append(recs, crdRect(RectL{0, 0, w, h}))
		dev, e, img := crdPlay(t, crdBounds(buildEMF(recs...), w, h), 2)
		if e.dc.pixelScale != 2 {
			t.Fatalf("pixelScale = %v, want 2", e.dc.pixelScale)
		}
		if img.Bounds() != image.Rect(0, 0, 120, 120) {
			t.Fatalf("image bounds = %v, want 120x120", img.Bounds())
		}
		n := e.dc.clipExpr
		if n == nil || n.op != gdiClipPath || n.path == nil || !n.path.evenOdd || len(n.path.rings) != 1 || len(n.path.rings[0]) != 4 {
			t.Fatalf("super-sampled clip snapshot invalid: %+v", n)
		}
		mask := cptOracle([][]cptPt{cptRect(20, 16, 80, 60)}, true, img.Bounds())
		if got := dev.inClipBounds(); got != mask.ink {
			t.Fatalf("inClipBounds = %v, want %v", got, mask.ink)
		}
		want := cpsWantPainted(120, 120, fill, mask.at)
		crdCheck(t, "2x path clip", img, want)
		for _, p := range [][2]int{{20, 16}, {25, 20}, {79, 59}} {
			if got := img.RGBAAt(p[0], p[1]); got != fill {
				t.Fatalf("device pixel %v = %v, want fill", p, got)
			}
		}
		for _, p := range [][2]int{{19, 20}, {80, 20}, {20, 15}, {20, 60}} {
			if got := img.RGBAAt(p[0], p[1]); got != white {
				t.Fatalf("device pixel %v = %v, want white", p, got)
			}
		}
	})

	t.Run("RenderToImage public API honours path clip", func(t *testing.T) {
		fill := crdColor(210, 40, 60, 255)
		recs := append(cpsSolidBrush(41, fill), hxNullPen())
		recs = append(recs, rawRec(EMR_BEGINPATH, nil), crdRect(RectL{40, 50, 160, 150}), rawRec(EMR_ENDPATH, nil), clipSelectPathRec(uint32(RgnCopy)))
		recs = append(recs, crdRect(RectL{0, 0, 200, 200}))
		out, err := RenderToImage(buildEMF(recs...), 200, 200)
		if err != nil {
			t.Fatalf("RenderToImage: %v", err)
		}
		if out == nil || out.Bounds() != image.Rect(0, 0, 200, 200) {
			t.Fatalf("output = %v, want 200x200", out)
		}
		inside := ColorRef{fill.R, fill.G, fill.B, 0}
		outside := ColorRef{255, 255, 255, 0}
		for _, p := range [][2]int{{100, 100}, {45, 55}, {155, 145}, {100, 60}, {100, 140}} {
			if got := rasterColorAt(out, p[0], p[1]); got != inside {
				t.Fatalf("pixel %v = %+v, want %+v", p, got, inside)
			}
		}
		for _, p := range [][2]int{{20, 20}, {100, 30}, {180, 100}, {100, 180}, {30, 100}} {
			if got := rasterColorAt(out, p[0], p[1]); got != outside {
				t.Fatalf("pixel %v = %+v, want white", p, got)
			}
		}
	})
}
