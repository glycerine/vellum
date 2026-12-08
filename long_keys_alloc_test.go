package vellum

import (
	"bytes"
	"fmt"
	"io"
	"runtime"
	"sort"
	"testing"
)

// Keys longer than 64 bytes (a base64 blob, a run of one letter) are
// built from reused unfinished nodes, as shorter ones are: the cache
// of them grows, rather than each byte past the 64th allocating a node
// to drop. Before: about 32 bytes allocated a byte of key past the
// 64th, for each key.
func TestLongKeysAllocs(t *testing.T) {
	var keys [][]byte
	for i := range 2000 {
		k := bytes.Repeat([]byte{'a' + byte(i%26)}, 600)
		copy(k[300:], fmt.Sprintf("%08d", i))
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return bytes.Compare(keys[i], keys[j]) < 0 })
	b, err := New(io.Discard, nil)
	if err != nil {
		t.Fatal(err)
	}
	build := func() {
		if err := b.Reset(io.Discard); err != nil {
			t.Fatal(err)
		}
		for i, k := range keys {
			if err := b.Insert(k, uint64(i)); err != nil {
				t.Fatal(err)
			}
		}
		if err := b.Close(); err != nil {
			t.Fatal(err)
		}
	}
	build()
	best := uint64(1 << 62)
	for range 3 {
		var m0, m1 runtime.MemStats
		runtime.ReadMemStats(&m0)
		build()
		runtime.ReadMemStats(&m1)
		best = min(best, m1.TotalAlloc-m0.TotalAlloc)
	}
	per := float64(best) / float64(len(keys))
	t.Logf("%d keys of 600 bytes: %d bytes allocated, %.1f a key", len(keys), best, per)
	if per > 512 {
		t.Fatalf("%.1f bytes allocated a key of 600 bytes, want at most 512", per)
	}
}
