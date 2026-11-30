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
