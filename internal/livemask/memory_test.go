package livemask

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func TestMatcherMemory(t *testing.T) {
	for _, name := range []string{"long placed values", "learned bound"} {
		t.Run(name, func(t *testing.T) {
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			var m *Masker
			limit := uint64(164 << 20)
			if name == "long placed values" {
				m = costMasker(1)
				m.AddSecret(strings.Repeat("x", 344), "", "printable")
			} else {
				m = New(nil, nil)
				for i := 0; i < 4096; i++ {
					m.AddValue(fmt.Sprintf("%08x", i) + strings.Repeat("v", 56))
				}
				limit = 220 << 20
			}
			m.Live("no match!")
			runtime.GC()
			runtime.ReadMemStats(&after)
			retained := after.HeapAlloc - before.HeapAlloc
			runtime.KeepAlive(m)
			t.Logf("retained %d bytes", retained)
			if retained > limit {
				t.Fatalf("matcher retained %d bytes, limit %d", retained, limit)
			}
		})
	}
}

func TestLongLearnedShapeUsesBoundedTrie(t *testing.T) {
	m := New(nil, nil)
	m.LimitLearned(4096, 256<<10)
	supplied := "sk_live_" + strings.Repeat("a", 256<<10)
	if got := m.Live(supplied); got != strings.Repeat("*", len(supplied)) {
		t.Fatal("long shape not masked")
	}
	if !m.LearnedBound() {
		t.Fatal("long shape did not reach byte bound")
	}
	if len(m.matcher.nodes) > 4096 {
		t.Fatalf("long whole value expanded to %d trie nodes", len(m.matcher.nodes))
	}
	// The seed only locates a possible match; a changed tail must not match.
	changed := supplied[:len(supplied)-1] + "!"
	if m.ScanValuesOutsideText(changed, nil) {
		t.Fatal("seed accepted without whole spelling")
	}
}
