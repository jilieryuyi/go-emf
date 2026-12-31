package emf

import (
	"encoding/binary"
	"fmt"
	"math"
)

// playStateRecord validates and commits the fixed-width DC state records of
// MS-EMF §2.3.11. A rejection leaves the whole DC unchanged. Bytes beyond the
// fixed fields (including alignment padding) are ignored as §2.3 requires.
func (e *EMF) playStateRecord(typ uint32, rec []byte) error {
	required := stateRecordFixedSize(typ)
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(typ, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, typ, msg)
	}
	if required == 0 {
		return fail(ErrInvalidEMF, "unknown state record")
	}
	if len(rec) < required {
		return fail(ErrTruncated, RecordName(typ)+" record truncated")
	}
	declared := binary.LittleEndian.Uint32(rec[4:8])
	if declared%4 != 0 {
		return fail(ErrInvalidEMF, RecordName(typ)+" record Size is not 4-byte aligned")
	}
	if declared < uint32(required) {
		return fail(ErrInvalidEMF, RecordName(typ)+" record Size is smaller than its fixed fields")
	}
	if uint64(declared) > uint64(len(rec)) {
		return fail(ErrTruncated, RecordName(typ)+" record Size exceeds available data")
	}
	// Direct playRecord callers may supply bytes after this record. Only the
	// declared record participates; scanRecords already slices this extent.
	rec = rec[:int(declared)]

	switch typ {
	case EMR_SETMAPMODE, EMR_SETBKMODE, EMR_SETPOLYFILLMODE, EMR_SETROP2,
		EMR_SETSTRETCHBLTMODE, EMR_SETTEXTALIGN, EMR_SETMITERLIMIT,
		EMR_SETMAPPERFLAGS, EMR_SETLAYOUT, EMR_SETICMMODE:
		v := binary.LittleEndian.Uint32(rec[8:12])
		switch typ {
		case EMR_SETMAPMODE:
			if v < MM_TEXT || v > MM_ANISOTROPIC {
				return fail(ErrInvalidEMF, fmt.Sprintf("invalid MapMode %d", v))
			}
			e.dc.mapMode = v
			return nil
		case EMR_SETBKMODE:
			if v != 1 && v != 2 { // TRANSPARENT, OPAQUE
				return fail(ErrInvalidEMF, fmt.Sprintf("invalid BackgroundMode %d", v))
			}
			e.dc.bkMode = v
			return nil
		case EMR_SETPOLYFILLMODE:
			if v != ALTERNATE && v != WINDING {
				return fail(ErrInvalidEMF, fmt.Sprintf("invalid PolygonFillMode %d", v))
			}
			e.dc.polyFillMode = v
			return nil
		case EMR_SETROP2:
			// [MS-WMF] §2.1.1.2 BinaryRasterOperation, 1..16.
			if v < R2_BLACK || v > R2_WHITE {
				return fail(ErrInvalidEMF, fmt.Sprintf("invalid BinaryRasterOperation %d", v))
			}
			e.dc.rop2 = v
			return nil
		case EMR_SETICMMODE:
			if v < 1 || v > 4 { // ICM_OFF, ICM_ON, ICM_QUERY, ICM_DONE_OUTSIDEDC
				return fail(ErrInvalidEMF, fmt.Sprintf("invalid ICMMode %d", v))
			}
			e.dc.icmMode = v
			return nil
		case EMR_SETSTRETCHBLTMODE:
			// MS-EMF §2.3.11.24: the mode MAY be a StretchMode value, so
			// unrecognised uint32 values are preserved rather than malformed.
			e.dc.stretchMode = v
			return nil
		case EMR_SETTEXTALIGN:
			// Horizontal and VerticalTextAlignmentMode share bit positions;
			// the applicable mask depends on the font's baseline. No hard
			// mask rule is inferred here; the full mask is preserved.
			e.dc.textAlign = v
			return nil
		case EMR_SETMITERLIMIT:
			// Windows GDI accepts a FLOAT here (MS-EMF footnote 90). Preserve
			// every bit pattern; no finite, sign, or range MUST is imposed.
			e.dc.miterLimit = float64(math.Float32frombits(v))
			return nil
		case EMR_SETMAPPERFLAGS:
			// The table defines 0 and 1; it does not prohibit other bits.
			e.dc.mapperFlags = v
			return nil
		case EMR_SETLAYOUT:
			// LAYOUT_RTL and LAYOUT_BITMAPORIENTATIONPRESERVED may combine.
			// Rendering of the saved layout/mirroring state is not implemented.
			e.dc.layout = v
			return nil
		}
		return nil

	case EMR_SETARCDIRECTION:
		v := binary.LittleEndian.Uint32(rec[8:12])
		if v != AD_COUNTERCLOCKWISE && v != AD_CLOCKWISE {
			return fail(ErrInvalidEMF, "invalid ArcDirection")
		}
		e.dc.arcDir = v
		return nil

	case EMR_SETBKCOLOR, EMR_SETTEXTCOLOR:
		c := readColorRef(rec, 8)
		if !validColorRefReserved(c.Reserved) {
			// 0x00 直色、0x01 PALETTEINDEX、0x02 PALETTERGB、0x10 直色画刷兼容。
			return fail(ErrInvalidEMF, fmt.Sprintf("invalid ColorRef Reserved 0x%02X", c.Reserved))
		}
		if typ == EMR_SETBKCOLOR {
			e.dc.bkColor = c
		} else {
			e.dc.textColor = c
		}
		return nil

	case EMR_SETWINDOWEXTEX, EMR_SETWINDOWORGEX, EMR_SETVIEWPORTEXTEX,
		EMR_SETVIEWPORTORGEX, EMR_SETBRUSHORGEX:
		p := readPointL(rec, 8)
		switch typ {
		case EMR_SETWINDOWEXTEX:
			e.dc.windowExt = SizeL{CX: p.X, CY: p.Y}
		case EMR_SETWINDOWORGEX:
			e.dc.windowOrg = p
		case EMR_SETVIEWPORTEXTEX:
			e.dc.viewExt = SizeL{CX: p.X, CY: p.Y}
		case EMR_SETVIEWPORTORGEX:
			e.dc.viewOrg = p
		case EMR_SETBRUSHORGEX:
			e.dc.brushOrg = p
		}
		return nil

	case EMR_SCALEWINDOWEXTEX, EMR_SCALEVIEWPORTEXTEX:
		xNum := int32(binary.LittleEndian.Uint32(rec[8:12]))
		xDenom := int32(binary.LittleEndian.Uint32(rec[12:16]))
		yNum := int32(binary.LittleEndian.Uint32(rec[16:20]))
		yDenom := int32(binary.LittleEndian.Uint32(rec[20:24]))
		if xNum == 0 || xDenom == 0 || yNum == 0 || yDenom == 0 {
			return fail(ErrInvalidEMF, "SCALE extents multiplier/divisor must not be zero")
		}
		// Fixed-scale mapping modes MUST NOT change extents (§2.3.11.7/.8).
		// The parameters are still validated first: a zero factor is malformed
		// even when the mapping mode would make the operation a no-op.
		switch e.dc.mapMode {
		case MM_ISOTROPIC, MM_ANISOTROPIC:
		case MM_TEXT, MM_LOMETRIC, MM_HIMETRIC, MM_LOENGLISH, MM_HIENGLISH, MM_TWIPS:
			return nil
		default:
			return fail(ErrInvalidEMF, fmt.Sprintf("cannot scale extents in invalid MapMode %d", e.dc.mapMode))
		}
		var ext *SizeL
		if typ == EMR_SCALEWINDOWEXTEX {
			ext = &e.dc.windowExt
		} else {
			ext = &e.dc.viewExt
		}
		nx, okx := scaledExtent(ext.CX, xNum, xDenom)
		ny, oky := scaledExtent(ext.CY, yNum, yDenom)
		if !okx || !oky {
			// Local fractions use truncation toward zero and an explicit
			// signed-32-bit representability policy; this is not a claim that
			// MS-EMF prescribes a rounding mode or overflow result.
			return fail(ErrInvalidEMF, "scaled extent is outside signed 32-bit range")
		}
		// Commit both axes only after both have been validated.
		*ext = SizeL{CX: nx, CY: ny}
		return nil

	case EMR_SETWORLDTRANSFORM:
		e.dc.world = readXForm(rec, 8)
		e.dc.hasWorld = true
		return nil

	case EMR_MODIFYWORLDTRANSFORM:
		mode := binary.LittleEndian.Uint32(rec[32:36])
		if mode < 1 || mode > 4 {
			return fail(ErrInvalidEMF, fmt.Sprintf("invalid ModifyWorldTransformMode %d", mode))
		}
		if mode == 1 {
			// MWT_IDENTITY ignores TransformData, including NaN or garbage.
			e.applyModifyWorld(XForm{}, mode)
			return nil
		}
		e.applyModifyWorld(readXForm(rec, 8), mode)
		return nil

	case EMR_SETTEXTJUSTIFICATION:
		e.dc.textBreakExtra = int32(binary.LittleEndian.Uint32(rec[8:12]))
		e.dc.textJustification = int32(binary.LittleEndian.Uint32(rec[12:16]))
		return nil
	}
	return nil
}

