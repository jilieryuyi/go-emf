package emf

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"math"
	"reflect"
	"testing"
)

func paletteEffectExact(typ, size uint32, body []byte) []byte {
	return bCat(bU32(typ), bU32(size), body)
}

func paletteEffectRecord(typ uint32, reserved uint32) []byte {
	if typ == EMR_REALIZEPALETTE {
		return paletteEffectExact(typ, 8, nil)
	}
	return paletteEffectExact(typ, 24, bCat(bU32(3), bU32(1), bU32(2), bU32(reserved)))
}

// paletteEffectSetup uses a valid local palette and two edits. The saved clone
// is distinct from the live palette, which has been resized to three entries.
func paletteEffectSetup() [][]byte {
	return [][]byte{
		paletteCreateRec(3, color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}, color.RGBA{R: 0x44, G: 0x55, B: 0x66, A: 255}),
		paletteSelectRec(3),
		rawRec(EMR_SAVEDC, nil),
		paletteSetRec(3, 0, 1, color.RGBA{R: 0xB2, G: 0xC3, B: 0xD4, A: 255}),
		paletteSetRec(3, 1, 1, color.RGBA{R: 0xE5, G: 0xF6, B: 0x07, A: 255}),
		paletteResizeRec(3, 3),
		clipRestoreRec(-1),
		rawRec(EMR_SETBKMODE, bU32(1)),
	}
}

func paletteEffectExpected(t *testing.T, recs ...[]byte) *EMF {
	t.Helper()
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
	stateTestPlayDirect(t, e, recs...)
	return e
}

// paletteEffectWireExpected evaluates the same complete stream through Play.
// Expected state for ParseWithOptions/Play tests must come from that device
// lifecycle, not from a bare record harness that never ran beginPlayback.
func paletteEffectWireExpected(t *testing.T, data []byte) *EMF {
	t.Helper()
	dev := &recDevice{}
	e, err := ParseWithOptions(data, dev, DefaultParseOptions())
	if err != nil {
		t.Fatalf("expected-state Parse: %v", err)
	}
	if err = e.Play(); err != nil {
		t.Fatalf("expected-state Play: %v", err)
	}
	stateTestNoDraw(t, dev)
	return e
}

type paletteEffectSnapshot struct {
	dc, saved           deviceContext
	selected, savedCopy *paletteObj
	savedAddr           *deviceContext
}

func paletteEffectSeed(t *testing.T, typ uint32) (*EMF, paletteEffectSnapshot) {
	t.Helper()
	recs := paletteEffectSetup()
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
	stateTestPlayDirect(t, e, recs[:6]...)
	live, saved := e.dc.palette, e.dc.stack[0].palette
	if live == nil || saved == nil || live == saved || len(e.dc.stack) != 1 || len(live.entries) != 3 || len(saved.entries) != 2 {
		t.Fatalf("bad seed: live=%#v saved=%#v stack=%d", live, saved, len(e.dc.stack))
	}
	if live.entries[0] != (color.RGBA{R: 0xB2, G: 0xC3, B: 0xD4, A: 255}) || saved.entries[0] != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}) {
		t.Fatalf("seed entries: live=%+v saved=%+v", live.entries, saved.entries)
	}
	return e, paletteEffectSnapshot{
		dc: e.dc.clone(), saved: e.dc.stack[0].clone(), selected: live, savedCopy: saved, savedAddr: &e.dc.stack[0],
	}
}

func paletteEffectCheckUnchanged(t *testing.T, e *EMF, snap paletteEffectSnapshot) {
	t.Helper()
	stateTestNeedSameDC(t, "live state", &e.dc, &snap.dc, false)
	stateTestNeedSameDC(t, "saved state", &e.dc.stack[0], &snap.saved, false)
	if len(e.dc.stack) != 1 || &e.dc.stack[0] != snap.savedAddr || e.dc.palette != snap.selected || e.dc.objects[3] != snap.selected ||
		e.dc.stack[0].palette != snap.savedCopy || e.dc.stack[0].objects[3] != snap.savedCopy {
		t.Fatalf("rejected effect changed object identity or saved snapshot storage: %#v", e.dc)
	}
}

func paletteEffectNoDrawCalls(t *testing.T, dev *recDevice, calls int) {
	t.Helper()
	want := &recDevice{beginCalls: calls, endCalls: calls}
	if !reflect.DeepEqual(dev, want) {
		t.Fatalf("expected %d begin/end lifecycle pairs and no drawing callbacks: got %#v", calls, dev)
	}
}

