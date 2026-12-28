//go:build windows

package emf

import (
	"image"
	"image/color"
	"syscall"
	"unsafe"
)

var (
	modGdi32  = syscall.NewLazyDLL("gdi32.dll")
	modUser32 = syscall.NewLazyDLL("user32.dll")

	procSetEnhMetaFileBits = modGdi32.NewProc("SetEnhMetaFileBits")
	procDeleteEnhMetaFile  = modGdi32.NewProc("DeleteEnhMetaFile")
	procPlayEnhMetaFile    = modGdi32.NewProc("PlayEnhMetaFile")
	procCreateCompatibleDC = modGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = modGdi32.NewProc("DeleteDC")
	procCreateDIBSection   = modGdi32.NewProc("CreateDIBSection")
	procSelectObject       = modGdi32.NewProc("SelectObject")
	procDeleteObject       = modGdi32.NewProc("DeleteObject")
	procGetDC              = modUser32.NewProc("GetDC")
	procReleaseDC          = modUser32.NewProc("ReleaseDC")
)

// 以函数变量封装 GDI 调用，便于测试注入失败（返回 0）分支；保持纯 syscall，不引入 cgo。
var (
	gdiSetEnhMetaFileBits = func(data []byte) uintptr {
		r, _, _ := procSetEnhMetaFileBits.Call(uintptr(len(data)), uintptr(unsafe.Pointer(&data[0])))
		return r
	}
	gdiDeleteEnhMetaFile = func(hemf uintptr) {
		procDeleteEnhMetaFile.Call(hemf)
	}
	gdiGetDC = func() uintptr {
		r, _, _ := procGetDC.Call(0)
		return r
	}
	gdiReleaseDC = func(hdc uintptr) {
		procReleaseDC.Call(0, hdc)
	}
	gdiCreateCompatibleDC = func(hdc uintptr) uintptr {
		r, _, _ := procCreateCompatibleDC.Call(hdc)
		return r
	}
	gdiDeleteDC = func(hdc uintptr) {
		procDeleteDC.Call(hdc)
	}
	gdiCreateDIBSection = func(hdc uintptr, bi *winBITMAPINFOHEADER, bits *unsafe.Pointer) uintptr {
		r, _, _ := procCreateDIBSection.Call(
			hdc,
			uintptr(unsafe.Pointer(bi)),
			0, // DIB_RGB_COLORS
			uintptr(unsafe.Pointer(bits)),
			0,
			0,
		)
		return r
	}
	gdiSelectObject = func(hdc, obj uintptr) uintptr {
		r, _, _ := procSelectObject.Call(hdc, obj)
		return r
	}
	gdiDeleteObject = func(obj uintptr) {
		procDeleteObject.Call(obj)
	}
	gdiPlayEnhMetaFile = func(hdc, hemf uintptr, rc *winRECT) uintptr {
		r, _, _ := procPlayEnhMetaFile.Call(hdc, hemf, uintptr(unsafe.Pointer(rc)))
		return r
	}
)

type winRECT struct {
	Left, Top, Right, Bottom int32
}

type winBITMAPINFOHEADER struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// decodeEMFPlusFallback 在纯 Go 回放得到白底且存在 EMF+（MS-EMFPLUS，经 EMR_COMMENT
// 嵌入）时，用 Windows GDI PlayEnhMetaFile 栅格化。ECMA-376 a:blip/@r:embed 指向的
// EMF 常以 EMF+ 绘制；丢弃会导致工作表仅靠单元格 patternFill 显示，标题行红条/块高
// 与 WPS（系统回放 EMF+）不一致。
func decodeEMFPlusFallback(data []byte, maxW, maxH float64) image.Image {
	if !ContainsEMFPlus(data) {
		return nil
	}
	e, err := Parse(data, nil)
	if err != nil {
		return nil
	}
	w, h := e.OutputSize(maxW, maxH)
	if w < 2 || h < 2 {
		return nil
	}

	hemf := gdiSetEnhMetaFileBits(data)
	if hemf == 0 {
		return nil
	}
	defer gdiDeleteEnhMetaFile(hemf)

	hdcScreen := gdiGetDC()
	if hdcScreen == 0 {
		return nil
	}
	defer gdiReleaseDC(hdcScreen)

	hdc := gdiCreateCompatibleDC(hdcScreen)
	if hdc == 0 {
		return nil
	}
	defer gdiDeleteDC(hdc)

	bi := winBITMAPINFOHEADER{
		Size:     uint32(unsafe.Sizeof(winBITMAPINFOHEADER{})),
		Width:    int32(w),
		Height:   -int32(h), // top-down
		Planes:   1,
		BitCount: 32,
	}
	var bits unsafe.Pointer
	hbmp := gdiCreateDIBSection(hdc, &bi, &bits)
	if hbmp == 0 || bits == nil {
		return nil
	}
	defer gdiDeleteObject(hbmp)

	old := gdiSelectObject(hdc, hbmp)
	if old == 0 {
		return nil
	}
	defer gdiSelectObject(hdc, old)

	// 填白底，与 RasterDevice.beginPlayback 一致。
	pix := unsafe.Slice((*byte)(bits), w*h*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i+0] = 255 // B
		pix[i+1] = 255 // G
		pix[i+2] = 255 // R
		pix[i+3] = 255 // A
	}

	rc := winRECT{Left: 0, Top: 0, Right: int32(w), Bottom: int32(h)}
	ok := gdiPlayEnhMetaFile(hdc, hemf, &rc)
	if ok == 0 {
		return nil
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			img.SetRGBA(x, y, color.RGBA{
				R: pix[i+2],
				G: pix[i+1],
				B: pix[i+0],
				A: 255,
			})
		}
	}
	return img
}
