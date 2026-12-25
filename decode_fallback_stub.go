//go:build !windows

package emf

import "image"

// decodeEMFPlusFallback：非 Windows 无系统 GDI 回放，保持 nil。
func decodeEMFPlusFallback(data []byte, maxW, maxH float64) image.Image {
	return nil
}
