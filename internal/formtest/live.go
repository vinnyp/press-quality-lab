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
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

var liveManifestPath = kitpath.Certified + "/subjects/live-forms.json"

// BuildLive builds exactly one sealed synthetic live form after checking its
// sources against the sealed form manifest.
// known_good uses no tag; every other form uses netform_<form>.
func BuildLive(t testing.TB, form string) string {
	t.Helper()
	return BuildLiveFromManifest(t, liveManifestPath, form)
}

// BuildLiveFromManifest builds one synthetic live form after checking its
// sources against the form manifest at manifestPath, relative to the
// repository root.
func BuildLiveFromManifest(t testing.TB, manifestPath, form string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate live forms")
	}
	return buildLiveFromManifest(t, filepath.Join(filepath.Dir(file), "../.."), manifestPath, form)
}
func buildLive(t testing.TB, root, form string) string {
	t.Helper()
	return buildLiveFromManifest(t, root, liveManifestPath, form)
}

// BuildLiveFromManifestWithFile is BuildLiveFromManifest with one runner-owned
// source file added to the build through Go's overlay. The digest check reads
// the sealed sources alone, exactly as for BuildLiveFromManifest.
func BuildLiveFromManifestWithFile(t testing.TB, manifestPath, form, extra string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate live forms")
	}
	return buildLiveWith(t, filepath.Join(filepath.Dir(file), "../.."), manifestPath, form, extra)
}
func buildLiveFromManifest(t testing.TB, root, manifestPath, form string) string {
	t.Helper()
	return buildLiveWith(t, root, manifestPath, form, "")
}
func buildLiveWith(t testing.TB, root, manifestPath, form, extra string) string {
	t.Helper()
	var manifest map[string]string
	if err := json.Unmarshal(read(t, filepath.Join(root, manifestPath)), &manifest); err != nil {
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
	if extra == "" {
		suitebuild.Build(t, "testdata/live-subject", tag, binary)
	} else {
		suitebuild.BuildWithFile(t, "testdata/live-subject", tag, binary, extra)
	}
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
