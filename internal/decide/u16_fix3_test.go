package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"testing"
)

func TestU16SeedPlaceholder(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, field := range []string{"base_url", "seed"} {
			t.Run(string(mode)+"_"+field, func(t *testing.T) {
				ch, _ := syncRunFixture(mode)
				supplied := plan.Object{"words": nil, "computation": plan.Array{"compute"}, "home": "scratch"}
				if err := MayServe(ch, supplied, nil); err != nil {
					t.Fatal(err)
				}
				if field == "seed" {
					ch.Subject[field] = plan.Object{"placeholder": "seed"}
				} else {
					object(ch.Subject["live"])[field] = plan.Object{"placeholder": "base"}
				}
				err := MayServe(ch, supplied, nil)
				fault, ok := err.(*plan.Fault)
				if !ok || fault.Rule != "QS5" || fault.Cause != "placeholder live computation" {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestU16StoreRefusal(t *testing.T) {
	ch, e := syncRunFixture(plan.LiveMode)
	ch.Preimage["probe"] = "list"
	e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{{Refusal: "QL44"}}
	if got := liveLevel7(ch, observe.Controls{}, e); got.Cause != "sync_ended" {
		t.Fatal(got)
	}
	e.Invocations[0].Run.Live.Unattributed = true
	got := liveLevel7(ch, observe.Controls{}, e)
	if got.Cause != "unattributed_exchange" {
		t.Fatal(got)
	}
	e.Invocations[0].Run.Live.Unattributed = false
	e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{{Class: "answered", Status: 200}}
	got = liveLevel7(ch, observe.Controls{}, e)
	if got.Cause != "store_not_read_alone" {
		t.Fatal(got)
	}
}

func TestU16CompletenessOrder(t *testing.T) {
	for _, cut := range []bool{false, true} {
		ch, e := syncRunFixture(plan.LiveMode)
		p := object(ch.Preimage["parameters"])
		p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
		p["end_marker"] = plan.Object{"pointer": "/done", "value": true}
		ch.Preimage["probe"] = "completeness"
		e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[],"done":false}`)
		e.Captures = e.Invocations
		e.Invocations = []observe.Invocation{{Key: observe.Key{"family": "sync"}, Run: observe.Run{End: observe.End{Code: 1}, StdoutCut: cut, Live: &observe.LiveFacts{Timing: e.Captures[0].Run.Live.Timing}}}}
		got := liveLevel7(ch, observe.Controls{}, e)
		if got.Outcome != "not_held" || got.FailureKind != "predicate" {
			t.Fatal(got)
		}
	}
}

func TestU16CompletenessEarlierDecision(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			ch, e := syncRunFixture(mode)
			p := object(ch.Preimage["parameters"])
			p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
			p["end_marker"] = plan.Object{"pointer": "/done", "value": true}
			ch.Preimage["probe"] = "completeness"
			e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[],"done":false}`)
			e.Captures = e.Invocations
			got := liveLevel7(ch, observe.Controls{}, e)
			if got.Outcome != NotObserved || got.Reason != "precondition_unmet" || got.Cause != "store_not_read_alone" {
				t.Fatal(got)
			}
		})
	}
}
