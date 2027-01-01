package kitpath

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var versionedFolder = regexp.MustCompile(`(?:judge|conformance-collection|steering-collection)-[0-9]+\.[0-9]+(?:-[a-z]+\.md)?`)

// Each exception describes retained historical text, never a reader of an old kit.
var historicalNames = map[string]string{
	"internal/docrefs/rootdocs_test.go": "historical-citation inventory and its positive and negative controls",
}

func versionedProblems(files map[string][]byte, exceptions map[string]string) []string {
	var problems []string
	used := map[string]bool{}
	count := 0
	for name, data := range files {
		if !(strings.HasPrefix(name, "internal/") || strings.HasPrefix(name, "cmd/") || strings.HasPrefix(name, "scripts/") || strings.HasPrefix(name, ".github/") || name == "check.sh" || name == "gate.sh" || name == "scan.sh") {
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
		{"internal/sample.go", `package p; var x = "docs/specs/` + old + `"`},
		{"scripts/sample.py", `p = "docs/specs/` + old + `"`},
		{"scripts/sample.sh", `cat docs/specs/` + old + `/rules.md`},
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
		{nil, nil, "[no files scanned]"},
		{map[string][]byte{"scripts/current.py": []byte("current")}, map[string]string{"scripts/current.py": "history"}, "[scripts/current.py: unused exception]"},
		{map[string][]byte{"scripts/history.py": []byte(old)}, map[string]string{"scripts/history.py": "history"}, "[]"},
	} {
		if got := versionedProblems(row.files, row.exceptions); fmt.Sprint(got) != row.want {
			t.Fatalf("got %v want %s", got, row.want)
		}
	}
}
