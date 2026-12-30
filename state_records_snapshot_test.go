package emf

import (
	"image/color"
	"math"
	"reflect"
	"testing"
)

// stateTestDCStateRecordsA returns one legal, non-default value for each of
// the 23 fixed-width state records. Extents are chosen so both SCALE records
// have representable results and the two matrices are non-diagonal.
func stateTestDCStateRecordsA() [][]byte {
	return [][]byte{
		rawRec(EMR_SETMAPMODE, bU32(MM_ISOTROPIC)),
		rawRec(EMR_SETBKMODE, bU32(2)),
		rawRec(EMR_SETPOLYFILLMODE, bU32(WINDING)),
		rawRec(EMR_SETROP2, bU32(R2_XORPEN)),
		rawRec(EMR_SETSTRETCHBLTMODE, bU32(0x01020304)),
		rawRec(EMR_SETTEXTALIGN, bU32(0x11B)),
		rawRec(EMR_SETMITERLIMIT, bU32(math.Float32bits(2.5))),
		rawRec(EMR_SETMAPPERFLAGS, bU32(0x11)),
		rawRec(EMR_SETLAYOUT, bU32(9)),
		rawRec(EMR_SETICMMODE, bU32(4)),
		rawRec(EMR_SETARCDIRECTION, bU32(AD_CLOCKWISE)),
		rawRec(EMR_SETTEXTCOLOR, []byte{0x12, 0x34, 0x56, 0}),
		rawRec(EMR_SETBKCOLOR, []byte{0xED, 0xCB, 0xA9, 0}),
		rawRec(EMR_SETWINDOWEXTEX, bCat(bI32(28), bI32(-12))),
		rawRec(EMR_SETVIEWPORTEXTEX, bCat(bI32(-16), bI32(20))),
		rawRec(EMR_SETWINDOWORGEX, bCat(bI32(-111), bI32(222))),
		rawRec(EMR_SETVIEWPORTORGEX, bCat(bI32(333), bI32(-444))),
		rawRec(EMR_SETBRUSHORGEX, bCat(bI32(-555), bI32(666))),
		stateTestScaleRec(EMR_SCALEWINDOWEXTEX, 7, 4, -3, 4),
		stateTestScaleRec(EMR_SCALEVIEWPORTEXTEX, 7, 4, -3, 4),
		rawRec(EMR_SETWORLDTRANSFORM, stateTestXFormBytes(XForm{M11: 1.5, M12: 0.25, M21: -0.5, M22: 2, Dx: -3.5, Dy: 7.25})),
		rawRec(EMR_MODIFYWORLDTRANSFORM, bCat(stateTestXFormBytes(XForm{M11: 1.5, M12: 0.25, M21: -0.5, M22: 2, Dx: -3.5, Dy: 7.25}), bU32(4))),
		rawRec(EMR_SETTEXTJUSTIFICATION, bCat(bI32(-123), bI32(-7))),
	}
}

// stateTestDCStateRecordsB is a second distinct legal state for the same 23
// records. Values are absolute so this recipe can be replayed from a fresh DC.
func stateTestDCStateRecordsB() [][]byte {
	return [][]byte{
		rawRec(EMR_SETMAPMODE, bU32(MM_ANISOTROPIC)),
		rawRec(EMR_SETBKMODE, bU32(1)),
		rawRec(EMR_SETPOLYFILLMODE, bU32(ALTERNATE)),
		rawRec(EMR_SETROP2, bU32(R2_COPYPEN)),
		rawRec(EMR_SETSTRETCHBLTMODE, bU32(0x87654321)),
		rawRec(EMR_SETTEXTALIGN, bU32(0x21)),
		rawRec(EMR_SETMITERLIMIT, bU32(math.Float32bits(4.5))),
		rawRec(EMR_SETMAPPERFLAGS, bU32(0x22)),
		rawRec(EMR_SETLAYOUT, bU32(5)),
		rawRec(EMR_SETICMMODE, bU32(2)),
		rawRec(EMR_SETARCDIRECTION, bU32(AD_COUNTERCLOCKWISE)),
		rawRec(EMR_SETTEXTCOLOR, []byte{0xAA, 0xBB, 0xCC, 0}),
		rawRec(EMR_SETBKCOLOR, []byte{0x01, 0x02, 0x03, 0}),
		rawRec(EMR_SETWINDOWEXTEX, bCat(bI32(18), bI32(-24))),
		rawRec(EMR_SETVIEWPORTEXTEX, bCat(bI32(36), bI32(48))),
		rawRec(EMR_SETWINDOWORGEX, bCat(bI32(1), bI32(2))),
		rawRec(EMR_SETVIEWPORTORGEX, bCat(bI32(3), bI32(4))),
		rawRec(EMR_SETBRUSHORGEX, bCat(bI32(5), bI32(6))),
		stateTestScaleRec(EMR_SCALEWINDOWEXTEX, 1, 2, 1, 2),
		stateTestScaleRec(EMR_SCALEVIEWPORTEXTEX, 1, 2, 1, 2),
		rawRec(EMR_SETWORLDTRANSFORM, stateTestXFormBytes(XForm{M11: 2, M12: 0.5, M21: 1, M22: 3, Dx: 4, Dy: -5})),
		rawRec(EMR_MODIFYWORLDTRANSFORM, bCat(stateTestXFormBytes(XForm{M11: 1, M22: 1, Dx: 10, Dy: 20}), bU32(2))),
		rawRec(EMR_SETTEXTJUSTIFICATION, bCat(bI32(77), bI32(88))),
	}
}

