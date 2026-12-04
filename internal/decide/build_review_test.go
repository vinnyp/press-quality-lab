package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"testing"
)

func TestLiveDiscoveryReadsCountOnly(t *testing.T) {
	ph := plan.Object{"placeholder": "Supply value."}
	s := plan.Object{"live": plan.Object{}, "seed": ph, "store": ph}
	ch := plan.Check{Mode: plan.LiveMode, Subject: s, Preimage: plan.Object{"family": "discovery", "probe": nil, "invocation": nil}}
	if r := level2(ch, passing(), Evidence{}); r != (Result{}) {
		t.Fatal(r)
	}
	s["declared_count"] = ph
	if r := level2(ch, passing(), Evidence{}); r.Reason != "placeholder_unfilled" || r.Cause != "" {
		t.Fatal(r)
	}
}
func TestSyncChecksResolveCommandDependencies(t *testing.T) {
	ph := plan.Object{"placeholder": "Supply value."}
	for _, probe := range []string{"run", "list", "search", "nonsense", "count", "completeness", "enumeration"} {
		for _, target := range []string{"sync", "result"} {
			if probe == "run" && target == "result" {
				continue
			}
			for _, field := range []string{"missing", "calls", "class", "writes"} {
				t.Run(probe+target+field, func(t *testing.T) {
					command := "sync"
					if target == "result" {
						command = "list"
						if probe == "search" || probe == "nonsense" {
							command = "search"
						}
						if probe == "count" {
							command = "count"
						}
					}
					commands, entries := plan.Array{}, plan.Array{}
					var selected, live plan.Object
					for _, name := range []string{"sync", "list", "search", "count"} {
						c := plan.Object{"words": plan.Array{name}, "class": "safe", "writes": false}
						l := plan.Object{"words": plan.Array{name}}
						commands = append(commands, c)
						entries = append(entries, l)
						if name == command {
							selected = c
							live = l
						}
					}
					sync := plan.Object{"command": plan.Array{"sync"}, "list": plan.Object{"words": plan.Array{"list"}}, "search": plan.Object{"words": plan.Array{"search"}}, "count": plan.Object{"words": plan.Array{"count"}}}
					l := plan.Object{"sync": sync, "commands": entries}
					ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": commands, "live": l}, Preimage: plan.Object{"family": "sync", "probe": probe, "invocation": nil}}
					if r := level2(ch, passing(), Evidence{}); r != (Result{}) {
						t.Fatalf("control: %v", r)
					}
					cause := ""
					switch field {
					case "missing":
						a := plan.Array{}
						for _, v := range entries {
							if array(object(v)["words"])[0] != command {
								a = append(a, v)
							}
						}
						l["commands"] = a
						cause = "placeholder_unfilled"
					case "calls":
						live["calls"] = ph
						cause = "placeholder_unfilled"
					default:
						selected[field] = ph
					}
					if r := level2(ch, passing(), Evidence{}); r.Reason != "placeholder_unfilled" || r.Cause != cause {
						t.Fatalf("%+v", r)
					}
				})
			}
		}
	}
}
func TestAuthoredToolDependencies(t *testing.T) {
	ph := plan.Object{"placeholder": "Supply value."}
	for _, row := range []string{"filled", "unfilled", "undeclared"} {
		t.Run(row, func(t *testing.T) {
			tool := plan.Object{"name": "read"}
			l := plan.Object{"mcp": plan.Object{"tools": plan.Array{tool}}}
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"live": l}, Preimage: plan.Object{"family": nil, "invocation": plan.Object{"tool": "read"}}}
			if row == "unfilled" {
				tool["calls"] = ph
			}
			if row == "undeclared" {
				object(l["mcp"])["tools"] = plan.Array{}
			}
			r := level2(ch, passing(), Evidence{})
			if row == "filled" {
				if r != (Result{}) {
					t.Fatal(r)
				}
			} else if r.Reason != "placeholder_unfilled" || r.Cause != "placeholder_unfilled" {
				t.Fatal(r)
			}
		})
	}
}
func TestLiveRunbookClassPlaceholderBlocksWholeBook(t *testing.T) {
	ph := plan.Object{"placeholder": "Supply class."}
	commands := plan.Array{plan.Object{"words": plan.Array{"first"}, "class": ph}, plan.Object{"words": plan.Array{"second"}, "class": "safe"}}
	steps := plan.Array{plan.Object{"call": plan.Object{"words": plan.Array{"first"}}}, plan.Object{"call": plan.Object{"words": plan.Array{"second"}}}}
	live := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"second"}}}, "runbooks": plan.Array{plan.Object{"name": "book", "steps": steps}}}
	s := plan.Object{"commands": commands, "live": live}
	ch := plan.Check{Mode: plan.LiveMode, Subject: s, Preimage: plan.Object{"family": nil, "runbook": "book", "invocation": plan.Object{"words": plan.Array{"second"}}}}
	if r := level2(ch, passing(), Evidence{}); r.Reason != "placeholder_unfilled" || r.Cause != "" {
		t.Fatal(r)
	}
	object(array(s["commands"])[0])["class"] = "safe"
	if r := level2(ch, passing(), Evidence{}); r != (Result{}) {
		t.Fatal(r)
	}
}

