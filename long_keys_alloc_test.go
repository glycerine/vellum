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

// An FST of long keys, its builder reset between, finds every key.
func TestLongKeysRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	b, err := New(&buf, nil)
	if err != nil {
		t.Fatal(err)
	}
	for round, n := range []int{5000, 300, 70} {
		var keys [][]byte
		for i := range 500 {
			k := bytes.Repeat([]byte{'a' + byte(i%26)}, n)
			copy(k[n/2:], fmt.Sprintf("%08d", i))
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return bytes.Compare(keys[i], keys[j]) < 0 })
		buf.Reset()
		if err := b.Reset(&buf); err != nil {
			t.Fatal(err)
		}
		for i, k := range keys {
			if err := b.Insert(k, uint64(i+1)); err != nil {
				t.Fatal(err)
			}
		}
		if err := b.Close(); err != nil {
			t.Fatal(err)
		}
		fst, err := Load(buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		if fst.Len() != len(keys) {
			t.Fatalf("round %d: %d keys, want %d", round, fst.Len(), len(keys))
		}
		for i, k := range keys {
			v, ok, err := fst.Get(k)
			if err != nil || !ok || v != uint64(i+1) {
				t.Fatalf("round %d key %d: %d %v %v", round, i, v, ok, err)
			}
		}
		if _, ok, _ := fst.Get(keys[0][:n-1]); ok {
			t.Fatalf("round %d: a prefix found", round)
		}
	}
}
