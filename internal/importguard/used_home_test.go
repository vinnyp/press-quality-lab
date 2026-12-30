package importguard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// QH25: released callers cannot silently discard workspace provenance.
func TestProductionHomeWorkspaceRequired(t *testing.T) {
	for _, base := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				name := ""
				switch node := n.(type) {
				case *ast.SelectorExpr:
					name = node.Sel.Name // Also reject taking a function value under an alias.
				case *ast.CallExpr:
					if id, ok := node.Fun.(*ast.Ident); ok {
						name = id.Name
					}
				}
				if strings.HasSuffix(name, "Standalone") {
					t.Errorf("%s: standalone home API in production", fset.Position(n.Pos()))
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
