package grade

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type testRelayEnd struct{ err error }

func (e *testRelayEnd) Error() string    { return "relay_fault" }
func (e *testRelayEnd) Unwrap() error    { return e.err }
func (e *testRelayEnd) RelayEnded() bool { return true }

type endingLiveSource struct{ err error }

func (s endingLiveSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (s endingLiveSource) Invoke(observe.Key, observe.Spec, observe.LiveInput) (observe.Run, error) {
	return observe.Run{}, s.err
}
func TestLiveEarlyEndPublication(t *testing.T) {
	for _, name := range []string{"caller", "relay", "relay_start", "scaffold"} {
		relay, scaffold := name == "relay" || name == "relay_start", name == "scaffold"
		t.Run(name, func(t *testing.T) {
			o, d, r := frontFixture(t)
			_, approval := frontPlan(t, o, d)
			o.PlanOnly, o.Approve = false, approval
			cause := error(errors.New("synthetic engine end"))
			if relay {
				cause = &testRelayEnd{err: cause}
			}
			if scaffold {
				cause = &decide.LiveScaffoldFault{Fault: &plan.Fault{Rule: "QE16", Cause: "synthetic unbuilt decision"}}
			}
			d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
				if name == "relay_start" {
					return endingLiveSource{cause}, func() error { return nil }, cause
				}
				return endingLiveSource{cause}, func() error { return nil }, nil
			}
			judged, written := 0, 0
			var saved store.Record
			d.Judge = func(input []byte) ([]byte, int) { judged++; return judge.Judge(input) }
			d.Write = func(rec store.Record) error { written++; saved = rec; return nil }
			var out bytes.Buffer
			code, err := Run(o, d, &out)
			if code != 70 || err == nil {
				t.Fatalf("end: %d %v", code, err)
			}
			want := 0
			if relay || scaffold {
				want = 1
			}
			if judged != want || written != want {
				t.Fatalf("published after %s end: judges=%d records=%d", name, judged, written)
			}
			if !relay && !scaffold {
				report := strictjson.Write(r.Report())
				if !bytes.Contains(report, []byte(`"summary":`)) || !bytes.Contains(report, []byte(`"plan":`)) {
					t.Fatalf("missing early report: %s", report)
				}
				summary := subjectObject(r.Live["summary"])
				for _, field := range []string{"families", "behaviours"} {
					if len(subjectArray(summary[field])) != 0 {
						t.Fatalf("early report has %s counts: %s", field, report)
					}
				}
				authored := subjectObject(summary["authored"])
				if authored["judged"] != strictjson.Number("0") || authored["not_measured"] != strictjson.Number("0") {
					t.Fatalf("early authored counts: %v", authored)
				}
			}
			if subjectObject(r.Live["summary"])["complete"] != false {
				t.Fatal("early end complete")
			}
			if relay {
				causes := subjectArray(saved.Live["causes"])
				if len(causes) == 0 {
					t.Fatal("relay end lacks causes")
				}
				for _, v := range causes {
					if subjectObject(v)["cause"] != "relay_fault" {
						t.Fatalf("wrong relay cause: %v", v)
					}
				}
			}

		})
	}
}

func TestLiveSourceReceivesStagedBinary(t *testing.T) {
	o, d, _ := frontFixture(t)
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	reached := false
	d.LiveSource = func(p Planned, w *throwaway.Workspace, m *record.Masker) (observe.LiveSource, func() error, error) {
		reached = true
		if p.LiveBinary.Path == "" || p.LiveBinary.Path == p.Binary.Path {
			t.Fatal("staged binary not passed")
		}
		changed, err := p.LiveBinary.Changed()
		if err != nil || changed {
			t.Fatalf("invalid staged copy: %v %v", changed, err)
		}
		return nil, nil, errors.New("staged boundary reached")
	}
	code, err := Run(o, d, &bytes.Buffer{})
	if !reached || code != 70 || err == nil {
		t.Fatalf("stage boundary: %v %d %v", reached, code, err)
	}
}

func TestLiveDeclarationQL23Forms(t *testing.T) {
	o, _, _ := frontFixture(t)
	raw, err := os.ReadFile(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	s, parseErr := subject.Parse(raw)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	const key = "01234567" + "89ABCDEF" + "GHIJKLMN" + "OPQRSTUV"
	t.Setenv("SYNTH_DECLARED_KEY", key)
	subjectObject(s["live"])["origin"] = "https://api.synthetic.example"
	subjectObject(s["live"])["credentials"] = strictjson.Array{strictjson.Object{"env": "SYNTH_DECLARED_KEY", "secret": true, "part_of": nil, "location": strictjson.Object{"header": "X-Key", "scheme": nil}, "form": strictjson.Object{"prefix": "", "length": strictjson.Number("32"), "alphabet": "alnum"}}}
	m := record.NewMasker(nil, nil)
	if _, err := liveDeclarations(o, s, m); err != nil {
		t.Fatal(err)
	}
	if got := m.Mask("witness=" + key[4:24]); got != "witness=********************" {
		t.Fatalf("declaration partial leaked: %q", got)
	}
}
