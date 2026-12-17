package steering_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestTrialLogLateEvidence(t *testing.T) {
	for _, row := range []string{"gateway_failure", "relay_failure", "operator_interrupt", "request_bound", "claude_credential_seen"} {
		t.Run(row, func(t *testing.T) {
			l := steering.NewTrialLog()
			if err := l.PromptSent(); err != nil {
				t.Fatal(err)
			}
			cost := "0.25"
			if err := l.AgentEnd("result", &cost); err != nil {
				t.Fatal(err)
			}
			if err := l.ReportEvidence(row); err != nil {
				t.Fatal(err)
			}
			s := l.Snapshot()
			if s.End != "result" || s.Cost == nil || *s.Cost != "0.25" || len(s.Evidence) != 1 || !s.Evidence[0].AfterEnd {
				t.Fatalf("snapshot=%+v", s)
			}
		})
	}
}

func TestTrialLogSecondEnd(t *testing.T) {
	l := steering.NewTrialLog()
	if err := l.ReportEvidence("gateway_failure"); !errors.Is(err, steering.ErrBeforePrompt) {
		t.Fatalf("launch error=%v", err)
	}
	if err := l.PromptSent(); err != nil {
		t.Fatal(err)
	}
	if err := l.ReportEvidence("gateway_failure"); err != nil {
		t.Fatal(err)
	}
	cost := "0.25"
	if err := l.AgentEnd("result", &cost); err != nil {
		t.Fatal(err)
	}
	s := l.Snapshot()
	if s.End != "harness_stop" || s.Cost != nil {
		t.Fatalf("snapshot=%+v", s)
	}
	select {
	case <-l.Stop():
	default:
		t.Fatal("stop not closed")
	}
}

func TestTrialLogRetry(t *testing.T) {
	l := steering.NewTrialLog()
	if err := l.PromptSent(); err != nil {
		t.Fatal(err)
	}
	if err := l.ReportEvidence("api_retry"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-l.Stop():
		t.Fatal("retry stopped trial")
	default:
	}
	if err := l.AgentEnd("result", nil); err != nil {
		t.Fatal(err)
	}
	s := l.Snapshot()
	if s.End != "result" || len(s.Evidence) != 1 || s.Evidence[0].Row != "model_service" || !s.Evidence[0].AfterEnd {
		t.Fatalf("snapshot=%+v", s)
	}
}

func TestTrialLogRowTiming(t *testing.T) {
	rows := []string{"claude_credential_seen", "usage_limit", "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode"}
	for i, before := range rows {
		for j, after := range rows {
			if before == after {
				continue
			}
			t.Run(before+"_"+after, func(t *testing.T) {
				l := steering.NewTrialLog()
				if err := l.PromptSent(); err != nil {
					t.Fatal(err)
				}
				if err := l.ReportEvidence(before); err != nil {
					t.Fatal(err)
				}
				if err := l.ReportEvidence(after); err != nil {
					t.Fatal(err)
				}
				s := l.Snapshot()
				if len(s.Evidence) != 2 || s.Evidence[0].AfterEnd || !s.Evidence[1].AfterEnd {
					t.Fatalf("snapshot=%+v", s)
				}
				f := decisionFacts("echo_result")
				f.End = s.End
				f.Evidence = s.Evidence
				d := decide(t, f)
				want := before
				if j < i {
					want = after
				}
				if errorRow(d) != want || d.ErrorAfterEnd != (j < i) {
					t.Fatalf("decision=%+v", d)
				}
				if err := l.ReportEvidence(before); err != nil {
					t.Fatal(err)
				}
				if l.Snapshot().Evidence[0].AfterEnd {
					t.Fatal("lost earlier evidence")
				}
			})
		}
	}
}

