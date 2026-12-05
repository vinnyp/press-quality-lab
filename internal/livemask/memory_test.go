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
			limit := uint64(256 << 20)
			if name == "long placed values" {
				m = costMasker(1)
				m.AddSecret(strings.Repeat("x", 344), "", "printable")
			} else {
				m = New(nil, nil)
				for i := 0; i < 4096; i++ {
					m.AddValue(fmt.Sprintf("%08x", i) + strings.Repeat("v", 248))
				}
				limit = 512 << 20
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
