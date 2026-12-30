package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestModeDependencies(t *testing.T) {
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
func TestCreateOfflineAndLive(t *testing.T) {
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
func TestLiveCheckPositions(t *testing.T) {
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

func TestLiveInvocationDependencies(t *testing.T) {
	ph := plan.Object{"placeholder": "Supply the declaration."}
	s := subject.Create("bin/synthetic")
	s["seed"], s["store"], s["secret"], s["declared_count"] = nil, nil, nil, 0
	s["commands"] = plan.Array{plan.Object{"words": plan.Array{"get"}, "class": "safe", "writes": false}}
	l := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"get"}}}}
	s["live"] = l
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, field := range []string{"remote_effect", "remote_safe", "local_writes", "calls"} {
			t.Run(string(mode)+"/"+field, func(t *testing.T) {
				entry := object(array(l["commands"])[0])
				ch := plan.Check{Mode: mode, Subject: s, Preimage: plan.Object{"family": "byte_bound", "invocation": plan.Object{"words": plan.Array{"get"}, "args": plan.Array{}}}}
				if got := level2(ch, passing(), Evidence{}); got != (Result{}) {
					t.Fatal(got)
				}
				entry[field] = ph
				if got := level2(ch, passing(), Evidence{}); got.Cause != "placeholder_unfilled" {
					t.Fatal(got)
				}
				ch.Mode = plan.OfflineMode
				if got := level2(ch, passing(), Evidence{}); got != (Result{}) {
					t.Fatal(got)
				}
				delete(entry, field)
				l["commands"] = plan.Array{}
				ch.Mode = mode
				if got := level2(ch, passing(), Evidence{}); got.Cause != "placeholder_unfilled" {
					t.Fatal(got)
				}
				l["commands"] = plan.Array{entry}
			})
		}
	}
	// The offline declaration is reached through the live invocation too.
	c := object(array(s["commands"])[0])
	c["writes"] = ph
	ch := plan.Check{Mode: plan.LiveMode, Subject: s, Preimage: plan.Object{"family": "byte_bound", "invocation": plan.Object{"words": plan.Array{"get"}, "args": plan.Array{}}}}
	if got := level2(ch, passing(), Evidence{}); got.Reason != "placeholder_unfilled" || got.Cause != "" {
		t.Fatal(got)
	}
}

func TestLiveToolDependenciesArePerInvocation(t *testing.T) {
	ph := plan.Object{"placeholder": "Supply the declaration."}
	for _, probe := range []string{"start", "listing", "call", "forced_budget"} {
		for _, tool := range []string{"filled", "unfilled"} {
			t.Run(probe+"/"+tool, func(t *testing.T) {
				m := plan.Object{"tools": plan.Array{plan.Object{"name": "filled"}, plan.Object{"name": "unfilled", "calls": ph}}, "output_budget": ph}
				ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"live": plan.Object{"mcp": m}}, Preimage: plan.Object{"family": "mcp", "probe": probe, "invocation": nil}}
				if probe == "call" || probe == "forced_budget" {
					ch.Preimage["invocation"] = plan.Object{"tool": tool, "arguments": plan.Object{}}
				}
				want := Result{}
				if probe == "forced_budget" || probe == "call" && tool == "unfilled" {
					want = Result{Outcome: NotObserved, Reason: "placeholder_unfilled", Cause: "placeholder_unfilled", Level: 2}
				}
				if got := level2(ch, passing(), Evidence{}); got != want {
					t.Fatalf("got %+v want %+v", got, want)
				}
			})
		}
	}
}

func TestLiveGlobalAndGeneratedDependencies(t *testing.T) {
	ph := plan.Object{"placeholder": "Supply the declaration."}
	for _, field := range []string{"base_url", "origin", "base_path", "cost_unit", "config_paths", "credential_env", "credential_form", "personal_args"} {
		for _, authored := range []bool{false, true} {
			t.Run(field+map[bool]string{true: "/authored", false: "/generated"}[authored], func(t *testing.T) {
				l := plan.Object{}
				ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"live": l}, Preimage: plan.Object{"family": "bare"}}
				if authored {
					ch.Preimage["family"] = nil
				}
				if got := level2(ch, passing(), Evidence{}); got != (Result{}) {
					t.Fatal(got)
				}
				switch field {
				case "credential_env":
					l["credentials"] = plan.Array{plan.Object{"env": ph}}
				case "credential_form":
					l["credentials"] = plan.Array{plan.Object{"form": ph}}
				default:
					l[field] = ph
				}
				want := Result{Outcome: NotObserved, Reason: "placeholder_unfilled", Cause: "placeholder_unfilled", Level: 2}
				if authored && field == "personal_args" {
					want = Result{}
				}
				if got := level2(ch, passing(), Evidence{}); got != want {
					t.Fatalf("got %+v want %+v", got, want)
				}
				if got := FinalOverride(ch, Result{Outcome: "held", Level: 8}); got.Outcome != NotObserved {
					t.Fatal(got)
				}
			})
		}
	}
}

func TestPlacedLiveInvocationPlaceholder(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("../..", kitpath.Current, "cases/case-190/subject.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, refusal := subject.Parse(data)
	if refusal != nil {
		t.Fatal(refusal)
	}
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		p, err := plan.Build(plan.Input{Mode: mode, Subject: s, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, ch := range p.Checks {
			if ch.Preimage["family"] != "byte_bound" {
				continue
			}
			inv := object(ch.Preimage["invocation"])
			if inv["words"] == nil {
				t.Fatal("missing QL3 invocation")
			}
			found = true
			if got := level2(ch, passing(), Evidence{}); got != (Result{}) {
				t.Fatal(got)
			}
			command := plan.DeclaredCommand(s, array(inv["words"]))
			for _, v := range array(object(s["live"])["commands"]) {
				entry := object(v)
				if !reflect.DeepEqual(entry["words"], command["words"]) {
					continue
				}
				old := entry["local_writes"]
				entry["local_writes"] = plan.Object{"placeholder": "Declare local writes."}
				if got := level2(ch, passing(), Evidence{}); got.Cause != "placeholder_unfilled" {
					t.Fatal(got)
				}
				entry["local_writes"] = old
			}
		}
		if !found {
			t.Fatal("no placed byte bound")
		}
	}
}
