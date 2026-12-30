package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// Keep these witnesses tied to the published tests: changing their repetition,
// fresh-home setup or per-observation assertions requires revisiting QR9.
func TestSingleRunWitnesses(t *testing.T) {
	root := "../.."
	data, err := os.ReadFile(filepath.Join(root, kitpath.Certified, "suite/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := parseManifest(data, 1)
	if err != nil {
		t.Fatal(err)
	}
	witnesses := map[string]struct {
		file      string
		fragments []string
	}{
		"TestMacOSNecessity": {"internal/confine/necessity_evidence_darwin_test.go", []string{
			"s := newNecessityScenario(t, binary, computation)", "for repeat := range 25 {", "if repeat > 0 {\n\t\t\t\t\t\t\ts.refreshDecoy(t)",
			"files, err := s.w.PrepareSelfTest()", "s.files = files", "s.inv = selfTestInvocation(s.inv, files, s.w)",
			"if !necessityProductionPassed(computation, control)", "if err != nil || len(problems) != 0",
			"if necessityProductionPassed(computation, runs)", "if err != nil || !slices.Equal(problems, grant.programs)",
			"if slices.Contains(grant.programs, name) && !necessityReturned(name, runs[i])",
		}},
		"TestMacOSRealCorpus_QH2_QE9_QE19": {"internal/corpusrunner/real_evidence_darwin_test.go", []string{
			"const realRepeats = 25", "for repeat := range realRepeats {", "l := caseassembly.Assemble(t, realKit, source, c)",
			"if homes[l.Home] {", "homes[l.Home] = true", "if passed != 25 {", "passed++",
		}},
	}
	seen := map[string]bool{}
	for _, test := range m.Tests {
		if test.Runs != 1 {
			continue
		}
		w, ok := witnesses[test.Test]
		if !ok || test.Package != filepath.ToSlash(filepath.Dir(w.file)) {
			t.Fatalf("no repetition witness for %s", test.ID)
		}
		source, err := os.ReadFile(filepath.Join(root, w.file))
		if err != nil {
			t.Fatal(err)
		}
		if missing := missingRepetitionWitnesses(t, w.file, source, test.Test, w.fragments); len(missing) != 0 {
			t.Fatalf("%s missing %q", test.ID, missing)
		}
		mutations := [][2]string{{"for repeat := range 25 {", "for repeat := range 1 {"}, {"s.files = files", "s.files = s.files"}, {"if err != nil || !slices.Equal(problems, grant.programs)", "if false"}}
		if test.Test == "TestMacOSRealCorpus_QH2_QE9_QE19" {
			mutations = [][2]string{{"for repeat := range realRepeats {", "for repeat := range 1 {"}, {"if homes[l.Home] {", "if false {"}, {"if passed != 25 {", "if false {"}}
		}
		for _, mutation := range mutations {
			mutant := strings.Replace(string(source), mutation[0], mutation[1], 1)
			if mutant == string(source) {
				t.Fatalf("mutation target missing: %q", mutation[0])
			}
			if missing := missingRepetitionWitnesses(t, w.file, []byte(mutant), test.Test, w.fragments); len(missing) == 0 {
				t.Fatalf("%s accepted mutation %q", test.ID, mutation)
			}
		}
		loggingOnly := strings.ReplaceAll(strings.ReplaceAll(string(source), "t.Fatalf(", "t.Logf("), "t.Fatal(", "t.Log(")
		if missing := missingRepetitionWitnesses(t, w.file, []byte(loggingOnly), test.Test, w.fragments); len(missing) == 0 {
			t.Fatalf("%s accepted assertions that only log", test.ID)
		}

		seen[test.Test] = true
	}
	if len(seen) != len(witnesses) {
		t.Fatalf("single-run tests=%v", seen)
	}
}

func missingRepetitionWitnesses(t *testing.T, file string, source []byte, test string, fragments []string) []string {
	t.Helper()
	fset := token.NewFileSet()
	tree, err := parser.ParseFile(fset, file, source, 0)
	if err != nil {
		return []string{"invalid source"}
	}
	bodies := map[string]string{}
	for _, decl := range tree.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
			bodies[fn.Name.Name] = string(source[fset.Position(fn.Body.Pos()).Offset:fset.Position(fn.Body.End()).Offset])
		}
	}
	var missing []string
	for _, fragment := range fragments {
		scope := bodies[test]
		if strings.HasPrefix(fragment, "const ") {
			scope = string(source)
		}
		if strings.HasPrefix(fragment, "files, err := s.w.") || strings.HasPrefix(fragment, "s.files =") || strings.HasPrefix(fragment, "s.inv =") {
			scope = bodies["refreshDecoy"]
		}
		if strings.HasPrefix(fragment, "if ") && !strings.HasPrefix(fragment, "if repeat >") {
			fails := false
			ast.Inspect(tree, func(node ast.Node) bool {
				branch, ok := node.(*ast.IfStmt)
				if !ok {
					return true
				}
				start, end := fset.Position(branch.Pos()).Offset, fset.Position(branch.Body.Lbrace).Offset
				if !strings.HasPrefix(strings.TrimSpace(string(source[start:end]))+" {", fragment) || !strings.Contains(scope, string(source[start:end])) {
					return true
				}
				ast.Inspect(branch.Body, func(node ast.Node) bool {
					call, ok := node.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					receiver, ok := sel.X.(*ast.Ident)
					if ok && receiver.Name == "t" && (sel.Sel.Name == "Fatal" || sel.Sel.Name == "Fatalf") {
						fails = true
					}
					return true
				})
				return true
			})
			if !fails {
				missing = append(missing, "failing assertion: "+fragment)
			}
		}
		if !strings.Contains(scope, fragment) {
			missing = append(missing, fragment)
		}
	}
	return missing
}