func paletteEffectErrAt(err error, typ uint32, idx int, off int64) bool {
	var ue *UnsupportedError
	var pe *ParseError
	return errors.As(err, &ue) && !errors.As(err, &pe) && errors.Is(err, ErrUnsupported) && ue.Feature == RecordName(typ) && ue.RecordType == typ && ue.RecordIndex == idx && ue.Offset == off
}

func TestPaletteEffectWirePolicies(t *testing.T) {
	setup := paletteEffectSetup()
	for _, typ := range []uint32{EMR_REALIZEPALETTE, EMR_COLORCORRECTPALETTE} {
		reserved := uint32(0)
		what := "REALIZEPALETTE device palette mapping"
		if typ == EMR_COLORCORRECTPALETTE {
			reserved, what = 0xFFFFFFFF, "COLORCORRECTPALETTE WCS color correction"
		}
		// Default options are strict+Warn. This complete wire oracle includes
		// the effect and the trailing RESTORE/SETBKMODE without applying either
		// palette effect, and comes from Play's real DC/device lifecycle.
		expectedRecs := append(append([][]byte{}, setup[:6]...), paletteEffectRecord(typ, reserved), setup[6], setup[7])
		expected := paletteEffectWireExpected(t, buildEMF(expectedRecs...))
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
					data := buildEMF(expectedRecs...)
					at := objTWireLayout(t, expectedRecs...)[6]
					original := append([]byte(nil), data...)
					dev := &recDevice{}
					e, err := ParseWithOptions(data, dev, ParseOptions{Strict: strict, UnsupportedPolicy: tc.policy})
					if err != nil || e == nil || len(e.Diagnostics()) != 0 || len(e.dc.objects) != 0 || dev.beginCalls != 0 {
						t.Fatalf("Parse of fixed wire record: e=%v err=%v diagnostics=%+v dev=%+v", e != nil, err, e.Diagnostics(), dev)
					}
					err = e.Play()
					if tc.wantErr {
						if !paletteEffectErrAt(err, typ, at.Index, at.Offset) {
							t.Fatalf("got %#v, want located UnsupportedError", err)
						}
						if len(e.Diagnostics()) != 0 || !bytes.Equal(data, original) {
							t.Fatalf("Fail diagnostics=%+v inputModified=%v", e.Diagnostics(), !bytes.Equal(data, original))
						}
						stateTestNoDraw(t, dev)
						// Playback stops at the effect: the live prefix is committed,
						// but RESTORE and the trailing SETBKMODE have not run.
						// expected is the later state, so check independent invariants here.
						live, saved := e.dc.palette, &e.dc.stack[0]
						if len(e.dc.stack) != 1 || e.dc.bkMode != 0 || live != e.dc.objects[3] || live == nil || live == saved.palette || len(live.entries) != 3 ||
							live.entries[0] != (color.RGBA{R: 0xB2, G: 0xC3, B: 0xD4, A: 255}) || live.entries[1] != (color.RGBA{R: 0xE5, G: 0xF6, B: 0x07, A: 255}) {
							t.Fatalf("failure exposed, consumed, or edited the live palette: bk=%d stack=%d live=%+v", e.dc.bkMode, len(e.dc.stack), e.dc.palette)
						}
						if saved.objects[3] != saved.palette || len(saved.palette.entries) != 2 ||
							saved.palette.entries[0] != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}) ||
							saved.palette.entries[1] != (color.RGBA{R: 0x44, G: 0x55, B: 0x66, A: 255}) {
							t.Fatalf("failure consumed or edited the saved clone: %+v", saved.palette)
						}
						return
					}
					if err != nil {
						t.Fatalf("non-fatal policy stopped playback: %v", err)
					}
					diags := e.Diagnostics()
					if tc.wantDiag {
						if len(diags) != 1 || diags[0].Offset != at.Offset || diags[0].RecordIndex != at.Index || diags[0].RecordType != typ || !bytes.Contains([]byte(diags[0].Message), []byte(what)) {
							t.Fatalf("diagnostics=%+v, want one localized unsupported warning", diags)
						}
					} else if len(diags) != 0 {
						t.Fatalf("Ignored emitted diagnostics: %+v", diags)
					}
					if !bytes.Equal(data, original) {
						t.Fatal("Play modified caller-owned EMF bytes")
					}
					stateTestNeedSameDC(t, "continued stream", &e.dc, &expected.dc, false)
					if e.dc.bkMode != 1 || len(e.dc.stack) != 0 || len(e.dc.palette.entries) != 2 || e.dc.palette.entries[0] != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}) {
						t.Fatalf("trailing RESTORE/SETBKMODE or independent saved palette wrong: bk=%d stack=%d entries=%+v", e.dc.bkMode, len(e.dc.stack), e.dc.palette.entries)
					}
					stateTestNoDraw(t, dev)
				})
			}
		}
	}
}

