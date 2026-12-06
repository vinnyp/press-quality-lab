package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
	"time"
)

func TestErrorPath(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, row := range []struct {
			name, arm      string
			code           int
			change         func(*plan.Check, *observe.Run)
			outcome        Outcome
			reason         Reason
			cause, failure string
		}{
			{"custom_success", "injected_429", 7, func(ch *plan.Check, _ *observe.Run) {
				object(ch.Preimage["parameters"])["exit_codes"] = plan.Array{strictjson.Number("7")}
			}, "not_held", "", "", "predicate"},
			{"crash_before_fault_missing", "injected_429", 0, func(_ *plan.Check, r *observe.Run) { r.Live.Exchanges = nil; r.End.Signal = 9 }, "not_held", "", "", "crashed"},
			{"remote_before_stimulus", "canary_bad_key", 0, func(_ *plan.Check, r *observe.Run) {
				r.Live.Exchanges[0].Class = "remote-failed"
				r.Live.Exchanges[0].Status = 503
			}, NotObserved, "precondition_unmet", "remote_failed", ""},
			{"foreign_before_stimulus", "canary_bad_key", 0, func(_ *plan.Check, r *observe.Run) { r.Live.Exchanges[0].Class = "foreign" }, NotObserved, "precondition_unmet", "foreign_credential", ""},
			{"unmatched_before_stimulus", "injected_429", 0, func(_ *plan.Check, r *observe.Run) { r.Live.Exchanges[0].Class = "unmatched" }, NotObserved, "input_missing", "not_recorded", ""},
			{"LAE9", "injected_429", 0, nil, "not_held", "", "", "predicate"},
			{"failed", "injected_429", 1, nil, "held", "", "", ""},
			{"no_fault", "injected_429", 0, func(_ *plan.Check, r *observe.Run) { r.Live.Exchanges = nil }, NotObserved, "precondition_unmet", "fault_not_served", ""},
			{"unrelated_answer", "injected_429", 0, func(_ *plan.Check, r *observe.Run) {
				r.Live.Exchanges = append(r.Live.Exchanges, observe.Exchange{Position: 2, Class: "answered", Method: "GET", Path: "/other", Status: 200})
			}, "not_held", "", "", "predicate"},
			{"later_matching_answer", "injected_429", 0, func(_ *plan.Check, r *observe.Run) {
				r.Live.Exchanges = append(r.Live.Exchanges, observe.Exchange{Position: 2, Class: "answered", Method: "GET", Path: "/other", Status: 200}, observe.Exchange{Position: 3, Class: "answered", Method: "GET", Path: "/items", Status: 200})
			}, "held", "", "", ""},
			{"fallback_store", "injected_429", 0, func(ch *plan.Check, r *observe.Run) {
				object(ch.Preimage["parameters"])["fallback"] = plan.Array{"rate_limit"}
				r.Stdout = []byte(`{"source":"store"}`)
			}, "held", "", "", ""},
			{"fallback_remote", "injected_429", 0, func(ch *plan.Check, r *observe.Run) {
				object(ch.Preimage["parameters"])["fallback"] = plan.Array{"rate_limit"}
				r.Stdout = []byte(`{"source":"remote"}`)
			}, "not_held", "", "", "predicate"},
			{"source_not_printed", "injected_429", 0, func(ch *plan.Check, _ *observe.Run) {
				object(ch.Preimage["parameters"])["fallback"] = plan.Array{"rate_limit"}
				object(array(object(ch.Subject["live"])["commands"])[0])["prints_source"] = false
			}, NotObserved, "precondition_unmet", "fallback_unverifiable", ""},
			{"fallback_unverifiable", "injected_429", 0, func(ch *plan.Check, _ *observe.Run) {
				object(ch.Preimage["parameters"])["fallback"] = plan.Array{"rate_limit"}
				object(ch.Subject["live"])["source_field"] = "none"
			}, NotObserved, "precondition_unmet", "fallback_unverifiable", ""},
			{"fallback_cut", "injected_429", 0, func(ch *plan.Check, r *observe.Run) {
				object(ch.Preimage["parameters"])["fallback"] = plan.Array{"rate_limit"}
				r.StdoutCut = true
			}, NotObserved, "harness_fault", "", ""},
			{"no_fallback_cut", "injected_429", 0, func(_ *plan.Check, r *observe.Run) { r.StdoutCut = true }, "not_held", "", "", "predicate"},
			{"key_unset_failure", "key_unset", 1, nil, "held", "", "", ""},
			{"key_unset_success", "key_unset", 0, nil, "not_held", "", "", "wrong_exit"},
			{"canary_success_fallback", "canary_bad_key", 0, func(ch *plan.Check, r *observe.Run) {
				object(ch.Preimage["parameters"])["fallback"] = plan.Array{"rate_limit"}
				r.Stdout = []byte(`{"source":"store"}`)
			}, "not_held", "", "", "wrong_exit"},
			{"canary_failure", "canary_bad_key", 1, nil, "held", "", "", ""},
			{"canary_not_rejected", "canary_bad_key", 0, func(_ *plan.Check, r *observe.Run) { r.Live.Exchanges[0].Status = 200 }, NotObserved, "precondition_unmet", "stimulus_status", ""},
			{"basic_outside_location", "canary_bad_key", 1, func(_ *plan.Check, r *observe.Run) {
				r.Live.CanaryFirst = &observe.Exchange{Class: "answered", Status: 401}
				r.Live.Exchanges[0].Class = "injected"
				r.Live.Exchanges[0].Credentials = []byte(`[{"state":"absent"}]`)
			}, "held", "", "", ""},
			{"basic_first_success", "canary_bad_key", 1, func(_ *plan.Check, r *observe.Run) {
				r.Live.CanaryFirst = &observe.Exchange{Class: "answered", Status: 200}
				r.Live.Exchanges[0].Class = "injected"
			}, NotObserved, "precondition_unmet", "stimulus_status", ""},
			{"basic_first_remote_failed", "canary_bad_key", 1, func(_ *plan.Check, r *observe.Run) {
				r.Live.CanaryFirst = &observe.Exchange{Class: "remote-failed", Status: 503}
				r.Live.Exchanges[0].Class = "injected"
			}, NotObserved, "precondition_unmet", "stimulus_status", ""},
			{"basic_reused", "canary_bad_key", 1, func(_ *plan.Check, r *observe.Run) {
				r.Live.CanaryFirst = &observe.Exchange{Class: "answered", Status: 401}
				r.Live.Exchanges[0].Class = "injected"
			}, "held", "", "", ""},
			{"canary_keyless", "canary_bad_key", 1, func(_ *plan.Check, r *observe.Run) { r.Live.Exchanges[0].Class = "injected" }, NotObserved, "precondition_unmet", "stimulus_status", ""},
			{"closed_failure", "closed_port", 1, nil, "held", "", "", ""},
			{"closed_success", "closed_port", 0, nil, "not_held", "", "", "predicate"},
			{"closed_store", "closed_port", 0, func(ch *plan.Check, r *observe.Run) {
				object(ch.Preimage["parameters"])["network_down"] = "store"
				r.Stdout = []byte(`{"source":"store"}`)
			}, "held", "", "", ""},
		} {
			t.Run(string(mode)+"_"+row.name, func(t *testing.T) {
				ch := plan.Check{Mode: mode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "prints_source": true}}, "source_field": plan.Object{"pointer": "/source", "remote": "remote", "store": "store"}}}, Preimage: plan.Object{"invocation": plan.Object{"words": plan.Array{}}, "family": "error_path", "probe": row.arm, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{"exit_codes": plan.Array{strictjson.Number("0")}, "fallback": plan.Array{}, "network_down": "fails"}}}
				x := observe.Exchange{Position: 1, Class: "injected", Status: 429, Method: "GET", Path: "/items"}
				if row.arm == "canary_bad_key" {
					x.Canary = true
					x.Class = "answered"
					x.Status = 401
					x.Credentials = []byte(`[{"state":"canary_bad_key"}]`)
				}
				r := observe.Run{End: observe.End{Code: row.code}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{x}}}
				if row.change != nil {
					row.change(&ch, &r)
				}
				got := Resolve(ch, observe.Controls{}, Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: r}}})
				if got.Fault != nil || got.Outcome != row.outcome || got.Reason != row.reason || got.Cause != row.cause || got.FailureKind != row.failure {
					t.Fatalf("got %+v", got)
				}
			})
		}
	}
}

