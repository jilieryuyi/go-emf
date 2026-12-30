package emf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"reflect"
	"testing"
)

// escapeEffectLocalized reports whether ds has exactly one diagnostic for the
// given record at the layout position, with a message containing want (when
// non-empty).
func escapeEffectLocalized(ds []Diagnostic, at RecordInfo, typ uint32, want string) bool {
	return len(ds) == 1 && ds[0].Offset == at.Offset && ds[0].RecordIndex == at.Index && ds[0].RecordType == typ && ds[0].Message != "" &&
		(want == "" || bytes.Contains([]byte(ds[0].Message), []byte(want)))
}

// TestEscapeEffectRecordsWirePolicies plays a complete EMF stream with seeded
// palette state before and after each escape-effect record. A well-formed
// record is never a no-op: Fail stops before later records, Warn records one
// localized diagnostic and continues, and Ignored continues silently. Every
// policy must leave caller-owned bytes and drawing callbacks untouched.
func TestEscapeEffectRecordsWirePolicies(t *testing.T) {
	setup := paletteEffectSetup()
	prefix := paletteEffectWireExpected(t, buildEMF(setup[:6]...))
	if prefix.dc.bkMode != 0 || len(prefix.dc.stack) != 1 || prefix.dc.palette == nil || prefix.dc.palette == prefix.dc.stack[0].palette || len(prefix.dc.palette.entries) != 3 {
		t.Fatalf("prefix oracle is not the live edited palette: %#v", prefix.dc)
	}
	for _, spec := range escapeEffectSpecs {
		typ := spec.typ
		rich := escapeEffectRichFixture(typ)
		expectedRecs := append(append([][]byte{}, setup[:6]...), append([]byte(nil), rich...), setup[6], setup[7])
		data := buildEMF(expectedRecs...)
		at := objTWireLayout(t, expectedRecs...)[6]
		expected := paletteEffectWireExpected(t, data)
		if at.Type != typ || at.Index != 8 || expected.dc.bkMode != 1 || len(expected.dc.stack) != 0 || expected.dc.palette == nil || len(expected.dc.palette.entries) != 2 ||
			expected.dc.palette.entries[0] != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}) ||
			expected.dc.palette.entries[1] != (color.RGBA{R: 0x44, G: 0x55, B: 0x66, A: 255}) {
			t.Fatalf("%s oracle wrong: at=%+v bk=%d stack=%d palette=%+v", RecordName(typ), at, expected.dc.bkMode, len(expected.dc.stack), expected.dc.palette)
		}
		for _, strict := range []bool{true, false} {
			mode := "compat"
			if strict {
				mode = "strict"
			}
			for _, tc := range []struct {
				name     string
				policy   UnsupportedPolicy
				wantErr  bool
				wantDiag bool
			}{
				{"fail", UnsupportedFail, true, false},
				{"warn", UnsupportedWarn, false, true},
				{"ignored", UnsupportedIgnored, false, false},
			} {
				t.Run(RecordName(typ)+"/"+mode+"/"+tc.name, func(t *testing.T) {
					original := append([]byte(nil), data...)
					dev := &recDevice{}
					e, err := ParseWithOptions(data, dev, ParseOptions{Strict: strict, UnsupportedPolicy: tc.policy})
					if err != nil || e == nil || len(e.Diagnostics()) != 0 || len(e.dc.objects) != 0 || len(e.dc.stack) != 0 || dev.beginCalls != 0 {
						t.Fatalf("Parse of well-formed wire record: e=%v err=%v diagnostics=%+v objects=%d begin=%d", e != nil, err, e.Diagnostics(), len(e.dc.objects), dev.beginCalls)
					}
					err = e.Play()
					if tc.wantErr {
						if !paletteEffectErrAt(err, typ, at.Index, at.Offset) || len(e.Diagnostics()) != 0 {
							t.Fatalf("Fail err=%#v diagnostics=%+v", err, e.Diagnostics())
						}
						if !bytes.Equal(data, original) {
							t.Fatal("Play modified caller-owned EMF bytes")
						}
						stateTestNoDraw(t, dev)
						// Playback stopped at the effect: only the live prefix is
						// committed. RESTORE and the trailing SETBKMODE have not run.
						stateTestNeedSameDC(t, "stopped at effect", &e.dc, &prefix.dc, false)
						live, saved := e.dc.palette, &e.dc.stack[0]
						if e.dc.bkMode != 0 || len(e.dc.stack) != 1 || live != e.dc.objects[3] || live == nil || live == saved.palette || len(live.entries) != 3 ||
							live.entries[0] != (color.RGBA{R: 0xB2, G: 0xC3, B: 0xD4, A: 255}) || live.entries[1] != (color.RGBA{R: 0xE5, G: 0xF6, B: 0x07, A: 255}) {
							t.Fatalf("failure changed the live palette: bk=%d stack=%d live=%+v", e.dc.bkMode, len(e.dc.stack), live)
						}
						if saved.objects[3] != saved.palette || len(saved.palette.entries) != 2 ||
							saved.palette.entries[0] != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}) || saved.palette.entries[1] != (color.RGBA{R: 0x44, G: 0x55, B: 0x66, A: 255}) {
							t.Fatalf("failure consumed or edited the saved clone: %+v", saved.palette)
						}
						return
					}
					if err != nil {
						t.Fatalf("non-fatal policy stopped playback: %v", err)
					}
					diags := e.Diagnostics()
					if tc.wantDiag {
						if !escapeEffectLocalized(diags, at, typ, spec.warnText) {
							t.Fatalf("diagnostics=%+v, want one localized %q warning", diags, spec.warnText)
						}
					} else if len(diags) != 0 {
						t.Fatalf("Ignored emitted diagnostics: %+v", diags)
					}
					if !bytes.Equal(data, original) {
						t.Fatal("Play modified caller-owned EMF bytes")
					}
					stateTestNeedSameDC(t, "continued stream", &e.dc, &expected.dc, false)
					if e.dc.bkMode != 1 || len(e.dc.stack) != 0 || len(e.dc.palette.entries) != 2 || e.dc.palette.entries[0] != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}) {
						t.Fatalf("trailing RESTORE/SETBKMODE or saved palette wrong: bk=%d stack=%d entries=%+v", e.dc.bkMode, len(e.dc.stack), e.dc.palette.entries)
					}
					stateTestNoDraw(t, dev)
				})
			}
		}
	}
}

