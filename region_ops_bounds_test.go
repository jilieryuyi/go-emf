package emf

import (
	"encoding/binary"
	"errors"
	"image/color"
	"math"
	"strings"
	"testing"
)

// regionStreamPosition returns the wire offset and one-based record index of
// recs[pos]. pos excludes the 88-byte EMR_HEADER, which is record #1.
func regionStreamPosition(recs [][]byte, pos int) (int64, int) {
	off := int64(88)
	for i := 0; i < pos; i++ {
		off += int64(len(recs[i]))
	}
	return off, pos + 2
}

func regionNeedBoundsParseError(t *testing.T, err error, off int64, idx int, typ uint32, fragment string) {
	t.Helper()
	regionNeedParseError(t, err, ErrInvalidEMF, off, idx, typ)
	var pe *ParseError
	errors.As(err, &pe)
	if !strings.Contains(pe.Msg, fragment) {
		t.Fatalf("ParseError message=%q, want fragment %q", pe.Msg, fragment)
	}
}

// regionHarnessInit mirrors the reusable-playback bookkeeping performed by
// Play before the first record. The device is already attached to e by
// regionHarness; this only resets per-play DC/Plus state and render target.
func regionHarnessInit(t *testing.T, dev *RasterDevice, e *EMF) {
	t.Helper()
	e.dev = dev
	e.dc = *newDeviceContext()
	e.plus = newPlusState()
	dev.beginPlayback(e)
}

// regionRejectOp drives one region record on a real Raster through Play's
// dispatch path while keeping the surrounding harness explicitly controlled.
func regionRejectOp(t *testing.T, dev *RasterDevice, e *EMF, typ uint32, bounds RectL, ih uint32, w, h int32, payload []byte) error {
	t.Helper()
	e.dev = dev
	return e.playRecord(typ, regionRecord(typ, bounds, ih, w, h, payload))
}

// GDI records the region Bounds in device space after mapping and clipping, so
// a positive-area Bounds that does not enclose the logical RegionData is
// accepted and the whole source is drawn. Only degenerate Bounds on a
// non-empty source is rejected.
func TestRegionBoundsRejectsDegenerateEnclosure(t *testing.T) {
	source := []RectL{{1, 2, 5, 4}, {6, -1, 9, 3}}
	tight := RectL{1, -1, 9, 4}
	data := encodeTestRegion(source)
	ink := color.RGBA{R: 91, G: 37, B: 211, A: 255}
	degenerate := []struct {
		name string
		b    RectL
	}{
		{"all zero", RectL{}},
		{"zero width", RectL{tight.Left, tight.Top, tight.Left, tight.Bottom}},
		{"zero height", RectL{tight.Left, tight.Top, tight.Right, tight.Top}},
		{"inverted both axes", RectL{tight.Right, tight.Bottom, tight.Left, tight.Top}},
		{"inverted x only", RectL{tight.Right, tight.Top, tight.Left, tight.Bottom}},
		{"inverted y only", RectL{tight.Left, tight.Bottom, tight.Right, tight.Top}},
	}
	nonEnclosing := []struct {
		name string
		b    RectL
	}{
		{"left past most negative source x", RectL{2, -1, 9, 4}},
		{"right before largest source x", RectL{1, -1, 8, 4}},
		{"top below smallest source y", RectL{1, 0, 9, 4}},
		{"bottom above largest source y", RectL{1, -1, 9, 3}},
		{"GDI inclusive edges short by one on right and bottom", RectL{1, -1, 8, 3}},
		{"device-space envelope unrelated to logical source", RectL{-30, -10, 40, 12}},
	}
	for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
		widths := map[uint32][2]int32{EMR_FILLRGN: {0, 0}, EMR_FRAMERGN: {1, -2}, EMR_INVERTRGN: {0, 0}, EMR_PAINTRGN: {0, 0}}
		w, h := widths[typ][0], widths[typ][1]
		for _, bc := range degenerate {
			for _, strict := range []bool{true, false} {
				t.Run(RecordName(typ)+"/"+bc.name+map[bool]string{true: "/strict", false: "/lenient"}[strict], func(t *testing.T) {
					dev, e, img := regionHarness(t, 14, 12, 1)
					regionOracleCanvas(img)
					want := crdSnapshot(img)
					e.opts.Strict = strict
					e.opts.UnsupportedPolicy = UnsupportedFail
					if err := e.playRecord(EMR_CREATEBRUSHINDIRECT, regionCreateBrushWire(31, BS_SOLID, ink.R, ink.G, ink.B)); err != nil {
						t.Fatal(err)
					}
					ih := uint32(31)
					if typ == EMR_PAINTRGN {
						if err := e.playRecord(EMR_SELECTOBJECT, crdSelect(31)); err != nil {
							t.Fatal(err)
						}
					}
					before := e.dc.clone()
					e.off, e.idx = 4321, 17
					err := regionRejectOp(t, dev, e, typ, bc.b, ih, w, h, data)
					if strict {
						regionNeedBoundsParseError(t, err, e.off, e.idx, typ, "Bounds")
						if len(e.Diagnostics()) != 0 {
							t.Fatal("strict bounds failure emitted diagnostics")
						}
					} else {
						if err != nil {
							t.Fatalf("lenient bounds failure returned %v", err)
						}
						regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, typ}})
						if !strings.Contains(e.Diagnostics()[0].Message, "Bounds") {
							t.Fatalf("diagnostic %q does not describe Bounds", e.Diagnostics()[0].Message)
						}
					}
					if !regionDCEqual(e.dc, before) {
						t.Fatalf("bad Bounds modified DC or object table")
					}
					crdCheck(t, "bad Bounds", img, want)
				})
			}
		}
		for _, bc := range nonEnclosing {
			for _, strict := range []bool{true, false} {
				t.Run(RecordName(typ)+"/"+bc.name+map[bool]string{true: "/strict", false: "/lenient"}[strict], func(t *testing.T) {
					dev, e, img := regionHarness(t, 14, 12, 1)
					regionOracleCanvas(img)
					want := crdSnapshot(img)
					e.opts.Strict = strict
					e.opts.UnsupportedPolicy = UnsupportedFail
					if err := e.playRecord(EMR_CREATEBRUSHINDIRECT, regionCreateBrushWire(31, BS_SOLID, ink.R, ink.G, ink.B)); err != nil {
						t.Fatal(err)
					}
					ih := uint32(31)
					if typ == EMR_PAINTRGN {
						if err := e.playRecord(EMR_SELECTOBJECT, crdSelect(31)); err != nil {
							t.Fatal(err)
						}
					}
					before := e.dc.clone()
					e.off, e.idx = 4321, 17
					if err := regionRejectOp(t, dev, e, typ, bc.b, ih, w, h, data); err != nil {
						t.Fatalf("%s with positive-area non-enclosing Bounds: %v", RecordName(typ), err)
					}
					if len(e.Diagnostics()) != 0 {
						t.Fatalf("accepted Bounds emitted diagnostics: %+v", e.Diagnostics())
					}
					if !regionDCEqual(e.dc, before) {
						t.Fatalf("%s changed DC state", RecordName(typ))
					}
					st := regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: regionSolidBrush(ink), ink: true, rop: R2_COPYPEN}
					switch typ {
					case EMR_FRAMERGN:
						st.frame, st.cx, st.cy = true, int64(w), int64(-h)
					case EMR_INVERTRGN:
						st.invert, st.ink = true, false
					}
					regionOracleApply(want, source, st)
					// Bounds never crops or shifts the source, even when GDI wrote
					// it from a mapped or clipped device-space envelope.
					crdCheck(t, "non-enclosing positive-area Bounds draws the whole source", img, want)
				})
			}
		}
	}
}

