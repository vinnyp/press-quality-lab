//go:build scripted

package corpusrunner

import (
	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"testing"
)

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
			fillOfflineRecordFixture(c, r.Record)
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

// Positive comparator controls use complete 2.0 records, so a missing metadata
// guard cannot hide the particular mutation each row is testing.
func fillOfflineRecordFixture(c caseassembly.Case, record map[string]any) {
	if c.Input.Mode != "offline" {
		return
	}
	record["record_version"], record["spec_version"] = "2.0", "2.0"
	record["rules"] = c.Expect["rules"]
	for _, field := range []string{"statements", "left_out", "unstated", "unstated_calls"} {
		record[field] = object(c.Expect["offline_format"])[field]
	}
	delete(record, "standing")
}
