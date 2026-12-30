package emf

import (
	"encoding/binary"
	"fmt"
)

// Wire constants for comment records (MS-EMF §2.3.3, §2.1.10, §2.1.14,
// §2.2.4 and §2.2.6). These are protocol values, not exported API constants.
const (
	emrCommentFixedSize      = 12 // Type, Size, DataSize
	emrCommentPublicHeader   = 8  // CommentIdentifier + PublicCommentIdentifier
	emrCommentEmfSpoolID     = 0x00000000
	emrCommentPublicID       = 0x43494447 // "CIDG"
	emrSpoolRecordIdentifier = 0x544F4E46 // "TONE"
	emrPublicBeginGroupID    = 0x00000002
	emrPublicEndGroupID      = 0x00000003
	emrPublicMultiFormatsID  = 0x40000004
	emrPublicWinMetafileID   = 0x80000001
	emrPublicUnicodeStringID = 0x00000040
	emrPublicUnicodeEndID    = 0x00000080
	emrFormatSignatureEPS    = 0x46535045 // "FSPE"
	emrFormatObjectSize      = 16
	emrBeginGroupFixedSize   = 28 // public header + RectL + nDescription
	emrMultiFormatsFixedSize = 28 // public header + OutputRect + CountFormats
	emrWinMetafileFixedSize  = 24 // public header + Version..WinMetafileSize
	emrEpsDataMinSize        = 32 // SizeData + Version + three Point28_4
	emrEpsDataVersion        = 0x00000001
)

// commentPayload frames one EMR_COMMENT record (MS-EMF §2.3.3). Size must be
// a multiple of four and cover the 12-byte fixed part; DataSize counts only
// CommentIdentifier and CommentRecordParm, excluding AlignmentPadding, and
// must fit inside Size minus the fixed part. Alignment padding and any other
// unowned tail bytes inside Size are ignored, as are direct-call bytes past the
// declared Size. The returned slice is exactly the DataSize bytes of the
// comment buffer and is never copied or allocated.
func commentPayload(rec []byte) (payload []byte, kind error, msg string) {
	if len(rec) < emrCommentFixedSize {
		return nil, ErrTruncated, "EMR_COMMENT record truncated"
	}
	declared := binary.LittleEndian.Uint32(rec[4:8])
	if declared%4 != 0 {
		return nil, ErrInvalidEMF, "EMR_COMMENT record Size is not 4-byte aligned"
	}
	if declared < emrCommentFixedSize {
		return nil, ErrInvalidEMF, "EMR_COMMENT record Size is smaller than its fixed fields"
	}
	if uint64(declared) > uint64(len(rec)) {
		return nil, ErrTruncated, "EMR_COMMENT record Size exceeds available data"
	}
	dataSize := uint64(binary.LittleEndian.Uint32(rec[8:12]))
	if dataSize > uint64(declared)-emrCommentFixedSize {
		return nil, ErrTruncated, "EMR_COMMENT DataSize exceeds record Size"
	}
	end := emrCommentFixedSize + int(dataSize)
	return rec[emrCommentFixedSize:end], nil, ""
}

// commentRecordError performs the stateless structural validation of one
// EMR_COMMENT record: framing, comment identifier dispatch, the embedded
// EMFSPOOL identifier and the documented EMR_COMMENT_PUBLIC parameter fields.
// It neither reads nor changes playback state, so the strict record scanner
// and the playback handler share the same verdict for Parse, Validate,
// Records/Iterate and Play. EMF+ streams are validated by playEMFPlus; group
// pairing (BEGINGROUP/ENDGROUP) is stateful and checked during playback.
func commentRecordError(typ uint32, rec []byte) (error, string) {
	if typ != EMR_COMMENT {
		return nil, ""
	}
	payload, kind, msg := commentPayload(rec)
	if msg != "" {
		return kind, msg
	}
	if len(payload) < 4 {
		// §2.3.3.1: no CommentIdentifier; the whole buffer is private data.
		return nil, ""
	}
	switch binary.LittleEndian.Uint32(payload[:4]) {
	case emfPlusCommentID:
		return nil, ""
	case emrCommentEmfSpoolID:
		return emrCommentEmfSpoolError(payload)
	case emrCommentPublicID:
		return emrCommentPublicError(payload)
	default:
		// Private data, including unknown first words, may be ignored.
		return nil, ""
	}
}

