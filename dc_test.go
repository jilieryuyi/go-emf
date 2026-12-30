package emf

import (
	"image"
	"image/color"
	"reflect"
	"testing"
)

func TestDCCloneSaveRestore(t *testing.T) {
	dc := newDeviceContext()
	dc.objects[1] = &brushObj{brush: LogBrush{Style: BS_SOLID, Color: ColorRef{Red: 9}}}
	dc.clip = &regionObj{rects: []RectL{{0, 0, 5, 5}}}
	dc.path.moveTo(PointL{1, 1})
	dc.path.lineTo(PointL{2, 2})
	dc.miterLimit = 4
	dc.saveDC()
	dc.saveDC()
	if len(dc.stack) != 2 {
		t.Fatalf("stack = %d", len(dc.stack))
	}

	// The clone must be deep for objects, clip and path.
	cp := dc.clone()
	if len(cp.objects) != 1 || cp.objects[1] == nil {
		t.Fatalf("clone objects = %#v", cp.objects)
	}
	if cp.clip == dc.clip || len(cp.clip.rects) != 1 {
		t.Fatalf("clone clip = %#v", cp.clip)
	}
	if len(cp.path.pts) != 2 {
		t.Fatalf("clone path = %#v", cp.path.pts)
	}
	if cp.stack != nil {
		t.Fatalf("clone stack = %#v", cp.stack)
	}
	// A nil clip clones to nil.
	dc.clip = nil
	if cp2 := dc.clone(); cp2.clip != nil {
		t.Fatalf("clone nil clip = %#v", cp2.clip)
	}

	// restoreDC with an empty stack fails.
	empty := newDeviceContext()
	if empty.restoreDC(-1) {
		t.Fatal("restore on empty stack succeeded")
	}
	// Relative restore (-1) restores the most recent save.
	dc.miterLimit = 99
	if !dc.restoreDC(-1) {
		t.Fatal("restoreDC(-1) failed")
	}
	if dc.miterLimit != 4 {
		t.Fatalf("miterLimit = %v", dc.miterLimit)
	}
	if len(dc.stack) != 1 {
		t.Fatalf("stack after restore = %d", len(dc.stack))
	}
	// Absolute restore (0) pulls the first entry and drops the rest.
	dc.miterLimit = 7
	dc.saveDC()
	dc.saveDC()
	if !dc.restoreDC(0) {
		t.Fatal("restoreDC(0) failed")
	}
	if len(dc.stack) != 0 {
		t.Fatalf("stack after absolute restore = %d", len(dc.stack))
	}
	// Out-of-range indices fail.
	dc.saveDC()
	if dc.restoreDC(5) {
		t.Fatal("restoreDC(5) succeeded")
	}
	if dc.restoreDC(-5) {
		t.Fatal("restoreDC(-5) succeeded")
	}
}

func TestStockBrushAndPen(t *testing.T) {
	for id := uint32(0); id <= 5; id++ {
		b := stockBrush(id)
		if id == 5 && b.brush.Style != BS_NULL {
			t.Fatalf("brush %d style = %d", id, b.brush.Style)
		}
		if id != 5 && b.brush.Style != BS_SOLID {
			t.Fatalf("brush %d style = %d", id, b.brush.Style)
		}
	}
	if b := stockBrush(42); b.brush.Style != BS_NULL {
		t.Fatalf("out-of-range brush = %#v", b)
	}
	if p := stockPen(6); p.color.Red != 255 || p.style != PS_SOLID {
		t.Fatalf("white pen = %#v", p)
	}
	if p := stockPen(7); p.color != (ColorRef{}) || p.style != PS_SOLID {
		t.Fatalf("black pen = %#v", p)
	}
	if p := stockPen(8); p.style != PS_NULL {
		t.Fatalf("null pen = %#v", p)
	}
	if p := stockPen(99); p.style != PS_SOLID || p.width != 1 {
		t.Fatalf("default pen = %#v", p)
	}
}

