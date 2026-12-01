package confine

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

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// QH9, QH32: this test checks the clause's behavior.
func TestCensusNeverInGateProbeComposition(t *testing.T) {
	starts, census, suites := 0, 0, 0
	subject := Invocation{Paths: Paths{Values: map[string]string{}}}
	computation := subject
	computation.Computation = true
	_, _, _, err := controlsFromVariants(observe.Controls{PrivateCopyUnchanged: true}, subject, computation, "/controls/home", "/controls/absent", func(inv Invocation) (observe.Run, error) {
		starts++
		if len(inv.Words) > 0 && inv.Words[0] == CensusMode {
			census++
		}
		return observe.Run{Markers: observe.Markers{Confinement: true}}, nil
	}, func() (ControlFacts, error) { suites++; return ControlFacts{}, nil }, nil)
	if err != nil || starts != 2 || census != 0 || suites != 1 {
		t.Fatalf("starts=%d census=%d suites=%d err=%v", starts, census, suites, err)
	}
}

// Collect declarations from every census implementation, including new wrappers.
func censusDeclarations(sources map[string][]byte) (map[string]bool, error) {
	names := map[string]bool{}
	for path, data := range sources {
		if !strings.HasPrefix(filepath.Base(path), "census") || strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, data, 0)
		if err != nil {
			return nil, err
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					names[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch v := spec.(type) {
					case *ast.TypeSpec:
						names[v.Name.Name] = true
					case *ast.ValueSpec:
						for _, n := range v.Names {
							names[n.Name] = true
						}
					}
				}
			}
		}
	}
	return names, nil
}

func censusGradeReferences(path string, data []byte, names map[string]bool) ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, data, 0)
	if err != nil {
		return nil, err
	}
	var problems []string
	// Resolve string constants, including concatenation through another constant.
	constants := map[string]string{"HiddenPrefix": "__pql_"}
	var value func(ast.Expr) (string, bool)
	value = func(e ast.Expr) (string, bool) {
		switch v := e.(type) {
		case *ast.BasicLit:
			if v.Kind == token.STRING {
				s, err := strconv.Unquote(v.Value)
				return s, err == nil
			}
		case *ast.Ident:
			s, ok := constants[v.Name]
			return s, ok
		case *ast.SelectorExpr:
			s, ok := constants[v.Sel.Name]
			return s, ok
		case *ast.ParenExpr:
			return value(v.X)
		case *ast.BinaryExpr:
			if v.Op == token.ADD {
				a, ok := value(v.X)
				b, yes := value(v.Y)
				return a + b, ok && yes
			}
		}
		return "", false
	}
	var specs int
	ast.Inspect(file, func(n ast.Node) bool {
		if _, ok := n.(*ast.ValueSpec); ok {
			specs++
		}
		return true
	})
	for range specs + 1 {
		ast.Inspect(file, func(n ast.Node) bool {
			if d, ok := n.(*ast.GenDecl); ok && d.Tok == token.CONST {
				for _, spec := range d.Specs {
					v, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, e := range v.Values {
						if i < len(v.Names) {
							if s, ok := value(e); ok {
								constants[v.Names[i].Name] = s
							}
						}
					}
				}
			}
			return true
		})
	}
	ast.Inspect(file, func(node ast.Node) bool {
		if id, ok := node.(*ast.Ident); ok && names[id.Name] {
			if !censusReferenceAllowed(path, id.Name) {
				problems = append(problems, id.Name)
			}
		}
		if e, ok := node.(ast.Expr); ok {
			if _, identifier := e.(*ast.Ident); identifier {
				return true
			}
			if s, yes := value(e); yes && s == "__pql_census" {
				problems = append(problems, "census mode")
				return false
			}
		}
		return true
	})
	return problems, nil
}

// QH9, QH32: this test checks the clause's behavior.
func TestCensusNeverInGradeSources(t *testing.T) {
	sources := map[string][]byte{}
	for _, root := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sources[filepath.ToSlash(strings.TrimPrefix(path, "../../"))] = data
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	names, err := censusDeclarations(sources)
	if err != nil {
		t.Fatal(err)
	}
	for path, data := range sources {
		if strings.HasPrefix(filepath.Base(path), "census") {
			continue
		}
		problems, err := censusGradeReferences(path, data, names)
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) > 0 {
			t.Errorf("%s: %v", path, problems)
		}
	}
}

// QH32: this test checks the clause's behavior.
func TestCensusGradeReferenceGuard(t *testing.T) {
	sources := map[string][]byte{"internal/confine/census_wrapper.go": []byte("package p; const C = 1; var V int; type T int; func censusWrapper(){RunCensus()}; func RunCensus(){}; func CensusHidden(){}; func ValidCensusOperation(){}")}
	names, err := censusDeclarations(sources)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, map[string]bool{"C": true, "V": true, "T": true, "censusWrapper": true, "RunCensus": true, "CensusHidden": true, "ValidCensusOperation": true}) {
		t.Fatal(names)
	}
	for _, tc := range []struct {
		name, path, source string
		want               []string
	}{
		{"Wrapper", "internal/confine/controls_darwin.go", "package p; func RunControlSuite(){censusWrapper()}", []string{"censusWrapper"}},
		{"Alias", "internal/other.go", "package p; var f = c.RunCensus", []string{"RunCensus"}},
		{"Literal", "internal/other.go", `package p; const mode = "__pql_census"`, []string{"census mode"}},
		{"Built", "internal/other.go", `package p; const mode = HiddenPrefix + "census"`, []string{"census mode"}},
		{"CLIAllowed", "cmd/pql/hidden.go", "package p; func f(){c.CensusHidden();c.ValidCensusOperation()}", nil},
		{"CLIWrapper", "cmd/pql/hidden.go", "package p; func f(){c.censusWrapper()}", []string{"censusWrapper"}},
		{"Type", "internal/other.go", "package p; var x T", []string{"T"}},
		{"Variable", "internal/other.go", "package p; var x = V", []string{"V"}},
		{"Constant", "internal/other.go", "package p; var x = C", []string{"C"}},
		{"Allowed", "internal/other.go", "package p; func f(){RunControlSuite()}", nil},
		{"SuiteCatalog", "cmd/pql-suite/run.go", "package p; func f(){c.LoadCensusCatalog()}", nil},
		{"SuiteRun", "cmd/pql-suite/run.go", "package p; func f(){c.RunCensus()}", []string{"RunCensus"}},
		{"SuiteHidden", "cmd/pql-suite/run.go", "package p; func f(){c.CensusHidden()}", []string{"CensusHidden"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := censusGradeReferences(tc.path, []byte(tc.source), names)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("%v %v", got, err)
			}
		})
	}
}

// censusReferenceAllowed names the only census declarations code outside the
// census files may use: the CLI's hidden dispatch, and the suite runner, which
// reads the catalog to check the census test's unknown names (QR11) and never
// starts a census itself.
func censusReferenceAllowed(path, name string) bool {
	switch {
	case path == "cmd/pql/hidden.go":
		return name == "CensusHidden" || name == "ValidCensusOperation"
	case strings.HasPrefix(path, "cmd/pql-suite/"):
		return name == "LoadCensusCatalog" || name == "CensusCatalog" || name == "CensusCatalogEntry"
	}
	return false
}
