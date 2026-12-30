package emf

import "encoding/binary"

// Fixed field sizes and enumerated values used by the escape-effect records.
const (
	pfdFixedSize      = 40
	pfdVersion        = 0x0001
	pfdDoubleBuffer   = 0x00000001
	pfdSupportGDI     = 0x00000010
	csEnable          = 1
	csDisable         = 2
	csDeleteTransform = 3

	colorMatchNotEmbedded = 0
	colorMatchEmbedded    = 1
)

// isMetafileEscape reports whether v is one of the MetafileEscapes values
// documented in MS-WMF §2.1.1.17. Private or unassigned escape numbers are not
// accepted.
func isMetafileEscape(v uint32) bool {
	if v >= 0x0001 && v <= 0x0023 {
		return true
	}
	switch v {
	case 0x0025, 0x0026, 0x002A, 0x0100, 0x0102, 0x0200, 0x0201, 0x0202,
		0x0801, 0x0C01, 0x1000, 0x1001, 0x1002, 0x100E, 0x100F, 0x1010,
		0x1013, 0x1014, 0x1015, 0x1016, 0x1017, 0x1018, 0x1019, 0x101A,
		0x11D8:
		return true
	}
	return false
}

// playEscapeEffectRecord validates the framing and documented field constraints
// of printer escape, OpenGL, pixel format, linked UFI font and color profile
// records, then reports that their device effects are not implemented. None of
// these records is a no-op: a well-formed record follows UnsupportedPolicy.
//
// Framing follows MS-EMF §2.3: Size must be a multiple of four and cover the
// required fixed fields plus any counted payload. Alignment padding and any
// further trailing bytes inside Size are ignored, as are direct-call bytes past
// the declared Size. Payloads are never parsed, allocated or applied.
func (e *EMF) playEscapeEffectRecord(typ uint32, rec []byte) error {
	required := minRecordSize[typ]
	name := RecordName(typ)
	fail := func(kind error, msg string) error {
		if !e.opts.Strict {
			e.addDiagnostic(typ, msg)
			return nil
		}
		return malformed(kind, e.off, e.idx, typ, msg)
	}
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
	rec = rec[:int(declared)]
	// cover rejects counted variable data that does not fit in the declared
	// Size. extra is summed in uint64 so large counts cannot wrap. bad reports
	// that the check failed, including under compat where err is nil after the
	// diagnostic was recorded; callers must stop either way.
	cover := func(extra uint64, field string) (err error, bad bool) {
		if extra > uint64(declared)-uint64(required) {
			return fail(ErrTruncated, name+" "+field+" exceed record Size"), true
		}
		return nil, false
	}

	switch typ {
	case EMR_GLSRECORD:
		// §2.3.9.2: cbData counts the opaque OpenGL function-call buffer.
		if err, bad := cover(uint64(binary.LittleEndian.Uint32(rec[8:12])), "Data"); bad {
			return err
		}
		return e.clipUnsupported(typ, "GLSRECORD OpenGL function calls are not implemented")
	case EMR_GLSBOUNDEDRECORD:
		// §2.3.9.1: Bounds (rec[8:24]) is advisory and not validated; cbData
		// at rec[24:28] counts the opaque OpenGL drawing buffer.
		if err, bad := cover(uint64(binary.LittleEndian.Uint32(rec[24:28])), "Data"); bad {
			return err
		}
		return e.clipUnsupported(typ, "GLSBOUNDEDRECORD OpenGL bounded drawing is not implemented")
	case EMR_PIXELFORMAT:
		// §2.3.11.5 / §2.2.22: rec[8:48] is a PixelFormatDescriptor.
		pfd := rec[8:pfdFixedSize]
		if binary.LittleEndian.Uint16(pfd[2:4]) != pfdVersion {
			return fail(ErrInvalidEMF, name+" nVersion must be 0x0001")
		}
		// PFD_DOUBLEBUFFER MUST NOT be combined with PFD_SUPPORT_GDI. GDI
		// support alone is discouraged but allowed; other bits are passed
		// through uninterpreted because the format is not applied.
		flags := binary.LittleEndian.Uint32(pfd[4:8])
		if flags&(pfdDoubleBuffer|pfdSupportGDI) == pfdDoubleBuffer|pfdSupportGDI {
			return fail(ErrInvalidEMF, name+" dwFlags must not combine PFD_DOUBLEBUFFER with PFD_SUPPORT_GDI")
		}
		return e.clipUnsupported(typ, "PIXELFORMAT pixel format negotiation is not implemented")
	case EMR_DRAWESCAPE, EMR_EXTESCAPE:
		// §2.3.6.1 / §2.3.6.2: iEscape must be a MetafileEscapes value and
		// cjIn counts the opaque escape input buffer.
		if !isMetafileEscape(binary.LittleEndian.Uint32(rec[8:12])) {
			return fail(ErrInvalidEMF, name+" iEscape is not a MetafileEscapes value")
		}
		if err, bad := cover(uint64(binary.LittleEndian.Uint32(rec[12:16])), "Data"); bad {
			return err
		}
		if typ == EMR_DRAWESCAPE {
			return e.clipUnsupported(typ, "DRAWESCAPE printer driver escape is not implemented")
		}
		return e.clipUnsupported(typ, "EXTESCAPE printer driver escape is not implemented")
	case EMR_NAMEDESCAPE:
		// §2.3.6.3: iEscape, cjDriver, cjIn, then DriverName and Data.
		if !isMetafileEscape(binary.LittleEndian.Uint32(rec[8:12])) {
			return fail(ErrInvalidEMF, name+" iEscape is not a MetafileEscapes value")
		}
		cjDriver := binary.LittleEndian.Uint32(rec[12:16])
		cjIn := binary.LittleEndian.Uint32(rec[16:20])
		if cjDriver%2 != 0 {
			return fail(ErrInvalidEMF, name+" cjDriver must be even")
		}
		// DriverName is a null-terminated UTF-16LE string, so even an empty
		// name needs its two-byte terminator.
		if cjDriver < 2 {
			return fail(ErrInvalidEMF, name+" cjDriver must include a null terminator")
		}
		if err, bad := cover(uint64(cjDriver)+uint64(cjIn), "DriverName and Data"); bad {
			return err
		}
		// Only the trailing terminator is checked. The name is not decoded,
		// and no driver is loaded or called.
		end := uint64(20) + uint64(cjDriver)
		if rec[end-2] != 0 || rec[end-1] != 0 {
			return fail(ErrInvalidEMF, name+" DriverName must be null-terminated UTF-16LE")
		}
		return e.clipUnsupported(typ, "NAMEDESCAPE named printer driver escape is not implemented")
	case EMR_FORCEUFIMAPPING:
		// §2.3.11.2: ufi.Checksum (rec[8:12]) and ufi.Index (rec[12:16])
		// accept any bit pattern; no font mapping is performed.
		return e.clipUnsupported(typ, "FORCEUFIMAPPING UFI font mapping is not implemented")
	case EMR_SETLINKEDUFIS:
		// §2.3.11.18: count, count opaque UniversalFontId entries and a fixed
		// Reserved trailing field. Reserved is not inspected; entries are not
		// allocated or linked.
		n := uint64(binary.LittleEndian.Uint32(rec[8:12]))
		if err, bad := cover(n*8, "ufis"); bad {
			return err
		}
		return e.clipUnsupported(typ, "SETLINKEDUFIS linked UFI font lookup is not implemented")
	case EMR_COLORMATCHTOTARGETW:
		// §2.3.11.1: dwAction (ColorSpace), dwFlags, cbName, cbData, then the
		// opaque Unicode name and raw ICC profile bytes.
		if action := binary.LittleEndian.Uint32(rec[8:12]); action < csEnable || action > csDeleteTransform {
			return fail(ErrInvalidEMF, name+" dwAction is not a ColorSpace value")
		}
		switch binary.LittleEndian.Uint32(rec[12:16]) {
		case colorMatchNotEmbedded, colorMatchEmbedded:
		default:
			return fail(ErrInvalidEMF, name+" dwFlags is not a COLORMATCHTOTARGET value")
		}
		cbName := binary.LittleEndian.Uint32(rec[16:20])
		cbData := binary.LittleEndian.Uint32(rec[20:24])
		if err, bad := cover(uint64(cbName)+uint64(cbData), "Name and Data"); bad {
			return err
		}
		return e.clipUnsupported(typ, "COLORMATCHTOTARGETW WCS color matching is not implemented")
	case EMR_SETICMPROFILEA, EMR_SETICMPROFILEW:
		// §2.3.11.15 / §2.3.11.16: dwFlags is uninterpreted, cbName and cbData
		// count the opaque profile name and raw data. The specification states
		// no terminator or even-length requirement for either name encoding,
		// so only payload coverage is enforced and no profile is loaded.
		cbName := binary.LittleEndian.Uint32(rec[12:16])
		cbData := binary.LittleEndian.Uint32(rec[16:20])
		if err, bad := cover(uint64(cbName)+uint64(cbData), "Name and Data"); bad {
			return err
		}
		if typ == EMR_SETICMPROFILEA {
			return e.clipUnsupported(typ, "SETICMPROFILEA ICM color profile selection is not implemented")
		}
		return e.clipUnsupported(typ, "SETICMPROFILEW ICM color profile selection is not implemented")
	}
	return e.unsupported(typ)
}
