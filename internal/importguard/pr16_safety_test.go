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

func armingProblems(name string, data []byte, siblings ...*ast.File) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), name, data, 0)
	if err != nil {
		return nil, err
	}
	var problems []string
	aliases := importAliases(f, "github.com/vinnyp/press-quality-lab/internal/confine", "confine")
	bare := aliases["."]
	selector := name == "grade_released.go" || name == "grade_scripted.go"
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		caller := ""
		if ok {
			caller = fn.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && bare && (id.Name == "ProductionBuilder" || id.Name == "BuildDarwinSource") && (!selector || caller != "setProductionBuilder" || fn.Recv != nil) {
				problems = append(problems, "production selector outside arming function")
			}
			if sel, ok := n.(*ast.SelectorExpr); ok && builderSelector(sel, aliases) && (!selector || caller != "setProductionBuilder" || fn.Recv != nil) {
				problems = append(problems, "production selector outside arming function")
			}
			if a, ok := n.(*ast.AssignStmt); ok {
				for i, lhs := range a.Lhs {
					if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == "Builder" {
						if i >= len(a.Rhs) || !productionBuilderValue(a.Rhs[i]) {
							problems = append(problems, "Builder field value")
						}
					}
				}
			}
			if lit, ok := n.(*ast.CompositeLit); ok {
				typ := literalType(f, lit, map[*ast.CompositeLit]bool{}, siblings...)
				if pointer, ok := typ.(*ast.StarExpr); ok {
					typ = pointer.X
				}
				dependencies := false
				switch x := typ.(type) {
				case *ast.Ident:
					dependencies = x.Name == "Dependencies"
				case *ast.SelectorExpr:
					dependencies = x.Sel.Name == "Dependencies"
				}
				for _, e := range lit.Elts {
					if _, keyed := e.(*ast.KeyValueExpr); dependencies && !keyed {
						problems = append(problems, "positional Dependencies literal")
					}
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "Builder" && !productionBuilderValue(kv.Value) {
							problems = append(problems, "Builder field value")
						}
					}
				}
			}
			if id, ok := n.(*ast.Ident); ok && id.Name == "setProductionBuilder" {
				if fn != nil && id == fn.Name {
					return true
				}
				if caller != "main" || fn.Recv != nil {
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

// literalType follows each enclosing container, including elided container types.
func literalType(f *ast.File, lit *ast.CompositeLit, seen map[*ast.CompositeLit]bool, siblings ...*ast.File) ast.Expr {
	if seen[lit] {
		return nil
	}
	seen[lit] = true
	typ := lit.Type
	if typ == nil {
		ast.Inspect(f, func(n ast.Node) bool {
			parent, ok := n.(*ast.CompositeLit)
			if !ok || parent == lit {
				return true
			}
			for _, e := range parent.Elts {
				value, key := e, ast.Expr(nil)
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					key, value = kv.Key, kv.Value
				}
				if key != lit && value != lit {
					continue
				}
				container := literalType(f, parent, seen, siblings...)
				switch x := container.(type) {
				case *ast.ArrayType:
					typ = x.Elt
				case *ast.MapType:
					if key == lit {
						typ = x.Key
					} else {
						typ = x.Value
					}
				}
			}
			return true
		})
	}
	return resolveArmingType(typ, append([]*ast.File{f}, siblings...), map[string]bool{})
}

func resolveArmingType(typ ast.Expr, files []*ast.File, seen map[string]bool) ast.Expr {
	if pointer, ok := typ.(*ast.StarExpr); ok {
		return resolveArmingType(pointer.X, files, seen)
	}
	id, ok := typ.(*ast.Ident)
	if !ok || seen[id.Name] {
		return typ
	}
	branch := make(map[string]bool, len(seen)+1)
	for name, visited := range seen {
		branch[name] = visited
	}
	branch[id.Name] = true
	var targets []ast.Expr
	for _, source := range files {
		ast.Inspect(source, func(n ast.Node) bool {
			if spec, ok := n.(*ast.TypeSpec); ok && spec.Name.Name == id.Name {
				targets = append(targets, spec.Type)
			}
			return true
		})
	}
	result := typ
	for _, target := range targets {
		resolved := resolveArmingType(target, files, branch)
		if sel, ok := resolved.(*ast.SelectorExpr); ok && sel.Sel.Name == "Dependencies" {
			return resolved
		}
		if name, ok := resolved.(*ast.Ident); ok && name.Name == "Dependencies" {
			return resolved
		}
		result = resolved
	}
	return result
}

func armingDirectoryProblems(dir string) ([]string, error) {
	var problems []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		p, err := armingProblems(e.Name(), data, files...)
		if err != nil {
			return nil, err
		}
		problems = append(problems, p...)
	}
	sort.Strings(problems)
	return problems, nil
}

