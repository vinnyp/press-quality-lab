package kitpath

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{".", ".."} {
		for _, kit := range []string{Current, Collection10} {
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
		if legacyReference(path, data) {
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

func legacyReference(path string, data []byte) bool {
	if filepath.ToSlash(path) == "../../internal/kitpath/kitpath.go" {
		return false
	}
	f, err := parser.ParseFile(token.NewFileSet(), path, data, 0)
	if err != nil {
		return true
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if x.Sel.Name == "Collection11"+"Dir" {
				found = true
			}
		case *ast.BasicLit:
			if x.Kind == token.STRING {
				value, err := strconv.Unquote(x.Value)
				if err == nil && strings.Contains(value, "conformance-collection-"+"1.1") {
					found = true
				}
			}
		}
		return true
	})
	return found
}
func TestLegacyReferenceSpellings(t *testing.T) {
	for _, source := range []string{
		`package sample; import alternate "github.com/vinnyp/press-quality-lab/internal/kitpath"; var _ = alternate.Collection11Dir`,
		`package sample; var _ = "docs/specs/conformance-collection-` + `1.1/cases"`,
	} {
		if !legacyReference("sample.go", []byte(source)) {
			t.Fatal("legacy reference escaped pin check")
		}
	}
	if legacyReference("sample.go", []byte(`package sample; var _ = "current"`)) {
		t.Fatal("unrelated source needs a pin")
	}
}

func TestSteeringScriptKitPath(t *testing.T) {
	if Steering != "docs/specs/steering" || Steering12Dir != "docs/specs/steering-collection-1.2" {
		t.Fatal("current steering path or sealed predecessor changed")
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
