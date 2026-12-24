package grade

import (
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
)

func TestU18LiveActionContext(t *testing.T) {
	data, err := os.ReadFile(kitpath.Resolve(".", kitpath.Active) + "/live-and-replay.md")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(data), "  | Cause | Reason | When | Next action |")
	if start < 0 {
		t.Fatal("missing QL40 table")
	}
	end := strings.Index(string(data)[start:], "  1.1's next actions")
	if end < 0 {
		t.Fatal("missing QL40 end")
	}
	rows := 0
	for _, line := range strings.Split(string(data)[start:start+end], "\n") {
		cells := strings.Split(line, "|")
		if len(cells) != 6 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "`") {
			continue
		}
		cause := strings.Trim(strings.TrimSpace(cells[1]), "`")
		reason := strings.Trim(strings.TrimSpace(cells[2]), "`")
		want := strings.TrimSpace(cells[4])
		rows++
		t.Run(cause, func(t *testing.T) {
			checks := []collect.Check{{Plan: plan.Check{ID: "one"}, Result: decide.Result{Cause: cause, Reason: decide.Reason(reason)}}}
			context := actionContext(Result{Mode: "live", Standing: Standing{Standing: "none"}}, checks, observe.Controls{})
			output := record.Object{"checks": record.Array{record.Object{"id": "one", "reason": reason}}}
			actions, _, _ := record.Interim(nil, output, record.NewMasker(nil, nil), context)
			if len(actions) != 1 || subjectObject(actions[0])["action"] != want {
				t.Fatalf("actions %v want %s", actions, want)
			}
		})
	}
	if rows != 50 {
		t.Fatalf("QL40 rows %d", rows)
	}
}
