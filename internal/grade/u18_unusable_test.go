package grade

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestU18UnusableReplayDiagnostic(t *testing.T) {
	for _, anchor := range []bool{false, true} {
		name := "grade"
		if anchor {
			name = "anchor"
		}
		t.Run(name, func(t *testing.T) {
			o, d, r := frontFixture(t)
			o.Mode, o.PlanOnly, o.Anchor, o.ReplayFrom = plan.ReplayMode, false, anchor, t.TempDir()+"/set"
			if err := os.Mkdir(o.ReplayFrom, 0700); err != nil {
				t.Fatal(err)
			}
			d.ReadReplay = func(string, string, string) (*ReplaySet, error) {
				return &ReplaySet{Unusable: "missing or malformed COMPLETE"}, nil
			}
			d.ReadStoreRoot = func() (string, error) { t.Fatal("selected baseline without digest"); return "", nil }
			d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
				t.Fatal("subject started")
				return nil, nil, nil
			}
			var saved store.Record
			d.Write = func(rec store.Record) error { saved = rec; return nil }
			var diagnostic bytes.Buffer
			d.Stderr = &diagnostic
			o.JSON = false
			var scorecard bytes.Buffer
			code, err := Run(o, d, &scorecard)
			if err != nil || code == 70 || code == 2 {
				t.Fatalf("code %d error %v", code, err)
			}
			if !strings.Contains(scorecard.String(), "left out check: family=mcp probe= cause=declared_none target={}") {
				t.Fatalf("missing omitted check on scorecard: %s", scorecard.String())
			}
			if !strings.Contains(scorecard.String(), "Recording set unusable: missing or malformed COMPLETE.") {
				t.Fatal("missing unusable reason on scorecard", scorecard.String())
			}
			if !strings.Contains(diagnostic.String(), "Recording set unusable: missing or malformed COMPLETE.") {
				t.Fatalf("missing reason on stderr: %s", diagnostic.String())
			}
			foundAction := false
			previous := ""
			for _, value := range saved.NextActions {
				action := subjectObject(value)
				if action["check_id"] == nil {
					continue
				}
				foundAction = true
				id := stringValue(action["check_id"])
				if id < previous {
					t.Fatal("actions not sorted by check id", saved.NextActions)
				}
				previous = id
				if action["action"] != "The recording set cannot be replayed; the scorecard says why. Record live again." {
					t.Fatal("wrong QL40 next action", action)
				}
			}
			if !foundAction {
				t.Fatal("missing check actions")
			}
			if subjectObject(r.Live["summary"])["complete"] != false || saved.ExitCode != code {
				t.Fatal("record or report disagrees", saved.ExitCode, r.Report())
			}
		})
	}
}
