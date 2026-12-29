package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// QR9: this test checks the clause's behavior.
func TestManifestPatterns(t *testing.T) {
	// These are the schema's byte limits; every allowed character is ASCII.
	for _, row := range []struct {
		name, field, key string
		max              int
		prefix, problem  string
	}{
		{"Path", "tested_paths", "", 200, "", "tested_path"},
		{"Role", "roles", "role", 128, "", "role name"},
		{"Tag", "roles", "tag_sets", 32, "", "tag"},
		{"Budget", "budgets", "name", 64, "", "budget name"},
		{"ID", "tests", "id", 200, "", "test id"},
		{"Package", "tests", "package", 200, "", "test package"},
		{"Test", "tests", "test", 200, "Test", "test name"},
		{"TestRole", "tests", "role", 128, "", "test role"},
	} {
		for _, kind := range []string{"Empty", "TooLong", "Newline", "CarriageReturn"} {
			t.Run(row.name+kind, func(t *testing.T) {
				m := fixtureManifest(t)
				value := ""
				switch kind {
				case "TooLong":
					for range row.max + 1 {
						value += "a"
					}
					if row.prefix != "" {
						value = row.prefix + value[len(row.prefix):]
					}
				case "Newline":
					value = row.prefix + "a\n"
				case "CarriageReturn":
					value = row.prefix + "a\r"
				}
				if row.key == "" {
					m[row.field] = []any{value}
				} else if row.key == "tag_sets" {
					first(m, row.field)[row.key] = []any{[]any{value}}
				} else {
					first(m, row.field)[row.key] = value
				}
				_, err := parseManifest(encoded(t, m), 1)
				if err == nil || err.Error() != "manifest: "+row.problem {
					t.Fatalf("%v", err)
				}
			})
		}
	}
}
// QR9: this test checks the clause's behavior.
func TestPublishedManifest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(kitpath.Resolve(".", kitpath.Certified), "suite/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseManifest(data, 1); err != nil {
		t.Fatalf("published manifest: %v", err)
	}
}
// QR9: this test checks the clause's behavior.
func TestDirectoryPathWithoutSlash(t *testing.T) {
	m := fixtureManifest(t)
	m["tested_paths"] = []any{"pkg", ".go-version"}
	if _, err := parseManifest(encoded(t, m), 1); err != nil {
		t.Fatal(err)
	}
	root := repo(t)
	writeFile(t, root, kitpath.Certified+"/suite/manifest.json", string(encoded(t, m)))
	result, err := preflight(root, 1, os.Environ(), testDependencies())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range result.Checks {
		if !c.Passed {
			t.Fatalf("%#v", result.Checks)
		}
	}
	writeFile(t, root, "pkg/extra", "extra")
	result, err = preflight(root, 1, os.Environ(), testDependencies())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Checks) != 3 || result.Checks[2].Passed || result.Checks[2].Name != "tree" {
		t.Fatalf("%#v", result.Checks)
	}
}

// QR9: this test checks the clause's behavior.
func TestPackageDirectory(t *testing.T) {
	for _, name := range []string{"Missing", "File", "Symlink"} {
		t.Run(name, func(t *testing.T) {
			root := repo(t)
			m := fixtureManifest(t)
			first(m, "tests")["package"] = "pkg/child"
			switch name {
			case "File":
				writeFile(t, root, "pkg/child", "file")
			case "Symlink":
				if err := os.Symlink(root, filepath.Join(root, "pkg/child")); err != nil {
					t.Fatal(err)
				}
			}
			writeFile(t, root, kitpath.Certified+"/suite/manifest.json", string(encoded(t, m)))
			o, err := preflight(root, 1, os.Environ(), testDependencies())
			if err != nil {
				t.Fatal(err)
			}
			assertChecks(t, o, []checkResult{{Name: "manifest", Problem: "manifest: package is not a directory"}})
			if len(o.Tests) != 1 || o.Tests[0].Result != "not_evaluated" {
				t.Fatalf("%#v", o.Tests)
			}
		})
	}
}

