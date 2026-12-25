package emf

import (
	"testing"
)

func TestApplyModifyWorldModes(t *testing.T) {
	e := &EMF{dc: *newDeviceContext()}
	// MS-EMF §2.1.24：mode=2 为 LEFTMULTIPLY，不得当 IDENTITY 丢弃。
	scale := XForm{M11: 0.0625, M22: 0.0625}
	e.applyModifyWorld(scale, 2)
	if !e.dc.hasWorld || e.dc.world.M11 != 0.0625 || e.dc.world.M22 != 0.0625 {
		t.Fatalf("LEFTMULTIPLY: got has=%v world=%+v", e.dc.hasWorld, e.dc.world)
	}
	e.applyModifyWorld(XForm{}, 1)
	if e.dc.hasWorld {
		t.Fatal("IDENTITY should clear hasWorld")
	}
	e.applyModifyWorld(XForm{M11: 2, M22: 3, Dx: 4, Dy: 5}, 4)
	if e.dc.world.M11 != 2 || e.dc.world.Dx != 4 {
		t.Fatalf("MWT_SET: got %+v", e.dc.world)
	}
}
