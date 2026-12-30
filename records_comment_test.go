package emf

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
)

const (
	commentTestIdx = 17
	commentTestOff = int64(4096)
)

// commentTestHarness returns a direct-play harness with a recognizable
// location so every returned error or diagnostic can be checked for position.
func commentTestHarness(opts ParseOptions) *EMF {
	e := playHarness(opts)
	e.idx, e.off = commentTestIdx, commentTestOff
	return e
}

func commentTestStateUnchanged(t *testing.T, e *EMF, beforeDC deviceContext, beforePlus plusState) {
	t.Helper()
	if !regionDCEqual(e.dc, beforeDC) {
		t.Fatal("comment record mutated the device context")
	}
	if !reflect.DeepEqual(*e.plus, beforePlus) {
		t.Fatal("comment record mutated the EMF+ state")
	}
	if e.commentGroupDepth != 0 || e.commentGroupFirst != (commentGroupMark{}) {
		t.Fatalf("comment record changed group state: depth=%d first=%+v", e.commentGroupDepth, e.commentGroupFirst)
	}
	if !reflect.DeepEqual(e.dev, &recDevice{}) {
		t.Fatalf("comment record invoked device callbacks: %#v", e.dev)
	}
}

// commentTestExpectMalformed checks that strict direct playback returns a
// located ParseError with exactly wantMsg and no diagnostics, while
// compatibility playback under every UnsupportedPolicy reports one localized
// diagnostic for the same record and changes no state.
func commentTestExpectMalformed(t *testing.T, rec []byte, kind error, wantMsg string) {
	t.Helper()
	e := commentTestHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedIgnored})
	beforeDC := e.dc.clone()
	beforePlus := *e.plus
	err := e.playRecord(EMR_COMMENT, rec)
	var pe *ParseError
	if !errors.As(err, &pe) || !errors.Is(err, kind) || pe.Offset != commentTestOff || pe.RecordIndex != commentTestIdx ||
		pe.RecordType != EMR_COMMENT || pe.Msg != wantMsg {
		t.Fatalf("strict err=%#v, want %v %q at (%d,%d) EMR_COMMENT", err, kind, wantMsg, commentTestOff, commentTestIdx)
	}
	if len(e.Diagnostics()) != 0 {
		t.Fatalf("strict rejection emitted diagnostics: %+v", e.Diagnostics())
	}
	commentTestStateUnchanged(t, e, beforeDC, beforePlus)

	for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
		ce := commentTestHarness(ParseOptions{Strict: false, UnsupportedPolicy: policy})
		cbefore := ce.dc.clone()
		cplus := *ce.plus
		if err := ce.playRecord(EMR_COMMENT, rec); err != nil {
			t.Fatalf("compat policy=%d returned error for malformed record: %v", policy, err)
		}
		ds := ce.Diagnostics()
		if len(ds) != 1 || ds[0].Offset != commentTestOff || ds[0].RecordIndex != commentTestIdx ||
			ds[0].RecordType != EMR_COMMENT || ds[0].Message != wantMsg {
			t.Fatalf("compat policy=%d diagnostics=%+v, want one located %q", policy, ds, wantMsg)
		}
		commentTestStateUnchanged(t, ce, cbefore, cplus)
	}
}

// commentTestExpectUnsupported checks that a well-formed comment whose
// semantics are not implemented follows UnsupportedPolicy: Fail stops with a
// located UnsupportedError, Warn records one localized diagnostic and
// continues, Ignored is silent, and no policy touches graphics state.
func commentTestExpectUnsupported(t *testing.T, rec []byte, warnMsg string) {
	t.Helper()
	for _, strict := range []bool{true, false} {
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
			e := commentTestHarness(ParseOptions{Strict: strict, UnsupportedPolicy: tc.policy})
			beforeDC := e.dc.clone()
			beforePlus := *e.plus
			err := e.playRecord(EMR_COMMENT, rec)
			ds := e.Diagnostics()
			if tc.wantErr {
				var ue *UnsupportedError
				var pe *ParseError
				if !errors.As(err, &ue) || errors.As(err, &pe) || !errors.Is(err, ErrUnsupported) ||
					ue.Feature != RecordName(EMR_COMMENT) || ue.RecordType != EMR_COMMENT ||
					ue.Offset != commentTestOff || ue.RecordIndex != commentTestIdx {
					t.Fatalf("strict=%v %s err=%#v, want located UnsupportedError", strict, tc.name, err)
				}
				if len(ds) != 0 {
					t.Fatalf("strict=%v %s diagnostics=%+v", strict, tc.name, ds)
				}
			} else {
				if err != nil {
					t.Fatalf("strict=%v %s err=%v", strict, tc.name, err)
				}
				if tc.wantDiag {
					if len(ds) != 1 || ds[0].Offset != commentTestOff || ds[0].RecordIndex != commentTestIdx ||
						ds[0].RecordType != EMR_COMMENT || ds[0].Message != warnMsg {
						t.Fatalf("strict=%v %s diagnostics=%+v, want one located %q", strict, tc.name, ds, warnMsg)
					}
				} else if len(ds) != 0 {
					t.Fatalf("strict=%v %s diagnostics=%+v, want none", strict, tc.name, ds)
				}
			}
			commentTestStateUnchanged(t, e, beforeDC, beforePlus)
		}
	}
}

