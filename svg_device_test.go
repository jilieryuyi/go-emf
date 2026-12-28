package emf

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestSVGHelpers(t *testing.T) {
	var p svgPath
	if !p.empty() {
		t.Fatal("empty path reported non-empty")
	}
	p.moveTo(1, 2)
	if p.empty() {
		t.Fatal("path with point reported empty")
	}
	if got := escapeSVGAttr(`a"b&c<d`); !strings.Contains(got, "&quot;") || !strings.Contains(got, "&amp;") || !strings.Contains(got, "&lt;") {
		t.Fatalf("escapeSVGAttr = %q", got)
	}
	if got := escapeSVGText("a&b<c>d"); got != "a&amp;b&lt;c&gt;d" {
		t.Fatalf("escapeSVGText = %q", got)
	}
	if got := svgFontFamilyAttr(""); !strings.HasPrefix(got, "'Microsoft YaHei'") {
		t.Fatalf("default family = %q", got)
	}
	if got := svgFontFamilyAttr("O'Brien"); !strings.Contains(got, "&#39;") && !strings.Contains(got, "&amp;#39;") {
		t.Fatalf("quote escaping = %q", got)
	}
	if got := svgFontFamilyAttr("A<B>"); !strings.Contains(got, "&lt;") {
		t.Fatalf("font family escaping = %q", got)
	}
}

func TestSVGBeginEndAndState(t *testing.T) {
	d := NewSVGDevice()
	d.BeginPage(0, 0, 0)
	if d.scale != 150.0/72.0 {
		t.Fatalf("default dpi scale = %v", d.scale)
	}
	if d.width < 1 || d.height < 1 {
		t.Fatalf("min page size = %v x %v", d.width, d.height)
	}
	d.EndPage()
	d.Pop()

	d.BeginPage(100, 100, 72)
	d.SetDash([]float64{1, 2}, 1)
	d.Push()
	d.Pop()
	d.Pop()
	d.SetFillOpacity(0.5)
	d.SetStrokeOpacity(2)
	d.SetBlendMode(1)
	d.SetStrokeAdjust(true)
	d.MoveTo(0, 0)
	d.LineTo(10, 10)
	d.EndPath()
}

func TestSVGEmitPathBranches(t *testing.T) {
	d := NewSVGDevice()
	d.BeginPage(100, 100, 72) // scale = 1
	d.Stroke()                // empty path early return

	d.SetFillOpacity(0.5)
	d.SetFillRGB(1, 0, 0)
	d.SetBlendMode(1)
	d.SetLineWidth(0.25)
	d.MoveTo(0, 0)
	d.LineTo(10, 0)
	d.LineTo(10, 10)
	d.ClosePath()
	d.Fill(true)
	if !strings.Contains(d.body.String(), `fill-opacity="0.498`) {
		t.Fatalf("expected fill-opacity: %s", d.body.String())
	}
	if !strings.Contains(d.body.String(), `fill-rule="evenodd"`) {
		t.Fatalf("expected evenodd: %s", d.body.String())
	}
	if !strings.Contains(d.body.String(), `mix-blend-mode:multiply`) {
		t.Fatalf("expected blend style: %s", d.body.String())
	}

	// Non-even-odd fill and stroke with caps/joins/miter/dash.
	d.SetBlendMode(0)
	d.SetStrokeOpacity(0.5)
	d.SetStrokeRGB(0, 1, 0)
	d.SetStrokeAdjust(false)
	d.Rect(0, 0, 10, 10)
	d.Fill(false)
	if !strings.Contains(d.body.String(), `fill-rule="nonzero"`) {
		t.Fatalf("expected nonzero: %s", d.body.String())
	}
	d.Rect(0, 0, 10, 10)
	d.SetLineCap(1)
	d.SetLineJoin(1)
	d.SetMiterLimit(4)
	d.Stroke()
	if !strings.Contains(d.body.String(), `stroke-linecap="round"`) || !strings.Contains(d.body.String(), `stroke-linejoin="round"`) {
		t.Fatalf("round caps missing: %s", d.body.String())
	}
	if !strings.Contains(d.body.String(), `stroke-miterlimit="4"`) {
		t.Fatalf("miter limit missing: %s", d.body.String())
	}
	if !strings.Contains(d.body.String(), `stroke-opacity`) {
		t.Fatalf("stroke opacity missing: %s", d.body.String())
	}
	if !strings.Contains(d.body.String(), `stroke-width="0.5"`) {
		t.Fatalf("expected clamped 0.5 stroke width: %s", d.body.String())
	}

	d.Rect(0, 0, 10, 10)
	d.SetLineCap(2)
	d.SetLineJoin(2)
	d.SetMiterLimit(10)
	d.SetDash([]float64{1, 2}, 0.5)
	d.SetStrokeAdjust(true)
	d.Stroke()
	if !strings.Contains(d.body.String(), `stroke-linecap="square"`) || !strings.Contains(d.body.String(), `stroke-linejoin="bevel"`) {
		t.Fatalf("square/bevel missing: %s", d.body.String())
	}
	if !strings.Contains(d.body.String(), `stroke-dasharray="1 2"`) {
		t.Fatalf("dash missing: %s", d.body.String())
	}
	if !strings.Contains(d.body.String(), `stroke-width="1"`) {
		t.Fatalf("expected stroke-adjust 1 width: %s", d.body.String())
	}

	d.SetLineCap(0)
	d.SetLineJoin(0)
	d.SetDash(nil, 0)
	d.Rect(0, 0, 10, 10)
	d.FillStroke(false)
	d.Stroke()
	if !strings.Contains(d.body.String(), `fill="none"`) {
		t.Fatalf("fill none missing: %s", d.body.String())
	}
	d.EndPath()
}

