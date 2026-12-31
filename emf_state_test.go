package emf

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
)

func colorAdjustmentBytes(a ColorAdjustment) []byte {
	b := make([]byte, 24)
	for _, f := range []struct {
		at int
		v  uint16
	}{
		{0, a.Size}, {2, a.Values}, {4, a.IlluminantIndex},
		{6, a.RedGamma}, {8, a.GreenGamma}, {10, a.BlueGamma},
		{12, a.ReferenceBlack}, {14, a.ReferenceWhite},
		{16, uint16(a.Contrast)}, {18, uint16(a.Brightness)},
		{20, uint16(a.Colorfulness)}, {22, uint16(a.RedGreenTint)},
	} {
		binary.LittleEndian.PutUint16(b[f.at:], f.v)
	}
	return b
}

func validColorAdjustment() ColorAdjustment {
	return ColorAdjustment{
		Size: 0x0018, Values: CA_NEGATIVE, IlluminantIndex: ILLUMINANT_TUNGSTEN,
		RedGamma: 2500, GreenGamma: 10000, BlueGamma: 65000,
		ReferenceBlack: 0, ReferenceWhite: 10000, Contrast: -100, Brightness: 100,
		Colorfulness: -1, RedGreenTint: 1,
	}
}

func TestSetColorAdjustmentFieldsAndRanges(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	if e.dc.colorAdjustment != (ColorAdjustment{}) {
		t.Fatalf("new DC has adjustment %+v, want unset zero value", e.dc.colorAdjustment)
	}
	a := validColorAdjustment()
	rec := rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(a))
	if len(rec) != 32 {
		t.Fatalf("record size=%d, want 32", len(rec))
	}
	if err := e.playRecord(EMR_SETCOLORADJUSTMENT, rec); err != nil {
		t.Fatal(err)
	}
	if e.dc.colorAdjustment != a {
		t.Fatalf("adjustment=%+v, want %+v", e.dc.colorAdjustment, a)
	}
	if e.dc.colorAdjustment.Size != 0x0018 || e.dc.colorAdjustment.Contrast != -100 {
		t.Fatalf("fields not decoded as signed/unsigned 16-bit: %+v", e.dc.colorAdjustment)
	}

	// SHOULD ranges and unknown Values bits are not rejected or rewritten.
	for _, edges := range []ColorAdjustment{
		{Size: 0x0018, Values: 0, IlluminantIndex: ILLUMINANT_DEVICE_DEFAULT},
		{Size: 0x0018, Values: 0xfffc, IlluminantIndex: 0xffff, RedGamma: 0, GreenGamma: 65535, ReferenceWhite: 0},
		{Size: 0x0018, Values: CA_NEGATIVE | CA_LOG_FILTER, IlluminantIndex: ILLUMINANT_FLUORESCENT, RedGamma: 2499, GreenGamma: 65001, ReferenceBlack: 4001, ReferenceWhite: 5999, Contrast: -32768, Brightness: 32767, Colorfulness: -101, RedGreenTint: 101},
	} {
		if err := e.playRecord(EMR_SETCOLORADJUSTMENT, rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(edges))); err != nil {
			t.Fatalf("valid fixed-size %+v: %v", edges, err)
		}
		if e.dc.colorAdjustment != edges {
			t.Fatalf("got %+v, want preserved %+v", e.dc.colorAdjustment, edges)
		}
	}
	if len(e.Diagnostics()) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", e.Diagnostics())
	}
}

