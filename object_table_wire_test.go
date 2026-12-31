package emf

import (
	"encoding/binary"
	"errors"
	"reflect"
	"testing"
)

// objTWireLayout derives the physical positions produced by buildEMF. Each
// supplied record must already match its declared on-wire length.
func objTWireLayout(t *testing.T, recs ...[]byte) []RecordInfo {
	t.Helper()
	off := int64(88)
	idx := 2
	out := make([]RecordInfo, 0, len(recs))
	for i, rec := range recs {
		if len(rec) < 8 || int(binary.LittleEndian.Uint32(rec[4:8])) != len(rec) {
			t.Fatalf("record %d has an incompatible physical length", i)
		}
		typ := binary.LittleEndian.Uint32(rec[:4])
		out = append(out, RecordInfo{Index: idx, Offset: off, Type: typ, Size: len(rec), Name: RecordName(typ)})
		off += int64(len(rec))
		idx++
	}
	return out
}

func objTWireRGB(r, g, b byte) [3]float64 {
	return [3]float64{float64(r) / 255, float64(g) / 255, float64(b) / 255}
}

func objTPlayProbe(t *testing.T, data []byte, opts ParseOptions) (p *renderProbe, e *EMF, playErr error) {
	t.Helper()
	p = &renderProbe{}
	e, err := ParseWithOptions(data, NewRenderBackend(p), opts)
	if err != nil {
		t.Fatalf("ParseWithOptions: %v", err)
	}
	return p, e, e.Play()
}

func objTExpectWireError(t *testing.T, err, kind error, at RecordInfo) {
	t.Helper()
	stateTestExpectError(t, err, kind, at.Offset, at.Index, at.Type)
}

