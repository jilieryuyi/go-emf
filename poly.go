package emf

import "encoding/binary"

// polyRecordError validates the fixed fields and variable-length arrays of the
// Polyline, Polygon, Bezier and PolyPoly record families. Limits apply to the
// declared Count fields, never to the available bytes of untrusted records.
//
// In addition to the explicit MS-EMF constraints, each PolyPoly group requires
// at least two points for polygon and polyline members (the matching GDI
// structure rules). The 16-bit BezierTo count must be a complete multiple of
// three. Unreferenced PolyPoly points are accepted as extra points and are not
// drawn. Errors come first so the message alone can be used for diagnostics.
func polyRecordError(typ uint32, rec []byte, limits Limits) (error, string) {
	var short bool
	var fixed, pointSize, countAt int
	switch typ {
	case EMR_POLYBEZIER, EMR_POLYGON, EMR_POLYLINE, EMR_POLYBEZIERTO, EMR_POLYLINETO:
		fixed, pointSize = 28, 8
	case EMR_POLYBEZIER16, EMR_POLYGON16, EMR_POLYLINE16, EMR_POLYBEZIERTO16, EMR_POLYLINETO16:
		fixed, pointSize, short = 28, 4, true
	case EMR_POLYPOLYGON, EMR_POLYPOLYLINE:
		fixed = 32
	case EMR_POLYPOLYGON16, EMR_POLYPOLYLINE16:
		fixed, short = 32, true
	default:
		return nil, ""
	}
	name := RecordName(typ)
	if len(rec) < fixed {
		return ErrInvalidEMF, "record smaller than minimum size"
	}
	lim := uint64(limits.normalized().MaxPoints)
	if typ == EMR_POLYPOLYGON || typ == EMR_POLYPOLYLINE || typ == EMR_POLYPOLYGON16 || typ == EMR_POLYPOLYLINE16 {
		nGroups := uint64(binary.LittleEndian.Uint32(rec[24:28]))
		nPts := uint64(binary.LittleEndian.Uint32(rec[28:32]))
		if nGroups > lim {
			return ErrResourceLimit, name + " group count exceeds MaxPoints"
		}
		if nPts > lim {
			return ErrResourceLimit, name + " point count exceeds MaxPoints"
		}
		if nGroups > uint64(len(rec)-32)/4 {
			return ErrTruncated, name + " point-count array truncated"
		}
		pointsOff := 32 + nGroups*4
		ptSize := uint64(8)
		if short {
			ptSize = 4
		}
		if nPts > (uint64(len(rec))-pointsOff)/ptSize {
			return ErrTruncated, name + " point array truncated"
		}
		var sum uint64
		for i := uint64(0); i < nGroups; i++ {
			c := uint64(binary.LittleEndian.Uint32(rec[32+i*4:]))
			if c < 2 {
				return ErrInvalidEMF, name + " group point count is less than 2"
			}
			if c > nPts-sum {
				return ErrInvalidEMF, name + " group point counts exceed Count"
			}
			sum += c
		}
		return nil, ""
	}
	countAt = 24
	n := uint64(binary.LittleEndian.Uint32(rec[countAt : countAt+4]))
	if n > lim {
		return ErrResourceLimit, name + " point count exceeds MaxPoints"
	}
	switch typ {
	case EMR_POLYBEZIER, EMR_POLYBEZIER16:
		if n < 4 || n%3 != 1 {
			return ErrInvalidEMF, name + " Count must be 1 + 3*n for one or more Bezier curves"
		}
	case EMR_POLYBEZIERTO:
		// MS-EMF requires complete three-point curves and ignores extra
		// trailing points for this 32-bit record.
		if n < 3 {
			return ErrInvalidEMF, name + " requires at least one three-point Bezier curve"
		}
	case EMR_POLYBEZIERTO16:
		if n < 3 || n%3 != 0 {
			return ErrInvalidEMF, name + " Count must be 3*n for one or more Bezier curves"
		}
	case EMR_POLYGON, EMR_POLYGON16:
		if n < 2 {
			return ErrInvalidEMF, name + " requires at least two vertices"
		}
	case EMR_POLYLINE, EMR_POLYLINE16:
		if n < 2 {
			return ErrInvalidEMF, name + " requires at least two points for line segments"
		}
	case EMR_POLYLINETO, EMR_POLYLINETO16:
		if n < 1 {
			return ErrInvalidEMF, name + " requires at least one point for a line"
		}
	}
	if n > (uint64(len(rec))-uint64(fixed))/uint64(pointSize) {
		return ErrTruncated, name + " point array truncated"
	}
	return nil, ""
}

// checkPolyRecord applies polyRecordError during playback. It returns ok=false
// when the record must not be drawn: strict mode also returns the ParseError,
// while compatibility mode records a diagnostic and returns a nil error.
func (e *EMF) checkPolyRecord(typ uint32, rec []byte) (ok bool, err error) {
	kind, msg := polyRecordError(typ, rec, e.opts.Limits)
	if msg == "" {
		return true, nil
	}
	if !e.opts.Strict {
		e.addDiagnostic(typ, msg)
		return false, nil
	}
	return false, malformed(kind, e.off, e.idx, typ, msg)
}