func TestDCObjectLifecycle(t *testing.T) {
	dc := newDeviceContext()
	// createObject respects maxObjects and allows overwriting an existing handle.
	if err := dc.createObject(1, &brushObj{}, 1); err != nil {
		t.Fatalf("create first = %v", err)
	}
	if err := dc.createObject(2, &brushObj{}, 1); err == nil {
		t.Fatal("exceeded MaxObjects without error")
	}
	if err := dc.createObject(1, &brushObj{}, 1); err != nil {
		t.Fatalf("overwrite existing = %v", err)
	}
	// maxObjects <= 0 disables the limit.
	if err := dc.createObject(3, &penObj{}, 0); err != nil {
		t.Fatalf("unlimited create = %v", err)
	}
	if dc.nextHandle != 3 {
		t.Fatalf("nextHandle = %d", dc.nextHandle)
	}

	// deleteObject rejects unknown handles but removes the object and restores
	// the default stock object for that family when the selected object is deleted.
	if dc.deleteObject(99) {
		t.Fatal("deleted unknown handle")
	}
	br := &brushObj{brush: LogBrush{Style: BS_SOLID, Color: ColorRef{Red: 1}}}
	dc.objects[10] = br
	dc.selectObject(10)
	if !dc.deleteObject(10) {
		t.Fatal("delete selected brush failed")
	}
	if _, ok := dc.objects[10]; ok {
		t.Fatal("selected brush still in table")
	}
	if dc.brush == br || dc.brush == nil || dc.brush.brush.Style != BS_SOLID || dc.brush.brush.Color.Red != 255 {
		t.Fatalf("default white brush not restored: %+v", dc.brush)
	}
	pn := &penObj{width: 2, style: PS_SOLID}
	dc.objects[11] = pn
	dc.selectObject(11)
	if !dc.deleteObject(11) {
		t.Fatal("delete selected pen failed")
	}
	if dc.pen == pn || dc.pen == nil || dc.pen.style != PS_SOLID {
		t.Fatalf("default black pen not restored: %+v", dc.pen)
	}
	fn := &fontObj{height: 10, face: "Arial"}
	dc.objects[12] = fn
	dc.selectObject(12)
	if !dc.deleteObject(12) {
		t.Fatal("delete selected font failed")
	}
	if dc.font != nil {
		t.Fatalf("default font not restored: %+v", dc.font)
	}
	pal := &paletteObj{}
	dc.objects[13] = pal
	dc.selectObject(13)
	if !dc.deleteObject(13) {
		t.Fatal("delete selected palette failed")
	}
	if dc.palette != nil {
		t.Fatalf("default palette not restored: %+v", dc.palette)
	}
	cs := &colorSpaceObj{kind: EMR_CREATECOLORSPACE}
	dc.objects[14] = cs
	dc.selectObject(14)
	if !dc.deleteObject(14) {
		t.Fatal("delete selected color space failed")
	}
	if dc.colorSpace != nil {
		t.Fatalf("default color space not restored: %+v", dc.colorSpace)
	}
	// A non-selected object deletes cleanly.
	dc.objects[15] = &colorSpaceObj{}
	if !dc.deleteObject(15) {
		t.Fatal("delete unselected object failed")
	}
	// Selecting stock palette objects is supported; DC_BRUSH/DC_PEN use a
	// fresh default white/black object, independent of background/text colors.
	dc.bkColor = ColorRef{Red: 77, Green: 66, Blue: 55}
	dc.textColor = ColorRef{Red: 88, Green: 99, Blue: 11}
	const flag = stockObjectFlag
	for _, c := range []struct {
		id   uint32
		want bool
	}{
		{flag | 0x0F, true},
		{flag | 0x12, true},
		{flag | 0x13, true},
		{flag | 0x0B, false},
		{flag | 0x0C, false},
	} {
		if got := dc.selectObject(c.id); got != c.want {
			t.Fatalf("selectObject(%#x) = %v, want %v", c.id, got, c.want)
		}
	}
	if !reflect.DeepEqual(dc.brush, stockBrush(0)) || !reflect.DeepEqual(dc.pen, stockPen(7)) {
		t.Fatalf("DC stock defaults brush=%+v pen=%+v", dc.brush, dc.pen)
	}
}

func TestSelectObjectVariants(t *testing.T) {
	const flag = stockObjectFlag
	cases := []struct {
		id   uint32
		want bool
	}{
		{flag | 0, true},
		{flag | 1, true},
		{flag | 4, true},
		{flag | 5, true},
		{flag | 6, true},
		{flag | 8, true},
		{flag | 10, true},
		{flag | 11, false},
	}
	for _, c := range cases {
		dc := newDeviceContext()
		if got := dc.selectObject(c.id); got != c.want {
			t.Fatalf("selectObject(%#x) = %v, want %v", c.id, got, c.want)
		}
	}
	dc := newDeviceContext()
	if dc.selectObject(77) {
		t.Fatal("selected missing handle")
	}
	dc.objects[20] = &brushObj{brush: LogBrush{Style: BS_SOLID}}
	dc.objects[21] = &penObj{}
	dc.objects[22] = &fontObj{}
	dc.objects[23] = &paletteObj{}
	dc.objects[24] = &colorSpaceObj{}
	dc.objects[25] = &regionObj{}
	for _, h := range []uint32{20, 21, 22, 23, 24} {
		if !dc.selectObject(h) {
			t.Fatalf("selectObject(%d) failed", h)
		}
	}
	if dc.selectObject(25) {
		t.Fatal("region should not be selectable")
	}
	if dc.brush == nil || dc.pen == nil || dc.font == nil || dc.palette == nil || dc.colorSpace == nil {
		t.Fatal("selectObject did not assign all fields")
	}
}

