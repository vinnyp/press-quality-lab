package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestPR16RunUnarmed(t *testing.T) {
	// KTD19, QR1, QO1: run with a Darwin host still supplies no real builder.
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
		source := d.Source
		d.Source = func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
			reached = true
			s, close, err := source(p, w)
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
	code := run([]string{"grade", "--json", file}, bytes.NewReader(nil), &out, &diagnostic)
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
