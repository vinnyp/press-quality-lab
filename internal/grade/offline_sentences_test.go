package grade

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QE12, QE13, QE24: every offline reason and cause is rendered, including
// each probe-specific action, old-file opt-out suffix and standing state.
func TestOfflineSentences(t *testing.T) {
	reasons := record.NextActions()
	for _, reason := range decide.Reasons() {
		if reason != decide.NetworkUnverifiable {
			if _, ok := reasons[string(reason)]; !ok {
				t.Fatalf("reason without action: %s", reason)
			}
		}
	}
	for _, version := range []string{"1.0", "1.2", "1.3", "1.5"} {
		for _, probe := range []string{"", "unknown_flag", "flag_named", "long_argument", "refusal", "rows"} {
			cells := record.OfflineActions()
			for reason, action := range reasons {
				cells["reason:"+reason] = record.LiveAction{Reason: reason, Action: action}
			}
			for cause, cell := range cells {
				t.Run(version+"/"+probe+"/"+cause, func(t *testing.T) {
					result := decide.Result{Outcome: decide.NotObserved, Reason: decide.Reason(cell.Reason), Cause: cause}
					if strings.HasPrefix(cause, "reason:") {
						result.Cause = ""
					}
					ch := collect.Check{Plan: plan.Check{ID: "one", Preimage: plan.Object{"probe": probe}}, Result: result}
					context := actionContext(Result{Mode: "offline"}, []collect.Check{ch}, observe.Controls{})
					output := strictjson.Object{"checks": strictjson.Array{strictjson.Object{"id": "one", "reason": cell.Reason}}}
					actions, _, _ := record.Interim(strictjson.Object{"subject_file_version": version}, output, record.NewMasker(nil, nil), context)
					if len(actions) != 1 {
						t.Fatalf("missing action: %v", actions)
					}
					statements := offlineStatements(OfflineHomeFacts{Compared: []string{"data"}, LiveConfigPathsUnused: true}, []collect.Check{{Plan: plan.Check{Preimage: plan.Object{"probe": "planted_secret"}}, Result: decide.Result{Outcome: "held"}}})
					listed := strictjson.Object{"refusals": strictjson.Object{"checks": strictjson.Array{strictjson.Object{"confirmed_killed": true}}}}
					doc := strictjson.Object{"mode": "offline", "judge_output": output, "next_actions": actions, "statements": statements, "listed": listed}
					var card bytes.Buffer
					if err := scorecard.Render(&card, doc, nil, func(s string) string { return s }, nil); err != nil {
						t.Fatal(err)
					}
					r := Result{Mode: "offline", Offline: emptyOffline(), Listed: listed}
					r.Offline["statements"] = statements
					for name, text := range map[string]string{"record": string(strictjson.Write(doc)), "report": string(strictjson.Write(r.Report())), "scorecard": card.String(), "warning": ComputationWarning} {
						checkOfflineSentence(t, name, text)
					}
				})
			}
		}
	}
}

func checkOfflineSentence(t *testing.T, name, text string) {
	t.Helper()
	text = strings.ReplaceAll(text, "This grade ran without confinement.", "")
	text = strings.ReplaceAll(text, "baseline_confined", "")
	text = strings.ReplaceAll(text, "it was made under confinement.", "")
	for _, word := range []string{"confine", "sandbox", "named list", "promotion"} {
		if strings.Contains(strings.ToLower(text), word) {
			t.Fatalf("%s mentions %s: %s", name, word, text)
		}
	}
}

func TestOfflineRefusalSentences(t *testing.T) {
	// QE23: rejected runs, including those with legacy standings, expose no old notes.
	data, err := os.ReadFile("../../docs/specs/conformance/schema/json-report.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Refusal struct {
				OneOf []struct {
					Properties struct{ Cause struct{ Enum []string } }
				}
			}
		}
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	causes := schema.Properties.Refusal.OneOf[1].Properties.Cause.Enum
	if len(causes) == 0 {
		t.Fatal("no refusal causes")
	}
	for _, standing := range []string{"", "named", "flagged"} {
		for _, cause := range causes {
			r := Result{Mode: "offline", Standing: Standing{Standing: standing}, Refusal: strictjson.Object{"rule": "QE26", "cause": cause}}
			checkOfflineSentence(t, "refusal", fmt.Sprint(r.rejectionNotes())+string(strictjson.Write(r.Report())))
		}
	}
}
