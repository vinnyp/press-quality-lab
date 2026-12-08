package grade

import (
	"bytes"
	"errors"
	"os"
	"sync"
	"syscall"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
)

type u18InterruptedSource struct {
	started, release     chan struct{}
	once                 sync.Once
	closed               bool
	recordingAfterSource bool
}

func (s *u18InterruptedSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (s *u18InterruptedSource) Invoke(observe.Key, observe.Spec, observe.LiveInput) (observe.Run, error) {
	s.once.Do(func() { close(s.started) })
	<-s.release
	return observe.Run{}, nil
}
func (s *u18InterruptedSource) CloseRecording() error {
	s.recordingAfterSource = s.closed
	return nil
}
func (*u18InterruptedSource) GradeID() string                                            { return "synthetic_grade" }
func (*u18InterruptedSource) FinishRecording(strictjson.Object, strictjson.Object, bool) {}
func (s *u18InterruptedSource) LiveSummary() strictjson.Object {
	if !s.closed {
		panic("summary before source close")
	}
	return strictjson.Object{"complete": true, "cost_report": strictjson.Object{"total_calls": strictjson.Number("7")}, "exchanges": strictjson.Array{strictjson.Object{"class": "answered", "count": strictjson.Number("6")}}}
}
func TestU18SignalEndsLiveCollection(t *testing.T) {
	o, d, r := frontFixture(t)
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	source := &u18InterruptedSource{started: make(chan struct{}), release: make(chan struct{})}
	signals := make(chan os.Signal, 1)
	d.Signals = signals
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		return source, func() error { source.closed = true; return nil }, nil
	}
	endGroups := d.EndGroups
	d.EndGroups = func(w *throwaway.Workspace, out io.Writer) error {
		close(source.release)
		if endGroups != nil {
			return endGroups(w, out)
		}
		return w.EndGroups(out)
	}
	written := 0
	d.Write = func(_ store.Record) error { written++; return nil }
	go func() { <-source.started; signals <- syscall.SIGINT }()
	code, err := Run(o, d, &bytes.Buffer{})
	if code != 70 || err == nil || written != 0 || !source.recordingAfterSource {
		t.Fatalf("interruption: code=%d err=%v written=%d", code, err, written)
	}
	summary := subjectObject(r.Live["summary"])
	if r.Live["grade_id"] != "synthetic_grade" || summary["complete"] != false || subjectObject(summary["cost_report"])["total_calls"] != strictjson.Number("7") || len(subjectArray(summary["exchanges"])) != 1 {
		t.Fatalf("early snapshot: %v", r.Report())
	}
}

func TestU18StartupRetainsIssuedFacts(t *testing.T) {
	o, d, r := frontFixture(t)
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	source := &u18InterruptedSource{}
	d.LiveSource = func(p Planned, _ *throwaway.Workspace, _ *record.Masker) (observe.LiveSource, func() error, error) {
		if p.StatedPlan == nil {
			t.Fatal("source lost the approved plan")
		}
		return source, func() error { source.closed = true; return nil }, failure(2, "QL24", "recording_location")
	}
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL24", "recording_location")
	summary := subjectObject(r.Live["summary"])
	if r.Live["grade_id"] != nil || summary["cost_report"] != nil || summary["complete"] != false {
		t.Fatalf("refusal retained issued facts: %v", r.Report())
	}
}

type u18FaultGuard struct{ fault error }

func (g u18FaultGuard) Changes() ([]string, error) { return nil, g.fault }

type u18FaultSource struct {
	detailLiveSource
	fault  error
	closed bool
}

func (s *u18FaultSource) Controls() (observe.Controls, error) {
	if s.closed {
		return observe.Controls{}, s.fault
	}
	return observe.Controls{}, nil
}
func (s u18FaultSource) LiveSummary() strictjson.Object { return strictjson.Object{"complete": true} }

func TestU18LaterFaultIncomplete(t *testing.T) {
	for _, row := range []string{"control", "guard", "judge", "persist"} {
		t.Run(row, func(t *testing.T) {
			o, d, r := frontFixture(t)
			_, approval := frontPlan(t, o, d)
			o.PlanOnly, o.Approve = false, approval
			fault := errors.New("supplied fault")
			source := &u18FaultSource{}
			if row == "guard" {
				d.LiveGuard = func(subject.File) (LiveHomeGuard, error) { return u18FaultGuard{fault}, nil }
			}
			if row == "control" {
				source.fault = fault
			}
			d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
				return source, func() error { source.closed = true; return nil }, nil
			}
			if row == "judge" {
				original := judge.Judge
				calls := 0
				d.Judge = func(b []byte) ([]byte, int) {
					calls++
					if calls > 1 {
						panic(fault)
					}
					return original(b)
				}
			}
			d.Write = func(store.Record) error {
				if row == "persist" {
					return fault
				}
				return nil
			}
			code, err := Run(o, d, io.Discard)
			if code != 70 || err == nil || r.Live == nil || subjectObject(r.Live["summary"])["complete"] != false {
				t.Fatalf("fault: %d %v %v", code, err, r.Report())
			}
		})
	}
}

type u18Refusal struct {
	refusal *Error
	sent    bool
}

func (e *u18Refusal) Error() string          { return e.refusal.Error() }
func (e *u18Refusal) Unwrap() error          { return e.refusal }
func (e *u18Refusal) IdentityCallSent() bool { return e.sent }
func TestU18RefusalReport(t *testing.T) {
	for _, row := range []struct {
		name, rule, cause string
		sent              bool
	}{
		{"identity_check", "QL10", "identity_check", true},
		{"recording_location_http", "QL24", "recording_location", true},
		{"recording_location_https", "QL24", "recording_location", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			o, d, r := frontFixture(t)
			_, approval := frontPlan(t, o, d)
			o.PlanOnly, o.Approve = false, approval
			source := &u18InterruptedSource{}
			d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
				return source, func() error { source.closed = true; return nil }, &u18Refusal{refusal: &Error{Code: 2, Rule: row.rule, Cause: row.cause}, sent: row.sent}
			}
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 2, row.rule, row.cause)
			summary := subjectObject(r.Live["summary"])
			want := "null"
			if row.sent {
				want = `{"bypass_counted":false,"calls":[{"calls":1,"cost":"0","target":{"engine":"identity_check"}}],"overruns":[],"total_calls":1,"total_cost":"0"}`
			}
			_, hasID := r.Live["grade_id"]
			_, hasCost := summary["cost_report"]
			if !hasID || !hasCost || r.Live["grade_id"] != nil || string(strictjson.Write(summary["cost_report"])) != want+"\n" || summary["complete"] != false {
				t.Fatal(r.Report())
			}
		})
	}
}