// TestObjectTableWireReplay exercises the four object records in complete,
// structurally valid buildEMF streams. Semantic failures happen during Play,
// not in the structural scan. Compatibility recovery below deliberately uses
// only aligned, scannable records so it does not claim recovery from a broken
// record framing.
func TestObjectTableWireReplay(t *testing.T) {
	redBrush := objTBrushRec(11, BS_SOLID, objTColor(0xE1, 0x31, 0x41, 0), 0)
	bluePen := objTPenRec(12, PS_GEOMETRIC|PS_SOLID, 3, 0, objTColor(0x11, 0x72, 0xE2, 0))
	drawA := extRenderRect(10, 20, 110, 70)

	t.Run("strict semantic rejection is positioned and atomic", func(t *testing.T) {
		badCases := []struct {
			name string
			rec  []byte
		}{
			{"brush reserved byte", objTBrushRec(11, BS_SOLID, objTColor(0xE1, 0x31, 0x41, 0x03), 0)},
			{"pen geometric alternate", objTPenRec(12, PS_GEOMETRIC|PS_ALTERNATE, 2, 0, objTColor(0x11, 0x72, 0xE2, 0))},
			{"select missing handle", objTSelectRec(23)},
			{"delete stock handle", objTDeleteRec(stockObjectFlag | 0x0D)},
		}
		for _, tc := range badCases {
			t.Run(tc.name, func(t *testing.T) {
				recs := [][]byte{redBrush, bluePen, objTSelectRec(11), objTSelectRec(12), tc.rec, drawA}
				layout := objTWireLayout(t, recs...)
				data := buildEMF(recs...)
				original := append([]byte(nil), data...)
				dev := &recDevice{}
				opts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail}
				e, err := ParseWithOptions(data, dev, opts)
				if err != nil || e == nil {
					t.Fatalf("structurally valid stream rejected by Parse: e=%v err=%v", e != nil, err)
				}
				if len(e.Diagnostics()) != 0 {
					t.Fatalf("Parse emitted playback diagnostics: %+v", e.Diagnostics())
				}
				err = e.Play()
				objTExpectWireError(t, err, ErrInvalidEMF, layout[4])
				pe := err.(*ParseError)
				if len(pe.Msg) == 0 || dev.beginCalls != 1 || dev.endCalls != 1 {
					t.Fatalf("message=%q begin=%d end=%d, want positioned failure inside one playback lifecycle", pe.Msg, dev.beginCalls, dev.endCalls)
				}
				if len(dev.rects) != 0 || len(e.Diagnostics()) != 0 {
					t.Fatalf("rejected stream reached drawing or emitted diagnostics: rects=%v diags=%+v", dev.rects, e.Diagnostics())
				}
				if !reflect.DeepEqual(data, original) {
					t.Fatal("Play modified the caller's EMF bytes")
				}
				if len(e.dc.objects) != 2 {
					t.Fatalf("objects=%v, want only the two seed handles", e.dc.objects)
				}
				gotBrush, _ := e.dc.objects[11].(*brushObj)
				gotPen, _ := e.dc.objects[12].(*penObj)
				if gotBrush != e.dc.brush || gotBrush == nil || gotBrush.brush.Style != BS_SOLID || gotBrush.brush.Color != objTColor(0xE1, 0x31, 0x41, 0) {
					t.Fatalf("bad record changed the selected brush: %#v", e.dc.brush)
				}
				if gotPen != e.dc.pen || gotPen == nil || gotPen.width != 3 || gotPen.style != PS_GEOMETRIC|PS_SOLID || gotPen.color != objTColor(0x11, 0x72, 0xE2, 0) {
					t.Fatalf("bad record changed the selected pen: %#v", e.dc.pen)
				}
				// Replay is deterministic and starts again from the same seed records.
				if err := e.Play(); err == nil {
					t.Fatal("second strict Play accepted the semantic failure")
				} else {
					objTExpectWireError(t, err, ErrInvalidEMF, layout[4])
				}
				if dev.beginCalls != 2 || dev.endCalls != 2 {
					t.Fatalf("second Play lifecycle begin=%d end=%d, want 2/2", dev.beginCalls, dev.endCalls)
				}
			})
		}
	})

	t.Run("compat reports and recovers at aligned records", func(t *testing.T) {
		recs := [][]byte{
			redBrush,
			bluePen,
			objTSelectRec(11),
			objTSelectRec(12),
			objTBrushRec(11, BS_SOLID, objTColor(0xE1, 0x31, 0x41, 0x03), 0),                // [4] replace selected brush, invalid reserved
			objTPenRec(12, PS_GEOMETRIC|PS_ALTERNATE, 2, 0, objTColor(0x11, 0x72, 0xE2, 0)), // [5] replace selected pen, PS_ALTERNATE cannot be geometric
			objTSelectRec(23),                     // [6] missing handle
			objTDeleteRec(stockObjectFlag | 0x0D), // [7] delete stock handle
			drawA,                                 // first rectangle must still use the old seeds
			objTBrushRec(17, BS_SOLID, objTColor(0x27, 0xB3, 0x5A, 0), 0),               // [9] legal green brush
			objTPenRec(18, PS_GEOMETRIC|PS_DASH, 5, 99, objTColor(0xF7, 0xC9, 0x48, 0)), // [10] legal yellow pen
			objTSelectRec(17),
			objTSelectRec(18),
			extRenderRect(20, 30, 120, 80),
			objTDeleteRec(17),
			objTDeleteRec(18),
			extRenderRect(30, 40, 130, 90),
			objTSelectRec(17), // deleted handle is missing again
			objTDeleteRec(17), // duplicate deletion is a local no-op without a diagnostic
			extRenderRect(40, 50, 140, 100),
		}
		layout := objTWireLayout(t, recs...)
		data := buildEMF(recs...)
		p, e, err := objTPlayProbe(t, data, ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedWarn})
		if err != nil {
			t.Fatalf("compat Play: %v", err)
		}
		wantDiags := []struct {
			at  int
			typ uint32
		}{
			{4, EMR_CREATEBRUSHINDIRECT},
			{5, EMR_CREATEPEN},
			{6, EMR_SELECTOBJECT},
			{7, EMR_DELETEOBJECT},
			{17, EMR_SELECTOBJECT},
		}
		diags := e.Diagnostics()
		if len(diags) != len(wantDiags) {
			t.Fatalf("diagnostics=%+v, want %d localized findings", diags, len(wantDiags))
		}
		for i, want := range wantDiags {
			at := layout[want.at]
			if diags[i].Offset != at.Offset || diags[i].RecordIndex != at.Index || diags[i].RecordType != want.typ || diags[i].Message == "" {
				t.Fatalf("diagnostic %d=%+v, want a message at %s offset=%d index=%d", i, diags[i], at.Name, at.Offset, at.Index)
			}
		}
		wantFills := [][3]float64{objTWireRGB(0xE1, 0x31, 0x41), objTWireRGB(0x27, 0xB3, 0x5A), objTWireRGB(0xFF, 0xFF, 0xFF), objTWireRGB(0xFF, 0xFF, 0xFF)}
		wantStrokes := [][3]float64{objTWireRGB(0x11, 0x72, 0xE2), objTWireRGB(0xF7, 0xC9, 0x48), objTWireRGB(0, 0, 0), objTWireRGB(0, 0, 0)}
		wantWidths := []float64{3, 5, 1, 1}
		if !reflect.DeepEqual(p.fillRGBs, wantFills) || !reflect.DeepEqual(p.strokeRGBs, wantStrokes) || !reflect.DeepEqual(p.lineWidths, wantWidths) {
			t.Fatalf("compat drawing diverged:\n fills=%v\n strokes=%v\n widths=%v", p.fillRGBs, p.strokeRGBs, p.lineWidths)
		}
		if len(p.fills) != 4 || p.strokes != 4 || len(p.rects) != 8 {
			t.Fatalf("paint calls fills=%d strokes=%d rects=%d, want 4/4/8", len(p.fills), p.strokes, len(p.rects))
		}
		for i := 0; i < 4; i++ {
			wantRect := p.rects[i*2]
			if wantRect[2] != 100 || wantRect[3] != 50 || p.rects[i*2+1] != wantRect {
				t.Fatalf("rectangle %d fill/stroke backend rects=%v, %v", i, wantRect, p.rects[i*2+1])
			}
		}
		if !reflect.DeepEqual(p.concats, [][6]float64{{1, 0, 0, -1, 0, 200}, {1, 0, 0, 1, 0, 0}}) || len(p.beginPages) != 0 || p.endPages != 0 {
			t.Fatalf("caller-owned page lifecycle altered: concats=%v begin=%v end=%d", p.concats, p.beginPages, p.endPages)
		}
	})
}