// QR9: this test checks the clause's behavior.
func TestManifestDecimalBounds(t *testing.T) {
	for _, row := range []struct {
		name, number string
		accepted     bool
	}{
		{"NegativeZero", "-0", true}, {"Maximum", "86400.0000", true},
		{"AboveMaximum", "86400.000000000000000000000000000001", false},
		{"BelowMaximum", "86399.999999999999999999999999999999", true},
		{"HugePositiveExponent", "1e999999999999999999999999999999", false},
		{"HugeNegativeExponent", "1e-999999999999999999999999999999", true},
		{"ZeroHugeExponent", "0e999999999999999999999999999999", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			data := []byte(strings.Replace(validManifest, `"seconds":10`, `"seconds":`+row.number, 1))
			_, err := parseManifest(data, 1)
			if row.accepted {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || err.Error() != "manifest: budget seconds" {
				t.Fatalf("%v", err)
			}
		})
	}
}

// QR9: this test checks the clause's behavior.
func TestRepeatedDirectorySpelling(t *testing.T) {
	m := fixtureManifest(t)
	m["tested_paths"] = []any{"pkg/", "pkg", ".go-version"}
	_, err := parseManifest(encoded(t, m), 1)
	if err == nil || err.Error() != "manifest: repeated tested_path" {
		t.Fatalf("%v", err)
	}
}

// QR9: this test checks the clause's behavior.
func TestSubtreeDirectory(t *testing.T) {
	root := repo(t)
	m := fixtureManifest(t)
	m["tested_paths"] = []any{"pkg/", ".go-version", "other/"}
	writeFile(t, root, kitpath.Certified+"/suite/manifest.json", string(encoded(t, m)))
	writeFile(t, root, "other/value", "value")
	gitTest(t, root, "add", ".")
	gitTest(t, root, "commit", "--quiet", "-m", "test: synthetic subtree")
	o, err := preflight(root, 1, os.Environ(), testDependencies())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range o.Checks {
		if !c.Passed {
			t.Fatalf("positive control %#v", o.Checks)
		}
	}
	if err := os.Remove(filepath.Join(root, "other/value")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "other")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "other", "file")
	gitTest(t, root, "add", "-A")
	gitTest(t, root, "commit", "--quiet", "-m", "test: synthetic file subtree")
	o, err = preflight(root, 1, os.Environ(), testDependencies())
	if err != nil {
		t.Fatal(err)
	}
	assertChecks(t, o, []checkResult{{Name: "manifest", Passed: true}, {Name: "module_root", Passed: true}, {Name: "tree", Problem: "tested subtree is not a directory: other/"}})
	if !reflect.DeepEqual(o.Tests, []testResult{{ID: "confinement-census", Result: "not_evaluated"}}) {
		t.Fatalf("%#v", o.Tests)
	}
}

// QR9: this test checks the clause's behavior.
func TestDuplicateBudgetName(t *testing.T) {
	m := fixtureManifest(t)
	if _, err := parseManifest(encoded(t, m), 1); err != nil {
		t.Fatal("positive control", err)
	}
	m["budgets"] = append(mustValue[[]any](m["budgets"]), map[string]any{"name": "wait", "seconds": 10, "kind": "fixed"})
	_, err := parseManifest(encoded(t, m), 1)
	if err == nil || err.Error() != "manifest: repeated budget name" {
		t.Fatalf("%v", err)
	}
}

