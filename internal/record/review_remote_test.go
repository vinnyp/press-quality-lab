package record

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QE25: remote probes are placed but never measured; remote checks read no rows.
func TestRemoteListedThroughCollection(t *testing.T) {
	sub := Object{"subject_file_version": "1.5", "facts": Object{"store_backed": true}, "runbooks": Array{}, "commands": Array{Object{"words": Array{"send"}, "class": "safe", "changes_remote": true, "rows": Object{"offline": Object{"format": "json", "pointer": ""}, "may_be_empty": "optional"}}}}
	p := plan.Plan{Scopes: []rulebook.Scope{"conformance"}}
	for _, probe := range []string{"unknown_flag", "long_argument", "byte_bound", "exit_codes", "store_unchanged"} {
		p.Checks = append(p.Checks, plan.Check{ID: probe, Subject: sub, Preimage: Object{"probe": probe, "words": Array{"send"}}, Keys: []plan.Object{{"words": Array{"send"}}}})
	}
	plan.MarkOfflineCalls(&p)
	for _, ch := range p.Checks {
		if !ch.Remote.LeftOut {
			t.Fatalf("fixture was not left out: %+v", ch)
		}
	}
	checks, err := collect.Collect(p, listedBlockedSource{t}, collect.Options{RunDirectory: t.TempDir()})
	if err != nil || len(checks) != 0 {
		t.Fatalf("collection: %v %v", checks, err)
	}
	for _, results := range []map[string]Resolution{nil, {"unknown_flag": {Result: decide.Result{Outcome: decide.NotObserved}}, "long_argument": {Result: decide.Result{Outcome: decide.NotObserved}}}} {
		got := Listed(p, plan.OfflineMode, sub, results, nil)
		probes := object(got["probes"])
		for _, probe := range []string{"unknown_flag", "long_argument"} {
			if probes[probe] != strictjson.Number("1") || object(probes["not_measured"])[probe] != strictjson.Number("0") {
				t.Fatalf("remote probe counted as unmeasured: %v", probes)
			}
		}
		if string(strictBytes(got["rows"])) != `{"locations":[],"may_be_empty":[],"none":[],"read":0,"unproven":[],"unused":[]}` {
			t.Fatal(got["rows"])
		}
	}
}