func TestSetColorAdjustmentRejectsWithoutChangingState(t *testing.T) {
	invalidSize := validColorAdjustment()
	invalidSize.Size = 0x0017
	cases := []struct {
		name string
		rec  []byte
		kind error
		msg  string
	}{
		{"invalid record length", rawRec(EMR_SETCOLORADJUSTMENT, append(colorAdjustmentBytes(validColorAdjustment()), 0)), ErrInvalidEMF, "record size"},
		{"invalid object size", rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(invalidSize)), ErrInvalidEMF, "ColorAdjustment size"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			old := validColorAdjustment()
			old.Brightness = 47
			e := playHarness(ParseOptions{Strict: true})
			e.dc.colorAdjustment = old
			err := e.playRecord(EMR_SETCOLORADJUSTMENT, tc.rec)
			if tc.name == "invalid object size" {
				// Exercise the inner handler's own length guard. The public
				// strict pre-scan rejects records below its registered minimum
				// as a framing error before dispatch.
				complete := rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(validColorAdjustment()))
				inner := playHarness(ParseOptions{Strict: true})
				if got := inner.playRecord(EMR_SETCOLORADJUSTMENT, complete[:31]); !errors.Is(got, ErrTruncated) || !strings.Contains(got.Error(), "record truncated") {
					t.Fatalf("inner strict short err=%v, want ErrTruncated", got)
				}
				inner.opts = ParseOptions{UnsupportedPolicy: UnsupportedIgnored}
				if got := inner.playRecord(EMR_SETCOLORADJUSTMENT, complete[:31]); got != nil || len(inner.Diagnostics()) != 1 {
					t.Fatalf("compat inner short err=%v diagnostics=%+v", got, inner.Diagnostics())
				}
				if _, got := Parse(buildEMF(bCat(bU32(EMR_SETCOLORADJUSTMENT), bU32(32), colorAdjustmentBytes(validColorAdjustment())[:23])), nil); !errors.Is(got, ErrInvalidEMF) {
					t.Fatalf("API minimum size err=%v, want ErrInvalidEMF", got)
				}
			}
			if !errors.Is(err, tc.kind) || !strings.Contains(err.Error(), tc.msg) {
				t.Fatalf("err=%v, want %v containing %q", err, tc.kind, tc.msg)
			}
			var pe *ParseError
			if !errors.As(err, &pe) || pe.RecordType != EMR_SETCOLORADJUSTMENT || pe.RecordIndex != 0 || pe.Offset != 0 {
				t.Fatalf("diagnostic location: %+v", pe)
			}
			if e.dc.colorAdjustment != old {
				t.Fatalf("failed set changed adjustment to %+v", e.dc.colorAdjustment)
			}
			if len(e.Diagnostics()) != 0 {
				t.Fatalf("strict mode must not append compat diagnostics: %+v", e.Diagnostics())
			}
		})
	}
	// Raw framing failures are caught before dispatch; keep each scenario explicit.
	for _, tc := range []struct {
		name string
		raw  []byte
		kind error
	}{
		{"extends past end", bCat(bU32(EMR_SETCOLORADJUSTMENT), bU32(40), make([]byte, 24)), ErrTruncated},
		{"not four-byte aligned", bCat(bU32(EMR_SETCOLORADJUSTMENT), bU32(43), make([]byte, 35)), ErrInvalidEMF},
		{"below registered minimum", bCat(bU32(EMR_SETCOLORADJUSTMENT), bU32(28), make([]byte, 20)), ErrInvalidEMF},
	} {
		if _, err := Parse(buildEMF(tc.raw), nil); !errors.Is(err, tc.kind) {
			t.Fatalf("%s framing err=%v, want %v", tc.name, err, tc.kind)
		}
	}

	e := playHarness(ParseOptions{Strict: true})
	for _, rec := range [][]byte{
		rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(invalidSize)),
		rawRec(EMR_SETCOLORADJUSTMENT, append(colorAdjustmentBytes(validColorAdjustment()), 0)),
		rawRec(EMR_SETCOLORADJUSTMENT, nil),
	} {
		if err := e.playRecord(EMR_SETCOLORADJUSTMENT, rec); err == nil {
			t.Fatalf("invalid size accepted at record index %d", e.idx)
		}
		e.idx++
		e.off += int64(len(rec))
	}
	if e.dc.colorAdjustment != (ColorAdjustment{}) {
		t.Fatalf("invalid records installed %+v", e.dc.colorAdjustment)
	}
}

