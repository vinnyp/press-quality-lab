package importguard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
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
			if name := strings.ToLower(id.Name); strings.Contains(name, "unbuilt") || strings.Contains(name, "notbuilt") || name == "sentinel" || id.Name == "InvocationLevelBuilt" || (f.Name.Name == "plan" || aliases["."]) && id.Name == "Gap" {
				problems = append(problems, id.Name)
			}
		}
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Gap" {
			if id, ok := sel.X.(*ast.Ident); ok && aliases[id.Name] {
				problems = append(problems, "Gap")
			}
		}
		if decl, ok := n.(*ast.TypeSpec); ok && decl.Name.Name == "Gap" && f.Name.Name != "plan" && !aliases["."] {
			problems = append(problems, "Gap")
		}
		if value, ok := joinedString(n); ok && regexp.MustCompile(`(?i)\b(un|not( yet)? )built\b`).MatchString(value) {
			problems = append(problems, "not built")
			return false
		}
		return true
	})
	return problems, nil
}

func TestNoUnbuiltLevels(t *testing.T) {
	// KTD11: phase close leaves no unbuilt production level, under any build tag.
	visited := map[string]bool{}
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
		visited[filepath.ToSlash(path)] = true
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
	for _, path := range []string{"../../internal/decide/level3.go", "../../internal/confine/service_darwin.go"} {
		if !visited[path] {
			t.Errorf("production walk missed %s", path)
		}
	}
}

func joinedString(n ast.Node) (string, bool) {
	switch x := n.(type) {
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			value, err := strconv.Unquote(x.Value)
			return value, err == nil
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			a, ok := joinedString(x.X)
			b, other := joinedString(x.Y)
			return a + b, ok && other
		}
	}
	return "", false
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
		{"OtherGap", "package p; type Gap struct{}", []string{"Gap"}},
		{"LowerUnbuilt", "package p; type unbuilt struct{}", []string{"unbuilt"}},
		{"UnbuiltLevel", "package p; type UnbuiltLevel struct{}", []string{"UnbuiltLevel"}},
		{"NotBuilt", "package p; type NotBuilt struct{}", []string{"NotBuilt"}},
		{"UpperSentinel", "package p; func Sentinel(){}", []string{"Sentinel"}},
		{"UpperMessage", `package p; var x = "Not built"`, []string{"not built"}},
		{"YetMessage", `package p; var x = "not yet built"`, []string{"not built"}},
		{"UnbuiltMessage", `package p; var x = "unbuilt"`, []string{"not built"}},
		{"JoinedMessage", `package p; var x = "not " + "built"`, []string{"not built"}},
		{"DecideGap", "package decide; type Gap struct{}", []string{"Gap"}},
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
