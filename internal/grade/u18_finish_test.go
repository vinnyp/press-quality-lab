package grade

import (
	"bytes"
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

func TestU18ComparisonExplanation(t *testing.T) {
	for _, name := range []string{"NoBody", "EmptyBody", "VolatileBody", "RequestCount", "RequestChanged", "NoAnswer"} {
		t.Run(name, func(t *testing.T) {
			ch := plan.Check{ID: "one", Subject: plan.Object{}, Mode: plan.LiveMode, Preimage: plan.Object{"family": "determinism", "probe": nil, "expected": nil, "earlier": plan.Array{}, "parameters": plan.Object{}}}
			run := func() observe.Run {
				return observe.Run{Stdout: []byte(`{"ok":true}`), Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Position: 1, Ordinal: 1, Method: "GET", Path: "items", Class: "answered", Status: 200, ResponseBody: []byte(`{"ok":true}`)}}}}
			}
			inv := []observe.Invocation{{Run: run()}, {Run: run()}}
			control := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: inv})
			if control.Outcome != "held" {
				t.Fatalf("positive control: %+v", control)
			}
			want := "requests differed"
			switch name {
			case "NoBody":
				inv[1].Run.Live.Exchanges[0].ResponseBody = nil
				want = "no answered exchange with a non-empty body"
			case "EmptyBody":
				inv[1].Run.Live.Exchanges[0].ResponseBody = []byte(`null`)
				want = "no answered exchange with a non-empty body"
			case "VolatileBody":
				ch.Preimage["volatile"] = plan.Array{plan.Object{"response": plan.Array{"/ok"}}}
				want = "no answered exchange with a non-empty body"
			case "RequestCount":
				inv[1].Run.Live.Exchanges = append(inv[1].Run.Live.Exchanges, observe.Exchange{Position: 2, Method: "GET", Path: "extra", Class: "answered", Status: 200, ResponseBody: []byte(`1`)})
			case "RequestChanged":
				inv[1].Run.Live.Exchanges[0].Path = "other"
			case "NoAnswer":
				inv[1].Run.Live.Exchanges = append(inv[1].Run.Live.Exchanges, observe.Exchange{Position: 2, Method: "GET", Path: "other", Class: "injected"})
				inv[0].Run.Live.Exchanges = append(inv[0].Run.Live.Exchanges, observe.Exchange{Position: 2, Method: "GET", Path: "other", Class: "answered", Status: 200, ResponseBody: []byte(`1`)})
				want = "request chain has no answered exchange"
			}
			result := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: inv})
			if result.Cause != "runs_not_comparable" {
				t.Fatalf("wrong cause: %+v", result)
			}
			display := record.EvidenceCopy{"one": record.EvidenceValues{}}
			addScorecardDetails(display, []collect.Check{{Plan: ch, Result: result, Invocations: inv}}, record.NewMasker(nil, nil))
			doc := strictjson.Object{"mode": "live", "judge_output": strictjson.Object{"checks": strictjson.Array{strictjson.Object{"id": "one", "result": "unobserved"}}}}
			var out bytes.Buffer
			if err := scorecard.Render(&out, doc, display, func(s string) string { return s }, nil); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "check one: unobserved") || !strings.Contains(out.String(), want) {
				t.Fatal(out.String())
			}
		})
	}
}

func TestU18ScanExplanation(t *testing.T) {
	for _, detail := range []string{"store_max_bytes bound reached", "stdout: kept stream or result byte bound reached", "subject request could not be read in full", "home/item: entry could not be read"} {
		facts := observe.KeyLeakFacts{ScanBound: true, ScanDetails: []string{detail}}
		ch := collect.Check{Plan: plan.Check{ID: "one", Mode: plan.LiveMode}, KeyLeak: &facts, Result: decide.Result{Cause: "scan_bound"}}
		display := record.EvidenceCopy{"one": record.EvidenceValues{}}
		addScorecardDetails(display, []collect.Check{ch}, record.NewMasker(nil, nil))
		doc := strictjson.Object{"mode": "live", "judge_output": strictjson.Object{"checks": strictjson.Array{strictjson.Object{"id": "one", "result": "unobserved"}}}}
		var out bytes.Buffer
		if err := scorecard.Render(&out, doc, display, func(s string) string { return s }, nil); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "check one: unobserved") || !strings.Contains(out.String(), "leak scan: "+detail) {
			t.Fatal(out.String())
		}
		if bytes.Contains(strictjson.Write(observe.ProjectKeyLeak(facts)), []byte(detail)) {
			t.Fatal("detail entered stored evidence")
		}
	}
}