func TestPR16ArmingGuard(t *testing.T) {
	// KTD19: only main arms the builder, and only the two selectors assign it.
	got, err := armingDirectoryProblems("../../cmd/pql")
	if err != nil || len(got) != 0 {
		t.Fatalf("problems=%v err=%v", got, err)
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
		{"MainMethod", "main.go", "func (x T) main(){setProductionBuilder()}", []string{"arming reference outside main"}},
		{"ReleasedDirect", "grade_released.go", `import c "github.com/vinnyp/press-quality-lab/internal/confine"; func build(){c.NewSource(p,h,w,l,c.ProductionBuilder())}`, []string{"production selector outside arming function"}},
		{"ScriptedDirect", "grade_scripted.go", `import c "github.com/vinnyp/press-quality-lab/internal/confine"; func build(){c.NewSource(p,h,w,l,c.BuildDarwinSource)}`, []string{"production selector outside arming function"}},
		{"TestField", "arming_test.go", `import c "github.com/vinnyp/press-quality-lab/internal/confine"; func test(){d.Builder=c.ProductionBuilder()}`, []string{"Builder field value", "production selector outside arming function"}},
		{"DefaultAlias", "other.go", `import "github.com/vinnyp/press-quality-lab/internal/confine"; var builder=confine.BuildDarwinSource`, []string{"production selector outside arming function"}},
		{"Field", "other.go", `func build(){d.Builder=builder}`, []string{"Builder field value"}},
		{"Literal", "other.go", `var d=grade.Dependencies{Builder: builder}`, []string{"Builder field value"}},
		{"NestedElided", "other.go", `var d=[][]grade.Dependencies{{{builder}}}`, []string{"positional Dependencies literal"}},
		{"MapKey", "other.go", `var d=map[grade.Dependencies]int{{builder}: 1}`, []string{"positional Dependencies literal"}},
		{"TypeAlias", "other.go", `type D = grade.Dependencies; var d=D{builder}`, []string{"positional Dependencies literal"}},
		{"PointerAlias", "other.go", `type D = grade.Dependencies; var d=[]*D{{builder}}`, []string{"positional Dependencies literal"}},
		{"DefinedConversion", "other.go", `type D grade.Dependencies; var d=grade.Dependencies(D{builder})`, []string{"positional Dependencies literal"}},
		{"SafeField", "other.go", `func build(){d.Builder=productionBuilder}`, nil},
		{"SafeLiteral", "other.go", `var d=grade.Dependencies{Builder: productionBuilder}`, nil},
		{"AliasedSelector", "grade_scripted.go", `import c "github.com/vinnyp/press-quality-lab/internal/confine"; func setProductionBuilder(){productionBuilder=c.ProductionBuilder()}`, nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := armingProblems(row.file, []byte("package main\n"+row.body))
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("%v %v", got, err)
			}
		})
	}
}

func TestPR16CrossFileAlias(t *testing.T) {
	// KTD19: a Dependencies type declared in another command file cannot hide positional arming.
	for _, row := range []struct{ name, alias, use string }{
		{"Pointer", "type D = grade.Dependencies", "var d = []*D{{builder}}"},
		{"Container", "type L = []grade.Dependencies", "var d = L{{builder}}"},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range map[string]string{"alias.go": row.alias, "use.go": row.use} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("package main; "+body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := armingDirectoryProblems(dir)
			if err != nil || !reflect.DeepEqual(got, []string{"positional Dependencies literal"}) {
				t.Fatalf("got %v %v", got, err)
			}
		})
	}
}

func TestPR16AliasTagTwins(t *testing.T) {
	// KTD19: every tag twin of a type must be checked, regardless of file order.
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprintf("Reverse%t", reverse), func(t *testing.T) {
			var files []*ast.File
			for _, body := range []string{"type D = grade.Dependencies", "type D = int"} {
				f, err := parser.ParseFile(token.NewFileSet(), "alias.go", "package main; "+body, 0)
				if err != nil {
					t.Fatal(err)
				}
				files = append(files, f)
			}
			if reverse {
				files[0], files[1] = files[1], files[0]
			}
			got, err := armingProblems("use.go", []byte("package main; var d = D{builder}"), files...)
			if err != nil || !reflect.DeepEqual(got, []string{"positional Dependencies literal"}) {
				t.Fatalf("got %v %v", got, err)
			}
		})
	}
}

