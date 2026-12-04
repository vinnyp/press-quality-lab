package kitpath

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{".", ".."} {
		for _, kit := range []string{Active, Collection10} {
			got := Resolve(directory, kit)
			if !filepath.IsAbs(got) {
				t.Fatalf("relative result: %s", got)
			}
			if _, err := os.Stat(filepath.Join(got, "collection-contract.md")); err != nil {
				t.Fatal(err)
			}
			if got != filepath.Join(root, kit) {
				t.Fatalf("kit %s: %s", kit, got)
			}
		}
	}
}

func TestScriptKitPath(t *testing.T) {
	data, err := os.ReadFile("../../scripts/kitpath.txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != Active {
		t.Fatalf("script kit differs: %s", data)
	}
}

func TestLegacyReferencesArePinned(t *testing.T) {
	data, err := os.ReadFile("legacy-pins.txt")
	if err != nil {
		t.Fatal(err)
	}
	pins := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && !strings.HasPrefix(fields[0], "#") {
			pins[fields[0]] = true
		}
	}
	root := "../.."
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "kitpath."+"Collection11Dir") {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if !pins[filepath.ToSlash(relative)] {
				t.Errorf("legacy reference without pin: %s", relative)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