// commentTestExpectNoOp checks that a valid comment with no graphics effect is
// accepted under every mode and policy without diagnostics or state changes.
func commentTestExpectNoOp(t *testing.T, rec []byte) {
	t.Helper()
	for _, strict := range []bool{true, false} {
		for _, policy := range []UnsupportedPolicy{UnsupportedIgnored, UnsupportedWarn, UnsupportedFail} {
			e := commentTestHarness(ParseOptions{Strict: strict, UnsupportedPolicy: policy})
			beforeDC := e.dc.clone()
			beforePlus := *e.plus
			if err := e.playRecord(EMR_COMMENT, rec); err != nil {
				t.Fatalf("strict=%v policy=%d err=%v", strict, policy, err)
			}
			if ds := e.Diagnostics(); len(ds) != 0 {
				t.Fatalf("strict=%v policy=%d diagnostics=%+v", strict, policy, ds)
			}
			commentTestStateUnchanged(t, e, beforeDC, beforePlus)
		}
	}
}

func commentTestPublic(id uint32, parms []byte) []byte {
	return bCat(bU32(emrCommentPublicID), bU32(id), parms)
}

func commentTestRect() []byte {
	return bCat(bI32(0), bI32(0), bI32(200), bI32(100))
}

func commentTestBegin(nDesc uint32, desc []byte) []byte {
	return commentTestPublic(emrPublicBeginGroupID, bCat(commentTestRect(), bU32(nDesc), desc))
}

func commentTestEnd(extra []byte) []byte {
	return commentTestPublic(emrPublicEndGroupID, extra)
}

func commentTestFormat(signature, version, sizeData, offData uint32) []byte {
	return bCat(bU32(signature), bU32(version), bU32(sizeData), bU32(offData))
}

// commentTestMultiPayload builds CID + PublicId + OutputRect + CountFormats +
// entries + data. Offsets inside entries are relative to the payload start.
func commentTestMultiPayload(entries [][]byte, data []byte) []byte {
	return bCat(commentTestPublic(emrPublicMultiFormatsID, commentTestRect()), bU32(uint32(len(entries))), bCat(entries...), data)
}

// commentTestFormatsEnd is the payload-relative first byte after the format
// headers: 28 fixed bytes plus 16 bytes per entry.
func commentTestFormatsEnd(n int) uint32 {
	return uint32(28 + 16*n)
}

// commentTestEps builds EpsData of 32+extra bytes: total SizeData, Version,
// three zeroed Point28_4 and opaque extras.
func commentTestEps(inner, version uint32, extra int) []byte {
	return bCat(bU32(inner), bU32(version), make([]byte, 24+extra))
}

func commentTestWinMeta(version, reserved uint16, checksum, flags, size uint32, data []byte) []byte {
	return commentTestPublic(emrPublicWinMetafileID, bCat(bU16(version), bU16(reserved), bU32(checksum), bU32(flags), bU32(size), data))
}

func commentTestSpool(identifier uint32, records []byte) []byte {
	return bCat(bU32(emrCommentEmfSpoolID), bU32(identifier), records)
}

