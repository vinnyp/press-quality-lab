package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU18ScorecardOnlyDetail(t *testing.T) {
	for _, row := range []struct {
		name, cause, want string
		run               observe.Run
	}{
		{"transport", "remote_failed", "`pql` verifies TLS against the system's roots only and dials the origin directly", observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{TransportCause: "dial tcp: refused", Class: "remote-failed", Closed: "failed"}}}}},
		{"sync_code", "sync_ended", "sync ended: exit code 9", observe.Run{End: observe.End{Code: 9}, Live: &observe.LiveFacts{}}},
		{"sync_signal", "sync_ended", "sync ended: signal SIGTERM", observe.Run{End: observe.End{SignalName: "SIGTERM"}, Live: &observe.LiveFacts{}}},
		{"comparison_failed", "runs_not_comparable", "run 1: exit code 9", observe.Run{End: observe.End{Code: 9}, Live: &observe.LiveFacts{}}},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := collect.Check{Plan: plan.Check{ID: "one", Mode: plan.LiveMode, Preimage: plan.Object{"family": "sync", "probe": "run"}}, Result: decide.Result{Outcome: decide.NotObserved, Cause: row.cause}, Invocations: []observe.Invocation{{Key: observe.Key{"family": "sync", "probe": "run"}, Run: row.run}}}
			display := record.EvidenceCopy{"one": record.EvidenceValues{}}
			addScorecardDetails(display, []collect.Check{ch}, record.NewMasker(nil, nil))
			doc := strictjson.Object{"mode": "live", "live": strictjson.Object{}, "judge_output": strictjson.Object{"checks": strictjson.Array{strictjson.Object{"id": "one", "result": "unobserved"}}}}
			var out bytes.Buffer
			if err := scorecard.Render(&out, doc, display, func(s string) string { return s }, nil); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "check one: unobserved") || !strings.Contains(out.String(), row.want) {
				t.Fatal(out.String())
			}
			if bytes.Contains(strictjson.Write(doc), []byte(row.want)) {
				t.Fatal("scorecard detail entered document")
			}
		})
	}
}

type detailLiveSource struct{}

func (detailLiveSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (detailLiveSource) Invoke(key observe.Key, _ observe.Spec, _ observe.LiveInput) (observe.Run, error) {
	words := subjectArray(key["words"])
	run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second, KnownFastWithin: true}}}
	if len(words) > 0 {
		run.Stdout = []byte("Usage:\n  subject [flags]\n")
		run.StdoutSeen = int64(len(run.Stdout))
		return run, nil
	}
	run.End.Code = 9
	run.Live.Exchanges = []observe.Exchange{{Position: 1, Ordinal: 1, Method: "GET", TransportCause: "dial tcp: refused", Class: "remote-failed", Closed: "failed", Cause: "remote_failed"}}
	return run, nil
}
func TestU18ScorecardDetailPipeline(t *testing.T) {
	o, d, _ := frontFixture(t)
	raw, err := os.ReadFile(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	sub, e := subject.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	subjectObject(sub["live"])["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{}, "remote_effect": "none", "remote_safe": nil, "local_writes": false, "calls": strictjson.Object{"min": strictjson.Number("1"), "max": strictjson.Number("1")}, "cost_per_call": "0", "needs_credential": false, "network_down": "fails", "prints_source": false, "fallback": strictjson.Array{}, "per_grade_arg": nil, "live_args": strictjson.Array{}, "store_only_args": nil, "volatile": strictjson.Object{"request": strictjson.Array{}, "response": strictjson.Array{}, "output": strictjson.Array{}}, "links": strictjson.Array{}, "end_marker": nil}}
	if err = os.WriteFile(o.SubjectFile, strictjson.Write(sub), 0600); err != nil {
		t.Fatal(err)
	}
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve, o.JSON = false, approval, false
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		return detailLiveSource{}, func() error { return nil }, nil
	}
	var saved store.Record
	d.Write = func(r store.Record) error { saved = r; return nil }
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if err != nil || code == 2 || code == 70 {
		t.Fatal(code, err, out.String())
	}
	if !strings.Contains(out.String(), directNetworkAction) {
		t.Fatal(out.String())
	}
	doc := saved.Document()
	if !bytes.Contains(strictjson.Write(doc), []byte(`"cause":"remote_failed"`)) {
		t.Fatal("missing caused control", doc)
	}
	if bytes.Contains(strictjson.Write(doc), []byte(directNetworkAction)) {
		t.Fatal("scorecard action stored")
	}
}

func TestU18TransportActionScope(t *testing.T) {
	for _, row := range []struct {
		name, cause string
		want        bool
	}{
		{"dial", "dial tcp: refused", true}, {"tls", "remote error: tls: handshake failure", true}, {"x509", "x509: certificate signed by unknown authority", true},
		{"reset", "read tcp: connection reset by peer", false}, {"eof", "EOF", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := collect.Check{Plan: plan.Check{ID: "one", Mode: plan.LiveMode}, Result: decide.Result{Cause: "remote_failed"}, Invocations: []observe.Invocation{{Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Class: "remote-failed", Closed: "failed", TransportCause: row.cause}}}}}}}
			display := record.EvidenceCopy{"one": record.EvidenceValues{}}
			addScorecardDetails(display, []collect.Check{ch}, record.NewMasker(nil, nil))
			got := strings.Join(display["one"].Scorecard, " ")
			if strings.Contains(got, directNetworkAction) != row.want || !strings.Contains(got, "transport: "+row.cause) {
				t.Fatal(got)
			}
		})
	}
}
