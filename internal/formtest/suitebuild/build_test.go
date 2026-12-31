package suitebuild

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/macho"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// QR10: this test checks the clause's behavior.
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
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	root, err := repository()
	if err != nil {
		t.Fatal(err)
	}
	BuildAt(t, root, "cmd/pql/testdata/clean", "scripted", binary, os.Environ())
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
	env := pinnedEnv("GOTOOLCHAIN=local", "GOENV=off", "GOWORK=off", "GOPROXY=off", "GOFLAGS=-mod=readonly -buildvcs=true", "CGO_ENABLED=0", "PQL_SUITE_PROVENANCE_DIR=", "PLANTED=synthetic")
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

// QR9: this test checks the clause's behavior.
func TestSuiteScaleReleaseBoundary(t *testing.T) {
	t.Run("DarwinRelease", func(t *testing.T) {
		t.Setenv("GOOS", "darwin")
		t.Setenv("GOARCH", "arm64")
		t.Setenv("CGO_ENABLED", "0")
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
	})
	root, err := repository()
	if err != nil {
		t.Fatal(err)
	}
	// Inspect the darwin/arm64 release dependency closure with no build tags,
	// regardless of the caller's target environment or GOFLAGS tags.
	list := List(t, root, pinnedEnv("GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0"), "-tags=", "-deps", "-json", "./cmd/pql")
	scanned := make(map[string][]string)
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
		rel, err := filepath.Rel(root, pkg.Dir)
		if err != nil {
			t.Fatal(err)
		}
		scanned[filepath.ToSlash(rel)] = pkg.GoFiles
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
	if len(scanned) == 0 {
		t.Fatal("release scan missing repository packages")
	}
	for _, control := range []struct{ pkg, file string }{
		{"internal/confine", "census_darwin.go"},
		{"internal/confine", "allowance_disabled.go"},
		{"cmd/pql", "grade_released.go"},
	} {
		files, ok := scanned[control.pkg]
		if !ok {
			t.Fatalf("release scan missing package %s (required file %s)", control.pkg, control.file)
		}
		found := false
		for _, name := range files {
			found = found || name == control.file
		}
		if !found {
			t.Fatalf("release scan missing %s in package %s: scanned %v", control.file, control.pkg, files)
		}
	}
	testBinary := filepath.Join(t.TempDir(), "confine.test")
	env := pinnedEnv("PQL_SUITE_SCALE=4")
	if err := CompileTest(root, "internal/confine", "", testBinary, env); err != nil {
		t.Fatal(err)
	}
	good, err := runProgram(filepath.Join(root, "internal/confine"), env, testBinary, "-test.run", "^TestBudgetScale$", "-test.v")
	if err != nil || !bytes.Contains(good, []byte("--- PASS: TestBudgetScale")) {
		t.Fatalf("positive control: %s %v", good, err)
	}
	env = pinnedEnv("PQL_SUITE_SCALE=invalid")
	badCommand := exec.Command(testBinary, "-test.run", "^TestBudgetScale$", "-test.v")
	badCommand.Dir = filepath.Join(root, "internal/confine")
	badCommand.Env = env
	bad, err := badCommand.CombinedOutput()
	if err == nil || !bytes.Contains(bad, []byte("suite budget: invalid scale")) || bytes.Contains(bad, []byte("=== RUN   TestBudgetScale")) {
		t.Fatalf("invalid scale did not fail TestMain: %s %v", bad, err)
	}
}