func TestPaletteEffectDefaultWarnsAndReplayResets(t *testing.T) {
	setup := paletteEffectSetup()
	for _, typ := range []uint32{EMR_REALIZEPALETTE, EMR_COLORCORRECTPALETTE} {
		t.Run(RecordName(typ), func(t *testing.T) {
			recs := append(append([][]byte{}, setup[:6]...), paletteEffectRecord(typ, math.MaxUint32), setup[6], setup[7])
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
			if err != nil || e == nil || dev.beginCalls != 0 {
				t.Fatalf("Parse: e=%v err=%v begin=%d", e != nil, err, dev.beginCalls)
			}
			if err = e.Play(); err != nil {
				t.Fatalf("default Warn must continue: %v", err)
			}
			ds := e.Diagnostics()
			if len(ds) != 1 || ds[0].Offset != at.Offset || ds[0].RecordIndex != at.Index || ds[0].RecordType != typ || ds[0].Message == "" {
				t.Fatalf("diagnostics=%+v, want located default warning", ds)
			}
			stateTestNeedSameDC(t, "warn result", &e.dc, &expected.dc, false)
			stateTestNoDraw(t, dev)
			if !bytes.Equal(data, original) {
				t.Fatal("Play modified caller-owned EMF bytes")
			}

			// Replay the same parsed EMF: the second Play resets the DC and
			// honors a changed policy. Diagnostics are cumulative, not DC state.
			e.opts.UnsupportedPolicy = UnsupportedFail
			err = e.Play()
			// Diagnostics are cumulative on the EMF, not device state. This
			// failed replay must append no new diagnostic to the earlier Warn.
			replayDiags := e.Diagnostics()
			if !paletteEffectErrAt(err, typ, at.Index, at.Offset) || !reflect.DeepEqual(replayDiags, ds) || len(dev.fills) != 0 || len(dev.solids) != 0 || len(dev.texts) != 0 {
				t.Fatalf("replay Fail: err=%v diagnostics=%+v fills=%d solids=%d texts=%d", err, replayDiags, len(dev.fills), len(dev.solids), len(dev.texts))
			}
			paletteEffectNoDrawCalls(t, dev, 2)
			if e.dc.palette == nil || e.dc.palette != e.dc.objects[3] || e.dc.palette == e.dc.stack[0].palette || len(e.dc.stack) != 1 || e.dc.bkMode == 1 || len(e.dc.palette.entries) != 3 {
				t.Fatalf("replay Fail did not retain only the live prefix state: %#v", e.dc)
			}
			// Reset to Warn and replay again: the stream is still intact and
			// recovers its complete non-drawing result. The fresh warning is
			// appended after the earlier warning; no diagnostic is lost.
			e.opts.UnsupportedPolicy = UnsupportedWarn
			if err = e.Play(); err != nil {
				t.Fatalf("replay Warn: %v", err)
			}
			allDiags := e.Diagnostics()
			if len(allDiags) != 2 || !reflect.DeepEqual(allDiags[:1], ds) {
				t.Fatalf("replay Warn diagnostics=%+v, want prior warning plus one fresh warning", allDiags)
			}
			ds = allDiags[1:]
			if ds[0].Offset != at.Offset || ds[0].RecordIndex != at.Index || ds[0].RecordType != typ || ds[0].Message == "" {
				t.Fatalf("replay Warn diagnostics=%+v", ds)
			}
			stateTestNeedSameDC(t, "replay warn result", &e.dc, &expected.dc, false)
			if !bytes.Equal(data, original) {
				t.Fatal("repeated Play modified caller-owned EMF bytes")
			}
			paletteEffectNoDrawCalls(t, dev, 3)
		})
	}
}

