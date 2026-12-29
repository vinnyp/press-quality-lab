package collect

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QO8: unchecked placeholder setup blocks its whole tail; a class outside
// destructive blocks the prefix too. Earlier steps otherwise still run.
func TestU7UncheckedPlaceholder(t *testing.T) {
	for _, field := range []string{"class", "writes"} {
		for _, destructive := range []bool{false, true} {
			t.Run(field+map[bool]string{false: "Outside", true: "Inside"}[destructive], func(t *testing.T) {
				base := loopPlan(t, plan.Array{loopStep("first", loopCheck()), loopStep("setup"), loopStep("last", loopCheck())})
				sub := base.Checks[0].Subject
				command := plan.Object{"words": plan.Array{"setup"}, "class": "safe", "writes": false}
				sub["commands"] = append(discoveryArray(sub["commands"]), command)
				scopes := []rulebook.Scope{"conformance"}
				if destructive {
					scopes = append(scopes, "destructive")
				}
				positive := authoredPlan(t, sub, scopes)
				control := loopSourceWith(func(observe.Key) observe.Run { return cleanLoopRun() })
				if got, err := Collect(positive, control, Options{RunDirectory: t.TempDir()}); err != nil || len(got) != 2 || !reflect.DeepEqual(stepsServed(control), []any{"first", "setup", "last"}) {
					t.Fatalf("control %+v %v %v", got, err, control.keys)
				}
				command[field] = plan.Object{"placeholder": "Supply it."}
				p := authoredPlan(t, sub, scopes)
				source := loopSourceWith(func(observe.Key) observe.Run { return cleanLoopRun() })
				got, err := Collect(p, source, Options{RunDirectory: t.TempDir()})
				if err != nil || len(got) != 2 {
					t.Fatalf("%+v %v", got, err)
				}
				var want []any
				if field != "class" || destructive {
					want = []any{"first"}
				}
				if !reflect.DeepEqual(stepsServed(source), want) {
					t.Fatalf("starts %v want %v", stepsServed(source), want)
				}
				for _, ch := range got {
					if ch.Plan.Preimage["step"] == "last" || want == nil {
						if ch.Result.Outcome != "not_observed" || ch.Result.Reason != "placeholder_unfilled" {
							t.Fatal(ch.Result)
						}
					}
				}
			})
		}
	}
}

// QO8, QS5 and section 2: one placeholder dependency suppresses every call
// of a planted-secret check, including an earlier fully specified command.
func TestU7PlantedPlaceholderStartsNeither(t *testing.T) {
	p := loopPlan(t, plan.Array{loopStep("first", loopCheck())})
	sub := p.Checks[0].Subject
	sub["declared_count"] = strictjson.Number("2")
	homes, fixture := homeFixture(t, &homeFake{})
	sub["seed"] = fixture.Subject["seed"]
	sub["secret"] = plan.Object{"kind": "file", "path": "token", "token": "secret-token", "commands": plan.Array{plan.Array{"first"}, plan.Array{"second"}}}
	first := plan.Object{"words": plan.Array{"first"}, "changes_remote": false, "class": "safe", "writes": false}
	second := plan.Object{"words": plan.Array{"second"}, "changes_remote": false, "class": "safe", "writes": false}
	sub["commands"] = append(discoveryArray(sub["commands"]), first, second)
	built, err := plan.Build(plan.Input{Subject: sub, Seed: fixture.Seed, Scopes: []rulebook.Scope{"conformance"}})
	if err != nil {
		t.Fatal(err)
	}
	var checks []plan.Check
	for _, ch := range built.Checks {
		if ch.Preimage["probe"] == "planted_secret" || ch.Preimage["probe"] == "discovery" {
			checks = append(checks, ch)
		}
	}
	built.Checks, built.Runbooks = checks, nil
	built.SubjectDirectory = homes.directory
	newSource := func() *loopSource {
		return loopSourceWith(func(k observe.Key) observe.Run {
			if k["home"] == "empty" {
				if len(discoveryArray(k["words"])) == 1 {
					return help("Commands:\n  first  first\n  second  second\n")
				}
				return help("Usage: leaf\n")
			}
			return cleanLoopRun()
		})
	}
	control := newSource()
	if _, err := Collect(built, control, Options{RunDirectory: t.TempDir()}); err != nil || len(control.keys) != 5 {
		t.Fatalf("control %v keys %v", err, control.keys)
	}
	second["writes"] = plan.Object{"placeholder": "Supply writes."}
	source := newSource()
	got, err := Collect(built, source, Options{RunDirectory: t.TempDir()})
	if err != nil || len(got) != 2 || len(source.keys) != 3 {
		t.Fatalf("%+v %v keys %v", got, err, source.keys)
	}
	for _, ch := range got {
		if ch.Plan.Preimage["probe"] == "planted_secret" && ch.Result.Reason != "placeholder_unfilled" {
			t.Fatal(ch.Result)
		}
	}
}

