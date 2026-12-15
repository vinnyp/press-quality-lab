package steering

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestJudgeScenarios(t *testing.T) {
	for _, row := range []struct {
		name               string
		n, k               int
		rule, lower, upper string
	}{
		{"Green", 16, 16, "P3", "0.806392", "1.000000"},
		{"Red", 16, 0, "P4", "0.000000", "0.193608"},
		{"Threshold", 40, 32, "P5", "0.652427", "0.895000"},
		{"AllAgree", 40, 40, "P3", "0.912378", "1.000000"},
		{"Replacement", 16, 16, "P3", "0.806392", "1.000000"},
	} {
		t.Run(row.name, func(t *testing.T) {
			entries := trials(row.n, row.k)
			if row.name == "Replacement" {
				entries = append([]Trial{{Tier: "scripted", End: "harness_stop", ErroredRow: "model_service", Outcome: "not_held"}}, entries...)
			}
			c := Count(entries, row.n, "scripted")
			if c.Scored != row.n || c.Held != row.k {
				t.Fatalf("counts %+v", c)
			}
			number := func(n int) strictjson.Number { return strictjson.Number(strconv.Itoa(n)) }
			list := strictjson.Array{}
			for i, entry := range entries {
				list = append(list, strictjson.Object{
					"check_id": "prompt", "arm": nil, "condition": "current", "trial_index": number(i), "declared_count": number(row.n),
					"outcome": entry.Outcome, "errored": entry.ErroredRow != "", "tier": entry.Tier, "model": "model", "sampling": nil, "framing": "frame",
					"evaluator": strictjson.Object{"kind": "deterministic", "model": nil}, "grade": nil,
				})
			}
			input := strictjson.Object{
				"request": "grade", "scope": strictjson.Array{"steering"}, "claimed_tier": "scripted",
				"subject_facts": strictjson.Object{"read_only": false, "has_destructive_ops": true, "store_backed": true, "has_cli": true, "bounding": "declared"},
				"required":      strictjson.Array{strictjson.Object{"id": "prompt", "kind": "prompt", "dimension": "steering", "record": "prompt", "crediting": true, "empty_satisfiable": false, "asserts_emptiness": false, "precondition": nil, "declared_count": number(row.n), "condition": "current", "condition_a": nil}},
				"evidence":      strictjson.Array{}, "trials": list, "markers": strictjson.Array{}, "baseline": nil, "retired": strictjson.Array{}, "accepted_regressions": strictjson.Array{},
			}
			output, _ := judge.Judge(strictjson.Write(input))
			var result struct {
				Checks []struct {
					Rule, Lower, Upper string
					K, N               int
				}
			}
			if err := json.Unmarshal(output, &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Checks) != 1 {
				t.Fatalf("judge %s", output)
			}
			check := result.Checks[0]
			if check.Rule != row.rule || check.K != c.Held || check.N != c.Scored || check.Lower != row.lower || check.Upper != row.upper {
				t.Fatalf("judge check %+v", check)
			}
			if row.k == row.n && check.Lower == check.Upper {
				t.Fatal("all agree interval has zero width")
			}
		})
	}
}
