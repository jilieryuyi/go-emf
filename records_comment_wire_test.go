package emf

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"reflect"
	"testing"
)

const commentWireENHMETASig = 0x464D4520

const (
	commentWireWarnSpool       = "EMR_COMMENT_EMFSPOOL embedded EMFSPOOL font definition records are not implemented"
	commentWireWarnMulti       = "EMR_COMMENT_MULTIFORMATS multiple-format image data is not implemented"
	commentWireWarnWinMetafile = "EMR_COMMENT_WINDOWS_METAFILE embedded WMF metafile is not implemented"
	commentWireUnmatchedEnd    = "EMR_COMMENT_ENDGROUP has no matching EMR_COMMENT_BEGINGROUP"
	commentWireUnclosedBegin   = "EMR_COMMENT_BEGINGROUP is not closed by EMR_COMMENT_ENDGROUP"
)

// commentWireExactDiag requires ds to hold exactly one diagnostic located at
// the wire position at, with the given record type and exact message.
func commentWireExactDiag(t *testing.T, ds []Diagnostic, at RecordInfo, typ uint32, msg string) {
	t.Helper()
	if len(ds) != 1 || ds[0].Offset != at.Offset || ds[0].RecordIndex != at.Index || ds[0].RecordType != typ || ds[0].Message != msg {
		t.Fatalf("diagnostics=%+v, want one at offset=%d index=%d type=0x%08X message %q", ds, at.Offset, at.Index, typ, msg)
	}
}

// commentWireNotUnsupported requires err to be a plain *ParseError rather
// than an UnsupportedError.
func commentWireNotUnsupported(t *testing.T, err error) *ParseError {
	t.Helper()
	var pe *ParseError
	var ue *UnsupportedError
	if !errors.As(err, &pe) || errors.As(err, &ue) || errors.Is(err, ErrUnsupported) {
		t.Fatalf("err=%#v, want a positioned ParseError that is not Unsupported", err)
	}
	return pe
}

type commentWireCase struct {
	name string
	rec  []byte
	warn string
}

// commentWireNoOpCases are well-formed comments with no graphics effect that
// must never depend on UnsupportedPolicy.
func commentWireNoOpCases() []commentWireCase {
	return []commentWireCase{
		{"private-word", commentRec(bU32(0x12345678)), ""},
		{"private-two-bytes", commentRec([]byte{0x01, 0x02}), ""},
		{"private-empty-buffer", commentRec(nil), ""},
		{"emfplus-signature-only", commentRec(bU32(emfPlusCommentID)), ""},
		// Unowned tail bytes inside Size are not part of DataSize, so a forged
		// EMF+ word there must not reach the EMF+ stream handler.
		{"private-tail-holds-emfplus-word", bCat(bU32(EMR_COMMENT), bU32(20), bU32(4), bU32(0x12345678), bU32(emfPlusCommentID)), ""},
	}
}

// commentWireUnsupportedCases are well-formed comments whose semantics are
// not implemented. They are not no-ops: each reports through UnsupportedPolicy.
func commentWireUnsupportedCases() []commentWireCase {
	enhMeta := commentTestFormat(commentWireENHMETASig, 0xDEADBEEF, 8, commentTestFormatsEnd(1))
	return []commentWireCase{
		{"emfspool-font", commentRec(commentTestSpool(emrSpoolRecordIdentifier, []byte{0xA5})), commentWireWarnSpool},
		{"public-unknown-low", commentRec(commentTestPublic(0x55, nil)), "EMR_COMMENT_PUBLIC type 0x00000055 is not implemented"},
		{"public-unknown-print-server", commentRec(commentTestPublic(0xABCDEF01, []byte{1, 2, 3})), "EMR_COMMENT_PUBLIC type 0xABCDEF01 is not implemented"},
		{"multiformats-count-zero", commentRec(commentTestMultiPayload(nil, nil)), commentWireWarnMulti},
		{"multiformats-enhmeta", commentRec(commentTestMultiPayload([][]byte{enhMeta}, []byte{1, 2, 3, 4, 5, 6, 7, 8})), commentWireWarnMulti},
		{"winmetafile-empty", commentRec(commentTestWinMeta(0x0300, 0, 0, 0, 0, nil)), commentWireWarnWinMetafile},
		{"winmetafile-data", commentRec(commentTestWinMeta(0x0300, 0, 0x11223344, 0, 3, []byte{9, 8, 7})), commentWireWarnWinMetafile},
	}
}

// TestCommentWirePolicies plays complete EMF streams with a stateful prefix
// and trailing record around each well-formed comment. No-op comments are
// accepted under every mode and policy without diagnostics or drawing.
// Well-formed EMFSPOOL, unknown public, MULTIFORMATS and WINDOWS_METAFILE
// comments follow UnsupportedPolicy: Fail stops before later records with a
// located UnsupportedError, Warn records exactly one localized diagnostic and
// continues, Ignored continues silently.
func TestCommentWirePolicies(t *testing.T) {
	prefix := rawRec(EMR_SETBKMODE, bU32(1))
	trailing := rawRec(EMR_SETBKMODE, bU32(2))
	prefixOracle := paletteEffectExpected(t, prefix)
	if prefixOracle.dc.bkMode != 1 {
		t.Fatalf("prefix oracle bkMode=%d, want 1", prefixOracle.dc.bkMode)
	}

	for _, tc := range commentWireNoOpCases() {
		rec := tc.rec
		t.Run("noop/"+tc.name, func(t *testing.T) {
			recs := [][]byte{prefix, rec, trailing}
			data := buildEMF(recs...)
			at := objTWireLayout(t, recs...)[1]
			if at.Type != EMR_COMMENT || at.Index != 3 || at.Offset != 88+int64(len(prefix)) {
				t.Fatalf("layout=%+v", at)
			}
			expected := paletteEffectWireExpected(t, data)
			if expected.dc.bkMode != 2 {
				t.Fatalf("expected oracle bkMode=%d, want 2", expected.dc.bkMode)
			}
			original := append([]byte(nil), data...)
			for _, strict := range []bool{true, false} {
				for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
					dev := &recDevice{}
					e, err := ParseWithOptions(data, dev, ParseOptions{Strict: strict, UnsupportedPolicy: policy})
					if err != nil || e == nil || dev.beginCalls != 0 {
						t.Fatalf("strict=%v policy=%d Parse: e=%v err=%v dev=%+v", strict, policy, e != nil, err, dev)
					}
					if ds := e.Diagnostics(); len(ds) != 0 {
						t.Fatalf("strict=%v policy=%d Parse diagnostics=%+v", strict, policy, ds)
					}
					if err = e.Play(); err != nil {
						t.Fatalf("strict=%v policy=%d Play: %v", strict, policy, err)
					}
					if ds := e.Diagnostics(); len(ds) != 0 {
						t.Fatalf("strict=%v policy=%d Play diagnostics=%+v", strict, policy, ds)
					}
					if e.commentGroupDepth != 0 || e.commentGroupFirst != (commentGroupMark{}) {
						t.Fatalf("strict=%v policy=%d group state leaked: depth=%d first=%+v", strict, policy, e.commentGroupDepth, e.commentGroupFirst)
					}
					stateTestNeedSameDC(t, "no-op comment stream", &e.dc, &expected.dc, false)
					stateTestNoDraw(t, dev)
					if !bytes.Equal(data, original) {
						t.Fatal("Parse/Play modified caller-owned EMF bytes")
					}
				}
			}
		})
	}

	for _, tc := range commentWireUnsupportedCases() {
		rec := tc.rec
		t.Run("unsupported/"+tc.name, func(t *testing.T) {
			recs := [][]byte{prefix, rec, trailing}
			data := buildEMF(recs...)
			at := objTWireLayout(t, recs...)[1]
			if at.Type != EMR_COMMENT || at.Index != 3 || at.Offset != 88+int64(len(prefix)) {
				t.Fatalf("layout=%+v", at)
			}
			expected := paletteEffectWireExpected(t, data)
			if expected.dc.bkMode != 2 {
				t.Fatalf("expected oracle bkMode=%d, want 2", expected.dc.bkMode)
			}
			original := append([]byte(nil), data...)
			for _, strict := range []bool{true, false} {
				for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
					dev := &recDevice{}
					e, err := ParseWithOptions(data, dev, ParseOptions{Strict: strict, UnsupportedPolicy: policy})
					if err != nil || e == nil || dev.beginCalls != 0 {
						t.Fatalf("strict=%v policy=%d Parse: e=%v err=%v dev=%+v", strict, policy, e != nil, err, dev)
					}
					if ds := e.Diagnostics(); len(ds) != 0 {
						t.Fatalf("strict=%v policy=%d Parse diagnostics=%+v", strict, policy, ds)
					}
					err = e.Play()
					switch policy {
					case UnsupportedFail:
						if !paletteEffectErrAt(err, EMR_COMMENT, at.Index, at.Offset) || len(e.Diagnostics()) != 0 {
							t.Fatalf("strict=%v Fail err=%#v diagnostics=%+v", strict, err, e.Diagnostics())
						}
						stateTestNeedSameDC(t, "stopped before trailing record", &e.dc, &prefixOracle.dc, false)
						if e.dc.bkMode != 1 {
							t.Fatalf("strict=%v Fail applied trailing state: bkMode=%d", strict, e.dc.bkMode)
						}
					case UnsupportedWarn:
						if err != nil {
							t.Fatalf("strict=%v Warn stopped playback: %v", strict, err)
						}
						commentWireExactDiag(t, e.Diagnostics(), at, EMR_COMMENT, tc.warn)
						stateTestNeedSameDC(t, "warned and continued", &e.dc, &expected.dc, false)
						if e.dc.bkMode != 2 {
							t.Fatalf("strict=%v Warn did not continue to trailing record: bkMode=%d", strict, e.dc.bkMode)
						}
					default:
						if err != nil {
							t.Fatalf("strict=%v Ignored stopped playback: %v", strict, err)
						}
						if ds := e.Diagnostics(); len(ds) != 0 {
							t.Fatalf("strict=%v Ignored diagnostics=%+v", strict, ds)
						}
						stateTestNeedSameDC(t, "silently continued", &e.dc, &expected.dc, false)
						if e.dc.bkMode != 2 {
							t.Fatalf("strict=%v Ignored did not continue to trailing record: bkMode=%d", strict, e.dc.bkMode)
						}
					}
					if e.commentGroupDepth != 0 || e.commentGroupFirst != (commentGroupMark{}) {
						t.Fatalf("strict=%v policy=%d group state leaked: depth=%d first=%+v", strict, policy, e.commentGroupDepth, e.commentGroupFirst)
					}
					stateTestNoDraw(t, dev)
					if !bytes.Equal(data, original) {
						t.Fatal("Parse/Play modified caller-owned EMF bytes")
					}
				}
			}
		})
	}
}

