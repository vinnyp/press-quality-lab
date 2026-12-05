package livemask

import (
	"runtime"
	"strings"
	"testing"
)

func TestOversizedLearnedRawOnly(t *testing.T) {
	for _, shape := range []bool{false, true} {
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		m := New(nil, nil)
		m.LimitLearned(4096, 256<<10)
		raw := strings.Repeat("q", 8<<20)
		if shape {
			raw = "sk_" + "live_" + raw
		}
		locations := []Location{{Start: 0, End: len(raw), Value: raw}}
		if shape {
			locations = nil
		}
		m.LearnBody(raw, locations)
		if !m.LearnedBound() {
			t.Fatal("oversized value did not end learning")
		}
		if len(m.values) != 0 {
			t.Fatalf("oversized value entered expandable values: %d", len(m.values))
		}
		if got := m.Live(raw); strings.Contains(got, raw) {
			t.Fatal("own spelling leaked")
		}
		runtime.GC()
		runtime.ReadMemStats(&after)
		runtime.KeepAlive(m)
		if after.HeapAlloc > before.HeapAlloc+(96<<20) {
			t.Fatalf("oversized retained heap: %d", after.HeapAlloc-before.HeapAlloc)
		}
	}
}
