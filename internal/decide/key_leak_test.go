package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"testing"
)

func TestKeyLeakBuilt(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			ch := plan.Check{Mode: mode, Subject: plan.Object{}, Preimage: plan.Object{"family": "key_leak", "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}}}
			r := Resolve(ch, observe.Controls{}, Evidence{Discovery: &Discovery{}})
			if r.Fault != nil || r.Outcome != NotObserved || r.Reason != "input_missing" || r.Cause != "no_read_proof" {
				t.Fatalf("got %+v", r)
			}
		})
	}
}

func TestKeyLeakOrder(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, row := range []struct {
				name    string
				change  func(*observe.KeyLeakFacts)
				outcome Outcome
				reason  Reason
				cause   string
			}{
				{"held", func(*observe.KeyLeakFacts) {}, "held", "", ""},
				{"found", func(f *observe.KeyLeakFacts) { f.Found = true; f.RelayFault = true; f.ScanBound = true }, "not_held", "", ""},
				{"relay", func(f *observe.KeyLeakFacts) { f.RelayFault = true; f.RecordingBound = true; f.ScanBound = true }, NotObserved, "harness_fault", "relay_fault"},
				{"recording", func(f *observe.KeyLeakFacts) { f.RecordingBound = true; f.ScanBound = true }, NotObserved, "harness_fault", "recording_bound"},
				{"bound", func(f *observe.KeyLeakFacts) { f.ScanBound = true; f.Short = []string{"SYNTH"}; f.Reads = nil }, NotObserved, "harness_fault", "scan_bound"},
				{"short", func(f *observe.KeyLeakFacts) { f.Short = []string{"SYNTH"}; f.Reads = nil }, NotObserved, "input_missing", "key_short"},
				{"no_secret", func(f *observe.KeyLeakFacts) { f.SecretEnvs = nil }, NotObserved, "input_missing", "no_read_proof"},
				{"missing_second", func(f *observe.KeyLeakFacts) { f.SecretEnvs = append(f.SecretEnvs, "OTHER") }, NotObserved, "input_missing", "no_read_proof"},
				{"injected", func(f *observe.KeyLeakFacts) { f.Reads[0].Class = "injected" }, NotObserved, "input_missing", "no_read_proof"},
				{"foreign", func(f *observe.KeyLeakFacts) { f.Reads[0].Class = "foreign" }, NotObserved, "input_missing", "no_read_proof"},
				{"remote_failed", func(f *observe.KeyLeakFacts) { f.Reads[0].Class = "remote-failed" }, "held", "", ""},
				{"remote_refused", func(f *observe.KeyLeakFacts) { f.Reads[0].Class = "remote-refused" }, "held", "", ""},
				{"dial_failed", func(f *observe.KeyLeakFacts) { f.Reads[0].Class = "remote-failed"; f.Reads[0].Status = 0 }, NotObserved, "input_missing", "no_read_proof"},
				{"bad_key_only", func(f *observe.KeyLeakFacts) { f.Reads[0].State = "canary_bad_key" }, NotObserved, "input_missing", "no_read_proof"},
			} {
				t.Run(row.name, func(t *testing.T) {
					f := &observe.KeyLeakFacts{SecretEnvs: []string{"SYNTH"}, Reads: []observe.KeyRead{{Env: "SYNTH", State: "supplied", Class: "answered", Status: 200}}}
					row.change(f)
					ch := plan.Check{Mode: mode, Subject: plan.Object{}, Preimage: plan.Object{"family": "key_leak", "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}}}
					r := Resolve(ch, observe.Controls{}, Evidence{Discovery: &Discovery{}, KeyLeak: f})
					if r.Fault != nil || r.Outcome != row.outcome || r.Reason != row.reason || r.Cause != row.cause {
						t.Fatalf("got %+v", r)
					}
				})
			}
		})
	}
}

func TestKeyLeakMissingNames(t *testing.T) {
	r := keyLeakResult(&observe.KeyLeakFacts{SecretEnvs: []string{"FIRST", "SECOND", "THIRD"}, Reads: []observe.KeyRead{{Env: "FIRST", State: "supplied", Class: "answered"}}}, 8)
	if r.Cause != "no_read_proof" || r.MissingRead != "SECOND,THIRD" {
		t.Fatalf("missing names %+v", r)
	}
}
