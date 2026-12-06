package grade

import (
	"bytes"
	"os"
	"sync"
	"syscall"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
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
	return strictjson.Object{"cost_report": strictjson.Object{"total_calls": strictjson.Number("7")}, "exchanges": strictjson.Array{strictjson.Object{"class": "answered", "count": strictjson.Number("6")}}}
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
	if r.Live["grade_id"] != "synthetic_grade" || subjectObject(summary["cost_report"])["total_calls"] != strictjson.Number("7") || summary["complete"] != false {
		t.Fatalf("issued facts missing: %v", r.Report())
	}
}