// stateTestNeedSameDC compares the complete DC state except for the call
// stack. Floats are compared by exact bit pattern, including signed zero and
// NaN payloads, and selected objects must be the same pointers.
func stateTestNeedSameDC(t *testing.T, label string, got, want *deviceContext, requireIdentity bool) {
	t.Helper()
	if got.mapMode != want.mapMode || got.bkMode != want.bkMode || got.polyFillMode != want.polyFillMode ||
		got.textAlign != want.textAlign || got.rop2 != want.rop2 || got.stretchMode != want.stretchMode ||
		got.arcDir != want.arcDir || got.mapperFlags != want.mapperFlags ||
		got.textBreakExtra != want.textBreakExtra || got.textJustification != want.textJustification ||
		got.graphicsMode != want.graphicsMode || got.layout != want.layout || got.icmMode != want.icmMode {
		t.Fatalf("%s: enum/signed DC mismatch: got %+v want %+v", label, got, want)
	}
	if got.brushOrg != want.brushOrg || got.windowOrg != want.windowOrg || got.windowExt != want.windowExt ||
		got.viewOrg != want.viewOrg || got.viewExt != want.viewExt || got.current != want.current {
		t.Fatalf("%s: point/extent mismatch: got brush=%+v window=%+v/%+v view=%+v/%+v want %+v %+v %+v %+v/%+v", label,
			got.brushOrg, got.windowOrg, got.windowExt, got.viewOrg, got.viewExt,
			want.brushOrg, want.windowOrg, want.windowExt, want.viewOrg, want.viewExt)
	}
	if got.bkColor != want.bkColor || got.textColor != want.textColor || got.colorAdjustment != want.colorAdjustment {
		t.Fatalf("%s: color state mismatch: got bk=%+v text=%+v adj=%+v want bk=%+v text=%+v adj=%+v", label,
			got.bkColor, got.textColor, got.colorAdjustment, want.bkColor, want.textColor, want.colorAdjustment)
	}
	if math.Float64bits(got.miterLimit) != math.Float64bits(want.miterLimit) {
		t.Fatalf("%s: miter bits=%016x, want %016x", label, math.Float64bits(got.miterLimit), math.Float64bits(want.miterLimit))
	}
	if stateTestWorldBits(got.world) != stateTestWorldBits(want.world) || got.hasWorld != want.hasWorld {
		t.Fatalf("%s: world bits=%08x hasWorld=%v, want %08x %v", label, stateTestWorldBits(got.world), got.hasWorld, stateTestWorldBits(want.world), want.hasWorld)
	}
	if requireIdentity {
		if got.brush != want.brush || got.pen != want.pen || got.font != want.font || got.palette != want.palette || got.colorSpace != want.colorSpace {
			t.Fatalf("%s: selected object pointers differ", label)
		}
	} else if !reflect.DeepEqual(got.brush, want.brush) || !reflect.DeepEqual(got.pen, want.pen) || !reflect.DeepEqual(got.font, want.font) ||
		!reflect.DeepEqual(got.palette, want.palette) || !reflect.DeepEqual(got.colorSpace, want.colorSpace) {
		t.Fatalf("%s: selected object values differ: got %+v/%+v/%+v/%+v/%+v want %+v/%+v/%+v/%+v/%+v", label,
			got.brush, got.pen, got.font, got.palette, got.colorSpace, want.brush, want.pen, want.font, want.palette, want.colorSpace)
	}
	if got.nextHandle != want.nextHandle || len(got.objects) != len(want.objects) {
		t.Fatalf("%s: handle table next=%d len=%d, want next=%d len=%d", label, got.nextHandle, len(got.objects), want.nextHandle, len(want.objects))
	}
	for h, w := range want.objects {
		g, ok := got.objects[h]
		if !ok || (requireIdentity && g != w) || (!requireIdentity && !reflect.DeepEqual(g, w)) {
			t.Fatalf("%s: handle %d = %v (present %v), want matching object %v (identity required: %v)", label, h, g, ok, w, requireIdentity)
		}
	}
	if got.inPath != want.inPath || !reflect.DeepEqual(got.path.pts, want.path.pts) || got.metaSet != want.metaSet ||
		!reflect.DeepEqual(got.clip, want.clip) || !reflect.DeepEqual(got.metaClip, want.metaClip) {
		t.Fatalf("%s: path/clip state differs: inPath=%v/%v pts=%d/%d metaSet=%v/%v", label, got.inPath, want.inPath, len(got.path.pts), len(want.path.pts), got.metaSet, want.metaSet)
	}
	if got.textOpts != want.textOpts || got.textRect != want.textRect || got.textRectValid != want.textRectValid ||
		got.textGraphicsMode != want.textGraphicsMode || math.Float32bits(got.textExScale) != math.Float32bits(want.textExScale) ||
		math.Float32bits(got.textEyScale) != math.Float32bits(want.textEyScale) || !reflect.DeepEqual(got.textDx, want.textDx) {
		t.Fatalf("%s: temporary text state differs", label)
	}
	if math.Float64bits(got.pixelScale) != math.Float64bits(want.pixelScale) {
		t.Fatalf("%s: pixelScale bits=%016x, want %016x", label, math.Float64bits(got.pixelScale), math.Float64bits(want.pixelScale))
	}
}

