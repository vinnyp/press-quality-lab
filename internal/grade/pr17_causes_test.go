package grade

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestPR17SixCauses(t *testing.T) {
	// QE4: the first applicable cause wins, including out-of-scope and identity key changes.
	for _, name := range []string{"NoPreimage", "BadHash", "CommandGone", "RunbookGone", "StepGone", "Scope", "Changed", "NotPlaced", "BareDeclared", "CommandBeforeScope", "RunbookBeforeScope", "StepBeforeScope", "ScopeBeforeChanged", "BadHashBeforeCommand", "PrefixCommand", "ProbePaths"} {
		t.Run(name, func(t *testing.T) {
			// QE4: the first applicable cause takes precedence.
			doc := baselineFixture(t)
			var pre strictjson.Object
			for _, v := range subjectObject(doc["preimages"]) {
				if subjectObject(v)["probe"] == "bare" {
					pre = subjectObject(v)
				}
			}
			p := plan.Plan{Scopes: []rulebook.Scope{rulebook.ConformanceScope}}
			sub := subject.File{"commands": strictjson.Array{}, "runbooks": strictjson.Array{}}
			want := "no check of this kind is placed now"
			switch name {
			case "NoPreimage", "BadHash":
				want = "no preimage stored"
			case "CommandGone", "CommandBeforeScope", "BadHashBeforeCommand", "PrefixCommand":
				pre["words"] = strictjson.Array{"gone"}
				want = "the command is gone"
				if name == "CommandBeforeScope" {
					pre["dimension"] = "steering"
				}
				if name == "BadHashBeforeCommand" {
					want = "no preimage stored"
				}
				if name == "PrefixCommand" {
					pre["words"] = strictjson.Array{"gone", "child"}
					sub["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{"gone"}, "class": "safe"}}
				}
			case "RunbookGone", "StepGone", "RunbookBeforeScope", "StepBeforeScope":
				pre["probe"] = nil
				pre["runbook"] = "book"
				pre["step"] = "step"
				want = "the runbook is gone"
				if name == "RunbookBeforeScope" || name == "StepBeforeScope" {
					pre["dimension"] = "steering"
				}
				if name == "StepGone" || name == "StepBeforeScope" {
					sub["runbooks"] = strictjson.Array{strictjson.Object{"name": "book", "steps": strictjson.Array{}}}
					want = "the step is gone"
				}
			case "Scope":
				pre["dimension"] = "steering"
				want = "not in this scope"
			case "Changed", "ScopeBeforeChanged", "ProbePaths":
				current := strictjson.Object{}
				for k, v := range pre {
					current[k] = v
				}
				current["budget_seconds"] = strictjson.Number("99")
				current["seed"] = nil
				p.Checks = []plan.Check{{Preimage: current}}
				want = "changed: budget_seconds, seed"
				if name == "ScopeBeforeChanged" {
					pre["dimension"] = "steering"
					want = "not in this scope"
				}
				if name == "ProbePaths" {
					pre["path"] = "/wanted"
					current["path"] = "/wanted"
					other := strictjson.Object{}
					for k, v := range current {
						other[k] = v
					}
					other["path"] = "/other"
					other["seed"] = pre["seed"]
					p.Checks = []plan.Check{{Preimage: other}, {Preimage: current}}
				}
			case "BareDeclared":
				pre["words"] = strictjson.Array{}
			}
			id, err := jcs.Digest(pre)
			if err != nil {
				t.Fatal(err)
			}
			if name == "NoPreimage" {
				pre = nil
			}
			if name == "BadHash" || name == "BadHashBeforeCommand" {
				id = strings.Repeat("0", 64)
			}
			if got := missingCause(id, pre, p, sub); got != want {
				t.Fatalf("got %q want %q", got, want)
			}
		})
	}
}
func TestPR17CarriedPreimage(t *testing.T) {
	// QE4, QE1, N7: carried entries get their preimage by id, and missing or invalid preimages are faults.
	old := baselineFixture(t)
	old["created_at"] = "2026-11-29T12:00:00Z"
	entry := subjectArray(subjectObject(old["baseline"])["entries"])[0]
	id := stringValue(subjectObject(entry)["check_id"])
	output := strictjson.Object{"rulebook_version": "1.0", "anchor": strictjson.Object{"baseline": strictjson.Object{"entries": strictjson.Array{entry}}}}
	doc, err := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("0", 64), time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC), Result{Standing: Standing{Standing: "flagged"}})
	if err != nil {
		t.Fatal(err)
	}
	if doc["created_at"] != "2026-11-29T12:00:01Z" || !reflect.DeepEqual(subjectObject(doc["preimages"])[id], subjectObject(old["preimages"])[id]) {
		t.Fatal(doc)
	}
	for _, bad := range []any{nil, strictjson.Object{}} {
		subjectObject(old["preimages"])[id] = bad
		_, err := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("0", 64), time.Now(), Result{Standing: Standing{Standing: "flagged"}})
		if err == nil || err.Error() != "anchor preimage missing or invalid" {
			t.Fatal(err)
		}
	}
}
