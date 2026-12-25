package emf

import (
	"image"
	"image/color"
)

var _ Device = &emptyDevice{}

type emptyDevice struct{}

func (e *emptyDevice) beginPlayback(_ *EMF)                              {}
func (e *emptyDevice) endPlayback()                                      {}
func (e *emptyDevice) setMaxSize(_, _ float64)                           {}
func (e *emptyDevice) fillPolygon(_ []PointL)                            {}
func (e *emptyDevice) strokePolyline(_ []PointL)                         {}
func (e *emptyDevice) strokeBezier(_ []PointL)                           {}
func (e *emptyDevice) fillRect(_ RectL)                                  {}
func (e *emptyDevice) strokeRect(_ RectL)                                {}
func (e *emptyDevice) fillEllipse(_ RectL)                               {}
func (e *emptyDevice) strokeEllipse(_ RectL)                             {}
func (e *emptyDevice) fillRoundRect(_ RectL, _ SizeL)                    {}
func (e *emptyDevice) strokeRoundRect(_ RectL, _ SizeL)                  {}
func (e *emptyDevice) drawArc(_ RectL, _, _ PointL, _ int)               {}
func (e *emptyDevice) fillPath(_ *deviceContext)                         {}
func (e *emptyDevice) strokePath(_ *deviceContext)                       {}
func (e *emptyDevice) drawDIB(_ PointL, _ SizeL, _ image.Image)          {}
func (e *emptyDevice) drawText(_, _ float64, _ string, _ *deviceContext) {}
func (e *emptyDevice) drawPixel(_, _ float64, _ ColorRef)                {}
func (e *emptyDevice) fillRectSolid(_ RectL, _ color.RGBA)               {}
func (e *emptyDevice) invertRect(_ RectL)                                {}
func (e *emptyDevice) xorRect(_ RectL, _ color.RGBA)                     {}