func TestStateRecordsSaveRestoreAllFields(t *testing.T) {
	A, B := stateTestDCStateRecordsA(), stateTestDCStateRecordsB()
	if len(A) != len(stateTestAllTypes()) || len(B) != len(stateTestAllTypes()) {
		t.Fatalf("recipes A=%d B=%d, want %d", len(A), len(B), len(stateTestAllTypes()))
	}
	baselineA, devA := stateTestWire(t, A...)
	stateTestNoDraw(t, devA)
	if baselineA.dc.stack != nil && len(baselineA.dc.stack) != 0 {
		t.Fatal("baseline A unexpectedly has saved states")
	}
	baselineB, devB := stateTestWire(t, B...)
	stateTestNoDraw(t, devB)
	if baselineB.dc.windowExt != (SizeL{CX: 9, CY: -12}) || baselineB.dc.viewExt != (SizeL{CX: 18, CY: 24}) {
		t.Fatalf("recipe B SCALE results window=%+v view=%+v, want {9,-12}/{18,24}", baselineB.dc.windowExt, baselineB.dc.viewExt)
	}
	if baselineA.dc.windowExt != (SizeL{CX: 49, CY: 9}) || baselineA.dc.viewExt != (SizeL{CX: -28, CY: -15}) {
		t.Fatalf("recipe A SCALE results window=%+v view=%+v, want {49,9}/{-28,-15}", baselineA.dc.windowExt, baselineA.dc.viewExt)
	}
	t.Run("SAVE then modify then RESTORE -1 restores all 23 records", func(t *testing.T) {
		recs := append([][]byte{}, A...)
		recs = append(recs, clipRecordExact(EMR_SAVEDC, nil))
		recs = append(recs, B...)
		mid, devMid := stateTestWire(t, recs...)
		stateTestNoDraw(t, devMid)
		// B must have modified the live state before the restore below.
		if stateTestWorldBits(mid.dc.world) == stateTestWorldBits(baselineA.dc.world) || mid.dc.windowExt != baselineB.dc.windowExt ||
			mid.dc.viewExt != baselineB.dc.viewExt || mid.dc.mapMode != MM_ANISOTROPIC || mid.dc.polyFillMode != ALTERNATE ||
			len(mid.dc.stack) != 1 {
			t.Fatalf("modified phase did not take effect: world=%+v window=%+v view=%+v map=%d fill=%d stack=%d", mid.dc.world, mid.dc.windowExt, mid.dc.viewExt, mid.dc.mapMode, mid.dc.polyFillMode, len(mid.dc.stack))
		}
		fullRecs := append(append([][]byte{}, recs...), clipRestoreRec(-1))
		restored, dev := stateTestWire(t, fullRecs...)
		stateTestNoDraw(t, dev)
		if len(restored.dc.stack) != 0 {
			t.Fatalf("stack depth after restoring the only snapshot = %d", len(restored.dc.stack))
		}
		stateTestNeedSameDC(t, "restore -1", &restored.dc, &baselineA.dc, false)
		// Check key target values explicitly so a symmetric comparator bug cannot hide a missed restore.
		if restored.dc.mapMode != MM_ISOTROPIC || restored.dc.bkMode != 2 || restored.dc.polyFillMode != WINDING ||
			restored.dc.rop2 != R2_XORPEN || restored.dc.stretchMode != 0x01020304 || restored.dc.textAlign != 0x11B ||
			restored.dc.miterLimit != 2.5 || restored.dc.mapperFlags != 0x11 || restored.dc.layout != 9 || restored.dc.icmMode != 4 ||
			restored.dc.arcDir != AD_CLOCKWISE || restored.dc.textBreakExtra != -123 || restored.dc.textJustification != -7 {
			t.Fatalf("explicit restored enum/signed values wrong: %+v", restored.dc)
		}
		if restored.dc.windowExt != (SizeL{49, 9}) || restored.dc.viewExt != (SizeL{-28, -15}) ||
			restored.dc.windowOrg != (PointL{-111, 222}) || restored.dc.viewOrg != (PointL{333, -444}) || restored.dc.brushOrg != (PointL{-555, 666}) {
			t.Fatalf("explicit restored geometry wrong: window=%+v view=%+v origins=%+v/%+v/%+v", restored.dc.windowExt, restored.dc.viewExt, restored.dc.windowOrg, restored.dc.viewOrg, restored.dc.brushOrg)
		}
		if restored.dc.textColor != (ColorRef{Red: 0x12, Green: 0x34, Blue: 0x56}) || restored.dc.bkColor != (ColorRef{Red: 0xED, Green: 0xCB, Blue: 0xA9}) {
			t.Fatalf("explicit restored colors wrong: text=%+v bk=%+v", restored.dc.textColor, restored.dc.bkColor)
		}
		if stateTestWorldBits(restored.dc.world) != stateTestWorldBits(baselineA.dc.world) || !restored.dc.hasWorld {
			t.Fatalf("explicit restored world wrong: %+v hasWorld=%v", restored.dc.world, restored.dc.hasWorld)
		}
		// The restored DC still maps like the original.
		gx, gy := restored.TransformPoint(PointL{3, -4})
		bx, by := baselineA.TransformPoint(PointL{3, -4})
		if gx != bx || gy != by {
			t.Fatalf("restored mapping (%v,%v) differs from baseline (%v,%v)", gx, gy, bx, by)
		}
	})
}

