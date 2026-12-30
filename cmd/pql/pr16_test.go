package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestPR16ConfinedSourceUnarmed(t *testing.T) {
	// QO1: the confined source with no builder stays refusing on a Darwin host.
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bin/subject"), []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "subject.json")
	if err := os.WriteFile(file, []byte(pipelineSubject), 0600); err != nil {
		t.Fatal(err)
	}
	old := collectionDependencies
	t.Cleanup(func() { collectionDependencies = old })
	var saved store.Record
	reached := false
	collectionDependencies = func(o commandOptions) grade.Dependencies {
		o.ApproveUnconfined = true
		d := old(o)
		if d.Builder != nil {
			t.Fatal("run armed the Darwin builder")
		}
		d.IDs = func() (int, int) { return 1000, 1000 }
		d.Host = func() (grade.Host, error) {
			return grade.Host{OperatingSystem: "darwin", ProductVersion: "27.2", Build: "synthetic", Architecture: "arm64"}, nil
		}
		d.Write = func(r store.Record) error { saved = r; return nil }
		d.Source = func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
			reached = true
			s, err := confine.NewSource(p, p.Host, w, p.Launcher, d.Builder)
			close := func() error { return nil }
			if err != nil {
				return s, close, err
			}
			c, err := s.Controls()
			if err != nil {
				t.Fatal(err)
			}
			if c.ConfinementApplied || c.SelfTestPassed {
				t.Fatalf("run did not reach refusing source %+v", c)
			}
			return s, close, nil
		}
		return d
	}
	var out, diagnostic bytes.Buffer
	d := collectionDependencies(commandOptions{})
	code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance"}, JSON: true}, d, &out)
	if err != nil {
		t.Fatal(err)
	}
	if code != 4 || !reached {
		t.Fatalf("run %d reached %v stderr %q", code, reached, diagnostic.String())
	}
	doc, ok := saved.JudgeInput.(strictjson.Object)
	if !ok {
		t.Fatal("no judge input")
	}
	evidence, ok := doc["evidence"].(strictjson.Array)
	if !ok || len(evidence) == 0 {
		t.Fatal("no evidence")
	}
	for _, v := range evidence {
		e, ok := v.(strictjson.Object)
		if !ok {
			t.Fatalf("evidence is %T", v)
		}
		observed, ok := e["observed"].(strictjson.Object)
		if !ok {
			t.Fatal(e)
		}
		want := "harness_fault"
		if observed["probe"] == "planted_secret" {
			want = "input_missing"
		}
		if e["outcome"] != "not_observed" || e["reason"] != want {
			t.Fatalf("wrong refusal %v", e)
		}
	}
}
