package grade

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/ruleset"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestOfflineRefusalFactsAtEachStep(t *testing.T) {
	// QE23: root, approved-list, subject, baseline, pre-check and approval stops.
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
	if err := os.WriteFile(o.SubjectFile, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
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
