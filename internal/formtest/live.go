package formtest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

// BuildLive builds exactly one synthetic live form after checking its sources.
// known_good uses no tag; every other form uses netform_<form>.
func BuildLive(t testing.TB, form string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate live forms")
	}
	return buildLive(t, filepath.Join(filepath.Dir(file), "../.."), form)
}
func buildLive(t testing.TB, root, form string) string {
	t.Helper()
	var manifest map[string]string
	if err := json.Unmarshal(read(t, filepath.Join(root, "docs/specs/conformance-collection-1.2/subjects/live-forms.json")), &manifest); err != nil {
		t.Fatal(err)
	}
	want, ok := manifest[form]
	if !ok {
		t.Fatalf("unknown live form %q", form)
	}
	tag := ""
	if form != "known_good" {
		tag = "netform_" + form
	}
	var info struct{ GoFiles []string }
	if err := json.Unmarshal(suitebuild.List(t, root, nil, "-tags", tag, "-json", "./testdata/live-subject"), &info); err != nil {
		t.Fatal(err)
	}
	if len(info.GoFiles) == 0 {
		t.Fatal("no live form source")
	}
	if err := checkLiveDigest(filepath.Join(root, "testdata/live-subject"), info.GoFiles, want); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "live-subject")
	suitebuild.Build(t, "testdata/live-subject", tag, binary)
	return binary
}
func checkLiveDigest(source string, files []string, want string) error {
	files = slices.Clone(files)
	slices.Sort(files)
	entries := make([][3]string, 0, len(files))
	for _, name := range files {
		b, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			return err
		}
		entries = append(entries, [3]string{name, "file", hash(b)})
	}
	b, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	if hash(b) != want {
		return fmt.Errorf("live form source digest differs from manifest")
	}
	return nil
}