func TestObjectTableWireUnsupportedPolicy(t *testing.T) {
	recs := [][]byte{
		objTBrushRec(11, BS_SOLID, objTColor(0x10, 0xA0, 0x40, 0), 0),
		objTSelectRec(11),
		// 0xA is OEM_FIXED_FONT, not the private helper's old SYSTEM_FONT alias.
		objTSelectRec(stockObjectFlag | 0x0A),
		objTPenRec(12, PS_GEOMETRIC|PS_SOLID, 3, 0, objTColor(0x20, 0x40, 0xE0, 0)),
		objTSelectRec(12),
		extRenderRect(10, 20, 110, 70),
	}
	layout := objTWireLayout(t, recs...)
	data := buildEMF(recs...)
	policies := []struct {
		name     string
		policy   UnsupportedPolicy
		wantErr  bool
		wantDiag bool
	}{
		{"fail", UnsupportedFail, true, false},
		{"warn", UnsupportedWarn, false, true},
		{"ignored", UnsupportedIgnored, false, false},
	}
	for _, strict := range []bool{true, false} {
		mode := "compat"
		if strict {
			mode = "strict"
		}
		for _, pc := range policies {
			t.Run(pc.name+"/"+mode, func(t *testing.T) {
				dev := &recDevice{}
				opts := ParseOptions{Strict: strict, UnsupportedPolicy: pc.policy}
				e, err := ParseWithOptions(data, dev, opts)
				if err != nil || e == nil {
					t.Fatalf("Parse: e=%v err=%v", e != nil, err)
				}
				err = e.Play()
				if dev.beginCalls != 1 || dev.endCalls != 1 {
					t.Fatalf("playback lifecycle begin=%d end=%d", dev.beginCalls, dev.endCalls)
				}
				at := layout[2]
				if pc.wantErr {
					var ue *UnsupportedError
					if !errors.As(err, &ue) || !errors.Is(err, ErrUnsupported) || ue.Feature != RecordName(EMR_SELECTOBJECT) || ue.Offset != at.Offset || ue.RecordIndex != at.Index || ue.RecordType != at.Type {
						t.Fatalf("error=%#v, want positioned UnsupportedError", err)
					}
					var pe *ParseError
					if errors.As(err, &pe) {
						t.Fatalf("unsupported selection classified as malformed: %v", err)
					}
					if len(e.Diagnostics()) != 0 || len(dev.rects) != 0 {
						t.Fatalf("fail policy diagnostics=%+v rects=%v", e.Diagnostics(), dev.rects)
					}
					return
				}
				if err != nil {
					t.Fatalf("Play: %v", err)
				}
				diags := e.Diagnostics()
				if pc.wantDiag {
					if len(diags) != 1 || diags[0].Offset != at.Offset || diags[0].RecordIndex != at.Index || diags[0].RecordType != at.Type || diags[0].Message == "" {
						t.Fatalf("diagnostics=%+v, want one localized warning", diags)
					}
				} else if len(diags) != 0 {
					t.Fatalf("ignored unsupported selection diagnostics=%+v", diags)
				}
				// The prior green brush survives; the following pen creation, selection and drawing run.
				if len(dev.rects) != 2 || dev.rects[0] != (RectL{Left: 10, Top: 20, Right: 110, Bottom: 70}) || dev.rects[1] != dev.rects[0] {
					t.Fatalf("surviving playback rects=%v, want one filled and one stroked rectangle", dev.rects)
				}
				if e.dc.brush == nil || e.dc.brush.brush.Style != BS_SOLID || e.dc.brush.brush.Color != objTColor(0x10, 0xA0, 0x40, 0) {
					t.Fatalf("unsupported selection replaced brush: %#v", e.dc.brush)
				}
				if e.dc.pen == nil || e.dc.pen.width != 3 || e.dc.pen.color != objTColor(0x20, 0x40, 0xE0, 0) {
					t.Fatalf("following pen record was not consumed: %#v", e.dc.pen)
				}
			})
		}
	}
}