func TestPaletteEffectDirectFraming(t *testing.T) {
	for _, typ := range []uint32{EMR_REALIZEPALETTE, EMR_COLORCORRECTPALETTE} {
		required := 8
		if typ == EMR_COLORCORRECTPALETTE {
			required = 24
		}
		good := paletteEffectRecord(typ, 0xF0E0D0C0)
		if len(good) != required || int(minRecordSize[typ]) != required {
			t.Fatalf("%s fixture=%d handler=%d scanMin=%d", RecordName(typ), len(good), required, minRecordSize[typ])
		}
		for n := 0; n < required; n++ {
			t.Run(fmt.Sprintf("%s/truncated/%d", RecordName(typ), n), func(t *testing.T) {
				for _, strict := range []bool{true, false} {
					e, snap := paletteEffectSeed(t, typ)
					e.opts.Strict = strict
					e.idx, e.off = 23, 987
					err := e.playRecord(typ, good[:n])
					if strict {
						var pe *ParseError
						if !errors.As(err, &pe) || pe.Kind != ErrTruncated || pe.Offset != 987 || pe.RecordIndex != 23 || pe.RecordType != typ || pe.Msg == "" || len(e.Diagnostics()) != 0 {
							t.Fatalf("len=%d strict=%v err=%#v diagnostics=%+v", n, strict, err, e.Diagnostics())
						}
					} else {
						ds := e.Diagnostics()
						if err != nil || len(ds) != 1 || ds[0].Offset != 987 || ds[0].RecordIndex != 23 || ds[0].RecordType != typ || ds[0].Message == "" {
							t.Fatalf("len=%d compat err=%v diagnostics=%+v", n, err, ds)
						}
					}
					paletteEffectCheckUnchanged(t, e, snap)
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
			{"underfixed", uint32(required - 4), 0, 0, ErrInvalidEMF},
			{"unaligned-plus1", uint32(required + 1), 0, 0, ErrInvalidEMF},
			{"unaligned-plus2", uint32(required + 2), 4, 0, ErrInvalidEMF},
			{"unaligned-plus3", uint32(required + 3), 0, 0, ErrInvalidEMF},
			{"extra-not-backed", uint32(required + 4), 0, 0, ErrTruncated},
			{"extra-backed", uint32(required + 4), 4, 0, ErrInvalidEMF},
			{"large-extra-not-backed", uint32(required + 100), 0, 0, ErrTruncated},
			{"large-extra-backed", uint32(required + 100), 100, 0, ErrInvalidEMF},
			{"maximum-aligned-declared", math.MaxUint32 &^ 3, 0, 0, ErrTruncated},
			{"short-physical", uint32(required), 0, 1, ErrTruncated},
		} {
			for _, strict := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/direct/%s/strict=%v", RecordName(typ), tc.name, strict), func(t *testing.T) {
					rec := paletteEffectExact(typ, tc.declared, good[8:])
					rec = append(rec, make([]byte, tc.extra)...)
					if tc.trim > 0 {
						rec = rec[:len(rec)-tc.trim]
					}
					e, snap := paletteEffectSeed(t, typ)
					e.opts.Strict = strict
					e.idx, e.off = 23, 987
					err := e.playRecord(typ, rec)
					if strict {
						var pe *ParseError
						var ue *UnsupportedError
						if !errors.As(err, &pe) || errors.As(err, &ue) || errors.Is(err, ErrUnsupported) || pe.Kind != tc.kind || pe.Offset != 987 || pe.RecordIndex != 23 || pe.RecordType != typ || pe.Msg == "" || len(e.Diagnostics()) != 0 {
							t.Fatalf("declared=%#x extra=%d trim=%d err=%#v, want %v", tc.declared, tc.extra, tc.trim, err, tc.kind)
						}
					} else {
						ds := e.Diagnostics()
						if err != nil || len(ds) != 1 || ds[0].RecordType != typ || ds[0].Offset != 987 || ds[0].RecordIndex != 23 || ds[0].Message == "" {
							t.Fatalf("declared=%#x extra=%d trim=%d compat err=%v diagnostics=%+v", tc.declared, tc.extra, tc.trim, err, ds)
						}
					}
					paletteEffectCheckUnchanged(t, e, snap)
				})
			}
		}
		// Direct-call bytes beyond this record's declared extent are not part
		// of the record. Only the declared fixed fields are classified here.
		for _, strict := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/direct/tail/strict=%v", RecordName(typ), strict), func(t *testing.T) {
				rec := append(append([]byte(nil), good...), 0xDE, 0xAD, 0xBE, 0xEF)
				e, snap := paletteEffectSeed(t, typ)
				e.opts.Strict = strict
				e.opts.UnsupportedPolicy = UnsupportedFail
				e.idx, e.off = 23, 987
				err := e.playRecord(typ, rec)
				var pe *ParseError
				if !paletteEffectErrAt(err, typ, 23, 987) || errors.As(err, &pe) || len(e.Diagnostics()) != 0 {
					t.Fatalf("well-declared prefix with direct tail: err=%#v diagnostics=%+v", err, e.Diagnostics())
				}
				paletteEffectCheckUnchanged(t, e, snap)
			})
		}
	}
}

