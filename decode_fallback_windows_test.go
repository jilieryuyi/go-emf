//go:build windows

package emf

import (
	"encoding/binary"
	"image/color"
	"testing"
	"unsafe"
)

// gdiStub captures and restores every injectable GDI entry point.
type gdiStub struct {
	calls struct {
		set    int
		delete int
		getDC  int
		relDC  int
		cDC    int
		dDC    int
		dib    int
		sel    int
		dobj   int
		play   int
	}
	width  int32
	height int32
	bits   *byte
}

func stubGDI(t *testing.T, s *gdiStub) {
	t.Helper()
	origSet := gdiSetEnhMetaFileBits
	origDelete := gdiDeleteEnhMetaFile
	origGetDC := gdiGetDC
	origRelDC := gdiReleaseDC
	origCreateDC := gdiCreateCompatibleDC
	origDeleteDC := gdiDeleteDC
	origCreateDIB := gdiCreateDIBSection
	origSelect := gdiSelectObject
	origDeleteObj := gdiDeleteObject
	origPlay := gdiPlayEnhMetaFile
	t.Cleanup(func() {
		gdiSetEnhMetaFileBits = origSet
		gdiDeleteEnhMetaFile = origDelete
		gdiGetDC = origGetDC
		gdiReleaseDC = origRelDC
		gdiCreateCompatibleDC = origCreateDC
		gdiDeleteDC = origDeleteDC
		gdiCreateDIBSection = origCreateDIB
		gdiSelectObject = origSelect
		gdiDeleteObject = origDeleteObj
		gdiPlayEnhMetaFile = origPlay
	})

	gdiSetEnhMetaFileBits = func(_ []byte) uintptr {
		s.calls.set++
		return 1
	}
	gdiDeleteEnhMetaFile = func(uintptr) { s.calls.delete++ }
	gdiGetDC = func() uintptr {
		s.calls.getDC++
		return 2
	}
	gdiReleaseDC = func(uintptr) { s.calls.relDC++ }
	gdiCreateCompatibleDC = func(uintptr) uintptr {
		s.calls.cDC++
		return 3
	}
	gdiDeleteDC = func(uintptr) { s.calls.dDC++ }
	gdiCreateDIBSection = func(_ uintptr, bi *winBITMAPINFOHEADER, bits *unsafe.Pointer) uintptr {
		s.calls.dib++
		s.width = bi.Width
		s.height = bi.Height
		h := int(bi.Height)
		if h < 0 {
			h = -h
		}
		buf := make([]byte, int(bi.Width)*h*4)
		*bits = unsafe.Pointer(&buf[0])
		s.bits = &buf[0]
		return 4
	}
	gdiSelectObject = func(_, _ uintptr) uintptr {
		s.calls.sel++
		return 5
	}
	gdiDeleteObject = func(uintptr) { s.calls.dobj++ }
	gdiPlayEnhMetaFile = func(_, _ uintptr, rc *winRECT) uintptr {
		s.calls.play++
		if s.bits == nil || rc == nil {
			return 0
		}
		// Emulate GDI painting BGRX pixels: R=30, G=20, B=10.
		n := int(rc.Right-rc.Left) * int(rc.Bottom-rc.Top) * 4
		pix := unsafe.Slice(s.bits, n)
		for i := 0; i < n; i += 4 {
			pix[i+0] = 10
			pix[i+1] = 20
			pix[i+2] = 30
			pix[i+3] = 255
		}
		return 1
	}
}