// emrCommentEmfSpoolError checks the EMFSPOOL identifier of §2.3.3.3. The
// embedded MS-EMFSPOOL records are not parsed here.
func emrCommentEmfSpoolError(payload []byte) (error, string) {
	if len(payload) < 8 {
		return ErrTruncated, "EMR_COMMENT_EMFSPOOL record truncated"
	}
	if binary.LittleEndian.Uint32(payload[4:8]) != emrSpoolRecordIdentifier {
		return ErrInvalidEMF, "EMR_COMMENT_EMFSPOOL EMFSpoolRecordIdentifier must be 0x544F4E46"
	}
	if len(payload) == 8 {
		// §2.3.3.3: EMFSpoolRecords holds one or more font definition records.
		return ErrInvalidEMF, "EMR_COMMENT_EMFSPOOL contains no EMFSPOOL records"
	}
	return nil, ""
}

// emrCommentPublicError validates the PublicCommentIdentifier and the fields
// documented for the known EMR_COMMENT_PUBLIC subtypes (§2.3.3.4.1-§2.3.3.4.4).
func emrCommentPublicError(payload []byte) (error, string) {
	if len(payload) < emrCommentPublicHeader {
		return ErrTruncated, "EMR_COMMENT_PUBLIC record truncated: missing PublicCommentIdentifier"
	}
	switch binary.LittleEndian.Uint32(payload[4:8]) {
	case emrPublicBeginGroupID:
		if len(payload) < emrBeginGroupFixedSize {
			return ErrTruncated, "EMR_COMMENT_BEGINGROUP record truncated"
		}
		// §2.3.3.4.1: nDescription counts the following Unicode characters.
		n := uint64(binary.LittleEndian.Uint32(payload[24:28]))
		if n*2 > uint64(len(payload))-emrBeginGroupFixedSize {
			return ErrTruncated, "EMR_COMMENT_BEGINGROUP Description exceeds record Size"
		}
		return nil, ""
	case emrPublicEndGroupID:
		// §2.3.3.4.2: no parameters beyond PublicCommentIdentifier. Bytes
		// after it inside DataSize are not owned by any documented field and
		// are treated like the ignored tail allowed on other records.
		return nil, ""
	case emrPublicMultiFormatsID:
		return emrCommentMultiFormatsError(payload)
	case emrPublicWinMetafileID:
		return emrCommentWinMetafileError(payload)
	case emrPublicUnicodeStringID:
		// §2.1.10: reserved and MUST NOT be used.
		return ErrInvalidEMF, "EMR_COMMENT_UNICODE_STRING is reserved and must not be used"
	case emrPublicUnicodeEndID:
		return ErrInvalidEMF, "EMR_COMMENT_UNICODE_END is reserved and must not be used"
	default:
		// §2.3.3.4: additional public comment record types may be implemented
		// by a print server. Their parameters are opaque here, so validation
		// only accepts them; playback reports them as unsupported.
		return nil, ""
	}
}