func TestStateRecordsSaveRestoreNestedStack(t *testing.T) {
	A, B := stateTestDCStateRecordsA(), stateTestDCStateRecordsB()
	baseA, _ := stateTestWire(t, A...)
	baseB, _ := stateTestWire(t, B...)
	save := clipRecordExact(EMR_SAVEDC, nil)

	// Build four distinct snapshots/current states: A saved, B saved, then
	// replace some fields with C and D. Using absolute assignments makes the
	// baseline for each level independently replayable from a fresh DC.
	C := append([][]byte{}, B...)
	C[0] = rawRec(EMR_SETMAPMODE, bU32(MM_ISOTROPIC))
	C[len(C)-1] = rawRec(EMR_SETTEXTJUSTIFICATION, bCat(bI32(11), bI32(22)))
	D := append([][]byte{}, A...)
	D[0] = rawRec(EMR_SETMAPMODE, bU32(MM_ANISOTROPIC))
	D[len(D)-1] = rawRec(EMR_SETTEXTJUSTIFICATION, bCat(bI32(33), bI32(44)))
	baseD, _ := stateTestWire(t, D...)
	baseC, _ := stateTestWire(t, C...)
	// Need snapshots at A, then C, then B? Stack saves happen after applying
	// each state: apply A, SAVE, apply C, SAVE, apply B, SAVE, then apply D.
	prefix := append(append(append(append(append([][]byte{}, A...), save), C...), save), B...)
	prefix = append(prefix, save)
	current := append(append([][]byte{}, prefix...), D...)

	// After applying D with three saves on the stack, the live DC equals D.
	eCur, _ := stateTestWire(t, current...)
	stateTestNeedSameDC(t, "live D", &eCur.dc, &baseD.dc, false)
	if len(eCur.dc.stack) != 3 {
		t.Fatalf("stack depth after three SAVEDC = %d, want 3", len(eCur.dc.stack))
	}

	// RESTORE -2 selects the second-newest snapshot: B. It must discard the
	// newer snapshot (C? stack is [A,C,B], -2 is C) -> index 3-2=1 => C.
	// Keep the expected selector explicit: stack[0]=A, stack[1]=C, stack[2]=B.
	rminus2 := append(append([][]byte{}, current...), clipRestoreRec(-2))
	e1, _ := stateTestWire(t, rminus2...)
	stateTestNeedSameDC(t, "restore -2 -> C", &e1.dc, &baseC.dc, false)
	if len(e1.dc.stack) != 1 {
		t.Fatalf("stack depth after RESTORE -2 = %d, want 1 (only A retained)", len(e1.dc.stack))
	}
	// Now only A remains below; RESTORE -1 reaches A and empties the stack.
	rnext := append(append([][]byte{}, rminus2...), clipRestoreRec(-1))
	e2, _ := stateTestWire(t, rnext...)
	stateTestNeedSameDC(t, "then restore -1 -> A", &e2.dc, &baseA.dc, false)
	if len(e2.dc.stack) != 0 {
		t.Fatalf("stack depth after restoring A = %d, want 0", len(e2.dc.stack))
	}

	// Restoring the top snapshot yields B and leaves [A,C].
	rtop := append(append([][]byte{}, current...), clipRestoreRec(-1))
	eTop, _ := stateTestWire(t, rtop...)
	stateTestNeedSameDC(t, "restore -1 -> B", &eTop.dc, &baseB.dc, false)
	if len(eTop.dc.stack) != 2 {
		t.Fatalf("stack depth after restoring top = %d, want 2", len(eTop.dc.stack))
	}
	// A relative selector beyond the remaining stack must fail without
	// consuming or altering the restored state.
	direct := playHarness(ParseOptions{Strict: true})
	stateTestPlayDirect(t, direct, current...)
	direct.idx, direct.off = 9, 123
	before := direct.dc.clone()
	type selectedObjects struct{ brush, pen, font, palette, colorSpace gdiObject }
	selection := func(dc *deviceContext) selectedObjects {
		return selectedObjects{dc.brush, dc.pen, dc.font, dc.palette, dc.colorSpace}
	}
	beforeSelected := selection(&direct.dc)
	beforeObjects := make(map[uint32]gdiObject, len(direct.dc.objects))
	for h, obj := range direct.dc.objects {
		beforeObjects[h] = obj
	}
	beforeStack := append([]deviceContext(nil), direct.dc.stack...)
	err := direct.playRecord(EMR_RESTOREDC, clipRestoreRec(-4))
	stateTestExpectError(t, err, ErrInvalidEMF, 123, 9, EMR_RESTOREDC)
	if len(direct.dc.stack) != 3 || len(direct.Diagnostics()) != 0 {
		t.Fatalf("failed RESTORE changed stack: %d diagnostics=%+v", len(direct.dc.stack), direct.Diagnostics())
	}
	// clone deep-copies objects, so use value comparison for it and check
	// the original pointer identities explicitly below.
	stateTestNeedSameDC(t, "after failed restore", &direct.dc, &before, false)
	if selection(&direct.dc) != beforeSelected || len(direct.dc.objects) != len(beforeObjects) {
		t.Fatal("failed restore replaced the live selection or object table")
	}
	for h, obj := range beforeObjects {
		if direct.dc.objects[h] != obj {
			t.Fatalf("failed restore replaced table object handle %d", h)
		}
	}
	for i := range beforeStack {
		stateTestNeedSameDC(t, "stack entry after failed restore", &direct.dc.stack[i], &beforeStack[i], true)
	}
	// Compatibility mode records a diagnostic, leaves the stack intact, and
	// a later valid restore still selects the original context.
	lax := playHarness(ParseOptions{Strict: false})
	stateTestPlayDirect(t, lax, current...)
	lax.idx, lax.off = 9, 123
	laxSelected := selection(&lax.dc)
	laxObjects := make(map[uint32]gdiObject, len(lax.dc.objects))
	for h, obj := range lax.dc.objects {
		laxObjects[h] = obj
	}
	laxStack := append([]deviceContext(nil), lax.dc.stack...)
	beforeLax := lax.dc.clone()
	if err := lax.playRecord(EMR_RESTOREDC, clipRestoreRec(-4)); err != nil {
		t.Fatalf("compat RESTORE returned error: %v", err)
	}
	ds := lax.Diagnostics()
	if len(ds) != 1 || ds[0].RecordType != EMR_RESTOREDC || ds[0].Offset != 123 || ds[0].RecordIndex != 9 || ds[0].Message == "" {
		t.Fatalf("compat RESTORE diagnostics=%+v", ds)
	}
	stateTestNeedSameDC(t, "compat failed restore", &lax.dc, &beforeLax, false)
	if selection(&lax.dc) != laxSelected || len(lax.dc.stack) != len(laxStack) {
		t.Fatal("compat failed restore replaced the live selection or stack")
	}
	for h, obj := range laxObjects {
		if lax.dc.objects[h] != obj {
			t.Fatalf("compat failed restore replaced table object handle %d", h)
		}
	}
	for i := range laxStack {
		stateTestNeedSameDC(t, "compat stack entry after failed restore", &lax.dc.stack[i], &laxStack[i], true)
	}
	stateTestContinueDirect(t, lax, clipRestoreRec(-2))
	stateTestNeedSameDC(t, "compat subsequent restore -2", &lax.dc, &baseC.dc, false)
	if len(lax.dc.stack) != 1 || len(lax.Diagnostics()) != 1 {
		t.Fatalf("compat valid restore stack=%d diagnostics=%+v", len(lax.dc.stack), lax.Diagnostics())
	}

}

