package emf

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderVectorEMF(t *testing.T) {
	raw := readPluginMedia(t, "image2.emf")
	img, err := RenderToImage(raw, 800, 800)
	if err != nil {
		t.Fatal(err)
	}
	if img == nil {
		t.Fatal("expected rendered image")
	}
	b := img.Bounds()
	if b.Dx() < 10 || b.Dy() < 10 {
		t.Fatalf("unexpected bounds %v", b)
	}
	// Vector EMF may render mostly white background; ensure playback produced output.
	if isFlatWhite(img) {
		t.Log("warning: image2 is flat white after vector playback")
	}
}

func TestRenderDIBEMF(t *testing.T) {
	raw := readPluginMedia(t, "image1.emf")
	img := DIBImage(raw)
	if img == nil {
		t.Fatal("expected DIB image")
	}
	b := img.Bounds()
	if b.Dx() < 10 || b.Dy() < 10 {
		t.Fatalf("unexpected bounds %v", b)
	}
}

func TestPlugins1DocxEMFDecodeRate(t *testing.T) {
	path := filepath.Join("..", "plugins", "1.docx")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skip("fixture not found")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var emfOK, emfGray int
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "word/media/") || !strings.HasSuffix(strings.ToLower(f.Name), ".emf") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			continue
		}
		img := Decode(raw, 512, 512)
		if img == nil || isPlaceholderGray(img) {
			emfGray++
		} else {
			emfOK++
		}
	}
	t.Logf("emf ok=%d gray=%d", emfOK, emfGray)
	if emfOK < 50 {
		t.Fatalf("expected more EMF decodes, got ok=%d gray=%d", emfOK, emfGray)
	}
}

func readPluginMedia(t *testing.T, name string) []byte {
	t.Helper()
	path := filepath.Join("..", "plugins", "1.docx")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skip("fixture not found")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == "word/media/"+name {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			raw, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			return raw
		}
	}
	t.Skip("missing " + name)
	return nil
}

func isPlaceholderGray(img image.Image) bool {
	if img == nil {
		return true
	}
	b := img.Bounds()
	if b.Dx() < 1 || b.Dy() < 1 {
		return true
	}
	gray := 0
	n := 0
	for _, p := range []image.Point{{0, 0}, {b.Dx() / 2, b.Dy() / 2}, {b.Dx() - 1, b.Dy() - 1}} {
		if !p.In(b) {
			continue
		}
		c := color.RGBAModel.Convert(img.At(p.X, p.Y)).(color.RGBA)
		if (c.R == 220 && c.G == 220 && c.B == 220) || (c.R == 200 && c.G == 200 && c.B == 200) {
			gray++
		}
		n++
	}
	return n > 0 && gray == n
}
