package record

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QL40: every live cause has the reason and the next action of the clause's table.
func TestU17LiveActionCells(t *testing.T) {
	b, err := os.ReadFile(kitpath.Resolve(".", kitpath.Active) + "/live-and-replay.md")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(b), "  | Cause | Reason | When | Next action |")
	end := strings.Index(string(b)[start:], "  1.1's next actions") + start
	want := map[string]LiveAction{}
	for _, line := range strings.Split(string(b)[start:end], "\n") {
		cols := strings.Split(line, "|")
		if len(cols) != 6 || !strings.HasPrefix(strings.TrimSpace(cols[1]), "`") {
			continue
		}
		want[strings.Trim(strings.TrimSpace(cols[1]), "`")] = LiveAction{Reason: strings.Trim(strings.TrimSpace(cols[2]), "`"), Action: strings.TrimSpace(cols[4])}
	}
	if len(want) != 51 {
		t.Fatalf("table rows %d", len(want))
	}
	if got := LiveActions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestU17RecordBoundary(t *testing.T) {
	results := map[string]Resolution{"b": {Result: decide.Result{Outcome: decide.NotObserved, Reason: "precondition_unmet", Cause: "remote_failed", CauseExchange: `{"key":{},"method":"GET","ordinal":1,"position":1}`}}, "a": {Result: decide.Result{Outcome: decide.NotObserved, Reason: "could_not_start"}}}
	doc, _, err := Build(Input{Mode: plan.LiveMode, Plan: plan.Plan{Checks: []plan.Check{{ID: "b"}, {ID: "a"}}}, Results: results, Masker: NewMasker(nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	es := array(doc["evidence"])
	if len(es) != 2 {
		t.Fatal(doc)
	}
	for _, v := range es {
		e := object(v)
		for _, field := range []string{"check_id", "outcome", "reason", "observed", "expected"} {
			if _, ok := e[field]; !ok {
				t.Fatalf("missing %s", field)
			}
		}
	}
	text := string(strictjson.Write(doc))
	for _, value := range []string{"remote_failed", "next_actions", "CauseExchange", "Grade again later"} {
		if strings.Contains(text, value) {
			t.Fatalf("judge input contains %s", value)
		}
	}
	causes := LiveCauses(results)
	want := Array{Object{"check_id": "b", "cause": "remote_failed", "exchange": `{"key":{},"method":"GET","ordinal":1,"position":1}`}}
	if !reflect.DeepEqual(causes, want) {
		t.Fatalf("got %v", causes)
	}
	output := Object{"checks": Array{Object{"id": "b", "reason": "precondition_unmet"}, Object{"id": "a", "reason": "could_not_start"}}}
	actions, _, _ := Interim(nil, output, NewMasker(nil, nil), ActionContext{LiveResults: results})
	if len(actions) != 2 || object(actions[0])["check_id"] != "a" || object(actions[1])["action"] != "The API failed this exchange. Grade again later. For a TLS or dial failure, QL30's next action applies." || object(actions[0])["action"] != NextActions()["could_not_start"] {
		t.Fatal(actions)
	}
}

func TestU17AllCauseRecordsAndActions(t *testing.T) {
	b, err := os.ReadFile(kitpath.Resolve(".", kitpath.Active) + "/live-and-replay.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	start := strings.Index(text, "  | Cause | Reason | When | Next action |")
	end := strings.Index(text[start:], "  1.1's next actions") + start
	for _, line := range strings.Split(text[start:end], "\n") {
		cols := strings.Split(line, "|")
		if len(cols) != 6 || !strings.HasPrefix(strings.TrimSpace(cols[1]), "`") {
			continue
		}
		cause := strings.Trim(strings.TrimSpace(cols[1]), "`")
		reason := strings.Trim(strings.TrimSpace(cols[2]), "`")
		want := strings.TrimSpace(cols[4])
		t.Run(cause, func(t *testing.T) {
			results := map[string]Resolution{"a": {Result: decide.Result{Outcome: decide.NotObserved, Reason: decide.Reason(reason), Cause: cause}}}
			got := LiveCauses(results)
			if !reflect.DeepEqual(got, Array{Object{"check_id": "a", "cause": cause, "exchange": nil}}) {
				t.Fatal(got)
			}
			actions, _, _ := Interim(nil, Object{"checks": Array{Object{"id": "a", "reason": reason}}}, NewMasker(nil, nil), ActionContext{LiveResults: results})
			if !reflect.DeepEqual(actions, Array{Object{"check_id": "a", "dimension": nil, "reason": reason, "action": want, "cause": cause}}) {
				t.Fatal(actions)
			}
		})
	}
}

func TestU17NoCauseActions(t *testing.T) {
	for _, row := range []struct{ name, reason string }{
		{"Step4", "placeholder_unfilled"}, {"Step5", "precondition_unmet"}, {"Step6", "earlier_step_failed"},
		{"Step7", "harness_fault"}, {"Step9Computation", "computation_failed"}, {"Step9Capture", "harness_fault"},
		{"Step16", "could_not_start"}, {"Step20", "harness_fault"}, {"Step21NoCommand", "empty_target"},
		{"Step21Discovery", "precondition_unmet"}, {"Step25Cut", "harness_fault"}, {"Step25StoreEmpty", "empty_target"},
		{"Step25StoreControl", "harness_fault"}, {"Override", "placeholder_unfilled"}, {"ReplayCredential", "placeholder_unfilled"},
	} {
		t.Run(row.name, func(t *testing.T) {
			results := map[string]Resolution{"a": {Result: decide.Result{Outcome: decide.NotObserved, Reason: decide.Reason(row.reason)}}}
			if got := LiveCauses(results); !reflect.DeepEqual(got, Array{}) {
				t.Fatal(got)
			}
			actions, _, _ := Interim(nil, Object{"checks": Array{Object{"id": "a", "reason": row.reason}}}, NewMasker(nil, nil), ActionContext{LiveResults: results})
			if len(actions) != 1 || object(actions[0])["action"] != NextActions()[row.reason] {
				t.Fatal(actions)
			}
		})
	}
}

func TestU17CauseOrder(t *testing.T) {
	results := map[string]Resolution{
		"c": {Result: decide.Result{Cause: "remote_failed"}},
		"a": {Result: decide.Result{Cause: "foreign_credential"}},
		"b": {Result: decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault"}},
	}
	want := Array{Object{"check_id": "a", "cause": "foreign_credential", "exchange": nil}, Object{"check_id": "c", "cause": "remote_failed", "exchange": nil}}
	if got := LiveCauses(results); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}
