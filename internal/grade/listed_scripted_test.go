//go:build scripted

package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"strings"
	"testing"
)

func TestListedSteeringOnlyPlan(t *testing.T) {
	o, d := steeringFaultFixture(t)
	d.SteeringSampling = func([]byte) (any, error) { return nil, nil }
	r := &Result{}
	d.Result = r
	doc, _ := frontPlan(t, o, d)
	listed := subjectObject(r.Report()["listed"])
	if listed == nil || listed["rows"] != nil || listed["probes"] != nil || listed["refusals"] != nil || listed["hints"] != nil || listed["exclusions"] == nil {
		t.Fatal(listed)
	}
	if doc["plan_version"] != "3" || len(subjectArray(doc["exclusions"])) != 0 || len(subjectArray(doc["gaps"])) != 0 {
		t.Fatal(doc)
	}
	if r.Report()["report_version"] != "4" {
		t.Fatal(r.Report())
	}
	if _, ok := r.Report()["steering"].(strictjson.Object); !ok {
		t.Fatal("steering member missing")
	}
	validateListedDocuments(t, "schemas_plan", strictjson.Array{listedSchemaDocument("stated-plan.schema.json", doc), listedSchemaDocument("json-report.schema.json", r.Report())})
}

func TestListedPublishedSteeringOnly(t *testing.T) {
	o, d := steeringFaultFixture(t)
	d.SteeringSampling = func([]byte) (any, error) { return nil, nil }
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		return &baselineLiveSource{}, func() error { return nil }, nil
	}
	d.SteeringRun = func(Planned, *throwaway.Workspace, observe.LiveSource, *store.TrialStore, string, store.Recovery) (record.SteeringInput, error) {
		condition := strings.Repeat("a", 64)
		return record.SteeringInput{Agent: "scripted", Tier: "scripted", Prompts: []steering.Prompt{{Name: "find-listing", Condition: condition, Count: 16}}, FrozenAfter: &condition, Spent: "0", Stop: steering.Stop{Kind: "completed"}}, nil
	}
	var saved store.Record
	d.Write = func(v store.Record) error { saved = v; return nil }
	code, err := Run(o, d, io.Discard)
	if err != nil || code != 4 || saved.JudgeInput == nil {
		t.Fatalf("%d %v", code, err)
	}
	listed := saved.Listed
	if listed == nil || listed["rows"] != nil || listed["probes"] != nil || listed["refusals"] != nil || listed["hints"] != nil || listed["exclusions"] == nil {
		t.Fatal(listed)
	}
	if !strictjson.EqualJSON(saved.Document()["listed"], d.Result.Report()["listed"]) {
		t.Fatal("steering snapshots differ")
	}
	validateListedDocuments(t, "schemas_record", strictjson.Array{listedSchemaDocument("record.schema.json", saved.Document()), listedSchemaDocument("json-report.schema.json", d.Result.Report())})
}