func TestObjectTableWireResourceLimits(t *testing.T) {
	errPenStyle := objTPenRec(18, PS_GEOMETRIC|12, 3, 0, objTColor(0x20, 0x40, 0xE0, 0))
	red := objTColor(0xE1, 0x31, 0x41, 0)
	green := objTColor(0x27, 0xB3, 0x5A, 0)

	for _, strict := range []bool{true, false} {
		mode := "compat"
		if strict {
			mode = "strict"
		}
		limits := Limits{MaxObjects: 1}
		t.Run("field validation precedes full table/"+mode, func(t *testing.T) {
			recs := [][]byte{
				objTBrushRec(17, BS_SOLID, red, 0),
				errPenStyle,
				extRenderRect(10, 20, 110, 70),
			}
			layout := objTWireLayout(t, recs...)
			data := buildEMF(recs...)
			opts := ParseOptions{Strict: strict, UnsupportedPolicy: UnsupportedFail, Limits: limits}
			p, e, err := objTPlayProbe(t, data, opts)
			if strict {
				objTExpectWireError(t, err, ErrInvalidEMF, layout[1])
				if len(e.Diagnostics()) != 0 || len(e.dc.objects) != 1 || len(p.fills) != 0 || p.strokes != 0 {
					t.Fatalf("strict invalid pen diags=%+v objects=%v fills=%v strokes=%d", e.Diagnostics(), e.dc.objects, p.fills, p.strokes)
				}
				if err := e.Play(); err != nil {
					objTExpectWireError(t, err, ErrInvalidEMF, layout[1])
				} else {
					t.Fatal("second strict Play accepted the invalid pen")
				}
				if len(p.fills) != 0 || p.strokes != 0 || len(e.Diagnostics()) != 0 {
					t.Fatalf("second strict Play reached drawing or emitted diagnostics: fills=%v strokes=%d diags=%+v", p.fills, p.strokes, e.Diagnostics())
				}
				return
			}
			if err != nil {
				t.Fatalf("compat Play: %v", err)
			}
			diags := e.Diagnostics()
			at := layout[1]
			if len(diags) != 1 || diags[0].RecordIndex != at.Index || diags[0].Offset != at.Offset || diags[0].RecordType != EMR_CREATEPEN || diags[0].Message == "" {
				t.Fatalf("diagnostics=%+v, want the invalid pen rather than a silent capacity skip", diags)
			}
			if len(e.dc.objects) != 1 {
				t.Fatalf("objects=%v, want only brush 17", e.dc.objects)
			}
			wantFill := [][3]float64{objTWireRGB(255, 255, 255)}
			wantStroke := [][3]float64{objTWireRGB(0, 0, 0)}
			if !reflect.DeepEqual(p.fillRGBs, wantFill) || !reflect.DeepEqual(p.strokeRGBs, wantStroke) || !reflect.DeepEqual(p.lineWidths, []float64{1}) {
				t.Fatalf("compat recovery did not draw with default selected objects: fills=%v strokes=%v widths=%v", p.fillRGBs, p.strokeRGBs, p.lineWidths)
			}
		})

		t.Run("capacity rejection/"+mode, func(t *testing.T) {
			recs := [][]byte{
				objTBrushRec(17, BS_SOLID, red, 0),
				objTSelectRec(17),
				objTPenRec(18, PS_GEOMETRIC|PS_SOLID, 3, 0, objTColor(0x20, 0x40, 0xE0, 0)),
				objTBrushRec(19, BS_SOLID, green, 0),
				extRenderRect(10, 20, 110, 70),
			}
			layout := objTWireLayout(t, recs...)
			data := buildEMF(recs...)
			if strict {
				dev := &recDevice{}
				opts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail, Limits: limits}
				e, err := ParseWithOptions(data, dev, opts)
				if err != nil || e == nil {
					t.Fatalf("Parse: e=%v err=%v", e != nil, err)
				}
				err = e.Play()
				objTExpectWireError(t, err, ErrResourceLimit, layout[2])
				if len(e.Diagnostics()) != 0 || len(dev.rects) != 0 || dev.beginCalls != 1 || dev.endCalls != 1 {
					t.Fatalf("strict capacity diags=%+v rects=%v lifecycle=%d/%d", e.Diagnostics(), dev.rects, dev.beginCalls, dev.endCalls)
				}
				if len(e.dc.objects) != 1 || e.dc.objects[17] == nil || e.dc.brush != e.dc.objects[17].(*brushObj) || e.dc.pen.width != 1 || e.dc.pen.color != objTColor(0, 0, 0, 0) {
					t.Fatalf("strict capacity altered DC: objects=%v brush=%#v pen=%#v", e.dc.objects, e.dc.brush, e.dc.pen)
				}
				return
			}
			opts := ParseOptions{Strict: false, UnsupportedPolicy: UnsupportedFail, Limits: limits}
			p, e, err := objTPlayProbe(t, data, opts)
			if err != nil {
				t.Fatalf("compat Play: %v", err)
			}
			if len(e.Diagnostics()) != 0 {
				t.Fatalf("compat resource limits are silent by contract, got %+v", e.Diagnostics())
			}
			if len(e.dc.objects) != 1 || e.dc.objects[17] == nil || e.dc.brush != e.dc.objects[17].(*brushObj) {
				t.Fatalf("compat capacity left unexpected objects/selection: %v", e.dc.objects)
			}
			wantFill := [][3]float64{objTWireRGB(0xE1, 0x31, 0x41)}
			wantStroke := [][3]float64{objTWireRGB(0, 0, 0)}
			if !reflect.DeepEqual(p.fillRGBs, wantFill) || !reflect.DeepEqual(p.strokeRGBs, wantStroke) || !reflect.DeepEqual(p.lineWidths, []float64{1}) {
				t.Fatalf("compat continuation did not retain brush 17 with default pen: fills=%v strokes=%v widths=%v", p.fillRGBs, p.strokeRGBs, p.lineWidths)
			}
		})
	}
}