// emrCommentMultiFormatsError validates the EmrFormat array and the format
// data ranges of EMR_COMMENT_MULTIFORMATS (§2.3.3.4.3, §2.2.4, §2.2.6). All
// offsets are relative to CommentIdentifier, i.e. the start of payload.
func emrCommentMultiFormatsError(payload []byte) (error, string) {
	if len(payload) < emrMultiFormatsFixedSize {
		return ErrTruncated, "EMR_COMMENT_MULTIFORMATS record truncated"
	}
	count := uint64(binary.LittleEndian.Uint32(payload[24:28]))
	avail := uint64(len(payload)) - emrMultiFormatsFixedSize
	// uint64 avoids 32-bit overflow of the count times the object size.
	if count*emrFormatObjectSize > avail {
		return ErrTruncated, "EMR_COMMENT_MULTIFORMATS aFormats exceed record Size"
	}
	formatsEnd := uint64(emrMultiFormatsFixedSize) + count*emrFormatObjectSize
	type span struct{ start, end uint64 }
	// At most avail/16 spans are appended, so this stays within input size.
	spans := make([]span, 0, count)
	for i := uint64(0); i < count; i++ {
		base := uint64(emrMultiFormatsFixedSize) + i*emrFormatObjectSize
		entry := payload[int(base):int(base+emrFormatObjectSize)]
		signature := binary.LittleEndian.Uint32(entry[0:4])
		version := binary.LittleEndian.Uint32(entry[4:8])
		sizeData := uint64(binary.LittleEndian.Uint32(entry[8:12]))
		offData := uint64(binary.LittleEndian.Uint32(entry[12:16]))
		if offData%4 != 0 {
			return ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EmrFormat offData is not 4-byte aligned"
		}
		// §2.2.4: Version is 0x00000001 for EPS; otherwise it is ignored.
		// The entry-local checks come first; range checks follow below.
		if signature == emrFormatSignatureEPS && version != emrEpsDataVersion {
			return ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EPS format Version must be 0x00000001"
		}
		if sizeData == 0 {
			if signature == emrFormatSignatureEPS {
				// An EPS entry must carry EpsData; an empty range cannot.
				return ErrTruncated, "EMR_COMMENT_MULTIFORMATS EpsData truncated"
			}
			// Other formats carry opaque data: an empty range owns no bytes,
			// so only the 4-byte alignment of offData above applies.
			continue
		}
		if offData < formatsEnd {
			return ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data overlaps the format headers"
		}
		if offData+sizeData > uint64(len(payload)) {
			return ErrTruncated, "EMR_COMMENT_MULTIFORMATS format data exceeds record Size"
		}
		start, end := offData, offData+sizeData
		for _, prev := range spans {
			if start < prev.end && prev.start < end {
				return ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS format data ranges overlap"
			}
		}
		spans = append(spans, span{start, end})
		// Only EPS_SIGNATURE gets the extra EpsData checks. ENHMETA_SIGNATURE
		// and unknown signatures carry opaque data; their Version is ignored
		// and the data is only bounds-checked.
		if signature == emrFormatSignatureEPS {
			eps := payload[int(start):int(end)]
			// §2.2.6: EpsData starts with its total SizeData and Version, and
			// must at least cover the three Point28_4 values.
			if len(eps) < emrEpsDataMinSize {
				return ErrTruncated, "EMR_COMMENT_MULTIFORMATS EpsData truncated"
			}
			inner := uint64(binary.LittleEndian.Uint32(eps[0:4]))
			if inner < emrEpsDataMinSize || inner > sizeData {
				return ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EpsData SizeData exceeds format data"
			}
			if binary.LittleEndian.Uint32(eps[4:8]) != emrEpsDataVersion {
				return ErrInvalidEMF, "EMR_COMMENT_MULTIFORMATS EpsData Version must be 0x00000001"
			}
			// Points and PostScriptData stay opaque; their extent follows the
			// EpsData SizeData already bounded by the EmrFormat SizeData.
		}
	}
	return nil, ""
}

// emrCommentWinMetafileError validates the fixed fields of
// EMR_COMMENT_WINDOWS_METAFILE (§2.3.3.4.4). Version and Checksum are not
// interpreted, and the embedded WMF is opaque: only its declared size is
// checked against the record. Reserved "MUST be 0x0000 and MUST be ignored"
// and Flags "MUST be 0x00000000 and MUST be ignored": the writers' MUST is
// enforced like every other invariant field, while readers of well-formed
// records simply never interpret the bytes. Nonzero values therefore reject
// the record as malformed rather than being silently accepted.
func emrCommentWinMetafileError(payload []byte) (error, string) {
	if len(payload) < emrWinMetafileFixedSize {
		return ErrTruncated, "EMR_COMMENT_WINDOWS_METAFILE record truncated"
	}
	if binary.LittleEndian.Uint16(payload[10:12]) != 0 {
		return ErrInvalidEMF, "EMR_COMMENT_WINDOWS_METAFILE Reserved must be 0x0000"
	}
	if binary.LittleEndian.Uint32(payload[16:20]) != 0 {
		return ErrInvalidEMF, "EMR_COMMENT_WINDOWS_METAFILE Flags must be 0x00000000"
	}
	size := uint64(binary.LittleEndian.Uint32(payload[20:24]))
	if size > uint64(len(payload))-emrWinMetafileFixedSize {
		return ErrTruncated, "EMR_COMMENT_WINDOWS_METAFILE WinMetafile exceeds record Size"
	}
	return nil, ""
}

