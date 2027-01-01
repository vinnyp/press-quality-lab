package collect_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Source-specific fixtures supply raw facts; assertions on decisions stay untagged.
func assertInspectionDecision(t *testing.T, p plan.Plan, checks []collect.Check, inspection, change, outcome, cause string) {
	t.Helper()
	found := false
	for _, ch := range checks {
		if ch.Plan.Preimage["probe"] != "refusal" {
			continue
		}
		found = true
		r := ch.Result
		if string(r.Outcome) != outcome || r.Cause != cause {
			t.Fatalf("decision: %+v", r)
		}
		if r.Refusal == nil || r.Refusal.SeedHasContent == nil || !*r.Refusal.SeedHasContent {
			t.Fatal(r)
		}
		if change == "start" && r.Reason != "could_not_start" {
			t.Fatal(r)
		}
		if change == "other" && !reflect.DeepEqual(r.Refusal.ChangedPaths, []string{"log"}) {
			t.Fatal(r.Refusal)
		}
		if change == "data" && (r.Refusal.StoreBytesChanged == nil || !*r.Refusal.StoreBytesChanged) {
			t.Fatal(r.Refusal)
		}
		if len(ch.Invocations) != 8 {
			t.Fatalf("runs: %d", len(ch.Invocations))
		}
		for _, inv := range ch.Invocations {
			refusal, ok := inv.Key["refusal"].(strictjson.Object)
			if !ok {
				t.Fatal("missing refusal role")
			}
			want := inspection == "not_finished" && refusal["role"] == "unconfirmed"
			if refusal["role"] == "unconfirmed" && (change == "data" || change == "other") && len(inv.Run.Details.Home.Changes) != 1 {
				t.Fatal("recorded change dropped")
			}
			if inv.Run.Details.Home.Incomplete != want {
				t.Fatalf("%v incomplete=%v", refusal["role"], inv.Run.Details.Home.Incomplete)
			}
		}
		listed := record.Listed(p, plan.OfflineMode, p.Checks[0].Subject, map[string]record.Resolution{ch.Plan.ID: {Result: r}}, nil)
		refusals, ok := listed["refusals"].(strictjson.Object)
		if !ok {
			t.Fatal("missing refusal listing")
		}
		details, ok := refusals["checks"].(strictjson.Array)
		if !ok || len(details) != 1 {
			t.Fatal(refusals)
		}
		detail, ok := details[0].(strictjson.Object)
		if !ok || detail["seed_has_content"] != true {
			t.Fatal(details[0])
		}
	}
	if !found {
		t.Fatal("refusal was not decided")
	}
}

// QH25, QP21: unfinished inspection preserves changes and earlier deciding failures.
// These assertions formerly used QT4 scripted host fixtures; observations are now stated directly.
func TestHomeInspectionDecision(t *testing.T) {
	for _, row := range []struct{ inspection, change, outcome, cause string }{
		{"", "", "held", ""}, {"finished", "", "held", ""},
		{"not_finished", "", "not_observed", "home_not_inspected"},
		{"not_finished", "other", "not_held", ""},
		{"not_finished", "data", "not_held", ""},
		{"not_finished", "start", "not_observed", ""},
	} {
		t.Run(row.inspection+"_"+row.change, func(t *testing.T) {
			p, checks := collectInspectionFixture(t, row.inspection, row.change)
			assertInspectionDecision(t, p, checks, row.inspection, row.change, row.outcome, row.cause)
		})
	}
}

// inspectionSource returns only the observations explicitly prepared below.
type inspectionSource map[string]observe.Run

func (s inspectionSource) Controls() (observe.Controls, error) {
	return observe.Controls{KnownFastWithin: true, PrivateCopyUnchanged: true}, nil
}
func (s inspectionSource) Observe(key observe.Key, _ observe.Spec) (observe.Run, error) {
	r, ok := s[string(strictjson.Write(strictjson.Object(key)))]
	if !ok {
		return observe.Run{}, fmt.Errorf("unstated observation: %v", key)
	}
	return r, nil
}
func collectInspectionFixture(t *testing.T, inspection, change string) (plan.Plan, []collect.Check) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "seed"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "seed", "data"), []byte("seed"), 0600); err != nil {
		t.Fatal(err)
	}
	sub := plan.Object{"subject_file_version": "1.5", "seed": "seed", "store": "data", "declared_count": strictjson.Number("2"), "runbooks": plan.Array{}, "commands": plan.Array{
		plan.Object{"words": plan.Array{"delete"}, "changes_remote": false, "class": "destructive", "writes": true, "budget_seconds": strictjson.Number("2"), "refusal": plan.Object{"args": plan.Array{"item"}, "confirm": plan.Object{"args": plan.Array{"--yes"}, "position": "end"}, "text": "confirmation required", "env": plan.Object{}, "read_back": plan.Object{"words": plan.Array{"list"}, "args": plan.Array{}}}},
		plan.Object{"words": plan.Array{"list"}, "changes_remote": false, "class": "safe", "writes": false, "budget_seconds": strictjson.Number("2")}}}
	p, err := plan.Build(plan.Input{Subject: sub, SubjectDirectory: dir, Seed: []plan.Entry{{Path: "data", Data: []byte("seed")}}, Scopes: []rulebook.Scope{"conformance", "destructive"}})
	if err != nil {
		t.Fatal(err)
	}
	kept := []plan.Check{}
	keys := []plan.Object{plan.DiscoveryKey(plan.Array{}), plan.DiscoveryKey(plan.Array{"delete"}), plan.DiscoveryKey(plan.Array{"list"})}
	for _, ch := range p.Checks {
		if ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == "refusal" {
			kept = append(kept, ch)
			if ch.Preimage["probe"] == "refusal" {
				keys = append(keys, ch.Keys...)
			}
		}
	}
	p.Checks = kept
	source := inspectionSource{}
	for _, key := range keys {
		role := ""
		if r, ok := key["refusal"].(plan.Object); ok {
			var valid bool
			role, valid = r["role"].(string)
			if !valid {
				t.Fatal("refusal role is not a string")
			}
		}
		out, code := "rows", 0
		if role == "" {
			out = "Usage: command"
			if reflect.DeepEqual(key["words"], plan.Array{"--help"}) {
				out = "Commands:\n  delete  remove items\n  list  list items\n"
			}
		}
		if role == "unconfirmed" {
			out, code = "confirmation required", 2
		}
		if role == "flag" {
			out, code = "unknown flag", 2
		}
		if role == "confirmed" {
			out = ""
		}
		if role == "read_confirmed" || role == "read_refused" && change == "data" {
			out = "different rows"
		}
		run := observe.Run{Stdout: []byte(out), StdoutSeen: int64(len(out)), End: observe.End{Code: code}}
		if role == "unconfirmed" && change == "start" {
			run.Markers.CouldNotStart = true
		}
		if role == "confirmed" || role == "unconfirmed" && (change == "other" || change == "data") {
			path, kind := "log", "created"
			if role == "confirmed" || change == "data" {
				path, kind = "data", "modified"
			}
			digest := "1111111111111111111111111111111111111111111111111111111111111111"
			run.Details.Home.Changes = []observe.HomeChange{{Path: path, Kind: "file", Change: kind, Digest: &digest}}
		}
		if role == "unconfirmed" || role == "confirmed" {
			yes := true
			run.Details.Home.ControlDetected = &yes
		}
		run.Details.Home.Incomplete = inspection == "not_finished" && role == "unconfirmed"
		source[string(strictjson.Write(key))] = run
	}
	checks, err := collect.Collect(p, source, collect.Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return p, checks
}