func TestCommentRecordFramingDirect(t *testing.T) {
	// Valid private/tiny payloads and ignored padding or tails are no-ops
	// under every mode and policy.
	noOps := []struct {
		name string
		rec  []byte
	}{
		{"empty-payload", commentRec(nil)},
		{"data-size-1", commentRec([]byte{0x7F})},
		{"data-size-2", commentRec([]byte{0x7F, 0x80})},
		{"data-size-3", commentRec([]byte{0x7F, 0x80, 0x81})},
		{"private-word", commentRec(bU32(0x12345678))},
		{"private-high-bit", commentRec(bU32(0xFFFFFFFF))},
		{"private-partial-public-spelling", commentRec(bU32(0x4349))},
		{"private-five-bytes", commentRec([]byte{0x78, 0x56, 0x34, 0x12, 0xAA})},
		{"emf-plus-signature-only", commentRec(bU32(emfPlusCommentID))},
		{"ignored-tail-inside-size", bCat(bU32(EMR_COMMENT), bU32(20), bU32(4), bU32(0x12345678), bU32(emrCommentPublicID))},
		{"forged-emf-plus-tail-inside-size", bCat(bU32(EMR_COMMENT), bU32(20), bU32(4), bU32(0x12345678), bU32(emfPlusCommentID))},
		{"bytes-past-declared-size", bCat(rawRec(EMR_COMMENT, bCat(bU32(4), bU32(0x12345678))), bU32(emrCommentPublicID), bU32(emrPublicUnicodeStringID), bU32(1))},
		{"padding-not-in-data-size", commentRec(bCat(bU32(0x12345678), []byte{0xAA}))},
	}
	for _, tc := range noOps {
		t.Run("noop/"+tc.name, func(t *testing.T) { commentTestExpectNoOp(t, tc.rec) })
	}

	malformed := []struct {
		name string
		rec  []byte
		kind error
		msg  string
	}{
		{"len-0", nil, ErrTruncated, "EMR_COMMENT record truncated"},
		{"len-4", bU32(EMR_COMMENT), ErrTruncated, "EMR_COMMENT record truncated"},
		{"len-8", bCat(bU32(EMR_COMMENT), bU32(12)), ErrTruncated, "EMR_COMMENT record truncated"},
		{"len-11", bCat(bU32(EMR_COMMENT), bU32(12), []byte{0, 0, 0}), ErrTruncated, "EMR_COMMENT record truncated"},
		{"size-10-unaligned", bCat(bU32(EMR_COMMENT), bU32(10), make([]byte, 6)), ErrInvalidEMF, "EMR_COMMENT record Size is not 4-byte aligned"},
		{"size-13-unaligned", bCat(bU32(EMR_COMMENT), bU32(13), make([]byte, 9)), ErrInvalidEMF, "EMR_COMMENT record Size is not 4-byte aligned"},
		{"size-0", bCat(bU32(EMR_COMMENT), bU32(0), bU32(0)), ErrInvalidEMF, "EMR_COMMENT record Size is smaller than its fixed fields"},
		{"size-8", bCat(bU32(EMR_COMMENT), bU32(8), bU32(0)), ErrInvalidEMF, "EMR_COMMENT record Size is smaller than its fixed fields"},
		{"size-exceeds-available", bCat(bU32(EMR_COMMENT), bU32(16), bU32(0)), ErrTruncated, "EMR_COMMENT record Size exceeds available data"},
		{"data-size-1-in-size-12", bCat(bU32(EMR_COMMENT), bU32(12), bU32(1), bU32(0)), ErrTruncated, "EMR_COMMENT DataSize exceeds record Size"},
		{"data-size-5-in-size-16", bCat(bU32(EMR_COMMENT), bU32(16), bU32(5), bU32(0), bU32(0)), ErrTruncated, "EMR_COMMENT DataSize exceeds record Size"},
		{"data-size-max", bCat(bU32(EMR_COMMENT), bU32(16), bU32(0xFFFFFFFF), bU32(0), bU32(0)), ErrTruncated, "EMR_COMMENT DataSize exceeds record Size"},
	}
	for _, tc := range malformed {
		t.Run("malformed/"+tc.name, func(t *testing.T) { commentTestExpectMalformed(t, tc.rec, tc.kind, tc.msg) })
	}

	// commentRecordError only governs EMR_COMMENT records.
	if kind, msg := commentRecordError(EMR_SETBKMODE, []byte{1, 2, 3}); kind != nil || msg != "" {
		t.Fatalf("non-comment record validated as comment: %v %q", kind, msg)
	}
	if kind, msg := commentRecordError(EMR_COMMENT, bCat(bU32(EMR_COMMENT), bU32(20), bU32(4), bU32(0x12345678), bU32(emrPublicUnicodeStringID))); kind != nil || msg != "" {
		t.Fatalf("ignored tail inside Size was interpreted: %v %q", kind, msg)
	}
}

func TestCommentEmfSpoolDirect(t *testing.T) {
	const tone = uint32(0x544F4E46)
	malformed := []struct {
		name string
		rec  []byte
		kind error
		msg  string
	}{
		{"spool-id-only", commentRec(bU32(emrCommentEmfSpoolID)), ErrTruncated, "EMR_COMMENT_EMFSPOOL record truncated"},
		{"spool-len-5", commentRec(bCat(bU32(emrCommentEmfSpoolID), []byte{1})), ErrTruncated, "EMR_COMMENT_EMFSPOOL record truncated"},
		{"spool-len-7", commentRec(bCat(bU32(emrCommentEmfSpoolID), []byte{0x46, 0x4E, 0x4F})), ErrTruncated, "EMR_COMMENT_EMFSPOOL record truncated"},
		{"spool-wrong-identifier-len-8", commentRec(commentTestSpool(0x12345678, nil)), ErrInvalidEMF, "EMR_COMMENT_EMFSPOOL EMFSpoolRecordIdentifier must be 0x544F4E46"},
		{"spool-wrong-identifier-with-records", commentRec(commentTestSpool(0x5A5A5A5A, []byte{1, 2, 3, 4})), ErrInvalidEMF, "EMR_COMMENT_EMFSPOOL EMFSpoolRecordIdentifier must be 0x544F4E46"},
		{"spool-empty-records", commentRec(commentTestSpool(tone, nil)), ErrInvalidEMF, "EMR_COMMENT_EMFSPOOL contains no EMFSPOOL records"},
	}
	for _, tc := range malformed {
		t.Run("malformed/"+tc.name, func(t *testing.T) { commentTestExpectMalformed(t, tc.rec, tc.kind, tc.msg) })
	}

	valid := []struct {
		name string
		rec  []byte
	}{
		{"spool-one-byte-record", commentRec(commentTestSpool(tone, []byte{0xAA}))},
		{"spool-four-byte-record", commentRec(commentTestSpool(tone, []byte{1, 2, 3, 4}))},
		{"spool-seven-byte-records", commentRec(commentTestSpool(tone, []byte{1, 2, 3, 4, 5, 6, 7}))},
		{"spool-opaque-payload", commentRec(commentTestSpool(tone, bytes.Repeat([]byte{0xEE}, 13)))},
	}
	for _, tc := range valid {
		t.Run("unsupported/"+tc.name, func(t *testing.T) {
			commentTestExpectUnsupported(t, tc.rec, "EMR_COMMENT_EMFSPOOL embedded EMFSPOOL font definition records are not implemented")
		})
	}
}

