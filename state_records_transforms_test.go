package emf

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
)

const (
	stateTestMWT_IDENTITY      uint32 = 1
	stateTestMWT_LEFTMULTIPLY  uint32 = 2
	stateTestMWT_RIGHTMULTIPLY uint32 = 3
	stateTestMWT_SET           uint32 = 4
)

func stateTestWorldBits(x XForm) [6]uint32 {
	return [6]uint32{
		math.Float32bits(x.M11), math.Float32bits(x.M12),
		math.Float32bits(x.M21), math.Float32bits(x.M22),
		math.Float32bits(x.Dx), math.Float32bits(x.Dy),
	}
}

// stateTestAffineApply is a row-vector world transform oracle independent of
// the production multiplication and device mapping helpers.
func stateTestAffineApply(m XForm, x, y float64) (float64, float64) {
	return float64(m.M11)*x + float64(m.M21)*y + float64(m.Dx),
		float64(m.M12)*x + float64(m.M22)*y + float64(m.Dy)
}

func TestStateRecordsModifyWorldAffine(t *testing.T) {
	// Current A, incoming B. Storage results were measured with Windows GDI
	// SetWorldTransform(A), ModifyWorldTransform(B, mode), GetWorldTransform.
	// Both matrices have non-zero off-diagonal entries.
	A := XForm{M11: 1, M12: 2, M21: 3, M22: 4, Dx: 5, Dy: 6}
	B := XForm{M11: 7, M12: 8, M21: 9, M22: 10, Dx: 11, Dy: 12}
	cases := []struct {
		name          string
		mode          uint32
		stored        XForm
		first, second XForm
		devices       [3][2]float64 // logical (2,3), (-4,5), (0,0)
	}{
		{"left", stateTestMWT_LEFTMULTIPLY, XForm{M11: 31, M12: 46, M21: 39, M22: 58, Dx: 52, Dy: 76}, B, A,
			[3][2]float64{{231, 342}, {123, 182}, {52, 76}}},
		{"right", stateTestMWT_RIGHTMULTIPLY, XForm{M11: 25, M12: 28, M21: 57, M22: 64, Dx: 100, Dy: 112}, A, B,
			[3][2]float64{{321, 360}, {285, 320}, {100, 112}}},
	}
	points := [3]PointL{{2, 3}, {-4, 5}, {0, 0}}
	for _, tc := range cases {
		t.Run("GDI stored and point order/"+tc.name, func(t *testing.T) {
			e, dev := stateTestWire(t, crdSetWorld(A), crdModifyWorld(B, tc.mode))
			stateTestNoDraw(t, dev)
			if !e.dc.hasWorld {
				t.Fatal("world transform not enabled")
			}
			if got, want := stateTestWorldBits(e.dc.world), stateTestWorldBits(tc.stored); got != want {
				t.Fatalf("stored world bits=%08x, want %08x", got, want)
			}
			for i, p := range points {
				gx, gy := e.TransformPoint(p)
				// Left applies incoming B then current A; right applies A then B.
				ox, oy := stateTestAffineApply(tc.first, float64(p.X), float64(p.Y))
				ox, oy = stateTestAffineApply(tc.second, ox, oy)
				if ox != tc.devices[i][0] || oy != tc.devices[i][1] {
					t.Fatalf("independent oracle for %v = (%v,%v), want explicit device (%v,%v)", p, ox, oy, tc.devices[i][0], tc.devices[i][1])
				}
				if math.Abs(gx-ox) > 1e-9 || math.Abs(gy-oy) > 1e-9 {
					t.Fatalf("TransformPoint(%v) = (%v,%v), want (%v,%v)", p, gx, gy, ox, oy)
				}
			}
		})
	}

	for _, tc := range []struct {
		name string
		mode uint32
	}{
		{"left", stateTestMWT_LEFTMULTIPLY},
		{"right", stateTestMWT_RIGHTMULTIPLY},
	} {
		t.Run("first use without world/"+tc.name, func(t *testing.T) {
			e, dev := stateTestWire(t, crdModifyWorld(B, tc.mode))
			stateTestNoDraw(t, dev)
			if !e.dc.hasWorld || stateTestWorldBits(e.dc.world) != stateTestWorldBits(B) {
				t.Fatalf("hasWorld=%v world bits=%08x, want incoming B %08x", e.dc.hasWorld, stateTestWorldBits(e.dc.world), stateTestWorldBits(B))
			}
			for _, p := range points {
				gx, gy := e.TransformPoint(p)
				ox, oy := stateTestAffineApply(B, float64(p.X), float64(p.Y))
				if math.Abs(gx-ox) > 1e-9 || math.Abs(gy-oy) > 1e-9 {
					t.Fatalf("TransformPoint(%v) = (%v,%v), want B result (%v,%v)", p, gx, gy, ox, oy)
				}
			}
		})
	}
}

