package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestLiveComputationTemporaryPathCase(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "MixedCaseTemporary")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(filepath.Dir(parent), "mixedcasetemporary")
	if runtime.GOOS != "darwin" {
		// Linux still exercises a differently spelled TMPDIR through a symlink.
		if err := os.Symlink(parent, alias); err != nil {
			t.Fatal(err)
		}
	} else if _, err := os.Stat(alias); err != nil {
		t.Skip("case-sensitive macOS volume: no alternate case spelling")
	}
	t.Setenv("TMPDIR", alias)
	// Publish requires a directory as its immediate parent. Keep the alias in
	// an ancestor: on Linux Lstat(alias) describes the symlink, not its target.
	runs := filepath.Join(alias, "runs")
	if err := os.Mkdir(runs, 0700); err != nil {
		t.Fatal(err)
	}
	w, err := throwaway.Create(runs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	start, err := throwaway.ProcessStart(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Publish(throwaway.Process{PID: os.Getpid(), StartTime: start}); err != nil {
		t.Fatal(err)
	}
	child, err := w.Child()
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(child.Path(), "home")
	if err := throwaway.PrepareLiveHome(home, w); err != nil {
		t.Fatal(err)
	}
	physical, err := w.ResolveHome(home)
	if err != nil {
		t.Fatal(err)
	}
	if physical == home {
		t.Fatal("test did not exercise a different physical spelling")
	}
	s := &liveCommandSource{p: grade.Planned{Subject: plan.Object{}}, process: unconfined.Source{Workspace: w, KnownFastWithin: true}}
	run, err := s.invokeComputation(observe.Key{"computation": plan.Array{"/bin/sh", "-c", `test "$PWD" = "$HOME" && printf 17`}}, observe.Spec{HomePath: home, BudgetSeconds: 5}, observe.LiveInput{})
	if err != nil || strings.TrimSpace(string(run.Stdout)) != "17" || run.End.Code != 0 {
		t.Fatalf("computation stdout=%q end=%+v err=%v", run.Stdout, run.End, err)
	}
}