func TestDecodeEMFPlusFallbackGuards(t *testing.T) {
	if img := decodeEMFPlusFallback([]byte{1, 2, 3}, 0, 0); img != nil {
		t.Fatalf("non-EMF+ = %#v", img)
	}
	if img := decodeEMFPlusFallback(nil, 0, 0); img != nil {
		t.Fatalf("nil = %#v", img)
	}

	// EMF+ marker present, but Parse rejects the broken signature.
	bad := buildEMFPlus()
	binary.LittleEndian.PutUint32(bad[40:], 0xDEADBEEF)
	if !ContainsEMFPlus(bad) {
		t.Fatal("expected ContainsEMFPlus to stay true")
	}
	s := &gdiStub{}
	stubGDI(t, s)
	if img := decodeEMFPlusFallback(bad, 0, 0); img != nil {
		t.Fatalf("parse failure = %#v", img)
	}
	if s.calls.set != 0 {
		t.Fatalf("GDI touched after parse failure: %+v", s.calls)
	}

	// Bounds of 1x1 are below the minimum raster size.
	tiny := buildEMFPlus()
	binary.LittleEndian.PutUint32(tiny[8:], 0)
	binary.LittleEndian.PutUint32(tiny[12:], 0)
	binary.LittleEndian.PutUint32(tiny[16:], 1)
	binary.LittleEndian.PutUint32(tiny[20:], 1)
	if img := decodeEMFPlusFallback(tiny, 0, 0); img != nil {
		t.Fatalf("tiny bounds = %#v", img)
	}
	if s.calls.set != 0 {
		t.Fatalf("GDI touched for tiny bounds: %+v", s.calls)
	}
}

func TestDecodeEMFPlusFallbackFailurePaths(t *testing.T) {
	data := buildEMFPlus()

	t.Run("setbits", func(t *testing.T) {
		s := &gdiStub{}
		stubGDI(t, s)
		gdiSetEnhMetaFileBits = func([]byte) uintptr { s.calls.set++; return 0 }
		if img := decodeEMFPlusFallback(data, 0, 0); img != nil {
			t.Fatalf("setbits = %#v", img)
		}
		if s.calls.delete != 0 {
			t.Fatal("deleted invalid handle")
		}
	})

	t.Run("getdc", func(t *testing.T) {
		s := &gdiStub{}
		stubGDI(t, s)
		gdiGetDC = func() uintptr { s.calls.getDC++; return 0 }
		if img := decodeEMFPlusFallback(data, 0, 0); img != nil {
			t.Fatalf("getdc = %#v", img)
		}
		if s.calls.delete != 1 || s.calls.relDC != 0 {
			t.Fatalf("calls=%+v", s.calls)
		}
	})

	t.Run("createdc", func(t *testing.T) {
		s := &gdiStub{}
		stubGDI(t, s)
		gdiCreateCompatibleDC = func(uintptr) uintptr { s.calls.cDC++; return 0 }
		if img := decodeEMFPlusFallback(data, 0, 0); img != nil {
			t.Fatalf("createdc = %#v", img)
		}
		if s.calls.relDC != 1 || s.calls.dDC != 0 {
			t.Fatalf("calls=%+v", s.calls)
		}
	})

	t.Run("dibsection_null_handle", func(t *testing.T) {
		s := &gdiStub{}
		stubGDI(t, s)
		gdiCreateDIBSection = func(uintptr, *winBITMAPINFOHEADER, *unsafe.Pointer) uintptr {
			s.calls.dib++
			return 0
		}
		if img := decodeEMFPlusFallback(data, 0, 0); img != nil {
			t.Fatalf("dibsection = %#v", img)
		}
		if s.calls.dDC != 1 || s.calls.dobj != 0 {
			t.Fatalf("calls=%+v", s.calls)
		}
	})

	t.Run("dibsection_nil_bits", func(t *testing.T) {
		s := &gdiStub{}
		stubGDI(t, s)
		gdiCreateDIBSection = func(uintptr, *winBITMAPINFOHEADER, *unsafe.Pointer) uintptr {
			s.calls.dib++
			return 4
		}
		if img := decodeEMFPlusFallback(data, 0, 0); img != nil {
			t.Fatalf("nil bits = %#v", img)
		}
		if s.calls.dobj != 0 {
			t.Fatalf("calls=%+v", s.calls)
		}
	})

	t.Run("selectobject", func(t *testing.T) {
		s := &gdiStub{}
		stubGDI(t, s)
		gdiSelectObject = func(uintptr, uintptr) uintptr { s.calls.sel++; return 0 }
		if img := decodeEMFPlusFallback(data, 0, 0); img != nil {
			t.Fatalf("select = %#v", img)
		}
		if s.calls.dobj != 1 {
			t.Fatalf("bitmap not released: %+v", s.calls)
		}
	})

	t.Run("play", func(t *testing.T) {
		s := &gdiStub{}
		stubGDI(t, s)
		gdiPlayEnhMetaFile = func(uintptr, uintptr, *winRECT) uintptr { s.calls.play++; return 0 }
		if img := decodeEMFPlusFallback(data, 0, 0); img != nil {
			t.Fatalf("play = %#v", img)
		}
		if s.calls.sel < 2 {
			t.Fatalf("old object not restored: %+v", s.calls)
		}
	})
}