func TestStateRecordsModifyWorldIdentityIgnoresPayload(t *testing.T) {
	A := XForm{M11: 1, M12: 2, M21: 3, M22: 4, Dx: 5, Dy: 6}
	B := XForm{M11: 7, M12: 8, M21: 9, M22: 10, Dx: 11, Dy: 12}
	// Quiet/signalling NaN, infinities, negative zero and arbitrary bits.
	garbage := bCat(bU32(0x7fc00001), bU32(0x7f800001), bU32(0x7f800000), bU32(0xff800000), bU32(0x80000000), bU32(0xdeadbeef))
	identity := [6]uint32{0x3f800000, 0, 0, 0x3f800000, 0, 0}

	for _, mode := range []uint32{stateTestMWT_LEFTMULTIPLY, stateTestMWT_RIGHTMULTIPLY} {
		t.Run(fmt.Sprintf("wire identity then mode %d", mode), func(t *testing.T) {
			e, dev := stateTestWire(t, crdSetWorld(A), rawRec(EMR_MODIFYWORLDTRANSFORM, bCat(garbage, bU32(stateTestMWT_IDENTITY))))
			stateTestNoDraw(t, dev)
			if e.dc.hasWorld {
				t.Fatal("stateTestMWT_IDENTITY did not clear hasWorld")
			}
			if got := stateTestWorldBits(e.dc.world); got != identity {
				t.Fatalf("world bits after identity=%08x, want canonical identity %08x", got, identity)
			}
			if x, y := e.TransformPoint(PointL{2, 3}); x != 2 || y != 3 {
				t.Fatalf("identity maps (2,3) to (%v,%v)", x, y)
			}
			stateTestPlayDirect(t, e, crdModifyWorld(B, mode))
			if !e.dc.hasWorld || stateTestWorldBits(e.dc.world) != stateTestWorldBits(B) {
				t.Fatalf("after identity then mode %d: hasWorld=%v world=%+v, want B from identity", mode, e.dc.hasWorld, e.dc.world)
			}
		})
	}

	t.Run("compat direct ignores payload", func(t *testing.T) {
		e := playHarness(ParseOptions{Strict: false})
		stateTestPlayDirect(t, e, crdSetWorld(A), rawRec(EMR_MODIFYWORLDTRANSFORM, bCat(garbage, bU32(stateTestMWT_IDENTITY))))
		if e.dc.hasWorld || stateTestWorldBits(e.dc.world) != identity || len(e.Diagnostics()) != 0 {
			t.Fatalf("compat identity: hasWorld=%v world=%+v diagnostics=%+v", e.dc.hasWorld, e.dc.world, e.Diagnostics())
		}
	})
}

func TestStateRecordsWorldAssignmentPreservesFloatBits(t *testing.T) {
	patterns := []uint32{
		0x00000000, // +0
		0x80000000, // -0
		0x00000001, // smallest positive subnormal
		0x007fffff, // largest positive subnormal
		0x807fffff, // negative subnormal
		0x7f800000, // +Inf
		0xff800000, // -Inf
		0x7fc12345, // quiet NaN with payload
		0xffc54321, // negative quiet NaN with payload
		0x7f800001, // signalling NaN payload
		0xffffffff, // negative all-ones NaN payload
	}
	// Rotate the patterns through every coefficient so each position is tested.
	for shift := 0; shift < 6; shift++ {
		var fields [6]uint32
		for j := range fields {
			fields[j] = patterns[(shift+j)%len(patterns)]
		}
		payload := bCat(bU32(fields[0]), bU32(fields[1]), bU32(fields[2]), bU32(fields[3]), bU32(fields[4]), bU32(fields[5]))
		for _, tc := range []struct {
			name string
			rec  []byte
		}{
			{"SETWORLDTRANSFORM", rawRec(EMR_SETWORLDTRANSFORM, payload)},
			{"stateTestMWT_SET", rawRec(EMR_MODIFYWORLDTRANSFORM, bCat(payload, bU32(stateTestMWT_SET)))},
		} {
			t.Run(fmt.Sprintf("shift %d/%s", shift, tc.name), func(t *testing.T) {
				e, dev := stateTestWire(t, tc.rec)
				stateTestNoDraw(t, dev)
				if !e.dc.hasWorld {
					t.Fatal("hasWorld=false")
				}
				if got := stateTestWorldBits(e.dc.world); got != fields {
					t.Fatalf("world bits=%08x, want exact input %08x", got, fields)
				}
			})
		}
	}
}

