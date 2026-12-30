package specs

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// TestInventory fails closed on a new direct or schema file: it must be a rule
// embedded byte for byte, or one of the few explicitly excluded support files.
func TestInventory(t *testing.T) {
	want := []string{"approved.json"}
	for _, folder := range []string{"judge", "conformance", "steering"} {
		for _, sub := range []string{"", "schema"} {
			dir := filepath.Join(folder, sub)
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				name := e.Name()
				rule := sub == "" && strings.HasSuffix(name, ".md") && name != "CHANGES.md" && name != "CASES.md" || sub == "schema" && strings.HasSuffix(name, ".json")
				if !rule {
					excluded := sub == "" && (name == "CHANGES.md" || name == "CASES.md" || (folder == "judge" || folder == "conformance" || folder == "steering") && (name == "common.py" || name == "runner.py") || folder == "steering" && name == "oracle.py")
					if !excluded {
						t.Errorf("unclassified specification file: %s/%s", dir, name)
					}
					continue
				}
				want = append(want, filepath.ToSlash(filepath.Join(dir, name)))
			}
		}
	}
	var got []string
	err := fs.WalkDir(Files(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			got = append(got, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("embedded files differ\ngot %v\nwant %v", got, want)
	}
	for _, path := range want {
		disk, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		embedded, err := fs.ReadFile(Files(), path)
		if err != nil {
			t.Fatal(err)
		}
		if string(disk) != string(embedded) {
			t.Errorf("embedded bytes differ: %s", path)
		}
	}
}
