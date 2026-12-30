package emf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"testing"
)

// escapeEffectKind identifies the structural family of an escape-effect
// record so table-driven tests can describe each record once.
type escapeEffectKind int

const (
	escapeKindGLS escapeEffectKind = iota
	escapeKindBoundedGLS
	escapeKindPixelFormat
	escapeKindDrawEscape
	escapeKindExtEscape
	escapeKindNamedEscape
	escapeKindForceUFI
	escapeKindLinkedUFIs
	escapeKindColorMatch
	escapeKindICMProfile
)

type escapeEffectSpec struct {
	typ      uint32
	kind     escapeEffectKind
	required int
	// warnText is a substring of the UnsupportedWarn diagnostic produced for a
	// well-formed record of this type.
	warnText string
}

var escapeEffectSpecs = []escapeEffectSpec{
	{EMR_GLSRECORD, escapeKindGLS, 12, "GLSRECORD OpenGL function calls"},
	{EMR_GLSBOUNDEDRECORD, escapeKindBoundedGLS, 28, "GLSBOUNDEDRECORD OpenGL bounded drawing"},
	{EMR_PIXELFORMAT, escapeKindPixelFormat, 48, "PIXELFORMAT pixel format negotiation"},
	{EMR_DRAWESCAPE, escapeKindDrawEscape, 16, "DRAWESCAPE printer driver escape"},
	{EMR_EXTESCAPE, escapeKindExtEscape, 16, "EXTESCAPE printer driver escape"},
	{EMR_NAMEDESCAPE, escapeKindNamedEscape, 20, "NAMEDESCAPE named printer driver escape"},
	{EMR_FORCEUFIMAPPING, escapeKindForceUFI, 16, "FORCEUFIMAPPING UFI font mapping"},
	{EMR_SETLINKEDUFIS, escapeKindLinkedUFIs, 20, "SETLINKEDUFIS linked UFI font lookup"},
	{EMR_COLORMATCHTOTARGETW, escapeKindColorMatch, 24, "COLORMATCHTOTARGETW WCS color matching"},
	{EMR_SETICMPROFILEA, escapeKindICMProfile, 20, "SETICMPROFILEA ICM color profile selection"},
	{EMR_SETICMPROFILEW, escapeKindICMProfile, 20, "SETICMPROFILEW ICM color profile selection"},
}

func (s escapeEffectSpec) exists() bool {
	for _, known := range escapeEffectSpecs {
		if known.typ == s.typ {
			return true
		}
	}
	return false
}

// escapeEffectLegalEscapes lists all MetafileEscapes values from MS-WMF
// §2.1.1.17 as documented by MS-EMF §2.3.6.
var escapeEffectLegalEscapes = func() []uint32 {
	var out []uint32
	for v := uint32(0x0001); v <= 0x0023; v++ {
		out = append(out, v)
	}
	return append(out, 0x0025, 0x0026, 0x002A, 0x0100, 0x0102, 0x0200, 0x0201, 0x0202,
		0x0801, 0x0C01, 0x1000, 0x1001, 0x1002, 0x100E, 0x100F, 0x1010,
		0x1013, 0x1014, 0x1015, 0x1016, 0x1017, 0x1018, 0x1019, 0x101A, 0x11D8)
}()

// escapeEffectPFD lays out a 40-byte PixelFormatDescriptor. fields is passed
// to the trailing opaque region so tests can fill every unvalidated byte.
func escapeEffectPFD(nVersion uint16, flags uint32, fill byte) []byte {
	var p [pfdFixedSize]byte
	binary.LittleEndian.PutUint16(p[0:2], pfdFixedSize)
	binary.LittleEndian.PutUint16(p[2:4], nVersion)
	binary.LittleEndian.PutUint32(p[4:8], flags)
	for i := 8; i < pfdFixedSize; i++ {
		p[i] = fill
	}
	return p[:]
}

// escapeEffectValidFixture returns the smallest well-formed record for typ.
// Its length is exactly minRecordSize[typ].
func escapeEffectValidFixture(typ uint32) []byte {
	switch typ {
	case EMR_GLSRECORD:
		return escapeEffectRaw(typ, 12, bU32(0))
	case EMR_GLSBOUNDEDRECORD:
		return escapeEffectRaw(typ, 28, bCat(bI32(-7), bI32(13), bI32(2049), bI32(-4096), bU32(0)))
	case EMR_PIXELFORMAT:
		return escapeEffectFrameWithParams(typ, escapeEffectPFD(pfdVersion, pfdDoubleBuffer, 0x5A))
	case EMR_DRAWESCAPE:
		return escapeEffectRaw(typ, 16, bCat(bU32(0x0201), bU32(0)))
	case EMR_EXTESCAPE:
		return escapeEffectRaw(typ, 16, bCat(bU32(0x11D8), bU32(0)))
	case EMR_NAMEDESCAPE:
		// cjDriver=2 is an empty name: fixed fields plus the two-byte
		// terminator are 22 bytes, padded to the next 4-byte boundary.
		return escapeEffectFrameWithParams(typ, bCat(bU32(0x1002), bU32(2), bU32(0), []byte{0, 0}))
	case EMR_FORCEUFIMAPPING:
		return escapeEffectRaw(typ, 16, bCat(bU32(0xDEADBEEF), bU32(0x12345678)))
	case EMR_SETLINKEDUFIS:
		return escapeEffectRaw(typ, 20, bCat(bU32(0), bU64(0x0102030405060708)))
	case EMR_COLORMATCHTOTARGETW:
		return escapeEffectRaw(typ, 24, bCat(bU32(csEnable), bU32(colorMatchEmbedded), bU32(0), bU32(0)))
	case EMR_SETICMPROFILEA, EMR_SETICMPROFILEW:
		return escapeEffectRaw(typ, 20, bCat(bU32(0x80000000), bU32(0), bU32(0)))
	}
	panic("escapeEffectValidFixture: unknown type")
}

func bU64(v uint64) []byte {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], v)
	return b[:]
}

