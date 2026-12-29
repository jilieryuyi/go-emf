package emf

import (
	"testing"
)

func resetBackendArcProbe(p *renderProbe) {
	p.pathOps = nil
	p.fills = nil
	p.fillStrokes = nil
	p.strokes = 0
}

func TestRenderBackendArcEvenOddAndOutline(t *testing.T) {
	b, p := newBackendProbe()
	r := RectL{Left: 0, Top: 0, Right: 100, Bottom: 100}
	start := PointL{X: 100, Y: 50}
	end := PointL{X: 50, Y: 100}
	setBackendBrush(b, BS_SOLID, ColorRef{255, 0, 0, 0})
	setBackendPen(b, PS_SOLID, 1, ColorRef{0, 0, 255, 0})

	for _, kind := range []int{arcPie, arcChord} {
		p.pathOps = nil
		b.drawArc(r, start, end, kind)
		if len(p.pathOps) < 4 || p.pathOps[0] != "M 100,50" {
			t.Fatalf("kind %d path start=%v", kind, p.pathOps)
		}
		if kind == arcPie {
			if got := p.pathOps[len(p.pathOps)-2:]; got[0] != "L 50,50" || got[1] != "Z" {
				t.Fatalf("pie closing ops=%v, want center line, close", p.pathOps[len(p.pathOps)-5:])
			}
		} else if got := p.pathOps[len(p.pathOps)-1]; got != "Z" {
			t.Fatalf("chord closing op=%q, want close", got)
		}
	}

	// Both fill-only and fill+stroke honor PolyFillMode in arc paths.
	for _, mode := range []struct {
		name string
		val  uint32
		eodd bool
	}{
		{"alternate", ALTERNATE, true},
		{"winding", WINDING, false},
	} {
		b.emf.dc.polyFillMode = mode.val
		p.fills, p.fillStrokes = nil, nil
		b.drawArc(r, start, end, arcPie)
		if len(p.fills) != 0 || len(p.fillStrokes) != 1 || p.fillStrokes[0] != mode.eodd {
			t.Fatalf("%s fill+stroke fill=%v bools=%v, want %v", mode.name, p.fills, p.fillStrokes, mode.eodd)
		}
		setBackendPen(b, PS_NULL, 1, ColorRef{})
		p.fills, p.fillStrokes = nil, nil
		b.drawArc(r, start, end, arcChord)
		if len(p.fills) != 1 || p.fills[0] != mode.eodd || len(p.fillStrokes) != 0 {
			t.Fatalf("%s fill-only fills=%v bools=%v, want %v", mode.name, p.fills, p.fillStrokes, mode.eodd)
		}
		setBackendPen(b, PS_SOLID, 1, ColorRef{0, 0, 255, 0})
	}

	// Open arc never fills, only strokes with the pen.
	p.pathOps, p.fills, p.fillStrokes, p.strokes = nil, nil, nil, 0
	b.drawArc(r, start, end, arcOpen)
	if p.strokes != 1 || len(p.fills) != 0 || len(p.fillStrokes) != 0 {
		t.Fatalf("open arc strokes=%d fills=%v fillStrokes=%v", p.strokes, p.fills, p.fillStrokes)
	}
	if len(p.pathOps) < 3 || p.pathOps[0] != "M 100,50" {
		t.Fatalf("open arc ops=%v", p.pathOps)
	}
	for _, op := range p.pathOps {
		if op == "Z" || op == "end" {
			t.Fatalf("open arc unexpectedly closed path: %v", p.pathOps)
		}
	}

	// Direction affects emitted path geometry.
	b.emf.dc.arcDir = AD_COUNTERCLOCKWISE
	p.pathOps, p.strokes = nil, 0
	b.drawArc(r, start, end, arcOpen)
	ccw := append([]string(nil), p.pathOps...)
	b.emf.dc.arcDir = AD_CLOCKWISE
	p.pathOps, p.strokes = nil, 0
	b.drawArc(r, start, end, arcOpen)
	cw := append([]string(nil), p.pathOps...)
	if len(cw) >= len(ccw) || cw[0] != ccw[0] || cw[len(cw)-1] != ccw[len(ccw)-1] {
		t.Fatalf("direction paths ccw=%v cw=%v", ccw, cw)
	}

	// Without brush or pen the pending path is ended, not filled or stroked.
	setBackendBrush(b, BS_NULL, ColorRef{})
	setBackendPen(b, PS_NULL, 1, ColorRef{})
	p.pathOps, p.fills, p.fillStrokes, p.strokes = nil, nil, nil, 0
	b.drawArc(r, start, end, arcPie)
	if len(p.pathOps) == 0 || p.pathOps[len(p.pathOps)-1] != "end" || len(p.fills) != 0 || len(p.fillStrokes) != 0 || p.strokes != 0 {
		t.Fatalf("pie with null brush+pen ops=%v fills=%v fillStrokes=%v strokes=%d", p.pathOps, p.fills, p.fillStrokes, p.strokes)
	}

	// Nil receiver/device/EMF are safe.
	(&RenderBackend{}).drawArc(r, start, end, arcPie)
	(&RenderBackend{dev: p}).drawArc(r, start, end, arcPie)
	(&RenderBackend{emf: b.emf}).drawArc(r, start, end, arcPie)
}