// TestEscapeEffectRecordsDefaultWarnsAndReplayResets exercises the documented
// default strict+Warn behavior and replay of the same parsed EMF under changed
// policies. Diagnostics accumulate on the EMF; DC state is rebuilt per Play.
func TestEscapeEffectRecordsDefaultWarnsAndReplayResets(t *testing.T) {
	setup := paletteEffectSetup()
	prefix := paletteEffectWireExpected(t, buildEMF(setup[:6]...))
	for _, spec := range escapeEffectSpecs {
		typ := spec.typ
		t.Run(RecordName(typ), func(t *testing.T) {
			recs := append(append([][]byte{}, setup[:6]...), escapeEffectRichFixture(typ), setup[6], setup[7])
			data := buildEMF(recs...)
			at := objTWireLayout(t, recs...)[6]
			expected := paletteEffectWireExpected(t, data)
			original := append([]byte(nil), data...)
			dev := &recDevice{}
			opts := DefaultParseOptions()
			if !opts.Strict || opts.UnsupportedPolicy != UnsupportedWarn {
				t.Fatalf("default options=%+v, want strict Warn", opts)
			}
			e, err := ParseWithOptions(data, dev, opts)
			if err != nil || e == nil || len(e.Diagnostics()) != 0 || dev.beginCalls != 0 {
				t.Fatalf("Parse: e=%v err=%v diagnostics=%+v begin=%d", e != nil, err, e.Diagnostics(), dev.beginCalls)
			}
			if err = e.Play(); err != nil {
				t.Fatalf("default Warn must report and continue: %v", err)
			}
			ds := e.Diagnostics()
			if !escapeEffectLocalized(ds, at, typ, spec.warnText) {
				t.Fatalf("diagnostics=%+v, want one located default warning", ds)
			}
			stateTestNeedSameDC(t, "warn result", &e.dc, &expected.dc, false)
			stateTestNoDraw(t, dev)
			if !bytes.Equal(data, original) {
				t.Fatal("Play modified caller-owned EMF bytes")
			}

			// Replay under Fail: the DC is rebuilt from the prefix only and the
			// earlier warning is retained without adding a new diagnostic.
			e.opts.UnsupportedPolicy = UnsupportedFail
			err = e.Play()
			replayDiags := e.Diagnostics()
			if !paletteEffectErrAt(err, typ, at.Index, at.Offset) || !reflect.DeepEqual(replayDiags, ds) {
				t.Fatalf("replay Fail: err=%v diagnostics=%+v, want %+v", err, replayDiags, ds)
			}
			if len(dev.fills) != 0 || len(dev.solids) != 0 || len(dev.texts) != 0 {
				t.Fatalf("replay Fail drew: fills=%d solids=%d texts=%d", len(dev.fills), len(dev.solids), len(dev.texts))
			}
			paletteEffectNoDrawCalls(t, dev, 2)
			stateTestNeedSameDC(t, "replay stopped at effect", &e.dc, &prefix.dc, false)
			if e.dc.palette == nil || e.dc.palette != e.dc.objects[3] || e.dc.palette == e.dc.stack[0].palette || len(e.dc.stack) != 1 || e.dc.bkMode != 0 || len(e.dc.palette.entries) != 3 {
				t.Fatalf("replay Fail did not retain only the live prefix state: %#v", e.dc)
			}

			// Restore Warn and replay again: the stream is intact, the earlier
			// diagnostic is preserved and one fresh warning is appended.
			e.opts.UnsupportedPolicy = UnsupportedWarn
			if err = e.Play(); err != nil {
				t.Fatalf("replay Warn: %v", err)
			}
			allDiags := e.Diagnostics()
			if len(allDiags) != 2 || !reflect.DeepEqual(allDiags[:1], ds) {
				t.Fatalf("replay Warn diagnostics=%+v, want prior warning plus one fresh warning", allDiags)
			}
			if second := allDiags[1]; !escapeEffectLocalized([]Diagnostic{second}, at, typ, spec.warnText) {
				t.Fatalf("replayed warning not localized: %+v", second)
			}
			stateTestNeedSameDC(t, "replay warn result", &e.dc, &expected.dc, false)
			if !bytes.Equal(data, original) {
				t.Fatal("repeated Play modified caller-owned EMF bytes")
			}
			paletteEffectNoDrawCalls(t, dev, 3)
		})
	}
}

