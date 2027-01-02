package kitpath

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var versionedFolder = regexp.MustCompile(`(?:judge|conformance-collection|steering-collection)-[0-9]+\.[0-9]+(?:-[a-z]+\.md)?`)

// Synthetic historical citations test that only the current kit supplies definitions.
var historicalNames = map[string]string{
	"internal/docrefs/rootdocs_test.go": "synthetic historical-citation fixtures",
	"scripts/version-changes.py":        "compares with the last sealed versions, which only history holds",
	"scripts/test_version_changes.py":   "synthetic repositories in the old layout",
}

func versionedProblems(files map[string][]byte, exceptions map[string]string) []string {
	var problems []string
	used := map[string]bool{}
	count := 0
	for name, data := range files {
		specProgram := (strings.HasPrefix(name, "docs/specs/") || strings.HasPrefix(name, "testdata/")) && (filepath.Ext(name) == ".py" || filepath.Ext(name) == ".sh" || filepath.Ext(name) == ".go")
		if !(specProgram || strings.HasPrefix(name, "internal/") || strings.HasPrefix(name, "cmd/") || strings.HasPrefix(name, "scripts/") || strings.HasPrefix(name, ".github/") || name == "check.sh" || name == "gate.sh" || name == "scan.sh") {
			continue
		}
		count++
		if versionedFolder.Match(data) {
			if exceptions[name] != "" {
				used[name] = true
			} else {
				problems = append(problems, name+": versioned specification folder")
			}
		}
	}
	if count == 0 {
		problems = append(problems, "no files scanned")
	}
	for name := range exceptions {
		if !used[name] {
			problems = append(problems, name+": unused exception")
		}
	}
	sort.Strings(problems)
	return problems
}

func TestNoVersionedSpecificationReaders(t *testing.T) {
	root := Resolve(".", ".")
	command := exec.Command("git", "-C", root, "ls-files", "-z")
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, name := range strings.Split(string(output), "\x00") {
		if name == "" {
			continue
		}
		// Deleted tracked files have no content to scan.
		data, err := os.ReadFile(root + "/" + name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		files[name] = data
	}
	if problems := versionedProblems(files, historicalNames); len(problems) != 0 {
		t.Fatal(problems)
	}
}

func TestVersionedSpecificationControls(t *testing.T) {
	old := "judge-" + "1.0"
	for _, row := range []struct{ name, source string }{
		{"gate.sh", old},
		{"scan.sh", old},
		{"internal/sample.go", `package p; var x = "docs/specs/` + old + `"`},
		{"scripts/sample.py", `p = "docs/specs/` + old + `"`},
		{"scripts/sample.sh", `cat docs/specs/` + old + `/rules.md`},
		{"docs/specs/sample/sample.py", old},
		{"docs/specs/sample/sample.sh", old},
		{"docs/specs/sample/sample.go", old},
		{"testdata/sample/sample.py", old},
		{"testdata/sample/sample.sh", old},
		{"testdata/sample/sample.go", old},
		{"scripts/parts.py", `p = ("docs", "specs", "` + old + `")`},
		{".github/workflows/test.yml", "path: " + "steering-collection-" + "1.2"},
		{"cmd/sample.go", "conformance-collection-" + "1.5"},
	} {
		t.Run(strings.NewReplacer("/", "_", ".", "_").Replace(row.name), func(t *testing.T) {
			got := versionedProblems(map[string][]byte{row.name: []byte(row.source)}, nil)
			want := "[" + row.name + ": versioned specification folder]"
			if fmt.Sprint(got) != want {
				t.Fatalf("got %v want %s", got, want)
			}
		})
	}
	for _, row := range []struct {
		files      map[string][]byte
		exceptions map[string]string
		want       string
	}{
		{map[string][]byte{"scripts/current.py": []byte("current")}, nil, "[]"},
		{map[string][]byte{"scripts/current.py": []byte("current"), "docs/specs/history.md": []byte(old), "testdata/history.json": []byte(old)}, nil, "[]"},
		{nil, nil, "[no files scanned]"},
		{map[string][]byte{"scripts/current.py": []byte("current")}, map[string]string{"scripts/current.py": "history"}, "[scripts/current.py: unused exception]"},
		{map[string][]byte{"scripts/history.py": []byte(old)}, map[string]string{"scripts/history.py": "history"}, "[]"},
	} {
		if got := versionedProblems(row.files, row.exceptions); fmt.Sprint(got) != row.want {
			t.Fatalf("got %v want %s", got, row.want)
		}
	}
}