func TestStateRecordsSaveRestorePreservesSpecialBits(t *testing.T) {
	miterPatterns := []uint32{0x80000000, 0x00000001, 0x7f800000, 0xff800000, 0x7fc12345, 0x7f800001}
	for _, p := range miterPatterns {
		t.Run("miter", func(t *testing.T) {
			savedMiter := rawRec(EMR_SETMITERLIMIT, bU32(p))
			otherMiter := rawRec(EMR_SETMITERLIMIT, bU32(math.Float32bits(9.5)))
			recs := [][]byte{savedMiter, clipRecordExact(EMR_SAVEDC, nil), otherMiter, clipRestoreRec(-1)}
			e, _ := stateTestWire(t, recs...)
			wantBits := math.Float64bits(float64(math.Float32frombits(p)))
			if got := math.Float64bits(e.dc.miterLimit); got != wantBits {
				t.Fatalf("miter payload %08x restored as float64 bits %016x, want %016x", p, got, wantBits)
			}
			// A fresh replay yields the same conversion; ensure the mid state had changed.
			mid, _ := stateTestWire(t, savedMiter, clipRecordExact(EMR_SAVEDC, nil), otherMiter)
			if mid.dc.miterLimit != 9.5 {
				t.Fatalf("modification did not apply: %v", mid.dc.miterLimit)
			}
		})
	}
	t.Run("world raw bits restored exactly", func(t *testing.T) {
		patterns := []uint32{0x80000000, 0x00000001, 0x7f800000, 0xff800000, 0x7fc12345, 0xffc54321}
		payload := bCat(bU32(patterns[0]), bU32(patterns[1]), bU32(patterns[2]), bU32(patterns[3]), bU32(patterns[4]), bU32(patterns[5]))
		savedWorld := rawRec(EMR_SETWORLDTRANSFORM, payload)
		other := XForm{M11: 2, M22: 3, Dx: 4, Dy: 5}
		recs := [][]byte{savedWorld, clipRecordExact(EMR_SAVEDC, nil), crdSetWorld(other), clipRestoreRec(-1)}
		e, _ := stateTestWire(t, recs...)
		want := [6]uint32{patterns[0], patterns[1], patterns[2], patterns[3], patterns[4], patterns[5]}
		if got := stateTestWorldBits(e.dc.world); got != want || !e.dc.hasWorld {
			t.Fatalf("restored world bits=%08x hasWorld=%v, want %08x true", got, e.dc.hasWorld, want)
		}
		mid, _ := stateTestWire(t, savedWorld, clipRecordExact(EMR_SAVEDC, nil), crdSetWorld(other))
		if stateTestWorldBits(mid.dc.world) != stateTestWorldBits(other) {
			t.Fatalf("world modification did not apply: %08x", stateTestWorldBits(mid.dc.world))
		}
	})
}

func stateTestObjectRecordsBase() [][]byte {
	palette := rawRec(EMR_CREATEPALETTE, bCat(bU32(4), bU16(logPaletteVersion), bU16(1), []byte{0, 10, 20, 30}))
	colorSpace := rawRec(EMR_CREATECOLORSPACE, bCat(bU32(5), make([]byte, 12)))
	return [][]byte{
		crdSolidBrush(1, 200, 30, 40),
		crdPen(2, 4, 10, 220, 30),
		crdFont(3, 14),
		palette,
		colorSpace,
		crdSelect(1),
		crdSelect(2),
		crdSelect(3),
		rawRec(EMR_SELECTPALETTE, bU32(4)),
		rawRec(EMR_SETCOLORSPACE, bU32(5)),
	}
}