func TestSVGPathDeviceBBox(t *testing.T) {
	d := NewSVGDevice()
	d.BeginPage(100, 100, 72)
	if _, _, ok := d.pathDeviceBBox(); ok {
		t.Fatal("empty path should not yield bbox")
	}
	d.ClosePath()
	if _, _, ok := d.pathDeviceBBox(); ok {
		t.Fatal("close-only path should not yield bbox")
	}
	d.path.clear()

	d.MoveTo(10, 10)
	d.CurveTo(20, 10, 30, 20, 40, 40)
	_, exact, ok := d.pathDeviceBBox()
	if !ok || exact {
		t.Fatalf("curve path exact=%v ok=%v", exact, ok)
	}
	d.path.clear()

	d.MoveTo(0, 0)
	d.LineTo(10, 0)
	d.LineTo(10, 10)
	_, exact, ok = d.pathDeviceBBox()
	if !ok || exact {
		t.Fatalf("triangle exact=%v ok=%v", exact, ok)
	}
	d.path.clear()

	d.MoveTo(0, 0)
	d.LineTo(10, 0)
	d.LineTo(5, 10)
	d.LineTo(0, 10)
	_, exact, ok = d.pathDeviceBBox()
	if !ok || exact {
		t.Fatalf("non-rect quad exact=%v ok=%v", exact, ok)
	}
	d.path.clear()

	d.MoveTo(0, 0)
	d.LineTo(10, 0)
	d.LineTo(10, 10)
	d.LineTo(0, 0)
	_, exact, ok = d.pathDeviceBBox()
	if !ok || exact {
		t.Fatalf("duplicate vertex exact=%v ok=%v", exact, ok)
	}
	d.path.clear()

	d.Rect(0, 0, 10, 10)
	if _, exact, ok = d.pathDeviceBBox(); !ok || !exact {
		t.Fatalf("rect exact=%v ok=%v", exact, ok)
	}
}

func TestSVGClipAndAttr(t *testing.T) {
	d := NewSVGDevice()
	d.BeginPage(100, 100, 72)
	d.Clip(false) // empty path ignored
	d.Rect(10, 10, 40, 40)
	d.Clip(false)
	d.SetBlendMode(1)
	d.Rect(0, 0, 5, 5)
	d.Fill(false)
	s := d.body.String()
	if !strings.Contains(s, `clip-path="url(#c1)"`) || !strings.Contains(s, `<clipPath id="c1"><rect`) {
		t.Fatalf("rect clip missing: %s", s)
	}
	d.Rect(0, 0, 5, 5)
	d.Fill(false) // reuse clip id

	// Path-based clip (non-rect) intersected with existing clip.
	d.MoveTo(20, 20)
	d.LineTo(80, 20)
	d.LineTo(50, 80)
	d.LineTo(20, 80)
	d.Clip(true)
	d.Rect(0, 0, 5, 5)
	d.Fill(false)
	if !strings.Contains(d.body.String(), `<clipPath id="c2" clipPathUnits="userSpaceOnUse">`) {
		t.Fatalf("path clip missing: %s", d.body.String())
	}
	if !strings.Contains(d.body.String(), `clip-rule="evenodd"`) {
		t.Fatalf("clip-rule evenodd missing: %s", d.body.String())
	}

	// Curve clip with nonzero rule.
	d.path.clear()
	d.MoveTo(0, 0)
	d.CurveTo(10, 0, 10, 10, 0, 10)
	d.Clip(false)
	d.Rect(0, 0, 5, 5)
	d.Fill(false)
	if !strings.Contains(d.body.String(), `clip-rule="nonzero"`) {
		t.Fatalf("clip-rule nonzero missing: %s", d.body.String())
	}

	// clipAttr with no clip.
	e := NewSVGDevice()
	e.BeginPage(100, 100, 72)
	if e.clipAttr() != "" {
		t.Fatal("expected empty clip attr")
	}
}

func TestSVGDrawImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	fillRectColor(img, color.RGBA{R: 255, A: 255})

	d := NewSVGDevice()
	d.BeginPage(100, 100, 72)
	d.DrawImage(nil, 10, 0, 0, 10, 0, 0)
	d.DrawImage(img, 0, 0, 0, 0, 0, 0)

	bad := image.NewRGBA(image.Rect(0, 0, 0, 0))
	d.DrawImage(bad, 10, 0, 0, 10, 0, 0)

	d.Rect(0, 0, 50, 50)
	d.Clip(false)
	d.SetBlendMode(2)
	d.DrawImage(img, 10, 0, 0, 10, 5, 5)
	s := d.body.String()
	if !strings.Contains(s, `data:image/png;base64,`) {
		t.Fatalf("missing png data uri: %s", s)
	}
	if !strings.Contains(s, `clip-path="url(#c1)"`) || !strings.Contains(s, `mix-blend-mode:screen`) {
		t.Fatalf("clip/blend attrs missing: %s", s)
	}

	// Degenerate transform (zero size).
	d.SetBlendMode(0)
	d.DrawImage(img, 0, 0, 0, 0, 0, 0)
}

func TestSVGDrawText(t *testing.T) {
	d := NewSVGDevice()
	d.BeginPage(100, 100, 72)
	d.DrawText("", 12, color.RGBA{A: 255}, 1, 0, 0, 1, 0, 0)
	d.DrawText("hi", 12, color.RGBA{R: 255, A: 255}, 1, 0, 0, 1, 0, 0)
	d.DrawTextStyled("x", 12, color.RGBA{A: 255}, "", false, false, 1, 0, 0, 1, 0, 0)
	if !strings.Contains(d.body.String(), `font-family="'Microsoft YaHei'`) {
		t.Fatalf("default font family missing: %s", d.body.String())
	}

	d.DrawTextStyled("a<b", 12, color.RGBA{A: 0}, "Arial", true, true, 1, 0, 0, 1, 0, 0)
	s := d.body.String()
	if !strings.Contains(s, `fill="none"`) || !strings.Contains(s, `opacity="0"`) {
		t.Fatalf("transparent fill missing: %s", s)
	}
	if !strings.Contains(s, `font-weight="bold"`) || !strings.Contains(s, `font-style="italic"`) {
		t.Fatalf("bold/italic missing: %s", s)
	}
	if !strings.Contains(s, `a&lt;b`) {
		t.Fatalf("text escape missing: %s", s)
	}

	d.DrawTextStyled("half", 0.001, color.RGBA{R: 255, G: 0, B: 0, A: 128}, "Arial", false, false, 1, 0.1, 0, 1, 0, 0)
	s = d.body.String()
	if !strings.Contains(s, `fill-opacity=`) {
		t.Fatalf("fill-opacity missing: %s", s)
	}
	if !strings.Contains(s, `transform="rotate(`) {
		t.Fatalf("rotate missing: %s", s)
	}
	if !strings.Contains(s, `font-size="1"`) {
		t.Fatalf("font-size clamp missing: %s", s)
	}

	// Clip attr on text.
	d.Rect(0, 0, 50, 50)
	d.Clip(false)
	d.DrawText("clipped", 12, color.RGBA{A: 255}, 1, 0, 0, 1, 0, 0)
	if !strings.Contains(d.body.String(), `clip-path="url(#c1)"`) {
		t.Fatalf("text clip missing: %s", d.body.String())
	}
}

func TestSVGBytes(t *testing.T) {
	d := NewSVGDevice()
	d.BeginPage(50, 50, 72)
	d.Rect(0, 0, 10, 10)
	d.Fill(false)
	b := d.Bytes()
	if !strings.Contains(string(b), "<svg") || !strings.Contains(string(b), "</svg>") {
		t.Fatalf("unexpected svg: %s", b)
	}
	b2 := d.Bytes()
	if string(b) != string(b2) {
		t.Fatal("Bytes should be stable")
	}
}

func TestSVGBlendModeName(t *testing.T) {
	want := map[int]string{
		1: "multiply", 2: "screen", 3: "overlay", 4: "darken", 5: "lighten",
		6: "color-dodge", 7: "color-burn", 8: "hard-light", 9: "soft-light",
		10: "difference", 11: "exclusion", 12: "hue", 13: "saturation",
		14: "color", 15: "luminosity",
	}
	for k, v := range want {
		if got := blendModeName(k); got != v {
			t.Fatalf("blendModeName(%d) = %q want %q", k, got, v)
		}
	}
	for _, k := range []int{0, 16, -1} {
		if got := blendModeName(k); got != "" {
			t.Fatalf("blendModeName(%d) = %q want empty", k, got)
		}
	}
}

func fillRectColor(img *image.RGBA, c color.RGBA) {
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}
