package grade

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// unsetClaude makes the variable absent for the test, then restores it.
func unsetClaude(t *testing.T) {
	t.Helper()
	t.Setenv("PQL_TEST_CLAUDE", "")
	if err := os.Unsetenv("PQL_TEST_CLAUDE"); err != nil {
		t.Fatal(err)
	}
}

const noticeValue = "subscription_value_that_must_never_print"

// plannedNotices states the plan with the credential variable set as given
// and returns the plan, standard output, standard error and the report.
func plannedNotices(t *testing.T, setup func(*testing.T), stderr io.Writer) (strictjson.Object, string, strictjson.Object) {
	t.Helper()
	o, d := claudeCredentialFixture(t)
	setup(t)
	d.Stderr = stderr
	r := &Result{}
	d.Result = r
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if err != nil || code != 6 {
		t.Fatalf("plan: %d %v", code, err)
	}
	return nil, out.String(), r.Report()
}

func TestApprovalLimitsEqualStatedPlan(t *testing.T) {
	o, d := claudeCredentialFixture(t)
	t.Setenv("PQL_TEST_CLAUDE", noticeValue)
	var stderr bytes.Buffer
	d.Stderr = &stderr
	doc, approval := frontPlan(t, o, d)
	block := subjectObject(doc["steering"])
	for _, key := range []string{"cap", "worst_case", "subject_calls_max"} {
		if block[key] == nil || fmt.Sprint(block[key]) == "" {
			t.Fatalf("plan has no %s", key)
		}
	}
	want := fmt.Sprintf("cap %v, worst case %v, subject API calls at most %v", block["cap"], block["worst_case"], block["subject_calls_max"])
	if !strings.Contains(stderr.String(), want) {
		t.Fatalf("stderr lacks the plan's figures %q: %q", want, stderr.String())
	}
	if approval == "" || !strings.Contains(stderr.String(), "shows 0:0") {
		t.Fatalf("notice does not explain the approval string: %q", stderr.String())
	}
}

func TestCredentialNoticeFollowsPresence(t *testing.T) {
	for _, row := range []struct {
		name  string
		set   func(*testing.T)
		shows bool
	}{
		{"unset", func(t *testing.T) { unsetClaude(t) }, true},
		{"empty", func(t *testing.T) { t.Setenv("PQL_TEST_CLAUDE", "") }, true},
		{"set", func(t *testing.T) { t.Setenv("PQL_TEST_CLAUDE", noticeValue) }, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			o, d := claudeCredentialFixture(t)
			row.set(t)
			var stderr bytes.Buffer
			d.Stderr = &stderr
			frontPlan(t, o, d)
			got := strings.Contains(stderr.String(), "The Claude credential variable PQL_TEST_CLAUDE is unset or empty. The approval will accept any Claude credential.")
			if got != row.shows {
				t.Fatalf("notice shown=%v want %v: %q", got, row.shows, stderr.String())
			}
			if strings.Contains(stderr.String(), noticeValue) {
				t.Fatal("credential value printed")
			}
		})
	}
}

func TestSetupNoticeOnlyOnFirstConditionChanged(t *testing.T) {
	digest := strings.Repeat("a", 64)
	other := strings.Repeat("b", 64)
	for _, row := range []struct {
		name  string
		in    record.SteeringInput
		shows bool
	}{
		{"first", record.SteeringInput{Stop: steering.Stop{Kind: "condition_changed"}, FrozenAfter: &digest}, true},
		{"later_run_changed_list", record.SteeringInput{Stop: steering.Stop{Kind: "condition_changed"}, FrozenBefore: &other, FrozenAfter: &digest}, false},
		{"other_stop", record.SteeringInput{Stop: steering.Stop{Kind: "completed"}, FrozenAfter: &digest}, false},
		{"nothing_stored", record.SteeringInput{Stop: steering.Stop{Kind: "condition_changed"}}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := len(setupNotice(row.in)) > 0; got != row.shows {
				t.Fatalf("notice shown=%v want %v", got, row.shows)
			}
		})
	}
}

func TestPlanNoticesStayOffStandardOutputAndReport(t *testing.T) {
	_, out, report := plannedNotices(t, func(t *testing.T) { unsetClaude(t) }, io.Discard)
	text := string(strictjson.Write(report))
	for _, text := range []string{out, text} {
		for _, marker := range []string{"Spending limit", "credential variable", "Setup succeeded"} {
			if strings.Contains(text, marker) {
				t.Fatalf("notice %q reached output or report", marker)
			}
		}
	}
}
