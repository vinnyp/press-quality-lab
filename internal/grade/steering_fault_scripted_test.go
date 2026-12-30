//go:build scripted

package grade

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func steeringFaultFixture(t *testing.T) (Options, Dependencies) {
	t.Helper()
	o, d, _ := frontFixture(t)
	original, parseErr := subject.Parse(mustReadSteeringPlan(t, o.SubjectFile))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	template, parseErr := subject.Parse(mustReadSteeringPlan(t, "../../"+kitpath.Current+"/cases/case-718/subject.json"))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	var e error
	original["subject_file_version"] = "1.2"
	original["steering"] = template["steering"]
	subjectObject(original["live"])["mcp"] = subjectObject(template["live"])["mcp"]
	if e = os.WriteFile(o.SubjectFile, strictjson.Write(original), 0600); e != nil {
		t.Fatal(e)
	}
	o.TrialStore = filepath.Join(t.TempDir(), "trials")
	o.Scope = []string{"steering"}
	o.Agent = "scripted"
	o.SteeringCap = "100"
	o.AgentScript = filepath.Join(t.TempDir(), "script.json")
	if e = os.WriteFile(o.AgentScript, mustReadSteeringPlan(t, "../../"+kitpath.Steering+"/cases/case-006/script.json"), 0600); e != nil {
		t.Fatal(e)
	}
	return o, d
}

func TestSteeringScanFaultOnlyCallsPrecheck(t *testing.T) {
	o, d := steeringFaultFixture(t)
	calls, writes := 0, 0
	d.Judge = func(input []byte) ([]byte, int) {
		calls++
		v, ok := strictjson.Read(input, strictjson.Bounds{Bytes: len(input), Depth: 100, NumberChars: 1024, ExponentDigits: 8}, nil)
		if !ok {
			t.Fatal("invalid judge input")
		}
		in, objectOK := v.(strictjson.Object)
		evidence, evidenceOK := in["evidence"].(strictjson.Array)
		trials, trialsOK := in["trials"].(strictjson.Array)
		if !objectOK || !evidenceOK || !trialsOK || len(evidence) != 0 || len(trials) != 0 || in["request"] != "grade" {
			t.Fatalf("expected pre-check only: %s", input)
		}
		return judge.Judge(input)
	}
	d.Write = func(store.Record) error { writes++; return nil }
	_, approval := frontPlan(t, o, d)
	calls = 0
	o.PlanOnly = false
	o.Approve = approval
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		return failedLiveSource{}, func() error { return nil }, nil
	}
	d.SteeringRun = func(_ Planned, _ *throwaway.Workspace, _ observe.LiveSource, trials *store.TrialStore, path string, _ store.Recovery) (record.SteeringInput, error) {
		trials.LeaveTrialValueUnmasked("synthetic-scan-secret")
		e := trials.WriteLaunch(path, store.LaunchRecord{Launch: 1, Prompt: "synthetic-scan-secret"})
		var scan *store.ErrMaskingUnconfirmed
		if !errors.As(e, &scan) {
			t.Fatalf("not a scan refusal: %v", e)
		}
		return record.SteeringInput{Spent: "0"}, e
	}
	code, e := Run(o, d, io.Discard)
	if code != 70 || e == nil || calls != 1 || writes != 0 {
		t.Fatalf("scan fault: exit=%d error=%v judge_calls=%d records=%d", code, e, calls, writes)
	}
}

func TestSteeringPrecheckRefusesBeforeLaunch(t *testing.T) {
	o, d := steeringFaultFixture(t)
	frontPlan(t, o, d)
	// A marker with no crediting check is a user-caused X4 rejection.
	s, parseErr := subject.Parse(mustReadSteeringPlan(t, o.SubjectFile))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	var err error
	s["markers"] = strictjson.Array{strictjson.Object{"record": "absent_record", "dimension": "response-correctness"}}
	if err = os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	o.PlanOnly = false
	d.LiveConfirm = func() (bool, error) { return true, nil }
	calls := 0
	d.Judge = func(input []byte) ([]byte, int) { calls++; return judge.Judge(input) }
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		t.Fatal("pre-check refusal reached source construction")
		return nil, nil, nil
	}
	code, err := Run(o, d, io.Discard)
	var refusal *Error
	if code != 2 || !errors.As(err, &refusal) || refusal.Rule != "QE6" || refusal.Cause != "X4: user caused pre-check rejection" || calls != 1 {
		t.Fatalf("pre-check refusal: exit=%d error=%v judge_calls=%d", code, err, calls)
	}
	st, err := store.NewTrialStore(o.TrialStore, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	launches, err := st.Launches(o.SubjectFile)
	if err != nil || len(launches) != 0 {
		t.Fatalf("refused subject launches=%v error=%v", launches, err)
	}
}

type mixedOrderSource struct {
	closed      bool
	invocations int
}

func (s *mixedOrderSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (s *mixedOrderSource) Invoke(observe.Key, observe.Spec, observe.LiveInput) (observe.Run, error) {
	s.invocations++
	return observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "error", Faulted: true}}}, nil
}
func (s *mixedOrderSource) CloseConformance() error { s.closed = true; return nil }

func TestSteeringMixedLaunchOrder(t *testing.T) {
	o, d := steeringFaultFixture(t)
	o.Scope = []string{"conformance", "steering"}
	source := &mixedOrderSource{}
	guard := &finalHomeGuard{check: func() {
		if !source.closed {
			t.Fatal("home after-read preceded conformance close")
		}
	}}
	d.LiveGuard = func(subject.File) (LiveHomeGuard, error) { return guard, nil }
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		return source, func() error { return nil }, nil
	}
	launched := false
	stop := errors.New("synthetic stop after launch")
	d.SteeringRun = func(_ Planned, _ *throwaway.Workspace, _ observe.LiveSource, trials *store.TrialStore, path string, _ store.Recovery) (record.SteeringInput, error) {
		if !source.closed || source.invocations == 0 || guard.calls != 1 {
			t.Fatalf("steering opened before conformance closed: checkpoint=%v invocations=%d after_reads=%d", source.closed, source.invocations, guard.calls)
		}
		if err := trials.WriteLaunch(path, store.LaunchRecord{Launch: 1, SubjectFile: path, Prompt: "find-listing", Status: "launched"}); err != nil {
			t.Fatal(err)
		}
		launched = true
		return record.SteeringInput{}, stop
	}
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QE16", "synthetic stop after launch")
	if !launched {
		t.Fatal("steering launch was not reached")
	}
}
