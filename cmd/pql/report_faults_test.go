package main

import (
	"bytes"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strings"
	"testing"
)

func TestReportMasksValuesPreservesMembers(t *testing.T) {
	original := runGrade
	t.Cleanup(func() { runGrade = original })
	for _, claude := range []bool{false, true} {
		for vi, value := range []string{"store_backed", "launch_failures", `[{},:"[]`, `synthetic<&>\"value`, "9876543210123456789"} {
			for fi, form := range record.EncodeForms(value) {
				t.Run(fmt.Sprintf("credential_%t/value_%d/form_%d", claude, vi, fi), func(t *testing.T) {
					runGrade = func(o commandOptions) error {
						if claude {
							o.Masker.SetClaudeCredential(livemask.NewClaudeCredential(value))
						} else {
							o.Masker.AddDeclared(value)
						}
						var shown any = form.Text
						if form.Text == "9876543210123456789" {
							shown = strictjson.Number(form.Text)
						}
						o.Result.Listed = strictjson.Object{"probes": strictjson.Object{"store_backed": true, "opt_outs": strictjson.Array{strictjson.Object{"reason": shown, "words": strictjson.Array{form.Text}}}}}
						o.Result.Mode = "live"
						o.Result.SteeringRequested = true
						o.Result.Steering = grade.SteeringReport(record.SteeringInput{Spent: "0"}, false)
						return nil
					}
					var out, diag bytes.Buffer
					if code := run([]string{"grade", "synthetic.json", "--json"}, strings.NewReader(""), &out, &diag); code != 0 {
						t.Fatalf("code %d", code)
					}
					v, valid := strictjson.Read(diag.Bytes(), strictjson.Bounds{Bytes: 1 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
					if !valid {
						t.Fatal("invalid report")
					}
					doc, ok := v.(strictjson.Object)
					if !ok {
						t.Fatal("report not an object")
					}
					listed, ok := doc["listed"].(strictjson.Object)
					if !ok {
						t.Fatal("listed missing")
					}
					probes, ok := listed["probes"].(strictjson.Object)
					if !ok || probes["store_backed"] != true {
						t.Fatal("engine member changed")
					}
					if strings.Contains(string(strictjson.Write(doc)), form.Text) && form.Text != "store_backed" && form.Text != "launch_failures" {
						t.Fatal("value survived")
					}
					steering, ok := doc["steering"].(strictjson.Object)
					if !ok {
						t.Fatal("steering missing")
					}
					if steering["launch_failures"] != strictjson.Number("0") || steering["complete"] != false {
						t.Fatal("steering report members changed")
					}
					opts, ok := probes["opt_outs"].(strictjson.Array)
					if !ok || len(opts) != 1 {
						t.Fatal("opt outs missing")
					}
					opt, ok := opts[0].(strictjson.Object)
					if !ok || opt["reason"] != strings.Repeat("*", len(form.Text)) {
						t.Fatalf("value not masked: %#v", opts)
					}
					names, ok := opt["words"].(strictjson.Array)
					if !ok || len(names) != 1 || names[0] != strings.Repeat("*", len(form.Text)) {
						t.Fatal("subject name survived")
					}
				})
			}
		}
	}
}
