package suitebuild

import (
	"bytes"
	"debug/buildinfo"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// QR10: this test checks the clause's behavior.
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

func TestCompileTestAndEnvironment(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module synthetic.invalid/suite\n\ngo 1.27.4\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "pkg"), 0700); err != nil {
		t.Fatal(err)
	}
	const source = `package pkg
import ("testing";"os";"encoding/json";"sort";"reflect")
func TestControl(t *testing.T) {
 data,err:=os.ReadFile("environment.json");if err!=nil{t.Fatal(err)}
 var want []string;if err:=json.Unmarshal(data,&want);err!=nil{t.Fatal(err)}
 got:=os.Environ();sort.Strings(got);if !reflect.DeepEqual(got,want){t.Fatal("child environment differs")}
}
`
	if err := os.WriteFile(filepath.Join(root, "pkg/control_test.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "pkg.test")
	env := pinnedEnv("GOTOOLCHAIN=local", "GOENV=off", "GOWORK=off", "GOPROXY=off", "GOFLAGS=-mod=readonly -buildvcs=true", "CGO_ENABLED=0", "PLANTED=synthetic")
	expected := append([]string(nil), env...)
	sort.Strings(expected)
	data, err := json.Marshal(expected)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pkg/environment.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := CompileTest(root, "pkg", "", binary, env); err != nil {
		t.Fatal(err)
	}
	output, err := runProgram(filepath.Join(root, "pkg"), env, binary, "-test.run", "^TestControl$", "-test.v")
	if err != nil || !bytes.Contains(output, []byte("--- PASS: TestControl")) {
		t.Fatalf("output=%s err=%v", output, err)
	}
}

func pinnedEnv(pins ...string) []string {
	keys := make(map[string]bool, len(pins))
	for _, pin := range pins {
		key, _, _ := strings.Cut(pin, "=")
		keys[key] = true
	}
	var env []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if !keys[key] {
			env = append(env, entry)
		}
	}
	return append(env, pins...)
}

func TestCheckScale(t *testing.T) {
	original, set := os.LookupEnv("PQL_SUITE_SCALE")
	t.Cleanup(func() {
		if set {
			if err := os.Setenv("PQL_SUITE_SCALE", original); err != nil {
				t.Error(err)
			}
		} else {
			if err := os.Unsetenv("PQL_SUITE_SCALE"); err != nil {
				t.Error(err)
			}
		}
	})
	if err := os.Unsetenv("PQL_SUITE_SCALE"); err != nil {
		t.Fatal(err)
	}
	if err := CheckScale(); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		raw   string
		valid bool
	}{{"1", true}, {"2", true}, {"4", true}, {"", false}, {"invalid", false}, {"3", false}, {"0", false}} {
		t.Run("Scale_"+map[string]string{"": "Empty"}[row.raw]+strings.ReplaceAll(row.raw, "-", "Negative"), func(t *testing.T) {
			t.Setenv("PQL_SUITE_SCALE", row.raw)
			err := CheckScale()
			if row.valid {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || err.Error() != "suite budget: invalid scale" {
				t.Fatalf("got=%v", err)
			}
		})
	}
}

func TestDedupEnv(t *testing.T) {
	for _, row := range []struct {
		name        string
		input, want []string
	}{
		{"Order", []string{"A=1", "B=2", "A=3", "C=4"}, []string{"B=2", "A=3", "C=4"}},
		{"EqualsValue", []string{"A=1=2"}, []string{"A=1=2"}},
		{"EmptyValue", []string{"A=1", "A="}, []string{"A="}},
		{"LeadingEquals", []string{"=C:=1", "=C:=2", "=foo"}, []string{"=C:=2", "=foo"}},
		{"EmptyKey", []string{"=foo", "=bar"}, []string{"=bar"}},
		{"Bare", []string{"bare", "bare"}, []string{"bare", "bare"}},
		{"EmptyEntry", []string{"", "A=1", ""}, []string{"A=1"}},
		{"Empty", []string{}, []string{}},
		{"OnlyEmpty", []string{""}, []string{}},
	} {
		t.Run(row.name, func(t *testing.T) {
			original := append([]string{}, row.input...)
			got := dedupEnv(row.input)
			if !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %#v want %#v", got, row.want)
			}
			if !reflect.DeepEqual(row.input, original) {
				t.Fatalf("input changed: %#v", row.input)
			}
		})
	}
}

func TestRunProgramEnvironment(t *testing.T) {
	env := append(pinnedEnv("GOOS=plan9", "GOARCH=amd64", "GOFLAGS="), "GOOS=linux", "GOARCH=arm64")
	data, err := runProgram(".", env, "go", "env", "GOOS", "GOARCH")
	if err != nil || string(data) != "linux\narm64\n" {
		t.Fatalf("output %q error %v", data, err)
	}
}

func TestSteeringCorpusBuildBoundary(t *testing.T) {
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	dir := t.TempDir()
	positive := filepath.Join(dir, "corpus")
	if err := buildSteeringCorpus(t.TempDir(), positive); err != nil {
		t.Fatal(err)
	}
	info, err := buildinfo.ReadFile(positive)
	if err != nil {
		t.Fatal(err)
	}
	if info.Path != "github.com/vinnyp/press-quality-lab/cmd/pql" {
		t.Fatal("corpus build produced the wrong program", info.Path)
	}
}

// KTD11: the overlay adds one runner-owned file and leaves the package on disk alone.
func TestBuildWithFile(t *testing.T) {
	extra := filepath.Join(t.TempDir(), "extra.go")
	if err := os.WriteFile(extra, []byte("package main\n\nfunc init() { println(\"overlay-marker-4f1c\") }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := repository()
	if err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(t.TempDir(), "plain")
	Build(t, "cmd/pql/testdata/clean", "", plain)
	overlaid := filepath.Join(t.TempDir(), "overlaid")
	BuildWithFile(t, "cmd/pql/testdata/clean", "", overlaid, extra)
	marker := []byte("overlay-marker-4f1c")
	for name, want := range map[string]bool{plain: false, overlaid: true} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, marker) != want {
			t.Fatalf("%s: marker present = %v, want %v", filepath.Base(name), !want, want)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "cmd/pql/testdata/clean", OverlayName)); !os.IsNotExist(err) {
		t.Fatalf("the overlay file reached the package directory: %v", err)
	}
}

func TestBuildWithFileRefusals(t *testing.T) {
	extra := filepath.Join(t.TempDir(), "extra.go")
	if err := os.WriteFile(extra, []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Run("name_taken", func(t *testing.T) {

		root := t.TempDir()
		pkg := filepath.Join(root, "p")
		if err := os.MkdirAll(pkg, 0700); err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{"go.mod": "module example.test/x\n\ngo 1.27\n", "p/main.go": "package main\n\nfunc main() {}\n", "p/" + OverlayName: "package main\n"} {
			if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
		err := buildWithFile(root, "p", "", filepath.Join(t.TempDir(), "out"), extra)
		if err == nil || !strings.Contains(err.Error(), "already has") {
			t.Fatalf("name taken: %v", err)
		}
	})
}
