package livemask

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

func costMasker(mib int) *Masker {
	credentials := make([]Credential, 3)
	for i := range credentials {
		// Distinct synthetic secrets with no shape signature.
		var b strings.Builder
		state := uint64(i + 1)
		alphabet := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
		for range 512 {
			state = state*6364136223846793005 + 1442695040888963407
			b.WriteByte(alphabet[(state>>32)%62])
		}
		credentials[i] = Credential{Value: b.String(), Secret: true, Alphabet: "alnum"}
	}
	credentials[0].Bad = []string{"synthetic-canary-key"}
	m := New(credentials, nil)
	var text strings.Builder
	text.Grow(mib << 20)
	text.WriteString(strings.Repeat("!", (mib<<20)-3*513-len("synthetic-canary-key")))
	for _, credential := range credentials {
		text.WriteString(credential.Value)
		text.WriteByte('!')
	}
	text.WriteString("synthetic-canary-key")
	m.Collect(Text{Raw: text.String()})
	return m
}

func BenchmarkFinalPass(b *testing.B) {
	for _, mib := range []int{1, 8, 64} {
		b.Run(fmt.Sprintf("%dMiB", mib), func(b *testing.B) {
			m := costMasker(mib)
			m.Finalize()
			b.SetBytes(int64(mib << 20))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				m.Finalize()
			}
		})
	}
}

func TestFinalPassCost(t *testing.T) {
	if testing.Short() {
		t.Skip("size timing disabled under -short")
	}
	measure := func(mib int) time.Duration {
		m := costMasker(mib)
		m.Finalize() // Warm caches and lazy regular expressions.
		start := time.Now()
		m.Finalize()
		elapsed := time.Since(start)
		t.Logf("%d MiB: %s (%s/MiB)", mib, elapsed, elapsed/time.Duration(mib))
		return elapsed
	}
	one, eight := measure(1), measure(8)
	if eight > 10*time.Second {
		t.Fatalf("8 MiB took %s", eight)
	}
	if eight/8 > 3*one {
		t.Fatalf("time/MiB grew beyond 3x: %s -> %s", one, eight/8)
	}
}

func TestResponseLocationAllocation(t *testing.T) {
	raw := strings.Repeat("[", 2000) + strings.Repeat("0,", 7999) + "0" + strings.Repeat("]", 2000)
	for _, pointers := range [][]string{nil, {"/missing"}} {
		t.Run(fmt.Sprint(pointers), func(t *testing.T) {
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			spans, err := ResponseLocationSpans(raw, pointers)
			runtime.ReadMemStats(&after)
			allocated := after.TotalAlloc - before.TotalAlloc
			t.Logf("pointers %v: %d allocated bytes", pointers, allocated)
			if err != nil || len(spans) != 0 {
				t.Fatalf("spans %v, error %v", spans, err)
			}
			if allocated >= 10<<20 {
				t.Fatalf("nested response allocated %d bytes", allocated)
			}
		})
	}
}

func TestCachedFormsRefresh(t *testing.T) {
	m := New(nil, nil)
	i := m.Collect(Text{Raw: "later-issued-value abcdefghijklmnop"})
	if got := m.Finalize().Texts[i]; got != "later-issued-value abcdefghijklmnop" {
		t.Fatal(got)
	}
	m.AddValue("later-issued-value")
	if got := m.Finalize().Texts[i]; got != "pqlmasked00000001 abcdefghijklmnop" {
		t.Fatal(got)
	}
	m.AddValue("abcdefghijklmnopZ")
	m.Finalize() // Cache the whole value before adding its partial runs.
	m.AddSecret("abcdefghijklmnopZ", "", "alnum")
	if got := m.Finalize().Texts[i]; got != "pqlmasked00000001 pqlmasked00000002" {
		t.Fatal(got)
	}
}

func TestResponseLocationsSelectedParts(t *testing.T) {
	raw := `{"sessions":[{"token":"a\u0062"},{"token": 123}],"echo":123}`
	locations, err := ResponseLocationSpans(raw, []string{"/sessions/*/token"})
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) != 2 || locations[0].Value != "ab" || locations[1].Value != "123" || raw[locations[0].Start:locations[0].End] != `"a\u0062"` || raw[locations[1].Start:locations[1].End] != "123" {
		t.Fatalf("selected spans: %+v", locations)
	}
	m := New([]Credential{{Value: "ab"}}, nil)
	m.Collect(Text{Raw: raw, Locations: locations})
	if got := m.Finalize().Texts[0]; got != `{"sessions":[{"token":"pqlmasked00000001"},{"token": "pqlmasked00000002"}],"echo":pqlmasked00000002}` {
		t.Fatal(got)
	}
	spans, err := ResponseLocationSpans(`{"a/b":{"~k":false}}`, []string{"/a~1b/~0k"})
	if err != nil || len(spans) != 1 || spans[0] != (Location{Start: 13, End: 18, Value: "false", JSON: true}) {
		t.Fatalf("escaped pointer: %+v %v", spans, err)
	}
}

func TestShapeAlternativePrefixes(t *testing.T) {
	for _, prefix := range []string{"sk_live_", "rk_live_"} {
		raw := prefix + strings.Repeat("a", 24)
		m := New(nil, nil)
		m.Collect(Text{Raw: raw})
		if got := m.Finalize().Texts[0]; got != "pqlmasked00000001" {
			t.Fatal(got)
		}
	}
}

func TestCachedBasicPairRefresh(t *testing.T) {
	m := New(nil, nil)
	m.AddValue("u")
	m.AddValue("p")
	m.Collect(Text{Raw: "dTpw"})
	if got := m.Finalize().Texts[0]; got != "dTpqlmasked00000001w" {
		t.Fatal(got)
	}
	m.AddBasic("u", "p")
	if got := m.Finalize().Texts[0]; got != "cHFsbWFza2VkMDAwMDAwMDI6cHFsbWFza2VkMDAwMDAwMDE=" {
		t.Fatal(got)
	}
}