// QR9: this test checks the clause's behavior.
func TestRolePackages(t *testing.T) {
	for _, row := range []struct {
		name     string
		packages any
		want     string
	}{
		{"Empty", []any{}, "role packages array"}, {"Null", nil, "role packages array"}, {"TooMany", make([]any, 65), "role packages array"},
		{"Repeated", []any{"pkg", "pkg"}, "repeated role package"}, {"Absolute", []any{"/pkg"}, "role package"}, {"Escape", []any{"../pkg"}, "role package"}, {"Trailing", []any{"pkg/"}, "role package"},
	} {
		t.Run(row.name, func(t *testing.T) {
			m := fixtureManifest(t)
			first(m, "roles")["packages"] = row.packages
			_, err := parseManifest(encoded(t, m), 1)
			if err == nil || err.Error() != "manifest: "+row.want {
				t.Fatalf("got=%v", err)
			}
		})
	}
	m := fixtureManifest(t)
	sets := []any{}
	for range 64 {
		sets = append(sets, []any{})
	}
	first(m, "roles")["tag_sets"] = sets
	if _, err := parseManifest(encoded(t, m), 1); err != nil {
		t.Fatal("64 tag sets", err)
	}
}

// QR9: this test checks the clause's behavior.
func TestManifestRuns(t *testing.T) {
	for _, value := range []any{1, 25, 1.0, 25.0, 0, 2, 26, 1.5, nil, "1", true} {
		t.Run(fmt.Sprint(value), func(t *testing.T) {
			m := fixtureManifest(t)
			firstManifestTest(t, m)["runs"] = value
			got, err := parseManifest(encoded(t, m), 1)
			valid := value == 1 || value == 25 || value == 1.0 || value == 25.0
			if valid {
				if err != nil {
					t.Fatal(err)
				}
				if got.Tests[0].Runs != 1 && got.Tests[0].Runs != 25 {
					t.Fatal(got.Tests)
				}
			} else if err == nil || err.Error() != "manifest: test runs" {
				t.Fatalf("%v", err)
			}
		})
	}
}

// QR9: this test checks the clause's behavior.
func TestManifestRunsRequired(t *testing.T) {
	m := fixtureManifest(t)
	delete(firstManifestTest(t, m), "runs")
	if _, err := parseManifest(encoded(t, m), 1); err == nil || err.Error() != "manifest: test fields" {
		t.Fatalf("%v", err)
	}
}

// firstManifestTest returns the fixture manifest's first test object.
func firstManifestTest(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	tests, ok := m["tests"].([]any)
	if !ok || len(tests) == 0 {
		t.Fatal("fixture manifest has no tests")
	}
	test, ok := tests[0].(map[string]any)
	if !ok {
		t.Fatal("fixture manifest test is not an object")
	}
	return test
}

// QR9: this test checks the clause's behavior.
func TestManifestRequiredNames(t *testing.T) {
	for _, row := range []struct {
		name, problem string
		change        func(map[string]any)
	}{
		{"Runner", "missing pql-suite role", func(m map[string]any) { first(m, "roles")["role"] = "other" }},
		{"Census", "missing confinement-census test", func(m map[string]any) { first(m, "tests")["id"] = "other" }},
		{"TimeoutMissing", "missing fixed test run timeout", func(m map[string]any) { first(m, "budgets")["name"] = "other" }},
		{"TimeoutScaled", "missing fixed test run timeout", func(m map[string]any) { first(m, "budgets")["kind"] = "scaled" }},
		{"TimeoutZero", "missing fixed test run timeout", func(m map[string]any) { first(m, "budgets")["seconds"] = 0 }},
		{"RepeatedTag", "repeated tag", func(m map[string]any) { first(m, "roles")["tag_sets"] = []any{[]any{"a", "a"}} }},
	} {
		t.Run(row.name, func(t *testing.T) {
			m := fixtureManifest(t)
			if _, err := parseManifest(encoded(t, m), 1); err != nil {
				t.Fatal("positive control", err)
			}
			row.change(m)
			if _, err := parseManifest(encoded(t, m), 1); err == nil || err.Error() != "manifest: "+row.problem {
				t.Fatalf("%v", err)
			}
		})
	}
}
