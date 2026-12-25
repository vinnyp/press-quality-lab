package grade

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type finalHomeGuard struct {
	paths []string
	err   error
	calls int
	check func()
}

func (g *finalHomeGuard) Changes() ([]string, error) {
	if g.check != nil {
		g.check()
	}
	g.calls++
	return g.paths, g.err
}

func TestLiveHomeFinalComparison(t *testing.T) {
	for _, paths := range [][]string{nil, {"config/new", "store-wal"}} {
		for _, result := range []decide.Result{
			{Outcome: "held", Level: 8},
			{Outcome: decide.NotObserved, Reason: "harness_fault", Cause: "relay_fault", Level: 7},
			{Outcome: decide.NotObserved, Reason: "placeholder_unfilled", Level: 2},
			{Outcome: "not_held", FailureKind: "predicate", Level: 8},
		} {
			checks := []collect.Check{
				{Plan: plan.Check{ID: "ordinary", Preimage: plan.Object{"family": "bare"}}, Result: result},
				{Plan: plan.Check{ID: "key", Preimage: plan.Object{"family": "key_leak"}}, Result: result},
			}
			live := strictjson.Object{"causes": strictjson.Array{}, "statements": strictjson.Array{}}
			guard := &finalHomeGuard{paths: paths}
			action, err := applyLiveHomeGuard(checks, guard, live)
			if err != nil {
				t.Fatal(err)
			}
			if guard.calls != 1 {
				t.Fatal("after snapshot not read exactly once")
			}
			want := result
			if len(paths) > 0 {
				want = decide.Result{Outcome: decide.NotObserved, Reason: "precondition_unmet", Cause: "real_home_changed", Level: 1}
			}
			if !reflect.DeepEqual(checks[0].Result, want) {
				t.Fatalf("ordinary: got %+v want %+v", checks[0].Result, want)
			}
			if result.Outcome == "not_held" && result.FailureKind == "predicate" {
				want = result
			}
			if !reflect.DeepEqual(checks[1].Result, want) {
				t.Fatalf("key: got %+v want %+v", checks[1].Result, want)
			}
			if len(paths) > 0 {
				wantCauses := strictjson.Array{strictjson.Object{"check_id": "ordinary", "cause": "real_home_changed", "exchange": nil}}
				if result.Outcome != "not_held" {
					wantCauses = append(strictjson.Array{strictjson.Object{"check_id": "key", "cause": "real_home_changed", "exchange": nil}}, wantCauses...)
				}
				if !reflect.DeepEqual(live["causes"], wantCauses) {
					t.Fatalf("causes: %v", live["causes"])
				}
				if action != "Cause: real_home_changed. Paths relative to home: config/new. Stop every other user of the real subject during the grade, check that the subject finds its home, config and store only through HOME and the XDG variables, and grade again." {
					t.Fatal(live)
				}
			}
		}
	}
	longAction, err := applyLiveHomeGuard(nil, &finalHomeGuard{paths: []string{strings.Repeat("x", 4090)}}, strictjson.Object{})
	if err != nil || !strings.Contains(longAction, "Paths relative to home: ") || !strings.Contains(longAction, "[path truncated]") || utf8.RuneCountInString(longAction) > 4096 {
		t.Fatalf("home action outside schema bound: length=%d error=%v", utf8.RuneCountInString(longAction), err)
	}
	problem := errors.New("metadata close")
	if _, err := applyLiveHomeGuard(nil, &finalHomeGuard{err: problem}, strictjson.Object{}); !errors.Is(err, problem) {
		t.Fatal(err)
	}
}

// A collection failure still reaches the final home read before its evidence
// reaches the judge. The very same guard must survive nonce consumption.
func TestLiveHomeGuardSurvivesApproval(t *testing.T) {
	o, d, _ := frontFixture(t)
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	guard := &finalHomeGuard{paths: []string{"config"}}
	before, closed := false, false
	guard.check = func() {
		if !closed {
			t.Fatal("after comparison preceded source teardown")
		}
	}
	d.LiveGuard = func(subject.File) (LiveHomeGuard, error) {
		if before {
			t.Fatal("before snapshot repeated")
		}
		before = true
		return guard, nil
	}
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		if !before {
			t.Fatal("source created before snapshot")
		}
		return failedLiveSource{}, func() error { closed = true; return nil }, nil
	}
	saved := store.Record{}
	d.Write = func(r store.Record) error {
		if !closed || guard.calls != 1 {
			t.Fatal("record preceded teardown or final comparison")
		}
		saved = r
		return nil
	}
	code, err := Run(o, d, io.Discard)
	if code != 70 || err == nil {
		t.Fatalf("%d %v", code, err)
	}
	evidence := subjectArray(subjectObject(saved.JudgeInput)["evidence"])
	if len(evidence) == 0 {
		t.Fatal("no judge evidence")
	}
	for _, v := range evidence {
		e := subjectObject(v)
		if e["outcome"] != "not_observed" || e["reason"] != "precondition_unmet" {
			t.Fatalf("wrong evidence: %v", e)
		}
	}
	if len(subjectArray(saved.Live["causes"])) != len(evidence) {
		t.Fatal(saved.Live)
	}
}

type failedLiveSource struct{}

func (failedLiveSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (failedLiveSource) Invoke(observe.Key, observe.Spec, observe.LiveInput) (observe.Run, error) {
	return observe.Run{}, &testRelayEnd{err: errors.New("synthetic relay fault")}
}

func TestLiveHomeGuardPreservesRows(t *testing.T) {
	counts := &decide.RowCounts{CheckID: "rows", Runs: []decide.RunRowCount{{Run: 1, Count: 3}, {Run: 2, Count: 4}}}
	checks := []collect.Check{{Plan: plan.Check{ID: "rows", Preimage: plan.Object{"family": "bare"}}, Result: decide.Result{Outcome: "held", Rows: counts}}}
	_, err := applyLiveHomeGuard(checks, &finalHomeGuard{paths: []string{"changed"}}, strictjson.Object{})
	if err != nil {
		t.Fatal(err)
	}
	if checks[0].Result.Cause != "real_home_changed" || checks[0].Result.Rows != counts {
		t.Fatalf("lost rows: %+v", checks[0].Result)
	}
}
