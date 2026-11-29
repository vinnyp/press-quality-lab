package importguard

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func armingProblems(name string, data []byte) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), name, data, 0)
	if err != nil {
		return nil, err
	}
	var problems []string
	selector := name == "grade_released.go" || name == "grade_scripted.go"
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		caller := ""
		if ok {
			caller = fn.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "setProductionBuilder" {
				if fn != nil && id == fn.Name {
					return true
				}
				if caller != "main" {
					problems = append(problems, "arming reference outside main")
				}
			}
			if a, ok := n.(*ast.AssignStmt); ok {
				for _, lhs := range a.Lhs {
					if id, ok := lhs.(*ast.Ident); ok && id.Name == "productionBuilder" && (!selector || caller != "setProductionBuilder") {
						problems = append(problems, "builder assignment outside selector")
					}
				}
			}
			if v, ok := n.(*ast.ValueSpec); ok && len(v.Values) > 0 {
				for _, id := range v.Names {
					if id.Name == "productionBuilder" {
						problems = append(problems, "builder initializer")
					}
				}
			}
			return true
		})
	}
	sort.Strings(problems)
	return problems, nil
}

func TestPR16ArmingGuard(t *testing.T) {
	// KTD19: only main arms the builder, and only the two selectors assign it.
	entries, err := os.ReadDir("../../cmd/pql")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join("../../cmd/pql", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		p, err := armingProblems(e.Name(), data)
		if err != nil || len(p) > 0 {
			t.Fatalf("%s: %v %v", e.Name(), p, err)
		}
	}
	for _, row := range []struct {
		name, file, body string
		want             []string
	}{
		{"Main", "main.go", "func main(){setProductionBuilder()}", nil},
		{"Selector", "grade_released.go", "func setProductionBuilder(){productionBuilder=nil}", nil},
		{"Reference", "other.go", "func run(){setProductionBuilder()}", []string{"arming reference outside main"}},
		{"Assignment", "other.go", "func run(){productionBuilder=nil}", []string{"builder assignment outside selector"}},
		{"Initializer", "grade.go", "var productionBuilder = builder", []string{"builder initializer"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := armingProblems(row.file, []byte("package main\n"+row.body))
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("%v %v", got, err)
			}
		})
	}
}

// Reviewed process-test files are pinned so a changed argument, helper, or new
// subprocess site requires a fresh safety review. This deliberately covers more
// than grade/anchor. Untagged grades use runner_test.go's --verifier scripted;
// cmd/pql's process tests run hidden modes, judge, create, help or invalid input.
// macos_evidence is excluded: those tests explicitly authorize the real builder.
var reviewedProcessTests = map[string]string{
	"cmd/pql/create_test.go":                     "7800ded31f1b7ef5456ba266e683e6ba304e773c7e875bd32a40c5442ba1658f",
	"cmd/pql/hidden_darwin_test.go":              "d2e66d72ad94d8661fb9aca9660ed564b2551d7137270c6c5bddcf5438a91112",
	"cmd/pql/hidden_selftest_darwin_test.go":     "7383f99326b3013b444d991d25051a2a699941fe5184a8a5d30ffc8e5a95fa96",
	"cmd/pql/hidden_selftest_test.go":            "8734be4fe52b4ff1780b7f23326d1b77d36b42ba4ac01598069f71f0e1c904e1",
	"cmd/pql/hidden_test.go":                     "b195845cf720ee25d8fb4f27d4ec85d970e646e80c23489dc7365dae1c4fb5ae",
	"cmd/pql/initlist_test.go":                   "5330419b6458ce39549431c7401baaeb7e277358d9b270573dca5afbb568bed8",
	"cmd/pql/main_test.go":                       "c0ef8876877bf3a6edf3da85ab384795d817916b396a1020c17c4104625dd077",
	"cmd/pql/pipeline_test.go":                   "da6404096ec5108cd1ca8c33358db5658b0a317512eefa163475acd5ed675061",
	"cmd/pql/source_release_test.go":             "8f50d54d3576e433ab2fa36376f25af18e993d8bbb30948fe95e2bc897ccae1c",
	"internal/collectionkit/subject_test.go":     "f6c1ea8cbdf5b1c067dedbfe4eb3efc4289244f8fa73acbc99867f3192411cff",
	"internal/corpusrunner/controls_test.go":     "f8532feb475236341c80bc12813fd6516bf078261aaba9f35c32ddd64d794bf7",
	"internal/corpusrunner/placeholders_test.go": "714172ee99cbe8d32733b7c0ee7eb00b4574c6c8d5a6b3470b6ba53e3d7a3f7a",
	"internal/corpusrunner/runner_test.go":       "f21ab010f0bd1c9da5cad419dc027fcc69f14c5b8f1305cd9db2a60d4d0c395c",
	"internal/docrefs/ledger_test.go":            "69dae0bc6a5738980a1c39fcd26b107b22ca5c1b00dfbb4a626f1ad978d715ba",
	"internal/formtest/form_test.go":             "260b857c3f433af48a36ae6dd025a2239e8ff7bcb0e88df1f41fcda8a6673db9",
	"internal/importguard/gate_test.go":          "cf3796e2a5283c67da7a29967077d2920569855f97b7d858ca7ac462b8921bf4",
	"internal/importguard/importguard_test.go":   "b9b080e61454d5082004d32163a919ae1c7bf821130f404fb20bb7977d43a985",
	"internal/importguard/outcomes_test.go":      "4c4d720a6ff952d304437c9fd8c5507382dcd93dbcec6df778ad8ce07d5e1937",
	"internal/judge/review_round3_test.go":       "d797481a7e9cba8096944408c1e67a008026a4bfecbff702caac90d390635e7e",
}