func TestSetColorAdjustmentCompatAndStream(t *testing.T) {
	bad := validColorAdjustment()
	bad.Size = 23
	old := validColorAdjustment()
	old.Brightness = -9
	// scanRecords exposes the one-based record index, with EMR_HEADER as 1.
	recs := [][]byte{
		rawRec(EMR_SETCOLORADJUSTMENT, append(colorAdjustmentBytes(bad), 0)),
		rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(bad)),
		rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(old)),
	}
	for _, strict := range []bool{false, true} {
		var opts ParseOptions
		if strict {
			opts = ParseOptions{Strict: true}
			if _, err := Parse(buildEMF(emfRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(old))), nil); err != nil {
				t.Fatalf("strict structural Parse of well-sized body: %v", err)
			}
			// Well-framed bodies reach Playback. Strict rejects semantically
			// invalid records during Play, while Parse itself is structural.
			for i, r := range recs[:2] {
				if _, err := Parse(buildEMF(r), nil); err != nil {
					t.Fatalf("well-framed fixture %d should reach Playback: %v", i, err)
				}
			}
			// Explicitly unaligned framing is rejected during structural Parse.
			if _, err := Parse(buildEMF(bCat(bU32(EMR_SETCOLORADJUSTMENT), bU32(33), make([]byte, 25))), nil); !errors.Is(err, ErrInvalidEMF) {
				t.Fatalf("explicit unaligned framing err=%v", err)
			}
			// A strict stream failing at any record paints nothing and reports no compat diagnostics.
			for _, r := range recs[:2] {
				dev := &recDevice{}
				e, err := Parse(buildEMF(
					emfRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(1), bU32(BS_SOLID), []byte{255, 0, 0, 0}, bU32(0))),
					emfRec(EMR_SELECTOBJECT, bU32(1)),
					r,
					emfRec(EMR_RECTANGLE, bCat(bI32(0), bI32(0), bI32(1), bI32(1))),
				), dev)
				if err != nil {
					t.Fatal(err)
				}
				if err := e.Play(); !errors.Is(err, ErrInvalidEMF) {
					t.Fatalf("strict invalid stream Play err=%v, want ErrInvalidEMF", err)
				}
				if len(e.Diagnostics()) != 0 || len(dev.rects) != 0 {
					t.Fatalf("strict invalid stream diagnostics=%+v rects=%d", e.Diagnostics(), len(dev.rects))
				}
			}
			dev := &recDevice{}
			e, err := Parse(buildEMF(recs...), dev)
			if err != nil {
				t.Fatal(err)
			}
			if err := e.Play(); !errors.Is(err, ErrInvalidEMF) {
				t.Fatalf("strict Play err=%v, want ErrInvalidEMF", err)
			}
			if len(e.Diagnostics()) != 0 {
				t.Fatalf("strict stream appended diagnostics: %+v", e.Diagnostics())
			}
			continue
		}
		dev := &recDevice{}
		e, err := ParseWithOptions(buildEMF(recs...), dev, opts)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Play(); err != nil {
			t.Fatalf("compat Play: %v", err)
		}
		if got := e.dc.colorAdjustment; got != old {
			t.Fatalf("compat final adjustment=%+v, want %+v", got, old)
		}
		ds := e.Diagnostics()
		if len(ds) != 2 {
			t.Fatalf("compat diagnostics=%+v, want 2 malformed records", ds)
		}
		for i, d := range ds {
			if d.RecordType != EMR_SETCOLORADJUSTMENT || d.RecordIndex != i+2 || d.Message == "" || d.Offset <= 0 {
				t.Fatalf("compat diagnostic[%d]=%+v", i, d)
			}
		}
	}

	// Compat playback continues past the malformed record; the following valid
	// record still updates the DC, and the bad value never replaces old.
	compatDev := &recDevice{}
	compat, err := ParseWithOptions(buildEMF(recs[1], recs[2]), compatDev, ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := compat.Play(); err != nil || compat.dc.colorAdjustment != old {
		t.Fatalf("compat recovery: err=%v adjustment=%+v", err, compat.dc.colorAdjustment)
	}
	if ds := compat.Diagnostics(); len(ds) != 1 || ds[0].RecordIndex != 2 {
		t.Fatalf("compat recovery diagnostics=%+v", ds)
	}

	// A well-sized invalid record and a valid one: a later valid record alone is
	// accepted, and replaces state without diagnostics in strict mode.
	validDev := &recDevice{}
	e, err := Parse(buildEMF(recs[2]), validDev)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Play(); err != nil || e.dc.colorAdjustment != old || len(e.Diagnostics()) != 0 {
		t.Fatalf("strict valid stream: err=%v adjustment=%+v diagnostics=%+v", err, e.dc.colorAdjustment, e.Diagnostics())
	}

	// Compat short handler call: rawRec pads 23 bytes to a 32-byte record,
	// reaching the handler, which diagnoses the non-32-byte record as a whole.
	padShort := rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(validColorAdjustment())[:23])
	if len(padShort) != 32 {
		t.Fatalf("short padded fixture length=%d, want 32", len(padShort))
	}
	// Padded 23-byte body: missing the last tint byte is filled with padding.
	// Its Size and other 16-bit fields are intact, so it is not an error unless
	// extra bytes enlarge the record; verify that here to codify zero-padding.
	shortDev := &recDevice{}
	short, err := ParseWithOptions(buildEMF(padShort, recs[2]), shortDev, ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := short.Play(); err != nil || short.dc.colorAdjustment != old || len(short.Diagnostics()) != 0 {
		t.Fatalf("compat padded short: err=%v adjustment=%+v diagnostics=%+v", err, short.dc.colorAdjustment, short.Diagnostics())
	}
	// Structurally short records are framing errors; compat stops scanning
	// without returning an error and never installs the malformed value.
	rawTooShort := bCat(bU32(EMR_SETCOLORADJUSTMENT), bU32(24), colorAdjustmentBytes(validColorAdjustment())[:16])
	ss, err := ParseWithOptions(buildEMF(rawTooShort), nil, ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := ss.Play(); err != nil || ss.dc.colorAdjustment != (ColorAdjustment{}) || len(ss.Diagnostics()) != 1 || ss.Diagnostics()[0].RecordType != EMR_SETCOLORADJUSTMENT {
		t.Fatalf("compat below-minimum framing: err=%v adjustment=%+v diagnostics=%+v", err, ss.dc.colorAdjustment, ss.Diagnostics())
	}
	// The same framing is fatal in strict mode (pre-scan).
	if _, err := Parse(buildEMF(rawTooShort), nil); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("strict below-minimum framing err=%v, want ErrInvalidEMF", err)
	}
}

