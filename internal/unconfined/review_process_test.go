package unconfined

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestEscapedStreamHelper(t *testing.T) {
	switch os.Getenv("SYNTH_ESCAPED_PIPE") {
	case "hold":
		time.Sleep(400 * time.Millisecond)
		os.Exit(0)
	case "leader":
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		child, err := os.StartProcess(executable, []string{executable, "-test.run=TestEscapedStreamHelper"}, &os.ProcAttr{Env: []string{"SYNTH_ESCAPED_PIPE=hold"}, Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}, Sys: &syscall.SysProcAttr{Setsid: true}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Fprintln(os.Stdout, child.Pid); err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Fprint(os.Stderr, "err"); err != nil {
			t.Fatal(err)
		}
		if err := child.Release(); err != nil {
			t.Fatal(err)
		}
		os.Exit(0)
	}
}

func TestStreamCutAfterExit(t *testing.T) {
	w := workspace(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c, err := w.StageLive(executable, true, filepath.Dir(executable))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	s := Source{Workspace: w}
	got, err := s.Observe(Invocation{Copy: c, Args: []string{"-test.run=TestEscapedStreamHelper"}, Settings: Settings{Home: home, Declared: map[string]string{"SYNTH_ESCAPED_PIPE": "leader"}}, Budget: Budget{Duration: 5 * time.Second}})
	pid, parseErr := strconv.Atoi(strings.TrimSpace(string(got.Stdout)))
	if parseErr != nil {
		t.Fatalf("child pid %q: %v", got.Stdout, parseErr)
	}
	// The escaped helper is bounded and must finish before this test returns.
	deadline := time.Now().Add(3 * time.Second)
	for {
		ended, pollErr := throwaway.GroupEnded(pid)
		if pollErr != nil {
			t.Fatal(pollErr)
		}
		if ended {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("bounded escaped helper did not end")
		}
		time.Sleep(time.Millisecond)
	}
	if err != nil || got.ExitCode != 0 || !got.StdoutCut || !got.StderrCut || string(got.Stderr) != "err" || got.EngineKilled || got.Timing.OverBudget || got.Timing.AtCeiling {
		t.Fatalf("cut after exit %+v %v", got, err)
	}
}