// TestEscapeEffectRecordsWireMalformedFraming distinguishes raw scanner
// rejection, the structural minimum enforced before the handler in strict
// mode, and handler-level malformed fields. Strict mode rejects every case;
// compatibility mode reports handler-level problems with one localized
// diagnostic and continues, which is diagnose-and-skip, not acceptance.
func TestEscapeEffectRecordsWireMalformedFraming(t *testing.T) {
	prefix := rawRec(EMR_SETBKMODE, bU32(1))
	trailing := rawRec(EMR_SETBKMODE, bU32(2))
	expected := paletteEffectExpected(t, prefix, trailing)
	if expected.dc.bkMode != 2 || len(expected.dc.objects) != 0 || len(expected.dc.stack) != 0 {
		t.Fatalf("surrounding-stream oracle wrong: %#v", expected.dc)
	}
	// rawRejected plays a stream whose middle record the raw scanner refuses.
	// Both modes stop before the handler. Compat scanning silently stops after
	// applying only the prefix, which is not acceptance of the bad record.
	rawRejected := func(t *testing.T, data []byte, typ uint32, at RecordInfo) {
		t.Helper()
		original := append([]byte(nil), data...)
		strictDev := &recDevice{}
		e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
		var pe *ParseError
		var ue *UnsupportedError
		if e != nil || !errors.As(err, &pe) || errors.As(err, &ue) || errors.Is(err, ErrUnsupported) || pe.Kind != ErrInvalidEMF || pe.Offset != at.Offset || pe.RecordIndex != 2 || pe.RecordType != typ || pe.Msg == "" || strictDev.beginCalls != 0 {
			t.Fatalf("strict Parse: e=%v err=%#v dev=%+v", e != nil, err, strictDev)
		}
		compatDev := &recDevice{}
		ce, err := ParseWithOptions(data, compatDev, ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedFail})
		if err != nil || ce == nil || compatDev.beginCalls != 0 {
			t.Fatalf("compat Parse: e=%v err=%v dev=%+v", ce != nil, err, compatDev)
		}
		if err = ce.Play(); err != nil {
			t.Fatalf("compat Play stops raw scanning without calling the handler: %v", err)
		}
		if ds := ce.Diagnostics(); len(ds) != 0 {
			t.Fatalf("compat raw-stop diagnostics=%+v", ds)
		}
		if ce.dc.bkMode != 1 || len(ce.dc.objects) != 0 || len(ce.dc.stack) != 0 || ce.dc.palette != nil {
			t.Fatalf("compat advanced past a raw-rejected record: %#v", ce.dc)
		}
		stateTestNoDraw(t, compatDev)
		if !bytes.Equal(data, original) {
			t.Fatal("Parse/Play modified caller-owned EMF bytes")
		}
	}
	for _, spec := range escapeEffectSpecs {
		typ := spec.typ
		required := spec.required
		t.Run(RecordName(typ), func(t *testing.T) {
			// Case 1: raw Size < 8. The Type+Size header still occupies eight
			// physical bytes, and the raw scanner rejects Size before it slices
			// or advances its index.
			t.Run("raw-size-4", func(t *testing.T) {
				bad := bCat(bU32(typ), bU32(4))
				rawRejected(t, buildEMF(prefix, bad, trailing), typ, RecordInfo{Index: 3, Offset: 88 + int64(len(prefix)), Type: typ, Size: 4})
			})
			// Case 2: declared Size is not a multiple of four, even though the
			// physical bytes equal Size exactly.
			t.Run("raw-unaligned-size", func(t *testing.T) {
				bad := escapeEffectRaw(typ, uint32(required+1), make([]byte, required+1-8))
				rawRejected(t, buildEMF(prefix, bad, trailing), typ, RecordInfo{Index: 3, Offset: 88 + int64(len(prefix)), Type: typ, Size: required + 1})
			})

			// Case 3: a 4-byte-aligned frame below the structural minimum is
			// rejected by strict scanning before the handler runs, regardless of
			// UnsupportedPolicy. Compat scanning skips the minimum, so the
			// handler diagnoses the short record as framing, and playback goes
			// on to the trailing record. The record is never reported as a
			// well-formed unsupported effect.
			t.Run("below-structural-minimum", func(t *testing.T) {
				size := required - 4
				if size < 8 {
					t.Fatalf("%s structural minimum %d has no aligned frame below it", RecordName(typ), required)
				}
				bad := paletteEffectExact(typ, uint32(size), make([]byte, size-8))
				recs := [][]byte{prefix, bad, trailing}
				data := buildEMF(recs...)
				at := objTWireLayout(t, recs...)[1]
				if at.Offset != 88+int64(len(prefix)) || at.Size != size || at.Type != typ {
					t.Fatalf("layout=%+v", at)
				}
				original := append([]byte(nil), data...)
				for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
					t.Run(fmt.Sprintf("strict/policy=%d", policy), func(t *testing.T) {
						strictDev := &recDevice{}
						e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: policy})
						var pe *ParseError
						var ue *UnsupportedError
						if e != nil || !errors.As(err, &pe) || errors.As(err, &ue) || errors.Is(err, ErrUnsupported) || pe.Kind != ErrInvalidEMF || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != typ || pe.Msg == "" || strictDev.beginCalls != 0 {
							t.Fatalf("strict Parse: e=%v err=%#v dev=%+v", e != nil, err, strictDev)
						}
					})
					t.Run(fmt.Sprintf("compat/policy=%d", policy), func(t *testing.T) {
						dev := &recDevice{}
						e, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: policy})
						if err != nil || e == nil || len(e.Diagnostics()) != 0 || dev.beginCalls != 0 {
							t.Fatalf("compat Parse: e=%v err=%v diagnostics=%+v dev=%+v", e != nil, err, e.Diagnostics(), dev)
						}
						if err = e.Play(); err != nil {
							t.Fatalf("compat Play: %v", err)
						}
						if ds := e.Diagnostics(); !escapeEffectLocalized(ds, at, typ, "") {
							t.Fatalf("compat diagnostics=%+v, want one localized framing warning", ds)
						}
						stateTestNeedSameDC(t, "compat surrounding stream", &e.dc, &expected.dc, false)
						if e.dc.bkMode != 2 || len(e.dc.objects) != 0 || len(e.dc.stack) != 0 || len(e.plus.objects) != 0 {
							t.Fatalf("compat did not diagnose-and-skip to trailing record: %#v", e.dc)
						}
						stateTestNoDraw(t, dev)
						if !bytes.Equal(data, original) {
							t.Fatal("Parse/Play modified caller-owned EMF bytes")
						}
					})
				}
			})

			// Case 4: frames that satisfy raw scanning and the structural
			// minimum but violate handler-level framing or field constraints.
			// Strict Play returns a located ParseError regardless of policy;
			// compat reports one localized diagnostic and continues.
			type malformedCase struct {
				name string
				kind error
				rec  []byte
			}
			var malformed []malformedCase
			add := func(name string, kind error, rec []byte) {
				malformed = append(malformed, malformedCase{name, kind, rec})
			}
			switch typ {
			case EMR_GLSRECORD:
				add("count1-size12", ErrTruncated, escapeEffectRaw(typ, 12, bU32(1)))
			case EMR_GLSBOUNDEDRECORD:
				add("count1-size28", ErrTruncated, escapeEffectRaw(typ, 28, bCat(bI32(-7), bI32(13), bI32(2049), bI32(-40), bU32(1))))
			case EMR_PIXELFORMAT:
				add("nVersion0", ErrInvalidEMF, escapeEffectFrameWithParams(typ, escapeEffectPFD(0, pfdDoubleBuffer, 0x5A)))
				add("both-exclusive-flags", ErrInvalidEMF, escapeEffectFrameWithParams(typ, escapeEffectPFD(pfdVersion, pfdDoubleBuffer|pfdSupportGDI, 0x5A)))
				add("bad-nVersion-and-flags", ErrInvalidEMF, escapeEffectFrameWithParams(typ, escapeEffectPFD(0xFFFF, 0xFFFFFFFF, 0x5A)))
			case EMR_DRAWESCAPE, EMR_EXTESCAPE:
				add("count1-size16", ErrTruncated, escapeEffectRaw(typ, 16, bCat(bU32(0x0201), bU32(1))))
				add("bad-iEscape", ErrInvalidEMF, escapeEffectRaw(typ, 16, bCat(bU32(0x0024), bU32(0))))
			case EMR_NAMEDESCAPE:
				add("driver4-in0-size20", ErrTruncated, escapeEffectRaw(typ, 20, bCat(bU32(0x0202), bU32(4), bU32(0))))
				add("empty-name-terminator-not-covered", ErrTruncated, escapeEffectRaw(typ, 20, bCat(bU32(0x0202), bU32(2), bU32(0))))
				add("odd-cjDriver", ErrInvalidEMF, escapeEffectRaw(typ, 20, bCat(bU32(0x0202), bU32(1), bU32(0))))
				add("zero-cjDriver", ErrInvalidEMF, escapeEffectRaw(typ, 20, bCat(bU32(0x0202), bU32(0), bU32(0))))
				add("missing-terminator", ErrInvalidEMF, escapeEffectFrameWithParams(typ, bCat(bU32(0x0202), bU32(2), bU32(0), []byte{0x41, 0})))
				add("bad-iEscape", ErrInvalidEMF, escapeEffectRaw(typ, 20, bCat(bU32(0x0024), bU32(2), bU32(0))))
			case EMR_SETLINKEDUFIS:
				add("count1-size20", ErrTruncated, escapeEffectRaw(typ, 20, bCat(bU32(1), make([]byte, 8))))
			case EMR_COLORMATCHTOTARGETW:
				add("name1-size24", ErrTruncated, escapeEffectRaw(typ, 24, bCat(bU32(csEnable), bU32(colorMatchEmbedded), bU32(1), bU32(0))))
				add("action0", ErrInvalidEMF, escapeEffectColorMatch(0, colorMatchEmbedded, nil)())
				add("action4", ErrInvalidEMF, escapeEffectColorMatch(4, colorMatchEmbedded, nil)())
				add("flags2", ErrInvalidEMF, escapeEffectColorMatch(csEnable, 2, nil)())
				add("flags3", ErrInvalidEMF, escapeEffectColorMatch(csDeleteTransform, 3, nil)())
			case EMR_SETICMPROFILEA, EMR_SETICMPROFILEW:
				add("name1-size20", ErrTruncated, escapeEffectRaw(typ, 20, bCat(bU32(0), bU32(1), bU32(0))))
			default:
				// FORCEUFIMAPPING has no handler-level failing field: every
				// 16-byte-or-larger aligned frame is well formed, so only the
				// generic framing cases above apply.
				if required != 16 {
					t.Fatalf("%s has unexpected required size %d", RecordName(typ), required)
				}
			}
			for _, tc := range malformed {
				t.Run("handler/"+tc.name, func(t *testing.T) {
					bad := tc.rec
					if len(bad) < required || len(bad)%4 != 0 || binary.LittleEndian.Uint32(bad[0:4]) != typ || int(binary.LittleEndian.Uint32(bad[4:8])) != len(bad) {
						t.Fatalf("malformed wire fixture len=%d declared=%d type=%#x", len(bad), binary.LittleEndian.Uint32(bad[4:8]), binary.LittleEndian.Uint32(bad[0:4]))
					}
					recs := [][]byte{prefix, bad, trailing}
					data := buildEMF(recs...)
					at := objTWireLayout(t, recs...)[1]
					if at.Offset != 88+int64(len(prefix)) || at.Size != len(bad) || at.Type != typ {
						t.Fatalf("layout=%+v", at)
					}
					original := append([]byte(nil), data...)
					for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
						t.Run(fmt.Sprintf("strict/policy=%d", policy), func(t *testing.T) {
							strictDev := &recDevice{}
							e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: policy})
							if err != nil || e == nil || len(e.Diagnostics()) != 0 || strictDev.beginCalls != 0 {
								t.Fatalf("strict Parse should pass raw scanning: e=%v err=%v diagnostics=%+v dev=%+v", e != nil, err, e.Diagnostics(), strictDev)
							}
							err = e.Play()
							var pe *ParseError
							var ue *UnsupportedError
							if !errors.As(err, &pe) || errors.As(err, &ue) || errors.Is(err, ErrUnsupported) || pe.Kind != tc.kind || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != typ || pe.Msg == "" {
								t.Fatalf("strict Play: %#v, want located %v", err, tc.kind)
							}
							if len(e.Diagnostics()) != 0 || e.dc.bkMode != 1 || len(e.dc.stack) != 0 || len(e.dc.objects) != 0 || len(e.plus.objects) != 0 || e.dc.palette != nil {
								t.Fatalf("strict handler rejection should stop after prefix without diagnostics: bk=%d dc=%+v plus=%+v diagnostics=%+v", e.dc.bkMode, e.dc, e.plus.objects, e.Diagnostics())
							}
							stateTestNoDraw(t, strictDev)
							if !bytes.Equal(data, original) {
								t.Fatal("Parse/Play modified caller-owned EMF bytes")
							}
						})
						t.Run(fmt.Sprintf("compat/policy=%d", policy), func(t *testing.T) {
							dev := &recDevice{}
							e, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: policy})
							if err != nil || e == nil || len(e.Diagnostics()) != 0 || dev.beginCalls != 0 {
								t.Fatalf("compat Parse: e=%v err=%v diagnostics=%+v dev=%+v", e != nil, err, e.Diagnostics(), dev)
							}
							if err = e.Play(); err != nil {
								t.Fatalf("compat Play: %v", err)
							}
							if ds := e.Diagnostics(); !escapeEffectLocalized(ds, at, typ, "") {
								t.Fatalf("compat diagnostics=%+v, want one localized handler diagnostic", ds)
							}
							stateTestNeedSameDC(t, "compat surrounding stream", &e.dc, &expected.dc, false)
							if e.dc.bkMode != 2 || len(e.dc.objects) != 0 || len(e.dc.stack) != 0 || len(e.plus.objects) != 0 {
								t.Fatalf("compat did not diagnose-and-skip to trailing record: %#v", e.dc)
							}
							stateTestNoDraw(t, dev)
							if !bytes.Equal(data, original) {
								t.Fatal("Parse/Play modified caller-owned EMF bytes")
							}
						})
					}
				})
			}
		})
	}
}