// stateRecordFixedSize is the minimum record size including Type and Size,
// measured from the fixed fields in MS-EMF §2.3.11. It excludes optional
// alignment padding or trailing extensions.
func stateRecordFixedSize(typ uint32) int {
	switch typ {
	case EMR_SETMAPMODE, EMR_SETBKMODE, EMR_SETPOLYFILLMODE, EMR_SETROP2,
		EMR_SETSTRETCHBLTMODE, EMR_SETTEXTALIGN, EMR_SETMITERLIMIT,
		EMR_SETMAPPERFLAGS, EMR_SETLAYOUT, EMR_SETICMMODE, EMR_SETARCDIRECTION,
		EMR_SETBKCOLOR, EMR_SETTEXTCOLOR:
		return 12
	case EMR_SETWINDOWEXTEX, EMR_SETWINDOWORGEX, EMR_SETVIEWPORTEXTEX,
		EMR_SETVIEWPORTORGEX, EMR_SETBRUSHORGEX, EMR_SETTEXTJUSTIFICATION:
		return 16
	case EMR_SCALEWINDOWEXTEX, EMR_SCALEVIEWPORTEXTEX:
		return 24
	case EMR_SETWORLDTRANSFORM:
		return 32
	case EMR_MODIFYWORLDTRANSFORM:
		return 36
	}
	return 0
}

// scaledExtent computes (extent * num) / denom without wrapping. The int32
// product always fits in int64; the quotient must fit back into int32.
func scaledExtent(extent, num, denom int32) (int32, bool) {
	q := int64(extent) * int64(num) / int64(denom)
	if q < math.MinInt32 || q > math.MaxInt32 {
		return 0, false
	}
	return int32(q), true
}
