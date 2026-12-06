package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"testing"
	"time"
)

func TestU16aMixedRunbook(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			p := u16aMixedPlan(t, mode)
			stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				if k["kind"] == "tool_call" || k["kind"] == "server_start" {
					r.Live.MCP = &observe.MCPFacts{Kind: "result", Content: []byte("ok")}
				}
				return r
			}}
			source := &u16aCloseObserver{liveStub: stub}
			got, err := CollectLive(p, source, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 5 || len(stub.keys) != 6 {
				t.Fatalf("checks %d invocations %d", len(got), len(stub.keys))
			}
			for _, ch := range got[1:] {
				if ch.Result.Outcome != "held" {
					t.Fatalf("%s %+v", ch.Plan.ID, ch.Result)
				}
			}
			if !source.closedWithHome {
				t.Fatal("runbook home removed before server shutdown")
			}
			if stub.keys[2]["kind"] != "server_start" || stub.keys[3]["kind"] != "tool_call" {
				t.Fatalf("server start order: %+v", stub.keys)
			}
			for i := 2; i < len(stub.homes); i++ {
				if stub.homes[i] != stub.homes[1] {
					t.Fatal("runbook home changed")
				}
			}
		})
	}
}

func u16aMixedPlan(t *testing.T, mode plan.Mode) plan.Plan {
	t.Helper()
	n := func(s string) strictjson.Number { return strictjson.Number(s) }
	sub := plan.Object{"declared_count": n("0"), "commands": plan.Array{plan.Object{"words": plan.Array{"read"}, "class": "safe", "writes": false, "exit_codes": plan.Array{n("0")}}}, "runbooks": plan.Array{}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"read"}}}, "mcp": plan.Object{"tools": plan.Array{plan.Object{"name": "read", "budget_seconds": n("29")}}}}}
	start := plan.ServerStartKey("authored", nil, 1)
	keys := []plan.Object{plan.LiveStepKey(sub, "authored", "first", 1, plan.Array{"read"}), plan.ToolCallKey(start, "read", plan.Object{}, 1), plan.LiveStepKey(sub, "authored", "middle", 3, plan.Array{"read"}), plan.ToolCallKey(start, "read", plan.Object{}, 2)}
	checks := []plan.Check{{ID: "discovery", Mode: mode, Subject: sub, Preimage: plan.Object{"family": "discovery", "expected": nil, "earlier": plan.Array{}}}}
	book := plan.Runbook{}
	earlier := plan.Array{}
	declarations := plan.Array{}
	for i, key := range keys {
		name := []string{"first", "toolone", "middle", "tooltwo"}[i]
		inv := plan.Object{"words": plan.Array{"read"}, "args": plan.Array{}}
		call := plan.Object{"words": plan.Array{"read"}}
		if key["kind"] == "tool_call" {
			inv = plan.Object{"tool": "read", "arguments": plan.Object{}}
			call = inv
		}
		id := "check" + name
		checks = append(checks, plan.Check{ID: id, Mode: mode, Subject: sub, Keys: []plan.Object{key}, Preimage: plan.Object{"family": nil, "probe": nil, "runbook": "authored", "step": name, "predicate": "stdout_equals", "invocation": inv, "expected": plan.Object{"literal": "ok"}, "earlier": append(plan.Array{}, earlier...), "budget_seconds": n("7"), "parameters": plan.Object{"exit_codes": nil}}})
		book.Steps = append(book.Steps, plan.Step{Key: key, BudgetSeconds: n("7"), Required: []int{i + 1}})
		earlier = append(earlier, id)
		declarations = append(declarations, plan.Object{"name": name, "call": call})
	}
	live, ok := sub["live"].(plan.Object)
	if !ok {
		t.Fatal("live object")
	}
	live["runbooks"] = plan.Array{plan.Object{"name": "authored", "steps": declarations}}

	if invocationBudget(checks[2], keys[1]) != n("7") {
		t.Fatal("authored tool budget")
	}
	return plan.Plan{Checks: checks, Runbooks: []plan.Runbook{book}}
}

