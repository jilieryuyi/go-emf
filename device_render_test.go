package emf

import (
	"encoding/binary"
	"strings"
	"testing"
)

// buildMinimalEMF creates a tiny EMF with window/viewport and a rectangle.
func buildMinimalEMF() []byte {
	var body []byte
	appendU32 := func(v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		body = append(body, b[:]...)
	}
	appendI32 := func(v int32) { appendU32(uint32(v)) }

	// EMR_HEADER — will patch size/bytes later
	headerStart := len(body)
	appendU32(EMR_HEADER)
	appendU32(88) // size of header record (minimum often larger; we use 88)
	// Bounds
	appendI32(0)
	appendI32(0)
	appendI32(200)
	appendI32(200)
	// Frame (0.01mm units)
	appendI32(0)
	appendI32(0)
	appendI32(2000)
	appendI32(2000)
	appendU32(emfSignature)
	appendU32(0x10000) // version
	appendU32(0)       // nBytes placeholder
	appendU32(0)       // nRecords placeholder
	appendU32(0)       // nHandles (as uint16+pad — use 1 handle word pair)
	// Actually nHandles is uint16 + reserved uint16
	body = body[:len(body)-4]
	var hb [4]byte
	binary.LittleEndian.PutUint16(hb[0:], 1)
	body = append(body, hb[:]...)
	// nDescription=0, offDescription=0, nPalEntries=0
	appendU32(0)
	appendU32(0)
	appendU32(0)
	// szlDevice
	appendI32(200)
	appendI32(200)
	// szlMillimeters
	appendI32(100)
	appendI32(100)

	// Pad header to declared size 88
	for len(body)-headerStart < 88 {
		body = append(body, 0)
	}
	binary.LittleEndian.PutUint32(body[headerStart+4:], uint32(len(body)-headerStart))

	rec := func(typ uint32, payload []byte) {
		size := uint32(8 + len(payload))
		if size%4 != 0 {
			pad := 4 - size%4
			payload = append(payload, make([]byte, pad)...)
			size += pad
		}
		var b [8]byte
		binary.LittleEndian.PutUint32(b[0:], typ)
		binary.LittleEndian.PutUint32(b[4:], size)
		body = append(body, b[:]...)
		body = append(body, payload...)
	}

	payload := make([]byte, 0, 32)
	putI32 := func(v int32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], uint32(v))
		payload = append(payload, b[:]...)
	}
	putU32 := func(v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		payload = append(payload, b[:]...)
	}

	// SETWINDOWEXTEX
	payload = payload[:0]
	putI32(200)
	putI32(200)
	rec(EMR_SETWINDOWEXTEX, append([]byte(nil), payload...))

	// SETVIEWPORTEXTEX
	payload = payload[:0]
	putI32(200)
	putI32(200)
	rec(EMR_SETVIEWPORTEXTEX, append([]byte(nil), payload...))

	// CREATEPEN ih=1 style solid width=1 color black
	payload = payload[:0]
	putU32(1)
	putU32(PS_SOLID)
	putI32(1)
	putI32(0)
	payload = append(payload, 0, 0, 0, 0) // black ColorRef
	rec(EMR_CREATEPEN, append([]byte(nil), payload...))

	// CREATEBRUSHINDIRECT ih=2 solid red
	payload = payload[:0]
	putU32(2)
	putU32(BS_SOLID)
	payload = append(payload, 255, 0, 0, 0)
	putU32(0)
	rec(EMR_CREATEBRUSHINDIRECT, append([]byte(nil), payload...))

	payload = payload[:0]
	putU32(1)
	rec(EMR_SELECTOBJECT, append([]byte(nil), payload...))
	payload = payload[:0]
	putU32(2)
	rec(EMR_SELECTOBJECT, append([]byte(nil), payload...))

	// RECTANGLE
	payload = payload[:0]
	putI32(20)
	putI32(20)
	putI32(100)
	putI32(80)
	rec(EMR_RECTANGLE, append([]byte(nil), payload...))

	// ELLIPSE
	payload = payload[:0]
	putI32(110)
	putI32(20)
	putI32(180)
	putI32(80)
	rec(EMR_ELLIPSE, append([]byte(nil), payload...))

	// EOF
	payload = payload[:0]
	putU32(0)  // nPalEntries
	putU32(0)  // offPalEntries
	putU32(16) // nSizeLast
	rec(EMR_EOF, append([]byte(nil), payload...))

	// Patch nBytes / nRecords in header
	nRecords := uint32(0)
	for off := 0; off+8 <= len(body); {
		size := int(binary.LittleEndian.Uint32(body[off+4:]))
		if size < 8 {
			break
		}
		nRecords++
		off += size
	}
	binary.LittleEndian.PutUint32(body[48:], uint32(len(body)))
	binary.LittleEndian.PutUint32(body[52:], nRecords)
	return body
}

func TestRenderToSVG(t *testing.T) {
	data := buildMinimalEMF()
	if !IsEMF(data) {
		t.Fatal("synthetic EMF not recognized")
	}
	svg, err := RenderToSVG(data, 400, 400)
	if err != nil {
		t.Fatal(err)
	}
	out := string(svg)
	if !strings.Contains(out, "<svg") {
		t.Fatalf("missing svg root: %s", out)
	}
	if !strings.Contains(out, "<path") && !strings.Contains(out, "d=") {
		t.Fatalf("expected path content: %s", out)
	}
}

func TestColorConstants(t *testing.T) {
	if EMR_SETTEXTCOLOR != 24 {
		t.Fatalf("EMR_SETTEXTCOLOR want 24 got %d", EMR_SETTEXTCOLOR)
	}
	if EMR_SETBKCOLOR != 25 {
		t.Fatalf("EMR_SETBKCOLOR want 25 got %d", EMR_SETBKCOLOR)
	}
}
