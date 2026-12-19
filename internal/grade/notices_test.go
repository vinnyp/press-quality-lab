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
	"github.com/vinnyp/press-quality-lab/internal/store"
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
	if approval == "" || !strings.Contains(stderr.String(), "they are 0:0 for the scope steering alone") {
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

// TestLimitsNoticeUsesEachFigureOnce gives every figure a distinct non-zero
// value, so a notice that reads the wrong field or swaps two is caught.
func TestLimitsNoticeUsesEachFigureOnce(t *testing.T) {
	doc := strictjson.Object{"steering": strictjson.Object{
		"cap": "37", "worst_case": "121.38", "per_trial_worst_case": "5.78", "subject_calls_max": strictjson.Number("41"),
	}}
	got := planNotices(doc, "", true)
	if len(got) != 1 {
		t.Fatalf("notices = %q", got)
	}
	const want = "Spending limit for this approval: cap 37, worst case 121.38, subject API calls at most 41. " + totalsSentence
	if got[0] != want {
		t.Fatalf("notice = %q\nwant   = %q", got[0], want)
	}
}

// The sentence about the approval string is true for the scope steering alone
// and for a mixed scope, with or without --json, so it claims neither that the
// string is printed nor that the totals are always 0:0.
const totalsSentence = "The calls and cost in the approval string do not include these steering limits: they are 0:0 for the scope steering alone and count only the other scopes otherwise."

func TestLimitsNoticeNullCapAndMixedScope(t *testing.T) {
	doc := strictjson.Object{"scopes": strictjson.Array{"conformance", "steering"}, "steering": strictjson.Object{
		"cap": nil, "worst_case": "121.38", "subject_calls_max": strictjson.Number("41"),
	}}
	got := planNotices(doc, "", true)
	const want = "Spending limit for this approval: no cap, worst case 121.38, subject API calls at most 41. " + totalsSentence + " This plan cannot be graded non-interactively. To grade without a prompt, state a new plan with --steering-cap and approve that plan."
	if len(got) != 1 || got[0] != want {
		t.Fatalf("notices = %q\nwant      %q", got, want)
	}
	if strings.Contains(got[0], "<nil>") || strings.Contains(got[0], "shows 0:0") {
		t.Fatalf("notice is false for a mixed scope: %q", got[0])
	}
	subjectObject(doc["steering"])["cap"] = "0"
	if got = planNotices(doc, "", true); len(got) != 1 || strings.Contains(got[0], "no cap") || strings.Contains(got[0], "cannot be graded non-interactively") || !strings.Contains(got[0], "cap 0,") {
		t.Fatalf("cap 0 is a cap: %q", got)
	}
}

// noticeRun is what one plan-only run leaves on standard output, in the
// stated plan and in the report, with the run's own nonce and digest replaced.
type noticeRun struct{ stdout, plan, report string }

func planOnlyRun(t *testing.T, o Options, d Dependencies, json bool) noticeRun {
	t.Helper()
	o.JSON = json
	r := &Result{}
	d.Result = r
	var out bytes.Buffer
	if code, err := Run(o, d, &out); err != nil || code != 6 {
		t.Fatalf("plan: %d %v", code, err)
	}
	nonce := stringValue(r.statedPlan["nonce"])
	digest := stringValue(subjectObject(subjectObject(r.Live["summary"])["plan"])["digest"])
	if len(nonce) != 32 || len(digest) != 64 {
		t.Fatalf("nonce %q digest %q", nonce, digest)
	}
	// The nonce is random per run and the digest, the nonce's hash and the
	// approval string follow from it. Only those exact values are replaced.
	fix := func(b []byte) string {
		text := strings.ReplaceAll(string(b), store.NonceDigest(nonce), "<nonce-sha256>")
		text = strings.ReplaceAll(text, nonce, "<nonce>")
		return strings.ReplaceAll(text, digest, "<digest>")
	}
	return noticeRun{fix(out.Bytes()), fix(strictjson.Write(r.statedPlan)), fix(strictjson.Write(r.Report()))}
}

// TestPlanOnlyOutputIdenticalWithAndWithoutNotices runs the same plan twice,
// once with the credential unset (every plan notice fires) and once with it
// set (the credential notice does not fire), in the same fixture.
func TestPlanOnlyOutputIdenticalWithAndWithoutNotices(t *testing.T) {
	for _, json := range []bool{true, false} {
		o, d := claudeCredentialFixture(t)
		var withStderr, withoutStderr bytes.Buffer
		d.Stderr = &withStderr
		unsetClaude(t)
		with := planOnlyRun(t, o, d, json)
		t.Setenv("PQL_TEST_CLAUDE", noticeValue)
		d.Stderr = &withoutStderr
		without := planOnlyRun(t, o, d, json)
		if !strings.Contains(withStderr.String(), "is unset or empty") || strings.Contains(withoutStderr.String(), "is unset or empty") {
			t.Fatalf("notices did not differ as the test needs: %q / %q", withStderr.String(), withoutStderr.String())
		}
		if with != without {
			t.Fatalf("json=%v: output differs with and without the notices:\nwith    %+v\nwithout %+v", json, with, without)
		}
	}
}
