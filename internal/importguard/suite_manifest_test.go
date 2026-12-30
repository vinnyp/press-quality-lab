package importguard

import (
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type manifestBudget struct {
	Name, Kind string
	Seconds    float64
}

func durationSeconds(e ast.Expr) (float64, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		v, err := strconv.ParseFloat(e.Value, 64)
		return v, err == nil
	case *ast.SelectorExpr:
		if id, ok := e.X.(*ast.Ident); ok && id.Name == "time" {
			v, ok := map[string]float64{"Second": 1, "Millisecond": 0.001, "Microsecond": 0.000001, "Nanosecond": 0.000000001, "Minute": 60, "Hour": 3600}[e.Sel.Name]
			return v, ok
		}
	case *ast.BinaryExpr:
		a, aok := durationSeconds(e.X)
		b, bok := durationSeconds(e.Y)
		if aok && bok {
			if e.Op == token.MUL {
				return a * b, true
			}
			if e.Op == token.QUO && b != 0 {
				return a / b, true
			}
		}
	case *ast.Ident:
		if e.Obj != nil {
			if decl, ok := e.Obj.Decl.(*ast.ValueSpec); ok && len(decl.Values) == 1 {
				return durationSeconds(decl.Values[0])
			}
		}
	}
	return 0, false
}
func budgetCallProblems(data []byte, budgets []manifestBudget) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "source.go", data, 0)
	if err != nil {
		return nil, err
	}
	table := map[string]manifestBudget{}
	for _, b := range budgets {
		table[b.Name] = b
	}
	var problems []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		name := ""
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			name = fn.Name
		case *ast.SelectorExpr:
			name = fn.Sel.Name
		}
		if name != "scaled" && name != "ScaledForTest" {
			return true
		}
		if len(call.Args) != 2 {
			problems = append(problems, "invalid budget call")
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok {
			return true
		} // Accessor tests exercise dynamic table rows.
		key, err := strconv.Unquote(lit.Value)
		if err != nil {
			problems = append(problems, "invalid budget name")
			return true
		}
		budget, ok := table[key]
		if !ok {
			problems = append(problems, key+": unlisted")
			return true
		}
		if budget.Kind != "scaled" {
			problems = append(problems, key+": fixed budget scaled")
			return true
		}
		seconds, ok := durationSeconds(call.Args[1])
		if !ok || seconds != budget.Seconds {
			problems = append(problems, key+": seconds differ")
		}
		return true
	})
	sort.Strings(problems)
	return problems, nil
}

// QR9: this test checks the clause's behavior.
func TestManifestBudgetCalls(t *testing.T) {
	root := moduleRoot(t)
	data, err := os.ReadFile(filepath.Join(root, kitpath.Certified+"/suite/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct{ Budgets []manifestBudget }
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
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
		problems, err := budgetCallProblems(data, manifest.Budgets)
		if err != nil {
			return err
		}
		if len(problems) > 0 {
			t.Errorf("%s: %v", path, problems)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// QH24's measured bound remains a literal, independently of scaling.
	data, err = os.ReadFile(filepath.Join(root, "internal/confine/controls.go"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := parser.ParseFile(token.NewFileSet(), "controls.go", data, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	ast.Inspect(f, func(n ast.Node) bool {
		if e, ok := n.(*ast.BinaryExpr); ok && e.Op == token.GTR {
			if sel, ok := e.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Elapsed" {
				found++
				seconds, ok := durationSeconds(e.Y)
				if !ok || seconds != 2 {
					t.Errorf("clean_exit_bound changed")
				}
			}
		}
		return true
	})
	if found != 1 {
		t.Fatalf("clean bound sites=%d", found)
	}
	cleanFound, timeoutFound := false, false
	for _, b := range manifest.Budgets {
		if b.Name == "clean_exit_bound" {
			cleanFound = true
		}
		if b.Name == "test_run_timeout" && b.Kind == "fixed" && b.Seconds > 0 {
			timeoutFound = true
		}
		if b.Name == "clean_exit_bound" && (b.Kind != "fixed" || b.Seconds != 2) {
			t.Fatalf("clean budget=%+v", b)
		}
	}
	if !cleanFound || !timeoutFound {
		t.Fatalf("fixed budgets: clean=%t timeout=%t", cleanFound, timeoutFound)
	}
}

// QR9: this test checks the clause's behavior.
func TestManifestBudgetCallControls(t *testing.T) {
	budgets := []manifestBudget{{"wait", "scaled", 5}, {"bound", "fixed", 2}}
	for _, row := range []struct {
		name, call string
		want       []string
	}{
		{"Good", `scaled("wait",5*time.Second)`, nil},
		{"Unlisted", `scaled("missing",5*time.Second)`, []string{"missing: unlisted"}},
		{"Seconds", `scaled("wait",4*time.Second)`, []string{"wait: seconds differ"}},
		{"Fixed", `scaled("bound",2*time.Second)`, []string{"bound: fixed budget scaled"}},
		{"External", `confine.ScaledForTest("missing",time.Second)`, []string{"missing: unlisted"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := budgetCallProblems([]byte("package p;func f(){_="+row.call+"}"), budgets)
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got=%v want=%v err=%v", got, row.want, err)
			}
		})
	}
}

func provenanceReadProblems(data []byte) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "source.go", data, 0)
	if err != nil {
		return nil, err
	}
	names := importAliases(f, "os", "os")
	var problems []string
	ast.Inspect(f, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if fn, ok := call.Fun.(*ast.SelectorExpr); ok {
				if id, ok := fn.X.(*ast.Ident); ok && names[id.Name] && (fn.Sel.Name == "Getenv" || fn.Sel.Name == "LookupEnv") {
					for _, arg := range call.Args {
						if lit, ok := arg.(*ast.BasicLit); ok {
							value, err := strconv.Unquote(lit.Value)
							if err != nil {
								return true
							}
							if value == "PQL_SUITE_PROVENANCE_DIR" {
								problems = append(problems, "provenance environment read")
							}
						}
					}
				}
			}
		}
		return true
	})
	return problems, nil
}