// escapeEffectRichFixture returns a larger well-formed record for typ with
// non-zero opaque payloads, counts spread across fields and non-zero padding
// and Reserved bytes. Every counted payload fits inside the declared Size.
func escapeEffectRichFixture(typ uint32) []byte {
	frame := func(typ uint32, params []byte) []byte { return escapeEffectFrameWithParams(typ, params) }
	switch typ {
	case EMR_GLSRECORD:
		return frame(typ, bCat(bU32(5), []byte{0x10, 0x20, 0x30, 0x40, 0x50}, []byte{0x91, 0x92, 0x93}))
	case EMR_GLSBOUNDEDRECORD:
		return frame(typ, bCat(bI32(math.MinInt32), bI32(math.MaxInt32), bI32(-1), bI32(0x7FFFFFFF),
			bU32(6), []byte{1, 2, 3, 4, 5, 6}, []byte{0xA7, 0xA8}))
	case EMR_PIXELFORMAT:
		return frame(typ, escapeEffectPFD(pfdVersion, pfdSupportGDI|0x1000, 0xA5))
	case EMR_DRAWESCAPE:
		return frame(typ, bCat(bU32(0x0201), bU32(5), []byte{0x11, 0x22, 0x33, 0x44, 0x55}, []byte{0xE1, 0xE2, 0xE3}))
	case EMR_EXTESCAPE:
		return frame(typ, bCat(bU32(0x11D8), bU32(7), []byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77}, []byte{0xE4}))
	case EMR_NAMEDESCAPE:
		name := []byte{0x71, 0x9A, 0xA8, 0x52, 0, 0}
		return frame(typ, bCat(bU32(0x1002), bU32(uint32(len(name))), bU32(5), name, []byte{0x81, 0x82, 0x83, 0x84, 0x85}, []byte{0xEE, 0xEF}))
	case EMR_FORCEUFIMAPPING:
		return escapeEffectRaw(typ, 16, bCat(bU32(0xFFFFFFFF), bU32(0xAAAAAAAA)))
	case EMR_SETLINKEDUFIS:
		ufi1 := bCat(bU32(0x11111111), bU32(0x22222222))
		ufi2 := bCat(bU32(0x33333333), bU32(0x44444444))
		return frame(typ, bCat(bU32(2), ufi1, ufi2, bU64(0xA1A2A3A4A5A6A7A8)))
	case EMR_COLORMATCHTOTARGETW:
		name := []byte{0x41, 0, 0x42, 0}
		data := []byte{0xDE, 0xAD, 0xBE}
		return frame(typ, bCat(bU32(csDisable), bU32(colorMatchNotEmbedded), bU32(uint32(len(name))), bU32(uint32(len(data))), name, data))
	case EMR_SETICMPROFILEA:
		name := []byte("p.icm\x00")
		data := []byte{0x01, 0x02, 0x03, 0x04}
		return frame(typ, bCat(bU32(1), bU32(uint32(len(name))), bU32(uint32(len(data))), name, data))
	case EMR_SETICMPROFILEW:
		name := []byte{0x41, 0, 0x42, 0, 0, 0}
		data := []byte{0x01, 0x02, 0x03, 0x04, 0x05}
		return frame(typ, bCat(bU32(0x80000001), bU32(uint32(len(name))), bU32(uint32(len(data))), name, data))
	}
	panic("escapeEffectRichFixture: unknown type")
}

// escapeEffectRaw assembles a record from a declared Size and the supplied
// parameter bytes; it does not pad or alter Size.
func escapeEffectRaw(typ, declared uint32, params []byte) []byte {
	return bCat(bU32(typ), bU32(declared), params)
}

// escapeEffectSeed creates a bare EMF and sets the strict-mode locator used
// by direct handler assertions.
func escapeEffectSeed(t *testing.T, policy UnsupportedPolicy) *EMF {
	t.Helper()
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: policy})
	e.idx, e.off = 23, 987
	return e
}

func escapeEffectSnapshot(t *testing.T, policy UnsupportedPolicy) (*EMF, paletteEffectSnapshot) {
	t.Helper()
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
	stateTestPlayDirect(t, e, paletteEffectSetup()[:6]...)
	live, saved := e.dc.palette, e.dc.stack[0].palette
	if live == nil || saved == nil || live == saved || len(e.dc.stack) != 1 || len(live.entries) != 3 || len(saved.entries) != 2 {
		t.Fatalf("bad escape seed: live=%#v saved=%#v stack=%d", live, saved, len(e.dc.stack))
	}
	snap := paletteEffectSnapshot{
		dc: e.dc.clone(), saved: e.dc.stack[0].clone(), selected: live, savedCopy: saved, savedAddr: &e.dc.stack[0],
	}
	e.opts.UnsupportedPolicy = policy
	e.idx, e.off = 23, 987
	return e, snap
}

