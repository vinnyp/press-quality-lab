package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"testing"
)

func TestU8ModeDependencies(t *testing.T) {
	ph := plan.Object{"placeholder": "Supply the declaration so this grade can measure it."}
	for _, position := range []string{"base_url", "origin", "base_path", "cost_unit", "store_max_bytes", "config_paths", "key_file", "source_field", "personal_args", "mcp", "sync", "credential_env", "credential_form", "command", "tool", "budget"} {
		t.Run(position, func(t *testing.T) {
			live := plan.Object{}
			s := plan.Object{"live": live}
			held := Result{Outcome: "held", Level: 8}
			ch := plan.Check{Subject: s, Preimage: plan.Object{"dimension": "availability"}}
			if got := FinalOverride(ch, held); got != held {
				t.Fatal(got)
			}
			switch position {
			case "credential_env", "credential_form":
				c := plan.Object{}
				live["credentials"] = plan.Array{c}
				if position == "credential_env" {
					c["env"] = ph
				} else {
					c["form"] = ph
				}
			case "command":
				live["commands"] = plan.Array{plan.Object{"local_writes": ph}}
			case "tool":
				live["mcp"] = plan.Object{"tools": plan.Array{plan.Object{"needs_credential": ph}}}
			case "budget":
				live["mcp"] = plan.Object{"output_budget": ph}
			default:
				live[position] = ph
			}
			if dependency(s, plan.OfflineMode) {
				t.Fatal("offline read live")
			}
			for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
				ch.Mode = mode
				if !dependency(s, mode) {
					t.Fatal("missed live position")
				}
				if got := FinalOverride(ch, held); got.Outcome != NotObserved || got.Reason != "placeholder_unfilled" || got.Cause != "" {
					t.Fatalf("override: %+v", got)
				}
			}
		})
	}
	s := plan.Object{"secret": ph, "live": plan.Object{"source_field": plan.Object{"pointer": "/source", "remote": ph, "store": nil}, "mcp": plan.Object{"tools": plan.Array{plan.Object{"arguments": ph, "invalid_arguments": ph}}}, "runbooks": plan.Array{plan.Object{"expected": ph}}}}
	if !dependency(s, plan.OfflineMode) || dependency(s, plan.LiveMode) || dependency(s, plan.ReplayMode) {
		t.Fatal("secret or literal data read in wrong mode")
	}
}
func TestU8CreateOfflineAndLive(t *testing.T) {
	s := subject.Create("bin/synthetic")
	s["seed"], s["store"], s["secret"], s["declared_count"] = nil, nil, nil, 0
	s["facts"] = plan.Object{"read_only": true, "has_destructive_ops": false, "store_backed": false, "has_cli": true, "bounding": "none"}
	ch := plan.Check{Subject: s, Preimage: plan.Object{"probe": "discovery", "dimension": "discoverability"}}
	if r := level2(ch, passing(), Evidence{}); r != (Result{}) {
		t.Fatal(r)
	}
	if got := FinalOverride(ch, Result{Outcome: "held", Level: 8}); got.Outcome != "held" {
		t.Fatal(got)
	}
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		ch.Mode = mode
		if got := level2(ch, passing(), Evidence{}); got != (Result{Outcome: NotObserved, Reason: "placeholder_unfilled", Cause: "placeholder_unfilled", Level: 2}) {
			t.Fatalf("%s: %+v", mode, got)
		}
	}
	// Existing QS5 positions decide before a live declaration, without a cause.
	s["binary"] = plan.Object{"placeholder": "Name the binary so the grade can run it."}
	if got := level2(ch, passing(), Evidence{}); got.Cause != "" || got.Reason != "placeholder_unfilled" {
		t.Fatal(got)
	}
}
func TestU8LiveCheckPositions(t *testing.T) {
	ph := plan.Object{"placeholder": "Supply this declaration so the probe can run."}
	rows := []struct{ family, field string }{{"mcp", "mcp"}, {"sync", "sync"}, {"source_label", "source_field"}, {"key_leak", "key_file"}, {"key_leak", "store_max_bytes"}, {"bare", "personal_args"}, {"bare", "config_paths"}}
	for _, row := range rows {
		t.Run(row.family+"/"+row.field, func(t *testing.T) {
			live := plan.Object{}
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"live": live}, Preimage: plan.Object{"family": row.family}}
			if got := level2(ch, passing(), Evidence{}); got != (Result{}) {
				t.Fatal(got)
			}
			live[row.field] = ph
			if got := level2(ch, passing(), Evidence{}); got.Cause != "placeholder_unfilled" || got.Reason != "placeholder_unfilled" {
				t.Fatal(got)
			}
			ch.Mode = plan.OfflineMode
			if got := level2(ch, passing(), Evidence{}); got != (Result{}) {
				t.Fatal(got)
			}
		})
	}
}