func TestDecodeEMFPlusFallbackSuccess(t *testing.T) {
	s := &gdiStub{}
	stubGDI(t, s)

	img := decodeEMFPlusFallback(buildEMFPlus(), 0, 0)
	if img == nil {
		t.Fatal("fallback returned nil")
	}
	b := img.Bounds()
	if b.Dx() != 200 || b.Dy() != 200 {
		t.Fatalf("bounds = %v", b)
	}
	if s.width != 200 || s.height != -200 {
		t.Fatalf("DIB header = %dx%d", s.width, s.height)
	}
	c := color.RGBAModel.Convert(img.At(5, 7)).(color.RGBA)
	if c.R != 30 || c.G != 20 || c.B != 10 || c.A != 255 {
		t.Fatalf("pixel = %+v", c)
	}
	if s.calls.set != 1 || s.calls.delete != 1 || s.calls.relDC != 1 || s.calls.dDC != 1 || s.calls.dobj != 1 || s.calls.play != 1 {
		t.Fatalf("calls = %+v", s.calls)
	}
	// Old object restored after the DIB selection.
	if s.calls.sel != 2 {
		t.Fatalf("select calls = %d", s.calls.sel)
	}
}

func TestDecodeUsesFallbackForWhiteVector(t *testing.T) {
	s := &gdiStub{}
	stubGDI(t, s)

	img := Decode(buildEMFPlus(), 0, 0)
	if img == nil {
		t.Fatal("Decode returned nil")
	}
	if b := img.Bounds(); b.Dx() != 200 || b.Dy() != 200 {
		t.Fatalf("Decode bounds = %v", b)
	}
	c := color.RGBAModel.Convert(img.At(0, 0)).(color.RGBA)
	if c.R != 30 || c.G != 20 || c.B != 10 {
		t.Fatalf("Decode pixel = %+v", c)
	}
	if s.calls.play != 1 {
		t.Fatalf("fallback not played: %+v", s.calls)
	}
}

// TestGDIWrappersRealSyscalls drives the default (un-stubbed) syscall closures so
// the real GDI wrappers are exercised on Windows.
func TestGDIWrappersRealSyscalls(t *testing.T) {
	hdc := gdiGetDC()
	if hdc == 0 {
		t.Skip("GetDC returned NULL")
	}
	defer gdiReleaseDC(hdc)

	hemf := gdiSetEnhMetaFileBits(buildEMFPlus())
	if hemf == 0 {
		t.Skip("SetEnhMetaFileBits failed")
	}

	mem := gdiCreateCompatibleDC(hdc)
	if mem == 0 {
		gdiDeleteEnhMetaFile(hemf)
		t.Skip("CreateCompatibleDC failed")
	}

	bi := winBITMAPINFOHEADER{
		Size:     uint32(unsafe.Sizeof(winBITMAPINFOHEADER{})),
		Width:    4,
		Height:   -4,
		Planes:   1,
		BitCount: 32,
	}
	var bits unsafe.Pointer
	hbmp := gdiCreateDIBSection(mem, &bi, &bits)
	if hbmp != 0 {
		old := gdiSelectObject(mem, hbmp)
		if old != 0 {
			rc := winRECT{Left: 0, Top: 0, Right: 4, Bottom: 4}
			gdiPlayEnhMetaFile(mem, hemf, &rc)
			gdiSelectObject(mem, old)
		}
		gdiDeleteObject(hbmp)
	}
	gdiDeleteDC(mem)
	gdiDeleteEnhMetaFile(hemf)
}

