package formtest

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildLiveForms(t *testing.T) {
	var manifest map[string]string
	if err := json.Unmarshal(read(t, kitpath.Resolve(".", kitpath.Certified)+"/subjects/live-forms.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest) != 131 {
		t.Fatalf("form count %d", len(manifest))
	}
	run := formRunner(t, 131)
	for form := range manifest {
		run(form, true, func(t *testing.T) {
			binary := BuildLive(t, form)
			info, err := os.Stat(binary)
			if err != nil || info.Size() == 0 {
				t.Fatalf("build %v", err)
			}
		})
	}
}
func TestLiveDigestChangedByte(t *testing.T) {
	// Positive control and one-byte mutation exercise the very guard BuildLive calls.
	dir := t.TempDir()
	path := filepath.Join(dir, "netform_probe.go")
	original := []byte("package main\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	entries, err := json.Marshal([][3]string{{"netform_probe.go", "file", hash(original)}})
	if err != nil {
		t.Fatal(err)
	}
	want := hash(entries)
	if err := checkLiveDigest(dir, []string{"netform_probe.go"}, want); err != nil {
		t.Fatal(err)
	}
	original[0] = 'P'
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkLiveDigest(dir, []string{"netform_probe.go"}, want); err == nil || !strings.Contains(err.Error(), "source digest differs") {
		t.Fatalf("changed byte: %v", err)
	}
}

func TestBuildLiveChangedSource(t *testing.T) {
	testBuildLiveChangedSource(t, "TestBuildLiveChangedSource", "")
}

// KTD11: the overlay helper still checks the sealed sources' digest.
func TestBuildLiveWithFileChangedSource(t *testing.T) {
	extra := filepath.Join(t.TempDir(), "extra.go")
	if err := os.WriteFile(extra, []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	testBuildLiveChangedSource(t, "TestBuildLiveWithFileChangedSource", extra)
}

func testBuildLiveChangedSource(t *testing.T, test, extra string) {
	if root := os.Getenv("PQL_LIVE_CHANGED_ROOT"); root != "" {
		if extra := os.Getenv("PQL_LIVE_CHANGED_EXTRA"); extra != "" {
			buildLiveWith(t, root, liveManifestPath, "misread_field", extra)
		} else {
			buildLive(t, root, "misread_field")
		}
		return
	}
	root := t.TempDir()
	entries, err := os.ReadDir("../../testdata/live-subject")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"go.mod", kitpath.Certified + "/subjects/live-forms.json"}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".go") {
			names = append(names, "testdata/live-subject/"+entry.Name())
		}
	}
	for _, name := range names {
		b := read(t, filepath.Join("../..", name))
		if name == "testdata/live-subject/netform_misread_field.go" {
			b = []byte(strings.Replace(string(b), `v["name"]`, `v["nAme"]`, 1))
		}
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+test+"$")
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "PQL_LIVE_CHANGED_ROOT=") && !strings.HasPrefix(entry, "PQL_LIVE_CHANGED_EXTRA=") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Env = append(cmd.Env, "PQL_LIVE_CHANGED_ROOT="+root, "PQL_LIVE_CHANGED_EXTRA="+extra)
	b, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(b), "live form source digest differs from manifest") {
		t.Fatalf("changed source: %v %s", err, b)
	}
}