func TestSetColorAdjustmentRejectsTrailingBytes(t *testing.T) {
	a := validColorAdjustment()
	body := append(colorAdjustmentBytes(a), 0xaa, 0xbb)
	rec := bCat(bU32(EMR_SETCOLORADJUSTMENT), bU32(40), body)
	old := validColorAdjustment()
	old.Contrast = 71
	e := playHarness(ParseOptions{Strict: true})
	e.dc.colorAdjustment = old
	err := e.playRecord(EMR_SETCOLORADJUSTMENT, rec)
	if !errors.Is(err, ErrInvalidEMF) || e.dc.colorAdjustment != old {
		t.Fatalf("trailing bytes: err=%v adjustment=%+v", err, e.dc.colorAdjustment)
	}
	// The canonical record is exactly 32 bytes; compat diagnoses trailing bytes too.
	canonical := rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(a))
	if len(canonical) != 32 {
		t.Fatalf("canonical len=%d", len(canonical))
	}
	if err := e.playRecord(EMR_SETCOLORADJUSTMENT, canonical); err != nil || e.dc.colorAdjustment != a {
		t.Fatalf("canonical: err=%v adjustment=%+v", err, e.dc.colorAdjustment)
	}
	e.dc.colorAdjustment = old
	e.opts = ParseOptions{UnsupportedPolicy: UnsupportedIgnored}
	if err := e.playRecord(EMR_SETCOLORADJUSTMENT, rec); err != nil || e.dc.colorAdjustment != old {
		t.Fatalf("compat trailing bytes: err=%v adjustment=%+v", err, e.dc.colorAdjustment)
	}
	if ds := e.Diagnostics(); len(ds) != 1 || ds[0].RecordType != EMR_SETCOLORADJUSTMENT {
		t.Fatalf("compat diagnostics=%+v", ds)
	}
}

