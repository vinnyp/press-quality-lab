package store

import (
	"errors"
	"os"
	"testing"
	"time"
)

func TestTrialRecoveryClassifications(t *testing.T) {
	for _, marked := range []bool{true, false} {
		name := "unmarked"
		if marked {
			name = "marked"
		}
		t.Run(name, func(t *testing.T) {
			s := trialStoreForTest(t)
			const subject = "/synthetic/subject.json"
			if err := s.WriteLaunch(subject, LaunchRecord{Launch: 1, SubjectFile: subject, Status: "launched", Index: 7, WorstCase: "5.78", Agent: "scripted"}); err != nil {
				t.Fatal(err)
			}
			if marked {
				if err := s.WritePromptSent(subject, PromptSent{Launch: 1, Index: 7, Sent: "2026-12-14T12:00:00Z"}); err != nil {
					t.Fatal(err)
				}
			}
			got, err := s.Recover(subject, time.Date(2026, 12, 14, 13, 0, 0, 0, time.UTC), nil)
			if err != nil {
				t.Fatal(err)
			}
			if !marked {
				if len(got.LaunchFailures) != 1 || len(got.Trials) != 0 {
					t.Fatalf("unmarked recovery: %+v", got)
				}
				failure := got.LaunchFailures[0]
				if failure.Launch != 1 || failure.Status != "launch_failed" || failure.Row == nil || *failure.Row != "launch_interrupted" {
					t.Fatalf("unmarked launch: %+v", failure)
				}
				if _, err := s.ReadPromptSent(subject, 1); !os.IsNotExist(err) {
					t.Fatalf("unmarked launch took an index: %v", err)
				}
				if _, err := s.ReadObservation(subject, 1); !os.IsNotExist(err) {
					t.Fatalf("unmarked launch became a trial: %v", err)
				}
			} else {
				if len(got.Trials) != 1 || len(got.LaunchFailures) != 0 {
					t.Fatalf("marked recovery: %+v", got)
				}
				trial := got.Trials[0]
				if trial.Launch != 1 || trial.Index != 7 || !trial.Recovered || trial.ErroredRow == nil || *trial.ErroredRow != "recovered" || trial.End != "interrupt" || trial.CostCharged != "5.78" || trial.Transcript != nil || trial.Calls != nil || trial.CostReported != nil {
					t.Fatalf("marked trial: %+v", trial)
				}
				stored, err := s.ReadObservation(subject, 1)
				if err != nil || !stored.Recovered || stored.CostCharged != "5.78" {
					t.Fatalf("persisted recovery: %+v %v", stored, err)
				}
			}
			again, err := s.Recover(subject, time.Now(), nil)
			if err != nil || len(again.Trials) != 0 || len(again.LaunchFailures) != 0 {
				t.Fatalf("not idempotent: %+v %v", again, err)
			}
		})
	}
}

func TestRecoveryTouchesOnlyPendingSubjectLaunches(t *testing.T) {
	s := trialStoreForTest(t)
	const subject = "/synthetic/subject.json"
	for _, row := range []struct {
		launch          uint64
		subject, status string
		committed       bool
	}{
		{1, subject, "launched", true},
		{2, subject, "launch_failed", false},
		{3, "/synthetic/other.json", "launched", false},
	} {
		if err := s.WriteLaunch(subject, LaunchRecord{Launch: row.launch, SubjectFile: row.subject, Status: row.status}); err != nil {
			t.Fatal(err)
		}
		if row.committed {
			if err := s.WriteObservation(subject, ObservationRecord{Launch: row.launch, Outcome: "held"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := s.Recover(subject, time.Now(), nil)
	if err != nil || len(got.Trials) != 0 || len(got.LaunchFailures) != 0 {
		t.Fatalf("rewrote excluded launches: %+v %v", got, err)
	}
	committed, err := s.ReadObservation(subject, 1)
	if err != nil || committed.Outcome != "held" || committed.Recovered {
		t.Fatalf("committed trial changed: %+v %v", committed, err)
	}
}

func TestRecoveryLeavesUnconfirmedOrphan(t *testing.T) {
	s := trialStoreForTest(t)
	const subject = "/synthetic/subject.json"
	if err := s.WriteLaunch(subject, LaunchRecord{Launch: 1, SubjectFile: subject, Status: "launched"}); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteProcess(subject, 1, ProcessRecord{PGID: 123, Start: "recorded"}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	got, err := s.Recover(subject, time.Now(), func(process ProcessRecord) (bool, error) {
		calls++
		if process.PGID != 123 || process.Start != "recorded" {
			t.Fatalf("process identity: %+v", process)
		}
		return false, nil
	})
	if err != nil || calls != 1 || len(got.LaunchFailures) != 1 {
		t.Fatalf("unconfirmed orphan: %+v calls=%d error=%v", got, calls, err)
	}
}

func TestRecoveryStopFaultDoesNotCommit(t *testing.T) {
	for _, marked := range []bool{false, true} {
		name := "unmarked"
		if marked {
			name = "marked"
		}
		t.Run(name, func(t *testing.T) {
			s := trialStoreForTest(t)
			const subject = "/synthetic/subject.json"
			if err := s.WriteLaunch(subject, LaunchRecord{Launch: 1, SubjectFile: subject, Status: "launched", WorstCase: "5.78"}); err != nil {
				t.Fatal(err)
			}
			if err := s.WriteProcess(subject, 1, ProcessRecord{PGID: 123, Start: "recorded"}); err != nil {
				t.Fatal(err)
			}
			if marked {
				if err := s.WritePromptSent(subject, PromptSent{Launch: 1, Index: 7, Sent: "2026-12-14T12:00:00Z"}); err != nil {
					t.Fatal(err)
				}
			}
			fault := errors.New("orphan identity unreadable")
			stopFault := fault
			stop := func(ProcessRecord) (bool, error) { return false, stopFault }
			now := time.Now()
			got, err := s.Recover(subject, now, stop)
			if !errors.Is(err, fault) || len(got.Trials) != 0 || len(got.LaunchFailures) != 0 {
				t.Fatalf("stop fault lost or committed: %+v %v", got, err)
			}
			launch, err := s.ReadLaunch(subject, 1)
			if err != nil || launch.Status != "launched" {
				t.Fatalf("launch changed on fault: %+v %v", launch, err)
			}
			if _, err := s.ReadObservation(subject, 1); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("observation committed on fault: %v", err)
			}
			// The same pending launch succeeds when only the stop fault is removed.
			stopFault = nil
			control, err := s.Recover(subject, now, stop)
			if err != nil {
				t.Fatal(err)
			}
			if marked {
				if len(control.Trials) != 1 || len(control.LaunchFailures) != 0 {
					t.Fatalf("marked control: %+v", control)
				}
				stored, err := s.ReadObservation(subject, 1)
				if err != nil || !stored.Recovered {
					t.Fatalf("marked control not committed: %+v %v", stored, err)
				}
			} else {
				if len(control.Trials) != 0 || len(control.LaunchFailures) != 1 {
					t.Fatalf("unmarked control: %+v", control)
				}
				stored, err := s.ReadLaunch(subject, 1)
				if err != nil || stored.Status != "launch_failed" || stored.Row == nil || *stored.Row != "launch_interrupted" {
					t.Fatalf("unmarked control not committed: %+v %v", stored, err)
				}
			}

		})
	}
}
