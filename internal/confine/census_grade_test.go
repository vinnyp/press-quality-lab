package confine

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func TestCensusNeverInGradeComposition(t *testing.T) {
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

// A census start is confined to its suite implementation. Scan identifiers and
// literal mode bytes, including aliases and function values, in all grade code.
func censusGradeReferences(path string, data []byte) ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, data, 0)
	if err != nil {
		return nil, err
	}
	var problems []string
	ast.Inspect(file, func(node ast.Node) bool {
		if id, ok := node.(*ast.Ident); ok {
			switch id.Name {
			case "RunCensus", "runCensusProfile", "CensusMode", "CensusHidden", "censusQuery":
				problems = append(problems, id.Name)
			}
		}
		if literal, ok := node.(*ast.BasicLit); ok && strings.Contains(literal.Value, "__pql_census") {
			problems = append(problems, "literal census mode")
		}
		return true
	})
	return problems, nil
}

func TestCensusNeverInGradeSources(t *testing.T) {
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
		relative := filepath.ToSlash(strings.TrimPrefix(path, "../../"))
		// Hidden dispatch is an explicit CLI entry point, before grade parsing.
		if relative == "cmd/pql/hidden.go" || relative == "internal/confine/hidden.go" || strings.HasPrefix(relative, "internal/confine/census") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		problems, err := censusGradeReferences(path, data)
		if err != nil {
			return err
		}
		if len(problems) != 0 {
			t.Errorf("%s: %v", relative, problems)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCensusGradeReferenceGuard(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   string
	}{
		{"package p; func f(){RunCensus()}", "RunCensus"},
		{"package p; var f = c.RunCensus", "RunCensus"},
		{"package p; var mode = CensusMode", "CensusMode"},
		{"package p; var mode = \"__pql_census\"", "literal census mode"},
	} {
		problems, err := censusGradeReferences("synthetic.go", []byte(tc.source))
		if err != nil || len(problems) != 1 || problems[0] != tc.want {
			t.Fatalf("%v %v", problems, err)
		}
	}
	problems, err := censusGradeReferences("synthetic.go", []byte("package p; func f(){RunControlSuite()}"))
	if err != nil || len(problems) != 0 {
		t.Fatalf("positive %v %v", problems, err)
	}
}
