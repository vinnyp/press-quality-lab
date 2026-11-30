package kitpath

import (
	"os"
	"path/filepath"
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
