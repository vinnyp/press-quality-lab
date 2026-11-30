//go:build necessity_test

package confine_test

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func TestParityRunbookRecordedKeys(t *testing.T) {
	// QT5, QA7: every invocation in a targeted whole-runbook replay uses its own recorded key.
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name    string
		offline []any
	}{
		{"EmptyOffline", []any{}}, {"DeclaredOffline", []any{"--offline"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			p := parityLoadPlan(t, root, "live-first")
			record, err := parityReadRecord(parityRead(t, filepath.Join(root, kitpath.Collection10+"/behaviour/live-first.json")))
			if err != nil {
				t.Fatal(err)
			}
			var fake parityRecord
			for _, inv := range record.Invocations {
				if inv.Key["runbook"] != "read" {
					continue
				}
				if inv.Key["computation"] == nil {
					inv.Key["offline_args"] = row.offline
				}
				inv.Key["env"] = []any{}
				inv.Confined = []map[string]any{parityRecording(t, parityFixture)}
				fake.Invocations = append(fake.Invocations, inv)
			}
			target, err := parityChoose(fake, func(inv parityRecordedInvocation) bool {
				return inv.Key["step"] == "list all" && inv.Key["computation"] == nil
			})
			if err != nil {
				t.Fatal(err)
			}
			replay, reason := parityReplayRunbook(p, fake, target.Key)
			if reason != "" {
				t.Fatal(reason)
			}
			ch, reason := parityReplayContext(t, replay, target.Key)
			if reason != "" {
				t.Fatal(reason)
			}
			source := &parityKeySource{t: t, record: fake}
			runs, err := collect.Serve(replay, source, ch, parityPlanKey(target.Key), collect.Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(runs) != len(fake.Invocations) {
				t.Fatalf("runs=%d recorded=%d", len(runs), len(fake.Invocations))
			}
			compared := false
			for _, inv := range runs {
				if parityJSON(inv.Key) == parityJSON(target.Key) {
					compared = true
					if differences := parityDifferences(target.Confined[0], inv.Run); len(differences) != 0 {
						t.Fatal(differences)
					}
				}
			}
			if !compared {
				t.Fatal("target not compared")
			}
			for i, missing := range fake.Invocations {
				incomplete := parityRecord{Invocations: append(append([]parityRecordedInvocation{}, fake.Invocations[:i]...), fake.Invocations[i+1:]...)}
				_, reason := parityReplayRunbook(p, incomplete, target.Key)
				want := "recorded runbook key missing: " + parityJSON(missing.Key["runbook"]) + "/" + parityJSON(missing.Key["step"]) + "/" + parityJSON(missing.Key["computation"])
				if reason != want {
					t.Fatalf("missing key reason=%q want=%q", reason, want)
				}
			}
		})
	}
}

type parityKeySource struct {
	t      *testing.T
	record parityRecord
}

func (s *parityKeySource) Controls() (observe.Controls, error) {
	return observe.Controls{ReadCalibrationMoved: true}, nil
}
func (s *parityKeySource) Observe(key observe.Key, _ observe.Spec) (observe.Run, error) {
	for _, inv := range s.record.Invocations {
		if parityJSON(key) == parityJSON(inv.Key) {
			return parityRun(), nil
		}
	}
	s.t.Fatalf("served unrecorded key: %s", parityJSON(key))
	return observe.Run{}, nil
}