func TestStateRecordsSaveRestoreObjectTable(t *testing.T) {
	save := clipRecordExact(EMR_SAVEDC, nil)
	baseRecs := stateTestObjectRecordsBase()
	base, devBase := stateTestWire(t, baseRecs...)
	stateTestNoDraw(t, devBase)
	// Keep the first playback pristine; staging the ignored deletion below
	// must not hide which objects were restored to the original table.
	original, _ := stateTestWire(t, baseRecs...)
	dcBase := &original.dc
	brush1, okB := dcBase.objects[1].(*brushObj)
	pen2, okP := dcBase.objects[2].(*penObj)
	font3, okF := dcBase.objects[3].(*fontObj)
	pal4, okPal := dcBase.objects[4].(*paletteObj)
	cs5, okCS := dcBase.objects[5].(*colorSpaceObj)
	if !okB || !okP || !okF || !okPal || !okCS || len(dcBase.objects) != 5 || dcBase.nextHandle != 5 {
		t.Fatalf("base table did not create all object kinds: len=%d next=%d", len(dcBase.objects), dcBase.nextHandle)
	}
	if dcBase.brush != brush1 || dcBase.pen != pen2 || dcBase.font != font3 || dcBase.palette != pal4 || dcBase.colorSpace != cs5 {
		t.Fatalf("base selection mismatch: brush=%p/%p pen=%p/%p font=%p/%p palette=%p/%p colorspace=%p/%p",
			dcBase.brush, brush1, dcBase.pen, pen2, dcBase.font, font3, dcBase.palette, pal4, dcBase.colorSpace, cs5)
	}
	if brush1.brush.Style != BS_SOLID || brush1.brush.Color != (ColorRef{Red: 200, Green: 30, Blue: 40, Reserved: 0}) || brush1.pattern != nil {
		t.Fatalf("brush1 = %+v pattern=%v", brush1.brush, brush1.pattern)
	}
	if pen2.width != 4 || pen2.style != PS_SOLID|PS_GEOMETRIC || pen2.extended || pen2.color != (ColorRef{Red: 10, Green: 220, Blue: 30}) {
		t.Fatalf("pen2 = %+v", pen2)
	}
	if font3.height != 14 || font3.weight != 400 || font3.face != "" {
		t.Fatalf("font3 = %+v", font3)
	}
	if len(pal4.entries) != 1 || pal4.entries[0] != (color.RGBA{R: 30, G: 20, B: 10, A: 255}) {
		t.Fatalf("pal4 entries = %v", pal4.entries)
	}
	if cs5.kind != EMR_CREATECOLORSPACE {
		t.Fatalf("cs5 kind = %#x", cs5.kind)
	}
	if len(base.Diagnostics()) != 0 {
		t.Fatalf("base diagnostics = %+v", base.Diagnostics())
	}

	// 删除当前选中的 pen2：句柄立即释放，所选画笔恢复默认，不影响其他类型的选择。
	direct := playHarness(ParseOptions{Strict: true})
	stateTestPlayDirect(t, direct, baseRecs...)
	stateTestContinueDirect(t, direct, crdSolidBrush(1, 1, 2, 3), crdSelect(1), crdDelete(2))
	if _, ok := direct.dc.objects[2]; ok || direct.dc.pen == nil || direct.dc.pen == pen2 || !reflect.DeepEqual(direct.dc.pen, stockPen(7)) {
		t.Fatalf("deleting selected pen2 did not restore default: pen=%+v", direct.dc.pen)
	}
	if direct.dc.pen.width != 1 || direct.dc.pen.style != PS_SOLID || direct.dc.pen.extended || direct.dc.pen.styleEntries != nil {
		t.Fatalf("restored default pen is not a plain solid black pen: %+v", direct.dc.pen)
	}
	if direct.dc.brush != direct.dc.objects[1] || direct.dc.font != direct.dc.objects[3] || direct.dc.palette != direct.dc.objects[4] || direct.dc.colorSpace != direct.dc.objects[5] {
		t.Fatal("deleting pen2 disturbed another object family's selection")
	}
	if direct.dc.nextHandle != 5 || len(direct.dc.objects) != 4 {
		t.Fatalf("after deleting pen2: next=%d len=%d", direct.dc.nextHandle, len(direct.dc.objects))
	}

	// Mutate every object family after saving: replace brush handle 1, select
	// stock pen/brush/font, delete the selected default pen2, create new handles
	// and switch palette/color space to newly created entries.
	modify := [][]byte{
		crdSolidBrush(1, 1, 2, 3), // same handle now denotes a different brush
		crdSelect(1),
		crdDelete(2), // selected pen: release handle and temporarily restore default pen
		rawRec(EMR_SELECTOBJECT, bU32(stockObjectFlag|8)),
		crdDelete(2), // repeated deletion of the released handle is harmless
		rawRec(EMR_SELECTOBJECT, bU32(stockObjectFlag|4)),
		rawRec(EMR_SELECTOBJECT, bU32(stockObjectFlag|0x0D)), // SYSTEM_FONT (0xA 是 OEM_FIXED_FONT，未近似选择)
		rawRec(EMR_CREATEPALETTE, bCat(bU32(7), bU16(logPaletteVersion), bU16(1), []byte{0, 3, 2, 1})),
		rawRec(EMR_SELECTPALETTE, bU32(7)),
		rawRec(EMR_CREATECOLORSPACE, bCat(bU32(8), make([]byte, 12))),
		rawRec(EMR_SETCOLORSPACE, bU32(8)),
	}
	midRecs := append(append([][]byte{}, baseRecs...), save)
	midRecs = append(midRecs, modify...)
	mid, devMid := stateTestWire(t, midRecs...)
	stateTestNoDraw(t, devMid)
	newBrush1, ok := mid.dc.objects[1].(*brushObj)
	if !ok || newBrush1.brush.Color != (ColorRef{Red: 1, Green: 2, Blue: 3}) || brush1.brush.Color != (ColorRef{Red: 200, Green: 30, Blue: 40}) {
		t.Fatalf("handle 1 was not replaced: %#v", mid.dc.objects[1])
	}
	// Check the replacement selection in the same playback where it happens;
	// later records in this stream deliberately switch to a stock brush.
	selectedReplacement, ok := direct.dc.objects[1].(*brushObj)
	if !ok || direct.dc.brush != selectedReplacement || selectedReplacement.brush.Color != (ColorRef{Red: 1, Green: 2, Blue: 3}) {
		t.Fatalf("select did not pick replacement brush: dc.brush=%p table=%p", direct.dc.brush, selectedReplacement)
	}
	if brush1.brush.Color != (ColorRef{Red: 200, Green: 30, Blue: 40}) {
		t.Fatal("replacing handle 1 mutated original brush1")
	}
	if _, stillThere := mid.dc.objects[2]; stillThere {
		t.Fatal("unselected pen2 was not deleted after switching to stock pen")
	}
	if mid.dc.pen == nil || mid.dc.pen.style != PS_NULL || mid.dc.pen.color != (ColorRef{}) {
		t.Fatalf("stock pen 8 not selected: %+v", mid.dc.pen)
	}
	selBrush := mid.dc.brush
	if selBrush == nil || selBrush.brush.Style != BS_SOLID || selBrush.brush.Color != (ColorRef{Red: 0, Green: 0, Blue: 0, Reserved: 255}) {
		t.Fatalf("stock black brush not selected: %+v", mid.dc.brush)
	}
	if mid.dc.font == nil || mid.dc.font.height != 12 || mid.dc.font.weight != 400 || mid.dc.font.face != "Microsoft YaHei" || font3.height != 14 {
		t.Fatalf("system stock font not selected: %+v", mid.dc.font)
	}
	pal7, ok := mid.dc.objects[7].(*paletteObj)
	if !ok || mid.dc.palette != pal7 || len(pal7.entries) != 1 || pal7.entries[0] != (color.RGBA{R: 1, G: 2, B: 3, A: 255}) {
		t.Fatalf("palette selection not switched to new handle 7: %#v", mid.dc.palette)
	}
	cs8, ok := mid.dc.objects[8].(*colorSpaceObj)
	if !ok || mid.dc.colorSpace != cs8 || cs8.kind != EMR_CREATECOLORSPACE {
		t.Fatalf("color space selection not switched to new handle 8: %#v", mid.dc.colorSpace)
	}
	if len(mid.dc.objects) != 6 || mid.dc.nextHandle != 8 {
		t.Fatalf("mid object table len=%d next=%d, want 6/8", len(mid.dc.objects), mid.dc.nextHandle)
	}
	// Handles present mid-stream: 1(new brush),3(font),4(palette),5(color space),7(new palette),8(new color space). Pen2 deleted; no object6 created.
	if _, ok := mid.dc.objects[6]; ok {
		t.Fatal("unexpected handle 6 in mid table")
	}

	// RESTORE -1 brings back all saved objects, selections and nextHandle;
	// later creations and handle replacement vanish from the table.
	restRecs := append(append([][]byte{}, midRecs...), clipRestoreRec(-1))
	restored, dev := stateTestWire(t, restRecs...)
	stateTestNoDraw(t, dev)
	dc := &restored.dc
	if !reflect.DeepEqual(dc.brush, brush1) || !reflect.DeepEqual(dc.pen, pen2) || !reflect.DeepEqual(dc.font, font3) || !reflect.DeepEqual(dc.palette, pal4) || !reflect.DeepEqual(dc.colorSpace, cs5) {
		t.Fatalf("restored selections: brush=%p/%p pen=%p/%p font=%p/%p palette=%p/%p cs=%p/%p", dc.brush, brush1, dc.pen, pen2, dc.font, font3, dc.palette, pal4, dc.colorSpace, cs5)
	}
	if len(dc.objects) != 5 || dc.nextHandle != 5 {
		t.Fatalf("restored table len=%d next=%d, want 5/5", len(dc.objects), dc.nextHandle)
	}
	for _, h := range []uint32{1, 2, 3, 4, 5} {
		if _, ok := dc.objects[h]; !ok {
			t.Fatalf("restored table missing handle %d", h)
		}
	}
	for _, h := range []uint32{7, 8} {
		if _, ok := dc.objects[h]; ok {
			t.Fatalf("restored table kept post-save handle %d", h)
		}
	}
	for _, h := range []uint32{1, 2, 3, 4, 5} {
		if !reflect.DeepEqual(dc.objects[h], dcBase.objects[h]) {
			t.Fatalf("restored handle %d value differs from initial object: %+v vs %+v", h, dc.objects[h], dcBase.objects[h])
		}
	}
	// RESTORE returns an independently cloned object graph: every selected
	// field must alias its restored map entry, not the source playback's object.
	restoredBrush, okB := dc.objects[1].(*brushObj)
	restoredPen, okP := dc.objects[2].(*penObj)
	restoredFont, okF := dc.objects[3].(*fontObj)
	restoredPal, okPal := dc.objects[4].(*paletteObj)
	restoredCS, okCS := dc.objects[5].(*colorSpaceObj)
	if !okB || !okP || !okF || !okPal || !okCS {
		t.Fatalf("restored objects have wrong dynamic types: %#v", dc.objects)
	}
	if dc.brush != restoredBrush || dc.pen != restoredPen || dc.font != restoredFont || dc.palette != restoredPal || dc.colorSpace != restoredCS {
		t.Fatal("restored selection is not linked to its own restored object table")
	}
	if restoredBrush == brush1 || restoredPen == pen2 || restoredFont == font3 || restoredPal == pal4 || restoredCS == cs5 {
		t.Fatal("restored object graph shares object pointers with its original playback")
	}
	if restoredPal.entries[0] != (color.RGBA{R: 30, G: 20, B: 10, A: 255}) || restoredCS.kind != EMR_CREATECOLORSPACE {
		t.Fatalf("restored palette/color space values = %v / %#x", restoredPal.entries, restoredCS.kind)
	}
	if len(dc.stack) != 0 || len(restored.Diagnostics()) != 0 {
		t.Fatalf("restored stack=%d diagnostics=%+v", len(dc.stack), restored.Diagnostics())
	}
	// Restored objects retain their original values (handle 1 is red 200/30/40 again).
	if got := dc.objects[1].(*brushObj).brush.Color; got != (ColorRef{Red: 200, Green: 30, Blue: 40}) {
		t.Fatalf("restored brush1 color=%+v", got)
	}

	// The restored table is a separate map from any snapshot still on the
	// stack. SAVE after mutation, create handle 9, restore to that snapshot,
	// then confirm the older snapshot is unaffected by editing the live map.
	deepRecs := append([][]byte{}, baseRecs...)
	deepRecs = append(deepRecs, save, crdSolidBrush(1, 9, 8, 7)) // snapshot A still has original brush1
	deepRecs = append(deepRecs, save)                            // snapshot B has replaced brush1
	deepRecs = append(deepRecs, crdSolidBrush(9, 5, 6, 7), crdSelect(9))
	deepRecs = append(deepRecs, clipRestoreRec(-1)) // back to B: table has replaced brush1, no 9, stack [A]
	eB, _ := stateTestWire(t, deepRecs...)
	if len(eB.dc.stack) != 1 || len(eB.dc.objects) != 5 {
		t.Fatalf("after restore to B: stack=%d objects=%d", len(eB.dc.stack), len(eB.dc.objects))
	}
	if _, has9 := eB.dc.objects[9]; has9 {
		t.Fatal("restore to B retained post-save handle 9")
	}
	if eB.dc.objects[1].(*brushObj).brush.Color != (ColorRef{Red: 9, Green: 8, Blue: 7}) || brush1.brush.Color != (ColorRef{Red: 200, Green: 30, Blue: 40}) {
		t.Fatalf("snapshot B did not retain replaced brush: %+v", eB.dc.objects[1])
	}
	// Snapshot A below on the stack still contains the original brush value.
	savedA := eB.dc.stack[0]
	aBrush := savedA.objects[1].(*brushObj)
	aPen := savedA.objects[2].(*penObj)
	aFont := savedA.objects[3].(*fontObj)
	aPal := savedA.objects[4].(*paletteObj)
	aCS := savedA.objects[5].(*colorSpaceObj)
	if !reflect.DeepEqual(aBrush, brush1) || aBrush == brush1 || aBrush.brush.Color != (ColorRef{Red: 200, Green: 30, Blue: 40}) || aPen == pen2 || !reflect.DeepEqual(aPen, pen2) {
		t.Fatal("snapshot A lost original brushes after later replacement")
	}
	if savedA.brush != aBrush || savedA.pen != aPen || savedA.font != aFont || savedA.palette != aPal || savedA.colorSpace != aCS {
		t.Fatal("snapshot A's selections are not linked to its own table")
	}
	// Editing the live map must not mutate snapshot A's map.
	delete(eB.dc.objects, 3)
	eB.dc.objects[42] = &paletteObj{}
	if _, ok := eB.dc.stack[0].objects[3]; !ok {
		t.Fatal("live map deletion leaked into saved snapshot A")
	}
	if _, ok := eB.dc.stack[0].objects[42]; ok {
		t.Fatal("live map insertion leaked into saved snapshot A")
	}
	stateTestPlayDirect(t, eB, clipRestoreRec(-1))
	if len(eB.dc.stack) != 0 || len(eB.dc.objects) != 5 || eB.dc.objects[1] != aBrush {
		t.Fatalf("restore A after live map edits: stack=%d objects=%d brush=%v", len(eB.dc.stack), len(eB.dc.objects), eB.dc.objects[1])
	}
	if eB.dc.brush != aBrush || eB.dc.pen != aPen || eB.dc.font != aFont || eB.dc.palette != aPal || eB.dc.colorSpace != aCS {
		t.Fatal("restore A did not reselect original objects")
	}
}
