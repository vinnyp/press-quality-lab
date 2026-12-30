package confine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// ScaledForTest exposes the same accessor to external package tests only.
var ScaledForTest = scaled

func configureBudgets(raw string, data []byte) error {
	scale, err := strconv.Atoi(raw)
	if err != nil {
		return fmt.Errorf("suite budget: invalid scale")
	}
	var manifest struct {
		Scales  []int `json:"scales"`
		Budgets []struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"budgets"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("suite budget: invalid manifest")
	}
	allowed := false
	for _, v := range manifest.Scales {
		allowed = allowed || v == scale
	}
	if !allowed || scale < 1 || scale > 16 {
		return fmt.Errorf("suite budget: invalid scale")
	}
	kinds := map[string]string{}
	for _, b := range manifest.Budgets {
		if _, ok := kinds[b.Name]; ok {
			return fmt.Errorf("suite budget: repeated budget name")
		}
		if b.Kind != "scaled" && b.Kind != "fixed" {
			return fmt.Errorf("suite budget: invalid kind")
		}
		kinds[b.Name] = b.Kind
	}
	budgetScale, budgetKinds = scale, kinds
	return nil
}

func TestMain(m *testing.M) {
	if raw, set := os.LookupEnv("PQL_SUITE_SCALE"); set {
		_, file, _, ok := runtime.Caller(0)
		if !ok {
			fmt.Fprintln(os.Stderr, "suite budget: source unavailable")
			os.Exit(1)
		}
		data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../..", kitpath.Certified, "suite/manifest.json"))
		if err == nil {
			err = configureBudgets(raw, data)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

// QR9: this test checks the clause's behavior.
func TestBudgetScale(t *testing.T) {
	oldScale, oldKinds := budgetScale, budgetKinds
	t.Cleanup(func() { budgetScale, budgetKinds = oldScale, oldKinds })
	const manifest = `{"scales":[1,2,4,16],"budgets":[{"name":"wait","kind":"scaled"},{"name":"bound","kind":"fixed"}]}`
	if err := configureBudgets("16", []byte(manifest)); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name string
		want time.Duration
	}{{"wait", 16 * time.Second}, {"bound", time.Second}, {"unlisted", time.Second}} {
		t.Run(row.name, func(t *testing.T) {
			if got := scaled(row.name, time.Second); got != row.want {
				t.Fatalf("got %v want %v", got, row.want)
			}
		})
	}
	for _, raw := range []string{"", "bad", "0", "3", "17"} {
		if err := configureBudgets(raw, []byte(manifest)); err == nil || err.Error() != "suite budget: invalid scale" {
			t.Fatalf("scale %q: %v", raw, err)
		}
	}
	if err := configureBudgets("4", []byte(`{"scales":[4],"budgets":[{"name":"wait","kind":"scaled"},{"name":"wait","kind":"fixed"}]}`)); err == nil || err.Error() != "suite budget: repeated budget name" {
		t.Fatalf("%v", err)
	}
}

func TestReleaseBudgetDefaultsIgnoreEnvironment(t *testing.T) {
	oldScale, oldKinds := budgetScale, budgetKinds
	t.Cleanup(func() { budgetScale, budgetKinds = oldScale, oldKinds })
	if _, set := os.LookupEnv("PQL_SUITE_SCALE"); !set && (oldScale != 1 || oldKinds != nil) {
		t.Fatalf("release budget defaults: scale=%d kinds=%v", oldScale, oldKinds)
	}
	budgetScale, budgetKinds = 1, nil
	for _, raw := range []string{"", "4", "invalid"} {
		t.Setenv("PQL_SUITE_SCALE", raw)
		for _, row := range []struct {
			name     string
			duration time.Duration
		}{{"control_timeout", 10 * time.Second}, {"clean_exit_bound", 2 * time.Second}, {"invocation_timeout", 7 * time.Second}} {
			if got := scaled(row.name, row.duration); got != row.duration {
				t.Fatalf("%s with %q: %v", row.name, raw, got)
			}
		}
	}
}

func TestDeclaredBudgetUnscaled(t *testing.T) {
	// Guard the production assignment for every subject value without launching a sandbox.
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "source_darwin.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	ast.Inspect(file, func(n ast.Node) bool {
		assignment, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, lhs := range assignment.Lhs {
			selector, ok := lhs.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "Budget" {
				continue
			}
			var data bytes.Buffer
			if err := format.Node(&data, fset, assignment.Rhs[i]); err != nil {
				t.Fatal(err)
			}
			if data.String() != "time.Duration(spec.BudgetSeconds) * time.Second" {
				t.Fatalf("subject budget changed: %s", data.String())
			}
			found++
		}
		return true
	})
	if found != 1 {
		t.Fatalf("found %d subject budget assignments", found)
	}
}