// TestEscapeEffectRecordsDirectFraming covers the generic header and Size
// rules for all eleven records, including the MS-EMF §2.3 policy that trailing
// bytes inside Size and direct-call bytes past Size are ignored. Excess bytes
// never turn a malformed counted payload into a valid record because coverage
// is checked against the count before any other interpretation.
func TestEscapeEffectRecordsDirectFraming(t *testing.T) {
	if len(escapeEffectSpecs) != 11 {
		t.Fatalf("fixture table has %d records, want 11", len(escapeEffectSpecs))
	}
	for _, spec := range escapeEffectSpecs {
		typ := spec.typ
		good := escapeEffectValidFixture(typ)
		base := len(good)
		if base%4 != 0 || base < spec.required || int(minRecordSize[typ]) != spec.required || binary.LittleEndian.Uint32(good[4:8]) != uint32(base) {
			t.Fatalf("%s fixture=%d spec=%d scanMin=%d", RecordName(typ), base, spec.required, minRecordSize[typ])
		}
		if uint32(good[0]) != typ {
			t.Fatalf("%s fixture type mismatch", RecordName(typ))
		}
		for n := 0; n < base; n++ {
			t.Run(fmt.Sprintf("%s/short/%d", RecordName(typ), n), func(t *testing.T) {
				for _, strict := range []bool{true, false} {
					for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
						e, snap := escapeEffectSnapshot(t, policy)
						e.opts.Strict = strict
						err := e.playRecord(typ, good[:n])
						if strict {
							var pe *ParseError
							if !errors.As(err, &pe) || pe.Kind != ErrTruncated || pe.Offset != 987 || pe.RecordIndex != 23 || pe.RecordType != typ || pe.Msg == "" || len(e.Diagnostics()) != 0 {
								t.Fatalf("len=%d strict err=%#v diagnostics=%+v", n, err, e.Diagnostics())
							}
						} else {
							ds := e.Diagnostics()
							if err != nil || len(ds) != 1 || ds[0].Offset != 987 || ds[0].RecordIndex != 23 || ds[0].RecordType != typ || ds[0].Message == "" {
								t.Fatalf("len=%d compat err=%v diagnostics=%+v", n, err, ds)
							}
						}
						paletteEffectCheckUnchanged(t, e, snap)
					}
				}
			})
		}
		for _, tc := range []struct {
			name     string
			declared uint32
			extra    int
			trim     int
			kind     error
		}{
			{"zero", 0, 0, 0, ErrInvalidEMF},
			{"underfixed", uint32(spec.required - 8), 0, 0, ErrInvalidEMF},
			{"unaligned-plus1", uint32(spec.required + 1), 0, 0, ErrInvalidEMF},
			{"unaligned-plus2", uint32(spec.required + 2), 4, 0, ErrInvalidEMF},
			{"unaligned-plus3", uint32(spec.required + 3), 0, 0, ErrInvalidEMF},
			{"extra-not-backed", uint32(base + 4), 0, 0, ErrTruncated},
			{"large-extra-not-backed", uint32(base + 100), 0, 0, ErrTruncated},
			{"maximum-aligned-declared", math.MaxUint32 &^ 3, 0, 0, ErrTruncated},
			{"short-physical", uint32(base), 0, 1, ErrTruncated},
		} {
			for _, strict := range []bool{true, false} {
				for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
					t.Run(fmt.Sprintf("%s/invalid/%s/strict=%v/policy=%d", RecordName(typ), tc.name, strict, policy), func(t *testing.T) {
						rec := escapeEffectRaw(typ, tc.declared, append([]byte(nil), good[8:]...))
						for i := 0; i < tc.extra; i++ {
							rec = append(rec, byte(0x80+i))
						}
						if tc.trim > 0 {
							rec = rec[:len(rec)-tc.trim]
						}
						e, snap := escapeEffectSnapshot(t, policy)
						e.opts.Strict = strict
						err := e.playRecord(typ, rec)
						if strict {
							var pe *ParseError
							var ue *UnsupportedError
							if !errors.As(err, &pe) || errors.As(err, &ue) || errors.Is(err, ErrUnsupported) || pe.Kind != tc.kind || pe.Offset != 987 || pe.RecordIndex != 23 || pe.RecordType != typ || pe.Msg == "" || len(e.Diagnostics()) != 0 {
								t.Fatalf("declared=%#x physical=%d err=%#v, want %v", tc.declared, len(rec), err, tc.kind)
							}
						} else {
							ds := e.Diagnostics()
							if err != nil || len(ds) != 1 || ds[0].RecordType != typ || ds[0].Offset != 987 || ds[0].RecordIndex != 23 || ds[0].Message == "" {
								t.Fatalf("declared=%#x physical=%d compat err=%v diagnostics=%+v", tc.declared, len(rec), err, ds)
							}
						}
						paletteEffectCheckUnchanged(t, e, snap)
					})
				}
			}
		}

		// Alignment padding and undocumented trailing bytes inside the declared
		// Size are ignored; bytes past Size do not belong to this record.
		for _, extra := range []int{4, 100} {
			for _, strict := range []bool{true, false} {
				for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
					t.Run(fmt.Sprintf("%s/trailing-declared/%d/strict=%v/policy=%d", RecordName(typ), extra, strict, policy), func(t *testing.T) {
						rec := escapeEffectRaw(typ, uint32(base+extra), append([]byte(nil), good[8:]...))
						for i := 0; i < extra; i++ {
							rec = append(rec, byte(0xDE-i))
						}
						e, snap := escapeEffectSnapshot(t, policy)
						e.opts.Strict = strict
						err := e.playRecord(typ, rec)
						var pe *ParseError
						switch policy {
						case UnsupportedFail:
							if !paletteEffectErrAt(err, typ, 23, 987) || errors.As(err, &pe) || len(e.Diagnostics()) != 0 {
								t.Fatalf("declared trailing bytes rejected: %#v diagnostics=%+v", err, e.Diagnostics())
							}
						default:
							ds := e.Diagnostics()
							if err != nil || errors.As(err, &pe) {
								t.Fatalf("non-fatal policy err=%#v", err)
							}
							if policy == UnsupportedWarn {
								if len(ds) != 1 || ds[0].Offset != 987 || ds[0].RecordIndex != 23 || ds[0].RecordType != typ || !bytes.Contains([]byte(ds[0].Message), []byte(spec.warnText)) {
									t.Fatalf("warn diagnostics=%+v, want %q", ds, spec.warnText)
								}
							} else if len(ds) != 0 {
								t.Fatalf("ignored diagnostics=%+v", ds)
							}
						}
						paletteEffectCheckUnchanged(t, e, snap)
					})
				}
			}
		}
		// Direct-call bytes beyond the declared Size are ignored even when
		// they contain non-zero data; only the declared extent is classified.
		for _, strict := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/direct/tail/strict=%v", RecordName(typ), strict), func(t *testing.T) {
				direct := append(append([]byte(nil), good...), 0xDE, 0xAD, 0xBE, 0xEF, 0x01)
				e, snap := escapeEffectSnapshot(t, UnsupportedFail)
				e.opts.Strict = strict
				err := e.playRecord(typ, direct)
				var pe *ParseError
				if !paletteEffectErrAt(err, typ, 23, 987) || errors.As(err, &pe) || len(e.Diagnostics()) != 0 {
					t.Fatalf("direct tail: %#v diagnostics=%+v", err, e.Diagnostics())
				}
				paletteEffectCheckUnchanged(t, e, snap)
			})
		}
	}
}

