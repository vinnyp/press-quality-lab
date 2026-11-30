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
	if err != nil || !strings.Contains(string(gate), `PINNED_GO="go$(cat "$(dirname "$0")/.go-version")"`) || gateLiteralVersion(string(gate)) {
		problems = append(problems, "gate must read .go-version")
	}
	if !strings.Contains(string(gate), `[[ "$(go env GOVERSION)" == "$PINNED_GO" ]] || fail`) {
		problems = append(problems, "gate must refuse a different toolchain")
	}
	var files []string
	err = fs.WalkDir(tree, ".github", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && (strings.HasSuffix(path, ".yml") || strings.HasSuffix(path, ".yaml")) {
			files = append(files, path)
		}
		return nil
	})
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
		if regexp.MustCompile(`(?i)["']?go[-_]?version["']?\s*:|go[0-9]+\.[0-9]+|gotoolchain["']?\s*[:=]\s*["']?go[0-9]|golang:`).MatchString(text) {
			problems = append(problems, name+": literal Go version")
		}
		versionFiles := regexp.MustCompile(`(?m)^\s*go-version-file:\s*([^\s#]+)`).FindAllStringSubmatch(text, -1)
		for _, versionFile := range versionFiles {
			if versionFile[1] != ".go-version" {
				problems = append(problems, name+": alternate version file")
			}
		}
		if setupGoMissingFile(text) {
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
	testGoPinAdditionalControls(t)
	fixture := func() fstest.MapFS {
		return fstest.MapFS{
			".go-version": {Data: []byte("1.27.4\n")},
			"gate.sh": {Data: []byte(`PINNED_GO="go$(cat "$(dirname "$0")/.go-version")"
[[ "$(go env GOVERSION)" == "$PINNED_GO" ]] || fail "wrong toolchain"`)},
			".github/workflows/ci.yml": {Data: []byte("uses: actions/setup-go@fixture\ngo-version-file: .go-version\n")},
		}
	}
	if ps := pinProblems(fixture()); len(ps) != 0 {
		t.Fatal(ps)
	}
	for _, name := range []string{"gate.sh", ".github/workflows/ci.yml", ".github/workflows/extra.yml"} {
		f := fixture()
		if name == "gate.sh" {
			f[name] = &fstest.MapFile{Data: []byte(`PINNED_GO="go1.27.4"
[[ "$(go env GOVERSION)" == "$PINNED_GO" ]] || fail "wrong toolchain"`)}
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
	f["gate.sh"].Data = []byte(`PINNED_GO="go$(cat "$(dirname "$0")/.go-version")"`)
	if got := pinProblems(f); !reflect.DeepEqual(got, []string{"gate must refuse a different toolchain"}) {
		t.Fatal(got)
	}
	f = fixture()
	delete(f, ".go-version")
	if ps := pinProblems(f); !reflect.DeepEqual(ps, []string{"missing or malformed .go-version"}) {
		t.Fatal(ps)
	}
}

func gateLiteralVersion(gate string) bool {
	for _, line := range strings.Split(gate, "\n") {
		if strings.HasPrefix(line, "PINNED_GO=") {
			continue
		}

		if regexp.MustCompile(`(^|[^A-Za-z0-9_.])(go)?[0-9]+\.[0-9]+`).MatchString(line) {
			return true
		}
	}
	return false
}

func setupGoMissingFile(text string) bool {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if !strings.Contains(line, "actions/setup-go@") {
			continue
		}
		found := false
		for _, next := range lines[i+1:] {
			if strings.HasPrefix(strings.TrimSpace(next), "- ") || strings.Contains(next, "uses:") {
				break
			}
			if regexp.MustCompile(`go-version-file:\s*\.go-version(?:\s|$)`).MatchString(next) {
				found = true
			}
		}
		if !found {
			return true
		}
	}
	return false
}

func testGoPinAdditionalControls(t *testing.T) {
	for _, tc := range []struct{ name, file, extra, want string }{
		{"nested YAML", ".github/actions/tool/action.yaml", "go-version: 1.27.4\n", "literal Go version"},
		{"double quoted", ".github/actions/tool/action.yml", "\"go-version\": 1.27.4\n", "literal Go version"},
		{"single quoted", ".github/actions/tool/action.yml", "'go_version': 1.27.4\n", "literal Go version"},
		{"bare version", "gate.sh", "OTHER=1.27.4\n", "gate must read .go-version"},
		{"image", ".github/actions/tool/action.yml", "image: golang:latest\n", "literal Go version"},
		{"toolchain", ".github/actions/tool/action.yml", "GOTOOLCHAIN: go1.27.4\n", "literal Go version"},
		{"missing setup version", ".github/actions/tool/action.yml", "uses: actions/setup-go@fixture\n", "missing version file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fstest.MapFS{
				".go-version": {Data: []byte("1.27.4\n")},
				"gate.sh": {Data: []byte(`PINNED_GO="go$(cat "$(dirname "$0")/.go-version")"
[[ "$(go env GOVERSION)" == "$PINNED_GO" ]] || fail`)},
				".github/workflows/ci.yml": {Data: []byte("uses: actions/setup-go@fixture\ngo-version-file: .go-version\n")},
			}
			if got := pinProblems(f); len(got) != 0 {
				t.Fatal(got)
			}
			if f[tc.file] == nil {
				f[tc.file] = &fstest.MapFile{}
			}
			f[tc.file].Data = append(f[tc.file].Data, []byte(tc.extra)...)
			want := tc.want
			if tc.file != "gate.sh" {
				want = tc.file + ": " + want
			}
			if got := pinProblems(f); !reflect.DeepEqual(got, []string{want}) {
				t.Fatalf("got %v want %v", got, []string{want})
			}
		})
	}
}
