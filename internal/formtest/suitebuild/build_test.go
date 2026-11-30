package suitebuild

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/macho"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBuildProvenance(t *testing.T) {
	t.Setenv("GOOS", "linux")
	t.Setenv("GOARCH", "amd64")
	t.Setenv("GOAMD64", "v2")
	t.Setenv("CGO_ENABLED", "0")
	t.Setenv("PQL_SUITE_PROVENANCE_DIR", "")
	dir := t.TempDir()
	binary := filepath.Join(dir, "program")
	Build(t, "cmd/pql/testdata/clean", "", binary)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "program" {
		t.Fatalf("unexpected files: %v", entries)
	}
	provenance := filepath.Join(dir, "provenance")
	t.Setenv("PQL_SUITE_PROVENANCE_DIR", provenance)
	Build(t, "cmd/pql/testdata/clean", "scripted", binary)
	b, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(provenance, fmt.Sprintf("%x", sha256.Sum256(b))) + ".json"
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(expected, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("provenance differs: %s", data)
	}
	settings := map[string]string{}
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	for key, want := range map[string]string{"GOOS": "linux", "GOARCH": "amd64", "GOAMD64": "v2", "CGO_ENABLED": "0", "-tags": "scripted"} {
		if settings[key] != want {
			t.Fatalf("inherited setting %s=%q want %q", key, settings[key], want)
		}
	}
	if got["GoVersion"] == nil || got["Settings"] == nil {
		t.Fatal("missing build information")
	}
	entries, err = os.ReadDir(provenance)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries=%v err=%v", entries, err)
	}
}

func TestBuildPackageBoundary(t *testing.T) {
	root, err := repository()
	if err != nil {
		t.Fatal(err)
	}
	// The accepted twin is a real package directory. Outside, missing and file
	// inputs must fail specifically at package validation, before invoking Go.
	if _, err := packagePath(root, "cmd/pql/testdata/clean"); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ name, path, want string }{
		{"Outside", t.TempDir(), "package directory outside repository"},
		{"Missing", filepath.Join(root, "internal/suitebuild/no-such-package"), "package directory:"},
		{"File", filepath.Join(root, "cmd/pql/testdata/clean/main.go"), "package directory is not a directory"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := packagePath(root, row.path)
			if err == nil || !strings.HasPrefix(err.Error(), row.want) {
				t.Fatalf("got %v want %s", err, row.want)
			}
		})
	}
	link := filepath.Join(t.TempDir(), "outside")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	if _, err := packagePath(root, link); err == nil || err.Error() != "package directory outside repository" {
		t.Fatalf("symlink: %v", err)
	}
}

func TestAllowanceProbeReleaseBoundary(t *testing.T) {
	t.Setenv("GOOS", "darwin")
	t.Setenv("GOARCH", "arm64")
	t.Setenv("CGO_ENABLED", "0")
	for _, tags := range []string{"necessity_test", "", "scripted"} {
		t.Run(tags, func(t *testing.T) {
			binary := filepath.Join(t.TempDir(), "pql")
			Build(t, "cmd/pql", tags, binary)
			f, err := macho.Open(binary)
			if err != nil {
				t.Fatal(err)
			}
			if f.Symtab == nil || len(f.Symtab.Syms) == 0 {
				t.Fatal("missing symbol table")
			}
			main, probe := false, false
			for _, symbol := range f.Symtab.Syms {
				main = main || symbol.Name == "main.main"
				probe = probe || strings.Contains(symbol.Name, "confine.u16Allowance")
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			if !main {
				t.Fatal("main symbol missing")
			}
			if probe != (tags == "necessity_test") {
				t.Fatalf("tags=%q allowance probe=%t", tags, probe)
			}
			b, err := os.ReadFile(binary)
			if err != nil {
				t.Fatal(err)
			}
			if tags != "necessity_test" && bytes.Contains(b, []byte("u16_allowance")) {
				t.Fatal("release contains allowance dispatcher")
			}
		})
	}
}

func TestCompileTestAndEvents(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module synthetic.invalid/suite\n\ngo 1.27.4\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "pkg"), 0700); err != nil {
		t.Fatal(err)
	}
	const source = `package pkg
import "testing"
func TestControl(t *testing.T) {}
func TestSkipped(t *testing.T) {t.Run("Child",func(t *testing.T){t.Skip("synthetic")})}
`
	if err := os.WriteFile(filepath.Join(root, "pkg/control_test.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "pkg.test")
	env := append(os.Environ(), "GOTOOLCHAIN=local", "GOENV=off", "GOWORK=off", "GOPROXY=off", "GOFLAGS=-mod=readonly -buildvcs=true", "CGO_ENABLED=0")
	if err := CompileTest(root, "pkg", "", binary, env); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ name, event string }{{"TestControl", `"Action":"pass","Package":"pkg","Test":"TestControl"`}, {"TestSkipped", `"Action":"skip","Package":"pkg","Test":"TestSkipped/Child"`}, {"TestMissing", `"Action":"pass","Package":"pkg"`}} {
		t.Run(row.name, func(t *testing.T) {
			data, err := TestJSON(root, binary, "pkg", row.name, env)
			if err != nil || !bytes.Contains(data, []byte(row.event)) {
				t.Fatalf("events=%s err=%v", data, err)
			}
		})
	}
}

func TestSuiteScaleReleaseBoundary(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "pql")
	Build(t, "cmd/pql", "", binary)
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("invocation budget required")) {
		t.Fatal("release lacks invocation path")
	}
	if bytes.Contains(data, []byte("PQL_SUITE_SCALE")) {
		t.Fatal("release reads suite scale")
	}
	root, err := repository()
	if err != nil {
		t.Fatal(err)
	}
	// Inspect the release dependency closure rather than unrelated runner sources.
	list := List(t, root, nil, "-deps", "-json", "./cmd/pql")
	decoder := json.NewDecoder(bytes.NewReader(list))
	for decoder.More() {
		var pkg struct {
			Dir     string
			GoFiles []string
		}
		if err := decoder.Decode(&pkg); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(pkg.Dir, root+string(filepath.Separator)) {
			continue
		}
		for _, name := range pkg.GoFiles {
			source, err := os.ReadFile(filepath.Join(pkg.Dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(source, []byte("PQL_SUITE_SCALE")) {
				t.Fatalf("release source reads suite scale: %s", name)
			}
		}
	}
	testBinary := filepath.Join(t.TempDir(), "confine.test")
	env := append(os.Environ(), "PQL_SUITE_SCALE=4")
	if err := CompileTest(root, "internal/confine", "", testBinary, env); err != nil {
		t.Fatal(err)
	}
	good, err := TestJSON(root, testBinary, "confine", "TestBudgetScale", env)
	if err != nil || !bytes.Contains(good, []byte(`"Action":"pass","Package":"confine","Test":"TestBudgetScale"`)) {
		t.Fatalf("positive control: %s %v", good, err)
	}
	env = append(os.Environ(), "PQL_SUITE_SCALE=invalid")
	bad, err := TestJSON(root, testBinary, "confine", "TestBudgetScale", env)
	if err == nil || !bytes.Contains(bad, []byte("suite budget: invalid scale")) || bytes.Contains(bad, []byte(`"Action":"run","Package":"confine","Test":"TestBudgetScale"`)) {
		t.Fatalf("invalid scale did not fail TestMain: %s %v", bad, err)
	}
}