// TestObjectTableRenderEvidence 用合法完整 wire 观察四条对象记录对 RenderBackend
// 矩形消费的影响。只断言本地后端回调，不声称完整 GDI、图案或 SVG/栅格像素等价。
func TestObjectTableRenderEvidence(t *testing.T) {
	black := objTWireRGB(0, 0, 0)
	white := objTWireRGB(255, 255, 255)
	red := objTWireRGB(0xE1, 0x31, 0x41)
	blue := objTWireRGB(0x11, 0x72, 0xE2)
	green := objTWireRGB(0x27, 0xB3, 0x5A)
	yellow := objTWireRGB(0xF7, 0xC9, 0x48)
	opts := ParseOptions{Strict: true, UnsupportedPolicy: UnsupportedFail}

	t.Run("create select replace and delete paint through rectangles", func(t *testing.T) {
		rects := []RectL{{10, 20, 110, 70}, {20, 30, 120, 80}, {30, 40, 130, 90}, {40, 50, 140, 100}, {50, 60, 150, 110}, {60, 70, 160, 120}, {70, 80, 170, 130}}
		records := [][]byte{
			extRenderRect(10, 20, 110, 70),
			objTBrushRec(17, BS_SOLID, objTColor(0xE1, 0x31, 0x41, 0), 0),
			objTPenRec(18, PS_GEOMETRIC|PS_SOLID, 3, 77, objTColor(0x11, 0x72, 0xE2, 0)),
			extRenderRect(20, 30, 120, 80),
			objTSelectRec(17),
			objTSelectRec(18),
			extRenderRect(30, 40, 130, 90),
			objTBrushRec(17, BS_SOLID, objTColor(0x27, 0xB3, 0x5A, 0), 0),
			objTPenRec(18, PS_GEOMETRIC|PS_DASH|PS_ENDCAP_SQUARE|PS_JOIN_BEVEL, 5, 88, objTColor(0xF7, 0xC9, 0x48, 0)),
			extRenderRect(40, 50, 140, 100),
			objTSelectRec(17),
			objTSelectRec(18),
			extRenderRect(50, 60, 150, 110),
			objTDeleteRec(17),
			extRenderRect(60, 70, 160, 120),
			objTDeleteRec(18),
			extRenderRect(70, 80, 170, 130),
		}
		data := buildEMF(records...)
		p, e, err := objTPlayProbe(t, data, opts)
		if err != nil {
			t.Fatalf("strict Play: %v", err)
		}
		if len(e.Diagnostics()) != 0 || len(e.dc.objects) != 0 {
			t.Fatalf("diagnostics=%+v objects=%v, want a clean replay with both objects deleted", e.Diagnostics(), e.dc.objects)
		}

		wantFills := [][3]float64{white, white, red, red, green, white, white}
		wantFillFlags := []bool{false, false, false, false, false, false, false}
		if !reflect.DeepEqual(p.fillRGBs, wantFills) || !reflect.DeepEqual(p.fills, wantFillFlags) {
			t.Fatalf("fills=%v flags=%v, want %v", p.fillRGBs, p.fills, wantFills)
		}
		wantStrokes := [][3]float64{black, black, blue, blue, yellow, yellow, black}
		wantWidths := []float64{1, 1, 3, 3, 5, 5, 1}
		wantCaps := []int{1, 1, 1, 1, 2, 2, 1}
		wantJoins := []int{1, 1, 1, 1, 2, 2, 1}
		if !reflect.DeepEqual(p.strokeRGBs, wantStrokes) || !reflect.DeepEqual(p.lineWidths, wantWidths) || !reflect.DeepEqual(p.lineCaps, wantCaps) || !reflect.DeepEqual(p.lineJoins, wantJoins) {
			t.Fatalf("strokes=%v widths=%v caps=%v joins=%v", p.strokeRGBs, p.lineWidths, p.lineCaps, p.lineJoins)
		}
		wantDashes := [][]float64{nil, nil, nil, nil, {50, 50}, {50, 50}, nil}
		wantMiter := []float64{10, 10, 10, 10, 10, 10, 10}
		wantPhases := []float64{0, 0, 0, 0, 0, 0, 0}
		if !reflect.DeepEqual(p.dashes, wantDashes) || !reflect.DeepEqual(p.dashPhases, wantPhases) || !reflect.DeepEqual(p.miterLimits, wantMiter) {
			t.Fatalf("dashes=%v phases=%v miter=%v", p.dashes, p.dashPhases, p.miterLimits)
		}
		wantRects := make([][4]float64, 0, len(rects)*2)
		for _, r := range rects {
			wantRects = append(wantRects, [4]float64{float64(r.Left), float64(r.Top), float64(r.Right - r.Left), float64(r.Bottom - r.Top)})
			wantRects = append(wantRects, wantRects[len(wantRects)-1])
		}
		if p.strokes != len(rects) || len(p.rects) != len(wantRects) || !reflect.DeepEqual(p.rects, wantRects) {
			t.Fatalf("rects=%v strokes=%d, want each rectangle's identical fill/stroke backend bounds", p.rects, p.strokes)
		}
		if len(p.fillStrokes) != 0 || len(p.beginPages) != 0 || p.endPages != 0 {
			t.Fatalf("unexpected combined paint or page lifecycle callbacks: fillStrokes=%v beginPages=%v endPages=%d", p.fillStrokes, p.beginPages, p.endPages)
		}
	})

	t.Run("null brush and null pen each suppress only their own paint", func(t *testing.T) {
		records := [][]byte{
			objTBrushRec(17, BS_SOLID, objTColor(0xE1, 0x31, 0x41, 0), 0),
			objTBrushRec(21, BS_NULL, objTColor(0xAB, 0xCD, 0xEF, 0), 0),
			objTPenRec(22, PS_NULL, 1, 0, objTColor(0x12, 0x34, 0x56, 0)),
			extRenderRect(10, 20, 110, 70),
			objTSelectRec(21),
			extRenderRect(20, 30, 120, 80),
			objTSelectRec(17),
			objTSelectRec(22),
			extRenderRect(30, 40, 130, 90),
		}
		p, e, err := objTPlayProbe(t, buildEMF(records...), opts)
		if err != nil {
			t.Fatalf("strict Play: %v", err)
		}
		if len(e.Diagnostics()) != 0 {
			t.Fatalf("diagnostics=%+v", e.Diagnostics())
		}
		if !reflect.DeepEqual(p.fillRGBs, [][3]float64{white, red}) || !reflect.DeepEqual(p.fills, []bool{false, false}) {
			t.Fatalf("fills=%v flags=%v, want default white then explicit red only", p.fillRGBs, p.fills)
		}
		if !reflect.DeepEqual(p.strokeRGBs, [][3]float64{black, black}) || !reflect.DeepEqual(p.lineWidths, []float64{1, 1}) || p.strokes != 2 {
			t.Fatalf("strokes=%d rgb=%v widths=%v, want default black strokes only while the pen remains solid", p.strokes, p.strokeRGBs, p.lineWidths)
		}
		wantDashes := [][]float64{nil, nil}
		wantMiter := []float64{10, 10}
		if !reflect.DeepEqual(p.dashes, wantDashes) || !reflect.DeepEqual(p.miterLimits, wantMiter) || !reflect.DeepEqual(p.lineCaps, []int{1, 1}) || !reflect.DeepEqual(p.lineJoins, []int{1, 1}) {
			t.Fatalf("dashes=%v miter=%v caps=%v joins=%v", p.dashes, p.miterLimits, p.lineCaps, p.lineJoins)
		}
		wantRects := [][4]float64{{10, 20, 100, 50}, {10, 20, 100, 50}, {20, 30, 100, 50}, {30, 40, 100, 50}}
		if !reflect.DeepEqual(p.rects, wantRects) {
			t.Fatalf("rects=%v, want default fill+stroke, stroke only, then fill only for the red brush", p.rects)
		}
		if len(p.fillStrokes) != 0 || len(p.pathOps) != 0 || len(p.images) != 0 || len(p.texts) != 0 || len(p.clips) != 0 {
			t.Fatalf("unexpected non-rectangle callbacks: combined=%v path=%v images=%d text=%d clips=%v", p.fillStrokes, p.pathOps, len(p.images), len(p.texts), p.clips)
		}
	})
}
