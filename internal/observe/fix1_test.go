package observe

import (
	"reflect"
	"testing"
)

func TestHelpWrittenBytesAndCut(t *testing.T) {
	// QD2, QD5, E-32: retained emptiness never selects a different stream.
	for _, row := range []struct {
		name    string
		run     Run
		want    []string
		heading bool
	}{
		{"CutStdout", Run{StdoutSeen: 1 << 21, StdoutCut: true, Stderr: []byte("Commands:\n  err  desc"), StderrSeen: 21}, nil, false},
		{"CutStderr", Run{Stdout: []byte("Commands:\n  out  desc"), StdoutSeen: 21, StderrCut: true}, []string{"out"}, true},
		{"WrittenStdoutEmptyRetained", Run{StdoutSeen: 10, Stderr: []byte("Commands:\n  err  desc"), StderrSeen: 21}, nil, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, h := HelpCommands(row.run)
			if !reflect.DeepEqual(got, row.want) || h != row.heading {
				t.Fatal(got, h)
			}
		})
	}
}

func TestExitRacingEngineKill(t *testing.T) {
	// QO5: a sent group kill cannot replace the leader's observed normal exit.
	for _, code := range []int{0, 2} {
		a, err := OfflineAttribute(Run{End: End{Code: code, EngineKilled: true, BudgetExpired: true, RunningAtBudget: true}})
		if err != nil || a != Exited {
			t.Fatal(a, err)
		}
	}
}