func TestCommentPublicDirect(t *testing.T) {
	malformed := []struct {
		name string
		rec  []byte
		kind error
		msg  string
	}{
		{"public-id-only", commentRec(bU32(emrCommentPublicID)), ErrTruncated, "EMR_COMMENT_PUBLIC record truncated: missing PublicCommentIdentifier"},
		{"public-len-7", commentRec(bCat(bU32(emrCommentPublicID), []byte{1, 2, 3})), ErrTruncated, "EMR_COMMENT_PUBLIC record truncated: missing PublicCommentIdentifier"},
		{"reserved-unicode-string", commentRec(commentTestPublic(0x00000040, nil)), ErrInvalidEMF, "EMR_COMMENT_UNICODE_STRING is reserved and must not be used"},
		{"reserved-unicode-string-with-parms", commentRec(commentTestPublic(0x00000040, bCat(bU32(1), bU32(2)))), ErrInvalidEMF, "EMR_COMMENT_UNICODE_STRING is reserved and must not be used"},
		{"reserved-unicode-end", commentRec(commentTestPublic(0x00000080, nil)), ErrInvalidEMF, "EMR_COMMENT_UNICODE_END is reserved and must not be used"},
		{"reserved-unicode-end-with-parms", commentRec(commentTestPublic(0x00000080, make([]byte, 8))), ErrInvalidEMF, "EMR_COMMENT_UNICODE_END is reserved and must not be used"},
	}
	for _, tc := range malformed {
		t.Run("malformed/"+tc.name, func(t *testing.T) { commentTestExpectMalformed(t, tc.rec, tc.kind, tc.msg) })
	}

	unknown := []struct {
		name string
		rec  []byte
		msg  string
	}{
		{"unknown-public-id-no-parms", commentRec(commentTestPublic(0x00000055, nil)), "EMR_COMMENT_PUBLIC type 0x00000055 is not implemented"},
		{"unknown-public-id-with-parms", commentRec(commentTestPublic(0xABCDEF01, bCat(bU32(7), bU32(8), bU32(9)))), "EMR_COMMENT_PUBLIC type 0xABCDEF01 is not implemented"},
		{"unknown-public-id-high-bit", commentRec(commentTestPublic(0x80000002, []byte{0xFF})), "EMR_COMMENT_PUBLIC type 0x80000002 is not implemented"},
	}
	for _, tc := range unknown {
		t.Run("unsupported/"+tc.name, func(t *testing.T) { commentTestExpectUnsupported(t, tc.rec, tc.msg) })
	}
}