func TestPaletteEffectReservedIsUnused(t *testing.T) {
	trailing := rawRec(EMR_SETBKMODE, bU32(1))
	expected := paletteEffectExpected(t, trailing)
	for _, v := range []uint32{0, 1, 0x01020304, math.MaxUint32} {
		t.Run(fmt.Sprintf("nReserved=%#x", v), func(t *testing.T) {
			rec := paletteEffectRecord(EMR_COLORCORRECTPALETTE, v)
			data := buildEMF(rec, trailing)
			at := objTWireLayout(t, rec, trailing)[0]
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
				t.Run(tc.name, func(t *testing.T) {
					dev := &recDevice{}
					e, err := ParseWithOptions(data, dev, ParseOptions{Strict: true, UnsupportedPolicy: tc.policy})
					if err != nil {
						t.Fatalf("nonzero undefined nReserved rejected structurally: %v", err)
					}
					original := append([]byte(nil), data...)
					err = e.Play()
					if tc.wantErr {
						if !paletteEffectErrAt(err, EMR_COLORCORRECTPALETTE, at.Index, at.Offset) || len(e.Diagnostics()) != 0 || e.dc.bkMode == 1 {
							t.Fatalf("Fail err=%v diagnostics=%+v bk=%d", err, e.Diagnostics(), e.dc.bkMode)
						}
					} else {
						if err != nil {
							t.Fatalf("non-fatal policy: %v", err)
						}
						ds := e.Diagnostics()
						if tc.wantDiag {
							if len(ds) != 1 || ds[0].Offset != at.Offset || ds[0].RecordIndex != at.Index || ds[0].RecordType != EMR_COLORCORRECTPALETTE || !bytes.Contains([]byte(ds[0].Message), []byte("WCS")) {
								t.Fatalf("diagnostics=%+v, want localized WCS warning", ds)
							}
						} else if len(ds) != 0 {
							t.Fatalf("Ignored diagnostics=%+v", ds)
						}
						stateTestNeedSameDC(t, "trailing apply", &e.dc, &expected.dc, false)
						if e.dc.bkMode != 1 {
							t.Fatalf("non-fatal policy did not reach trailing record: bk=%d", e.dc.bkMode)
						}
					}
					if !bytes.Equal(data, original) {
						t.Fatal("Play modified caller-owned EMF bytes")
					}
					stateTestNoDraw(t, dev)
					if len(e.dc.objects) != 0 || len(e.dc.stack) != 0 || e.dc.palette != nil {
						t.Fatalf("effect created palette state: %#v", e.dc)
					}
				})
			}
		})
	}
}

