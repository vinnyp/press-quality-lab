//go:build scripted

package corpusrunner

import "testing"

// QE19: stored offline causes must agree with the case, including absence.
func TestOfflineCauseComparison(t *testing.T) {
	for _, change := range []string{"missing", "different", "extra"} {
		t.Run(change, func(t *testing.T) {
			c, in, _, _ := fixture(t, "case-789")
			causes := list(c.Expect["causes"])
			if len(causes) == 0 {
				t.Fatal("case has no expected causes")
			}
			actions := make([]any, 0, len(causes))
			for _, value := range causes {
				cause := object(value)
				actions = append(actions, map[string]any{"check_id": cause["check_id"], "cause": cause["cause"]})
			}
			r := result{Exit: expectedExit(t, c), Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": c.Expect["host"], "standing": c.Expect["standing"], "next_actions": actions}}
			if err := compareResult(c, in, r); err != nil {
				t.Fatal("matching control:", err)
			}
			switch change {
			case "missing":
				r.Record["next_actions"] = actions[1:]
			case "different":
				object(actions[0])["cause"] = "read_back_missing"
			case "extra":
				r.Record["next_actions"] = append(actions, map[string]any{"check_id": "extra", "cause": "zero_rows"})
			}
			if err := compareResult(c, in, r); err == nil {
				t.Fatal("stored offline cause disagreement accepted")
			}
		})
	}
}
