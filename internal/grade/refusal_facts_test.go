package grade

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/ruleset"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestOfflineRefusalFactsAtEachStep(t *testing.T) {
	// QE23

	// QE23 QE27: root, approved-list, subject, baseline, pre-check and approval stops.
	for _, point := range []string{"root", "rules", "subject", "baseline", "precheck", "approval"} {
		t.Run(point, func(t *testing.T) {
			o, d, _ := fixture(t)
			o.JSON = true
			d.Stderr = io.Discard
			var result Result
			d.Result = &result
			raw := strings.Replace(localSubject, `"changes_remote":false,`, "", 1)
			if point == "subject" {
				raw = `{}`
			}
			if err := os.WriteFile(o.SubjectFile, []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			switch point {
			case "root":
				d.IDs = func() (int, int) { return 0, 0 }
			case "rules":
				d.Rules = func() (ruleset.Result, error) { return ruleset.Result{}, errors.New("invalid list") }
			case "baseline":
				o.Baseline = "/synthetic/missing-baseline.json"
				o.BaselineSet = true
			case "precheck":
				d.Judge = func([]byte) ([]byte, int) {
					return []byte(`{"exit_code":2,"outcome":"rejected","rejected_by":"X1"}`), 2
				}
			case "approval":
				d.OfflineApproval = func(Planned) error { return failure(2, "QE26", "approval_missing") }
			}
			code, err := Run(o, d, io.Discard)
			if err == nil || code != 2 && code != 70 {
				t.Fatal(code, err)
			}
			report := result.Report()
			if report["report_version"] != "6" || report["mode"] != "offline" {
				t.Fatal(report)
			}
			for _, key := range []string{"standing", "baseline_standing", "withdrawn"} {
				if _, ok := report[key]; ok {
					t.Fatal("obsolete member", key)
				}
			}
			offline := subjectObject(report["offline"])
			if len(offline) != 6 || offline["left_out"] != nil || offline["foreign_baseline"] != nil || len(subjectArray(offline["statements"])) != 0 || len(subjectArray(offline["compared"])) != 0 || len(subjectArray(offline["unstated_calls"])) != 0 {
				t.Fatal(offline)
			}
			accepted := point == "baseline" || point == "precheck" || point == "approval"
			want := strictjson.Array{}
			if accepted {
				want = append(want, strictjson.Object{"command": strictjson.Array{}, "source": "declared"})
			}
			if !strictjson.EqualJSON(offline["unstated"], want) {
				t.Fatal("accepted declarations lost", offline)
			}
			if point == "root" || point == "rules" {
				if report["rules"] != nil {
					t.Fatal("rules known too early")
				}
			} else if report["rules"] == nil {
				t.Fatal("rules lost")
			}
			if point == "precheck" || point == "approval" {
				if report["host"] == "not_determined" || report["listed"] == nil {
					t.Fatal("fixed facts lost", report)
				}
			} else if report["host"] != "not_determined" {
				t.Fatal("host read too early")
			}
		})
	}
}

