package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func assertLockedCollection(t *testing.T, ch Check, remove bool, family string) {
	t.Helper()
	want, cause := "not_observed", "home_not_inspected"
	if family == "store_unchanged" {
		cause = ""
	}
	if remove {
		want, cause = "not_held", ""
	}
	if string(ch.Result.Outcome) != want || ch.Result.Cause != cause {
		t.Fatalf("result %+v", ch.Result)
	}
	if !remove && family == "store_unchanged" && ch.Result.Reason != "harness_fault" {
		t.Fatal(ch.Result)
	}
	if remove && family == "refusal" && (ch.Result.Refusal == nil || !reflect.DeepEqual(ch.Result.Refusal.ChangedPaths, []string{"data"})) {
		t.Fatal(ch.Result)
	}
	if remove && family == "store_unchanged" && !reflect.DeepEqual(ch.Invocations[0].Run.Details.Home.Changes, []observe.HomeChange{{Path: "data", Kind: "file", Change: "removed"}}) {
		t.Fatal(ch.Invocations)
	}
}

// QP6, QP20, QP21 and QH25: complete offline collection and decisions over
// production snapshots, with a seeded file hidden by a real immutable lock.
func TestOfflineLockedHomeGrades(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("immutable home locks require macOS")
	}
	for _, family := range []string{"refusal", "store_unchanged"} {
		for _, remove := range []bool{false, true} {
			t.Run(family+map[bool]string{false: "Hidden", true: "Deleted"}[remove], func(t *testing.T) {
				base := refusalFixture(t)
				sub := base.Checks[0].Subject
				if err := os.Mkdir(filepath.Join(base.SubjectDirectory, "seed", "locked"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(base.SubjectDirectory, "seed", "locked", "hidden"), []byte("seed"), 0600); err != nil {
					t.Fatal(err)
				}
				p, err := plan.Build(plan.Input{Subject: sub, SubjectDirectory: base.SubjectDirectory, Seed: []plan.Entry{{Path: "data", Data: []byte("seed")}, {Path: "locked", Directory: true}, {Path: "locked/hidden", Data: []byte("seed")}}, Scopes: base.Scopes})
				if err != nil {
					t.Fatal(err)
				}
				kept := []plan.Check{}
				for _, ch := range p.Checks {
					if ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == family || ch.Preimage["family"] == family {
						kept = append(kept, ch)
					}
				}
				p.Checks = kept
				s, calls := lockedCollectionSource(t, remove)
				checks, err := Collect(p, s, Options{RunDirectory: t.TempDir()})
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, ch := range checks {
					if ch.Plan.Preimage["probe"] != family && ch.Plan.Preimage["family"] != family {
						continue
					}
					found = true
					assertLockedCollection(t, ch, remove, family)
				}
				if !found || calls() == 0 {
					t.Fatalf("check not exercised: found=%v calls=%d", found, calls())
				}
			})
		}
	}
}