func TestRegionBoundsPriorityAndWireRecovery(t *testing.T) {
	source := []RectL{{1, 2, 5, 4}, {6, -1, 9, 3}}
	data := encodeTestRegion(source)
	// A zero-area Bounds is rejected for a non-empty source; unlike a merely
	// non-enclosing one it cannot be a GDI inclusive device-space box.
	badBounds := RectL{2, 0, 2, 3}
	validLoose := RectL{0, -2, 10, 5}
	ink := color.RGBA{R: 63, G: 181, B: 119, A: 255}
	inkSolid := regionSolidBrush(ink)
	shear := XForm{M11: 1, M22: 1, M21: 1}
	wideRing := []RectL{{0, 0, 8, 1}, {0, 1, 1, 7}, {7, 1, 8, 7}, {0, 7, 8, 8}}

	t.Run("payload errors and budgets precede degenerate bounds", func(t *testing.T) {
		badPayload := append([]byte(nil), data...)
		binary.LittleEndian.PutUint32(badPayload[4:], 2)
		const diagonalCount = 4097
		diagonal := make([]RectL, diagonalCount)
		for i := range diagonal {
			at := int32(i * 3)
			diagonal[i] = RectL{at, at, at + 1, at + 1}
		}
		separable := encodeTestRegion(diagonal)
		for _, strict := range []bool{true, false} {
			for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
				for _, tc := range []struct {
					name     string
					payload  []byte
					limits   Limits
					wantKind error
					fragment string
				}{
					{"malformed RegionData", badPayload, Limits{}, ErrInvalidEMF, "invalid RegionData"},
					{"raw region budget", data, Limits{MaxRegionRects: 1}, ErrResourceLimit, "region geometry exceeds"},
					{"canonical grid budget", separable, Limits{MaxRegionRects: diagonalCount + 1}, ErrResourceLimit, "region geometry exceeds"},
					{"malformed with generous budget", badPayload, Limits{MaxRegionRects: 1 << 30}, ErrInvalidEMF, "invalid RegionData"},
				} {
					t.Run(RecordName(typ)+"/"+tc.name+"/"+map[bool]string{true: "strict", false: "lenient"}[strict], func(t *testing.T) {
						// For the diagonal shape these Bounds are a far tighter record
						// envelope than the source needs, while its canonical grid is
						// exhausted before the record Bounds can be checked.
						badBounds := RectL{2, 0, 2, 3}
						dev, e, img := regionHarness(t, 12, 10, 1)
						regionOracleCanvas(img)
						want := crdSnapshot(img)
						e.opts.Strict = strict
						e.opts.UnsupportedPolicy = UnsupportedIgnored
						e.opts.Limits = tc.limits
						e.dc.objects[7] = &brushObj{}
						before := e.dc.clone()
						e.off, e.idx = 901, 23
						err := regionRejectOp(t, dev, e, typ, badBounds, stockObjectFlag|4, 1, 1, tc.payload)
						if strict {
							var pe *ParseError
							if !errors.As(err, &pe) || !errors.Is(err, tc.wantKind) || pe.Offset != e.off || pe.RecordIndex != e.idx || pe.RecordType != typ || !strings.Contains(pe.Msg, tc.fragment) || strings.Contains(pe.Msg, "Bounds") {
								t.Fatalf("err=%#v, want %v with %q before Bounds", err, tc.wantKind, tc.fragment)
							}
							if len(e.Diagnostics()) != 0 {
								t.Fatal("strict error emitted diagnostics")
							}
						} else {
							if err != nil {
								t.Fatalf("lenient error: %v", err)
							}
							regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, typ}})
							if strings.Contains(e.Diagnostics()[0].Message, "Bounds") || !strings.Contains(e.Diagnostics()[0].Message, tc.fragment) {
								t.Fatalf("diagnostic %q does not report %q before Bounds", e.Diagnostics()[0].Message, tc.fragment)
							}
						}
						if !regionDCEqual(e.dc, before) {
							t.Fatal("rejected operation changed DC")
						}
						crdCheck(t, "payload and budget priority", img, want)
					})
				}
			}
		}
	})

	t.Run("bad bounds outrank downstream errors before the Raster hook", func(t *testing.T) {
		// Deliberately attach a region drawing capability to a non-Raster
		// backend so the envelope rejection is observed before capability
		// dispatch and before any optional drawing hook can run.
		cases := []struct {
			name     string
			typ      uint32
			ih       uint32
			w, h     int32
			payload  []byte
			limits   Limits
			policies []UnsupportedPolicy
			setup    func(t *testing.T, e *EMF)
		}{
			{"fill unknown brush", EMR_FILLRGN, 99, 0, 0, data, Limits{}, []UnsupportedPolicy{UnsupportedFail}, nil},
			{"frame unknown brush", EMR_FRAMERGN, 99, 1, 1, data, Limits{}, []UnsupportedPolicy{UnsupportedFail}, nil},
			{"frame MinInt32 width", EMR_FRAMERGN, stockObjectFlag | 4, math.MinInt32, 1, data, Limits{}, []UnsupportedPolicy{UnsupportedFail}, nil},
			{"frame MinInt32 height", EMR_FRAMERGN, stockObjectFlag | 4, 1, math.MinInt32, data, Limits{}, []UnsupportedPolicy{UnsupportedFail}, nil},
			{"paint nil current brush", EMR_PAINTRGN, 0, 0, 0, data, Limits{}, []UnsupportedPolicy{UnsupportedFail}, func(_ *testing.T, e *EMF) { e.dc.brush = nil }},
			{"unsupported mapping all policies", EMR_FILLRGN, stockObjectFlag | 4, 0, 0, data, Limits{}, []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored}, func(t *testing.T, e *EMF) {
				if err := e.playRecord(EMR_SETWORLDTRANSFORM, crdSetWorld(shear)); err != nil {
					t.Fatalf("set world: %v", err)
				}
				// Integer translation keeps the mapping Raster-supported while
				// Bounds stays the invalid zero-area box from this subtest.
				if err := e.playRecord(EMR_SETVIEWPORTEXTEX, crdViewExt(1, 1)); err != nil {
					t.Fatalf("set viewport ext: %v", err)
				}
				if err := e.playRecord(EMR_SETVIEWPORTORGEX, crdViewOrg(1, 1)); err != nil {
					t.Fatalf("set viewport org: %v", err)
				}
			}},
			// With a real cap these records would hit the raw or framed
			// budget, an unknown brush or a non-Raster capability first.
			{"frame geometry exhausts region budget", EMR_FRAMERGN, stockObjectFlag | 4, 1, 1, encodeTestRegion(wideRing), Limits{MaxRegionRects: 2}, []UnsupportedPolicy{UnsupportedFail}, nil},
			{"frame with not yet resolved handle", EMR_FRAMERGN, 99, 1, 1, data, Limits{MaxRegionRects: 1}, []UnsupportedPolicy{UnsupportedFail}, nil},
		}
		for _, tc := range cases {
			for _, policy := range tc.policies {
				for _, strict := range []bool{true, false} {
					name := tc.name + "/" + map[UnsupportedPolicy]string{UnsupportedFail: "Fail", UnsupportedWarn: "Warn", UnsupportedIgnored: "Ignored"}[policy] + map[bool]string{true: "/strict", false: "/lenient"}[strict]
					t.Run(name, func(t *testing.T) {
						_, e, _ := regionHarness(t, 12, 10, 1)
						if tc.setup != nil {
							tc.setup(t, e)
						}
						dev := &regionSpyDevice{}
						e.dev = dev
						e.opts.Strict = strict
						e.opts.UnsupportedPolicy = policy
						e.dc.objects[7] = &brushObj{}
						before := e.dc.clone()
						e.off, e.idx = 404, 19
						err := e.playRecord(tc.typ, regionRecord(tc.typ, badBounds, tc.ih, tc.w, tc.h, tc.payload))
						if strict {
							regionNeedBoundsParseError(t, err, e.off, e.idx, tc.typ, "Bounds")
							if len(e.Diagnostics()) != 0 {
								t.Fatal("strict bounds failure emitted diagnostics")
							}
						} else {
							if err != nil {
								t.Fatalf("lenient bounds failure returned %v", err)
							}
							regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, tc.typ}})
							if !strings.Contains(e.Diagnostics()[0].Message, "Bounds") {
								t.Fatalf("diagnostic %q does not describe Bounds", e.Diagnostics()[0].Message)
							}
						}
						if !regionDCEqual(e.dc, before) {
							t.Fatal("bad bounds modified DC")
						}
						if dev.drawCalls != 0 || dev.sawInk {
							t.Fatalf("bad bounds reached drawing hook: calls=%d ink=%v", dev.drawCalls, dev.sawInk)
						}
					})
				}
			}
		}
	})

	t.Run("legal loose bounds preserve downstream failures", func(t *testing.T) {
		preserve := func(t *testing.T, backends []string, typ uint32, setup func(t *testing.T, e *EMF)) {
			t.Helper()
			for _, strict := range []bool{true, false} {
				for _, backend := range backends {
					t.Run(RecordName(typ)+"/"+backend+"/"+map[bool]string{true: "strict", false: "lenient"}[strict], func(t *testing.T) {
						_, e, img := regionHarness(t, 12, 10, 1)
						regionOracleCanvas(img)
						if setup != nil {
							setup(t, e)
						}
						var spy *regionSpyDevice
						if backend == "spy" {
							spy = &regionSpyDevice{}
							e.dev = spy
						}
						e.opts.Strict = strict
						e.opts.UnsupportedPolicy = UnsupportedFail
						before := e.dc.clone()
						want := crdSnapshot(img)
						e.off, e.idx = 709, 13
						err := e.playRecord(typ, regionRecord(typ, validLoose, 99, 1, 1, data))
						if strict {
							regionNeedBoundsParseError(t, err, e.off, e.idx, typ, "brush")
							if len(e.Diagnostics()) != 0 {
								t.Fatal("strict brush error emitted diagnostics")
							}
						} else {
							if err != nil {
								t.Fatalf("lenient brush error: %v", err)
							}
							regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, typ}})
							if !strings.Contains(e.Diagnostics()[0].Message, "brush") {
								t.Fatalf("diagnostic %q does not report brush", e.Diagnostics()[0].Message)
							}
						}
						if !regionDCEqual(e.dc, before) {
							t.Fatal("brush failure changed DC")
						}
						if spy != nil && (spy.drawCalls != 0 || spy.sawInk) {
							t.Fatalf("invalid brush reached drawing hook: calls=%d ink=%v", spy.drawCalls, spy.sawInk)
						}
						crdCheck(t, "unknown brush is atomic", img, want)
					})
				}
			}
		}
		for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN} {
			preserve(t, []string{"spy", "raster"}, typ, nil)
		}

		for _, strict := range []bool{true, false} {
			for _, backend := range []string{"spy", "raster"} {
				for _, tc := range []struct {
					name string
					w, h int32
				}{
					{"MinInt32 width", math.MinInt32, 2},
					{"MinInt32 height", -3, math.MinInt32},
					{"both MinInt32", math.MinInt32, math.MinInt32},
				} {
					t.Run("frame "+tc.name+"/"+backend+"/"+map[bool]string{true: "strict", false: "lenient"}[strict], func(t *testing.T) {
						_, e, img := regionHarness(t, 12, 10, 1)
						regionOracleCanvas(img)
						var spy *regionSpyDevice
						if backend == "spy" {
							spy = &regionSpyDevice{}
							e.dev = spy
						}
						e.opts.Strict = strict
						e.opts.UnsupportedPolicy = UnsupportedFail
						before := e.dc.clone()
						want := crdSnapshot(img)
						e.off, e.idx = 811, 29
						err := e.playRecord(EMR_FRAMERGN, regionRecord(EMR_FRAMERGN, validLoose, stockObjectFlag|4, tc.w, tc.h, data))
						if strict {
							regionNeedBoundsParseError(t, err, e.off, e.idx, EMR_FRAMERGN, "thickness")
							if len(e.Diagnostics()) != 0 {
								t.Fatal("strict thickness error emitted diagnostics")
							}
						} else {
							if err != nil {
								t.Fatalf("lenient thickness error: %v", err)
							}
							regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, EMR_FRAMERGN}})
							if !strings.Contains(e.Diagnostics()[0].Message, "thickness") {
								t.Fatalf("diagnostic %q does not report thickness", e.Diagnostics()[0].Message)
							}
						}
						if !regionDCEqual(e.dc, before) {
							t.Fatal("thickness failure changed DC")
						}
						if spy != nil && (spy.drawCalls != 0 || spy.sawInk) {
							t.Fatalf("unrepresentable thickness reached drawing hook: calls=%d ink=%v", spy.drawCalls, spy.sawInk)
						}
						crdCheck(t, "unrepresentable thickness is atomic", img, want)
					})
				}
			}
		}

		for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
			for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
				for _, strict := range []bool{true, false} {
					for _, backend := range []string{"spy", "raster"} {
						name := RecordName(typ) + "/" + map[UnsupportedPolicy]string{UnsupportedFail: "Fail", UnsupportedWarn: "Warn", UnsupportedIgnored: "Ignored"}[policy] + "/" + map[bool]string{true: "strict", false: "lenient"}[strict] + "/" + backend
						t.Run("unsupported mapping/"+name, func(t *testing.T) {
							_, e, img := regionHarness(t, 12, 10, 1)
							regionOracleCanvas(img)
							if err := e.playRecord(EMR_SETWORLDTRANSFORM, crdSetWorld(shear)); err != nil {
								t.Fatalf("set world: %v", err)
							}
							ih := uint32(stockObjectFlag | 4)
							if typ == EMR_PAINTRGN {
								if err := e.playRecord(EMR_CREATEBRUSHINDIRECT, regionCreateBrushWire(41, BS_SOLID, ink.R, ink.G, ink.B)); err != nil {
									t.Fatal(err)
								}
								if err := e.playRecord(EMR_SELECTOBJECT, crdSelect(41)); err != nil {
									t.Fatal(err)
								}
								ih = 0
							}
							var spy *regionSpyDevice
							if backend == "spy" {
								spy = &regionSpyDevice{}
								e.dev = spy
							}
							e.opts.Strict = strict
							e.opts.UnsupportedPolicy = policy
							before := e.dc.clone()
							want := crdSnapshot(img)
							e.off, e.idx = 709, 13
							w, h := int32(1), int32(1)
							if typ != EMR_FRAMERGN {
								w, h = 0, 0
							}
							err := e.playRecord(typ, regionRecord(typ, validLoose, ih, w, h, data))
							switch policy {
							case UnsupportedFail:
								regionNeedUnsupported(t, err, e.off, e.idx, typ)
								if len(e.Diagnostics()) != 0 {
									t.Fatalf("Fail emitted diagnostics: %+v", e.Diagnostics())
								}
							case UnsupportedWarn:
								if err != nil {
									t.Fatalf("Warn returned %v", err)
								}
								regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, typ}})
							case UnsupportedIgnored:
								if err != nil {
									t.Fatalf("Ignored returned %v", err)
								}
								if len(e.Diagnostics()) != 0 {
									t.Fatalf("Ignored emitted diagnostics: %+v", e.Diagnostics())
								}
							}
							if !regionDCEqual(e.dc, before) {
								t.Fatal("unsupported mapping changed DC")
							}
							if spy != nil && (spy.drawCalls != 0 || spy.sawInk) {
								t.Fatalf("unsupported mapping reached drawing hook: calls=%d ink=%v", spy.drawCalls, spy.sawInk)
							}
							crdCheck(t, "unsupported mapping is atomic", img, want)
						})
					}
				}
			}
		}

		for _, strict := range []bool{true, false} {
			for _, backend := range []string{"spy", "raster"} {
				t.Run("PAINT with nil current brush is an inkless no-op/"+backend+"/"+map[bool]string{true: "strict", false: "lenient"}[strict], func(t *testing.T) {
					dev, e, img := regionHarness(t, 12, 10, 1)
					regionOracleCanvas(img)
					var spy *regionSpyDevice
					if backend == "spy" {
						spy = &regionSpyDevice{}
						dev = nil
					} else {
						e.dev = dev
					}
					if spy != nil {
						e.dev = spy
					}
					e.dc.brush = nil
					e.opts.Strict = strict
					e.opts.UnsupportedPolicy = UnsupportedFail
					before := e.dc.clone()
					want := crdSnapshot(img)
					e.off, e.idx = 709, 13
					if err := e.playRecord(EMR_PAINTRGN, regionRecord(EMR_PAINTRGN, validLoose, 0, 0, 0, data)); err != nil {
						t.Fatalf("PAINT with nil current brush and legal loose bounds: %v", err)
					}
					if len(e.Diagnostics()) != 0 {
						t.Fatalf("nil current brush emitted diagnostics: %+v", e.Diagnostics())
					}
					if !regionDCEqual(e.dc, before) {
						t.Fatal("nil-brush PAINT changed DC")
					}
					if spy != nil && (spy.drawCalls != 1 || spy.sawInk) {
						t.Fatalf("nil-brush PAINT hook calls=%d ink=%v, want one inkless call", spy.drawCalls, spy.sawInk)
					}
					crdCheck(t, "nil-brush PAINT leaves pixels untouched", img, want)
				})

				t.Run("stock NULL brush remains inkless/"+backend+"/"+map[bool]string{true: "strict", false: "lenient"}[strict], func(t *testing.T) {
					dev, e, img := regionHarness(t, 12, 10, 1)
					regionOracleCanvas(img)
					var spy *regionSpyDevice
					if backend == "spy" {
						spy = &regionSpyDevice{}
						dev = nil
					} else {
						e.dev = dev
					}
					if spy != nil {
						e.dev = spy
					}
					e.opts.Strict = strict
					e.opts.UnsupportedPolicy = UnsupportedFail
					before := e.dc.clone()
					want := crdSnapshot(img)
					e.off, e.idx = 709, 13
					for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN} {
						w, h := int32(0), int32(0)
						if typ == EMR_FRAMERGN {
							w, h = -3, 2
						}
						if err := e.playRecord(typ, regionRecord(typ, validLoose, stockObjectFlag|5, w, h, data)); err != nil {
							t.Fatalf("%s with NULL stock brush and legal loose bounds: %v", RecordName(typ), err)
						}
						if len(e.Diagnostics()) != 0 {
							t.Fatalf("%s NULL brush emitted diagnostics: %+v", RecordName(typ), e.Diagnostics())
						}
						if !regionDCEqual(e.dc, before) {
							t.Fatalf("%s NULL brush changed DC", RecordName(typ))
						}
					}
					if spy != nil && (spy.drawCalls != 2 || spy.sawInk) {
						t.Fatalf("NULL brush hook calls=%d ink=%v, want two inkless calls", spy.drawCalls, spy.sawInk)
					}
					crdCheck(t, "NULL stock brush leaves pixels untouched", img, want)
				})
			}
		}

		t.Run("empty RASTER-like source still checks mapping", func(t *testing.T) {
			empty := encodeTestRegion(nil)
			for _, policy := range []UnsupportedPolicy{UnsupportedFail, UnsupportedWarn, UnsupportedIgnored} {
				for _, strict := range []bool{true, false} {
					t.Run(map[UnsupportedPolicy]string{UnsupportedFail: "Fail", UnsupportedWarn: "Warn", UnsupportedIgnored: "Ignored"}[policy]+"/"+map[bool]string{true: "strict", false: "lenient"}[strict], func(t *testing.T) {
						_, e, img := regionHarness(t, 10, 8, 1)
						regionOracleCanvas(img)
						if err := e.playRecord(EMR_SETWORLDTRANSFORM, crdSetWorld(shear)); err != nil {
							t.Fatalf("set world: %v", err)
						}
						e.opts.Strict = strict
						e.opts.UnsupportedPolicy = policy
						want := crdSnapshot(img)
						before := e.dc.clone()
						e.off, e.idx = 314, 11
						err := e.playRecord(EMR_FILLRGN, regionRecord(EMR_FILLRGN, RectL{4, 4, -4, -4}, stockObjectFlag|5, 0, 0, empty))
						switch policy {
						case UnsupportedFail:
							regionNeedUnsupported(t, err, e.off, e.idx, EMR_FILLRGN)
							if len(e.Diagnostics()) != 0 {
								t.Fatalf("Fail emitted diagnostics: %+v", e.Diagnostics())
							}
						case UnsupportedWarn:
							if err != nil {
								t.Fatalf("Warn returned %v", err)
							}
							regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, EMR_FILLRGN}})
						case UnsupportedIgnored:
							if err != nil {
								t.Fatalf("Ignored returned %v", err)
							}
							if len(e.Diagnostics()) != 0 {
								t.Fatal("Ignored emitted diagnostics")
							}
						}
						if !regionDCEqual(e.dc, before) {
							t.Fatal("unsupported empty-source mapping changed DC")
						}
						crdCheck(t, "empty source with unsupported mapping stays atomic", img, want)
					})
				}
			}
		})

		t.Run("supported loose bounds still draw exactly once", func(t *testing.T) {
			for _, backend := range []string{"spy", "raster"} {
				for _, strict := range []bool{true, false} {
					t.Run(backend+"/"+map[bool]string{true: "strict", false: "lenient"}[strict], func(t *testing.T) {
						dev, e, img := regionHarness(t, 12, 10, 1)
						regionOracleCanvas(img)
						var spy *regionSpyDevice
						if backend == "spy" {
							dev = nil
							spy = &regionSpyDevice{}
							e.dev = spy
						}
						if err := e.playRecord(EMR_CREATEBRUSHINDIRECT, regionCreateBrushWire(41, BS_SOLID, ink.R, ink.G, ink.B)); err != nil {
							t.Fatal(err)
						}
						e.opts.Strict = strict
						e.opts.UnsupportedPolicy = UnsupportedFail
						before := e.dc.clone()
						want := crdSnapshot(img)
						e.off, e.idx = 709, 13
						// Even a frame thickness larger than the source is legal; the
						// erosion is empty and the whole source is painted as a ring.
						if err := e.playRecord(EMR_FRAMERGN, regionRecord(EMR_FRAMERGN, validLoose, 41, 13, -11, data)); err != nil {
							t.Fatalf("legal FRAME: %v", err)
						}
						if len(e.Diagnostics()) != 0 {
							t.Fatalf("legal FRAME emitted diagnostics: %+v", e.Diagnostics())
						}
						if !regionDCEqual(e.dc, before) {
							t.Fatal("legal FRAME changed DC")
						}
						if spy != nil && (spy.drawCalls != 1 || !spy.sawInk) {
							t.Fatalf("legal FRAME hook calls=%d ink=%v, want one inked call", spy.drawCalls, spy.sawInk)
						}
						if dev != nil {
							regionOracleApply(want, source, regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: inkSolid, ink: true, rop: R2_COPYPEN, frame: true, cx: 13, cy: 11})
							crdCheck(t, "supported legal FRAME must still draw", img, want)
						}
					})
				}
			}
		})
	})
}