// TestCommentWireDefaultNoOpAndReplay exercises the documented default
// strict+Warn behavior and replay of the same parsed EMF under changed
// policies. Diagnostics accumulate on the EMF; DC state is rebuilt per Play.
func TestCommentWireDefaultNoOpAndReplay(t *testing.T) {
	prefix := rawRec(EMR_SETBKMODE, bU32(1))
	trailing := rawRec(EMR_SETBKMODE, bU32(2))
	prefixOracle := paletteEffectExpected(t, prefix)
	opts := DefaultParseOptions()
	if !opts.Strict || opts.UnsupportedPolicy != UnsupportedWarn {
		t.Fatalf("default options=%+v, want strict Warn", opts)
	}

	for _, tc := range commentWireUnsupportedCases() {
		rec := tc.rec
		t.Run(tc.name, func(t *testing.T) {
			recs := [][]byte{prefix, rec, trailing}
			data := buildEMF(recs...)
			at := objTWireLayout(t, recs...)[1]
			expected := paletteEffectWireExpected(t, data)
			original := append([]byte(nil), data...)
			dev := &recDevice{}
			e, err := ParseWithOptions(data, dev, opts)
			if err != nil || e == nil || dev.beginCalls != 0 {
				t.Fatalf("Parse: e=%v err=%v dev=%+v", e != nil, err, dev)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("Parse diagnostics=%+v", ds)
			}
			if err = e.Play(); err != nil {
				t.Fatalf("default Warn must report and continue: %v", err)
			}
			ds := e.Diagnostics()
			commentWireExactDiag(t, ds, at, EMR_COMMENT, tc.warn)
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
			if !paletteEffectErrAt(err, EMR_COMMENT, at.Index, at.Offset) || !reflect.DeepEqual(replayDiags, ds) {
				t.Fatalf("replay Fail: err=%#v diagnostics=%+v, want prior %+v", err, replayDiags, ds)
			}
			if len(dev.fills) != 0 || len(dev.solids) != 0 || len(dev.texts) != 0 || len(dev.plusClears) != 0 {
				t.Fatalf("replay Fail drew: fills=%d solids=%d texts=%d plusClears=%d", len(dev.fills), len(dev.solids), len(dev.texts), len(dev.plusClears))
			}
			paletteEffectNoDrawCalls(t, dev, 2)
			stateTestNeedSameDC(t, "replay stopped at comment", &e.dc, &prefixOracle.dc, false)
			if e.dc.bkMode != 1 {
				t.Fatalf("replay Fail applied trailing state: bkMode=%d", e.dc.bkMode)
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
			commentWireExactDiag(t, allDiags[1:], at, EMR_COMMENT, tc.warn)
			stateTestNeedSameDC(t, "replay warn result", &e.dc, &expected.dc, false)
			if !bytes.Equal(data, original) {
				t.Fatal("repeated Play modified caller-owned EMF bytes")
			}
			paletteEffectNoDrawCalls(t, dev, 3)
		})
	}

	for _, tc := range commentWireNoOpCases() {
		rec := tc.rec
		t.Run("noop/"+tc.name, func(t *testing.T) {
			recs := [][]byte{prefix, rec, trailing}
			data := buildEMF(recs...)
			expected := paletteEffectWireExpected(t, data)
			original := append([]byte(nil), data...)
			dev := &recDevice{}
			e, err := ParseWithOptions(data, dev, opts)
			if err != nil || e == nil || dev.beginCalls != 0 {
				t.Fatalf("Parse: e=%v err=%v dev=%+v", e != nil, err, dev)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("Parse diagnostics=%+v", ds)
			}
			calls := 0
			for _, policy := range []UnsupportedPolicy{UnsupportedWarn, UnsupportedFail, UnsupportedIgnored} {
				e.opts.UnsupportedPolicy = policy
				if err = e.Play(); err != nil {
					t.Fatalf("policy=%d Play: %v", policy, err)
				}
				calls++
				if ds := e.Diagnostics(); len(ds) != 0 {
					t.Fatalf("policy=%d diagnostics=%+v, want none", policy, ds)
				}
				if e.commentGroupDepth != 0 || e.commentGroupFirst != (commentGroupMark{}) {
					t.Fatalf("policy=%d group state leaked: depth=%d first=%+v", policy, e.commentGroupDepth, e.commentGroupFirst)
				}
				stateTestNeedSameDC(t, fmt.Sprintf("replay policy=%d", policy), &e.dc, &expected.dc, false)
				paletteEffectNoDrawCalls(t, dev, calls)
				if !bytes.Equal(data, original) {
					t.Fatal("repeated Play modified caller-owned EMF bytes")
				}
			}
		})
	}
}

// TestCommentWireGroupPairing drives BEGINGROUP/ENDGROUP through real
// buildEMF streams. Pairing is stateful: strict parsing accepts the stateless
// fields, while playback rejects an unmatched ENDGROUP or reports the
// outermost unclosed BEGINGROUP once a complete pass reaches EMR_EOF.
// Compatibility playback diagnoses the same position and continues.
func TestCommentWireGroupPairing(t *testing.T) {
	prefix := rawRec(EMR_SETBKMODE, bU32(1))
	trailing := rawRec(EMR_SETBKMODE, bU32(2))
	prefixOracle := paletteEffectExpected(t, prefix)
	expected := paletteEffectExpected(t, prefix, trailing)
	if prefixOracle.dc.bkMode != 1 || expected.dc.bkMode != 2 {
		t.Fatalf("oracles bkMode=%d/%d, want 1/2", prefixOracle.dc.bkMode, expected.dc.bkMode)
	}
	// Description holds one UTF-16 code unit followed by a NUL terminator.
	desc := bCat(bU16('G'), bU16(0))
	beginOuter := commentRec(commentTestBegin(1, desc))
	beginInner := commentRec(commentTestBegin(0, nil))
	endRec := commentRec(commentTestEnd(nil))

	t.Run("endgroup-without-begin", func(t *testing.T) {
		recs := [][]byte{prefix, endRec, trailing}
		data := buildEMF(recs...)
		at := objTWireLayout(t, recs...)[1]
		if at.Type != EMR_COMMENT || at.Index != 3 {
			t.Fatalf("layout=%+v", at)
		}
		original := append([]byte(nil), data...)
		for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
			strictDev := &recDevice{}
			e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: policy})
			if err != nil || e == nil || strictDev.beginCalls != 0 {
				t.Fatalf("strict policy=%d Parse: e=%v err=%v dev=%+v", policy, e != nil, err, strictDev)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("strict policy=%d Parse diagnostics=%+v", policy, ds)
			}
			err = e.Play()
			pe := commentWireNotUnsupported(t, err)
			if !errors.Is(err, ErrInvalidEMF) || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != EMR_COMMENT || pe.Msg != commentWireUnmatchedEnd {
				t.Fatalf("strict policy=%d Play err=%#v, want located %q", policy, err, commentWireUnmatchedEnd)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("strict policy=%d Play diagnostics=%+v", policy, ds)
			}
			if e.commentGroupDepth != 0 || e.commentGroupFirst != (commentGroupMark{}) {
				t.Fatalf("strict policy=%d group state=%d/%+v", policy, e.commentGroupDepth, e.commentGroupFirst)
			}
			stateTestNeedSameDC(t, "strict stopped at unmatched ENDGROUP", &e.dc, &prefixOracle.dc, false)
			paletteEffectNoDrawCalls(t, strictDev, 1)
			if !bytes.Equal(data, original) {
				t.Fatal("Parse/Play modified caller-owned EMF bytes")
			}
		}
		for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
			dev := &recDevice{}
			e, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: policy})
			if err != nil || e == nil || dev.beginCalls != 0 {
				t.Fatalf("compat policy=%d Parse: e=%v err=%v dev=%+v", policy, e != nil, err, dev)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("compat policy=%d Parse diagnostics=%+v", policy, ds)
			}
			if err = e.Play(); err != nil {
				t.Fatalf("compat policy=%d Play: %v", policy, err)
			}
			commentWireExactDiag(t, e.Diagnostics(), at, EMR_COMMENT, commentWireUnmatchedEnd)
			if e.commentGroupDepth != 0 || e.commentGroupFirst != (commentGroupMark{}) {
				t.Fatalf("compat policy=%d group state=%d/%+v", policy, e.commentGroupDepth, e.commentGroupFirst)
			}
			stateTestNeedSameDC(t, "compat continued past unmatched ENDGROUP", &e.dc, &expected.dc, false)
			if e.dc.bkMode != 2 {
				t.Fatalf("compat policy=%d did not play trailing record: bkMode=%d", policy, e.dc.bkMode)
			}
			stateTestNoDraw(t, dev)
			if !bytes.Equal(data, original) {
				t.Fatal("Parse/Play modified caller-owned EMF bytes")
			}
		}
	})

	t.Run("begin-without-end", func(t *testing.T) {
		recs := [][]byte{prefix, beginOuter, trailing}
		data := buildEMF(recs...)
		at := objTWireLayout(t, recs...)[1]
		if at.Type != EMR_COMMENT || at.Index != 3 {
			t.Fatalf("layout=%+v", at)
		}
		original := append([]byte(nil), data...)
		for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
			strictDev := &recDevice{}
			e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: policy})
			if err != nil || e == nil || strictDev.beginCalls != 0 {
				t.Fatalf("strict policy=%d Parse: e=%v err=%v dev=%+v", policy, e != nil, err, strictDev)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("strict policy=%d Parse diagnostics=%+v", policy, ds)
			}
			err = e.Play()
			pe := commentWireNotUnsupported(t, err)
			if !errors.Is(err, ErrInvalidEMF) || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != EMR_COMMENT || pe.Msg != commentWireUnclosedBegin {
				t.Fatalf("strict policy=%d Play err=%#v, want located %q", policy, err, commentWireUnclosedBegin)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("strict policy=%d Play diagnostics=%+v", policy, ds)
			}
			if e.commentGroupDepth != 0 || e.commentGroupFirst != (commentGroupMark{}) {
				t.Fatalf("strict policy=%d group state not reset: depth=%d first=%+v", policy, e.commentGroupDepth, e.commentGroupFirst)
			}
			// The unclosed group is detected only after the completed pass,
			// so the trailing record has already been applied.
			stateTestNeedSameDC(t, "strict finished pass before unclosed report", &e.dc, &expected.dc, false)
			if e.dc.bkMode != 2 {
				t.Fatalf("strict policy=%d trailing state missing: bkMode=%d", policy, e.dc.bkMode)
			}
			paletteEffectNoDrawCalls(t, strictDev, 1)
			if !bytes.Equal(data, original) {
				t.Fatal("Parse/Play modified caller-owned EMF bytes")
			}
		}
		for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
			dev := &recDevice{}
			e, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: policy})
			if err != nil || e == nil || dev.beginCalls != 0 {
				t.Fatalf("compat policy=%d Parse: e=%v err=%v dev=%+v", policy, e != nil, err, dev)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("compat policy=%d Parse diagnostics=%+v", policy, ds)
			}
			if err = e.Play(); err != nil {
				t.Fatalf("compat policy=%d Play: %v", policy, err)
			}
			commentWireExactDiag(t, e.Diagnostics(), at, EMR_COMMENT, commentWireUnclosedBegin)
			if e.commentGroupDepth != 0 || e.commentGroupFirst != (commentGroupMark{}) {
				t.Fatalf("compat policy=%d group state not reset: depth=%d first=%+v", policy, e.commentGroupDepth, e.commentGroupFirst)
			}
			stateTestNeedSameDC(t, "compat finished pass before unclosed report", &e.dc, &expected.dc, false)
			stateTestNoDraw(t, dev)
			if !bytes.Equal(data, original) {
				t.Fatal("Parse/Play modified caller-owned EMF bytes")
			}
		}
	})

	t.Run("nested-unclosed-reports-outermost", func(t *testing.T) {
		recs := [][]byte{prefix, beginOuter, beginInner, endRec, trailing}
		data := buildEMF(recs...)
		layout := objTWireLayout(t, recs...)
		outer, inner := layout[1], layout[2]
		if outer.Index != 3 || inner.Index != 4 {
			t.Fatalf("layout outer=%+v inner=%+v", outer, inner)
		}
		original := append([]byte(nil), data...)
		strictDev := &recDevice{}
		e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
		if err != nil || e == nil || strictDev.beginCalls != 0 {
			t.Fatalf("strict Parse: e=%v err=%v dev=%+v", e != nil, err, strictDev)
		}
		err = e.Play()
		pe := commentWireNotUnsupported(t, err)
		if !errors.Is(err, ErrInvalidEMF) || pe.Offset != outer.Offset || pe.RecordIndex != outer.Index || pe.RecordType != EMR_COMMENT || pe.Msg != commentWireUnclosedBegin {
			t.Fatalf("strict Play err=%#v, want outermost %+v", err, outer)
		}
		if len(e.Diagnostics()) != 0 {
			t.Fatalf("strict diagnostics=%+v", e.Diagnostics())
		}
		stateTestNeedSameDC(t, "nested strict", &e.dc, &expected.dc, false)
		paletteEffectNoDrawCalls(t, strictDev, 1)
		if !bytes.Equal(data, original) {
			t.Fatal("Parse/Play modified caller-owned EMF bytes")
		}

		dev := &recDevice{}
		ce, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedIgnored})
		if err != nil || ce == nil || dev.beginCalls != 0 {
			t.Fatalf("compat Parse: e=%v err=%v dev=%+v", ce != nil, err, dev)
		}
		if err = ce.Play(); err != nil {
			t.Fatalf("compat Play: %v", err)
		}
		ds := ce.Diagnostics()
		commentWireExactDiag(t, ds, outer, EMR_COMMENT, commentWireUnclosedBegin)
		if ds[0].Offset == inner.Offset || ds[0].RecordIndex == inner.Index {
			t.Fatalf("diagnostic points at inner group: %+v", ds[0])
		}
		if ce.commentGroupDepth != 0 || ce.commentGroupFirst != (commentGroupMark{}) {
			t.Fatalf("compat group state not reset: depth=%d first=%+v", ce.commentGroupDepth, ce.commentGroupFirst)
		}
		stateTestNeedSameDC(t, "nested compat", &ce.dc, &expected.dc, false)
		stateTestNoDraw(t, dev)
		if !bytes.Equal(data, original) {
			t.Fatal("Parse/Play modified caller-owned EMF bytes")
		}
	})

	t.Run("nested-balanced", func(t *testing.T) {
		recs := [][]byte{prefix, beginOuter, beginInner, endRec, endRec, trailing}
		data := buildEMF(recs...)
		original := append([]byte(nil), data...)
		for _, strict := range []bool{true, false} {
			for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
				dev := &recDevice{}
				e, err := ParseWithOptions(data, dev, ParseOptions{Strict: strict, UnsupportedPolicy: policy})
				if err != nil || e == nil || dev.beginCalls != 0 {
					t.Fatalf("strict=%v policy=%d Parse: e=%v err=%v dev=%+v", strict, policy, e != nil, err, dev)
				}
				if ds := e.Diagnostics(); len(ds) != 0 {
					t.Fatalf("strict=%v policy=%d Parse diagnostics=%+v", strict, policy, ds)
				}
				if err = e.Play(); err != nil {
					t.Fatalf("strict=%v policy=%d Play: %v", strict, policy, err)
				}
				if ds := e.Diagnostics(); len(ds) != 0 {
					t.Fatalf("strict=%v policy=%d Play diagnostics=%+v", strict, policy, ds)
				}
				// A balanced close clears depth; the outermost begin mark is
				// only scratch state and stays until the next Play resets it.
				if e.commentGroupDepth != 0 {
					t.Fatalf("strict=%v policy=%d group depth=%d, want 0", strict, policy, e.commentGroupDepth)
				}
				stateTestNeedSameDC(t, "balanced groups", &e.dc, &expected.dc, false)
				stateTestNoDraw(t, dev)
				if !bytes.Equal(data, original) {
					t.Fatal("Parse/Play modified caller-owned EMF bytes")
				}
			}
		}
		// A second strict pass rebuilds identical state without diagnostics.
		dev := &recDevice{}
		e, err := ParseWithOptions(data, dev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
		if err != nil || e == nil {
			t.Fatalf("replay Parse: e=%v err=%v", e != nil, err)
		}
		for play := 1; play <= 2; play++ {
			if err = e.Play(); err != nil {
				t.Fatalf("replay %d Play: %v", play, err)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("replay %d diagnostics=%+v", play, ds)
			}
			stateTestNeedSameDC(t, fmt.Sprintf("balanced replay %d", play), &e.dc, &expected.dc, false)
			paletteEffectNoDrawCalls(t, dev, play)
		}
	})

	t.Run("compat-replay-and-strict-switch", func(t *testing.T) {
		recs := [][]byte{prefix, beginOuter, beginInner, endRec, trailing}
		data := buildEMF(recs...)
		layout := objTWireLayout(t, recs...)
		outer, inner := layout[1], layout[2]
		original := append([]byte(nil), data...)

		dev := &recDevice{}
		e, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedIgnored})
		if err != nil || e == nil || dev.beginCalls != 0 {
			t.Fatalf("compat Parse: e=%v err=%v dev=%+v", e != nil, err, dev)
		}
		if err = e.Play(); err != nil {
			t.Fatalf("first compat Play: %v", err)
		}
		first := e.Diagnostics()
		commentWireExactDiag(t, first, outer, EMR_COMMENT, commentWireUnclosedBegin)
		stateTestNeedSameDC(t, "first compat play", &e.dc, &expected.dc, false)
		paletteEffectNoDrawCalls(t, dev, 1)

		if err = e.Play(); err != nil {
			t.Fatalf("second compat Play: %v", err)
		}
		twice := e.Diagnostics()
		if len(twice) != 2 || !reflect.DeepEqual(twice[:1], first) {
			t.Fatalf("second compat play diagnostics=%+v, want prior %+v plus one fresh report", twice, first)
		}
		commentWireExactDiag(t, twice[1:], outer, EMR_COMMENT, commentWireUnclosedBegin)
		if twice[1].Offset == inner.Offset || twice[1].RecordIndex == inner.Index {
			t.Fatalf("replayed diagnostic points at inner group: %+v", twice[1])
		}
		stateTestNeedSameDC(t, "second compat play", &e.dc, &expected.dc, false)
		paletteEffectNoDrawCalls(t, dev, 2)
		if !bytes.Equal(data, original) {
			t.Fatal("repeated compatibility Play modified caller-owned EMF bytes")
		}

		// A fresh strict parse fails consistently on every Play and resets
		// the group markers after each failure.
		strictDev := &recDevice{}
		se, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
		if err != nil || se == nil || strictDev.beginCalls != 0 {
			t.Fatalf("strict Parse: e=%v err=%v dev=%+v", se != nil, err, strictDev)
		}
		for play := 1; play <= 2; play++ {
			err = se.Play()
			pe := commentWireNotUnsupported(t, err)
			if !errors.Is(err, ErrInvalidEMF) || pe.Offset != outer.Offset || pe.RecordIndex != outer.Index || pe.RecordType != EMR_COMMENT || pe.Msg != commentWireUnclosedBegin {
				t.Fatalf("strict play %d err=%#v, want outermost %+v", play, err, outer)
			}
			if ds := se.Diagnostics(); len(ds) != 0 {
				t.Fatalf("strict play %d diagnostics=%+v", play, ds)
			}
			if se.commentGroupDepth != 0 || se.commentGroupFirst != (commentGroupMark{}) {
				t.Fatalf("strict play %d group state not reset: depth=%d first=%+v", play, se.commentGroupDepth, se.commentGroupFirst)
			}
			stateTestNeedSameDC(t, fmt.Sprintf("strict play %d", play), &se.dc, &expected.dc, false)
			paletteEffectNoDrawCalls(t, strictDev, play)
		}

		// Switching the same parsed EMF to compatibility reports the
		// outermost group once without retaining the earlier strict error.
		se.opts.Strict = false
		if err = se.Play(); err != nil {
			t.Fatalf("strict-then-compat Play: %v", err)
		}
		commentWireExactDiag(t, se.Diagnostics(), outer, EMR_COMMENT, commentWireUnclosedBegin)
		if se.commentGroupDepth != 0 || se.commentGroupFirst != (commentGroupMark{}) {
			t.Fatalf("strict-then-compat group state not reset: depth=%d first=%+v", se.commentGroupDepth, se.commentGroupFirst)
		}
		stateTestNeedSameDC(t, "strict then compat", &se.dc, &expected.dc, false)
		paletteEffectNoDrawCalls(t, strictDev, 3)
		if !bytes.Equal(data, original) {
			t.Fatal("Parse/Play modified caller-owned EMF bytes")
		}
	})
}

