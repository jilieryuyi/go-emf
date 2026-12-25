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
	if !ContainsEMFPlus(data) || len(data) == 0 {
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

	hemf, _, _ := procSetEnhMetaFileBits.Call(uintptr(len(data)), uintptr(unsafe.Pointer(&data[0])))
	if hemf == 0 {
		return nil
	}
	defer procDeleteEnhMetaFile.Call(hemf)

	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdc, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdc == 0 {
		return nil
	}
	defer procDeleteDC.Call(hdc)

	bi := winBITMAPINFOHEADER{
		Size:     uint32(unsafe.Sizeof(winBITMAPINFOHEADER{})),
		Width:    int32(w),
		Height:   -int32(h), // top-down
		Planes:   1,
		BitCount: 32,
	}
	var bits unsafe.Pointer
	hbmp, _, _ := procCreateDIBSection.Call(
		hdc,
		uintptr(unsafe.Pointer(&bi)),
		0, // DIB_RGB_COLORS
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hbmp == 0 || bits == nil {
		return nil
	}
	defer procDeleteObject.Call(hbmp)

	old, _, _ := procSelectObject.Call(hdc, hbmp)
	if old == 0 {
		return nil
	}
	defer procSelectObject.Call(hdc, old)

	// 填白底，与 RasterDevice.beginPlayback 一致。
	pix := unsafe.Slice((*byte)(bits), w*h*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i+0] = 255 // B
		pix[i+1] = 255 // G
		pix[i+2] = 255 // R
		pix[i+3] = 255 // A
	}

	rc := winRECT{Left: 0, Top: 0, Right: int32(w), Bottom: int32(h)}
	ok, _, _ := procPlayEnhMetaFile.Call(hdc, hemf, uintptr(unsafe.Pointer(&rc)))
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
