package grade

import (
	"bytes"
	"io"
	"os"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type u18OverrunSource struct {
	summaryError error
	extra        bool
	calls        uint64
	stated       strictjson.Object
	bare         int
}

func (*u18OverrunSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (s *u18OverrunSource) Invoke(key observe.Key, _ observe.Spec, _ observe.LiveInput) (observe.Run, error) {
	n := 1
	if key["family"] == "bare" {
		s.bare++
		if s.extra {
			n = 2
		}
	}
	s.calls += uint64(n)
	xs := make([]observe.Exchange, n)
	for i := range xs {
		xs[i] = observe.Exchange{Position: i + 1, Ordinal: 1, Method: "GET", Path: "/items", Status: 200, Class: "answered", Closed: "completed", ResponseBody: []byte(`{"records":[]}`)}
	}
	return observe.Run{End: observe.End{Code: 0}, Stdout: []byte("{}\n"), StdoutSeen: 3, Live: &observe.LiveFacts{Exchanges: xs, Timing: observe.LiveTiming{Budget: time.Second, Elapsed: time.Millisecond, Deadline: time.Second, Ceiling: 2 * time.Second, CallsExceeded: n > 1}}}, nil
}
func (s *u18OverrunSource) LiveSummary() strictjson.Object {
	report, err := CostReport(s.stated, "0", nil, []CallCount{{Target: strictjson.Object{"words": strictjson.Array{}}, Calls: s.calls}})
	s.summaryError = err
	return strictjson.Object{"complete": true, "cost_report": report}
}

func (s *u18OverrunSource) LiveSummaryError() error { return s.summaryError }

// The bare invocation has no store role, request assertion or determinism reader.
// Its extra answered request ends naturally, before either budget or ceiling.
func TestU18UnreadOverrunKeepsVerdicts(t *testing.T) {
	var expected []byte
	var expectedCode int
	for _, extra := range []bool{false, true} {
		o, d, _ := frontFixture(t)
		raw, err := os.ReadFile(o.SubjectFile)
		if err != nil {
			t.Fatal(err)
		}
		s, e := subject.Parse(raw)
		if e != nil {
			t.Fatal(e)
		}
		live := subjectObject(s["live"])
		example := costRead(t, kitpath.Resolve(".", kitpath.Current)+"/cases/case-190/subject.json")
		command := subjectObject(subjectArray(subjectObject(example["live"])["commands"])[0])
		command["words"], command["needs_credential"], command["prints_source"] = strictjson.Array{}, false, false
		command["calls"], command["cost_per_call"], command["store_only_args"] = strictjson.Object{"min": strictjson.Number("1"), "max": strictjson.Number("1")}, "0.25", nil
		live["commands"] = strictjson.Array{command}
		if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
			t.Fatal(err)
		}
		_, approval := frontPlan(t, o, d)
		o.PlanOnly, o.Approve = false, approval
		source := &u18OverrunSource{extra: extra}
		bareIDs := map[string]bool{}
		d.LiveSource = func(p Planned, _ *throwaway.Workspace, _ *record.Masker) (observe.LiveSource, func() error, error) {
			source.stated = p.StatedPlan
			for _, check := range p.Plan.Checks {
				if check.Preimage["family"] == "bare" {
					bareIDs[check.ID] = true
				}
			}
			return source, func() error { return nil }, nil
		}
		var saved store.Record
		d.Write = func(r store.Record) error { saved = r; return nil }
		code, err := Run(o, d, io.Discard)
		if err != nil || source.bare == 0 || saved.JudgeOutput == nil {
			t.Fatalf("grade %d %v bare=%d", code, err, source.bare)
		}
		heldBare := 0
		for _, value := range subjectArray(subjectObject(saved.JudgeOutput)["checks"]) {
			check := subjectObject(value)
			if bareIDs[stringValue(check["id"])] {
				if check["result"] != "held_crediting" && check["result"] != "held_non_crediting" {
					t.Fatalf("bare invocation was not held: %v", check)
				}
				heldBare++
			}
		}
		if heldBare == 0 {
			t.Fatal("no bare verdict compared")
		}
		output := strictjson.Write(saved.JudgeOutput)
		if !extra {
			expected, expectedCode = output, code
			continue
		}
		if !bytes.Equal(output, expected) || code != expectedCode {
			t.Fatalf("overrun changed verdicts: %d %s versus %d %s", code, output, expectedCode, expected)
		}
		cost := subjectObject(subjectObject(saved.Live["summary"])["cost_report"])
		if len(subjectArray(cost["overruns"])) == 0 {
			t.Fatalf("overrun not reported: %v", cost)
		}
	}
}
