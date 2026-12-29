package confine_test

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gateSubject(t *testing.T) (string, string) {
	t.Helper()
	const kit = "../../" + kitpath.Collection10
	root := t.TempDir()
	for _, dir := range []string{"seed", "computations"} {
		if err := os.CopyFS(filepath.Join(root, dir), os.DirFS(filepath.Join(kit, "subjects/known-good", dir))); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(kit, "cases/case-069/subject.json"))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "subject.json")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "started")
	source := "#!/bin/sh\nprintf sentinel > '" + strings.ReplaceAll(marker, "'", "'\\''") + "'\n"
	if err := os.WriteFile(filepath.Join(root, "bin/subject"), []byte(source), 0700); err != nil {
		t.Fatal(err)
	}
	return file, marker
}