func TestCommentBeginEndGroupDirect(t *testing.T) {
	// Description length is counted in Unicode characters (two bytes each).
	descOverflow := []struct {
		name string
		rec  []byte
		msg  string
	}{
		{"begin-id-only", commentRec(commentTestPublic(emrPublicBeginGroupID, nil)), "EMR_COMMENT_BEGINGROUP record truncated"},
		{"begin-len-16", commentRec(commentTestPublic(emrPublicBeginGroupID, make([]byte, 8))), "EMR_COMMENT_BEGINGROUP record truncated"},
		{"begin-len-24", commentRec(commentTestPublic(emrPublicBeginGroupID, make([]byte, 16))), "EMR_COMMENT_BEGINGROUP record truncated"},
		{"begin-len-27", commentRec(commentTestPublic(emrPublicBeginGroupID, make([]byte, 19))), "EMR_COMMENT_BEGINGROUP record truncated"},
		{"desc-1-with-one-byte", commentRec(commentTestBegin(1, []byte{0x41})), "EMR_COMMENT_BEGINGROUP Description exceeds record Size"},
		{"desc-2-with-one-byte", commentRec(commentTestBegin(2, []byte{0x41})), "EMR_COMMENT_BEGINGROUP Description exceeds record Size"},
		{"desc-max-uint32", commentRec(commentTestBegin(0xFFFFFFFF, nil)), "EMR_COMMENT_BEGINGROUP Description exceeds record Size"},
		{"desc-high-bit", commentRec(commentTestBegin(0x80000000, nil)), "EMR_COMMENT_BEGINGROUP Description exceeds record Size"},
		{"desc-0x7fffffff-with-four-bytes", commentRec(commentTestBegin(0x7FFFFFFF, make([]byte, 4))), "EMR_COMMENT_BEGINGROUP Description exceeds record Size"},
	}
	for _, tc := range descOverflow {
		t.Run("malformed/"+tc.name, func(t *testing.T) { commentTestExpectMalformed(t, tc.rec, ErrTruncated, tc.msg) })
	}

	// An ENDGROUP without a preceding BEGINGROUP is a pairing violation, not
	// an unsupported feature: strict mode rejects it and compatibility mode
	// diagnoses it under every policy.
	const unmatched = "EMR_COMMENT_ENDGROUP has no matching EMR_COMMENT_BEGINGROUP"
	commentTestExpectMalformed(t, commentRec(commentTestEnd(nil)), ErrInvalidEMF, unmatched)

	// Valid BEGINGROUP description boundaries. Content, NUL termination and
	// odd tails are not interpreted; only the declared extent is bounded.
	validBegins := []struct {
		name    string
		payload []byte
	}{
		{"empty-description", commentTestBegin(0, nil)},
		{"empty-count-with-trailing-bytes", commentTestBegin(0, []byte{1, 2, 3})},
		{"exact-ascii-nul", commentTestBegin(2, []byte{'A', 0, 'B', 0})},
		{"exact-without-nul", commentTestBegin(2, []byte{'A', 'B', 'C', 'D'})},
		{"count-smaller-than-bytes", commentTestBegin(1, []byte{'A', 0, 0, 0, 0, 0})},
		{"odd-trailing-bytes", commentTestBegin(1, []byte{'A', 0, 0x7F})},
	}
	for _, tc := range validBegins {
		t.Run("valid-begin/"+tc.name, func(t *testing.T) {
			e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
			e.off, e.idx = 111, 7
			beforeDC := e.dc.clone()
			beforePlus := *e.plus
			if err := e.playRecord(EMR_COMMENT, commentRec(tc.payload)); err != nil {
				t.Fatalf("BEGINGROUP: %v", err)
			}
			if e.commentGroupDepth != 1 || e.commentGroupFirst != (commentGroupMark{off: 111, idx: 7}) {
				t.Fatalf("after begin: depth=%d first=%+v", e.commentGroupDepth, e.commentGroupFirst)
			}
			if len(e.Diagnostics()) != 0 || !regionDCEqual(e.dc, beforeDC) || !reflect.DeepEqual(*e.plus, beforePlus) || !reflect.DeepEqual(e.dev, &recDevice{}) {
				t.Fatalf("BEGINGROUP had side effects: diags=%+v", e.Diagnostics())
			}
		})
	}

	// ENDGROUP trailing bytes are ignored and the marker closes the group.
	e := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
	e.off, e.idx = 111, 7
	if err := e.playRecord(EMR_COMMENT, commentRec(commentTestBegin(0, nil))); err != nil {
		t.Fatal(err)
	}
	e.off, e.idx = 222, 8
	if err := e.playRecord(EMR_COMMENT, commentRec(commentTestEnd([]byte{1, 2, 3, 4, 5}))); err != nil {
		t.Fatalf("ENDGROUP with trailing bytes: %v", err)
	}
	if e.commentGroupDepth != 0 || len(e.Diagnostics()) != 0 {
		t.Fatalf("after end: depth=%d diags=%+v", e.commentGroupDepth, e.Diagnostics())
	}

	// Nested groups pair by count. The outermost open marker is retained, and
	// a new outermost group after everything closed replaces it.
	pair := playHarness(ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail})
	step := func(off int64, idx int, payload []byte, wantDepth int, wantFirst commentGroupMark) {
		t.Helper()
		pair.off, pair.idx = off, idx
		if err := pair.playRecord(EMR_COMMENT, commentRec(payload)); err != nil {
			t.Fatalf("step off=%d idx=%d: %v", off, idx, err)
		}
		if pair.commentGroupDepth != wantDepth || pair.commentGroupFirst != wantFirst {
			t.Fatalf("step off=%d idx=%d: depth=%d first=%+v, want depth=%d first=%+v", off, idx, pair.commentGroupDepth, pair.commentGroupFirst, wantDepth, wantFirst)
		}
	}
	begin := commentTestBegin(0, nil)
	end := commentTestEnd(nil)
	outer := commentGroupMark{off: 100, idx: 3}
	second := commentGroupMark{off: 400, idx: 9}
	step(100, 3, begin, 1, outer)
	step(200, 4, begin, 2, outer)
	step(300, 5, end, 1, outer)
	step(310, 6, begin, 2, outer)
	step(320, 7, end, 1, outer)
	step(330, 8, end, 0, outer)
	step(400, 9, begin, 1, second)
	step(500, 10, end, 0, second)
	if len(pair.Diagnostics()) != 0 {
		t.Fatalf("valid pairing diagnostics=%+v", pair.Diagnostics())
	}

	// Compatibility playback diagnoses an unmatched ENDGROUP and keeps the
	// depth at zero; repeated violations append one diagnostic each while a
	// later valid pair still works.
	ce := playHarness(ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedFail})
	cbeforeDC := ce.dc.clone()
	cplus := *ce.plus
	ce.off, ce.idx = 300, 4
	if err := ce.playRecord(EMR_COMMENT, commentRec(end)); err != nil {
		t.Fatalf("compat unmatched end: %v", err)
	}
	if ce.commentGroupDepth != 0 {
		t.Fatalf("compat unmatched end changed depth to %d", ce.commentGroupDepth)
	}
	ce.off, ce.idx = 310, 5
	if err := ce.playRecord(EMR_COMMENT, commentRec(end)); err != nil {
		t.Fatalf("compat second unmatched end: %v", err)
	}
	ds := ce.Diagnostics()
	if len(ds) != 2 || ds[0].Offset != 300 || ds[0].RecordIndex != 4 || ds[0].RecordType != EMR_COMMENT || ds[0].Message != unmatched ||
		ds[1].Offset != 310 || ds[1].RecordIndex != 5 || ds[1].RecordType != EMR_COMMENT || ds[1].Message != unmatched {
		t.Fatalf("compat diagnostics=%+v", ds)
	}
	ce.off, ce.idx = 320, 6
	if err := ce.playRecord(EMR_COMMENT, commentRec(begin)); err != nil {
		t.Fatalf("compat begin: %v", err)
	}
	if ce.commentGroupDepth != 1 || ce.commentGroupFirst != (commentGroupMark{off: 320, idx: 6}) {
		t.Fatalf("compat begin state: depth=%d first=%+v", ce.commentGroupDepth, ce.commentGroupFirst)
	}
	ce.off, ce.idx = 330, 7
	if err := ce.playRecord(EMR_COMMENT, commentRec(end)); err != nil {
		t.Fatalf("compat end: %v", err)
	}
	if ce.commentGroupDepth != 0 || len(ce.Diagnostics()) != 2 {
		t.Fatalf("compat pair state: depth=%d diags=%+v", ce.commentGroupDepth, ce.Diagnostics())
	}
	if !regionDCEqual(ce.dc, cbeforeDC) || !reflect.DeepEqual(*ce.plus, cplus) || !reflect.DeepEqual(ce.dev, &recDevice{}) {
		t.Fatal("group markers had graphics side effects")
	}
}

