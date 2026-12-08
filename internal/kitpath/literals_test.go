package kitpath

import (
	"io/fs"
	"os"
	"path"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func legacyLiterals(fsys fs.FS, allowed map[string]bool) ([]string, error) {
	var problems []string
	err := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name == "docs" || strings.HasPrefix(entry.Name(), ".") && name != "." || name == "bin" {
				return fs.SkipDir
			}
			return nil
		}
		switch path.Ext(name) {
		case ".go", ".py", ".sh":
		default:
			return nil
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "conformance-collection-"+"1.1") && !allowed[name] {
			problems = append(problems, name)
		}
		return nil
	})
	return problems, err
}

func TestLegacyKitLiterals(t *testing.T) {
	data, err := os.ReadFile("legacy-literals.txt")
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			allowed[line] = true
		}
	}
	problems, err := legacyLiterals(os.DirFS("../.."), allowed)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("legacy kit literals outside legacy list: %v", problems)
	}
}

func TestLegacyKitLiteralControls(t *testing.T) {
	for _, row := range []struct {
		name    string
		allowed bool
		want    []string
	}{
		{"new", false, []string{"sample.go"}}, {"legacy", true, nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := fstest.MapFS{"sample.go": &fstest.MapFile{Data: []byte("conformance-collection-" + "1.1")}}
			got, err := legacyLiterals(source, map[string]bool{"sample.go": row.allowed})
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %v, %v; want %v", got, err, row.want)
			}
		})
	}
}
