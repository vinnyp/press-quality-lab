//go:build scripted

package corpusrunner

import "testing"

func TestPR16JSONCaseControl(t *testing.T) {
	// QE14, GR3, AE21: JSON records match the case and the text run's judge output (U18).
	c, input, _, _ := fixture(t, "case-001")
	for _, name := range []string{"Positive", "Input", "TextOutput"} {
		t.Run(name, func(t *testing.T) {
			record := map[string]any{"judge_input": clone(t, input), "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": c.Expect["host"], "standing": c.Expect["standing"]}
			fillOfflineRecordFixture(c, record)
			jsonRun := result{Exit: expectedExit(t, c), Record: record}
			textRun := result{Record: map[string]any{"judge_output": c.Expect["judge_output"]}}
			want := ""
			if name == "Input" {
				delete(object(record["judge_input"]), "required")
				want = "field required differs or is absent"
			}
			if name == "TextOutput" {
				textRun.Record["judge_output"] = nil
				want = "text and JSON judge outputs differ"
			}
			assertError(t, realJSONCaseAgreement(c, input, jsonRun, textRun), want)
		})
	}
}
