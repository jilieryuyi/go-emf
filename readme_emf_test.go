package emf

import (
	"image"
	"image/color"
	"os"
	"testing"
)

func TestRenderReadmeSheetBackgroundEMF(t *testing.T) {
	raw, err := os.ReadFile(`../.cache/image2.emf`)
	if err != nil {
		t.Skip(err)
	}
	img, err := RenderToImage(raw, 800, 800)
	if err != nil {
		t.Fatal(err)
	}
	if img == nil {
		t.Fatal("nil image")
	}
	b := img.Bounds()
	t.Logf("bounds=%v", b)
	// sample corners / title area
	for _, p := range []image.Point{{0, 0}, {10, 10}, {40, 20}, {b.Dx() / 2, b.Dy() / 2}, {5, 5}} {
		c := color.RGBAModel.Convert(img.At(b.Min.X+p.X, b.Min.Y+p.Y)).(color.RGBA)
		t.Logf("at%v=%v", p, c)
	}
	dib := ExtractLargestBitmap(raw)
	if dib != nil {
		db := dib.Bounds()
		t.Logf("embedded DIB %v", db)
	} else {
		t.Log("no embedded DIB")
	}
	if !ContainsEMFPlus(raw) {
		t.Fatal("expected EMF+ comments in Readme background metafile")
	}
	dec := Decode(raw, 800, 800)
	if dec == nil {
		t.Fatal("Decode returned nil")
	}
	if isFlatWhite(dec) {
		t.Fatal("Decode still flat white — title background pic will be skipped")
	}
	// 红条约在左上：EMF+ GDI 回退后应出现非白像素（对标 WPS 标题块）。
	db := dec.Bounds()
	foundRed := false
	for y := db.Min.Y; y < db.Min.Y+60 && y < db.Max.Y; y++ {
		for x := db.Min.X; x < db.Min.X+40 && x < db.Max.X; x++ {
			c := color.RGBAModel.Convert(dec.At(x, y)).(color.RGBA)
			if c.R > 200 && c.G < 80 && c.B < 80 {
				foundRed = true
				break
			}
		}
	}
	if !foundRed {
		t.Fatal("expected red title accent in decoded EMF+")
	}
}