func stateTestMapModeRec(mode uint32) []byte {
	return rawRec(EMR_SETMAPMODE, bU32(mode))
}

func TestStateRecordsScaleZeroFactorPriority(t *testing.T) {
	factors := [][4]int32{
		{0, 1, 1, 1},
		{1, 0, 1, 1},
		{1, 1, 0, 1},
		{1, 1, 1, 0},
	}
	for _, typ := range []uint32{EMR_SCALEWINDOWEXTEX, EMR_SCALEVIEWPORTEXTEX} {
		for _, f := range factors {
			bad := stateTestScaleRec(typ, f[0], f[1], f[2], f[3])
			t.Run(fmt.Sprintf("anisotropic/%v", f), func(t *testing.T) {
				seeds := [][]byte{stateTestMapModeRec(MM_ANISOTROPIC), crdWindowExt(30, -7), crdViewExt(18, 25)}
				stateTestHardRejection(t, typ, seeds, bad)
			})
			for mode := uint32(MM_TEXT); mode <= MM_TWIPS; mode++ {
				t.Run(fmt.Sprintf("fixed mode %d/%v", mode, f), func(t *testing.T) {
					seeds := [][]byte{stateTestMapModeRec(mode), crdWindowExt(30, -7), crdViewExt(18, 25)}
					stateTestHardRejection(t, typ, seeds, bad)
				})
			}
		}
	}
}

func TestStateRecordsScaleInvalidInternalMapMode(t *testing.T) {
	for _, typ := range []uint32{EMR_SCALEWINDOWEXTEX, EMR_SCALEVIEWPORTEXTEX} {
		for _, tc := range []struct {
			name string
			rec  []byte
			msg  string
		}{
			{"zero factor wins", stateTestScaleRec(typ, 7, 4, 0, 4), "must not be zero"},
			{"non-zero factor rejected", stateTestScaleRec(typ, 7, 4, -3, 4), "invalid MapMode"},
		} {
			for _, strict := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%s/strict=%v", RecordName(typ), tc.name, strict), func(t *testing.T) {
					e := playHarness(ParseOptions{Strict: strict})
					stateTestPlayDirect(t, e, crdWindowExt(30, -7), crdViewExt(18, 25), rawRec(EMR_SETTEXTALIGN, bU32(0x11B)))
					e.dc.mapMode = 0xDEAD // SetMapMode cannot produce this value.
					before := e.dc.clone()
					e.idx, e.off = 7, 111
					err := e.playRecord(typ, tc.rec)
					ds := e.Diagnostics()
					if strict {
						stateTestExpectError(t, err, ErrInvalidEMF, 111, 7, typ)
						var pe *ParseError
						if !errors.As(err, &pe) || !strings.Contains(pe.Msg, tc.msg) || len(ds) != 0 {
							t.Fatalf("error=%#v diagnostics=%+v, want message containing %q", err, ds, tc.msg)
						}
					} else if err != nil || len(ds) != 1 || ds[0].Offset != 111 || ds[0].RecordIndex != 7 || ds[0].RecordType != typ || !strings.Contains(ds[0].Message, tc.msg) {
						t.Fatalf("compat error=%v diagnostics=%+v, want one positioned diagnostic containing %q", err, ds, tc.msg)
					}
					if !regionDCEqual(e.dc, before) {
						t.Fatal("rejected SCALE mutated DC, including the invalid internal MapMode")
					}
					if !strict {
						// Compatibility playback continues with valid operations.
						stateTestContinueDirect(t, e, rawRec(EMR_SETTEXTALIGN, bU32(0x21)))
						if e.dc.textAlign != 0x21 || len(e.Diagnostics()) != 1 {
							t.Fatalf("compat recovery textAlign=%#x diagnostics=%+v", e.dc.textAlign, e.Diagnostics())
						}
					}
				})
			}
		}
	}
}