// commentFailure reports a malformed comment. Strict playback returns a
// located ParseError; compatibility playback records one diagnostic for the
// current record and skips it without applying any part of it.
func (e *EMF) commentFailure(kind error, msg string) error {
	if !e.opts.Strict {
		e.addDiagnostic(EMR_COMMENT, msg)
		return nil
	}
	return malformed(kind, e.off, e.idx, EMR_COMMENT, msg)
}

// playComment handles EMR_COMMENT and its embedded comment types (MS-EMF
// §2.3.3). Framing and stateless parameter checks come first and never touch
// state. EMF+ comments are handed to playEMFPlus, which keeps its streaming,
// header and resource-limit behavior. Application-private comments, unknown
// public comment types and group markers are valid no-ops for graphics state:
// they change no DC, object table, palette, device or EMF+ stream state.
// Well-formed embedded EMFSPOOL records, MULTIFORMATS images and embedded WMF
// metafiles are not completed no-ops; they follow UnsupportedPolicy because
// their rendering/consumption is not implemented.
func (e *EMF) playComment(rec []byte) error {
	payload, kind, msg := commentPayload(rec)
	if msg != "" {
		return e.commentFailure(kind, msg)
	}
	if len(payload) < 4 {
		return nil
	}
	switch binary.LittleEndian.Uint32(payload[:4]) {
	case emfPlusCommentID:
		return e.playEMFPlus(payload)
	case emrCommentEmfSpoolID:
		if kind, msg := emrCommentEmfSpoolError(payload); msg != "" {
			return e.commentFailure(kind, msg)
		}
		return e.clipUnsupported(EMR_COMMENT, "EMR_COMMENT_EMFSPOOL embedded EMFSPOOL font definition records are not implemented")
	case emrCommentPublicID:
		return e.playPublicComment(payload)
	default:
		return nil
	}
}

// playPublicComment handles EMR_COMMENT_PUBLIC subtypes after validation.
// BEGINGROUP/ENDGROUP only maintain the open group markers checked at end of
// play; MULTIFORMATS, WINDOWS_METAFILE and any other public comment type not
// defined by MS-EMF report their unimplemented semantics via UnsupportedPolicy
// rather than being treated as no-ops.
func (e *EMF) playPublicComment(payload []byte) error {
	if kind, msg := emrCommentPublicError(payload); msg != "" {
		return e.commentFailure(kind, msg)
	}
	id := binary.LittleEndian.Uint32(payload[4:8])
	switch id {
	case emrPublicBeginGroupID:
		if e.commentGroupDepth == 0 {
			// The outermost open group is the one reported if the stream ends
			// without closing it; inner groups may still be closed in order.
			e.commentGroupFirst = commentGroupMark{off: e.off, idx: e.idx}
		}
		e.commentGroupDepth++
		return nil
	case emrPublicEndGroupID:
		// §2.3.3.4.2: an ENDGROUP MUST be preceded by its BEGINGROUP; nesting
		// is allowed, so only an empty group stack is a violation.
		if e.commentGroupDepth == 0 {
			return e.commentFailure(ErrInvalidEMF, "EMR_COMMENT_ENDGROUP has no matching EMR_COMMENT_BEGINGROUP")
		}
		e.commentGroupDepth--
		return nil
	case emrPublicMultiFormatsID:
		return e.clipUnsupported(EMR_COMMENT, "EMR_COMMENT_MULTIFORMATS multiple-format image data is not implemented")
	case emrPublicWinMetafileID:
		return e.clipUnsupported(EMR_COMMENT, "EMR_COMMENT_WINDOWS_METAFILE embedded WMF metafile is not implemented")
	default:
		return e.clipUnsupported(EMR_COMMENT, fmt.Sprintf("EMR_COMMENT_PUBLIC type 0x%08X is not implemented", id))
	}
}