// QA4 and section 2: a crashed or unstarted step still runs its computation.
func TestU7ComputationAfterFailedStart(t *testing.T) {
	for _, crash := range []bool{false, true} {
		t.Run(map[bool]string{false: "Unstarted", true: "Crash"}[crash], func(t *testing.T) {
			check := loopCheck()
			check["expected"] = plan.Object{"computation": loopComp("compute")}
			p := loopPlan(t, plan.Array{loopStep("first", check)})
			source := loopSourceWith(func(k observe.Key) observe.Run {
				r := cleanLoopRun()
				if k["computation"] == nil {
					if crash {
						r.End.Signal = 11
					} else {
						r.Markers.CouldNotStart = true
					}
				}
				return r
			})
			_, err := Collect(p, source, Options{RunDirectory: t.TempDir()})
			if err != nil || len(source.keys) != 2 || source.keys[0]["computation"] != nil || source.keys[1]["computation"] == nil {
				t.Fatalf("keys %v err %v", source.keys, err)
			}
		})
	}
}

// QO8: a required check blocked by its setup placeholder still needs the
// earlier fully specified setup prefix, even when that prefix has no checks.
func TestU7UncheckedPrefixStillRuns(t *testing.T) {
	base := loopPlan(t, plan.Array{loopStep("prefix"), loopStep("blocked"), loopStep("last", loopCheck())})
	sub := base.Checks[0].Subject
	sub["commands"] = append(discoveryArray(sub["commands"]), plan.Object{"words": plan.Array{"blocked"}, "class": "safe", "writes": plan.Object{"placeholder": "Supply writes."}})
	p := authoredPlan(t, sub, []rulebook.Scope{"conformance"})
	source := loopSourceWith(func(observe.Key) observe.Run { return cleanLoopRun() })
	got, err := Collect(p, source, Options{RunDirectory: t.TempDir()})
	if err != nil || len(got) != 1 || !reflect.DeepEqual(stepsServed(source), []any{"prefix"}) || got[0].Result.Reason != "placeholder_unfilled" {
		t.Fatalf("got %+v err %v starts %v", got, err, stepsServed(source))
	}
}

// QH25: shared collection selects the new coverage rules for offline only.
func TestU7HomeComparatorMode(t *testing.T) {
	before := observe.HomeSnapshot{Entries: []observe.HomeEntry{{Path: "locked", Kind: "directory"}, {Path: "locked/data", Kind: "file", Digest: "seed"}}}
	after := observe.HomeSnapshot{Unreadable: true, Entries: []observe.HomeEntry{{Path: "locked", Kind: "directory", Unreadable: true}}}
	for _, row := range []struct {
		mode plan.Mode
		want int
	}{{plan.OfflineMode, 0}, {plan.LiveMode, 1}, {plan.ReplayMode, 1}} {
		source := newHomeSource(plan.Plan{Checks: []plan.Check{{Mode: row.mode}}}, loopSourceWith(func(observe.Key) observe.Run { return cleanLoopRun() }), Options{})
		changes, fault := source.preparation.compare(before, after)
		if len(changes) != row.want || !fault {
			t.Fatalf("%s changes %+v fault %v", row.mode, changes, fault)
		}
	}
}