func TestStateRecordsScaleFixedModesAreNoOps(t *testing.T) {
	for mode := uint32(MM_TEXT); mode <= MM_TWIPS; mode++ {
		for _, typ := range []uint32{EMR_SCALEWINDOWEXTEX, EMR_SCALEVIEWPORTEXTEX} {
			t.Run(fmt.Sprintf("%s/%d", RecordName(typ), mode), func(t *testing.T) {
				e, dev := stateTestWire(t,
					stateTestMapModeRec(mode),
					crdWindowExt(30, -7), crdViewExt(18, 25),
					stateTestScaleRec(typ, math.MaxInt32, math.MinInt32, math.MinInt32, -1),
					rawRec(EMR_SETTEXTALIGN, bU32(0x11B)),
				)
				stateTestNoDraw(t, dev)
				if e.dc.mapMode != mode || e.dc.windowExt != (SizeL{CX: 30, CY: -7}) || e.dc.viewExt != (SizeL{CX: 18, CY: 25}) || e.dc.textAlign != 0x11B {
					t.Fatalf("fixed mode changed state: mapMode=%d windowExt=%+v viewExt=%+v textAlign=%#x", e.dc.mapMode, e.dc.windowExt, e.dc.viewExt, e.dc.textAlign)
				}
				if e.dc.textBreakExtra != 0 || e.dc.textJustification != 0 || e.dc.world != (XForm{}) || e.dc.hasWorld {
					t.Fatalf("fixed mode SCALE changed unrelated state: %+v", e.dc)
				}
			})
		}
	}
}

func TestStateRecordsScaleTargetsAndTruncation(t *testing.T) {
	cases := []struct {
		name   string
		in     SizeL
		xn, xd int32
		yn, yd int32
		want   SizeL
	}{
		{"positive fraction truncates toward zero", SizeL{CX: 30, CY: -7}, 7, 4, -3, 4, SizeL{CX: 52, CY: 5}},
		{"negative quotient truncates toward zero", SizeL{CX: -7, CY: 7}, 3, 4, -3, 4, SizeL{CX: -5, CY: -5}},
		{"negative numerator truncates toward zero", SizeL{CX: 7, CY: -7}, -3, 4, 3, 4, SizeL{CX: -5, CY: -5}},
		{"max and min unchanged", SizeL{CX: math.MaxInt32, CY: math.MinInt32}, 1, 1, 1, 1, SizeL{CX: math.MaxInt32, CY: math.MinInt32}},
		{"intermediate product uses wider integer", SizeL{CX: math.MaxInt32, CY: -5}, math.MaxInt32, math.MaxInt32, -3, 4, SizeL{CX: math.MaxInt32, CY: 3}},
		{"negative factors cancel", SizeL{CX: -100, CY: 15}, 7, 4, -3, 4, SizeL{CX: -175, CY: -11}},
	}
	for _, typ := range []uint32{EMR_SCALEWINDOWEXTEX, EMR_SCALEVIEWPORTEXTEX} {
		for _, mode := range []uint32{MM_ISOTROPIC, MM_ANISOTROPIC} {
			for _, tc := range cases {
				t.Run(fmt.Sprintf("%s/mode=%d/%s", RecordName(typ), mode, tc.name), func(t *testing.T) {
					scale := stateTestScaleRec(typ, tc.xn, tc.xd, tc.yn, tc.yd)
					// Non-default extents: the unscaled target starts at tc.in,
					// the other extent is deliberately distinctive and must stay fixed.
					wantWindow, wantView := SizeL{CX: 30, CY: -7}, SizeL{CX: 18, CY: 25}
					var recs [][]byte
					if typ == EMR_SCALEWINDOWEXTEX {
						wantWindow = tc.want
						recs = [][]byte{stateTestMapModeRec(mode), crdWindowExt(tc.in.CX, tc.in.CY), crdViewExt(18, 25), scale}
					} else {
						wantView = tc.want
						recs = [][]byte{stateTestMapModeRec(mode), crdWindowExt(30, -7), crdViewExt(tc.in.CX, tc.in.CY), scale}
					}
					e, dev := stateTestWire(t, recs...)
					stateTestNoDraw(t, dev)
					if e.dc.windowExt != wantWindow || e.dc.viewExt != wantView || e.dc.mapMode != mode {
						t.Fatalf("windowExt=%+v viewExt=%+v mapMode=%d, want window=%+v view=%+v mode=%d", e.dc.windowExt, e.dc.viewExt, e.dc.mapMode, wantWindow, wantView, mode)
					}
					if e.dc.hasWorld || e.dc.world != (XForm{}) || e.dc.miterLimit != 10 || e.dc.rop2 != R2_COPYPEN {
						t.Fatalf("SCALE changed unrelated state: world=%+v hasWorld=%v miter=%v rop2=%d", e.dc.world, e.dc.hasWorld, e.dc.miterLimit, e.dc.rop2)
					}
					// The non-target origin/mapping fields remain at their defaults.
					if e.dc.windowOrg != (PointL{}) || e.dc.viewOrg != (PointL{}) || e.dc.brushOrg != (PointL{}) {
						t.Fatalf("SCALE changed origins: window=%+v view=%+v brush=%+v", e.dc.windowOrg, e.dc.viewOrg, e.dc.brushOrg)
					}
				})
			}
		}
	}
}