// TestEscapeEffectRecordsFields covers each documented field constraint,
// numeric enumeration and explicitly unvalidated field. Every rejection must
// leave the seeded DC, its saved snapshot and selected objects untouched.
func TestEscapeEffectRecordsFields(t *testing.T) {
	type fieldCase struct {
		name string
		typ  uint32
		recs []func() []byte
		kind error
	}
	valid := func(typ uint32, build func() []byte) fieldCase {
		return fieldCase{name: RecordName(typ), typ: typ, recs: []func() []byte{build}}
	}
	invalid := func(name string, typ uint32, kind error, builds ...func() []byte) fieldCase {
		return fieldCase{name: name, typ: typ, recs: builds, kind: kind}
	}
	pfdWith := func(mutate func([]byte)) func() []byte {
		return func() []byte {
			p := escapeEffectPFD(pfdVersion, 0, 0x5A)
			mutate(p)
			return escapeEffectFrameWithParams(EMR_PIXELFORMAT, p)
		}
	}
	named := func(escape, cjDriver, cjIn uint32, name []byte, in []byte) func() []byte {
		return func() []byte {
			params := bCat(bU32(escape), bU32(cjDriver), bU32(cjIn), name, in)
			return escapeEffectRaw(EMR_NAMEDESCAPE, uint32(8+len(bPad4(append([]byte(nil), params...)))), bPad4(params))
		}
	}
	cases := []fieldCase{
		valid(EMR_FORCEUFIMAPPING, func() []byte {
			return escapeEffectRaw(EMR_FORCEUFIMAPPING, 16, bCat(bU32(0), bU32(0)))
		}),
		valid(EMR_FORCEUFIMAPPING, func() []byte {
			return escapeEffectRaw(EMR_FORCEUFIMAPPING, 16, bCat(bU32(0xFFFFFFFF), bU32(0xAAAAAAAA)))
		}),
		valid(EMR_PIXELFORMAT, pfdWith(func(p []byte) { binary.LittleEndian.PutUint32(p[4:], 0) })),
		valid(EMR_PIXELFORMAT, pfdWith(func(p []byte) { binary.LittleEndian.PutUint32(p[4:], pfdDoubleBuffer) })),
		valid(EMR_PIXELFORMAT, pfdWith(func(p []byte) { binary.LittleEndian.PutUint32(p[4:], pfdSupportGDI) })),
		valid(EMR_PIXELFORMAT, pfdWith(func(p []byte) {
			binary.LittleEndian.PutUint32(p[4:], ^uint32(pfdDoubleBuffer|pfdSupportGDI))
		})),
		valid(EMR_PIXELFORMAT, pfdWith(func(p []byte) {
			// nSize, iPixelType, reserved bytes and color masks are not
			// constrained by a MUST that this library can enforce without
			// applying the format; arbitrary values pass through.
			binary.LittleEndian.PutUint16(p[0:], 0xFFFF)
			binary.LittleEndian.PutUint16(p[8:], 0xFF01)
			p[10] = 0xEE
			for i := 20; i < pfdFixedSize; i++ {
				p[i] = byte(0xC0 + i)
			}
			binary.LittleEndian.PutUint32(p[4:], 0xFFFFFFEE)
		})),
		valid(EMR_NAMEDESCAPE, named(0x11D8, 2, 0, []byte{0, 0}, nil)),
		valid(EMR_NAMEDESCAPE, named(0x0001, 6, 0, []byte{0x71, 0x9A, 0xA8, 0x52, 0, 0}, nil)),
		valid(EMR_NAMEDESCAPE, named(0x1002, 4, 1, []byte{0x41, 0, 0, 0}, []byte{0x7F})),
		valid(EMR_NAMEDESCAPE, named(0x0202, 8, 4, []byte{0x41, 0, 0xD8, 0x00, 0x42, 0, 0, 0}, []byte{1, 2, 3, 4})),
		invalid("NAMEDESCAPE-name-missing-terminator", EMR_NAMEDESCAPE, ErrInvalidEMF,
			named(0x0202, 2, 0, []byte{0x41, 0}, nil),
			named(0x0202, 4, 0, []byte{0x41, 0, 0x42, 0}, nil),
			named(0x0202, 4, 0, []byte{0x41, 0, 0, 1}, nil),
		),
		invalid("NAMEDESCAPE-odd-cjDriver", EMR_NAMEDESCAPE, ErrInvalidEMF,
			named(0x0202, 1, 0, []byte{0}, nil),
			named(0x0202, 3, 0, []byte{0x41, 0, 0}, nil),
			named(0x0202, 5, 0, []byte{0x41, 0, 0, 0, 0}, nil),
			named(0x0202, math.MaxUint32, 0, []byte{0x41, 0, 0, 0}, nil),
		),
		invalid("NAMEDESCAPE-zero-cjDriver", EMR_NAMEDESCAPE, ErrInvalidEMF,
			named(0x0202, 0, 0, nil, nil),
			named(0x0202, 0, 4, nil, []byte{1, 2, 3, 4}),
		),
		invalid("COLORMATCH-action", EMR_COLORMATCHTOTARGETW, ErrInvalidEMF,
			escapeEffectColorMatch(math.MaxUint32, colorMatchEmbedded, nil),
			escapeEffectColorMatch(4, colorMatchEmbedded, nil),
			escapeEffectColorMatch(0, colorMatchEmbedded, nil),
		),
		invalid("COLORMATCH-flags", EMR_COLORMATCHTOTARGETW, ErrInvalidEMF,
			escapeEffectColorMatch(csEnable, 2, nil),
			escapeEffectColorMatch(csEnable, 3, nil),
			escapeEffectColorMatch(csEnable, math.MaxUint32, nil),
		),
	}
	// Valid ColorSpace actions include CS_DELETE_TRANSFORM on a fresh DC; not
	// having enabled ICM first is a SHOULD NOT, not a malformed record.
	for _, action := range []uint32{csEnable, csDisable, csDeleteTransform} {
		for _, flags := range []uint32{colorMatchNotEmbedded, colorMatchEmbedded} {
			build := escapeEffectColorMatch(action, flags, []byte("ab"))
			cases = append(cases, valid(EMR_COLORMATCHTOTARGETW, build))
		}
	}
	cases = append(cases,
		valid(EMR_COLORMATCHTOTARGETW, escapeEffectColorMatch(csDeleteTransform, colorMatchNotEmbedded, nil)),
		// Names and profile data are opaque: zero, odd lengths and missing
		// terminators are accepted when their bytes are covered by Size.
		valid(EMR_COLORMATCHTOTARGETW, escapeEffectColorMatch(csEnable, colorMatchEmbedded, []byte{0x41})),
		valid(EMR_COLORMATCHTOTARGETW, escapeEffectColorMatch(csDeleteTransform, colorMatchNotEmbedded, []byte{0x41, 0x00, 0x42})),
	)
	for k := 0; k < 7; k++ {
		flags := uint32(k)
		cases = append(cases, valid(EMR_SETICMPROFILEA, escapeEffectICM(EMR_SETICMPROFILEA, flags, []byte{0x41})),
			valid(EMR_SETICMPROFILEW, escapeEffectICM(EMR_SETICMPROFILEW, flags, []byte{0x41})),
			valid(EMR_SETICMPROFILEW, escapeEffectICM(EMR_SETICMPROFILEW, flags, []byte{0x41, 0x00, 0x42, 0x00, 0x00})))
	}
	cases = append(cases,
		valid(EMR_SETICMPROFILEA, escapeEffectICM(EMR_SETICMPROFILEA, math.MaxUint32, nil)),
		valid(EMR_SETICMPROFILEW, escapeEffectICM(EMR_SETICMPROFILEW, math.MaxUint32, nil)),
		valid(EMR_SETICMPROFILEA, func() []byte {
			return escapeEffectRaw(EMR_SETICMPROFILEA, 20, bCat(bU32(0x80000000), bU32(0), bU32(0)))
		}),
		valid(EMR_SETICMPROFILEW, func() []byte {
			return escapeEffectRaw(EMR_SETICMPROFILEW, 20, bCat(bU32(0x80000000), bU32(0), bU32(0)))
		}),
	)
	// Invalid iEscape values are rejected for all three escape records.
	badEscapes := []uint32{0, 0x0024, 0x0027, 0x0028, 0x0029, 0x002B, 0x0101, 0x0203, 0x0C00, 0x1011, 0x1012, 0x101B, 0x11D7, math.MaxUint32}
	for _, v := range badEscapes {
		v := v
		cases = append(cases,
			invalid("DRAWESCAPE-bad-escape", EMR_DRAWESCAPE, ErrInvalidEMF, func() []byte {
				return escapeEffectRaw(EMR_DRAWESCAPE, 16, bCat(bU32(v), bU32(0)))
			}),
			invalid("EXTESCAPE-bad-escape", EMR_EXTESCAPE, ErrInvalidEMF, func() []byte {
				return escapeEffectRaw(EMR_EXTESCAPE, 16, bCat(bU32(v), bU32(0)))
			}),
			invalid("NAMEDESCAPE-bad-escape", EMR_NAMEDESCAPE, ErrInvalidEMF,
				named(v, 2, 0, []byte{0, 0}, nil)),
		)
	}
	// PFD nVersion MUST be 1 and DOUBLEBUFFER MUST NOT coexist with GDI.
	for _, ver := range []uint16{0, 2, 0xFFFF, 0x0100} {
		ver := ver
		cases = append(cases, invalid("PIXELFORMAT-nVersion", EMR_PIXELFORMAT, ErrInvalidEMF,
			func() []byte { return escapeEffectFrameWithParams(EMR_PIXELFORMAT, escapeEffectPFD(ver, 0, 0x5A)) }))
	}
	for _, flags := range []uint32{
		pfdDoubleBuffer | pfdSupportGDI,
		pfdDoubleBuffer | pfdSupportGDI | 0xFFFEFFEE,
		pfdDoubleBuffer | pfdSupportGDI | math.MaxUint32,
	} {
		flags := flags
		cases = append(cases, invalid("PIXELFORMAT-mutually-exclusive-flags", EMR_PIXELFORMAT, ErrInvalidEMF,
			func() []byte {
				return escapeEffectFrameWithParams(EMR_PIXELFORMAT, escapeEffectPFD(pfdVersion, flags, 0x5A))
			}))
	}
	for _, tc := range cases {
		kind := tc.kind
		if kind == nil {
			kind = ErrUnsupported
		}
		for i, build := range tc.recs {
			name := fmt.Sprintf("%s/%d", tc.name, i)
			t.Run(name, func(t *testing.T) {
				rec := build()
				if tc.kind == nil {
					if uint64(len(rec)) < uint64(minRecordSize[tc.typ]) || binary.LittleEndian.Uint32(rec[4:8]) != uint32(len(rec)) {
						t.Fatalf("invalid valid fixture len=%d declared=%d", len(rec), binary.LittleEndian.Uint32(rec[4:8]))
					}
				}
				for _, strict := range []bool{true, false} {
					for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
						e, snap := escapeEffectSnapshot(t, policy)
						e.opts.Strict = strict
						err := e.playRecord(tc.typ, rec)
						var pe *ParseError
						var ue *UnsupportedError
						if kind == ErrInvalidEMF {
							if strict {
								if !errors.As(err, &pe) || pe.Kind != ErrInvalidEMF || errors.As(err, &ue) || errors.Is(err, ErrUnsupported) || pe.Offset != 987 || pe.RecordIndex != 23 || pe.RecordType != tc.typ || pe.Msg == "" || len(e.Diagnostics()) != 0 {
									t.Fatalf("strict invalid err=%#v diagnostics=%+v", err, e.Diagnostics())
								}
							} else {
								ds := e.Diagnostics()
								if err != nil || errors.As(err, &pe) || errors.As(err, &ue) || len(ds) != 1 || ds[0].Offset != 987 || ds[0].RecordIndex != 23 || ds[0].RecordType != tc.typ || ds[0].Message == "" {
									t.Fatalf("compat invalid err=%v diagnostics=%+v", err, ds)
								}
							}
						} else {
							switch policy {
							case UnsupportedFail:
								if !paletteEffectErrAt(err, tc.typ, 23, 987) {
									t.Fatalf("strict=%v valid field rejected: %#v diagnostics=%+v", strict, err, e.Diagnostics())
								}
							case UnsupportedWarn:
								ds := e.Diagnostics()
								if err != nil || errors.As(err, &pe) || len(ds) != 1 || ds[0].Offset != 987 || ds[0].RecordIndex != 23 || ds[0].RecordType != tc.typ || ds[0].Message == "" {
									t.Fatalf("strict=%v warn err=%v diagnostics=%+v", strict, err, ds)
								}
							default:
								if err != nil || errors.As(err, &pe) || len(e.Diagnostics()) != 0 {
									t.Fatalf("strict=%v ignored err=%v diagnostics=%+v", strict, err, e.Diagnostics())
								}
							}
						}
						paletteEffectCheckUnchanged(t, e, snap)
					}
				}
			})
		}
	}
}