// QR10: this test checks the clause's behavior.
func TestSuiteTrackedPackage(t *testing.T) {
	root := t.TempDir()
	for name, data := range map[string]string{"tracked/main.go": "package main\nfunc main(){}\n", "untracked/main.go": "package main\nfunc main(){}\n", "ignored/main.go": "package main\nfunc main(){}\n", ".gitignore": "ignored/\n"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"-C", root, "init", "--quiet"}, {"-C", root, "add", "tracked/main.go", ".gitignore"}} {
		if _, err := runProgram(root, nil, "git", args...); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PQL_SUITE_PROVENANCE_DIR", filepath.Join(root, "provenance"))
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	if _, err := packagePath(root, "tracked"); err != nil {
		t.Fatal("positive control", err)
	}
	for _, name := range []string{"untracked", "ignored"} {
		t.Run(map[string]string{"untracked": "Untracked", "ignored": "Ignored"}[name], func(t *testing.T) {
			_, err := packagePath(root, name)
			if err == nil || err.Error() != "package directory is not tracked" {
				t.Fatalf("got %v", err)
			}
		})
	}
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true -trimpath")
	if _, err := packagePath(root, "tracked"); err == nil || err.Error() != "suite GOFLAGS mismatch" {
		t.Fatalf("got %v", err)
	}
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

// QR10: this test checks the clause's behavior.
func TestSuiteGoFlags(t *testing.T) {
	root, err := repository()
	if err != nil {
		t.Fatal(err)
	}
	env := []string{}
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GOFLAGS=") && !strings.HasPrefix(entry, "PQL_SUITE_PROVENANCE_DIR=") {
			env = append(env, entry)
		}
	}
	env = append(env, "GOFLAGS=-mod=readonly -buildvcs=true", "PQL_SUITE_PROVENANCE_DIR="+t.TempDir())
	if _, err := runGo(root, env, "env", "GOVERSION"); err != nil {
		t.Fatal("positive control", err)
	}
	env[len(env)-2] = "GOFLAGS=-mod=readonly -buildvcs=true -trimpath"
	if _, err := runGo(root, env, "env", "GOVERSION"); err == nil || err.Error() != "suite GOFLAGS mismatch" {
		t.Fatalf("got=%v", err)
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
	env := append(pinnedEnv("GOOS=plan9", "GOARCH=amd64", "GOFLAGS=", "PQL_SUITE_PROVENANCE_DIR="), "GOOS=linux", "GOARCH=arm64")
	data, err := runProgram(".", env, "go", "env", "GOOS", "GOARCH")
	if err != nil || string(data) != "linux\narm64\n" {
		t.Fatalf("output %q error %v", data, err)
	}
}

func TestRunGoEnvironment(t *testing.T) {
	for _, row := range []struct {
		name          string
		extra         []string
		want, wantErr string
	}{
		{"GoodLast", []string{"GOFLAGS=-mod=mod", "GOFLAGS=-mod=readonly -buildvcs=true"}, "-mod=readonly -buildvcs=true\n", ""},
		{"BadLast", []string{"GOFLAGS=-mod=readonly -buildvcs=true", "GOFLAGS=-mod=mod"}, "", "suite GOFLAGS mismatch"},
		{"ClearedProvenance", []string{"PQL_SUITE_PROVENANCE_DIR=", "GOFLAGS=-mod=mod"}, "-mod=mod\n", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			// Each row's own GOFLAGS copies are the only ones, so a first-copy rule fails BadLast too.
			var env []string
			for _, entry := range pinnedEnv("GOOS=linux", "GOARCH=arm64", "GOFLAGS=", "PQL_SUITE_PROVENANCE_DIR="+t.TempDir()) {
				if entry != "GOFLAGS=" {
					env = append(env, entry)
				}
			}
			env = append(env, row.extra...)
			data, err := runGo(".", env, "env", "GOFLAGS")
			if row.wantErr != "" {
				if err == nil || err.Error() != row.wantErr {
					t.Fatalf("error %v want %s", err, row.wantErr)
				}
			} else if err != nil || string(data) != row.want {
				t.Fatalf("output %q want %q error %v", data, row.want, err)
			}
		})
	}
}

func TestSteeringCorpusBuildBoundary(t *testing.T) {
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	t.Setenv("PQL_SUITE_PROVENANCE_DIR", "")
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
	t.Setenv("PQL_SUITE_PROVENANCE_DIR", filepath.Join(dir, "provenance"))
	refused := filepath.Join(dir, "refused")
	err = buildSteeringCorpus(t.TempDir(), refused)
	if err == nil || err.Error() != "steering corpus fixture cannot supply release evidence" {
		t.Errorf("release-evidence fixture guard: %v", err)
	}
	if _, err := os.Stat(refused); !os.IsNotExist(err) {
		t.Errorf("fixture binary published for release evidence: %v", err)
	}
}

// KTD11: the overlay adds one runner-owned file and leaves the package on disk alone.
func TestBuildWithFile(t *testing.T) {
	t.Setenv("PQL_SUITE_PROVENANCE_DIR", "")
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
	t.Run("provenance", func(t *testing.T) {
		t.Setenv("PQL_SUITE_PROVENANCE_DIR", t.TempDir())
		t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
		root, err := repository()
		if err != nil {
			t.Fatal(err)
		}
		err = buildWithFile(root, "cmd/pql/testdata/clean", "", filepath.Join(t.TempDir(), "out"), extra)
		if err == nil || !strings.Contains(err.Error(), "cannot supply release evidence") {
			t.Fatalf("overlay build under provenance: %v", err)
		}
	})
	t.Run("name_taken", func(t *testing.T) {
		t.Setenv("PQL_SUITE_PROVENANCE_DIR", "")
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