func TestStateRecordsScaleOverflowIsAtomic(t *testing.T) {
	for _, typ := range []uint32{EMR_SCALEWINDOWEXTEX, EMR_SCALEVIEWPORTEXTEX} {
		// Each case starts with both extents set to two-axis values; the target
		// is one of them. A valid X and overflowing Y (and vice versa) must not
		// commit the other axis, and the non-target extent never changes.
		cases := []struct {
			name    string
			in      SizeL
			factors [4]int32
		}{
			{"x valid y overflows max", SizeL{CX: 30, CY: -7}, [4]int32{7, 4, math.MinInt32, 1}},
			{"x overflows min y valid", SizeL{CX: 30, CY: -7}, [4]int32{math.MinInt32, 1, -3, 4}},
			{"both overflow via negative cancellation", SizeL{CX: 30, CY: -7}, [4]int32{math.MinInt32, -1, math.MaxInt32, 1}},
			{"max multiplied by two", SizeL{CX: math.MaxInt32, CY: math.MinInt32}, [4]int32{2, 1, 1, 1}},
			{"min times minus one", SizeL{CX: math.MinInt32, CY: math.MaxInt32}, [4]int32{-1, 1, 1, 1}},
			{"min divided by minus one", SizeL{CX: math.MinInt32, CY: math.MaxInt32}, [4]int32{1, -1, 1, 1}},
			{"y max times min overflows", SizeL{CX: -5, CY: math.MaxInt32}, [4]int32{-3, 4, math.MinInt32, 1}},
		}
		for _, mode := range []uint32{MM_ISOTROPIC, MM_ANISOTROPIC} {
			for _, tc := range cases {
				t.Run(fmt.Sprintf("%s/mode=%d/%s", RecordName(typ), mode, tc.name), func(t *testing.T) {
					bad := stateTestScaleRec(typ, tc.factors[0], tc.factors[1], tc.factors[2], tc.factors[3])
					var seeds [][]byte
					if typ == EMR_SCALEWINDOWEXTEX {
						seeds = [][]byte{stateTestMapModeRec(mode), crdWindowExt(tc.in.CX, tc.in.CY), crdViewExt(18, -25), crdWindowOrg(1, 2), crdViewOrg(3, 4), rawRec(EMR_SETTEXTALIGN, bU32(0x11B))}
					} else {
						seeds = [][]byte{stateTestMapModeRec(mode), crdWindowExt(18, -25), crdViewExt(tc.in.CX, tc.in.CY), crdWindowOrg(1, 2), crdViewOrg(3, 4), rawRec(EMR_SETTEXTALIGN, bU32(0x11B))}
					}
					stateTestHardRejection(t, typ, seeds, bad)
				})
			}
		}
	}
}