// TestEscapeEffectRecordsMetafileEscapes checks the complete legal enumeration:
// every documented MetafileEscapes value is accepted by DRAWESCAPE, EXTESCAPE
// and NAMEDESCAPE, while neighbouring values outside the table are rejected.
func TestEscapeEffectRecordsMetafileEscapes(t *testing.T) {
	if len(escapeEffectLegalEscapes) != 60 {
		t.Fatalf("legal escape list has %d entries, want 60", len(escapeEffectLegalEscapes))
	}
	seen := make(map[uint32]bool, len(escapeEffectLegalEscapes))
	for _, v := range escapeEffectLegalEscapes {
		if seen[v] || !isMetafileEscape(v) {
			t.Fatalf("escape %#x duplicate=%v isMetafileEscape=%v", v, seen[v], isMetafileEscape(v))
		}
		seen[v] = true
	}
	for _, v := range escapeEffectLegalEscapes {
		for _, typ := range []uint32{EMR_DRAWESCAPE, EMR_EXTESCAPE} {
			rec := escapeEffectRaw(typ, 16, bCat(bU32(v), bU32(0)))
			for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
				e := escapeEffectSeed(t, policy)
				before := e.dc.clone()
				err := e.playRecord(typ, rec)
				if policy == UnsupportedFail {
					if !paletteEffectErrAt(err, typ, 23, 987) || len(e.Diagnostics()) != 0 {
						t.Fatalf("%s escape %#x Fail: err=%#v diagnostics=%+v", RecordName(typ), v, err, e.Diagnostics())
					}
				} else {
					ds := e.Diagnostics()
					if err != nil || policy == UnsupportedWarn && (len(ds) != 1 || ds[0].RecordType != typ || ds[0].Offset != 987 || ds[0].RecordIndex != 23 || ds[0].Message == "") || policy == UnsupportedIgnored && len(ds) != 0 {
						t.Fatalf("%s escape %#x policy=%d: err=%v diagnostics=%+v", RecordName(typ), v, policy, err, ds)
					}
				}
				stateTestNeedSameDC(t, "legal escape", &e.dc, &before, false)
			}
		}
		rec := escapeEffectFrameWithParams(EMR_NAMEDESCAPE, bCat(bU32(v), bU32(2), bU32(0), []byte{0, 0}))
		e := escapeEffectSeed(t, UnsupportedFail)
		before := e.dc.clone()
		if err := e.playRecord(EMR_NAMEDESCAPE, rec); !paletteEffectErrAt(err, EMR_NAMEDESCAPE, 23, 987) || len(e.Diagnostics()) != 0 {
			t.Fatalf("NAMEDESCAPE escape %#x: err=%#v diagnostics=%+v", v, err, e.Diagnostics())
		}
		stateTestNeedSameDC(t, "named legal escape", &e.dc, &before, false)
	}
	for _, v := range []uint32{0, 0x24, 0x27, 0x28, 0x29, 0x2B, 0x0101, 0x0103, 0x0802, 0x1011, 0x1012, 0x101B, 0x11D7, 0x11D9, 0xFFFF, math.MaxUint32} {
		if seen[v] || isMetafileEscape(v) {
			t.Fatalf("non-listed escape %#x accepted", v)
		}
	}
}

func escapeEffectFrameWithParams(typ uint32, params []byte) []byte {
	out := bPad4(append([]byte(nil), params...))
	return escapeEffectRaw(typ, uint32(8+len(out)), out)
}

func escapeEffectColorMatch(action, flags uint32, payload []byte) func() []byte {
	return func() []byte {
		params := bCat(bU32(action), bU32(flags), bU32(uint32(len(payload))/2), bU32(uint32(len(payload))-uint32(len(payload))/2), payload)
		return escapeEffectFrameWithParams(EMR_COLORMATCHTOTARGETW, params)
	}
}

func escapeEffectICM(typ, flags uint32, payload []byte) func() []byte {
	return func() []byte {
		params := bCat(bU32(flags), bU32(uint32(len(payload))/2), bU32(uint32(len(payload))-uint32(len(payload))/2), payload)
		return escapeEffectFrameWithParams(typ, params)
	}
}

func escapeEffectWarnText(typ uint32) string {
	for _, spec := range escapeEffectSpecs {
		if spec.typ == typ {
			return spec.warnText
		}
	}
	panic("escapeEffectWarnText: unknown type")
}

