package collect

import (
	"fmt"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestOfflineUnstatedNamesBound(t *testing.T) {
	// QE28: the list keeps the first 4,096 found commands; the count keeps all.
	const count = 4097
	_, d, _ := resolveWalk(t, discoveryCheck(), func(words plan.Array) observe.Run {
		if len(words) > 0 {
			return help("leaf")
		}
		var output strings.Builder
		output.WriteString("Commands:\n")
		for i := 0; i < count; i++ {
			fmt.Fprintf(&output, "  c%d  desc\n", i)
		}
		return help(output.String())
	})
	if d.UndeclaredCount != count || len(d.UndeclaredNames) != 4096 || !d.UndeclaredCut {
		t.Fatal("bounded list or whole count lost", d.UndeclaredCount, len(d.UndeclaredNames), d.UndeclaredCut)
	}
	for i, words := range d.UndeclaredNames {
		if len(words) != 1 || words[0] != fmt.Sprintf("c%d", i) {
			t.Fatal("discovery order lost", i, words)
		}
	}
}
