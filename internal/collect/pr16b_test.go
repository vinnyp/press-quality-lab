package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"testing"
)

func TestChecksWithSameInvocationKey(t *testing.T) {
	// QO2, QO5: successful probes hold even when their planned keys match.
	subject := plan.Object{"subject_file_version": "1.5", "commands": plan.Array{plan.Object{"words": plan.Array{}, "changes_remote": false, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}, "budget_seconds": strictjson.Number("10"), "byte_bound": strictjson.Number("100")}}, "runbooks": plan.Array{}, "offline": plan.Array{}, "bookkeeping": plan.Array{}, "seed": nil, "store": nil, "secret": nil, "declared_count": strictjson.Number("0")}
	p, err := plan.Build(plan.Input{Subject: subject, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
	if err != nil {
		t.Fatal(err)
	}
	checks := []plan.Check{}
	for _, ch := range p.Checks {
		if ch.Preimage["probe"] == "bare" || ch.Preimage["probe"] == "exit_codes" {
			checks = append(checks, ch)
		}
	}
	for _, ch := range p.Checks {
		if ch.Preimage["probe"] == "discovery" {
			checks = append([]plan.Check{ch}, checks...)
			break
		}
	}
	p.Checks = checks
	if len(checks) != 3 || len(checks[1].Keys) != 1 || !reflect.DeepEqual(checks[1].Keys, checks[2].Keys) {
		t.Fatalf("fixture must share one key: %+v", checks)
	}
	source := loopSourceWith(func(key observe.Key) observe.Run {
		if reflect.DeepEqual(key["words"], strictjson.Array{"--help"}) {
			return help("Usage: subject\n")
		}
		return cleanLoopRun()
	})
	got, err := Collect(p, source, Options{RunDirectory: t.TempDir()})
	if err != nil || len(got) != 3 {
		t.Fatalf("collect %v %v", got, err)
	}
	for _, ch := range got[1:] {
		if ch.Result.Level != 8 || ch.Result.Outcome != "held" || ch.Result.Reason != "" {
			t.Fatalf("result %+v", ch.Result)
		}
	}
	if len(source.keys) != 3 {
		t.Fatalf("invocations %d want 3", len(source.keys))
	}
}