// escapeEffectCheckAccepted asserts that a well-formed record is reported as
// unsupported under every strictness/policy combination without side effects.
func escapeEffectCheckAccepted(t *testing.T, typ uint32, rec []byte) {
	t.Helper()
	what := escapeEffectWarnText(typ)
	for _, strict := range []bool{true, false} {
		for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
			e, snap := escapeEffectSnapshot(t, policy)
			e.opts.Strict = strict
			err := e.playRecord(typ, rec)
			ds := e.Diagnostics()
			var pe *ParseError
			switch policy {
			case UnsupportedFail:
				if !paletteEffectErrAt(err, typ, 23, 987) || len(ds) != 0 {
					t.Fatalf("strict=%v accepted fixture: err=%#v diagnostics=%+v", strict, err, ds)
				}
			case UnsupportedWarn:
				if err != nil || errors.As(err, &pe) || len(ds) != 1 || ds[0].Offset != 987 || ds[0].RecordIndex != 23 || ds[0].RecordType != typ || !bytes.Contains([]byte(ds[0].Message), []byte(what)) {
					t.Fatalf("strict=%v Warn: err=%#v diagnostics=%+v, want %q", strict, err, ds, what)
				}
			default:
				if err != nil || errors.As(err, &pe) || len(ds) != 0 {
					t.Fatalf("strict=%v Ignored: err=%#v diagnostics=%+v", strict, err, ds)
				}
			}
			paletteEffectCheckUnchanged(t, e, snap)
		}
	}
}

// escapeEffectCheckMalformed asserts that a counted payload that does not fit
// the declared Size is rejected as truncated or invalid, never reported as an
// unsupported effect and never applied.
func escapeEffectCheckMalformed(t *testing.T, typ uint32, rec []byte, kind error) {
	t.Helper()
	for _, strict := range []bool{true, false} {
		for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
			e, snap := escapeEffectSnapshot(t, policy)
			e.opts.Strict = strict
			err := e.playRecord(typ, rec)
			var pe *ParseError
			var ue *UnsupportedError
			if strict {
				if !errors.As(err, &pe) || errors.As(err, &ue) || errors.Is(err, ErrUnsupported) || pe.Kind != kind || pe.Offset != 987 || pe.RecordIndex != 23 || pe.RecordType != typ || pe.Msg == "" || len(e.Diagnostics()) != 0 {
					t.Fatalf("strict=%v malformed payload len=%d err=%#v, want %v", strict, len(rec), err, kind)
				}
			} else {
				ds := e.Diagnostics()
				if err != nil || errors.As(err, &pe) || errors.As(err, &ue) || len(ds) != 1 || ds[0].Offset != 987 || ds[0].RecordIndex != 23 || ds[0].RecordType != typ || ds[0].Message == "" {
					t.Fatalf("strict=%v malformed payload len=%d compat err=%v diagnostics=%+v", strict, len(rec), err, ds)
				}
			}
			paletteEffectCheckUnchanged(t, e, snap)
		}
	}
}