func TestPaletteEffectWireMalformedFraming(t *testing.T) {
	prefix := rawRec(EMR_SETBKMODE, bU32(1))
	trailing := rawRec(EMR_SETBKMODE, bU32(2))
	expected := paletteEffectExpected(t, prefix, trailing)
	for _, tc := range []struct {
		name       string
		typ        uint32
		physical   uint32
		scanReject bool
		scanIndex  int
		rawStop    bool
		kind       error
	}{
		// raw Size < 8 is rejected before the scanner advances its index.
		// The raw record bytes still fit its 8-byte Type+Size header.
		{"realize-size-4", EMR_REALIZEPALETTE, 4, true, 2, true, ErrInvalidEMF},
		{"colorcorrect-physical-16", EMR_COLORCORRECTPALETTE, 16, true, 0, false, ErrInvalidEMF},
		{"colorcorrect-physical-20", EMR_COLORCORRECTPALETTE, 20, true, 0, false, ErrInvalidEMF},
		{"realize-extra-12", EMR_REALIZEPALETTE, 12, false, 0, false, ErrInvalidEMF},
		{"colorcorrect-extra-28", EMR_COLORCORRECTPALETTE, 28, false, 0, false, ErrInvalidEMF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Type+Size equal the raw extent of the malformed record. For
			// Size < 8 the header still occupies 8 physical bytes, and is
			// rejected by rawSize before a record is sliced.
			var bad []byte
			if tc.physical < 8 {
				bad = bCat(bU32(tc.typ), bU32(tc.physical))
			} else {
				bad = paletteEffectExact(tc.typ, tc.physical, make([]byte, tc.physical-8))
			}
			recs := [][]byte{prefix, bad, trailing}
			data := buildEMF(recs...)
			// For Size >= 8, Size equals the physical bytes in recs and
			// objTWireLayout must use that physical length to advance.
			// For Size < 8, scanning stops in the raw header before recs[2].
			if tc.physical >= 8 {
				if got := objTWireLayout(t, recs...)[1]; got.Offset != 88+int64(len(prefix)) || got.Size != int(tc.physical) {
					t.Fatalf("bad layout=%+v", got)
				}
			} else if int64(len(bad)) != 8 {
				t.Fatalf("raw header fixture length=%d", len(bad))
			}
			at := RecordInfo{Index: 3, Offset: 88 + int64(len(prefix)), Type: tc.typ, Size: int(tc.physical), Name: RecordName(tc.typ)}
			original := append([]byte(nil), data...)

			strictDev := &recDevice{}
			e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
			if tc.scanReject {
				var pe *ParseError
				wantIdx := at.Index
				if tc.scanIndex != 0 {
					wantIdx = tc.scanIndex
				}
				if e != nil || !errors.As(err, &pe) || pe.Kind != tc.kind || pe.Offset != at.Offset || pe.RecordIndex != wantIdx || pe.RecordType != tc.typ || pe.Msg == "" {
					t.Fatalf("strict Parse: e=%v err=%#v, want located malformed scan error at index %d", e != nil, err, wantIdx)
				}
				if strictDev.beginCalls != 0 {
					t.Fatalf("structural rejection began playback: %+v", strictDev)
				}
			} else {
				if err != nil || e == nil || strictDev.beginCalls != 0 {
					t.Fatalf("strict Parse should pass structural minimum before semantic framing: e=%v err=%v dev=%+v", e != nil, err, strictDev)
				}
				err = e.Play()
				var pe *ParseError
				var ue *UnsupportedError
				if !errors.As(err, &pe) || errors.As(err, &ue) || errors.Is(err, ErrUnsupported) || pe.Kind != tc.kind || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != tc.typ || pe.Msg == "" {
					t.Fatalf("strict Play: %#v, want located malformed handler error even with UnsupportedIgnored", err)
				}
				if len(e.Diagnostics()) != 0 || e.dc.bkMode != 1 || len(e.dc.stack) != 0 || len(e.dc.objects) != 0 || len(e.plus.objects) != 0 {
					t.Fatalf("strict handler rejection should stop after prefix without diagnostics: bk=%d dc=%+v plus=%+v diagnostics=%+v", e.dc.bkMode, e.dc, e.plus, e.Diagnostics())
				}
				stateTestNoDraw(t, strictDev)
			}

			// Raw compatibility scanning is not a claim that malformed
			// framing was accepted. When the raw header itself cannot be
			// scanned (size < 8), compat stops after the prefix without
			// calling this record's handler. This is existing scanner behavior,
			// not a palette effect diagnostic.
			compatDev := &recDevice{}
			ce, err := ParseWithOptions(data, compatDev, ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedFail})
			if err != nil || ce == nil || compatDev.beginCalls != 0 {
				t.Fatalf("compat Parse: e=%v err=%v dev=%+v", ce != nil, err, compatDev)
			}
			if err = ce.Play(); err != nil {
				t.Fatalf("compat Play: %v", err)
			}
			ds := ce.Diagnostics()
			if tc.rawStop {
				if len(ds) != 0 || ce.dc.bkMode != 1 || len(ce.dc.objects) != 0 || len(ce.dc.stack) != 0 {
					t.Fatalf("compat raw-stop diagnostics=%+v bk=%d objects=%d stack=%d", ds, ce.dc.bkMode, len(ce.dc.objects), len(ce.dc.stack))
				}
			} else {
				if len(ds) != 1 || ds[0].RecordType != tc.typ || ds[0].Offset != at.Offset || ds[0].RecordIndex != at.Index || ds[0].Message == "" {
					t.Fatalf("compat diagnostics=%+v, want one localized framing warning", ds)
				}
				stateTestNeedSameDC(t, "compat surrounding stream", &ce.dc, &expected.dc, false)
				if ce.dc.bkMode != 2 {
					t.Fatalf("compat did not apply trailing record after skipping bad framing: bk=%d", ce.dc.bkMode)
				}
			}
			stateTestNoDraw(t, compatDev)
			if !bytes.Equal(data, original) {
				t.Fatal("Parse/Play modified caller-owned EMF bytes")
			}
		})
	}
}
