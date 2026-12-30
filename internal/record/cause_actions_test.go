package record

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"reflect"
	"strings"
	"testing"
)

// QE12, QO3: the gate's and an invocation's actions are the contract's tables.
func TestCauseActionsContract(t *testing.T) {
	b, err := os.ReadFile("../../" + kitpath.Certified + "/collection-contract.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	start := strings.Index(text, "| Cause | When | Next action |")
	end := strings.Index(text[start:], "On a flagged release") + start
	tables := strings.Split(text[start:end], "| Cause | When | Next action |")
	gateWant := map[string]string{}
	for i, got := range []map[string]string{GateActions(), InvocationActions()} {
		want := map[string]string{}
		for _, line := range strings.Split(tables[i+1], "\n") {
			cols := strings.Split(strings.TrimSpace(line), "|")
			if len(cols) != 5 || !strings.HasPrefix(strings.TrimSpace(cols[1]), "`") {
				continue
			}
			key := strings.Trim(strings.TrimSpace(cols[1]), "`")
			action := strings.TrimSpace(cols[3])
			if action == "As above." {
				action = gateWant[key]
			}
			want[key] = action
		}
		if i == 0 {
			gateWant = want
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("table %d: got %v want %v", i, got, want)
		}
	}
}
