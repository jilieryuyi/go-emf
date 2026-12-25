package emf

import (
	"image"
	"image/color"
)

// Device receives decoded drawing primitives during EMF playback.
type Device interface {
	beginPlayback(e *EMF)
	endPlayback()
	setMaxSize(w, h float64)

	fillPolygon(points []PointL)
	strokePolyline(points []PointL)
	strokeBezier(points []PointL) // cubic: P0 then groups of (C1,C2,P)
	fillRect(r RectL)
	strokeRect(r RectL)
	fillEllipse(r RectL)
	strokeEllipse(r RectL)
	fillRoundRect(r RectL, corner SizeL)
	strokeRoundRect(r RectL, corner SizeL)
	drawArc(r RectL, start, end PointL, kind int)
	fillPath(dc *deviceContext)
	strokePath(dc *deviceContext)
	drawDIB(dest PointL, destSize SizeL, img image.Image)
	drawText(x, y float64, text string, dc *deviceContext)
	drawPixel(x, y float64, c ColorRef)
	// PatBlt helpers（EMR_BITBLT 无源位图时）。
	fillRectSolid(r RectL, c color.RGBA)
	invertRect(r RectL)
	xorRect(r RectL, c color.RGBA)
}