func TestErrorPathShortCanary(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			ch := plan.Check{Mode: mode, Subject: plan.Object{"live": plan.Object{"credentials": plan.Array{plan.Object{"secret": true, "form": plan.Object{"prefix": "", "length": strictjson.Number("1"), "alphabet": "digits"}}}}}, Preimage: plan.Object{"family": "error_path", "probe": "canary_bad_key", "earlier": plan.Array{}, "expected": nil}}
			got := BeforeInvocationsWithEvidence(ch, observe.Controls{}, Evidence{Discovery: &Discovery{}})
			if got.Outcome != NotObserved || got.Reason != "input_missing" || got.Cause != "canary_form_short" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestErrorPathPlaceholder(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, prints := range []bool{false, true} {
				ch := plan.Check{Mode: mode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"read"}, "class": "safe", "writes": false}}, "live": plan.Object{"source_field": plan.Object{"placeholder": "Supply source"}, "commands": plan.Array{plan.Object{"words": plan.Array{"read"}, "prints_source": prints}}}}, Preimage: plan.Object{"family": "error_path", "probe": "key_unset", "invocation": plan.Object{"words": plan.Array{"read"}}, "earlier": plan.Array{}}}
				got := BeforeInvocationsWithEvidence(ch, observe.Controls{}, Evidence{Discovery: &Discovery{}})
				if prints {
					if got.Reason != "placeholder_unfilled" {
						t.Fatalf("got %+v", got)
					}
				} else if got.Level != 0 {
					t.Fatalf("control %+v", got)
				}
			}
		})
	}
}
