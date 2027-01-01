package kitpath

import (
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
		for _, kit := range []string{Current} {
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
	data, err := os.ReadFile("../../scripts/current-kitpath.txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != Current {
		t.Fatalf("script kit differs: %s", data)
	}
}

func TestSteeringScriptKitPath(t *testing.T) {
	if Steering != "docs/specs/steering" {
		t.Fatal("current steering path changed")
	}
	data, err := os.ReadFile("../../scripts/steering-kitpath.txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != Steering {
		t.Fatalf("script steering kit differs: %s", data)
	}
	if len(Kits) != 2 || Kits[0].Family != "conformance" || Kits[0].Path != Current || Kits[1].Family != "steering" || Kits[1].Path != Steering {
		t.Fatalf("active kits: %v", Kits)
	}
}