func TestOfflineOmissionsPublished(t *testing.T) {
	// QE28: the actual pipeline publishes judge omissions in every result surface.
	o, d, saved := fixture(t)
	var result Result
	d.Result = &result
	d.Stderr = io.Discard
	raw := strings.Replace(localSubject, `"changes_remote":false`, `"changes_remote":true`, 1)
	raw = strings.Replace(raw, `"runbooks":[]`, `"runbooks":[{"name":"book","steps":[{"name":"remote","words":[],"budget_seconds":10,"checks":[{"dimension":"execution","predicate":"exit_code","path":null,"expected":{"literal":0},"precondition":null,"exit_codes":null}]},{"name":"later","words":["local"],"budget_seconds":10,"checks":[{"dimension":"execution","predicate":"exit_code","path":null,"expected":{"literal":0},"precondition":null,"exit_codes":null}]}]}]`, 1)
	raw = strings.Replace(raw, `"declared_count":0`, `"declared_count":1`, 1)
	raw = strings.Replace(raw, `"commands":[`, `"commands":[{"words":["local"],"changes_remote":false,"class":"safe","writes":false,"exit_codes":[0],"byte_bound":4096,"budget_seconds":10},`, 1)
	if err := os.WriteFile(o.SubjectFile, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	var planned plan.Plan
	d.OfflineApproval = func(p Planned) error { planned = p.Plan; return nil }
	var card strings.Builder
	code, err := Run(o, d, &card)
	if err != nil || code != 4 {
		t.Fatal(code, err)
	}
	doc, report := saved.Document(), result.Report()
	offline := subjectObject(report["offline"])
	left := subjectObject(offline["left_out"])
	count := 0
	for _, value := range subjectArray(subjectObject(saved.JudgeOutput)["checks"]) {
		if subjectObject(value)["result"] == "not_run" {
			count++
		}
	}
	if count == 0 || left["count"] != count || len(subjectArray(left["checks"])) != count || len(subjectArray(left["not_checked"])) == 0 {
		t.Fatal("judge omissions lost", left)
	}
	byID := map[string]plan.Check{}
	for _, ch := range planned.Checks {
		byID[ch.ID] = ch
	}
	later := false
	for _, value := range subjectArray(left["checks"]) {
		row := subjectObject(value)
		ch := byID[stringValue(row["id"])]
		commands := strictjson.Array{}
		for _, value := range subjectArray(planned.Checks[0].Subject["commands"]) {
			command := subjectObject(value)
			for _, reason := range ch.Remote.Reasons {
				if reason.Statement == subject.Remote && strictjson.EqualJSON(command["words"], reason.Command) {
					commands = append(commands, reason.Command)
					break
				}
			}
		}
		want := strictjson.Object{"id": ch.ID, "dimension": ch.Required["dimension"], "runbook": ch.Preimage["runbook"], "step": ch.Preimage["step"], "commands": commands}
		if !strictjson.EqualJSON(row, want) {
			t.Fatalf("omission differs from plan: got %s want %s", strictjson.Write(row), strictjson.Write(want))
		}
		if row["step"] == "later" && !strictjson.EqualJSON(row["commands"], strictjson.Array{strictjson.Array{}}) {
			t.Fatal("remote command that stopped runbook lost", row)
		}
		display := func(value any) string {
			if value == nil {
				return "missing"
			}
			if text, ok := value.(string); ok {
				return text
			}
			return string(strictjson.Write(value))
		}
		line := "left out check: " + display(row["id"]) + " dimension=" + display(row["dimension"]) + " runbook=" + display(row["runbook"]) + " step=" + display(row["step"]) + " commands=" + display(row["commands"])
		if !strings.Contains(card.String(), line) {
			t.Fatal("scorecard omission differs", line, card.String())
		}
		later = later || row["step"] == "later"
	}
	if !later {
		t.Fatal("later runbook check was not covered")
	}
	if !strictjson.EqualJSON(offline["unstated"], strictjson.Array{}) || !strictjson.EqualJSON(offline["unstated_calls"], strictjson.Array{}) {
		t.Fatal("remote calls reported as unstated", offline)
	}
	for _, key := range []string{"statements", "left_out", "unstated", "unstated_calls"} {
		if string(strictjson.Write(doc[key])) != string(strictjson.Write(offline[key])) {
			t.Fatal("snapshot mismatch", key)
		}
	}
	if !strings.HasPrefix(strings.Split(card.String(), "\n")[1], "Not checked, because a command is declared remote:") {
		t.Fatal("verdict line not followed by omissions", card.String())
	}
}

func TestForeignBaselineReportShape(t *testing.T) {
	// QE23/QR22: baseline selection supplies the refusal; a refusal used no baseline.
	for _, cause := range []string{"baseline_confined", "baseline_other_rules"} {
		r := Result{Mode: "offline", Refusal: strictjson.Object{"rule": "QR22", "cause": cause}}
		report := r.Report()
		if subjectObject(report["offline"])["foreign_baseline"] != nil {
			t.Fatal("refusal used a baseline")
		}
		validateListedDocuments(t, cause, strictjson.Array{listedSchemaDocument("json-report.schema.json", report)})
	}
}

func TestOfflineUnstatedPublished(t *testing.T) {
	// QE28: declarations and call reasons survive the actual collection path.
	o, d, saved := fixture(t)
	raw := strings.Replace(localSubject, `"runbooks":[]`, `"runbooks":[{"name":"book","steps":[{"name":"argument","words":["local","argument"],"budget_seconds":10,"checks":[{"dimension":"execution","predicate":"exit_code","path":null,"expected":{"literal":0},"precondition":null,"exit_codes":null}]}]}]`, 1)
	raw = strings.Replace(raw, `"commands":[`, `"commands":[{"words":["unknown"],"class":"safe","writes":false,"exit_codes":[0],"byte_bound":4096,"budget_seconds":10},`, 1)
	raw = strings.Replace(raw, `"declared_count":0`, `"declared_count":2`, 1)
	raw = strings.Replace(raw, `"words":[],"changes_remote":false`, `"words":["local"],"changes_remote":false`, 1)
	if err := os.WriteFile(o.SubjectFile, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	var result Result
	d.Result = &result
	d.Stderr = io.Discard
	code, err := Run(o, d, io.Discard)
	if err != nil || code != 4 {
		t.Fatal(code, err)
	}
	offline := subjectObject(result.Report()["offline"])
	want := strictjson.Array{strictjson.Object{"command": strictjson.Array{"unknown"}, "source": "declared"}}
	if !strictjson.EqualJSON(offline["unstated"], want) {
		t.Fatal("unstated declaration lost", offline)
	}
	calls := subjectArray(offline["unstated_calls"])
	if len(calls) == 0 {
		t.Fatal("unstated calls lost", offline)
	}
	for _, value := range calls {
		row := subjectObject(value)
		if len(row) != 3 || !strictjson.EqualJSON(row["command"], strictjson.Array{"local"}) || row["matched"] != nil || row["help"] != "not_asked" {
			t.Fatal("unstated call differs", row)
		}
	}
	for _, key := range []string{"unstated", "unstated_calls"} {
		if !strictjson.EqualJSON(saved.Document()[key], offline[key]) {
			t.Fatal("snapshot differs", key)
		}
	}
}