func TestCommentMultiFormatsDirect(t *testing.T) {
	const (
		enhmeta = uint32(0x464D4520) // "FME "
		epsSig  = uint32(0x46535045) // "FSPE"
	)
	n1 := commentTestFormatsEnd(1) // 44
	n2 := commentTestFormatsEnd(2) // 60
	if n1 != 44 || n2 != 60 {
		t.Fatalf("payload-relative format data base: n1=%d n2=%d", n1, n2)
	}
	epsBytes := commentTestEps(32, 1, 0)
	if len(epsBytes) != 32 {
		t.Fatalf("eps fixture len=%d", len(epsBytes))
	}

	valid := []struct {
		name    string
		payload []byte
	}{
		{"count-zero", commentTestMultiPayload(nil, nil)},
		{"enhmeta-opaque-version-ignored", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0xDEADBEEF, 8, n1)}, bytes.Repeat([]byte{0xA5}, 8))},
		{"unknown-signature-opaque", commentTestMultiPayload([][]byte{commentTestFormat(0x12345678, 7, 4, n1)}, []byte{1, 2, 3, 4})},
		{"enhmeta-empty-off-zero", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0, 0, 0)}, nil)},
		{"enhmeta-empty-high-off", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0, 0, 0xFFFFFFFC)}, nil)},
		{"eps-minimal", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 32, n1)}, epsBytes)},
		{"eps-outer-larger-than-inner", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 40, n1)}, commentTestEps(32, 1, 8))},
		{"eps-inner-36-of-40", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 40, n1)}, commentTestEps(36, 1, 8))},
		{"eps-then-enhmeta-adjacent", commentTestMultiPayload(
			[][]byte{commentTestFormat(epsSig, 1, 32, n2), commentTestFormat(enhmeta, 99, 8, n2+32)},
			bCat(epsBytes, bytes.Repeat([]byte{0x5A}, 8)))},
		{"enhmeta-then-eps-adjacent", commentTestMultiPayload(
			[][]byte{commentTestFormat(enhmeta, 0, 8, n2), commentTestFormat(epsSig, 1, 32, n2+8)},
			bCat(bytes.Repeat([]byte{0x5A}, 8), epsBytes))},
		{"empty-entry-does-not-own-bytes", commentTestMultiPayload(
			[][]byte{commentTestFormat(enhmeta, 0, 8, n2), commentTestFormat(enhmeta, 0, 0, n2+4)},
			bytes.Repeat([]byte{0x5A}, 8))},
		{"unowned-tail-bytes", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0, 4, n1)}, bCat([]byte{1, 2, 3, 4}, bytes.Repeat([]byte{0xCC}, 8)))},
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			commentTestExpectUnsupported(t, commentRec(tc.payload), "EMR_COMMENT_MULTIFORMATS multiple-format image data is not implemented")
		})
	}

	malformed := []struct {
		name    string
		payload []byte
		kind    error
		msg     string
	}{
		{"public-id-only", commentTestPublic(emrPublicMultiFormatsID, nil), ErrTruncated, "EMR_COMMENT_MULTIFORMATS record truncated"},
		{"len-24", commentTestPublic(emrPublicMultiFormatsID, make([]byte, 16)), ErrTruncated, "EMR_COMMENT_MULTIFORMATS record truncated"},
		{"len-27", commentTestPublic(emrPublicMultiFormatsID, make([]byte, 19)), ErrTruncated, "EMR_COMMENT_MULTIFORMATS record truncated"},
		{"count-1-without-entry", bCat(commentTestPublic(emrPublicMultiFormatsID, commentTestRect()), bU32(1)), ErrTruncated, "EMR_COMMENT_MULTIFORMATS aFormats exceed record Size"},
		{"count-partial-entry", bCat(commentTestPublic(emrPublicMultiFormatsID, commentTestRect()), bU32(1), make([]byte, 8)), ErrTruncated, "EMR_COMMENT_MULTIFORMATS aFormats exceed record Size"},
		{"count-max", bCat(commentTestPublic(emrPublicMultiFormatsID, commentTestRect()), bU32(0xFFFFFFFF)), ErrTruncated, "EMR_COMMENT_MULTIFORMATS aFormats exceed record Size"},
		{"count-0x10000000", bCat(commentTestPublic(emrPublicMultiFormatsID, commentTestRect()), bU32(0x10000000), make([]byte, 16)), ErrTruncated, "EMR_COMMENT_MULTIFORMATS aFormats exceed record Size"},
		{"unaligned-off-with-data", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0, 8, n1+1)}, make([]byte, 8)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EmrFormat offData is not 4-byte aligned"},
		{"unaligned-off-empty-non-eps", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0, 0, 3)}, nil), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EmrFormat offData is not 4-byte aligned"},
		{"unaligned-off-before-bad-eps-version", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 0, 0, 2)}, nil), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EmrFormat offData is not 4-byte aligned"},
		{"eps-format-version-zero", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 0, 32, n1)}, epsBytes), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EPS format Version must be 0x00000001"},
		{"eps-format-version-two", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 2, 32, n1)}, epsBytes), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EPS format Version must be 0x00000001"},
		{"eps-version-before-empty-check", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 0, 0, 0)}, nil), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EPS format Version must be 0x00000001"},
		{"eps-version-before-range-check", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 7, 0xFFFFFFFF, 0xFFFFFFFC)}, nil), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EPS format Version must be 0x00000001"},
		{"eps-empty-size-zero-off-zero", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 0, 0)}, nil), ErrTruncated, "EMR_COMMENT_MULTIFORMATS EpsData truncated"},
		{"eps-empty-size-zero-off-end", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 0, n1)}, nil), ErrTruncated, "EMR_COMMENT_MULTIFORMATS EpsData truncated"},
		{"eps-size-4", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 4, n1)}, make([]byte, 4)), ErrTruncated, "EMR_COMMENT_MULTIFORMATS EpsData truncated"},
		{"eps-size-31", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 31, n1)}, make([]byte, 31)), ErrTruncated, "EMR_COMMENT_MULTIFORMATS EpsData truncated"},
		{"data-overlaps-headers-at-40", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0, 8, n1-4)}, make([]byte, 8)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data overlaps the format headers"},
		{"data-overlaps-headers-at-28", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0, 8, 28)}, make([]byte, 8)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data overlaps the format headers"},
		{"data-overlaps-headers-at-0", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0, 4, 0)}, make([]byte, 4)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data overlaps the format headers"},
		{"eps-data-overlaps-headers", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 32, 32)}, epsBytes), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data overlaps the format headers"},
		{"end-past-payload-by-4", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0, 12, n1)}, make([]byte, 8)), ErrTruncated, "EMR_COMMENT_MULTIFORMATS format data exceeds record Size"},
		{"size-max", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0, 0xFFFFFFFF, n1)}, make([]byte, 4)), ErrTruncated, "EMR_COMMENT_MULTIFORMATS format data exceeds record Size"},
		{"off-max-size-max", commentTestMultiPayload([][]byte{commentTestFormat(enhmeta, 0, 0xFFFFFFFF, 0xFFFFFFFC)}, nil), ErrTruncated, "EMR_COMMENT_MULTIFORMATS format data exceeds record Size"},
		{"eps-off-max", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 32, 0xFFFFFFFC)}, nil), ErrTruncated, "EMR_COMMENT_MULTIFORMATS format data exceeds record Size"},
		{"eps-inner-size-31", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 32, n1)}, bCat(bU32(31), bU32(1), make([]byte, 24))), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EpsData SizeData exceeds format data"},
		{"eps-inner-size-zero", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 32, n1)}, bCat(bU32(0), bU32(1), make([]byte, 24))), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EpsData SizeData exceeds format data"},
		{"eps-inner-size-33-of-32", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 32, n1)}, bCat(bU32(33), bU32(1), make([]byte, 24))), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EpsData SizeData exceeds format data"},
		{"eps-inner-size-max", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 40, n1)}, bCat(bU32(0xFFFFFFFF), bU32(1), make([]byte, 32))), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EpsData SizeData exceeds format data"},
		{"eps-inner-version-zero", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 32, n1)}, commentTestEps(32, 0, 0)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EpsData Version must be 0x00000001"},
		{"eps-inner-version-two-in-40", commentTestMultiPayload([][]byte{commentTestFormat(epsSig, 1, 40, n1)}, commentTestEps(32, 2, 8)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EpsData Version must be 0x00000001"},
		{"overlap-identical", commentTestMultiPayload(
			[][]byte{commentTestFormat(enhmeta, 0, 8, n2), commentTestFormat(enhmeta, 0, 8, n2)},
			make([]byte, 12)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data ranges overlap"},
		{"overlap-partial", commentTestMultiPayload(
			[][]byte{commentTestFormat(enhmeta, 0, 8, n2), commentTestFormat(enhmeta, 0, 8, n2+4)},
			make([]byte, 12)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data ranges overlap"},
		{"overlap-contained", commentTestMultiPayload(
			[][]byte{commentTestFormat(enhmeta, 0, 16, n2), commentTestFormat(enhmeta, 0, 4, n2+4)},
			make([]byte, 16)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data ranges overlap"},
		{"overlap-unknown-signature", commentTestMultiPayload(
			[][]byte{commentTestFormat(0x01020304, 0, 8, n2), commentTestFormat(0x05060708, 0, 4, n2)},
			make([]byte, 8)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data ranges overlap"},
		{"overlap-eps-with-prior-data", commentTestMultiPayload(
			[][]byte{commentTestFormat(enhmeta, 0, 16, n2), commentTestFormat(epsSig, 1, 32, n2+4)},
			make([]byte, 36)), ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data ranges overlap"},
	}
	for _, tc := range malformed {
		t.Run("malformed/"+tc.name, func(t *testing.T) { commentTestExpectMalformed(t, commentRec(tc.payload), tc.kind, tc.msg) })
	}
}

func TestCommentWinMetafileDirect(t *testing.T) {
	malformed := []struct {
		name string
		rec  []byte
		kind error
		msg  string
	}{
		{"wmf-id-only", commentRec(commentTestPublic(emrPublicWinMetafileID, nil)), ErrTruncated, "EMR_COMMENT_WINDOWS_METAFILE record truncated"},
		{"wmf-len-19", commentRec(commentTestWinMeta(0, 0, 0, 0, 0, nil)[:19]), ErrTruncated, "EMR_COMMENT_WINDOWS_METAFILE record truncated"},
		{"wmf-len-23", commentRec(commentTestWinMeta(0, 0, 0, 0, 0, nil)[:23]), ErrTruncated, "EMR_COMMENT_WINDOWS_METAFILE record truncated"},
		{"reserved-1", commentRec(commentTestWinMeta(0x0300, 1, 0x12345678, 0, 0, nil)), ErrInvalidEMF, "EMR_COMMENT_WINDOWS_METAFILE Reserved must be 0x0000"},
		{"reserved-ffff", commentRec(commentTestWinMeta(0x0300, 0xFFFF, 0, 0, 0, nil)), ErrInvalidEMF, "EMR_COMMENT_WINDOWS_METAFILE Reserved must be 0x0000"},
		{"reserved-before-flags-and-size", commentRec(commentTestWinMeta(0x0300, 1, 0, 1, 99, nil)), ErrInvalidEMF, "EMR_COMMENT_WINDOWS_METAFILE Reserved must be 0x0000"},
		{"flags-1", commentRec(commentTestWinMeta(0x0300, 0, 0, 1, 0, nil)), ErrInvalidEMF, "EMR_COMMENT_WINDOWS_METAFILE Flags must be 0x00000000"},
		{"flags-high-bit", commentRec(commentTestWinMeta(0x0300, 0, 0, 0x80000000, 0, nil)), ErrInvalidEMF, "EMR_COMMENT_WINDOWS_METAFILE Flags must be 0x00000000"},
		{"flags-before-size", commentRec(commentTestWinMeta(0x0300, 0, 0, 1, 99, nil)), ErrInvalidEMF, "EMR_COMMENT_WINDOWS_METAFILE Flags must be 0x00000000"},
		{"size-1-with-no-data", commentRec(commentTestWinMeta(0, 0, 0, 0, 1, nil)), ErrTruncated, "EMR_COMMENT_WINDOWS_METAFILE WinMetafile exceeds record Size"},
		{"size-4-with-three-bytes", commentRec(commentTestWinMeta(0, 0, 0, 0, 4, []byte{1, 2, 3})), ErrTruncated, "EMR_COMMENT_WINDOWS_METAFILE WinMetafile exceeds record Size"},
		{"size-max", commentRec(commentTestWinMeta(0, 0, 0, 0, 0xFFFFFFFF, []byte{1, 2, 3, 4})), ErrTruncated, "EMR_COMMENT_WINDOWS_METAFILE WinMetafile exceeds record Size"},
	}
	for _, tc := range malformed {
		t.Run("malformed/"+tc.name, func(t *testing.T) { commentTestExpectMalformed(t, tc.rec, tc.kind, tc.msg) })
	}

	valid := []struct {
		name string
		rec  []byte
	}{
		{"empty-metafile", commentRec(commentTestWinMeta(0x0300, 0, 0xDEADBEEF, 0, 0, nil))},
		{"exact-three-bytes", commentRec(commentTestWinMeta(0x0300, 0, 0x11223344, 0, 3, []byte{1, 2, 3}))},
		{"exact-one-byte-version-max", commentRec(commentTestWinMeta(0xFFFF, 0, 0xFFFFFFFF, 0, 1, []byte{0x9D}))},
		{"declared-smaller-than-available", commentRec(commentTestWinMeta(0x0000, 0, 0, 0, 2, []byte{1, 2, 3, 4}))},
		{"zero-size-with-extra-bytes", commentRec(commentTestWinMeta(0x0300, 0, 0xCAFEBABE, 0, 0, []byte{1, 2, 3, 4}))},
		{"opaque-odd-sized-body", commentRec(commentTestWinMeta(0x0300, 0, 0x01020304, 0, 5, []byte{0xD7, 0xCD, 0xC6, 0x9A, 0x00, 0x00, 0x00}))},
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			commentTestExpectUnsupported(t, tc.rec, "EMR_COMMENT_WINDOWS_METAFILE embedded WMF metafile is not implemented")
		})
	}
}
