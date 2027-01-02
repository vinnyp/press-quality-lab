package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestOfflineUnstatedPrecedence(t *testing.T) {
	ch := plan.Check{Subject: plan.Object{}, Remote: plan.CallMark{Unstated: true}, Preimage: plan.Object{"probe": "bare", "earlier": plan.Array{}, "expected": nil}}
	facts := Evidence{Discovery: &Discovery{Ran: true, Missing: true}}
	r := Resolve(ch, observe.Controls{}, facts)
	if r.Outcome != NotObserved || r.Reason != "input_missing" || r.Cause != "remote_effect_unstated" {
		t.Fatal(r)
	}
	ch.Subject["binary"] = plan.Object{"placeholder": "supply binary"}
	if r := Resolve(ch, observe.Controls{}, facts); r.Reason != "placeholder_unfilled" {
		t.Fatalf("placeholder precedence: reason=%q want %q: %+v", r.Reason, "placeholder_unfilled", r)
	}
}

func TestDiscoveryGroupLeft(t *testing.T) {
	ch := plan.Check{Subject: plan.Object{"subject_file_version": "1.5", "commands": plan.Array{}, "declared_count": strictjson.Number("0")}, Preimage: plan.Object{"probe": "discovery", "expected": nil, "earlier": plan.Array{}}}
	d := &Discovery{Ran: true, Invocations: []observe.Invocation{{Run: observe.Run{GroupLeft: true}}}}
	r := Resolve(ch, observe.Controls{PrivateCopyUnchanged: true}, Evidence{Discovery: d})
	if r.Outcome != NotObserved || r.Reason != "harness_fault" || r.Level != 7 {
		t.Fatal(r)
	}
	// Only discovery consumes its walk's leftover group; a later check uses its own runs.
	ch.Keys = []plan.Object{{"words": plan.Array{}}}
	ch.Preimage["probe"] = "bare"
	ch.Preimage["words"] = plan.Array{}
	ch.Preimage["parameters"] = plan.Object{}
	r = Resolve(ch, observe.Controls{PrivateCopyUnchanged: true}, Evidence{Discovery: d, Invocations: []observe.Invocation{{Run: observe.Run{}}}})
	if r.Outcome != "held" {
		t.Fatal(r)
	}
}

func TestDiscoveryUnstatedOutsideScope(t *testing.T) {
	for _, count := range []string{"1", "2"} {
		t.Run(count, func(t *testing.T) {
			ch := plan.Check{Subject: plan.Object{"subject_file_version": "1.5", "commands": plan.Array{plan.Object{"words": plan.Array{"delete"}, "class": "destructive"}}, "declared_count": strictjson.Number(count)}, Preimage: plan.Object{"probe": "discovery", "expected": nil, "earlier": plan.Array{}}}
			r := Resolve(ch, observe.Controls{PrivateCopyUnchanged: true}, Evidence{Discovery: &Discovery{Ran: true, FoundCount: 1}})
			if count == "1" {
				if r.Outcome != NotObserved || r.Cause != "remote_effect_unstated" || r.Reason != "input_missing" {
					t.Fatalf("discovery outcome=%q: %+v", r.Outcome, r)
				}
			} else if r.Outcome != "not_held" || r.FailureKind != "predicate" {
				t.Fatal(r)
			}
		})
	}
}

// QD3: a found command the file never declared has no statement, even when the count matches.
func TestDiscoveryUndeclaredHasNoStatement(t *testing.T) {
	for _, row := range []struct {
		undeclared bool
		count      string
		want       Outcome
	}{{false, "2", "held"}, {true, "2", NotObserved}, {true, "1", "not_held"}} {
		ch := plan.Check{Subject: plan.Object{"subject_file_version": "1.5", "commands": plan.Array{plan.Object{"words": plan.Array{"list"}, "changes_remote": false}}, "declared_count": strictjson.Number(row.count)}, Preimage: plan.Object{"probe": "discovery", "expected": nil, "earlier": plan.Array{}}}
		r := Resolve(ch, observe.Controls{PrivateCopyUnchanged: true}, Evidence{Discovery: &Discovery{Ran: true, FoundCount: 2, Undeclared: row.undeclared}})
		if r.Outcome != row.want || (row.want == NotObserved) != (r.Reason == "input_missing" && r.Cause == "remote_effect_unstated") {
			t.Fatalf("%+v: %+v", row, r)
		}
	}
}
