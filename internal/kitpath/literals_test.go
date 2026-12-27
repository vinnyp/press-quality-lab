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

func legacyLiterals(fsys fs.FS, allowed map[string]bool, version string) ([]string, error) {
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
		if strings.Contains(string(data), legacyKitName(version)) && !allowed[name] {
			problems = append(problems, name)
		}
		return nil
	})
	return problems, err
}

func TestLegacyKitLiterals(t *testing.T) {
	for _, version := range []string{"1.1", "1.2", "1.3", "1.4", "steering-1.0", "steering-1.1"} {
		t.Run(strings.NewReplacer(".", "_", "-", "_").Replace(version), func(t *testing.T) {
			testLegacyKitLiterals(t, version)
		})
	}
}

func testLegacyKitLiterals(t *testing.T, version string) {
	data, err := os.ReadFile(map[string]string{"1.1": "legacy-literals.txt", "1.2": "legacy-literals-1.2.txt", "1.3": "legacy-literals-1.3.txt", "steering-1.0": "legacy-steering-literals-1.0.txt", "1.4": "legacy-literals-1.4.txt", "steering-1.1": "legacy-steering-literals-1.1.txt"}[version])
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			allowed[line] = true
		}
	}
	problems, err := legacyLiterals(os.DirFS("../.."), allowed, version)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("legacy kit literals outside legacy list: %v", problems)
	}
}

func TestLegacyKitLiteralControls(t *testing.T) {
	for _, version := range []string{"1.1", "1.2", "1.3", "1.4", "steering-1.0", "steering-1.1"} {
		t.Run(strings.NewReplacer(".", "_", "-", "_").Replace(version), func(t *testing.T) {
			testLegacyKitLiteralControls(t, version)
		})
	}
}

func testLegacyKitLiteralControls(t *testing.T, version string) {
	for _, row := range []struct {
		name    string
		allowed bool
		want    []string
	}{
		{"new", false, []string{"sample.go"}}, {"legacy", true, nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := fstest.MapFS{"sample.go": &fstest.MapFile{Data: []byte(legacyKitName(version))}}
			got, err := legacyLiterals(source, map[string]bool{"sample.go": row.allowed}, version)
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %v, %v; want %v", got, err, row.want)
			}
		})
	}
}

func legacyKitName(version string) string {
	if strings.HasPrefix(version, "steering-") {
		return "steering-collection-" + strings.TrimPrefix(version, "steering-")
	}
	return "conformance-collection-" + version
}
