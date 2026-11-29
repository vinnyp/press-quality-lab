package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
)

func TestPR17EmptyFlags(t *testing.T) {
	// GKD8, E-59, QE4: an explicitly empty flag is read and refused, rather than treated as absent.
	t.Setenv("TMPDIR", t.TempDir())
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "subject"), []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	subject := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(subject, []byte(pipelineSubject), 0600); err != nil {
		t.Fatal(err)
	}
	old := collectionDependencies
	t.Cleanup(func() { collectionDependencies = old })
	collectionDependencies = func(commandOptions) grade.Dependencies {
		return grade.Dependencies{IDs: func() (int, int) { return 1000, 1000 }, ReadStoreRoot: func() (string, error) { t.Fatal("store read before named refusal"); return "", nil }}
	}
	for _, flag := range []string{"baseline", "retired", "accept"} {
		t.Run(flag, func(t *testing.T) {
			command := "anchor"
			cause := "named id list unreadable"
			if flag == "baseline" {
				command = "grade"
				cause = "named baseline unreadable"
			}
			var out, diagnostic bytes.Buffer
			code := run([]string{command, "--" + flag, "", subject}, bytes.NewReader(nil), &out, &diagnostic)
			if code != 2 || out.Len() != 0 || !strings.HasSuffix(diagnostic.String(), "pql: rejected: QE4: "+cause+"\n") {
				t.Fatal(code, out.String(), diagnostic.String())
			}
		})
	}
}