func TestSetColorAdjustmentSaveRestore(t *testing.T) {
	e := playHarness(ParseOptions{Strict: true})
	set := func(a ColorAdjustment) {
		t.Helper()
		e.idx++
		if err := e.playRecord(EMR_SETCOLORADJUSTMENT, rawRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(a))); err != nil {
			t.Fatal(err)
		}
	}
	first := validColorAdjustment()
	second := first
	second.Contrast = 55
	second.RedGamma = 10000
	third := second
	third.BlueGamma = 33333
	third.Values = CA_LOG_FILTER
	set(first)
	e.dc.saveDC()
	set(second)
	e.dc.saveDC()
	set(third)
	if e.dc.colorAdjustment != third {
		t.Fatalf("after nested sets: %+v", e.dc.colorAdjustment)
	}
	if !e.dc.restoreDC(-1) || e.dc.colorAdjustment != second {
		t.Fatalf("relative restore top: %+v", e.dc.colorAdjustment)
	}
	if !e.dc.restoreDC(0) || e.dc.colorAdjustment != first {
		t.Fatalf("absolute restore outer: %+v", e.dc.colorAdjustment)
	}
	if e.dc.restoreDC(-1) {
		t.Fatal("restored stack entries must be discarded")
	}
	if e.dc.colorAdjustment != first {
		t.Fatalf("failed restore changed value: %+v", e.dc.colorAdjustment)
	}

	// Playback through the EMF records, not just DC helpers.
	save := emfRec(EMR_SAVEDC, nil)
	restore := func(n int32) []byte { return emfRec(EMR_RESTOREDC, bI32(n)) }
	stream := buildEMF(
		emfRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(first)),
		save,
		emfRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(second)),
		restore(-1),
		restore(0), // strict-invalid selector; compat must diagnose without changing state
		restore(-7),
	)
	// Compat playback diagnoses invalid selectors and keeps the already
	// restored state (from -1) for the later invalid restore(0) and restore(-7).
	{
		dev := &recDevice{}
		e, err := ParseWithOptions(stream, dev, ParseOptions{Strict: false})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Play(); err != nil {
			t.Fatalf("compat Play: %v", err)
		}
		if e.dc.colorAdjustment != first {
			t.Fatalf("compat restored adjustment=%+v, want %+v", e.dc.colorAdjustment, first)
		}
		diags := e.Diagnostics()
		if len(diags) != 2 || diags[0].RecordType != EMR_RESTOREDC || diags[1].RecordType != EMR_RESTOREDC {
			t.Fatalf("compat invalid RESTOREDC diagnostics=%+v", diags)
		}
	}
	// Strict playback accepts valid negative relative selectors.
	valid := buildEMF(
		emfRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(first)),
		save,
		emfRec(EMR_SETCOLORADJUSTMENT, colorAdjustmentBytes(second)),
		restore(-1),
	)
	{
		dev := &recDevice{}
		e, err := ParseWithOptions(valid, dev, ParseOptions{Strict: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Play(); err != nil {
			t.Fatalf("strict valid Play: %v", err)
		}
		if e.dc.colorAdjustment != first || len(e.Diagnostics()) != 0 {
			t.Fatalf("strict valid restored=%+v diags=%v", e.dc.colorAdjustment, e.Diagnostics())
		}
	}
	// Strict rejects SavedDC >= 0 as malformed rather than using the legacy
	// internal absolute-index convention of restoreDC.
	for _, n := range []int32{0, 1, math.MinInt32} {
		bad := buildEMF(save, restore(n))
		e, err := ParseWithOptions(bad, &recDevice{}, ParseOptions{Strict: true})
		if err != nil {
			t.Fatalf("parse restore(%d): %v", n, err)
		}
		var pe *ParseError
		if err := e.Play(); !errors.As(err, &pe) || pe.Kind != ErrInvalidEMF {
			t.Fatalf("strict restore(%d) err=%v, want ErrInvalidEMF ParseError", n, err)
		}
		if len(e.dc.stack) != 1 {
			t.Fatalf("rejected restore(%d) mutated stack: %d", n, len(e.dc.stack))
		}
	}
}

func TestExtFloodFillRejectsMalformedAndUnsupportedBackends(t *testing.T) {
	// EMR_EXTFLOODFILL wire order: Start(PointL), Color(ColorRef), FloodFillMode.
	body := func(c []byte, x, y int32, mode uint32) []byte {
		return bCat(bI32(x), bI32(y), c, bU32(mode))
	}
	area := []byte{1, 2, 3, 0}
	e := playHarness(ParseOptions{Strict: true})
	for _, mode := range []uint32{2, 0x100, 0xffffffff} {
		err := e.playRecord(EMR_EXTFLOODFILL, rawRec(EMR_EXTFLOODFILL, body(area, 0, 0, mode)))
		if !errors.Is(err, ErrInvalidEMF) {
			t.Fatalf("mode %#x err=%v", mode, err)
		}
	}
	if err := e.playRecord(EMR_EXTFLOODFILL, rawRec(EMR_EXTFLOODFILL, nil)); !errors.Is(err, ErrTruncated) {
		t.Fatalf("short flood record err=%v", err)
	}
	if len(e.Diagnostics()) != 0 {
		t.Fatalf("strict invalid flood wrote diagnostics: %+v", e.Diagnostics())
	}
	// Raw 23-byte record is short of the registered minimum and rejected during pre-scan.
	rawShort := append(bCat(bU32(EMR_EXTFLOODFILL), bU32(23)), body(area, 0, 0, FLOODFILLSURFACE)[:15]...)
	dev := &recDevice{}
	if _, err := Parse(buildEMF(rawShort), dev); err == nil {
		t.Fatal("strict Parse accepted a truncated EXTFLOODFILL raw record")
	}
	if len(dev.pixels) != 0 {
		t.Fatalf("malformed flood drew pixels: %+v", dev.pixels)
	}

	// Capability checking applies after mode/length validation, even under Ignored.
	valid := rawRec(EMR_EXTFLOODFILL, body(area, 0, 0, FLOODFILLSURFACE))
	for _, tc := range []struct {
		policy          UnsupportedPolicy
		wantUnsupported bool
		diags           int
	}{
		{UnsupportedIgnored, false, 0},
		{UnsupportedWarn, false, 1},
		{UnsupportedFail, true, 0},
	} {
		dev := &recDevice{}
		e := playHarnessWithDevice(ParseOptions{Strict: true, UnsupportedPolicy: tc.policy}, dev)
		err := e.playRecord(EMR_EXTFLOODFILL, valid)
		var ue *UnsupportedError
		if tc.wantUnsupported {
			if !errors.As(err, &ue) || !errors.Is(err, ErrUnsupported) || ue.RecordType != EMR_EXTFLOODFILL {
				t.Fatalf("policy=%d err=%v, want UnsupportedError", tc.policy, err)
			}
		} else if err != nil {
			t.Fatalf("policy=%d err=%v", tc.policy, err)
		}
		ds := e.Diagnostics()
		if len(ds) != tc.diags || (tc.diags == 1 && ds[0].RecordType != EMR_EXTFLOODFILL) {
			t.Fatalf("policy=%d diagnostics=%+v", tc.policy, ds)
		}
		if len(dev.pixels) != 0 {
			t.Fatalf("policy=%d non-raster backend received pixels: %+v", tc.policy, dev.pixels)
		}
		// An invalid mode is a protocol error, never an unsupported-feature result.
		bad := rawRec(EMR_EXTFLOODFILL, body(area, 0, 0, 7))
		if err := e.playRecord(EMR_EXTFLOODFILL, bad); !errors.Is(err, ErrInvalidEMF) {
			t.Fatalf("policy=%d invalid mode err=%v", tc.policy, err)
		}
	}
	// SVG rendering backend: valid flood reaches capability check, invalid mode
	// still takes precedence and writes no SVG drawing output.
	svg := &RenderBackend{}
	er := &EMF{dev: svg, dc: *newDeviceContext(), plus: newPlusState(), opts: ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail}}
	if err := er.playRecord(EMR_EXTFLOODFILL, valid); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("SVG backend flood err=%v", err)
	}
	if err := er.playRecord(EMR_EXTFLOODFILL, rawRec(EMR_EXTFLOODFILL, body(area, 0, 0, 9))); !errors.Is(err, ErrInvalidEMF) {
		t.Fatalf("SVG backend invalid mode err=%v", err)
	}
	if out := svg.Bytes(); len(out) != 0 {
		t.Fatalf("invalid/unsupported flood produced vector output %q", out)
	}
}

