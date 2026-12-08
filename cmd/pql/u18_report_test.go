package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// The command must mask the completed structured report after diagnostic flush.
func TestU18ReportUsesLearnedMasker(t *testing.T) {
	old := runGrade
	t.Cleanup(func() { runGrade = old })
	const supplied = "derivedSyntheticValue"
	runGrade = func(o commandOptions) error {
		o.Masker.SetLive(livemask.NewSupplied(nil, nil))
		o.Masker.Live().LearnHeader(livemask.Header{Name: "X-Issued", Value: supplied}, livemask.HeaderPolicy{Response: true, ResponseCredentials: []string{"X-Issued"}})
		// Feed the subject's printed value through the production evidence and
		// stored-record encoders, then render the same evidence on the card.
		witness := "witness=" + supplied
		input, display, err := record.Build(record.Input{Mode: plan.LiveMode, Plan: plan.Plan{Checks: []plan.Check{{ID: "check", Required: plan.Object{}, Preimage: plan.Object{}}}}, Results: map[string]record.Resolution{"check": {Result: decide.Result{Outcome: "held"}, Expected: witness, Observed: strictjson.Object{"probe": witness, "streams": strictjson.Array{strictjson.Object{"stdout": record.Stream([]byte(witness), int64(len(witness)), false, observe.StreamDetails{}, o.Masker)}}}}}, Masker: o.Masker})
		if err != nil {
			t.Fatal(err)
		}
		stored := store.Record{Mode: "live", JudgeInput: input, JudgeOutput: strictjson.Object{"checks": strictjson.Array{strictjson.Object{"id": "check", "result": "failed"}}}}
		var card bytes.Buffer
		if err := scorecard.Render(&card, stored.Document(), display, func(s string) string { return s }, nil); err != nil {
			t.Fatal(err)
		}
		for surface, text := range map[string]string{"record": string(strictjson.Write(stored.Document())), "scorecard": card.String()} {
			if !strings.Contains(text, "witness=") || !strings.Contains(text, strings.Repeat("*", len(supplied))) || strings.Contains(text, supplied) {
				t.Fatalf("%s leaked or lost printed evidence: %s", surface, text)
			}
		}
		o.Result.Mode = "live"
		o.Result.Live = strictjson.Object{"grade_id": supplied, "summary": strictjson.Object{"complete": false}}
		if _, err := io.WriteString(o.Diagnostic, "tail="+supplied); err != nil {
			return err
		}
		return &collectionExit{70, errors.New("synthetic end")}
	}
	var out, diagnostic bytes.Buffer
	code := run([]string{"grade", "synthetic", "--mode", "live", "--json"}, strings.NewReader(""), &out, &diagnostic)
	if code != 70 {
		t.Fatalf("code %d: %s", code, diagnostic.String())
	}
	lines := strings.Split(strings.TrimSuffix(diagnostic.String(), "\n"), "\n")
	v, ok := strictjson.Read([]byte(lines[len(lines)-1]), strictjson.Bounds{Bytes: 1 << 20, Depth: 64}, nil)
	report, object := v.(strictjson.Object)
	if !ok || !object {
		t.Fatalf("report not last: %q", diagnostic.String())
	}
	live, object := report["live"].(strictjson.Object)
	if !object || live["grade_id"] != strings.Repeat("*", len(supplied)) {
		t.Fatalf("unmasked report field: %v", report)
	}
	if !strings.Contains(diagnostic.String(), "tail="+strings.Repeat("*", len(supplied))) || strings.Contains(diagnostic.String(), supplied) {
		t.Fatalf("diagnostic masking: %q", diagnostic.String())
	}
}
