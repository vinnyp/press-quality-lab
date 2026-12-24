package grade

import (
	"errors"
	"io"
	"os"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// QE25: assertions below cover the rules named in the proof ledger.
func TestListedPublishedLive(t *testing.T) {
	o, d, r := frontFixture(t)
	doc, approval := frontPlan(t, o, d)
	validateListedDocuments(t, "schemas_plan", strictjson.Array{listedSchemaDocument("stated-plan.schema.json", doc), listedSchemaDocument("json-report.schema.json", r.Report())})
	o.PlanOnly, o.Approve = false, approval
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		return endingLiveSource{&testRelayEnd{errors.New("synthetic relay end")}}, func() error { return nil }, nil
	}
	var saved store.Record
	d.Write = func(v store.Record) error { saved = v; return nil }
	code, err := Run(o, d, io.Discard)
	if code != 70 || err == nil || saved.JudgeInput == nil {
		t.Fatalf("%d %v", code, err)
	}
	assertListedLiveRecord(t, saved, r.Report())
	validateListedDocuments(t, "schemas_record", strictjson.Array{listedSchemaDocument("record.schema.json", saved.Document()), listedSchemaDocument("json-report.schema.json", r.Report())})
}

// QE25: assertions below cover the rules named in the proof ledger.
func TestListedPublishedReplay(t *testing.T) {
	o, d, r := frontFixture(t)
	o.Mode, o.PlanOnly, o.ReplayFrom = plan.ReplayMode, false, t.TempDir()+"/set"
	if err := os.Mkdir(o.ReplayFrom, 0700); err != nil {
		t.Fatal(err)
	}
	d.ReadReplay = func(string, string, string) (*ReplaySet, error) { return &ReplaySet{Unusable: "missing COMPLETE"}, nil }
	var saved store.Record
	d.Write = func(v store.Record) error { saved = v; return nil }
	code, err := Run(o, d, io.Discard)
	if err != nil || code != 4 || saved.JudgeInput == nil {
		t.Fatalf("%d %v", code, err)
	}
	assertListedLiveRecord(t, saved, r.Report())
	validateListedDocuments(t, "schemas_record", strictjson.Array{listedSchemaDocument("record.schema.json", saved.Document()), listedSchemaDocument("json-report.schema.json", r.Report())})
}

func assertListedLiveRecord(t *testing.T, saved store.Record, report strictjson.Object) {
	t.Helper()
	listed := saved.Listed
	if listed == nil || !reflect.DeepEqual(saved.Document()["listed"], report["listed"]) {
		t.Fatal("listed snapshots differ")
	}
	if listed["probes"] != nil || listed["refusals"] != nil || listed["hints"] != nil || listed["exclusions"] == nil || listed["rows"] == nil {
		t.Fatal(listed)
	}
}

// QE25: assertions below cover the rules named in the proof ledger.
func TestListedRejectedRecord(t *testing.T) {
	o, d, saved := fixture(t)
	result := &Result{}
	d.Result = result
	calls := 0
	d.Judge = func(raw []byte) ([]byte, int) {
		calls++
		if calls == 1 {
			return judge.Judge(raw)
		}
		return judge.Judge([]byte(`{}`))
	}
	code, err := Run(o, d, io.Discard)
	if code != 70 || err == nil || !saved.JudgeRejected || saved.Listed == nil {
		t.Fatalf("%d %v %+v", code, err, saved)
	}
	if !reflect.DeepEqual(saved.Document()["listed"], result.Report()["listed"]) {
		t.Fatal("rejected record lost listed")
	}
	validateListedDocuments(t, "schemas_record", strictjson.Array{listedSchemaDocument("record.schema.json", saved.Document()), listedSchemaDocument("json-report.schema.json", result.Report())})
}