func TestDCColorHelpers(t *testing.T) {
	dc := newDeviceContext()
	dc.bkColor = ColorRef{Red: 5, Green: 6, Blue: 7}
	// nil brush and null brush fall back to the background colour.
	dc.brush = nil
	if got := dc.brushColor(); got != (color.RGBA{R: 5, G: 6, B: 7, A: 255}) {
		t.Fatalf("brushColor nil = %#v", got)
	}
	dc.brush = stockBrush(5)
	if got := dc.brushColor(); got != (color.RGBA{R: 5, G: 6, B: 7, A: 255}) {
		t.Fatalf("brushColor null = %#v", got)
	}
	dc.brush = &brushObj{brush: LogBrush{Style: BS_SOLID, Color: ColorRef{Red: 1, Green: 2, Blue: 3}}}
	if got := dc.brushColor(); got != (color.RGBA{R: 1, G: 2, B: 3, A: 255}) {
		t.Fatalf("brushColor solid = %#v", got)
	}

	// Pattern brushes tile relative to brushOrg.
	pattern := image.NewRGBA(image.Rect(0, 0, 2, 2))
	pattern.SetRGBA(0, 0, color.RGBA{R: 10, A: 255})
	pattern.SetRGBA(1, 1, color.RGBA{G: 20, A: 255})
	dc.brush = &brushObj{pattern: pattern}
	dc.brushOrg = PointL{X: 1, Y: 0}
	if got := dc.brushColorAt(1, 0); got != (color.RGBA{R: 10, A: 255}) {
		t.Fatalf("brushColorAt(1,0) = %#v", got)
	}
	if got := dc.brushColorAt(-1, -2); got != (color.RGBA{R: 10, A: 255}) {
		t.Fatalf("brushColorAt(-1,-2) = %#v", got)
	}
	// Degenerate pattern bounds fall back to the flat colour.
	dc.brush = &brushObj{pattern: image.NewRGBA(image.Rect(0, 0, 0, 0))}
	if got := dc.brushColorAt(0, 0); got != (color.RGBA{A: 255}) {
		t.Fatalf("brushColorAt empty pattern = %#v", got)
	}
	dc.brush = nil
	if got := dc.brushColorAt(0, 0); got != (color.RGBA{R: 5, G: 6, B: 7, A: 255}) {
		t.Fatalf("brushColorAt nil = %#v", got)
	}

	if modPositive(-1, 4) != 3 {
		t.Fatalf("modPositive(-1,4) = %d", modPositive(-1, 4))
	}
	if modPositive(7, 0) != 0 {
		t.Fatal("modPositive with m=0 should be 0")
	}
	if modPositive(9, 4) != 1 {
		t.Fatalf("modPositive(9,4) = %d", modPositive(9, 4))
	}

	// Every ROP2 mode plus the default.
	brush := color.RGBA{R: 0xF0, G: 0x0F, B: 0xAA, A: 255}
	dest := color.RGBA{R: 0x33, G: 0xCC, B: 0x55, A: 255}
	modes := []uint32{
		R2_BLACK, R2_WHITE, R2_NOP, R2_NOT, R2_COPYPEN, R2_NOTCOPYPEN,
		R2_MASKPEN, R2_MASKNOTPEN, R2_MASKPENNOT, R2_NOTMASKPEN,
		R2_MERGEPEN, R2_MERGENOTPEN, R2_MERGEPENNOT, R2_NOTMERGEPEN,
		R2_XORPEN, R2_NOTXORPEN, 999,
	}
	for _, m := range modes {
		if got := applyROP2(m, brush, dest); got.A != 255 {
			t.Fatalf("applyROP2(%d) alpha = %d", m, got.A)
		}
	}
	if got := applyROP2(R2_BLACK, brush, dest); got != (color.RGBA{A: 255}) {
		t.Fatalf("R2_BLACK = %#v", got)
	}
	if got := applyROP2(R2_NOP, brush, dest); got != dest {
		t.Fatalf("R2_NOP = %#v", got)
	}
	if got := applyROP2(R2_COPYPEN, brush, dest); got != brush {
		t.Fatalf("R2_COPYPEN = %#v", got)
	}
}

