package emf

import (
	"errors"
	"fmt"
)

var (
	// ErrNotEMF is returned when the input does not carry an EMF signature.
	ErrNotEMF = errors.New("emf: not an enhanced metafile")
	// ErrInvalidEMF is returned when the EMF header or record stream is malformed.
	ErrInvalidEMF = errors.New("emf: invalid metafile")
	// ErrTruncated is returned when data ends before a declared structure completes.
	ErrTruncated = errors.New("emf: truncated data")
	// ErrResourceLimit is returned when a declared count or size exceeds Limits.
	ErrResourceLimit = errors.New("emf: resource limit exceeded")
	// ErrUnsupported is matched by UnsupportedError.
	ErrUnsupported = errors.New("emf: unsupported feature")
)

// ParseError describes a structural problem at a specific file offset.
type ParseError struct {
	Offset      int64
	RecordIndex int
	RecordType  uint32
	Msg         string
	Kind        error
}

func (e *ParseError) Error() string {
	loc := fmt.Sprintf("offset %d", e.Offset)
	if e.RecordIndex > 0 || e.RecordType != 0 {
		loc = fmt.Sprintf("%s (record #%d, type %d)", loc, e.RecordIndex, e.RecordType)
	}
	if e.Msg != "" {
		return fmt.Sprintf("emf: %s at %s: %s", e.Kind, loc, e.Msg)
	}
	return fmt.Sprintf("emf: %s at %s", e.Kind, loc)
}

// Unwrap exposes the sentinel error for errors.Is.
func (e *ParseError) Unwrap() error { return e.Kind }

// UnsupportedError reports a record or feature that has no semantic handler.
type UnsupportedError struct {
	Feature     string
	Offset      int64
	RecordIndex int
	RecordType  uint32
}

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("emf: unsupported %s at offset %d (record #%d, type %d)",
		e.Feature, e.Offset, e.RecordIndex, e.RecordType)
}

// Unwrap exposes ErrUnsupported for errors.Is.
func (e *UnsupportedError) Unwrap() error { return ErrUnsupported }

func malformed(kind error, off int64, idx int, typ uint32, msg string) *ParseError {
	return &ParseError{Offset: off, RecordIndex: idx, RecordType: typ, Msg: msg, Kind: kind}
}
