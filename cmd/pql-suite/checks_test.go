package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

const validManifest = `{"manifest_version":"1","tested_paths":["pkg/",".go-version"],"roles":[{"role":"pql-suite","packages":["cmd/pql-suite"],"tag_sets":[[]]},{"role":"test","packages":["pkg"],"tag_sets":[["macos_evidence","necessity_test"]]}],"scales":[1,2,4],"budgets":[{"name":"test_run_timeout","seconds":1800,"kind":"fixed"},{"name":"wait","seconds":10,"kind":"scaled"},{"name":"bound","seconds":2,"kind":"fixed"}],"tests":[{"id":"confinement-census","package":"pkg","test":"TestControl","role":"test","runs":25}]}`

func fixtureManifest(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(validManifest), &m); err != nil {
		t.Fatal(err)
	}
	return m
}
func encoded(t *testing.T, m any) []byte {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func mustValue[T any](v any) T {
	result, ok := v.(T)
	if !ok {
		panic("invalid test fixture")
	}
	return result
}
func first(m map[string]any, key string) map[string]any {
	return mustValue[map[string]any](mustValue[[]any](m[key])[0])
}
// QR9: this test checks the clause's behavior.
func TestManifest(t *testing.T) {
	if _, err := parseManifest([]byte(validManifest), 1); err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		name, problem string
		mutate        func(map[string]any)
	}{
		{"RepeatedRole", "repeated role", func(m map[string]any) { m["roles"] = append(mustValue[[]any](m["roles"]), first(m, "roles")) }},
		{"RepeatedTest", "repeated test id", func(m map[string]any) { m["tests"] = append(mustValue[[]any](m["tests"]), first(m, "tests")) }},
		{"RepeatedPath", "repeated tested_path", func(m map[string]any) { m["tested_paths"] = []any{"pkg/", "pkg/"} }},
		{"UnlistedRole", "unlisted role", func(m map[string]any) { first(m, "tests")["role"] = "unknown" }},
		{"TwoTagSets", "test role tag_sets", func(m map[string]any) {
			mustValue[map[string]any](mustValue[[]any](m["roles"])[1])["tag_sets"] = []any{[]any{}, []any{"scripted"}}
		}},
		{"ScaleNotListed", "scale not listed", func(m map[string]any) { m["scales"] = []any{2} }},
		{"DotDotPackage", "test package", func(m map[string]any) { first(m, "tests")["package"] = "pkg/../pkg" }},
		{"DotPackage", "test package", func(m map[string]any) { first(m, "tests")["package"] = "pkg/./child" }},
		{"PackageTrailingSlash", "test package", func(m map[string]any) { first(m, "tests")["package"] = "pkg/" }},
		{"PackageOutside", "package outside tested_paths", func(m map[string]any) { first(m, "tests")["package"] = "other" }},
		{"PackageNewline", "test package", func(m map[string]any) { first(m, "tests")["package"] = "pkg\n" }},
		{"PackageDoubleSlash", "test package", func(m map[string]any) { first(m, "tests")["package"] = "pkg//child" }},
		{"PathEscape", "tested_path", func(m map[string]any) { m["tested_paths"] = []any{"../pkg/"} }},
		{"PathAbsolute", "tested_path", func(m map[string]any) { m["tested_paths"] = []any{"/pkg/"} }},
		{"PathPattern", "tested_path", func(m map[string]any) { m["tested_paths"] = []any{"pkg space/"} }},
		{"UnknownField", "fields or version", func(m map[string]any) { m["extra"] = true }},
		{"MissingField", "fields or version", func(m map[string]any) { delete(m, "budgets") }},
		{"Version", "fields or version", func(m map[string]any) { m["manifest_version"] = "2" }},
		{"RoleFields", "role fields", func(m map[string]any) { first(m, "roles")["extra"] = true }},
		{"RoleName", "role name", func(m map[string]any) { first(m, "roles")["role"] = "BAD" }},
		{"Tag", "tag", func(m map[string]any) { first(m, "roles")["tag_sets"] = []any{[]any{"bad-tag"}} }},
		{"BudgetFields", "budget fields", func(m map[string]any) { first(m, "budgets")["extra"] = true }},
		{"BudgetName", "budget name", func(m map[string]any) { first(m, "budgets")["name"] = "bad name" }},
		{"BudgetNegative", "budget seconds", func(m map[string]any) { first(m, "budgets")["seconds"] = -1 }},
		{"BudgetLarge", "budget seconds", func(m map[string]any) { first(m, "budgets")["seconds"] = 86401 }},
		{"BudgetKind", "budget kind", func(m map[string]any) { first(m, "budgets")["kind"] = "other" }},
		{"TestFields", "test fields", func(m map[string]any) { first(m, "tests")["extra"] = true }},
		{"TestID", "test id", func(m map[string]any) { first(m, "tests")["id"] = "bad id" }},
		{"TestName", "test name", func(m map[string]any) { first(m, "tests")["test"] = "TestControl/subtest" }},
		{"TestRole", "test role", func(m map[string]any) { first(m, "tests")["role"] = "BAD" }},
		{"ScaleZero", "scale", func(m map[string]any) { m["scales"] = []any{0, 1} }},
		{"ScaleLarge", "scale", func(m map[string]any) { m["scales"] = []any{17, 1} }},
		{"ScaleFraction", "scale", func(m map[string]any) { m["scales"] = []any{1.5, 1} }},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			m := fixtureManifest(t)
			row.mutate(m)
			_, err := parseManifest(encoded(t, m), 1)
			if err == nil || err.Error() != "manifest: "+row.problem {
				t.Fatalf("got %v want manifest: %s", err, row.problem)
			}
		})
	}
	for _, row := range []struct {
		key      string
		min, max int
		problem  string
	}{{"tested_paths", 1, 256, "tested_paths array"}, {"roles", 1, 256, "roles array"}, {"scales", 1, 8, "scales array"}, {"budgets", 0, 256, "budgets array"}, {"tests", 1, 4096, "tests array"}} {
		for _, kind := range []string{"Null", "WrongType", "TooMany", "TooFew"} {
			if kind == "TooFew" && row.min == 0 {
				continue
			}
			t.Run(row.key+kind, func(t *testing.T) {
				m := fixtureManifest(t)
				switch kind {
				case "Null":
					m[row.key] = nil
				case "WrongType":
					m[row.key] = "array"
				case "TooFew":
					m[row.key] = []any{}
				case "TooMany":
					a := mustValue[[]any](m[row.key])
					values := make([]any, row.max+1)
					for i := range values {
						values[i] = a[0]
					}
					m[row.key] = values
				}
				_, err := parseManifest(encoded(t, m), 1)
				if err == nil || err.Error() != "manifest: "+row.problem {
					t.Fatalf("%v", err)
				}
			})
		}
	}
	for _, row := range []struct {
		name    string
		value   any
		problem string
	}{{"NoSets", []any{}, "tag_sets array"}, {"NullSets", nil, "tag_sets array"}, {"TooManySets", make([]any, 65), "tag_sets array"}, {"NullTags", []any{nil}, "tags array"}, {"TooManyTags", []any{make([]any, 9)}, "tags array"}} {
		t.Run(row.name, func(t *testing.T) {
			m := fixtureManifest(t)
			first(m, "roles")["tag_sets"] = row.value
			_, err := parseManifest(encoded(t, m), 1)
			if err == nil || err.Error() != "manifest: "+row.problem {
				t.Fatalf("%v", err)
			}
		})
	}
	t.Run("DuplicateJSONKey", func(t *testing.T) {
		data := strings.Replace(validManifest, `"manifest_version":"1"`, `"manifest_version":"1","manifest_version":"1"`, 1)
		_, err := parseManifest([]byte(data), 1)
		if err == nil || err.Error() != "manifest: JSON" {
			t.Fatalf("%v", err)
		}
	})
	// JSON Schema integer accepts decimal and exponent spellings with integral values.
	t.Run("IntegralDecimal", func(t *testing.T) {
		data := strings.Replace(validManifest, `"scales":[1,2,4]`, `"scales":[1.0,2e0,4]`, 1)
		if _, err := parseManifest([]byte(data), 1); err != nil {
			t.Fatal(err)
		}
	})
}
func writeFile(t *testing.T, root, name, data string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
func gitTest(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=Synthetic", "-c", "user.email=synthetic@users.noreply.github.com"}, args...)...)
	cmd.Env = append(passEnvironment(os.Environ(), "PATH", "HOME"), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}
func repo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	gitTest(t, root, "init", "--quiet")
	writeFile(t, root, ".go-version", "1.27.4\n")
	writeFile(t, root, "go.mod", "module synthetic\n\ngo 1.27.4\n")
	writeFile(t, root, "pkg/control.go", "package control\n")
	writeFile(t, root, "named/list.jsonl", "")
	writeFile(t, root, ".gitignore", "pkg/ignored\n")
	writeFile(t, root, kitpath.Certified+"/suite/manifest.json", validManifest)
	gitTest(t, root, "add", ".")
	gitTest(t, root, "commit", "--quiet", "-m", "test: synthetic fixture")
	return root
}
func testDependencies() dependencies {
	return dependencies{Version: func(string, []string) (string, error) { return "go1.27.4", nil }, Render: renderProfile}
}
func assertChecks(t *testing.T, o outcome, want []checkResult) {
	t.Helper()
	if !reflect.DeepEqual(o.Checks, want) {
		t.Fatalf("checks %#v want %#v", o.Checks, want)
	}
}
// QR9, QR10: this test checks the clause's behavior.
func TestPreflight(t *testing.T) {
	control := repo(t)
	o, err := preflight(control, 1, os.Environ(), testDependencies())
	if err != nil {
		t.Fatal(err)
	}
	assertChecks(t, o, []checkResult{{Name: "manifest", Passed: true}, {Name: "module_root", Passed: true}, {Name: "tree", Passed: true}, {Name: "subject_profile", Passed: true}, {Name: "computation_profile", Passed: true}})
	rows := []struct {
		name, check string
		mutate      func(*testing.T, string)
	}{
		{"Edited", "tree", func(t *testing.T, r string) { writeFile(t, r, "pkg/control.go", "changed") }},
		{"Untracked", "tree", func(t *testing.T, r string) { writeFile(t, r, "pkg/extra", "extra") }},
		{"Ignored", "tree", func(t *testing.T, r string) { writeFile(t, r, "pkg/ignored", "ignored") }},
		{"NamedEdit", "tree", func(t *testing.T, r string) { writeFile(t, r, "named/list.jsonl", "changed") }},
		{"NamedExtra", "tree", func(t *testing.T, r string) { writeFile(t, r, "named/extra", "extra") }},
		{"Missing", "tree", func(t *testing.T, r string) {
			if err := os.Remove(filepath.Join(r, "pkg/control.go")); err != nil {
				t.Fatal(err)
			}
		}},
		{"GoWork", "module_root", func(t *testing.T, r string) { writeFile(t, r, "go.work", "") }},
		{"GoWorkSum", "module_root", func(t *testing.T, r string) { writeFile(t, r, "go.work.sum", "") }},
		{"Vendor", "module_root", func(t *testing.T, r string) {
			if err := os.Mkdir(filepath.Join(r, "vendor"), 0700); err != nil {
				t.Fatal(err)
			}
		}},
		{"SkipWorktree", "tree", func(t *testing.T, r string) { gitTest(t, r, "update-index", "--skip-worktree", "pkg/control.go") }},
		{"AssumeUnchanged", "tree", func(t *testing.T, r string) { gitTest(t, r, "update-index", "--assume-unchanged", "pkg/control.go") }},
		{"NamedSkipWorktree", "tree", func(t *testing.T, r string) { gitTest(t, r, "update-index", "--skip-worktree", "named/list.jsonl") }},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			r := repo(t)
			row.mutate(t, r)
			o, err := preflight(r, 1, os.Environ(), testDependencies())
			if err != nil {
				t.Fatal(err)
			}
			want := []checkResult{{Name: "manifest", Passed: true}}
			if row.check == "tree" {
				want = append(want, checkResult{Name: "module_root", Passed: true})
			}
			if len(o.Checks) != len(want)+1 {
				t.Fatalf("checks %#v", o.Checks)
			}
			problems := map[string]string{
				"Edited": "tree blob differs: pkg/control.go", "Untracked": "tree path set differs", "Ignored": "tree path set differs",
				"NamedEdit": "tree blob differs: named/list.jsonl", "NamedExtra": "tree path set differs",
				"GoWork": "module root contains or cannot inspect go.work", "GoWorkSum": "module root contains or cannot inspect go.work.sum", "Vendor": "module root contains or cannot inspect vendor",
				"SkipWorktree": "index flag: pkg/control.go", "AssumeUnchanged": "index flag: pkg/control.go", "NamedSkipWorktree": "index flag: named/list.jsonl",
			}
			problem := problems[row.name]
			if row.name == "Missing" {
				problem = "tree path set differs"
			}
			want = append(want, checkResult{Name: row.check, Problem: problem})
			assertChecks(t, o, want)
			if !reflect.DeepEqual(o.Tests, []testResult{{ID: "confinement-census", Result: "not_evaluated"}}) {
				t.Fatalf("results %#v", o.Tests)
			}
			if o.TreeClean {
				t.Fatal("tree_clean true after failed preflight")
			}
		})
	}
	t.Run("Outside", func(t *testing.T) {
		writeFile(t, control, "outside", "untracked")
		got, err := preflight(control, 1, os.Environ(), testDependencies())
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, o) {
			t.Fatalf("outside file changed outcome: %#v", got)
		}
	})
	for _, computation := range []bool{false, true} {
		t.Run(fmt.Sprintf("Profile_%t", computation), func(t *testing.T) {
			deps := testDependencies()
			deps.Render = func(root string, c bool) ([]byte, error) {
				data, err := renderProfile(root, c)
				if c == computation {
					data = append(data, 'x')
				}
				return data, err
			}
			got, err := preflight(control, 1, os.Environ(), deps)
			if err != nil {
				t.Fatal(err)
			}
			name := "subject_profile"
			if computation {
				name = "computation_profile"
			}
			want := []checkResult{{Name: "manifest", Passed: true}, {Name: "module_root", Passed: true}, {Name: "tree", Passed: true}}
			if computation {
				want = append(want, checkResult{Name: "subject_profile", Passed: true})
			}
			want = append(want, checkResult{Name: name, Problem: "profile digest mismatch"})
			assertChecks(t, got, want)
			if !reflect.DeepEqual(got.Tests, []testResult{{ID: "confinement-census", Result: "not_evaluated"}}) {
				t.Fatalf("%#v", got.Tests)
			}
		})
	}
	t.Run("InvalidManifestAllResults", func(t *testing.T) {
		m := fixtureManifest(t)
		m["tests"] = append(mustValue[[]any](m["tests"]), map[string]any{"id": "second", "package": "pkg", "test": "TestSecond", "role": "unknown", "runs": 25})
		writeFile(t, control, kitpath.Certified+"/suite/manifest.json", string(encoded(t, m)))
		got, err := preflight(control, 1, os.Environ(), testDependencies())
		if err != nil {
			t.Fatal(err)
		}
		assertChecks(t, got, []checkResult{{Name: "manifest", Problem: "manifest: unlisted role"}})
		if !reflect.DeepEqual(got.Tests, []testResult{{ID: "confinement-census", Result: "not_evaluated"}, {ID: "second", Result: "not_evaluated"}}) {
			t.Fatalf("%#v", got.Tests)
		}
	})
}
// QR10: this test checks the clause's behavior.
func TestEnvironment(t *testing.T) {
	caller := []string{"PATH=/synthetic/bin", "HOME=/synthetic/home", "TMPDIR=/synthetic/tmp", "GOFLAGS=bad", "GOWORK=bad", "GOENV=bad", "GOEXPERIMENT=bad", "GOARCH=bad", "OTHER=bad"}
	want := []string{"PATH=/synthetic/bin", "HOME=/synthetic/home", "TMPDIR=/synthetic/tmp", "GOTOOLCHAIN=local", "GOENV=off", "GOWORK=off", "GOPROXY=off", "GOFLAGS=-mod=readonly -buildvcs=true", "CGO_ENABLED=0", "UV_OFFLINE=1", "UV_NO_CONFIG=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
	if got := processEnvironment(caller); !reflect.DeepEqual(got, want) {
		t.Fatalf("%q want %q", got, want)
	}
	if got := processEnvironment(nil); !reflect.DeepEqual(got, want[3:]) {
		t.Fatalf("absent passthrough: %q", got)
	}
}
// QR10: this test checks the clause's behavior.
func TestPin(t *testing.T) {
	root := repo(t)
	deps := testDependencies()
	deps.Version = func(string, []string) (string, error) { return "go0.0.0", nil }
	deps.Render = func(string, bool) ([]byte, error) { t.Fatal("render after pin refusal"); return nil, nil }
	o, err := preflight(root, 1, os.Environ(), deps)
	if err == nil || err.Error() != "pin: Go version mismatch or unavailable" || len(o.Checks) != 0 || len(o.Tests) != 0 {
		t.Fatalf("%#v %v", o, err)
	}
	version, err := goVersion(root, os.Environ())
	if err != nil || !strings.HasPrefix(version, "go") {
		t.Fatalf("go version %q %v", version, err)
	}
}
func TestCommand(t *testing.T) {
	for _, args := range [][]string{{"run"}, {"run", "--scale", "1"}, {"run", "--scale", "1", "--out", "x", "extra"}} {
		var out, err bytes.Buffer
		if code := execute(args, &out, &err); code != 1 || err.Len() == 0 {
			t.Fatalf("code %d stderr %s", code, &err)
		}
	}
}

// QR11: this test checks the clause's behavior.
func TestCommandNoEvidenceWithoutInputs(t *testing.T) {
	root := repo(t)
	writeFile(t, root, kitpath.Certified+"/suite/manifest.json", strings.Replace(validManifest, `"name":"test_run_timeout"`, `"name":"other_timeout"`, 1))
	t.Chdir(root)
	var stdout, stderr bytes.Buffer
	code := execute([]string{"run", "--scale", "1", "--out", "output"}, &stdout, &stderr)
	if code != 1 || stderr.String() != "manifest: manifest: missing fixed test run timeout; every result not_evaluated\n" || stdout.Len() != 0 {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Lstat(filepath.Join(root, "output")); !os.IsNotExist(err) {
		t.Fatalf("preflight created output: %v", err)
	}
}
// QR10: this test checks the clause's behavior.
func TestGitEnvironment(t *testing.T) {
	root := repo(t)
	caller := append(os.Environ(), "GIT_DIR=/synthetic/missing", "GIT_INDEX_FILE=/synthetic/missing", "GIT_CONFIG_COUNT=invalid", "GOFLAGS=bad")
	data, err := gitOutput(root, caller, "rev-parse", "--is-inside-work-tree")
	if err != nil || string(data) != "true\n" {
		t.Fatalf("git environment %q %v", data, err)
	}
	version, err := goVersion(root, caller)
	if err != nil || version != "go1.27.4" {
		t.Fatalf("go environment %q %v", version, err)
	}
}

// QR10: this test checks the clause's behavior.
func TestTreeModesAndReplacement(t *testing.T) {
	for _, name := range []string{"TypeChange", "ModeChange", "ReplaceObject", "SymlinkAncestor"} {
		t.Run(name, func(t *testing.T) {
			root := repo(t)
			paths := []string{"pkg/"}
			if name == "SymlinkAncestor" {
				writeFile(t, root, "pkg/nested/value", "value")
				gitTest(t, root, "add", ".")
				gitTest(t, root, "commit", "--quiet", "-m", "test: synthetic ancestor")
				paths = []string{"pkg/nested/value"}
			}
			data, err := gitOutput(root, os.Environ(), "rev-parse", "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			commit := strings.TrimSpace(string(data))
			if err := treeCheck(root, os.Environ(), paths, commit); err != nil {
				t.Fatal("positive control", err)
			}
			want := "tree blob differs: pkg/control.go"
			switch name {
			case "ModeChange":
				if err := os.Chmod(filepath.Join(root, "pkg/control.go"), 0700); err != nil {
					t.Fatal(err)
				}
			case "TypeChange":
				if err := os.Remove(filepath.Join(root, "pkg/control.go")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("package control\n", filepath.Join(root, "pkg/control.go")); err != nil {
					t.Fatal(err)
				}
			case "ReplaceObject":
				writeFile(t, root, "pkg/control.go", "changed")
				gitTest(t, root, "add", ".")
				gitTest(t, root, "commit", "--quiet", "-m", "test: synthetic replacement")
				replacement, err := gitOutput(root, os.Environ(), "rev-parse", "HEAD")
				if err != nil {
					t.Fatal(err)
				}
				gitTest(t, root, "update-ref", "HEAD", commit)
				gitTest(t, root, "replace", commit, strings.TrimSpace(string(replacement)))
			case "SymlinkAncestor":
				target := t.TempDir()
				writeFile(t, target, "value", "value")
				if err := os.Remove(filepath.Join(root, "pkg/nested/value")); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(filepath.Join(root, "pkg/nested")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, filepath.Join(root, "pkg/nested")); err != nil {
					t.Fatal(err)
				}
				want = "non-directory ancestor: pkg/nested/value"
			}
			if err := treeCheck(root, os.Environ(), paths, commit); err == nil || err.Error() != want {
				t.Fatalf("got=%v want=%s", err, want)
			}
		})
	}
}