type regionSpyDevice struct {
	emptyDevice
	drawCalls int
	sawInk    bool
}

func (d *regionSpyDevice) drawRegion(_ []RectL, style regionRasterStyle) {
	d.drawCalls++
	if style.invert || regionBrushHasInk(style.brush) {
		d.sawInk = true
	}
}

func TestRegionBoundsValidAndEmptyRaster(t *testing.T) {
	source := []RectL{{-2, -1, 3, 3}, {3, 3, 7, 6}}
	data := encodeTestRegion(source)
	ink := color.RGBA{R: 45, G: 170, B: 215, A: 255}
	inkSolid := regionSolidBrush(ink)
	widths := map[uint32][2]int32{
		EMR_FILLRGN:   {0, 0},
		EMR_FRAMERGN:  {2, -1},
		EMR_INVERTRGN: {0, 0},
		EMR_PAINTRGN:  {0, 0},
	}
	recordInk := func(t *testing.T, e *EMF, typ uint32) uint32 {
		t.Helper()
		if err := e.playRecord(EMR_CREATEBRUSHINDIRECT, regionCreateBrushWire(31, BS_SOLID, ink.R, ink.G, ink.B)); err != nil {
			t.Fatalf("create brush: %v", err)
		}
		if typ == EMR_PAINTRGN {
			if err := e.playRecord(EMR_SELECTOBJECT, crdSelect(31)); err != nil {
				t.Fatalf("select brush: %v", err)
			}
		}
		if typ == EMR_FILLRGN || typ == EMR_FRAMERGN {
			return 31
		}
		return 0
	}
	styleFor := func(typ uint32, w, h int32) *regionOracleStyle {
		st := &regionOracleStyle{ox: 0, oy: 0, sx: 1, sy: 1, brush: inkSolid, ink: true, rop: R2_COPYPEN}
		switch typ {
		case EMR_FRAMERGN:
			st.frame, st.cx, st.cy = true, int64(w), int64(-h)
		case EMR_INVERTRGN:
			st.invert, st.ink = true, false
		}
		return st
	}

	t.Run("legal tight loose and negative enclosures draw the whole source", func(t *testing.T) {
		for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
			for _, tc := range []struct {
				name   string
				bounds RectL
			}{
				{"tight", RectL{-2, -1, 7, 6}},
				{"one cell margin", RectL{-3, -2, 8, 7}},
				{"loose enclosure with unrelated margins", RectL{-40, -30, 50, 35}},
			} {
				t.Run(RecordName(typ)+"/"+tc.name, func(t *testing.T) {
					_, e, img := regionHarness(t, 12, 10, 1)
					regionOracleCanvas(img)
					want := crdSnapshot(img)
					ih := recordInk(t, e, typ)
					before := e.dc.clone()
					e.off, e.idx = 712, 31
					wh := widths[typ]
					err := e.playRecord(typ, regionRecord(typ, tc.bounds, ih, wh[0], wh[1], data))
					if err != nil {
						t.Fatalf("%s: %v", RecordName(typ), err)
					}
					if len(e.Diagnostics()) != 0 {
						t.Fatalf("unexpected diagnostics: %+v", e.Diagnostics())
					}
					if !regionDCEqual(e.dc, before) {
						t.Fatalf("%s changed DC state", RecordName(typ))
					}
					regionOracleApply(want, source, *styleFor(typ, wh[0], wh[1]))
					// Bounds only validates an enclosure. It neither paints its
					// spare area nor shifts the source, brush origin or pixels.
					crdCheck(t, tc.name, img, want)
				})
			}
		}
	})

	t.Run("empty canonical source accepts arbitrary record bounds", func(t *testing.T) {
		empty := encodeTestRegion(nil)
		boundsCases := []struct {
			name string
			b    RectL
		}{
			{"all zero", RectL{}},
			{"zero area point", RectL{5, 5, 5, 5}},
			{"inverted", RectL{5, 5, -5, -5}},
			{"extreme inverted", RectL{math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32}},
			{"negative unrelated area", RectL{-100, 20, -90, 30}},
		}
		type brushCase struct {
			name string
			use  func(t *testing.T, e *EMF)
		}
		for _, typ := range []uint32{EMR_FILLRGN, EMR_FRAMERGN, EMR_INVERTRGN, EMR_PAINTRGN} {
			for _, bc := range boundsCases {
				for _, strict := range []bool{true, false} {
					t.Run(RecordName(typ)+"/"+bc.name+map[bool]string{true: "/strict", false: "/lenient"}[strict], func(t *testing.T) {
						variants := []brushCase{{"ordinary ink", func(t *testing.T, e *EMF) { recordInk(t, e, typ) }}}
						switch typ {
						case EMR_FILLRGN, EMR_FRAMERGN:
							variants = append(variants, brushCase{"stock NULL inkless", func(*testing.T, *EMF) {}})
						case EMR_PAINTRGN:
							variants = append(variants, brushCase{"nil current brush", func(t *testing.T, e *EMF) {
								recordInk(t, e, typ)
								e.dc.brush = nil
							}})
						}
						for _, v := range variants {
							t.Run(v.name, func(t *testing.T) {
								_, e, img := regionHarness(t, 10, 8, 1)
								regionOracleCanvas(img)
								want := crdSnapshot(img)
								e.opts.Strict = strict
								e.opts.UnsupportedPolicy = UnsupportedFail
								v.use(t, e)
								ih := uint32(0)
								switch typ {
								case EMR_FILLRGN, EMR_FRAMERGN:
									ih = 31
									if v.name == "stock NULL inkless" {
										ih = stockObjectFlag | 5
									}
								}
								w, h := widths[typ][0], widths[typ][1]
								if typ == EMR_FRAMERGN && v.name == "stock NULL inkless" {
									w, h = -3, 1
								}
								before := e.dc.clone()
								e.off, e.idx = 808, 17
								err := e.playRecord(typ, regionRecord(typ, bc.b, ih, w, h, empty))
								if err != nil {
									t.Fatalf("empty %s: %v", RecordName(typ), err)
								}
								if len(e.Diagnostics()) != 0 {
									t.Fatalf("empty source emitted diagnostics: %+v", e.Diagnostics())
								}
								if !regionDCEqual(e.dc, before) {
									t.Fatalf("empty %s changed DC", RecordName(typ))
								}
								crdCheck(t, "empty source with any record Bounds is a no-op", img, want)
							})
						}
					})
				}
			}
		}
	})

	t.Run("empty source still validates handles and frame thickness", func(t *testing.T) {
		empty := encodeTestRegion(nil)
		invalidPayload := []byte{}
		for _, strict := range []bool{true, false} {
			for _, tc := range []struct {
				name   string
				typ    uint32
				ih     uint32
				w, h   int32
				bounds RectL
				data   []byte
				frag   string
			}{
				{"fill unknown handle", EMR_FILLRGN, 99, 0, 0, RectL{5, 5, -5, -5}, empty, "brush"},
				{"frame unknown handle", EMR_FRAMERGN, 99, 1, 1, RectL{5, 5, -5, -5}, empty, "brush"},
				{"fill bad stock handle", EMR_FILLRGN, stockObjectFlag | 6, 0, 0, RectL{}, empty, "brush"},
				{"frame MinInt32 width", EMR_FRAMERGN, stockObjectFlag | 4, math.MinInt32, 1, RectL{}, empty, "thickness"},
				{"frame MinInt32 height", EMR_FRAMERGN, stockObjectFlag | 4, -2, math.MinInt32, RectL{-10, -10, 10, 10}, empty, "thickness"},
				{"paint malformed RegionData", EMR_PAINTRGN, 0, 0, 0, RectL{5, 5, -5, -5}, invalidPayload, "invalid RegionData"},
			} {
				t.Run(tc.name+map[bool]string{true: "/strict", false: "/lenient"}[strict], func(t *testing.T) {
					_, e, img := regionHarness(t, 8, 6, 1)
					regionOracleCanvas(img)
					want := crdSnapshot(img)
					e.opts.Strict = strict
					e.opts.UnsupportedPolicy = UnsupportedIgnored
					if tc.typ == EMR_PAINTRGN {
						recordInk(t, e, tc.typ)
					}
					e.off, e.idx = 633, 19
					before := e.dc.clone()
					err := e.playRecord(tc.typ, regionRecord(tc.typ, tc.bounds, tc.ih, tc.w, tc.h, tc.data))
					if strict {
						regionNeedBoundsParseError(t, err, e.off, e.idx, tc.typ, tc.frag)
						if len(e.Diagnostics()) != 0 {
							t.Fatal("strict error emitted diagnostics")
						}
					} else {
						if err != nil {
							t.Fatalf("lenient error: %v", err)
						}
						regionNeedDiags(t, e.Diagnostics(), []regionDiag{{e.off, e.idx, tc.typ}})
						if !strings.Contains(e.Diagnostics()[0].Message, tc.frag) {
							t.Fatalf("diagnostic %q does not report %q", e.Diagnostics()[0].Message, tc.frag)
						}
					}
					if !regionDCEqual(e.dc, before) {
						t.Fatal("rejected operation changed DC")
					}
					crdCheck(t, "rejected operation", img, want)
				})
			}
		}
	})
}