func TestTrialLogConcurrent(t *testing.T) {
	l := steering.NewTrialLog()
	if err := l.PromptSent(); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Go(func() {
			if err := l.ReportEvidence("gateway_failure"); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			cost := "0.25"
			if err := l.AgentEnd("result", &cost); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	s := l.Snapshot()
	if s.End != "result" && s.End != "harness_stop" {
		t.Fatalf("end=%s", s.End)
	}
	if (s.End == "result") != (s.Cost != nil) {
		t.Fatalf("snapshot=%+v", s)
	}
	if s.End == "harness_stop" {
		select {
		case <-l.Stop():
		default:
			t.Fatal("missing stop")
		}
	}
}

func TestLaunchRowOrder(t *testing.T) {
	rows := []string{"launch_interrupted", "launch_relay", "launch_subject", "launch_agent", "launch_helper", "launch_isolation"}
	for i, a := range rows {
		for _, b := range rows[i:] {
			for _, input := range [][]string{{a, b}, {b, a}} {
				row, stop, err := steering.DecideLaunch(input, func() bool { t.Error("model check read despite launch row"); return true })
				if err != nil || row != a || stop != "" {
					t.Fatalf("input=%v row=%s stop=%s err=%v", input, row, stop, err)
				}
			}
		}
	}
	row, stop, err := steering.DecideLaunch(nil, func() bool { return true })
	if err != nil || row != "" || stop != "model_changed" {
		t.Fatal(row, stop, err)
	}
	row, stop, err = steering.DecideLaunch(nil, func() bool { return false })
	if err != nil || row != "" || stop != "" {
		t.Fatal(row, stop, err)
	}
	if _, _, err = steering.DecideLaunch([]string{"unknown"}, func() bool { t.Error("model check read despite unknown row"); return true }); err == nil || err.Error() != `unknown launch row "unknown"` || errors.Is(err, steering.ErrBeforePrompt) {
		t.Fatalf("unknown refusal=%v", err)
	}
}

func TestTrialLateReportBound(t *testing.T) {
	for _, late := range []bool{false, true} {
		f := decisionFacts("echo_result")
		for i := 0; i < 4097; i++ {
			f.Traffic = append(f.Traffic, steering.Traffic{Class: "remote-failed", AfterEnd: late})
		}
		d := decide(t, f)
		want := "harness_stop"
		if late {
			want = "result"
		}
		if errorRow(d) != "record_bound" || d.End != want || d.ErrorAfterEnd != late {
			t.Fatalf("late=%t decision=%+v", late, d)
		}
	}
}

func TestTrialLogRejectsDecidedRows(t *testing.T) {
	for _, row := range []string{"call_mismatch", "recovered", "unknown"} {
		l := steering.NewTrialLog()
		if err := l.PromptSent(); err != nil {
			t.Fatal(err)
		}
		if err := l.ReportEvidence(row); err == nil || err.Error() != fmt.Sprintf("trial row %q cannot be reported", row) || errors.Is(err, steering.ErrBeforePrompt) {
			t.Fatalf("%s refusal=%v", row, err)
		}
		if s := l.Snapshot(); s.End != "" || len(s.Evidence) != 0 {
			t.Fatalf("%s changed the trial: %+v", row, s)
		}
	}
}

func TestTrialLogCostByEnd(t *testing.T) {
	for end, reported := range map[string]bool{"result": true, "turn_limit": true, "dollar_limit": true, "harness_stop": true, "timeout": false, "no_result": false, "interrupt": false} {
		l := steering.NewTrialLog()
		if err := l.PromptSent(); err != nil {
			t.Fatal(err)
		}
		cost := "0.25"
		if err := l.AgentEnd(end, &cost); err != nil {
			t.Fatal(err)
		}
		if s := l.Snapshot(); s.End != end || (s.Cost != nil) != reported {
			t.Fatalf("%s: %+v", end, s)
		}
	}
}

func TestTrialInterruptKeepsEndPastBound(t *testing.T) {
	f := decisionFacts("echo_result")
	f.End = "interrupt"
	f.Evidence = []steering.RowEvidence{{Row: "operator_interrupt"}}
	for range 4097 {
		f.Traffic = append(f.Traffic, steering.Traffic{Class: "remote-failed"})
	}
	if d := decide(t, f); errorRow(d) != "operator_interrupt" || d.End != "interrupt" {
		t.Fatalf("decision=%+v", d)
	}
}

func TestTrialLogCallArrival(t *testing.T) {
	for _, evidence := range []bool{false, true} {
		l := steering.NewTrialLog()
		if l.AcceptCall() {
			t.Fatal("launch call accepted")
		}
		if err := l.PromptSent(); err != nil {
			t.Fatal(err)
		}
		if !l.AcceptCall() {
			t.Fatal("running call withheld")
		}
		if evidence {
			if err := l.ReportEvidence("request_bound"); err != nil {
				t.Fatal(err)
			}
		} else {
			if err := l.AgentEnd("result", nil); err != nil {
				t.Fatal(err)
			}
		}
		if l.AcceptCall() {
			t.Fatalf("ended trial accepted call, evidence=%v", evidence)
		}
	}
}

func TestTrialLogGuards(t *testing.T) {
	t.Run("second_prompt", func(t *testing.T) {
		l := steering.NewTrialLog()
		if err := l.PromptSent(); err != nil {
			t.Fatal(err)
		}
		if err := l.PromptSent(); err == nil || err.Error() != "prompt already marked" {
			t.Fatalf("second prompt=%v", err)
		}
	})
	t.Run("unknown_end", func(t *testing.T) {
		l := steering.NewTrialLog()
		if err := l.PromptSent(); err != nil {
			t.Fatal(err)
		}
		if err := l.AgentEnd("unknown", nil); err == nil || err.Error() != `unknown trial end "unknown"` || errors.Is(err, steering.ErrBeforePrompt) {
			t.Fatalf("unknown end=%v", err)
		}
		if s := l.Snapshot(); s.End != "" || !l.AcceptCall() {
			t.Fatalf("unknown ended trial: %+v", s)
		}
		if err := l.AgentEnd("result", nil); err != nil {
			t.Fatal(err)
		}
		if s := l.Snapshot(); s.End != "result" {
			t.Fatalf("control=%+v", s)
		}
	})
	t.Run("before_prompt", func(t *testing.T) {
		l := steering.NewTrialLog()
		if err := l.AgentEnd("result", nil); !errors.Is(err, steering.ErrBeforePrompt) {
			t.Fatalf("before prompt=%v", err)
		}
		if err := l.PromptSent(); err != nil {
			t.Fatal(err)
		}
		if err := l.AgentEnd("result", nil); err != nil {
			t.Fatal(err)
		}
		if s := l.Snapshot(); s.End != "result" {
			t.Fatalf("control=%+v", s)
		}
	})
	t.Run("running_interrupt", func(t *testing.T) {
		l := steering.NewTrialLog()
		if err := l.PromptSent(); err != nil {
			t.Fatal(err)
		}
		if err := l.ReportEvidence("operator_interrupt"); err != nil {
			t.Fatal(err)
		}
		if s := l.Snapshot(); s.End != "interrupt" || len(s.Evidence) != 1 || s.Evidence[0].AfterEnd {
			t.Fatalf("interrupt=%+v", s)
		}
	})
}

func TestLaunchUnknownBesideRelay(t *testing.T) {
	row, stop, err := steering.DecideLaunch([]string{"launch_relay"}, nil)
	if err != nil || row != "launch_relay" || stop != "" {
		t.Fatalf("control=%s %s %v", row, stop, err)
	}
	row, stop, err = steering.DecideLaunch([]string{"launch_relay", "unknown"}, nil)
	if err == nil || err.Error() != `unknown launch row "unknown"` || errors.Is(err, steering.ErrBeforePrompt) || row != "" || stop != "" {
		t.Fatalf("refusal=%s %s %v", row, stop, err)
	}
}

func TestTrialLogAcceptOpenedCall(t *testing.T) {
	rows := []string{"operator_interrupt", "claude_credential_seen", "relay_failure", "request_bound", "usage_limit", "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode", "gateway_failure", "record_bound", "api_retry", "call_mismatch", "recovered"}
	for _, row := range rows {
		t.Run(row, func(t *testing.T) {
			l := steering.NewTrialLog()
			if l.AcceptOpenedCall() {
				t.Fatal("launch call accepted")
			}
			if err := l.PromptSent(); err != nil {
				t.Fatal(err)
			}
			if !l.AcceptOpenedCall() {
				t.Fatal("running call withheld")
			}
			err := l.ReportEvidence(row)
			rejected := row == "call_mismatch" || row == "recovered"
			if (err != nil) != rejected {
				t.Fatalf("row error: %v", err)
			}
			want := row == "relay_failure" || row == "api_retry" || rejected
			if l.AcceptOpenedCall() != want {
				t.Fatalf("row %s opened acceptance=%v", row, l.AcceptOpenedCall())
			}
			if row != "relay_failure" {
				if err := l.ReportEvidence("relay_failure"); err != nil {
					t.Fatal(err)
				}
				want = row == "api_retry" || rejected
				if l.AcceptOpenedCall() != want {
					t.Fatal("late relay_failure changed stopping row")
				}
			} else {
				if err := l.ReportEvidence("claude_credential_seen"); err != nil {
					t.Fatal(err)
				}
				if !l.AcceptOpenedCall() {
					t.Fatal("later row changed relay stop")
				}
			}
			if l.AcceptCall() {
				t.Fatal("arrival allowed after end")
			}
		})
	}
	for _, end := range []string{"result", "turn_limit", "dollar_limit", "timeout", "harness_stop", "interrupt", "no_result"} {
		t.Run(end, func(t *testing.T) {
			l := steering.NewTrialLog()
			if err := l.PromptSent(); err != nil {
				t.Fatal(err)
			}
			if err := l.AgentEnd(end, nil); err != nil {
				t.Fatal(err)
			}
			if err := l.ReportEvidence("relay_failure"); err != nil {
				t.Fatal(err)
			}
			if l.AcceptOpenedCall() {
				t.Fatal("agent end allowed opened call")
			}
		})
	}
}

// The winners and their losing peers are literal entries from LS30's table.
func TestTrialRowPairOrder(t *testing.T) {
	pairs := []struct {
		want  string
		peers []string
	}{
		{"operator_interrupt", []string{"claude_credential_seen", "relay_failure", "request_bound", "usage_limit", "recovered", "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode", "call_mismatch", "gateway_failure", "record_bound"}},
		{"claude_credential_seen", []string{"relay_failure", "request_bound", "usage_limit", "recovered", "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode", "call_mismatch", "gateway_failure", "record_bound"}},
		{"relay_failure", []string{"request_bound", "usage_limit", "recovered", "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode", "call_mismatch", "gateway_failure", "record_bound"}},
		{"request_bound", []string{"usage_limit", "recovered", "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode", "call_mismatch", "gateway_failure", "record_bound"}},
		{"usage_limit", []string{"recovered", "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode", "call_mismatch", "gateway_failure", "record_bound"}},
		{"recovered", []string{"model_service", "transcript_truncated", "transcript_unclassified", "permission_mode", "call_mismatch", "gateway_failure", "record_bound"}},
		{"model_service", []string{"transcript_truncated", "transcript_unclassified", "permission_mode", "call_mismatch", "gateway_failure", "record_bound"}},
		{"transcript_truncated", []string{"transcript_unclassified", "permission_mode", "call_mismatch", "gateway_failure", "record_bound"}},
		{"transcript_unclassified", []string{"permission_mode", "call_mismatch", "gateway_failure", "record_bound"}},
		{"permission_mode", []string{"call_mismatch", "gateway_failure", "record_bound"}},
		{"call_mismatch", []string{"gateway_failure", "record_bound"}},
		{"gateway_failure", []string{"record_bound"}},
	}
	for _, pair := range pairs {
		for _, peer := range pair.peers {
			for _, reverse := range []bool{false, true} {
				for _, late := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s_%s_reverse_%t_late_%t", pair.want, peer, reverse, late), func(t *testing.T) {
						first, second := pair.want, peer
						if reverse {
							first, second = second, first
						}
						f := decisionFacts("echo_result")
						f.Evidence = []steering.RowEvidence{{Row: first}, {Row: second, AfterEnd: late}}
						d := decide(t, f)
						if errorRow(d) != pair.want || d.ErrorAfterEnd != (reverse && late) {
							t.Fatalf("evidence=%+v decision=%+v want=%s", f.Evidence, d, pair.want)
						}
					})
				}
			}
		}
	}
}