// TestCommentWireMalformed distinguishes raw scanner rejection, the
// structural minimum enforced before the handler in strict mode, and
// handler-level malformed comment fields. Strict parsing rejects every case
// with a positioned ParseError regardless of UnsupportedPolicy, and Validate,
// Records and Iterate share that verdict. Compatibility playback reports one
// localized diagnostic for handler-level problems and continues, which is
// diagnose-and-skip, not acceptance.
func TestCommentWireMalformed(t *testing.T) {
	prefix := rawRec(EMR_SETBKMODE, bU32(1))
	trailing := rawRec(EMR_SETBKMODE, bU32(2))
	prefixOracle := paletteEffectExpected(t, prefix)
	expected := paletteEffectExpected(t, prefix, trailing)
	if prefixOracle.dc.bkMode != 1 || expected.dc.bkMode != 2 {
		t.Fatalf("oracles bkMode=%d/%d, want 1/2", prefixOracle.dc.bkMode, expected.dc.bkMode)
	}

	t.Run("raw-scanner-rejects-frame", func(t *testing.T) {
		cases := []struct {
			name   string
			bad    []byte
			limits Limits
			kind   error
			msg    string
		}{
			{"size-below-eight", bCat(bU32(EMR_COMMENT), bU32(4)), Limits{}, ErrInvalidEMF, "record size smaller than 8"},
			{"size-not-aligned", bCat(bU32(EMR_COMMENT), bU32(13), make([]byte, 9)), Limits{}, ErrInvalidEMF, "record size not 4-byte aligned"},
			{"declared-exceeds-max-record-bytes", bCat(bU32(EMR_COMMENT), bU32(4096)), Limits{MaxRecordBytes: 1024}, ErrResourceLimit, "record exceeds MaxRecordBytes"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				data := buildEMF(prefix, tc.bad, trailing)
				original := append([]byte(nil), data...)
				// The raw scanner rejects before incrementing its record index,
				// so the failure carries the count of accepted records.
				at := RecordInfo{Index: 2, Offset: 88 + int64(len(prefix)), Type: EMR_COMMENT}
				for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
					strictDev := &recDevice{}
					e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: policy, Limits: tc.limits})
					if e != nil || err == nil {
						t.Fatalf("strict policy=%d Parse: e=%v err=%v, want rejection", policy, e != nil, err)
					}
					pe := commentWireNotUnsupported(t, err)
					if !errors.Is(err, tc.kind) || pe.Kind != tc.kind || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != EMR_COMMENT || pe.Msg != tc.msg {
						t.Fatalf("strict policy=%d err=%#v, want %v %q at %+v", policy, err, tc.kind, tc.msg, at)
					}
					if strictDev.beginCalls != 0 {
						t.Fatalf("strict policy=%d Parse invoked device: %+v", policy, strictDev)
					}
					if !bytes.Equal(data, original) {
						t.Fatal("strict Parse modified caller-owned EMF bytes")
					}
				}
				// Compatibility scanning stops raw iteration without calling the
				// handler or emitting diagnostics. Only the prefix was applied.
				compatDev := &recDevice{}
				ce, err := ParseWithOptions(data, compatDev, ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedFail, Limits: tc.limits})
				if err != nil || ce == nil || compatDev.beginCalls != 0 {
					t.Fatalf("compat Parse: e=%v err=%v dev=%+v", ce != nil, err, compatDev)
				}
				if err = ce.Play(); err != nil {
					t.Fatalf("compat Play stops raw scanning without calling the handler: %v", err)
				}
				if ds := ce.Diagnostics(); len(ds) != 0 {
					t.Fatalf("compat raw-stop diagnostics=%+v", ds)
				}
				stateTestNeedSameDC(t, "compat raw stop keeps prefix", &ce.dc, &prefixOracle.dc, false)
				if ce.dc.bkMode != 1 || len(ce.dc.objects) != 0 || len(ce.dc.stack) != 0 || ce.dc.palette != nil {
					t.Fatalf("compat advanced past a raw-rejected frame: %#v", ce.dc)
				}
				stateTestNoDraw(t, compatDev)
				if !bytes.Equal(data, original) {
					t.Fatal("compat Parse/Play modified caller-owned EMF bytes")
				}
			})
		}
	})

	t.Run("below-structural-minimum", func(t *testing.T) {
		bad := paletteEffectExact(EMR_COMMENT, 8, nil)
		recs := [][]byte{prefix, bad, trailing}
		data := buildEMF(recs...)
		at := objTWireLayout(t, recs...)[1]
		if at.Type != EMR_COMMENT || at.Index != 3 || at.Offset != 88+int64(len(prefix)) || at.Size != 8 {
			t.Fatalf("layout=%+v", at)
		}
		original := append([]byte(nil), data...)
		for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
			strictDev := &recDevice{}
			e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: policy})
			if e != nil || err == nil {
				t.Fatalf("strict policy=%d Parse: e=%v err=%v, want rejection", policy, e != nil, err)
			}
			pe := commentWireNotUnsupported(t, err)
			if !errors.Is(err, ErrInvalidEMF) || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != EMR_COMMENT || pe.Msg != "record smaller than minimum size" {
				t.Fatalf("strict policy=%d err=%#v, want minimum-size rejection at %+v", policy, err, at)
			}
			if strictDev.beginCalls != 0 {
				t.Fatalf("strict policy=%d Parse invoked device: %+v", policy, strictDev)
			}
			if !bytes.Equal(data, original) {
				t.Fatal("strict Parse modified caller-owned EMF bytes")
			}
		}
		for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
			dev := &recDevice{}
			e, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: policy})
			if err != nil || e == nil || dev.beginCalls != 0 {
				t.Fatalf("compat policy=%d Parse: e=%v err=%v dev=%+v", policy, e != nil, err, dev)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("compat policy=%d Parse diagnostics=%+v", policy, ds)
			}
			if err = e.Play(); err != nil {
				t.Fatalf("compat policy=%d Play: %v", policy, err)
			}
			commentWireExactDiag(t, e.Diagnostics(), at, EMR_COMMENT, "EMR_COMMENT record truncated")
			stateTestNeedSameDC(t, "compat diagnosed short frame and continued", &e.dc, &expected.dc, false)
			if e.dc.bkMode != 2 {
				t.Fatalf("compat policy=%d did not continue to trailing record: bkMode=%d", policy, e.dc.bkMode)
			}
			stateTestNoDraw(t, dev)
			if !bytes.Equal(data, original) {
				t.Fatal("compat Parse/Play modified caller-owned EMF bytes")
			}
		}
	})

	handler := []struct {
		name string
		rec  []byte
		kind error
		msg  string
	}{
		{"datasize-exceeds-size", rawRec(EMR_COMMENT, bCat(bU32(9999), bU32(1))), ErrTruncated, "EMR_COMMENT DataSize exceeds record Size"},
		{"spool-truncated-before-identifier", commentRec(bU32(0)), ErrTruncated, "EMR_COMMENT_EMFSPOOL record truncated"},
		{"spool-wrong-identifier", commentRec(commentTestSpool(0x12345678, []byte{1})), ErrInvalidEMF, "EMR_COMMENT_EMFSPOOL EMFSpoolRecordIdentifier must be 0x544F4E46"},
		{"spool-no-records", commentRec(commentTestSpool(emrSpoolRecordIdentifier, nil)), ErrInvalidEMF, "EMR_COMMENT_EMFSPOOL contains no EMFSPOOL records"},
		{"public-missing-identifier", commentRec(bU32(emrCommentPublicID)), ErrTruncated, "EMR_COMMENT_PUBLIC record truncated: missing PublicCommentIdentifier"},
		{"public-reserved-unicode-string", commentRec(commentTestPublic(emrPublicUnicodeStringID, nil)), ErrInvalidEMF, "EMR_COMMENT_UNICODE_STRING is reserved and must not be used"},
		{"public-reserved-unicode-end", commentRec(commentTestPublic(emrPublicUnicodeEndID, nil)), ErrInvalidEMF, "EMR_COMMENT_UNICODE_END is reserved and must not be used"},
		{"begingroup-truncated", commentRec(commentTestPublic(emrPublicBeginGroupID, commentTestRect())), ErrTruncated, "EMR_COMMENT_BEGINGROUP record truncated"},
		{"begingroup-description-exceeds", commentRec(commentTestBegin(2, []byte{'A', 0})), ErrTruncated, "EMR_COMMENT_BEGINGROUP Description exceeds record Size"},
		{"multiformats-truncated", commentRec(commentTestPublic(emrPublicMultiFormatsID, commentTestRect())), ErrTruncated, "EMR_COMMENT_MULTIFORMATS record truncated"},
		{"multiformats-count-overflow", commentRec(bCat(commentTestPublic(emrPublicMultiFormatsID, commentTestRect()), bU32(0xFFFFFFFF))), ErrTruncated, "EMR_COMMENT_MULTIFORMATS aFormats exceed record Size"},
		{"multiformats-eps-version-before-size", commentRec(commentTestMultiPayload([][]byte{commentTestFormat(emrFormatSignatureEPS, 0, 0, 0)}, nil)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EPS format Version must be 0x00000001"},
		{"multiformats-overlaps-headers", commentRec(commentTestMultiPayload([][]byte{commentTestFormat(commentWireENHMETASig, 0, 4, 40)}, make([]byte, 4))), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data overlaps the format headers"},
		{"multiformats-exceeds-size", commentRec(commentTestMultiPayload([][]byte{commentTestFormat(commentWireENHMETASig, 0, 8, 48)}, nil)), ErrTruncated, "EMR_COMMENT_MULTIFORMATS format data exceeds record Size"},
		{"multiformats-ranges-overlap", commentRec(commentTestMultiPayload([][]byte{
			commentTestFormat(commentWireENHMETASig, 0, 8, commentTestFormatsEnd(2)),
			commentTestFormat(commentWireENHMETASig, 0, 8, commentTestFormatsEnd(2)+4),
		}, make([]byte, 12))), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data ranges overlap"},
		{"epsdata-inner-size-too-small", commentRec(commentTestMultiPayload([][]byte{commentTestFormat(emrFormatSignatureEPS, 1, 32, commentTestFormatsEnd(1))}, commentTestEps(16, 1, 0))), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EpsData SizeData exceeds format data"},
		{"winmetafile-truncated", commentRec(commentTestPublic(emrPublicWinMetafileID, make([]byte, 15))), ErrTruncated, "EMR_COMMENT_WINDOWS_METAFILE record truncated"},
		{"winmetafile-reserved", commentRec(commentTestWinMeta(0x0300, 1, 0, 0, 0, nil)), ErrInvalidEMF, "EMR_COMMENT_WINDOWS_METAFILE Reserved must be 0x0000"},
		{"winmetafile-flags", commentRec(commentTestWinMeta(0x0300, 0, 0, 1, 0, nil)), ErrInvalidEMF, "EMR_COMMENT_WINDOWS_METAFILE Flags must be 0x00000000"},
		{"winmetafile-exceeds-size", commentRec(commentTestWinMeta(0x0300, 0, 0, 0, 4, nil)), ErrTruncated, "EMR_COMMENT_WINDOWS_METAFILE WinMetafile exceeds record Size"},
	}
	for _, tc := range handler {
		rec := tc.rec
		t.Run("handler/"+tc.name, func(t *testing.T) {
			recs := [][]byte{prefix, rec, trailing}
			data := buildEMF(recs...)
			at := objTWireLayout(t, recs...)[1]
			if at.Type != EMR_COMMENT || at.Index != 3 || at.Offset != 88+int64(len(prefix)) || at.Size != len(rec) {
				t.Fatalf("layout=%+v", at)
			}
			original := append([]byte(nil), data...)

			// Strict parsing rejects the handler-level problem before any
			// device callback, independent of UnsupportedPolicy.
			for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
				strictDev := &recDevice{}
				e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: policy})
				if e != nil || err == nil {
					t.Fatalf("strict policy=%d Parse: e=%v err=%v, want rejection", policy, e != nil, err)
				}
				pe := commentWireNotUnsupported(t, err)
				if !errors.Is(err, tc.kind) || pe.Kind != tc.kind || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != EMR_COMMENT || pe.Msg != tc.msg {
					t.Fatalf("strict policy=%d err=%#v, want %v %q at %+v", policy, err, tc.kind, tc.msg, at)
				}
				if strictDev.beginCalls != 0 {
					t.Fatalf("strict policy=%d Parse invoked device: %+v", policy, strictDev)
				}
				if !bytes.Equal(data, original) {
					t.Fatal("strict Parse modified caller-owned EMF bytes")
				}
			}

			// Validate, Records and Iterate share the same stateless verdict.
			var vpe *ParseError
			if err := Validate(data, ParseOptions{Strict: true}); !errors.As(err, &vpe) || !errors.Is(err, tc.kind) || vpe.Offset != at.Offset || vpe.RecordIndex != at.Index || vpe.RecordType != EMR_COMMENT || vpe.Msg != tc.msg {
				t.Fatalf("Validate err=%#v, want %v %q at %+v", err, tc.kind, tc.msg, at)
			}
			if infos, err := Records(data); err == nil || infos != nil || !errors.Is(err, tc.kind) {
				t.Fatalf("Records infos=%d err=%v, want %v", len(infos), err, tc.kind)
			}
			var ipe *ParseError
			if err := Iterate(data, func(RecordInfo, []byte) error { return nil }); !errors.As(err, &ipe) || !errors.Is(err, tc.kind) || ipe.Offset != at.Offset || ipe.RecordIndex != at.Index || ipe.RecordType != EMR_COMMENT || ipe.Msg != tc.msg {
				t.Fatalf("Iterate err=%#v, want %v %q at %+v", err, tc.kind, tc.msg, at)
			}

			// Compatibility playback reports one localized diagnostic for this
			// record and resumes with the trailing record.
			for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
				dev := &recDevice{}
				e, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: policy})
				if err != nil || e == nil || dev.beginCalls != 0 {
					t.Fatalf("compat policy=%d Parse: e=%v err=%v dev=%+v", policy, e != nil, err, dev)
				}
				if ds := e.Diagnostics(); len(ds) != 0 {
					t.Fatalf("compat policy=%d Parse diagnostics=%+v", policy, ds)
				}
				if err = e.Play(); err != nil {
					t.Fatalf("compat policy=%d Play: %v", policy, err)
				}
				commentWireExactDiag(t, e.Diagnostics(), at, EMR_COMMENT, tc.msg)
				if e.commentGroupDepth != 0 || e.commentGroupFirst != (commentGroupMark{}) {
					t.Fatalf("compat policy=%d group state=%d/%+v", policy, e.commentGroupDepth, e.commentGroupFirst)
				}
				stateTestNeedSameDC(t, "compat diagnosed and skipped to trailing", &e.dc, &expected.dc, false)
				if e.dc.bkMode != 2 {
					t.Fatalf("compat policy=%d did not continue to trailing record: bkMode=%d", policy, e.dc.bkMode)
				}
				stateTestNoDraw(t, dev)
				if !bytes.Equal(data, original) {
					t.Fatal("compat Parse/Play modified caller-owned EMF bytes")
				}
			}
		})
	}
}

