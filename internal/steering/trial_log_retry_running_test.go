package steering_test

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestTrialLogRetryThenServiceStops(t *testing.T) {
	l := steering.NewTrialLog()
	if err := l.PromptSent(); err != nil {
		t.Fatal(err)
	}
	if err := l.ReportEvidence("api_retry"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-l.Stop():
		t.Fatal("retry stopped running trial")
	default:
	}
	if err := l.ReportEvidence("model_service"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-l.Stop():
	default:
		t.Fatal("model service did not stop trial")
	}
	s := l.Snapshot()
	if s.End != "harness_stop" || s.Cost != nil || len(s.Evidence) != 1 || s.Evidence[0].Row != "model_service" || s.Evidence[0].AfterEnd {
		t.Fatalf("retry obscured stopping evidence: %+v", s)
	}
	f := decisionFacts("echo_result")
	f.End, f.Evidence = s.End, s.Evidence
	d := decide(t, f)
	if d.End != "harness_stop" || d.ErroredRow == nil || *d.ErroredRow != "model_service" || d.ErrorAfterEnd || d.Outcome != "not_held" {
		t.Fatalf("decision disagrees with stopping evidence: %+v", d)
	}
}
