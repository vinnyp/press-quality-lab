package record_test

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestClaudeRecordAndScorecardFullForms(t *testing.T) {
	const value = "synthetic /?+value_1234567890AbC"
	forms := []string{
		"synthetic /?+value_1234567890AbC",
		"c3ludGhldGljIC8/K3ZhbHVlXzEyMzQ1Njc4OTBBYkM=",
		"c3ludGhldGljIC8/K3ZhbHVlXzEyMzQ1Njc4OTBBYkM",
		"c3ludGhldGljIC8_K3ZhbHVlXzEyMzQ1Njc4OTBBYkM=",
		"c3ludGhldGljIC8_K3ZhbHVlXzEyMzQ1Njc4OTBBYkM",
		"73796e746865746963202f3f2b76616c75655f31323334353637383930416243",
		"73796E746865746963202F3F2B76616C75655F31323334353637383930416243",
		"%73%79%6E%74%68%65%74%69%63%20%2F%3F%2B%76%61%6C%75%65%5F%31%32%33%34%35%36%37%38%39%30%41%62%43",
		"%73%79%6e%74%68%65%74%69%63%20%2f%3f%2b%76%61%6c%75%65%5f%31%32%33%34%35%36%37%38%39%30%41%62%43",
		"synthetic%20%2F%3F%2Bvalue_1234567890AbC",
		"synthetic%20%2f%3f%2bvalue_1234567890AbC",
		"synthetic+%2F%3F%2Bvalue_1234567890AbC",
		"synthetic+%2f%3f%2bvalue_1234567890AbC",
		"\\u0073\\u0079\\u006E\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u0020\\u002F\\u003F\\u002B\\u0076\\u0061\\u006C\\u0075\\u0065\\u005F\\u0031\\u0032\\u0033\\u0034\\u0035\\u0036\\u0037\\u0038\\u0039\\u0030\\u0041\\u0062\\u0043",
		"\\u0073\\u0079\\u006e\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u0020\\u002f\\u003f\\u002b\\u0076\\u0061\\u006c\\u0075\\u0065\\u005f\\u0031\\u0032\\u0033\\u0034\\u0035\\u0036\\u0037\\u0038\\u0039\\u0030\\u0041\\u0062\\u0043",
		"synthetic \\/?+value_1234567890AbC",
		"c3ludGhldGljIC8/K3ZhbHVlXzEyMzQ1Njc4OTBBYk",
		"N5bnRoZXRpYyAvPyt2YWx1ZV8xMjM0NTY3ODkwQWJD",
		"zeW50aGV0aWMgLz8rdmFsdWVfMTIzNDU2Nzg5MEFiQ",
		"c3ludGhldGljIC8_K3ZhbHVlXzEyMzQ1Njc4OTBBYk",
		"N5bnRoZXRpYyAvPyt2YWx1ZV8xMjM0NTY3ODkwQWJD",
		"zeW50aGV0aWMgLz8rdmFsdWVfMTIzNDU2Nzg5MEFiQ",
	}

	for i, form := range forms {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			m := record.NewMasker(nil, nil)
			subject := livemask.New(nil, nil)
			m.SetLive(subject)
			m.SetClaudeCredential(livemask.NewClaudeCredential(value))
			witness := "witness=" + form
			input, display, err := record.Build(record.Input{Mode: plan.LiveMode, Plan: plan.Plan{Checks: []plan.Check{{ID: "check", Required: plan.Object{}, Preimage: plan.Object{}}}}, Results: map[string]record.Resolution{"check": {Result: decide.Result{Outcome: "held"}, Expected: witness, Observed: strictjson.Object{"probe": witness}}}, Masker: m})
			if err != nil {
				t.Fatal(err)
			}
			stored := store.Record{Mode: "live", JudgeInput: input, JudgeOutput: strictjson.Object{"checks": strictjson.Array{strictjson.Object{"id": "check", "result": "failed"}}}}
			var card bytes.Buffer
			if err := scorecard.Render(&card, stored.Document(), display, func(s string) string { return s }, nil); err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{string(strictjson.Write(stored.Document())), card.String()} {
				if !strings.Contains(text, "witness="+strings.Repeat("*", len(form))) || strings.Contains(text, form) {
					t.Fatal("record or scorecard leaked or lost inspected field")
				}
			}
			if m.Live() != subject {
				t.Fatal("subject masker replaced")
			}
			if n, _ := subject.ValueTotals(); n != 0 {
				t.Fatal("record or scorecard gave Claude value to subject masker")
			}
		})
	}
}