// TestCommentWireEMFPlusRegression keeps the embedded EMF+ path intact
// through EMR_COMMENT: the stateless comment scanner does not parse EMF+
// payloads, so malformed EMF+ records and EMF+ resource limits surface during
// Play with the outer comment position and the EMF+ record type. Valid EMF+
// streams still control GDI suspension, while EMR_COMMENT records continue to
// be handled.
func TestCommentWireEMFPlusRegression(t *testing.T) {
	prefix := rawRec(EMR_SETBKMODE, bU32(1))
	trailing := rawRec(EMR_SETBKMODE, bU32(2))
	prefixOracle := paletteEffectExpected(t, prefix)
	expected := paletteEffectExpected(t, prefix, trailing)
	clear := plusRec(EmfPlusRecordTypeClear, 0, bU32(0x80112233))
	wantClear := color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0x80}
	plusType := uint32(EmfPlusRecordTypeComment)

	t.Run("valid-header-and-clear-suspends-gdi", func(t *testing.T) {
		recs := [][]byte{prefix, commentRec(plusStream(plusHeaderRec(), clear)), trailing}
		data := buildEMF(recs...)
		original := append([]byte(nil), data...)
		dev := &recDevice{}
		e, err := ParseWithOptions(data, dev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
		if err != nil || e == nil || dev.beginCalls != 0 {
			t.Fatalf("Parse: e=%v err=%v dev=%+v", e != nil, err, dev)
		}
		if ds := e.Diagnostics(); len(ds) != 0 {
			t.Fatalf("Parse diagnostics=%+v", ds)
		}
		if err = e.Play(); err != nil {
			t.Fatalf("Play: %v", err)
		}
		if ds := e.Diagnostics(); len(ds) != 0 {
			t.Fatalf("Play diagnostics=%+v", ds)
		}
		wantDev := &recDevice{beginCalls: 1, endCalls: 1, plusClears: []color.RGBA{wantClear}}
		if !reflect.DeepEqual(dev, wantDev) {
			t.Fatalf("device=%#v, want one EMF+ clear and no GDI callbacks", dev)
		}
		if !e.plus.headerSeen || e.plus.emfRecordsEnabled {
			t.Fatalf("EMF+ header state: seen=%v gdiEnabled=%v", e.plus.headerSeen, e.plus.emfRecordsEnabled)
		}
		if e.dc.bkMode != 1 {
			t.Fatalf("trailing GDI record applied while EMF+ active: bkMode=%d", e.dc.bkMode)
		}
		stateTestNeedSameDC(t, "EMF+ header suspends trailing GDI", &e.dc, &prefixOracle.dc, false)
		if !bytes.Equal(data, original) {
			t.Fatal("Parse/Play modified caller-owned EMF bytes")
		}
	})

	t.Run("valid-getdc-resumes-gdi", func(t *testing.T) {
		getDC := plusRec(EmfPlusRecordTypeGetDC, 0, nil)
		recs := [][]byte{prefix, commentRec(plusStream(plusHeaderRec(), clear, getDC)), trailing}
		data := buildEMF(recs...)
		original := append([]byte(nil), data...)
		for _, strict := range []bool{true, false} {
			dev := &recDevice{}
			e, err := ParseWithOptions(data, dev, ParseOptions{Strict: strict, UnsupportedPolicy: UnsupportedFail})
			if err != nil || e == nil || dev.beginCalls != 0 {
				t.Fatalf("strict=%v Parse: e=%v err=%v dev=%+v", strict, e != nil, err, dev)
			}
			if err = e.Play(); err != nil {
				t.Fatalf("strict=%v Play: %v", strict, err)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("strict=%v diagnostics=%+v", strict, ds)
			}
			wantDev := &recDevice{beginCalls: 1, endCalls: 1, plusClears: []color.RGBA{wantClear}}
			if !reflect.DeepEqual(dev, wantDev) {
				t.Fatalf("strict=%v device=%#v, want one EMF+ clear and no GDI callbacks", strict, dev)
			}
			if !e.plus.headerSeen || !e.plus.emfRecordsEnabled {
				t.Fatalf("strict=%v GetDC state: seen=%v gdiEnabled=%v", strict, e.plus.headerSeen, e.plus.emfRecordsEnabled)
			}
			stateTestNeedSameDC(t, "GetDC resumes trailing GDI", &e.dc, &expected.dc, false)
			if e.dc.bkMode != 2 {
				t.Fatalf("strict=%v trailing GDI record not applied after GetDC: bkMode=%d", strict, e.dc.bkMode)
			}
			if !bytes.Equal(data, original) {
				t.Fatal("Parse/Play modified caller-owned EMF bytes")
			}
		}
	})

	t.Run("comments-still-processed-while-gdi-suspended", func(t *testing.T) {
		recs := [][]byte{prefix, commentRec(plusStream(plusHeaderRec())), commentRec(commentTestEnd(nil)), trailing}
		data := buildEMF(recs...)
		at := objTWireLayout(t, recs...)[2]
		if at.Type != EMR_COMMENT || at.Index != 4 {
			t.Fatalf("layout=%+v", at)
		}
		original := append([]byte(nil), data...)

		strictDev := &recDevice{}
		e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
		if err != nil || e == nil || strictDev.beginCalls != 0 {
			t.Fatalf("strict Parse: e=%v err=%v dev=%+v", e != nil, err, strictDev)
		}
		err = e.Play()
		pe := commentWireNotUnsupported(t, err)
		if !errors.Is(err, ErrInvalidEMF) || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != EMR_COMMENT || pe.Msg != commentWireUnmatchedEnd {
			t.Fatalf("strict Play err=%#v, want unmatched ENDGROUP at %+v", err, at)
		}
		if len(e.Diagnostics()) != 0 {
			t.Fatalf("strict diagnostics=%+v", e.Diagnostics())
		}
		if !e.plus.headerSeen || e.plus.emfRecordsEnabled {
			t.Fatalf("EMF+ header state: seen=%v gdiEnabled=%v", e.plus.headerSeen, e.plus.emfRecordsEnabled)
		}
		stateTestNeedSameDC(t, "strict stopped after suspended GDI prefix", &e.dc, &prefixOracle.dc, false)
		paletteEffectNoDrawCalls(t, strictDev, 1)
		if !bytes.Equal(data, original) {
			t.Fatal("Parse/Play modified caller-owned EMF bytes")
		}

		dev := &recDevice{}
		ce, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedIgnored})
		if err != nil || ce == nil || dev.beginCalls != 0 {
			t.Fatalf("compat Parse: e=%v err=%v dev=%+v", ce != nil, err, dev)
		}
		if err = ce.Play(); err != nil {
			t.Fatalf("compat Play: %v", err)
		}
		commentWireExactDiag(t, ce.Diagnostics(), at, EMR_COMMENT, commentWireUnmatchedEnd)
		if !ce.plus.headerSeen || ce.plus.emfRecordsEnabled {
			t.Fatalf("compat EMF+ header state: seen=%v gdiEnabled=%v", ce.plus.headerSeen, ce.plus.emfRecordsEnabled)
		}
		// The trailing GDI record is still suspended, so only the prefix shows.
		stateTestNeedSameDC(t, "compat comments handled while GDI suspended", &ce.dc, &prefixOracle.dc, false)
		stateTestNoDraw(t, dev)
		if !bytes.Equal(data, original) {
			t.Fatal("Parse/Play modified caller-owned EMF bytes")
		}
	})

	bads := []struct {
		name string
		rec  []byte
		msg  string
	}{
		{"size-below-twelve", plusRecRaw(EmfPlusRecordTypeComment, 0, 8, 0, nil), "EMF+ record size smaller than 12"},
		{"size-not-aligned", plusRecRaw(EmfPlusRecordTypeComment, 0, 14, 2, []byte{0, 0}), "EMF+ record size not 4-byte aligned"},
		{"datasize-mismatch", plusRecRaw(EmfPlusRecordTypeComment, 0, 16, 0, make([]byte, 4)), "EMF+ record DataSize does not match Size"},
	}
	for _, tc := range bads {
		bad := tc.rec
		t.Run("after-header/"+tc.name, func(t *testing.T) {
			recs := [][]byte{prefix, commentRec(plusStream(plusHeaderRec(), bad)), trailing}
			data := buildEMF(recs...)
			at := objTWireLayout(t, recs...)[1]
			if at.Type != EMR_COMMENT || at.Index != 3 {
				t.Fatalf("layout=%+v", at)
			}
			original := append([]byte(nil), data...)
			retained := len(plusHeaderRec()) + len(bad)

			strictDev := &recDevice{}
			e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
			if err != nil || e == nil || strictDev.beginCalls != 0 {
				t.Fatalf("strict Parse must accept stateless EMF+ comment: e=%v err=%v dev=%+v", e != nil, err, strictDev)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("strict Parse diagnostics=%+v", ds)
			}
			err = e.Play()
			pe := commentWireNotUnsupported(t, err)
			if !errors.Is(err, ErrInvalidEMF) || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != plusType || pe.Msg != tc.msg {
				t.Fatalf("strict Play err=%#v, want located EMF+ %q at %+v", err, tc.msg, at)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("strict Play diagnostics=%+v", ds)
			}
			if !e.plus.headerSeen || len(e.plus.streamBuf) != retained {
				t.Fatalf("strict EMF+ state: headerSeen=%v buffered=%d want %d", e.plus.headerSeen, len(e.plus.streamBuf), retained)
			}
			stateTestNeedSameDC(t, "strict EMF+ failure keeps prefix", &e.dc, &prefixOracle.dc, false)
			paletteEffectNoDrawCalls(t, strictDev, 1)
			if !bytes.Equal(data, original) {
				t.Fatal("Parse/Play modified caller-owned EMF bytes")
			}

			for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
				dev := &recDevice{}
				ce, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: policy})
				if err != nil || ce == nil || dev.beginCalls != 0 {
					t.Fatalf("compat policy=%d Parse: e=%v err=%v dev=%+v", policy, ce != nil, err, dev)
				}
				if ds := ce.Diagnostics(); len(ds) != 0 {
					t.Fatalf("compat policy=%d Parse diagnostics=%+v", policy, ds)
				}
				if err = ce.Play(); err != nil {
					t.Fatalf("compat policy=%d Play must diagnose EMF+ and continue: %v", policy, err)
				}
				commentWireExactDiag(t, ce.Diagnostics(), at, plusType, tc.msg)
				if !ce.plus.headerSeen || ce.plus.emfRecordsEnabled || len(ce.plus.streamBuf) != retained {
					t.Fatalf("compat policy=%d EMF+ state: headerSeen=%v gdiEnabled=%v buffered=%d want %d", policy, ce.plus.headerSeen, ce.plus.emfRecordsEnabled, len(ce.plus.streamBuf), retained)
				}
				// The valid header already suspended GDI, so the trailing
				// record is ignored even though playback continued to EOF.
				stateTestNeedSameDC(t, "compat EMF+ diagnosed, header suspended trailing GDI", &ce.dc, &prefixOracle.dc, false)
				if ce.dc.bkMode != 1 {
					t.Fatalf("compat policy=%d trailing GDI applied while EMF+ active: bkMode=%d", policy, ce.dc.bkMode)
				}
				stateTestNoDraw(t, dev)
				if !bytes.Equal(data, original) {
					t.Fatal("Parse/Play modified caller-owned EMF bytes")
				}
			}
		})

		t.Run("without-header/"+tc.name, func(t *testing.T) {
			recs := [][]byte{prefix, commentRec(plusStream(bad)), trailing}
			data := buildEMF(recs...)
			at := objTWireLayout(t, recs...)[1]
			if at.Type != EMR_COMMENT || at.Index != 3 {
				t.Fatalf("layout=%+v", at)
			}
			original := append([]byte(nil), data...)
			for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
				strictDev := &recDevice{}
				e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, UnsupportedPolicy: policy})
				if err != nil || e == nil || strictDev.beginCalls != 0 {
					t.Fatalf("strict policy=%d Parse must accept stateless EMF+ comment: e=%v err=%v dev=%+v", policy, e != nil, err, strictDev)
				}
				if ds := e.Diagnostics(); len(ds) != 0 {
					t.Fatalf("strict policy=%d Parse diagnostics=%+v", policy, ds)
				}
				err = e.Play()
				pe := commentWireNotUnsupported(t, err)
				if !errors.Is(err, ErrInvalidEMF) || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != plusType || pe.Msg != tc.msg {
					t.Fatalf("strict policy=%d Play err=%#v, want located EMF+ %q at %+v", policy, err, tc.msg, at)
				}
				if ds := e.Diagnostics(); len(ds) != 0 {
					t.Fatalf("strict policy=%d Play diagnostics=%+v", policy, ds)
				}
				if e.plus.headerSeen || len(e.plus.streamBuf) != len(bad) {
					t.Fatalf("strict policy=%d EMF+ state: headerSeen=%v buffered=%d want %d", policy, e.plus.headerSeen, len(e.plus.streamBuf), len(bad))
				}
				stateTestNeedSameDC(t, "strict EMF+ failure keeps prefix", &e.dc, &prefixOracle.dc, false)
				paletteEffectNoDrawCalls(t, strictDev, 1)
				if !bytes.Equal(data, original) {
					t.Fatal("Parse/Play modified caller-owned EMF bytes")
				}
			}
			for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
				dev := &recDevice{}
				ce, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, UnsupportedPolicy: policy})
				if err != nil || ce == nil || dev.beginCalls != 0 {
					t.Fatalf("compat policy=%d Parse: e=%v err=%v dev=%+v", policy, ce != nil, err, dev)
				}
				if ds := ce.Diagnostics(); len(ds) != 0 {
					t.Fatalf("compat policy=%d Parse diagnostics=%+v", policy, ds)
				}
				if err = ce.Play(); err != nil {
					t.Fatalf("compat policy=%d Play must diagnose EMF+ and continue: %v", policy, err)
				}
				commentWireExactDiag(t, ce.Diagnostics(), at, plusType, tc.msg)
				if ce.plus.headerSeen || !ce.plus.emfRecordsEnabled || len(ce.plus.streamBuf) != len(bad) {
					t.Fatalf("compat policy=%d EMF+ state: headerSeen=%v gdiEnabled=%v buffered=%d want %d", policy, ce.plus.headerSeen, ce.plus.emfRecordsEnabled, len(ce.plus.streamBuf), len(bad))
				}
				// No header was processed, so GDI stayed enabled and the
				// trailing record ran after the diagnostic.
				stateTestNeedSameDC(t, "compat EMF+ diagnosed then trailing GDI", &ce.dc, &expected.dc, false)
				if ce.dc.bkMode != 2 {
					t.Fatalf("compat policy=%d did not continue to trailing GDI: bkMode=%d", policy, ce.dc.bkMode)
				}
				stateTestNoDraw(t, dev)
				if !bytes.Equal(data, original) {
					t.Fatal("Parse/Play modified caller-owned EMF bytes")
				}
			}
		})
	}

	t.Run("max-emf-plus-records", func(t *testing.T) {
		recs := [][]byte{prefix, commentRec(plusStream(plusHeaderRec(), plusRec(EmfPlusRecordTypeComment, 0, nil))), trailing}
		data := buildEMF(recs...)
		at := objTWireLayout(t, recs...)[1]
		original := append([]byte(nil), data...)
		const msg = "EMF+ record count exceeds MaxEMFPlusRecords"
		limits := Limits{MaxEMFPlusRecords: 1}

		strictDev := &recDevice{}
		e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, Limits: limits, UnsupportedPolicy: UnsupportedIgnored})
		if err != nil || e == nil || strictDev.beginCalls != 0 {
			t.Fatalf("strict Parse: e=%v err=%v dev=%+v", e != nil, err, strictDev)
		}
		if ds := e.Diagnostics(); len(ds) != 0 {
			t.Fatalf("strict Parse diagnostics=%+v", ds)
		}
		err = e.Play()
		pe := commentWireNotUnsupported(t, err)
		if !errors.Is(err, ErrResourceLimit) || pe.Kind != ErrResourceLimit || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != plusType || pe.Msg != msg {
			t.Fatalf("strict Play err=%#v, want resource limit %q at %+v", err, msg, at)
		}
		if ds := e.Diagnostics(); len(ds) != 0 {
			t.Fatalf("strict Play diagnostics=%+v", ds)
		}
		stateTestNeedSameDC(t, "EMF+ record limit after header keeps prefix", &e.dc, &prefixOracle.dc, false)
		paletteEffectNoDrawCalls(t, strictDev, 1)
		if !bytes.Equal(data, original) {
			t.Fatal("Parse/Play modified caller-owned EMF bytes")
		}

		dev := &recDevice{}
		ce, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, Limits: limits, UnsupportedPolicy: UnsupportedFail})
		if err != nil || ce == nil || dev.beginCalls != 0 {
			t.Fatalf("compat Parse: e=%v err=%v dev=%+v", ce != nil, err, dev)
		}
		if ds := ce.Diagnostics(); len(ds) != 0 {
			t.Fatalf("compat Parse diagnostics=%+v", ds)
		}
		if err = ce.Play(); err != nil {
			t.Fatalf("compat Play must diagnose the limit and continue: %v", err)
		}
		commentWireExactDiag(t, ce.Diagnostics(), at, plusType, msg)
		stateTestNeedSameDC(t, "compat EMF+ record limit after header", &ce.dc, &prefixOracle.dc, false)
		stateTestNoDraw(t, dev)
		if !bytes.Equal(data, original) {
			t.Fatal("Parse/Play modified caller-owned EMF bytes")
		}
	})

	t.Run("max-record-bytes-stream-buffer", func(t *testing.T) {
		// R is a valid EMF+ Clear record of 140 bytes split across two
		// comments. Each EMR_COMMENT record is 80 bytes and passes the raw
		// scanner under a 104-byte MaxRecordBytes, but the accumulated EMF+
		// stream buffer would reach 128 bytes on the second comment.
		big := plusRec(EmfPlusRecordTypeClear, 0, make([]byte, 128))
		if len(big) != 140 {
			t.Fatalf("fixture record length=%d, want 140", len(big))
		}
		recs := [][]byte{prefix, commentRec(plusStream(big[:64])), commentRec(plusStream(big[64:128])), trailing}
		data := buildEMF(recs...)
		layout := objTWireLayout(t, recs...)
		at := layout[2]
		if len(recs[1]) != 80 || len(recs[2]) != 80 || at.Type != EMR_COMMENT || at.Index != 4 || at.Offset != 180 {
			t.Fatalf("layout=%+v sizes=%d/%d", at, len(recs[1]), len(recs[2]))
		}
		original := append([]byte(nil), data...)
		const msg = "EMF+ stream buffer exceeds MaxRecordBytes"
		objType := uint32(EmfPlusRecordTypeObject)
		limits := Limits{MaxRecordBytes: 104}

		strictDev := &recDevice{}
		e, err := ParseWithOptions(data, strictDev, ParseOptions{Strict: true, Limits: limits, UnsupportedPolicy: UnsupportedIgnored})
		if err != nil || e == nil || strictDev.beginCalls != 0 {
			t.Fatalf("strict Parse: e=%v err=%v dev=%+v", e != nil, err, strictDev)
		}
		if ds := e.Diagnostics(); len(ds) != 0 {
			t.Fatalf("strict Parse diagnostics=%+v", ds)
		}
		err = e.Play()
		pe := commentWireNotUnsupported(t, err)
		if !errors.Is(err, ErrResourceLimit) || pe.Kind != ErrResourceLimit || pe.Offset != at.Offset || pe.RecordIndex != at.Index || pe.RecordType != objType || pe.Msg != msg {
			t.Fatalf("strict Play err=%#v, want resource limit %q at %+v", err, msg, at)
		}
		if ds := e.Diagnostics(); len(ds) != 0 {
			t.Fatalf("strict Play diagnostics=%+v", ds)
		}
		if len(e.plus.streamBuf) != 64 {
			t.Fatalf("strict streamBuf=%d, want the first 64 buffered bytes retained", len(e.plus.streamBuf))
		}
		stateTestNeedSameDC(t, "buffer limit keeps prefix", &e.dc, &prefixOracle.dc, false)
		paletteEffectNoDrawCalls(t, strictDev, 1)
		if !bytes.Equal(data, original) {
			t.Fatal("Parse/Play modified caller-owned EMF bytes")
		}

		dev := &recDevice{}
		ce, err := ParseWithOptions(data, dev, ParseOptions{Strict: false, Limits: limits, UnsupportedPolicy: UnsupportedFail})
		if err != nil || ce == nil || dev.beginCalls != 0 {
			t.Fatalf("compat Parse: e=%v err=%v dev=%+v", ce != nil, err, dev)
		}
		if ds := ce.Diagnostics(); len(ds) != 0 {
			t.Fatalf("compat Parse diagnostics=%+v", ds)
		}
		if err = ce.Play(); err != nil {
			t.Fatalf("compat Play must diagnose the buffer limit and continue: %v", err)
		}
		commentWireExactDiag(t, ce.Diagnostics(), at, objType, msg)
		if len(ce.plus.streamBuf) != 64 {
			t.Fatalf("compat streamBuf=%d, want 64", len(ce.plus.streamBuf))
		}
		if ce.plus.headerSeen || !ce.plus.emfRecordsEnabled {
			t.Fatalf("compat EMF+ state: headerSeen=%v gdiEnabled=%v", ce.plus.headerSeen, ce.plus.emfRecordsEnabled)
		}
		stateTestNeedSameDC(t, "buffer limit diagnosed then trailing GDI", &ce.dc, &expected.dc, false)
		if ce.dc.bkMode != 2 {
			t.Fatalf("compat did not continue to trailing GDI: bkMode=%d", ce.dc.bkMode)
		}
		stateTestNoDraw(t, dev)
		if !bytes.Equal(data, original) {
			t.Fatal("Parse/Play modified caller-owned EMF bytes")
		}
	})
}