// TestEscapeEffectRecordsPayloadCoverage checks that every counted variable
// payload is fully covered by the declared Size. Counts are summed in uint64
// before any indexing, so huge counts and 32-bit wrap combinations are rejected
// without allocation, looping over entries, or out-of-range reads. Non-zero
// alignment padding and arbitrary Reserved fields remain accepted.
func TestEscapeEffectRecordsPayloadCoverage(t *testing.T) {
	type payloadCase struct {
		name string
		typ  uint32
		rec  []byte
	}
	var truncated []payloadCase
	add := func(name string, typ uint32, rec []byte) {
		truncated = append(truncated, payloadCase{name, typ, rec})
	}
	// GLSRECORD: cbData at rec[8:12].
	rawGLS := func(count uint32, declared int, physical []byte) []byte {
		return escapeEffectRaw(EMR_GLSRECORD, uint32(declared), bCat(bU32(count), physical))
	}
	add("GLS-count1-declared12", EMR_GLSRECORD, rawGLS(1, 12, nil))
	add("GLS-count4-declared12", EMR_GLSRECORD, rawGLS(4, 12, nil))
	add("GLS-count8-declared16", EMR_GLSRECORD, rawGLS(8, 16, []byte{1, 2, 3, 4}))
	add("GLS-count5-declared16", EMR_GLSRECORD, rawGLS(5, 16, []byte{1, 2, 3, 4}))
	add("GLS-count-max", EMR_GLSRECORD, rawGLS(math.MaxUint32, 12, nil))
	// GLSBOUNDEDRECORD: Bounds rec[8:24], cbData at rec[24:28].
	bounds := func(a, b, c, d int32) []byte { return bCat(bI32(a), bI32(b), bI32(c), bI32(d)) }
	rawBounded := func(count uint32, declared int, tail []byte) []byte {
		return escapeEffectRaw(EMR_GLSBOUNDEDRECORD, uint32(declared), bCat(bounds(-7, 13, 2049, -4096), bU32(count), tail))
	}
	add("Bounded-count1-declared28", EMR_GLSBOUNDEDRECORD, rawBounded(1, 28, nil))
	add("Bounded-count4-declared28", EMR_GLSBOUNDEDRECORD, rawBounded(4, 28, nil))
	add("Bounded-count5-declared32", EMR_GLSBOUNDEDRECORD, rawBounded(5, 32, []byte{1, 2, 3, 4}))
	add("Bounded-count-max", EMR_GLSBOUNDEDRECORD, rawBounded(math.MaxUint32, 28, nil))
	// DRAWESCAPE and EXTESCAPE: cjIn at rec[12:16].
	for _, typ := range []uint32{EMR_DRAWESCAPE, EMR_EXTESCAPE} {
		rawEscape := func(escape, count uint32, declared int, tail []byte) []byte {
			return escapeEffectRaw(typ, uint32(declared), bCat(bU32(escape), bU32(count), tail))
		}
		add(RecordName(typ)+"/count1-declared16", typ, rawEscape(0x0201, 1, 16, nil))
		add(RecordName(typ)+"/count4-declared16", typ, rawEscape(0x0201, 4, 16, nil))
		add(RecordName(typ)+"/count8-declared20", typ, rawEscape(0x0201, 8, 20, []byte{1, 2, 3, 4}))
		add(RecordName(typ)+"/count-max", typ, rawEscape(0x0201, math.MaxUint32, 16, nil))
	}
	// NAMEDESCAPE: cjDriver at rec[12:16], cjIn at rec[16:20], then the UTF-16LE
	// DriverName and data. Coverage is enforced before the terminator is read.
	rawNamed := func(driver, in uint32, declared int, tail []byte) []byte {
		return escapeEffectRaw(EMR_NAMEDESCAPE, uint32(declared), bCat(bU32(0x1002), bU32(driver), bU32(in), tail))
	}
	add("Named-driver4-in0-declared20", EMR_NAMEDESCAPE, rawNamed(4, 0, 20, nil))
	add("Named-driver4-in1-declared24", EMR_NAMEDESCAPE, rawNamed(4, 1, 24, []byte{0x41, 0, 0, 0}))
	add("Named-driver2-in0-declared20", EMR_NAMEDESCAPE, rawNamed(2, 0, 20, nil))
	add("Named-driver2-in-max-declared20", EMR_NAMEDESCAPE, rawNamed(2, math.MaxUint32, 20, []byte{0, 0, 0, 0}))
	add("Named-driver-max-even", EMR_NAMEDESCAPE, rawNamed(math.MaxUint32&^1, 0, 20, nil))
	add("Named-driver-max-even-in4", EMR_NAMEDESCAPE, rawNamed(math.MaxUint32&^1, 4, 20, nil))
	add("Named-driver-highbit-in-highbit-u32wrap", EMR_NAMEDESCAPE, rawNamed(0x80000000, 0x80000000, 20, nil))
	add("Named-driver-highbit-in-max", EMR_NAMEDESCAPE, rawNamed(0x80000000, math.MaxUint32, 20, nil))
	// SETLINKEDUFIS: iUFIs at rec[8:12], iUFIs entries of 8 bytes and a fixed
	// trailing Reserved field not included in the count.
	rawLinked := func(count uint32, declared int, tail []byte) []byte {
		return escapeEffectRaw(EMR_SETLINKEDUFIS, uint32(declared), bCat(bU32(count), tail))
	}
	add("Linked-count1-declared20", EMR_SETLINKEDUFIS, rawLinked(1, 20, make([]byte, 8)))
	add("Linked-count1-declared24", EMR_SETLINKEDUFIS, rawLinked(1, 24, make([]byte, 12)))
	add("Linked-count2-declared28", EMR_SETLINKEDUFIS, rawLinked(2, 28, make([]byte, 16)))
	add("Linked-count3-declared36", EMR_SETLINKEDUFIS, rawLinked(3, 36, make([]byte, 24)))
	add("Linked-count-max", EMR_SETLINKEDUFIS, rawLinked(math.MaxUint32, 20, make([]byte, 8)))
	add("Linked-count-0x20000000-u32-mul-wrap", EMR_SETLINKEDUFIS, rawLinked(0x20000000, 20, make([]byte, 8)))
	add("Linked-count-0x1fffffff", EMR_SETLINKEDUFIS, rawLinked(0x1FFFFFFF, 20, make([]byte, 8)))
	// COLORMATCHTOTARGETW: cbName rec[16:20], cbData rec[20:24].
	rawColor := func(action, flags, name, data uint32, declared int, tail []byte) []byte {
		return escapeEffectRaw(EMR_COLORMATCHTOTARGETW, uint32(declared), bCat(bU32(action), bU32(flags), bU32(name), bU32(data), tail))
	}
	add("ColorMatch-name1-declared24", EMR_COLORMATCHTOTARGETW, rawColor(csEnable, colorMatchEmbedded, 1, 0, 24, nil))
	add("ColorMatch-data1-declared24", EMR_COLORMATCHTOTARGETW, rawColor(csEnable, colorMatchEmbedded, 0, 1, 24, nil))
	add("ColorMatch-name5-declared24", EMR_COLORMATCHTOTARGETW, rawColor(csEnable, colorMatchEmbedded, 5, 0, 24, []byte{1, 2, 3, 4}))
	add("ColorMatch-name-max", EMR_COLORMATCHTOTARGETW, rawColor(csEnable, colorMatchEmbedded, math.MaxUint32, 0, 24, nil))
	add("ColorMatch-data-max", EMR_COLORMATCHTOTARGETW, rawColor(csEnable, colorMatchEmbedded, 0, math.MaxUint32, 24, nil))
	add("ColorMatch-both-max", EMR_COLORMATCHTOTARGETW, rawColor(csEnable, colorMatchEmbedded, math.MaxUint32, math.MaxUint32, 24, nil))
	add("ColorMatch-name1-data-max-u32wrap", EMR_COLORMATCHTOTARGETW, rawColor(csEnable, colorMatchEmbedded, 1, math.MaxUint32, 24, nil))
	add("ColorMatch-name-max-data1-u32wrap", EMR_COLORMATCHTOTARGETW, rawColor(csEnable, colorMatchEmbedded, math.MaxUint32, 1, 24, nil))
	add("ColorMatch-name2-data1-declared24", EMR_COLORMATCHTOTARGETW, rawColor(csDeleteTransform, colorMatchNotEmbedded, 2, 1, 24, []byte{0x41}))
	// SETICMPROFILEA and SETICMPROFILEW: dwFlags at rec[8:12] is arbitrary;
	// cbName at rec[12:16], cbData at rec[16:20].
	for _, typ := range []uint32{EMR_SETICMPROFILEA, EMR_SETICMPROFILEW} {
		rawICM := func(flags, name, data uint32, declared int, tail []byte) []byte {
			return escapeEffectRaw(typ, uint32(declared), bCat(bU32(flags), bU32(name), bU32(data), tail))
		}
		add(RecordName(typ)+"/name1-declared20", typ, rawICM(0, 1, 0, 20, nil))
		add(RecordName(typ)+"/data1-declared20", typ, rawICM(0, 0, 1, 20, nil))
		add(RecordName(typ)+"/name5-declared20", typ, rawICM(0xFFFFFFFF, 5, 0, 20, []byte{0x41, 0, 0x42, 0}))
		add(RecordName(typ)+"/name-max", typ, rawICM(0, math.MaxUint32, 0, 20, nil))
		add(RecordName(typ)+"/data-max", typ, rawICM(0, 0, math.MaxUint32, 20, nil))
		add(RecordName(typ)+"/both-max", typ, rawICM(0, math.MaxUint32, math.MaxUint32, 20, nil))
		add(RecordName(typ)+"/name1-data-max-u32wrap", typ, rawICM(0, 1, math.MaxUint32, 20, nil))
		add(RecordName(typ)+"/name-max-data1-u32wrap", typ, rawICM(0, math.MaxUint32, 1, 20, nil))
	}
	for _, tc := range truncated {
		t.Run(tc.name, func(t *testing.T) {
			rec := tc.rec
			declared := int(binary.LittleEndian.Uint32(rec[4:8]))
			if len(rec) < declared {
				t.Fatalf("malformed fixture len=%d shorter than declared=%d", len(rec), declared)
			}
			// Bytes past the declared Size do not belong to the record, so the
			// on-wire fixture is exactly as long as Size says. Counted fields
			// still claim more than that extent.
			rec = rec[:declared]
			required := int(minRecordSize[tc.typ])
			if len(rec) < required || len(rec)%4 != 0 || binary.LittleEndian.Uint32(rec[0:4]) != tc.typ || declared != len(rec) {
				t.Fatalf("bad malformed fixture len=%d declared=%d required=%d type=%#x", len(rec), declared, required, tc.typ)
			}
			escapeEffectCheckMalformed(t, tc.typ, rec, ErrTruncated)
		})
	}

	// Well-formed records with non-zero opaque payloads, alignment padding and
	// Reserved fields are all reported as unsupported, not malformed.
	var accepted []payloadCase
	accept := func(name string, typ uint32, rec []byte) { accepted = append(accepted, payloadCase{name, typ, rec}) }
	for _, spec := range escapeEffectSpecs {
		typ := spec.typ
		good := escapeEffectValidFixture(typ)
		rich := escapeEffectRichFixture(typ)
		if len(good) < spec.required || len(good)%4 != 0 || len(rich) < len(good) || len(rich)%4 != 0 || int(binary.LittleEndian.Uint32(rich[4:8])) != len(rich) {
			t.Fatalf("%s fixtures good=%d rich=%d required=%d", RecordName(typ), len(good), len(rich), spec.required)
		}
		accept(RecordName(typ)+"/minimal", typ, good)
		accept(RecordName(typ)+"/rich", typ, rich)
	}
	// GLSRECORD with a multiple-of-four count leaves no padding; non-zero
	// trailing bytes inside Size are still ignored.
	accept("GLS-count4-alignment-padding", EMR_GLSRECORD, escapeEffectFrameWithParams(EMR_GLSRECORD, bCat(bU32(4), []byte{1, 2, 3, 4}, []byte{0xAA, 0xBB, 0xCC, 0xDD})))
	accept("GLS-count0-extra-declared", EMR_GLSRECORD, escapeEffectRaw(EMR_GLSRECORD, 24, bCat(bU32(0), make([]byte, 12))))
	// GLSBOUNDEDRECORD with extreme Bounds values and a counted payload.
	accept("Bounded-extreme-bounds", EMR_GLSBOUNDEDRECORD, escapeEffectFrameWithParams(EMR_GLSBOUNDEDRECORD, bCat(
		bI32(math.MinInt32), bI32(math.MaxInt32), bI32(-1), bI32(0x7FFFFFFF), bU32(4), []byte{1, 2, 3, 4}, []byte{0xAA, 0xBB, 0xCC, 0xDD})))
	// DRAWESCAPE and EXTESCAPE with counted payload and padding.
	accept("Draw-count4-extra-declared", EMR_DRAWESCAPE, escapeEffectRaw(EMR_DRAWESCAPE, 24, bCat(bU32(0x0201), bU32(4), []byte{1, 2, 3, 4}, []byte{0xAA, 0xBB, 0xCC, 0xDD})))
	accept("Ext-count5-padding", EMR_EXTESCAPE, escapeEffectFrameWithParams(EMR_EXTESCAPE, bCat(bU32(0x11D8), bU32(5), []byte{1, 2, 3, 4, 5}, []byte{0xAA, 0xBB, 0xCC})))
	// NAMEDESCAPE: non-empty names with data, odd data lengths and padding.
	accept("Named-driver4-in0", EMR_NAMEDESCAPE, escapeEffectFrameWithParams(EMR_NAMEDESCAPE, bCat(bU32(0x1002), bU32(4), bU32(0), []byte{0x41, 0, 0, 0})))
	accept("Named-driver4-in1", EMR_NAMEDESCAPE, escapeEffectFrameWithParams(EMR_NAMEDESCAPE, bCat(bU32(0x0C01), bU32(4), bU32(1), []byte{0x41, 0, 0, 0, 0x7F})))
	accept("Named-driver6-in5-nonzero-padding", EMR_NAMEDESCAPE, escapeEffectFrameWithParams(EMR_NAMEDESCAPE, bCat(bU32(0x11D8), bU32(6), bU32(5), []byte{0x71, 0x9A, 0xA8, 0x52, 0, 0}, []byte{1, 2, 3, 4, 5}, []byte{0xE1})))
	// SETLINKEDUFIS: Reserved is arbitrary for every count; entries are opaque.
	for _, reserved := range []uint64{0, 1, math.MaxUint64, 0x0102030405060708, 0xAA55AA55AA55AA55} {
		accept(fmt.Sprintf("Linked-count0-reserved-%016x", reserved), EMR_SETLINKEDUFIS, escapeEffectRaw(EMR_SETLINKEDUFIS, 20, bCat(bU32(0), bU64(reserved))))
		accept(fmt.Sprintf("Linked-count1-reserved-%016x", reserved), EMR_SETLINKEDUFIS, escapeEffectRaw(EMR_SETLINKEDUFIS, 28, bCat(bU32(1), bU64(0x1122334455667788), bU64(reserved))))
		accept(fmt.Sprintf("Linked-count2-reserved-%016x", reserved), EMR_SETLINKEDUFIS, escapeEffectFrameWithParams(EMR_SETLINKEDUFIS, bCat(bU32(2), bU64(0x0101010101010101), bU64(0x8080808080808080), bU64(reserved))))
	}
	// COLORMATCHTOTARGETW: opaque name/data counts, odd lengths and padding.
	accept("ColorMatch-name1-data0", EMR_COLORMATCHTOTARGETW, escapeEffectFrameWithParams(EMR_COLORMATCHTOTARGETW, bCat(bU32(csEnable), bU32(colorMatchEmbedded), bU32(1), bU32(0), []byte{0x41})))
	accept("ColorMatch-name0-data1", EMR_COLORMATCHTOTARGETW, escapeEffectFrameWithParams(EMR_COLORMATCHTOTARGETW, bCat(bU32(csDisable), bU32(colorMatchNotEmbedded), bU32(0), bU32(1), []byte{0xEE})))
	accept("ColorMatch-name5-data3-padding", EMR_COLORMATCHTOTARGETW, escapeEffectFrameWithParams(EMR_COLORMATCHTOTARGETW, bCat(bU32(csDeleteTransform), bU32(colorMatchEmbedded), bU32(5), bU32(3), []byte("abcde"), []byte{0xDE, 0xAD, 0xBE}, []byte{0x91, 0x92})))
	// SETICMPROFILEA/W: odd lengths, missing terminators and padding pass.
	accept("ICM-A-name5-data4", EMR_SETICMPROFILEA, escapeEffectFrameWithParams(EMR_SETICMPROFILEA, bCat(bU32(1), bU32(5), bU32(4), []byte("p.icm"), []byte{1, 2, 3, 4})))
	accept("ICM-W-name1-data0", EMR_SETICMPROFILEW, escapeEffectFrameWithParams(EMR_SETICMPROFILEW, bCat(bU32(0), bU32(1), bU32(0), []byte{0x41})))
	accept("ICM-A-name0-data1", EMR_SETICMPROFILEA, escapeEffectFrameWithParams(EMR_SETICMPROFILEA, bCat(bU32(0x80000000), bU32(0), bU32(1), []byte{0xEE})))
	accept("ICM-W-name3-data5-padding", EMR_SETICMPROFILEW, escapeEffectFrameWithParams(EMR_SETICMPROFILEW, bCat(bU32(0xFFFFFFFF), bU32(3), bU32(5), []byte{0x41, 0, 0x42}, []byte{1, 2, 3, 4, 5}, []byte{0x91, 0x92})))
	for _, tc := range accepted {
		t.Run("accepted/"+tc.name, func(t *testing.T) {
			rec := tc.rec
			required := int(minRecordSize[tc.typ])
			if len(rec) < required || len(rec)%4 != 0 || binary.LittleEndian.Uint32(rec[0:4]) != tc.typ || int(binary.LittleEndian.Uint32(rec[4:8])) != len(rec) {
				t.Fatalf("bad accepted fixture len=%d declared=%d required=%d type=%#x", len(rec), binary.LittleEndian.Uint32(rec[4:8]), required, tc.typ)
			}
			escapeEffectCheckAccepted(t, tc.typ, rec)
		})
	}
}
