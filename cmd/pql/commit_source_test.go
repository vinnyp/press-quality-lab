package main

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestReleasedCommitThroughRun(t *testing.T) {
	// QR4: production wiring passes the build information's commit through Run.
	d := collectionDependencies(commandOptions{ApproveUnconfined: true, Verifier: "real"})
	if d.BinaryCommit == nil {
		t.Fatal("released commit wiring missing")
	}
	want := "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		want = standing.BinaryCommit(*info)
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(filepath.Join(dir, "bin/subject"), []byte("synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	subject := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(subject, []byte(pipelineSubject), 0600); err != nil {
		t.Fatal(err)
	}
	d.IDs = func() (int, int) { return 1000, 1000 }
	d.Host = func() (grade.Host, error) {
		return grade.Host{System: grade.System{Kind: "other", BinaryCommit: "host_commit"}}, nil
	}
	d.Source = func(grade.Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		return refusingCLI(t), nil, nil
	}
	d.Workspace = func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(dir, "workspaces")) }
	d.ReadStoreRoot = func() (string, error) { return filepath.Join(dir, "absent"), nil }
	d.Write = func(store.Record) error { return nil }
	var result grade.Result
	d.Result = &result
	code, err := grade.Run(grade.Options{SubjectFile: subject, Scope: []string{"conformance"}}, d, io.Discard)
	if err != nil || code == 70 || result.Standing.BinaryCommit != want {
		t.Fatalf("%d %v commit %q want %q", code, err, result.Standing.BinaryCommit, want)
	}
}
func TestNamedListFailureBeforeSubject(t *testing.T) {
	// QR6: an unparseable named list stops before even allocating a workspace.
	d := collectionDependencies(commandOptions{Verifier: "real"})
	d.IDs = func() (int, int) { return 1000, 1000 }
	d.Standing = func() (func(grade.Host, observe.Controls) grade.Standing, error) {
		return nil, errors.New("invalid named list")
	}
	d.Workspace = func() (*throwaway.Workspace, error) { t.Fatal("workspace before named list"); return nil, nil }
	code, err := grade.Run(grade.Options{SubjectFile: filepath.Join(t.TempDir(), "absent")}, d, io.Discard)
	var e *grade.Error
	if code != 70 || !errors.As(err, &e) || e.Rule != "QR6" || e.Cause != "invalid named list" {
		t.Fatalf("%d %v", code, err)
	}
}
