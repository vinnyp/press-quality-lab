package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestU19gDeletedReplayBaseline(t *testing.T) {
	for _, form := range []string{"directory", "digest", "grade_id", "dry_run"} {
		t.Run(form, func(t *testing.T) {
			set, digest, parent, root := deletionFixture(t, true)
			directory := set
			selection := store.Removal{}
			switch form {
			case "digest":
				directory = ""
				selection.Digest = digest
			case "grade_id":
				directory = ""
				selection.GradeID = deletionGrade
				selection.WithLive = true
			case "dry_run":
				selection.DryRun = true
			}
			if _, err := deleteRecording(root, parent, directory, selection, io.Discard); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS("../../testdata/live-subject/assets")); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "bin/subject"), []byte("synthetic"), 0600); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(kitpath.Resolve(".", kitpath.Current) + "/cases/case-190/subject.json")
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "subject.json")
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			raw, err = os.ReadFile(kitpath.Resolve(".", kitpath.Current) + "/examples/baseline-01.json")
			if err != nil {
				t.Fatal(err)
			}
			baseline, rule := store.ParseBaseline(raw)
			if rule != "" {
				t.Fatal(rule)
			}
			canonical, err := filepath.EvalSymlinks(path)
			if err != nil {
				t.Fatal(err)
			}
			baseline["subject_file_path"], baseline["lane"] = canonical, "replay/"+digest
			baseline["baseline"] = strictjson.Object{"entries": strictjson.Array{}}
			baseline["preimages"], baseline["live_preimages"], baseline["standings"] = strictjson.Object{}, strictjson.Object{}, strictjson.Object{}
			named := filepath.Join(dir, "baseline.json")
			if err := os.WriteFile(named, strictjson.Write(baseline), 0600); err != nil {
				t.Fatal(err)
			}
			d := grade.Dependencies{IDs: func() (int, int) { return 1000, 1000 }, Stderr: io.Discard,
				Workspace: func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(dir, "work")) },
				ReadReplay: func(string, string, string) (*grade.ReplaySet, error) {
					return &grade.ReplaySet{Digest: strings.Repeat("f", 64)}, nil
				},
				ReplaySetRemoved: func(value string) (bool, error) { return replaySetRemovedAt(parent, value) },
			}
			code, err := grade.Run(grade.Options{Mode: plan.ReplayMode, SubjectFile: path, Scope: []string{"conformance"}, ReplayFrom: "another_set", Baseline: named, BaselineSet: true}, d, io.Discard)
			wantRule, wantCause := "QL25", "baseline_set_gone"
			if form == "grade_id" || form == "dry_run" {
				wantRule, wantCause = "QL4", "baseline_other_set"
			}
			var refusal *grade.Error
			if code != 2 || !errors.As(err, &refusal) || refusal.Rule != wantRule || refusal.Cause != wantCause {
				t.Fatalf("got %d %v want %s %s", code, err, wantRule, wantCause)
			}
		})
	}
}
