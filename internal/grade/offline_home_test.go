package grade

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestOfflineHomeOverridesEveryNonLeftOutCheck(t *testing.T) {
	for _, remotePresent := range []bool{false, true} {
		checks := []collect.Check{
			{Plan: plan.Check{ID: "held"}, Result: decide.Result{Outcome: "held"}},
			{Plan: plan.Check{ID: "leak", Preimage: plan.Object{"family": "key_leak"}}, Result: decide.Result{Outcome: "not_held", FailureKind: "predicate"}},
			{Plan: plan.Check{ID: "placeholder"}, Result: decide.Result{Outcome: decide.NotObserved, Reason: "placeholder_unfilled"}},
			{Plan: plan.Check{ID: "unstated", Remote: plan.CallMark{Unstated: true}}, Result: decide.Result{Outcome: decide.NotObserved, Reason: "input_missing", Cause: "remote_effect_unstated"}},
		}
		if remotePresent {
			checks = append(checks, collect.Check{Plan: plan.Check{ID: "remote", Remote: plan.CallMark{LeftOut: true}}})
		}
		original := append([]collect.Check(nil), checks...)
		if action := applyOfflineHomeGuard(checks, nil); action != "" || !reflect.DeepEqual(checks, original) {
			t.Fatal("unchanged guard modified checks")
		}
		action := applyOfflineHomeGuard(checks, []string{"z/config", "a/store", "b/wal"})
		if !strings.Contains(action, "Path relative to home: a/store.") || strings.Contains(action, "z/config") {
			t.Fatalf("action order: %s", action)
		}
		for _, ch := range checks {
			if ch.Plan.Remote.LeftOut {
				if ch.Result != (decide.Result{}) {
					t.Fatal("left-out check resolved")
				}
				continue
			}
			want := decide.Result{Outcome: decide.NotObserved, Reason: "precondition_unmet", Cause: "real_home_changed", Level: 1}
			if !reflect.DeepEqual(ch.Result, want) {
				t.Fatalf("%s: %+v", ch.Plan.ID, ch.Result)
			}
		}
	}
}