func TestExtFloodFillCompatValidation(t *testing.T) {
	e := playHarness(ParseOptions{UnsupportedPolicy: UnsupportedIgnored})
	dev := e.dev.(*recDevice)
	area := []byte{8, 9, 10, 0}
	for i, mode := range []uint32{2, FLOODFILLSURFACE} {
		err := e.playRecord(EMR_EXTFLOODFILL, rawRec(EMR_EXTFLOODFILL, bCat(bI32(0), bI32(0), area, bU32(mode))))
		if err != nil {
			t.Fatalf("compat flood [%d]: %v", i, err)
		}
	}
	if err := e.playRecord(EMR_EXTFLOODFILL, rawRec(EMR_EXTFLOODFILL, nil)); err != nil {
		t.Fatalf("compat short flood: %v", err)
	}
	ds := e.Diagnostics()
	if len(ds) != 2 || ds[0].RecordType != EMR_EXTFLOODFILL || ds[1].RecordType != EMR_EXTFLOODFILL || ds[0].Message == "" || ds[1].Message == "" {
		t.Fatalf("diagnostics=%+v", ds)
	}
	if len(dev.pixels) != 0 {
		t.Fatalf("compat invalid flood drew: %+v", dev.pixels)
	}

	// A whole-stream raster device has real state and zero painting on invalid modes.
	stream := buildEMF(
		emfRec(EMR_CREATEBRUSHINDIRECT, bCat(bU32(1), bU32(BS_SOLID), []byte{0, 0, 255, 0}, bU32(0))),
		emfRec(EMR_SELECTOBJECT, bU32(1)),
		emfRec(EMR_EXTFLOODFILL, bCat(bI32(0), bI32(0), area, bU32(5))),
	)
	for _, strict := range []bool{false, true} {
		dev := NewRasterDevice(4, 4)
		var opts ParseOptions
		if strict {
			opts.Strict = true
		}
		e, err := ParseWithOptions(stream, dev, opts)
		if err != nil {
			t.Fatalf("strict=%v Parse: %v", strict, err)
		}
		err = e.Play()
		if strict && !errors.Is(err, ErrInvalidEMF) {
			t.Fatalf("strict invalid mode Play err=%v", err)
		}
		if !strict && err != nil {
			t.Fatalf("compat invalid mode Play err=%v", err)
		}
		img := dev.Image().(*image.RGBA)
		for y := 0; y < 4; y++ {
			for x := 0; x < 4; x++ {
				if got := img.RGBAAt(x, y); got != (color.RGBA{255, 255, 255, 255}) {
					t.Fatalf("strict=%v invalid mode painted (%d,%d)=%+v", strict, x, y, got)
				}
			}
		}
		if strict && len(e.Diagnostics()) != 0 {
			t.Fatalf("strict diagnostics=%+v", e.Diagnostics())
		}
		if !strict && len(e.Diagnostics()) != 1 {
			t.Fatalf("compat diagnostics=%+v", e.Diagnostics())
		}
	}
}

func playHarnessWithDevice(opts ParseOptions, dev Device) *EMF {
	e := &EMF{
		dev:    dev,
		dc:     *newDeviceContext(),
		plus:   newPlusState(),
		header: EmrHeader{Bounds: RectL{Right: 200, Bottom: 200}},
		opts:   opts,
	}
	return e
}
