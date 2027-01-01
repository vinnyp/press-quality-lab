package decide

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// QO1: decisions and observations hold no retired execution mechanism names.
func mechanismNames(source []byte) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "source.go", source, 0)
	if err != nil {
		return nil, err
	}
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		var value string
		switch x := n.(type) {
		case *ast.Ident:
			value = x.Name
		case *ast.BasicLit:
			if x.Kind == token.STRING {
				value, err = strconv.Unquote(x.Value)
			}
		}
		lower := strings.ToLower(value)
		for _, word := range []string{"confin", "sandbox", "launcher", "certif"} {
			if strings.Contains(lower, word) {
				found = append(found, value)
				break
			}
		}
		return true
	})
	return found, err
}

func TestDecisionObservationNames(t *testing.T) {
	for _, directory := range []string{".", "../observe"} {
		entries, err := os.ReadDir(directory)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			count++
			path := filepath.Join(directory, entry.Name())
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			names, err := mechanismNames(data)
			if err != nil {
				t.Fatal(err)
			}
			if len(names) != 0 {
				t.Errorf("%s: retired names %q", path, names)
			}
		}
		if count == 0 {
			t.Fatalf("no production files in %s", directory)
		}
	}
}

func TestMechanismNamesControls(t *testing.T) {
	for _, value := range []string{"ConFinement", "SANDBOX", "Launcher", "certified", "unconfined"} {
		for _, source := range []string{
			"package sample; var " + value + " int",
			"package sample; type Sample struct { " + value + " int }",
			"package sample; var sample = " + strconv.Quote(value),
		} {
			got, err := mechanismNames([]byte(source))
			if err != nil || len(got) != 1 || got[0] != value {
				t.Fatalf("%s: got %q, %v", source, got, err)
			}
		}
	}
	got, err := mechanismNames([]byte("package sample; var ordinary = `current`"))
	if err != nil || len(got) != 0 {
		t.Fatalf("control: %q, %v", got, err)
	}
}
