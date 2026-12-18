package steering

import "testing"

func TestTrialRunLevelRows(t *testing.T) {
	for _, row := range []string{"operator_interrupt", "claude_credential_seen", "relay_failure", "request_bound", "usage_limit", "recovered", "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode", "call_mismatch", "gateway_failure", "record_bound"} {
		d, err := DecideTrial(TrialFacts{End: "result", Evidence: []RowEvidence{{Row: row}}})
		want := "trial"
		switch row {
		case "operator_interrupt", "claude_credential_seen", "relay_failure", "request_bound", "usage_limit":
			want = "run"
		}
		if err != nil || d.ErrorLevel != want {
			t.Fatalf("%s: %+v %v", row, d, err)
		}
	}
}
