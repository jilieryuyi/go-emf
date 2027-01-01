package emf

import (
	"encoding/binary"
	"fmt"
)

// fixedGeomRecordSize returns the fixed fields shared by the record header,
// geometry, pixel and path-bracket playback records.
func fixedGeomRecordSize(typ uint32) int {
	switch typ {
	case EMR_MOVETOEX, EMR_LINETO:
		return 16
	case EMR_SETPIXELV:
		return 20
	case EMR_ELLIPSE, EMR_RECTANGLE, EMR_FILLPATH, EMR_STROKEANDFILLPATH, EMR_STROKEPATH:
		return 24
	case EMR_ROUNDRECT:
		return 32
	case EMR_BEGINPATH, EMR_ENDPATH, EMR_CLOSEFIGURE, EMR_FLATTENPATH, EMR_WIDENPATH, EMR_ABORTPATH:
		return 8
	}
	return 0
}

// frameFixedGeomRecord validates Type/Size framing before a handler may draw
// or mutate DC/path state. Declared bytes beyond the fixed fields are ignored,
// as in playStateRecord. A nil slice with a nil error means a compatible-mode
// diagnostic was recorded and the record must be skipped.
func (e *EMF) frameFixedGeomRecord(typ uint32, rec []byte, required int) ([]byte, error) {
	fail := func(kind error, msg string) ([]byte, error) {
		if !e.opts.Strict {
			e.addDiagnostic(typ, msg)
			return nil, nil
		}
		return nil, malformed(kind, e.off, e.idx, typ, msg)
	}
	name := RecordName(typ)
	if len(rec) < required {
		return fail(ErrTruncated, name+" record truncated")
	}
	declared := binary.LittleEndian.Uint32(rec[4:8])
	if declared%4 != 0 {
		return fail(ErrInvalidEMF, name+" record Size is not 4-byte aligned")
	}
	if declared < uint32(required) {
		return fail(ErrInvalidEMF, name+" record Size is smaller than its fixed fields")
	}
	if uint64(declared) > uint64(len(rec)) {
		return fail(ErrTruncated, name+" record Size exceeds available data")
	}
	return rec[:int(declared)], nil
}

func (e *EMF) playFixedGeomRecord(typ uint32, rec []byte) error {
	required := fixedGeomRecordSize(typ)
	if required == 0 {
		if e.opts.Strict {
			return malformed(ErrInvalidEMF, e.off, e.idx, typ, "unknown fixed geometry record")
		}
		e.addDiagnostic(typ, "unknown fixed geometry record")
		return nil
	}
	rec, err := e.frameFixedGeomRecord(typ, rec, required)
	if err != nil || rec == nil {
		return err
	}
	switch typ {
	case EMR_MOVETOEX:
		e.dc.current = readPointL(rec, 8)
		if e.dc.inPath {
			e.dc.path.moveTo(e.dc.current)
		}
	case EMR_LINETO:
		pt := readPointL(rec, 8)
		if e.dc.inPath {
			e.dc.path.lineTo(pt)
		} else {
			e.dev.strokePolyline([]PointL{e.dc.current, pt})
		}
		e.dc.current = pt
	case EMR_BEGINPATH:
		e.dc.inPath = true
		e.dc.path.reset()
	case EMR_ENDPATH:
		e.dc.inPath = false
	case EMR_ABORTPATH:
		e.dc.path.reset()
		e.dc.inPath = false
	case EMR_CLOSEFIGURE:
		e.dc.path.closeFigure()
	case EMR_FLATTENPATH:
		e.playFlattenPath()
	case EMR_WIDENPATH:
		e.playWidenPath()
	case EMR_FILLPATH:
		e.dev.fillPath(&e.dc)
		e.dc.path.reset()
		e.dc.inPath = false
	case EMR_STROKEANDFILLPATH:
		e.dev.fillPath(&e.dc)
		e.dev.strokePath(&e.dc)
		e.dc.path.reset()
		e.dc.inPath = false
	case EMR_STROKEPATH:
		e.dev.strokePath(&e.dc)
		e.dc.path.reset()
		e.dc.inPath = false
	case EMR_RECTANGLE, EMR_ELLIPSE, EMR_ROUNDRECT:
		r := readRectL(rec, 8)
		var c SizeL
		if typ == EMR_ROUNDRECT {
			c = readSizeL(rec, 24)
		}
		// BEGINPATH…ENDPATH 期间这些记录只把几何写入 DC 路径，不立即绘制，
		// 也不参考当前笔/画刷（笔和画刷只在 FILLPATH/STROKEPATH 时生效）。
		if e.dc.inPath {
			e.dc.path.clearWidened()
			switch typ {
			case EMR_RECTANGLE:
				e.dc.path.appendFigure([]PointL{{r.Left, r.Top}, {r.Right, r.Top}, {r.Right, r.Bottom}, {r.Left, r.Bottom}}, true)
			case EMR_ELLIPSE:
				if !r.Empty() {
					e.dc.path.appendFigure(ellipsePolygon(r, 72), true)
				}
			default:
				if !r.Empty() {
					e.dc.path.appendFigure(roundRectPolygon(r, c), true)
				}
			}
			break
		}
		switch {
		case typ == EMR_RECTANGLE && e.dc.hasBrush():
			e.dev.fillRect(r)
		case typ == EMR_ELLIPSE && e.dc.hasBrush():
			e.dev.fillEllipse(r)
		case typ == EMR_ROUNDRECT && e.dc.hasBrush():
			e.dev.fillRoundRect(r, c)
		}
		if e.dc.hasPen() {
			switch typ {
			case EMR_RECTANGLE:
				e.dev.strokeRect(r)
			case EMR_ELLIPSE:
				e.dev.strokeEllipse(r)
			default:
				e.dev.strokeRoundRect(r, c)
			}
		}
	case EMR_SETPIXELV:
		col := readColorRef(rec, 16)
		if !validColorRefReserved(col.Reserved) {
			// 0x00 直色、0x01 PALETTEINDEX、0x02 PALETTERGB、0x10 兼容直色。
			msg := fmt.Sprintf("invalid ColorRef Reserved 0x%02X", col.Reserved)
			if e.opts.Strict {
				return malformed(ErrInvalidEMF, e.off, e.idx, typ, msg)
			}
			e.addDiagnostic(typ, msg)
			return nil
		}
		pt := readPointL(rec, 8)
		x, y := e.dc.toDevicePoint(pt)
		e.dev.drawPixel(x, y, col)
	}
	return nil
}
