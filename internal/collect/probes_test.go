package collect

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type probeSource struct {
	keys  []observe.Key
	homes []string
}

func (s *probeSource) Controls() (observe.Controls, error) {
	return observe.Controls{SelfTestPassed: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, PrivateCopyUnchanged: true}, nil
}
func (s *probeSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	if k["home"] == "empty" {
		if reflect.DeepEqual(k["words"], plan.Array{"--help"}) {
			return help("Commands:\n  list  list items"), nil
		}
		return help("Usage: list"), nil
	}
	s.keys = append(s.keys, k)
	s.homes = append(s.homes, spec.HomePath)
	return observe.Run{Markers: observe.Markers{Confinement: true}, End: observe.End{Code: 2}}, nil
}

// QP5, QP15: assertions below cover the rules named in the proof ledger.
func TestProbeSharedRuns(t *testing.T) {
	for _, row := range []struct {
		name string
		opt  plan.Object
		want int
	}{
		{"all", nil, 3}, {"existing_exit", nil, 4}, {"flag_only", plan.Object{"long_argument": "not text"}, 2}, {"long_only", plan.Object{"unknown_flag": "pass through"}, 2}, {"none", plan.Object{"unknown_flag": "pass through", "long_argument": "not text"}, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			sub := plan.Object{"subject_file_version": "1.5", "commands": plan.Array{plan.Object{"words": plan.Array{"list"}, "changes_remote": false, "class": "safe", "writes": true, "budget_seconds": strictjson.Number("4"), "probe_opt_outs": row.opt}}, "declared_count": strictjson.Number("1"), "facts": plan.Object{"store_backed": true}, "runbooks": plan.Array{}, "offline": plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"list"}}, "args": plan.Array{"--offline"}}}}
			if row.name == "existing_exit" {
				command, ok := discoveryArray(sub["commands"])[0].(plan.Object)
				if !ok {
					t.Fatal("command fixture")
				}
				command["exit_codes"] = plan.Array{strictjson.Number("0")}
			}
			p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
			if err != nil {
				t.Fatal(err)
			}
			var kept []plan.Check
			for _, ch := range p.Checks {
				if row.name == "existing_exit" && ch.Preimage["probe"] == "exit_codes" || ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == "unknown_flag" || ch.Preimage["probe"] == "flag_named" || ch.Preimage["probe"] == "long_argument" {
					kept = append(kept, ch)
				}
			}
			p.Checks = kept
			source := &probeSource{}
			checks, err := Collect(p, source, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(source.keys) != row.want {
				t.Fatalf("runs %d want %d", len(source.keys), row.want)
			}
			homes := map[string]bool{}
			for _, h := range source.homes {
				if h == "" || homes[h] {
					t.Fatalf("home reused: %v", source.homes)
				}
				homes[h] = true
			}
			for _, k := range source.keys {
				if !reflect.DeepEqual(k["offline_args"], plan.Array{"--offline"}) {
					t.Fatalf("offline args: %#v", k)
				}
			}
			for _, ch := range checks {
				if ch.Plan.Preimage["probe"] == "discovery" || ch.Plan.Preimage["probe"] == "exit_codes" {
					continue
				}
				if len(ch.Invocations) != 2 || ch.Result.Cause != "ordinary_run_failed" {
					t.Fatalf("%+v", ch)
				}
			}
		})
	}
}
