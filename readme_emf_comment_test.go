package emf

import (
	"encoding/binary"
	"os"
	"testing"
)

func TestReadmeEMFCommentSignatures(t *testing.T) {
	raw, err := os.ReadFile(`../.cache/image2.emf`)
	if err != nil {
		t.Skip(err)
	}
	nEMFPlus := 0
	nOther := 0
	for off := 0; off+8 <= len(raw); {
		typ := binary.LittleEndian.Uint32(raw[off:])
		size := int(binary.LittleEndian.Uint32(raw[off+4:]))
		if size < 8 || off+size > len(raw) {
			break
		}
		if typ == EMR_COMMENT && size >= 16 {
			dataSize := binary.LittleEndian.Uint32(raw[off+8 : off+12])
			payload := raw[off+12 : off+size]
			if int(dataSize) > len(payload) {
				dataSize = uint32(len(payload))
			}
			p := payload[:dataSize]
			sig := ""
			if len(p) >= 4 {
				sig = string(p[:4])
			}
			if sig == "EMF+" || (len(p) >= 4 && p[0] == '+' && p[1] == 'E' && p[2] == 'M' && p[3] == 'F') {
				nEMFPlus++
			} else if len(p) >= 4 && binary.LittleEndian.Uint32(p[:4]) == 0x2B464D45 { // 'EMF+'
				nEMFPlus++
			} else {
				nOther++
				if nOther <= 5 {
					t.Logf("comment len=%d head=%q hex=%x", len(p), sig, p[:min(16, len(p))])
				}
			}
		}
		off += size
	}
	t.Logf("EMF+ comments=%d other=%d", nEMFPlus, nOther)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
