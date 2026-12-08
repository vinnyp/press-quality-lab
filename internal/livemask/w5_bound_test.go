package livemask

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestPastBoundShapeIdentity(t *testing.T) {
	first := "AKIA0000000000000000"
	later := "AKIA0000000000000001"
	m := New(nil, nil)
	m.LimitLearned(1, 256<<10)
	m.LearnText(first + " " + later)
	m.LearnText(later)
	if count, _ := m.ValueTotals(); count != 1 {
		t.Fatalf("learned after bound: %d", count)
	}
	encoded := hex.EncodeToString([]byte(later))
	if got := m.Live(encoded); got != encoded {
		t.Fatalf("learned later form: %q", got)
	}
	m.Collect(Text{Raw: first + " " + later + " " + later})
	m.Collect(Text{Raw: later})
	r := m.Finalize()
	if len(r.Texts) != 2 || r.Texts[0] != "pqlmasked00000001 pqlmasked00000002 pqlmasked00000002" || r.Texts[1] != "pqlmasked00000002" {
		t.Fatalf("past-bound ordinals: %q", r.Texts)
	}
	if got := m.Live(later); got != strings.Repeat("*", 20) {
		t.Fatalf("raw shape: %q", got)
	}
}
