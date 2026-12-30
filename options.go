package emf

// UnsupportedPolicy selects the behavior for records without full semantics.
type UnsupportedPolicy int

const (
	// UnsupportedIgnored silently skips unsupported records.
	UnsupportedIgnored UnsupportedPolicy = iota
	// UnsupportedWarn records a Diagnostic but keeps playing.
	UnsupportedWarn
	// UnsupportedFail aborts playback with an UnsupportedError.
	UnsupportedFail
)

// Limits bounds resource usage during parsing and playback. Zero values pick
// the corresponding DefaultLimits value.
type Limits struct {
	MaxRecords        int
	MaxRecordBytes    int
	MaxObjects        int
	MaxPoints         int
	MaxPathPoints     int
	MaxRegionRects    int
	MaxImagePixels    int64
	MaxImageBytes     int
	MaxStringLen      int
	MaxDescriptionLen int
	MaxEMFPlusRecords int
	MaxEMFPlusObjects int
}

// DefaultLimits returns conservative safety limits for untrusted input.
func DefaultLimits() Limits {
	return Limits{
		MaxRecords:        1 << 20,
		MaxRecordBytes:    64 << 20,
		MaxObjects:        1 << 16,
		MaxPoints:         1 << 20,
		MaxPathPoints:     1 << 20,
		MaxRegionRects:    1 << 16,
		MaxImagePixels:    64 << 20,
		MaxImageBytes:     64 << 20,
		MaxStringLen:      1 << 20,
		MaxDescriptionLen: 1 << 16,
		MaxEMFPlusRecords: 1 << 20,
		MaxEMFPlusObjects: 1 << 16,
	}
}

func (l Limits) normalized() Limits {
	d := DefaultLimits()
	if l.MaxRecords <= 0 {
		l.MaxRecords = d.MaxRecords
	}
	if l.MaxRecordBytes <= 0 {
		l.MaxRecordBytes = d.MaxRecordBytes
	}
	if l.MaxObjects <= 0 {
		l.MaxObjects = d.MaxObjects
	}
	if l.MaxPoints <= 0 {
		l.MaxPoints = d.MaxPoints
	}
	if l.MaxPathPoints <= 0 {
		l.MaxPathPoints = d.MaxPathPoints
	}
	if l.MaxRegionRects <= 0 {
		l.MaxRegionRects = d.MaxRegionRects
	}
	if l.MaxImagePixels <= 0 {
		l.MaxImagePixels = d.MaxImagePixels
	}
	if l.MaxImageBytes <= 0 {
		l.MaxImageBytes = d.MaxImageBytes
	}
	if l.MaxStringLen <= 0 {
		l.MaxStringLen = d.MaxStringLen
	}
	if l.MaxDescriptionLen <= 0 {
		l.MaxDescriptionLen = d.MaxDescriptionLen
	}
	if l.MaxEMFPlusRecords <= 0 {
		l.MaxEMFPlusRecords = d.MaxEMFPlusRecords
	}
	if l.MaxEMFPlusObjects <= 0 {
		l.MaxEMFPlusObjects = d.MaxEMFPlusObjects
	}
	return l
}

// ParseOptions controls parsing strictness and resource limits.
type ParseOptions struct {
	Limits            Limits
	Strict            bool
	AllowTrailing     bool
	UnsupportedPolicy UnsupportedPolicy
}

// DefaultParseOptions enables strict structural validation and warnings for
// unsupported records.
func DefaultParseOptions() ParseOptions {
	return ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedWarn}
}

// Diagnostic reports a non-fatal playback or validation finding.
type Diagnostic struct {
	Offset      int64
	RecordIndex int
	RecordType  uint32
	Message     string
}

// Summary describes the EMF header without playing the metafile.
type Summary struct {
	Bounds          RectL
	Frame           RectL
	Signature       uint32
	Version         uint32
	Bytes           uint32
	Records         uint32
	Handles         uint16
	DeviceSize      SizeL
	MillimeterSize  SizeL
	MicrometerSize  SizeL
	Description     string
	PixelFormatSize uint32
	OpenGL          bool
	HasEMFPlus      bool
}

// RecordInfo identifies a single EMF record in the stream.
type RecordInfo struct {
	Index  int
	Offset int64
	Type   uint32
	Size   int
	Name   string
}
