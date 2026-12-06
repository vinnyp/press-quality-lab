package livemask

import (
	"fmt"
	"strings"
	"testing"
)

func TestMatcherSharedSeedWork(t *testing.T) {
	m := New(nil, nil)
	for i := 0; i < 3000; i++ {
		m.AddValue(strings.Repeat("a", 64) + fmt.Sprintf("%016d", i))
	}
	p := m.buildMatcher()
	// Count candidate verification work, independent of machine speed.
	work := 0
	p.compare = func() {
		work++
		if work > 100 {
			t.Fatalf("shared seed verification work: %d", work)
		}
	}
	p.candidates(strings.Repeat("a", 1<<20))
	p.compare = nil
	supplied := strings.Repeat("a", 64) + "0000000000002999"
	found := false
	for _, c := range p.candidates(supplied) {
		if c.matched == supplied {
			found = true
		}
	}
	if !found {
		t.Fatal("shared seed value was not matched")
	}
	if work > 100 {
		t.Fatalf("shared seed verification work: %d", work)
	}
}

func TestMatcherDistinctLengthWork(t *testing.T) {
	m := New(nil, nil)
	for i := 65; i <= 714; i++ {
		m.AddValue(strings.Repeat("a", 64) + strings.Repeat("b", i-64))
	}
	p := m.buildMatcher()
	work := 0
	text := strings.Repeat("a", 4096)
	p.work = func() {
		work++
		if work > 8*len(text) {
			t.Fatalf("distinct length work: %d", work)
		}
	}
	p.candidates(text)
	p.work = nil
	for _, length := range []int{65, 714} {
		supplied := strings.Repeat("a", 64) + strings.Repeat("b", length-64)
		found := false
		for _, c := range p.candidates(supplied) {
			if c.matched == supplied {
				found = true
			}
		}
		if !found {
			t.Fatalf("length %d was not matched", length)
		}
	}
}