// QR10: this test checks the clause's behavior.
func TestSuiteProvenanceReadBoundary(t *testing.T) {
	root := moduleRoot(t)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if filepath.ToSlash(rel) == "internal/formtest/suitebuild/build.go" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		problems, err := provenanceReadProblems(data)
		if err != nil {
			return err
		}
		if len(problems) > 0 {
			return fmt.Errorf("%s: %v", rel, problems)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		source string
		want   []string
	}{{`package p;import "os";func f(){os.Getenv("OTHER")}`, nil}, {`package p;import "os";func f(){os.Getenv("PQL_SUITE_PROVENANCE_DIR")}`, []string{"provenance environment read"}}, {`package p;import o "os";func f(){o.LookupEnv("PQL_SUITE_PROVENANCE_DIR")}`, []string{"provenance environment read"}}} {
		got, err := provenanceReadProblems([]byte(row.source))
		if err != nil || !reflect.DeepEqual(got, row.want) {
			t.Fatalf("got=%v want=%v err=%v", got, row.want, err)
		}
	}
}

func TestManifestTestPackages(t *testing.T) {
	root := moduleRoot(t)
	data, err := os.ReadFile(filepath.Join(root, kitpath.Certified+"/suite/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Tests []struct{ Package, Test, Role string }
		Roles []struct {
			Role    string
			TagSets [][]string `json:"tag_sets"`
		}
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, test := range manifest.Tests {
		t.Run(test.Test, func(t *testing.T) {
			tags := []string{}
			for _, role := range manifest.Roles {
				if role.Role == test.Role {
					if len(role.TagSets) != 1 {
						t.Fatal("test role tags")
					}
					tags = role.TagSets[0]
				}
			}
			for _, arch := range []string{"arm64", "amd64"} {
				ctx := build.Default
				ctx.GOOS = "darwin"
				ctx.GOARCH = arch
				ctx.CgoEnabled = false
				ctx.BuildTags = tags
				dir := filepath.Join(root, test.Package)
				entries, err := os.ReadDir(dir)
				if err != nil {
					t.Fatal(err)
				}
				found, scaleMain := 0, false
				for _, entry := range entries {
					if !strings.HasSuffix(entry.Name(), "_test.go") {
						continue
					}
					match, err := ctx.MatchFile(dir, entry.Name())
					if err != nil {
						t.Fatal(err)
					}
					if !match {
						continue
					}
					data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
					if err != nil {
						t.Fatal(err)
					}
					f, err := parser.ParseFile(token.NewFileSet(), entry.Name(), data, 0)
					if err != nil {
						t.Fatal(err)
					}
					for _, decl := range f.Decls {
						if fn, ok := decl.(*ast.FuncDecl); ok {
							if fn.Name.Name == test.Test {
								found++
							}
							if fn.Name.Name == "TestMain" {
								ast.Inspect(fn, func(n ast.Node) bool {
									if call, ok := n.(*ast.CallExpr); ok {
										switch fun := call.Fun.(type) {
										case *ast.Ident:
											scaleMain = scaleMain || fun.Name == "configureBudgets"
										case *ast.SelectorExpr:
											scaleMain = scaleMain || fun.Sel.Name == "CheckScale"
										}
									}
									return true
								})
							}
						}
					}
				}
				if found != 1 || !scaleMain {
					t.Fatalf("%s: test declarations=%d scale TestMain=%t", arch, found, scaleMain)
				}
			}
		})
	}
}
