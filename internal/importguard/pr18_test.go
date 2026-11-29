package importguard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func unbuiltProblems(data []byte) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "source.go", data, 0)
	if err != nil {
		return nil, err
	}
	aliases := importAliases(f, "github.com/vinnyp/press-quality-lab/internal/plan", "plan")
	var problems []string
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if id.Name == "Unbuilt" || id.Name == "sentinel" || id.Name == "InvocationLevelBuilt" || (f.Name.Name == "plan" || aliases["."]) && id.Name == "Gap" {
				problems = append(problems, id.Name)
			}
		}
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Gap" {
			if id, ok := sel.X.(*ast.Ident); ok && aliases[id.Name] {
				problems = append(problems, "Gap")
			}
		}
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			value, err := strconv.Unquote(lit.Value)
			if err == nil && strings.Contains(value, "not built") {
				problems = append(problems, "not built")
			}
		}
		return true
	})
	return problems, nil
}

func TestNoUnbuiltLevels(t *testing.T) {
	// KTD11: phase close leaves no unbuilt production level, under any build tag.
	err := filepath.WalkDir("../..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		problems, err := unbuiltProblems(data)
		if err != nil {
			return err
		}
		if len(problems) != 0 {
			t.Errorf("%s: %v", path, problems)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNoUnbuiltControls(t *testing.T) {
	// KTD11: each forbidden syntax form must be caught without rejecting ordinary code.
	for _, row := range []struct {
		name, source string
		want         []string
	}{
		{"Clean", "package p; type Built struct{}", nil},
		{"Unbuilt", "package p; type Unbuilt struct{}", []string{"Unbuilt"}},
		{"Sentinel", "package p; func sentinel(){}", []string{"sentinel"}},
		{"Invocation", "package p; var x = decide.InvocationLevelBuilt", []string{"InvocationLevelBuilt"}},
		{"PlanGap", "package plan; type Gap struct{}", []string{"Gap"}},
		{"PlanGapUse", `package p; import p "github.com/vinnyp/press-quality-lab/internal/plan"; var x p.Gap`, []string{"Gap"}},
		{"PlanGapDotUse", `package p; import . "github.com/vinnyp/press-quality-lab/internal/plan"; var x Gap`, []string{"Gap"}},
		{"OtherGap", "package p; type Gap struct{}", nil},
		{"Message", "package p; var x = `level not built`", []string{"not built"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := unbuiltProblems([]byte(row.source))
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %v %v want %v", got, err, row.want)
			}
		})
	}
}