func TestU16aServerStartFailures(t *testing.T) {
	for _, row := range []struct {
		name                   string
		change                 func(observe.Run) observe.Run
		outcome, reason, cause string
	}{
		{"Handshake", func(r observe.Run) observe.Run { r.Live.MCP.Faulted = true; return r }, "not_held", "", ""},
		{"Launch", func(r observe.Run) observe.Run { r.Live.CouldNotStart = true; return r }, "not_observed", "could_not_start", ""},
		{"Copy", func(r observe.Run) observe.Run { return observe.Run{CopyChanged: true} }, "not_observed", "harness_fault", ""},
		{"Remote", func(r observe.Run) observe.Run {
			r.Live.Exchanges = []observe.Exchange{{Class: "remote-failed", Position: 1}}
			return r
		}, "not_observed", "precondition_unmet", "remote_failed"},
	} {
		t.Run(row.name, func(t *testing.T) {
			p := u16aMixedPlan(t, plan.LiveMode)
			stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				if k["kind"] == "server_start" {
					r.Live.MCP = &observe.MCPFacts{Kind: "result"}
					return row.change(r)
				}
				if k["kind"] == "tool_call" {
					r.Live.MCP = &observe.MCPFacts{Kind: "result"}
				}
				return r
			}}
			got, err := CollectLive(p, stub, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
<<<<<<< HEAD
			wantCalls := 3
			if row.name == "Remote" {
				wantCalls = 4
				if len(stub.keys) < 4 || stub.keys[3]["kind"] != "tool_call" {
					t.Fatalf("covered start suppressed first tool call: %+v", stub.keys)
				}
			}
			if len(stub.keys) != wantCalls {
				t.Fatalf("invocations %+v want %d", stub.keys, wantCalls)
=======
			wantCalls := 5
			if row.name == "Remote" {
				wantCalls = 6
			}
			if len(stub.keys) != wantCalls {
				t.Fatalf("later invocation ran %+v", stub.keys)
>>>>>>> wip/u16afix
			}
			first := got[2].Result
			if string(first.Outcome) != row.outcome || string(first.Reason) != row.reason || first.Cause != row.cause {
				t.Fatalf("first tool %+v", first)
			}
			for _, ch := range got[3:] {
				if ch.Result.Reason != "earlier_step_failed" {
					t.Fatalf("later step %+v", ch.Result)
				}
			}
		})
	}
}

func TestU16aRunbookPlaceholders(t *testing.T) {
	for _, name := range []string{"MissingCommand", "CommandPlaceholder", "MCPPlaceholder"} {
		t.Run(name, func(t *testing.T) {
			p := u16aMixedPlan(t, plan.LiveMode)
			live := discoveryObject(p.Checks[0].Subject["live"])
			index, invocations := 1, 4
			switch name {
			case "MissingCommand":
				live["commands"] = plan.Array{}
			case "CommandPlaceholder":
				discoveryObject(discoveryArray(live["commands"])[0])["calls"] = plan.Object{"placeholder": "Supply calls."}
			case "MCPPlaceholder":
				live["mcp"] = plan.Object{"placeholder": "Supply MCP."}
				index, invocations = 2, 3
			}
			stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				if k["kind"] == "server_start" || k["kind"] == "tool_call" {
					r.Live.MCP = &observe.MCPFacts{Kind: "result"}
				}
				return r
			}}
			got, err := CollectLive(p, stub, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(stub.keys) != invocations {
				t.Fatalf("placeholder invoked source %+v", stub.keys)
			}
			if got[index].Result.Reason != "placeholder_unfilled" {
				t.Fatalf("placeholder %+v", got[index].Result)
			}
			for j, ch := range got[index+1:] {
				want := "earlier_step_failed"
				// QL42 step 4 still precedes step 6 for a later step with
				// its own unfilled declaration.
				if j == 1 {
					want = "placeholder_unfilled"
				}
				if string(ch.Result.Reason) != want {
					t.Fatalf("later step %+v", ch.Result)
				}
			}
		})
	}
}