func TestDCPenBrushState(t *testing.T) {
	dc := newDeviceContext()
	if !dc.hasBrush() || !dc.hasPen() {
		t.Fatal("fresh DC should have brush and pen")
	}
	dc.brush = nil
	if dc.hasBrush() {
		t.Fatal("nil brush reported present")
	}
	dc.brush = stockBrush(5)
	if dc.hasBrush() {
		t.Fatal("null brush reported present")
	}
	dc.brush = &brushObj{pattern: image.NewRGBA(image.Rect(0, 0, 1, 1))}
	if !dc.hasBrush() {
		t.Fatal("pattern brush reported absent")
	}
	dc.pen = &penObj{style: PS_NULL}
	if dc.hasPen() {
		t.Fatal("PS_NULL pen reported present")
	}
	dc.pen = nil
	if dc.hasPen() {
		t.Fatal("nil pen reported present")
	}
	// penColor falls back to opaque black for nil or null pens.
	dc.pen = nil
	if got := dc.penColor(); got != (color.RGBA{A: 255}) {
		t.Fatalf("penColor nil = %#v", got)
	}
	dc.pen = &penObj{style: PS_NULL, color: ColorRef{Red: 255}}
	if got := dc.penColor(); got != (color.RGBA{A: 255}) {
		t.Fatalf("penColor null = %#v", got)
	}
	dc.pen = &penObj{style: PS_SOLID, color: ColorRef{Red: 1, Green: 2, Blue: 3}}
	if got := dc.penColor(); got != (color.RGBA{R: 1, G: 2, B: 3, A: 255}) {
		t.Fatalf("penColor = %#v", got)
	}

	// penWidth scales with the DC transform and clamps to at least 1.
	dc.pen = &penObj{width: 5, style: PS_SOLID}
	dc.windowExt = SizeL{CX: 10, CY: 10}
	dc.viewExt = SizeL{CX: 20, CY: 20}
	if w := dc.penWidth(); w != 10 {
		t.Fatalf("penWidth scaled = %v", w)
	}
	dc.windowExt = SizeL{CX: 100, CY: 100}
	dc.viewExt = SizeL{CX: 1, CY: 1}
	if w := dc.penWidth(); w != 1 {
		t.Fatalf("penWidth clamp = %v", w)
	}
	// penWidth with a zero-width pen uses 1 logical unit.
	dc.pen = &penObj{width: 0, style: PS_SOLID}
	dc.windowExt = SizeL{CX: 1, CY: 1}
	dc.viewExt = SizeL{CX: 4, CY: 4}
	if w := dc.penWidth(); w != 4 {
		t.Fatalf("penWidth default = %v", w)
	}
}

func TestDCToDeviceTransform(t *testing.T) {
	dc := newDeviceContext()
	dc.windowExt = SizeL{CX: 100, CY: 50}
	dc.viewExt = SizeL{CX: 200, CY: 100}
	dc.windowOrg = PointL{X: 10, Y: 5}
	dc.viewOrg = PointL{X: 3, Y: 4}
	x, y := dc.toDevice(10, 5)
	if x != 3 || y != 4 {
		t.Fatalf("origin map = %v,%v", x, y)
	}
	x, y = dc.toDevice(20, 15)
	if x != 23 || y != 24 {
		t.Fatalf("scaled map = %v,%v", x, y)
	}
	// World transform is applied before window/viewport mapping.
	dc.hasWorld = true
	dc.world = XForm{M11: 2, M12: 0, M21: 0, M22: 3, Dx: 1, Dy: 2}
	x, y = dc.toDevice(0, 0)
	if x != -15 || y != -2 {
		t.Fatalf("world map = %v,%v", x, y)
	}
	// Zero window/view extents are treated as 1.
	dc.hasWorld = false
	dc.windowOrg = PointL{}
	dc.viewOrg = PointL{}
	dc.windowExt = SizeL{}
	dc.viewExt = SizeL{}
	if x, y := dc.toDevice(5, 6); x != 5 || y != 6 {
		t.Fatalf("zero ext map = %v,%v", x, y)
	}
	// pixelScale > 1 multiplies the result.
	dc.pixelScale = 2
	if x, y := dc.toDevice(5, 6); x != 10 || y != 12 {
		t.Fatalf("pixelScale map = %v,%v", x, y)
	}
	dc.pixelScale = 1
	if x, y := dc.toDevicePoint(PointL{X: 5, Y: 6}); x != 5 || y != 6 {
		t.Fatalf("toDevicePoint = %v,%v", x, y)
	}
}
