package emf

import (
	"encoding/binary"
	"os"
	"sort"
	"testing"
)

func TestReadmeEMFRecordHistogram(t *testing.T) {
	raw, err := os.ReadFile(`../.cache/image2.emf`)
	if err != nil {
		t.Skip(err)
	}
	hist := map[uint32]int{}
	for off := 0; off+8 <= len(raw); {
		typ := binary.LittleEndian.Uint32(raw[off:])
		size := int(binary.LittleEndian.Uint32(raw[off+4:]))
		if size < 8 || off+size > len(raw) {
			break
		}
		hist[typ]++
		off += size
	}
	type kv struct {
		t uint32
		n int
	}
	var all []kv
	for typ, n := range hist {
		all = append(all, kv{typ, n})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].n > all[j].n })
	for _, e := range all {
		t.Logf("type=%d count=%d", e.t, e.n)
	}
}