func TestU16aOutsideToolStep(t *testing.T) {
	p := u16aMixedPlan(t, plan.LiveMode)
	p.Checks = append(p.Checks[:2], p.Checks[3:]...)
	p.Runbooks[0].Steps[1].Required = nil
	p.Runbooks[0].Steps[1].Outside = []string{"checktoolone"}
	for i := 2; i < len(p.Runbooks[0].Steps); i++ {
		p.Runbooks[0].Steps[i].Required[0]--
	}
	stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
		if k["kind"] == "tool_call" {
			r.Live.MCP = &observe.MCPFacts{Kind: "result", Content: []byte("ok")}
		}
		return r
	}}
	got, err := CollectLive(p, stub, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || len(stub.keys) != 5 || stub.keys[2]["kind"] != "tool_call" {
		t.Fatalf("outside tool skipped: checks %d keys %+v", len(got), stub.keys)
	}
	for _, ch := range got[1:] {
		if ch.Result.Outcome != "held" {
			t.Fatalf("%+v", ch.Result)
		}
	}
}

type u16aCloseObserver struct {
	*liveStub
	closedWithHome bool
}

func (s *u16aCloseObserver) CloseMCP() error {
	if len(s.keys) == 6 {
		if _, err := os.Stat(s.homes[5]); err == nil {
			s.closedWithHome = true
		}
	}
	return nil
}

func TestU16aFix4CoveredStart(t *testing.T) {
	for _, name := range []string{"Remote", "Bound", "Ceiling", "Shortfall"} {
		t.Run(name, func(t *testing.T) {
			p := u16aMixedPlan(t, plan.LiveMode)
			stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				if k["kind"] == "server_start" {
					r.Live.MCP = &observe.MCPFacts{Kind: "result"}
					switch name {
					case "Remote":
						r.Live.Exchanges = []observe.Exchange{{Class: "remote-failed", Position: 1}}
					case "Bound":
						r.Live.RecordingBound = true
					case "Ceiling":
						r.Live.Timing.AtCeiling = true
						r.Live.Timing.Ceiling = time.Second
						r.Live.Timing.Elapsed = time.Second
						r.Live.Timing.Deadline = 2 * time.Second
					case "Shortfall":
						r.Live.MCP.Kind = "result"
						discoveryObject(discoveryObject(p.Checks[0].Subject["live"])["mcp"])["calls_per_start"] = plan.Object{"min": strictjson.Number("1")}
					}
				}
				if k["kind"] == "tool_call" {
					r.Live.MCP = &observe.MCPFacts{Kind: "result"}
				}
				return r
			}}
			got, err := CollectLive(p, stub, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(stub.keys) != 6 {
				t.Fatalf("invocations %+v", stub.keys)
			}
			if got[2].Result.Outcome != "not_observed" {
				t.Fatalf("start result %+v", got[2].Result)
			}
			for _, ch := range got[3:] {
				if ch.Result.Reason != "earlier_step_failed" {
					t.Fatalf("later result %+v", ch.Result)
				}
			}
		})
	}
}

func TestU16aFix4OutsideAfterCoveredStart(t *testing.T) {
	p := u16aMixedPlan(t, plan.LiveMode)
	p.Checks = append(p.Checks[:3], p.Checks[4:]...)
	p.Runbooks[0].Steps[2].Required = nil
	p.Runbooks[0].Steps[2].Outside = []string{"checkmiddle"}
	p.Runbooks[0].Steps[3].Required[0]--
	stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
		if k["kind"] == "server_start" || k["kind"] == "tool_call" {
			r.Live.MCP = &observe.MCPFacts{Kind: "result"}
		}
		if k["kind"] == "server_start" {
			r.Live.Exchanges = []observe.Exchange{{Class: "remote-failed", Position: 1}}
		}
		return r
	}}
	got, err := CollectLive(p, stub, Options{RunDirectory: t.TempDir()})
	if err != nil || len(got) != 4 || len(stub.keys) != 6 || stub.keys[4]["step"] != "middle" {
		t.Fatalf("checks %d keys %+v err %v", len(got), stub.keys, err)
	}
}