// Files importing os/exec or referencing os.StartProcess, syscall.ForkExec or
// syscall.Exec are pinned for review. This inventory does not find every way
// to start a process. Untagged grades use runner_test.go's --verifier scripted;
// cmd/pql's process tests run hidden modes, judge, create, help or invalid input.
// macos_evidence is excluded: those tests explicitly authorize the real builder.
var reviewedProcessTests = map[string]string{
	"internal/collectionkit/gate_test.go":              "94db9e57fa4cd5e034c7bcd1474e72f1a8f378bb050ecf3e7cfae4579e2a99c9",
	"cmd/pql/create_test.go":                           "7800ded31f1b7ef5456ba266e683e6ba304e773c7e875bd32a40c5442ba1658f",
	"cmd/pql/hidden_darwin_test.go":                    "d2e66d72ad94d8661fb9aca9660ed564b2551d7137270c6c5bddcf5438a91112",
	"cmd/pql/hidden_selftest_darwin_test.go":           "7383f99326b3013b444d991d25051a2a699941fe5184a8a5d30ffc8e5a95fa96",
	"cmd/pql/hidden_selftest_test.go":                  "8734be4fe52b4ff1780b7f23326d1b77d36b42ba4ac01598069f71f0e1c904e1",
	"cmd/pql/hidden_test.go":                           "b195845cf720ee25d8fb4f27d4ec85d970e646e80c23489dc7365dae1c4fb5ae",
	"cmd/pql/initlist_test.go":                         "5330419b6458ce39549431c7401baaeb7e277358d9b270573dca5afbb568bed8",
	"cmd/pql/main_test.go":                             "c0ef8876877bf3a6edf3da85ab384795d817916b396a1020c17c4104625dd077",
	"cmd/pql/pipeline_test.go":                         "6fe8105e60956f9f36c4e07a52217091de800570722979d07d2f830790a42b0a",
	"cmd/pql/source_release_test.go":                   "8f50d54d3576e433ab2fa36376f25af18e993d8bbb30948fe95e2bc897ccae1c",
	"internal/collectionkit/subject_test.go":           "8331f32c1e6d436c6615d0d5a42fe72e8fa920ada06d936aea894ea91ded4dca",
	"internal/corpusrunner/controls_test.go":           "2b529fb83849fd0a8c9dd0f19fe3f0cb629f853c980149293a0f79bd2ffa8ac7",
	"internal/corpusrunner/placeholders_test.go":       "3cc3bae4e925a742c5241b48cb79355be3c2e7dd6379573df59bfd2094dda459",
	"internal/corpusrunner/runner_test.go":             "c2820d60d9d83929d57f8288f3d79b5f0775206bfa9f907210b59274fc837ca8",
	"internal/docrefs/ledger_test.go":                  "4b064529a217392df55f99371289cd6368e5d1481cbe8a4b598cae0663dee733",
	"internal/formtest/form_test.go":                   "6edc7785aa8bc9e1e0a3d787111bb1a43bbf00d155d42251dc1fbb9b744eb5bd",
	"internal/importguard/gate_test.go":                "cf3796e2a5283c67da7a29967077d2920569855f97b7d858ca7ac462b8921bf4",
	"internal/importguard/importguard_test.go":         "fea8bf5d29df364319f0846c2e69cbc24a6df585683426a757af6536cc96a834",
	"internal/importguard/outcomes_test.go":            "4c4d720a6ff952d304437c9fd8c5507382dcd93dbcec6df778ad8ce07d5e1937",
	"internal/judge/review_round3_test.go":             "d797481a7e9cba8096944408c1e67a008026a4bfecbff702caac90d390635e7e",
	"internal/confine/fix1_darwin_arm64_test.go":       "905fa260c6130564affd56037385c7a21514d2f422cfa2c90d8cda4260005277",
	"internal/confine/necessity_build_darwin_test.go":  "6af5662144943c55dde00090b2c33fe30167c9ba60e3370391badf546aa0675a",
	"internal/confine/pr15b_test.go":                   "0e72f6d96538aef35dc1c73bc247c7126a22533191ef1cf54136e55a5aaf1a98",
	"internal/confine/pr16_gate_test.go":               "b7f05a5e6a69a7641622039fbca24b1bc6c0fbf2a515bedcdd4353a8f8b03244",
	"internal/grade/lifecycle_test.go":                 "28b7230900ac617b7c3dcc066fc141006b44478057fbdbf8a72719fbfd0319da",
	"internal/grade/signals_test.go":                   "69b9765c62793784968c7b8c5e3f1df41cfa58ccd5352f851a0a330687beac72",
	"internal/throwaway/abandoned_test.go":             "1faaf2e326ffc29e29b12c09cd60e3524e24b29d9adc563c5deb02d4390f0628",
	"internal/throwaway/races_test.go":                 "4e496468d0dc14d180f614b70242dd345a902bbdb1ca6f62bdc717978b00b31e",
	"internal/throwaway/selftest_decoy_darwin_test.go": "80d8e4c79c0713457c49d29c4a0f87be7e1cd5b7dfd8ddf80ca9a73df2f6a6e7",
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
	aliases := importAliases(f, "os", "os")
	syscalls := importAliases(f, "syscall", "syscall")
	found := len(importAliases(f, "os/exec", "exec")) > 0
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if ok && (aliases[id.Name] && sel.Sel.Name == "StartProcess" || syscalls[id.Name] && (sel.Sel.Name == "ForkExec" || sel.Sel.Name == "Exec")) {
			found = true
		}
		return true
	})
	return fmt.Sprintf("%x", sha256.Sum256(data)), found, nil
}

