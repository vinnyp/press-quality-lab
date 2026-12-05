package grade

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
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

type testRecordingBoundEnd struct{}

func (*testRecordingBoundEnd) Error() string      { return "recording_bound" }
func (*testRecordingBoundEnd) RelayEnded() bool   { return true }
func (*testRecordingBoundEnd) RelayCause() string { return "recording_bound" }

type endingLiveSource struct{ err error }

func (s endingLiveSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (s endingLiveSource) Invoke(observe.Key, observe.Spec, observe.LiveInput) (observe.Run, error) {
	return observe.Run{}, s.err
}
func TestLiveEarlyEndPublication(t *testing.T) {
	for _, name := range []string{"caller", "relay", "relay_start", "recording_bound", "scaffold", "scaffold_close"} {
		relay, scaffold := name == "relay" || name == "relay_start" || name == "recording_bound", name == "scaffold" || name == "scaffold_close"
		t.Run(name, func(t *testing.T) {
			o, d, r := frontFixture(t)
			_, approval := frontPlan(t, o, d)
			o.PlanOnly, o.Approve = false, approval
			cause := error(errors.New("synthetic engine end"))
			if relay {
				cause = &testRelayEnd{err: cause}
			}
			if name == "recording_bound" {
				cause = &testRecordingBoundEnd{}
			}
			if scaffold {
				cause = &decide.LiveScaffoldFault{Fault: &plan.Fault{Rule: "QE16", Cause: "synthetic unbuilt decision"}}
			}
			d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
				if name == "relay_start" {
					return endingLiveSource{cause}, func() error { return nil }, cause
				}
				return endingLiveSource{cause}, func() error {
					if name == "scaffold_close" {
						return errors.New("synthetic close failure")
					}
					return nil
				}, nil
			}
			judged, written := 0, 0
			var saved store.Record
			d.Judge = func(input []byte) ([]byte, int) {
				v, ok := strictjson.Read(input, strictjson.Bounds{Bytes: 16 << 20, Depth: 64}, nil)
				if !ok {
					t.Fatal("invalid judge input")
				}
				if len(subjectArray(subjectObject(v)["evidence"])) > 0 {
					judged++
				}
				return judge.Judge(input)
			}
			d.Write = func(rec store.Record) error { written++; saved = rec; return nil }
			var out bytes.Buffer
			code, err := Run(o, d, &out)
			if code != 70 || err == nil {
				t.Fatalf("end: %d %v", code, err)
			}
			want := 0
			if relay || scaffold && name != "scaffold_close" {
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
					wantCause := "relay_fault"
					if name == "recording_bound" {
						wantCause = "recording_bound"
					}
					switch subjectObject(v)["check_id"] {
					case "512bb1325ac9b0e34e7414d28ce828e24d2af8b322640a9cfacb8e2965ef550c", "5324289ae30ff7450e9ff3b9863392e1012c5ee6007f1531de5fec7b04b38c94", "78188bf845b9d679797c012cc36d81a15f29b65ebb5eea936f4ed85de3325a68", "ce75d8db4ef89c4d2d7d6b1fea92a440466591c2c64fc900741cadfbb0208486":
						// These fixture checks have no declared live command (QL12, step 4).
						wantCause = "placeholder_unfilled"
					}
					if subjectObject(v)["cause"] != wantCause {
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

func TestLivePrecheckPreservesApproval(t *testing.T) {
	o, d, _ := frontFixture(t)
	doc, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	root, err := d.StoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"]))+".pending")
	before, err := os.ReadFile(pending)
	if err != nil {
		t.Fatal(err)
	}
	started, calls := false, 0
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		started = true
		return nil, nil, errors.New("source must not start")
	}
	d.Judge = func(input []byte) ([]byte, int) {
		calls++
		v, ok := strictjson.Read(input, strictjson.Bounds{Bytes: 16 << 20, Depth: 64}, nil)
		if !ok || len(subjectArray(subjectObject(v)["evidence"])) != 0 {
			t.Fatal("expected pre-check")
		}
		return []byte(`{"exit_code":2,"outcome":"rejected","rejected_by":"X1"}`), 2
	}
	code, err := Run(o, d, &bytes.Buffer{})
	assertFailure(t, code, err, 2, "QE6", "X1: user caused pre-check rejection")
	after, readErr := os.ReadFile(pending)
	if started || calls != 1 || readErr != nil || !bytes.Equal(before, after) {
		t.Fatalf("pre-check side effects: started=%v calls=%d pending=%v", started, calls, readErr)
	}
}