func TestSearchUsesExpectedRecordsWithoutListInvocation(t *testing.T) {
	sync := plan.Object{"command": plan.Array{"sync"}, "list": plan.Object{"words": plan.Array{"list"}}, "search": plan.Object{"words": plan.Array{"search"}}}
	s := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"sync"}}, plan.Object{"words": plan.Array{"search"}}}, "live": plan.Object{"sync": sync, "commands": plan.Array{plan.Object{"words": plan.Array{"sync"}}, plan.Object{"words": plan.Array{"search"}}}}}
	ch := plan.Check{Mode: plan.LiveMode, Subject: s, Preimage: plan.Object{"family": "sync", "probe": "search", "invocation": nil}}
	if r := level2(ch, passing(), Evidence{}); r != (Result{}) {
		t.Fatal(r)
	}
}

func TestPlaceholderOutputBudgetDependency(t *testing.T) {
	ph := plan.Object{"placeholder": "Supply budget."}
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"live": plan.Object{"mcp": plan.Object{"output_budget": ph}}}, Preimage: plan.Object{"family": "mcp", "probe": "forced_budget", "invocation": nil, "env": plan.Object{}, "parameters": plan.Object{"output_budget": ph}}}
	if r := level2(ch, passing(), Evidence{}); r.Reason != "placeholder_unfilled" || r.Cause != "placeholder_unfilled" {
		t.Fatal(r)
	}
	object(object(ch.Subject["live"])["mcp"])["output_budget"] = nil
	if r := level2(ch, passing(), Evidence{}); r != (Result{}) {
		t.Fatal(r)
	}
}
func TestToolStepDoesNotUseBarePlaceholderClass(t *testing.T) {
	// The tool skip is defence in depth: nil tool words cannot equal the
	// bare command's non-nil empty array under reflect.DeepEqual. Removing
	// only that skip has no failing mutant today.
	ph := plan.Object{"placeholder": "Supply class."}
	live := plan.Object{"mcp": plan.Object{"tools": plan.Array{plan.Object{"name": "read"}}}, "runbooks": plan.Array{plan.Object{"name": "tools", "steps": plan.Array{plan.Object{"call": plan.Object{"tool": "read", "arguments": plan.Object{}}}}}}}
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "class": ph}}, "live": live}, Preimage: plan.Object{"family": nil, "runbook": "tools", "invocation": plan.Object{"tool": "read"}}}
	if r := level2(ch, passing(), Evidence{}); r != (Result{}) {
		t.Fatal(r)
	}
}

// QL12 and section 12: each family placed without an entry is not observed.
func TestCommandWithoutLiveEntryCause(t *testing.T) {
	for _, family := range []string{"byte_bound", "exit_codes", "store_unchanged"} {
		t.Run(family, func(t *testing.T) {
			command := plan.Object{"words": plan.Array{"synthetic"}, "class": "safe", "writes": false}
			live := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"synthetic"}, "remote_effect": "none", "local_writes": false}}}
			s := plan.Object{"commands": plan.Array{command}, "live": live}
			ch := plan.Check{Mode: plan.LiveMode, Subject: s, Preimage: plan.Object{"family": family, "probe": nil, "invocation": plan.Object{"words": plan.Array{"synthetic"}}}}
			if got := level2(ch, passing(), Evidence{}); got != (Result{}) {
				t.Fatal("positive control", got)
			}
			live["commands"] = plan.Array{}
			if got := level2(ch, passing(), Evidence{}); got.Outcome != NotObserved || got.Reason != "placeholder_unfilled" || got.Cause != "placeholder_unfilled" {
				t.Fatal(got)
			}
		})
	}
}