func TestPR16BuiltCommandSafetyInventory(t *testing.T) {
	// KTD19: tests importing os/exec or referencing the named process APIs require review.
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

func TestPR16ProcessForms(t *testing.T) {
	// KTD19: inventory os/exec imports and the named lower-level process APIs.
	for _, row := range []struct{ name, body string }{
		{"CmdLiteral", `import "os/exec"; var cmd = &exec.Cmd{}`},
		{"StartProcess", `import o "os"; func f(){o.StartProcess(path,args,attrs)}`},
		{"CommandValue", `import e "os/exec"; var command = e.Command`},
		{"ForkExec", `import s "syscall"; var start = s.ForkExec`},
		{"Exec", `import s "syscall"; var start = s.Exec`},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, found, err := processTestDigest([]byte("package p\n" + row.body))
			if err != nil || !found {
				t.Fatalf("found=%t err=%v", found, err)
			}
		})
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

func importAliases(f *ast.File, path, defaultName string) map[string]bool {
	aliases := map[string]bool{}
	for _, imp := range f.Imports {
		if imp.Path.Value == `"`+path+`"` {
			name := defaultName
			if imp.Name != nil {
				name = imp.Name.Name
			}
			aliases[name] = true
		}
	}
	return aliases
}
func productionBuilderValue(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "productionBuilder"
}
func builderSelector(sel *ast.SelectorExpr, aliases map[string]bool) bool {
	id, ok := sel.X.(*ast.Ident)
	return ok && aliases[id.Name] && (sel.Sel.Name == "ProductionBuilder" || sel.Sel.Name == "BuildDarwinSource")
}
func testBuilderProblems(name string, data []byte) ([]string, error) {
	if name == "internal/confine/pr16_builder_darwin_test.go" {
		return nil, nil
	}
	f, err := parser.ParseFile(token.NewFileSet(), name, data, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(data[:f.Package-1]), "\n") {
		if strings.HasPrefix(line, "//go:build ") {
			expr, err := constraint.Parse(line)
			if err != nil {
				return nil, err
			}
			if requiresMacOSEvidence(expr) {
				return nil, nil
			}
		}
	}
	aliases := importAliases(f, "github.com/vinnyp/press-quality-lab/internal/confine", "confine")
	var problems []string
	bare := f.Name.Name == "confine" || aliases["."]
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && bare && (id.Name == "ProductionBuilder" || id.Name == "BuildDarwinSource") {
			problems = append(problems, "untagged production selector")
		}
		if sel, ok := n.(*ast.SelectorExpr); ok && builderSelector(sel, aliases) {
			problems = append(problems, "untagged production selector")
		}
		return true
	})
	return problems, nil
}
func TestPR16RepositoryBuilderGuard(t *testing.T) {
	// KTD19: only macos_evidence tests may reference the real builder, except the copy-only call-site test.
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
		p, err := testBuilderProblems(filepath.ToSlash(strings.TrimPrefix(path, "../../")), data)
		if err != nil {
			return err
		}
		if len(p) > 0 {
			t.Errorf("%s: %v", path, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPR16RepositoryBuilderControl(t *testing.T) {
	// KTD19: build constraints must require evidence, and the copy-only exception is exact.
	body := `package p
import c "github.com/vinnyp/press-quality-lab/internal/confine"
var builder = c.ProductionBuilder
`
	for _, row := range []struct {
		name, file, tag string
		want            []string
	}{
		{"Untagged", "other_test.go", "", []string{"untagged production selector"}},
		{"DarwinOnly", "other_test.go", "//go:build darwin\n\n", []string{"untagged production selector"}},
		{"Evidence", "other_test.go", "//go:build darwin && macos_evidence\n\n", nil},
		{"EvidenceAlternative", "other_test.go", "//go:build darwin || macos_evidence\n\n", []string{"untagged production selector"}},
		{"CopyOnly", "internal/confine/pr16_builder_darwin_test.go", "", nil},
		{"OtherCopy", "other/pr16_builder_darwin_test.go", "", []string{"untagged production selector"}},
	} {
		for _, selector := range []string{"ProductionBuilder", "BuildDarwinSource"} {
			t.Run(row.name+"_"+selector, func(t *testing.T) {
				data := row.tag + strings.ReplaceAll(body, "ProductionBuilder", selector)
				got, err := testBuilderProblems(row.file, []byte(data))
				if err != nil || !reflect.DeepEqual(got, row.want) {
					t.Fatalf("%v %v", got, err)
				}
			})
		}
	}
}