func processTestDigest(data []byte) (string, bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "test.go", data, parser.ParseComments)
	if err != nil {
		return "", false, err
	}
	for _, line := range strings.Split(string(data[:f.Package-1]), "\n") {
		if strings.HasPrefix(line, "//go:build ") {
			expr, err := constraint.Parse(line)
			if err != nil {
				return "", false, err
			}
			if requiresMacOSEvidence(expr) {
				return "", false, nil
			}
		}
	}
	aliases := map[string]bool{}
	for _, imp := range f.Imports {
		if imp.Path.Value == `"os/exec"` {
			name := "exec"
			if imp.Name != nil {
				name = imp.Name.Name
			}
			aliases[name] = true
		}
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if ok && aliases[id.Name] && (sel.Sel.Name == "Command" || sel.Sel.Name == "CommandContext") {
			found = true
		}
		return true
	})
	return fmt.Sprintf("%x", sha256.Sum256(data)), found, nil
}

func TestPR16BuiltCommandSafetyInventory(t *testing.T) {
	// KTD19: every subprocess test is reviewed; unknown or changed sites fail closed.
	seen := map[string]string{}
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		digest, found, err := processTestDigest(data)
		if err != nil {
			return err
		}
		if found {
			name := filepath.ToSlash(strings.TrimPrefix(path, "../../"))
			seen[name] = digest
			if reviewedProcessTests[name] != digest {
				t.Errorf("unreviewed process test %s digest %s", name, digest)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(seen, reviewedProcessTests) {
		t.Fatal("process-test inventory differs")
	}
}

func TestPR16ProcessInventoryControl(t *testing.T) {
	// KTD19: a new built grade without a scripted verifier cannot escape inventory.
	safe := []byte("// macos_evidence mentioned in an ordinary comment is untagged.\npackage p\nimport e \"os/exec\"\nfunc test(){e.Command(binary,\"grade\",\"subject\",\"--verifier\",\"scripted\")}")
	digest, found, err := processTestDigest(safe)
	if err != nil || !found {
		t.Fatalf("positive %t %v", found, err)
	}
	unsafe := []byte(strings.ReplaceAll(string(safe), ",\"--verifier\",\"scripted\"", ""))
	changed, found, err := processTestDigest(unsafe)
	if err != nil || !found || changed == digest {
		t.Fatalf("unsafe process escaped inventory %t %v", found, err)
	}
}

func requiresMacOSEvidence(expr constraint.Expr) bool {
	switch e := expr.(type) {
	case *constraint.TagExpr:
		return e.Tag == "macos_evidence"
	case *constraint.AndExpr:
		return requiresMacOSEvidence(e.X) || requiresMacOSEvidence(e.Y)
	case *constraint.OrExpr:
		return requiresMacOSEvidence(e.X) && requiresMacOSEvidence(e.Y)
	case *constraint.NotExpr:
		return false
	}
	return false
}
