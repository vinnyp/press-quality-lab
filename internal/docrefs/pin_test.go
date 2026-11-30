package docrefs

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func pinProblems(tree fs.FS) []string {
	var problems []string
	data, err := fs.ReadFile(tree, ".go-version")
	if err != nil || !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+\n$`).Match(data) {
		problems = append(problems, "missing or malformed .go-version")
	}
	gate, err := fs.ReadFile(tree, "gate.sh")
	if err != nil || !strings.Contains(string(gate), `PINNED_GO="go$(cat "$(dirname "$0")/.go-version")"`) || regexp.MustCompile(`go[0-9]+\.[0-9]+|go-version:`).Match(gate) {
		problems = append(problems, "gate must read .go-version")
	}
	files, err := fs.Glob(tree, ".github/workflows/*")
	if err != nil || len(files) == 0 {
		problems = append(problems, "missing workflows")
	}
	for _, name := range files {
		data, err := fs.ReadFile(tree, name)
		if err != nil {
			problems = append(problems, name+": unreadable")
			continue
		}
		text := string(data)
		if regexp.MustCompile(`(?i)go-version\s*:|go[0-9]+\.[0-9]+|go_?version\s*[:=]|gotoolchain\s*[:=]\s*go|golang:[0-9]`).MatchString(text) {
			problems = append(problems, name+": literal Go version")
		}
		versionFiles := regexp.MustCompile(`(?m)^\s*go-version-file:\s*([^\s#]+)`).FindAllStringSubmatch(text, -1)
		for _, versionFile := range versionFiles {
			if versionFile[1] != ".go-version" {
				problems = append(problems, name+": alternate version file")
			}
		}
		if strings.Contains(text, "actions/setup-go@") && strings.Count(text, "actions/setup-go@") != len(versionFiles) {
			problems = append(problems, name+": missing version file")
		}
	}
	return problems
}

func TestGoPin(t *testing.T) {
	if problems := pinProblems(os.DirFS(filepath.Clean("../.."))); len(problems) != 0 {
		t.Fatal(problems)
	}
}

func TestGoPinControls(t *testing.T) {
	fixture := func() fstest.MapFS {
		return fstest.MapFS{
			".go-version":              {Data: []byte("1.27.4\n")},
			"gate.sh":                  {Data: []byte(`PINNED_GO="go$(cat "$(dirname "$0")/.go-version")"`)},
			".github/workflows/ci.yml": {Data: []byte("uses: actions/setup-go@fixture\ngo-version-file: .go-version\n")},
		}
	}
	if ps := pinProblems(fixture()); len(ps) != 0 {
		t.Fatal(ps)
	}
	for _, name := range []string{"gate.sh", ".github/workflows/ci.yml", ".github/workflows/extra.yml"} {
		f := fixture()
		if name == "gate.sh" {
			f[name] = &fstest.MapFile{Data: []byte(`PINNED_GO="go1.27.4"`)}
		} else {
			f[name] = &fstest.MapFile{Data: []byte("go-version: 1.27.4\n")}
		}
		want := []string{name + ": literal Go version"}
		if name == "gate.sh" {
			want = []string{"gate must read .go-version"}
		}
		if ps := pinProblems(f); !reflect.DeepEqual(ps, want) {
			t.Fatalf("planted literal in %s: got %v want %v", name, ps, want)
		}
	}
	for _, tc := range []struct{ name, extra, want string }{
		{"gate.sh", "\nOTHER_GO=go1.27.4\n", "gate must read .go-version"},
		{".github/workflows/ci.yml", "GO_VERSION: 1.27.4\n", ".github/workflows/ci.yml: literal Go version"},
		{".github/workflows/extra.yml", "go-version-file: another-file\n", ".github/workflows/extra.yml: alternate version file"},
	} {
		f := fixture()
		if f[tc.name] == nil {
			f[tc.name] = &fstest.MapFile{}
		}
		f[tc.name].Data = append(f[tc.name].Data, []byte(tc.extra)...)
		if got := pinProblems(f); !reflect.DeepEqual(got, []string{tc.want}) {
			t.Fatalf("extra pin: %v", got)
		}
	}

	for _, value := range []string{"", "1.27.4", "go1.27.4\n", "1.27\n", "1.27.4\n\n"} {
		f := fixture()
		f[".go-version"].Data = []byte(value)
		if ps := pinProblems(f); !reflect.DeepEqual(ps, []string{"missing or malformed .go-version"}) {
			t.Fatalf("malformed pin %q: %v", value, ps)
		}
	}
	f := fixture()
	delete(f, ".go-version")
	if ps := pinProblems(f); !reflect.DeepEqual(ps, []string{"missing or malformed .go-version"}) {
		t.Fatal(ps)
	}
}
