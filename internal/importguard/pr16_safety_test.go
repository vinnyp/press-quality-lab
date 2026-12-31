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

// Files importing os/exec or suitebuild, or referencing os.StartProcess, syscall.ForkExec or
// syscall.Exec are pinned for review. This inventory does not find every way
// to start a process. Untagged grades use runner_test.go's --verifier scripted;
// cmd/pql's process tests run hidden modes, judge, create, help or invalid input.
// cmd/pql-suite's process tests run git fixtures and the Go pin query.
// macos_evidence is excluded: those tests explicitly authorize the real builder.
var reviewedProcessTests = map[string]string{
	"internal/throwaway/run_directory_cleanup_darwin_test.go": "1fee303e40a0a2a7a880ab0ccb365f4099011258c035f4ca584a2b2210807b11",
	"cmd/pql/run_directory_removed_scripted_test.go":          "ed728143ae09b5c4e2aafd998328d45e0f40e55a65b8a9a70beb15628572f8bb",
	"cmd/pql/run_directory_removed_test.go":                   "610880929f3a87c6dddba49966cb5eeab13d07a412737595473ea41652135f94",

	"cmd/pql/real_cases_test.go":                            "d35ba1afd33ef324d6bd06aec26988dddaa3d9c7001adc9ad15a3e8954c70edc",
	"cmd/pql/home_case_computation_test.go":                 "3365a044014abbd694b3a346785ce3d0c743c310c3707653a22d599656f7903c",
	"cmd/pql/u15_integration_test.go":                       "8825d87e4ade3cbeb080294aa67f8f227e269adc029e07e73b362bda56c88484",
	"cmd/pql/used_home_grade_test.go":                       "b718957b9f6d577b1059f93ca56ac7377023d7037d6214b30aa84996907b36f8",
	"cmd/pql/used_home_proof_test.go":                       "34f80c03a5fe4a7e15abedb8efdf36d39e8fa42afda91c6db18faa57a455121b",
	"cmd/pql/used_home_live_proof_scripted_test.go":         "65dee96b1fcac9762ebbb960d19c6453e9801b82fa8a8f67eb592e7d612648ff",
	"internal/throwaway/home_proof_darwin_test.go":          "f13738768a5bc5e6ae591a1552d13aa92a83b4d7d30175b246de60438ceedc44",
	"internal/unconfined/home_proof_darwin_test.go":         "be567ad930aa8101ef2dab94abc22fa8aa7541640a6251635dbccd842c9ec064",
	"cmd/pql/parallel_build_test.go":                        "bcd4b26de237758b5aba13fee360e25b3aab691bd54417f19810ff615e13deea",
	"cmd/pql/used_home_test.go":                             "4ee97c3af10271514ec98039fbd55b1ce29dc2efc18679f8052e95d09fe5877e",
	"internal/throwaway/safety_mount_worker_darwin_test.go": "d5b2de2fd5b6050f3f86a24974222b37d9db482ec996fba911b28bca6927c099",
	"cmd/pql/safety_approval_worker_test.go":                "22924dc2e52ed3dcf4afdf85d6b7294dae6a9ba39969ae3bb0d573f7ad811452",

	"cmd/pql/offline_released_test.go":                     "64db5280a40543be1aa2c5134e93d2a11130241dc19df4c662df8e17b333454c",
	"internal/subject/version15_test.go":                   "3aa3c32483f28364af0cb13ad7b602f0dde9bd3f64589854bc3add8a599cc3c6",
	"cmd/pql/offline_decision_test.go":                     "2b8cf180ab93cb0f723a1167c2f342a0fceb80aef00772ec7509d21f87724129",
	"cmd/pql/offline_faults_test.go":                       "db83ae5e69b94c16858aa69f52f245c0de8ef49026e89d42f506f91eff2832e2",
	"cmd/pql/offline_safety_test.go":                       "2529163a10dac16cb5458b9d87892efe75e377ad92b14113974925c1a61ffaf1",
	"cmd/pql/offline_source_test.go":                       "2b1ae256d81330ae5d86eef41dc8f4f9ea35848714023a72869404ca408c774f",
	"internal/throwaway/groups_test.go":                    "5b9ab181141a09688567e6acbfa5f3c0243d79be1ab62653aaab654db5771fad",
	"internal/unconfined/offline_test.go":                  "85cc2788039568b810874a177c021852d639ef915c95716f45498c189ba43080",
	"cmd/pql/replay_mcp_start_test.go":                     "f2ca60f1353ab7fe6315befc033841c46e02e3565be96b762aca7d024baeef2f",
	"internal/livesubjecttest/masking_test.go":             "cca06ed254a02757af63a49ebc7a429a2b42e8cf3449d5f1b45493e74841947e",
	"internal/livesubjecttest/masking_failures_test.go":    "981cc01d1bfa1f993bec8a9cef565b73e954fb6f1a4f52a4d21b4c684f254eb2",
	"internal/collectionkit/parallel_test.go":              "bc36cf031b78be0cb6222283e8123e1ccbf5a97592396458b93998db33fe7c45",
	"internal/collectionkit/forms15_test.go":               "7e456ee6e784dcc1186a51aadb849aabdc4a71fc18fd1de3d86ea4b9418e994f",
	"internal/collectionkit/forms14_additional_test.go":    "7ed97b3856ef5cea0209bf99754f74975b81734d6dbe5f9e473951e809bb8644",
	"internal/collectionkit/forms14_refusal_test.go":       "0dbd2779d75f1242b1e2185535709124a290ad1731b992a2204eef2a157fec49",
	"internal/collectionkit/forms14_test.go":               "78e6e4c6da16a4694c24cb93c15d1d8f77f478ba316bdff795c2a6b4671a23be",
	"internal/grade/listed_schema_test.go":                 "7c3d56bb35d59cf969753f27a50f46b6103cd96289ed7546c43c8201cfc7f3c3",
	"cmd/pql/steering_credential_wiring_test.go":           "b6a3bb2ddc971dc2291a6045e1aa90e731a06cce5b041c08936eb8bf711d6068",
	"cmd/pql/steering_process_fault_test.go":               "f7fcebf5f42a0bcdab09ea3a6ee214254a688b264d40e1ce0ed69b5c723a5ada",
	"cmd/pql/steering_launch_scan_test.go":                 "23ab77cf6e7dd24b1cf908c56c33c569d69fbfb630391e79dd5c15099c2f3957",
	"cmd/pql/steering_fixed_end_test.go":                   "5e64072080bf6b1ff6e460c99e76e974505c851f316978ca765615a1899132eb",
	"internal/corpusrunner/steering_object_driver_test.go": "81400eef6114712a40976d223676cd57cd775b1ed207169c3e15fe3a345503d8",
	"internal/corpusrunner/steering_live_values_test.go":   "2a69ec60d42189b70f5ebff60862cb1483b1e69c39aa7fc07edf095c36258b6a",

	"cmd/pql/steering_recovery_process_test.go":        "7614a39e04abb2bd40d176e497240d6a96c4c7270856334ebbc162df2aa406ac",
	"cmd/pql/steering_declared_env_test.go":            "1175aeb5f3aa3dfcf53fc98db5ddac78ef0c9214cb10930cd2e2b05229d729b7",
	"cmd/pql/steering_live_grade_scripted_test.go":     "e71d8c722b7e01e371c3076d49742148f77b2a662301ed470dbc46d2ead737db",
	"cmd/pql/claude_plan_test.go":                      "120c8e8a840334e3cc1c233d0c13e8f3eb1e251a1c64cefb6e8d8f9a3e82e605",
	"cmd/pql/steering_stream_bound_test.go":            "0758dea2e94439649d7a29125e17963ac2cd7c8ce86e98b80d10753c0862a397",
	"cmd/pql/steering_claude_test.go":                  "62e982eab39140d4a1c6064e0932e143293bbaa57941da0617cad00ac2e1d514",
	"cmd/pql/steering_process_record_test.go":          "f4e3780f2b072e22b821ab86a2b37db96b7ee22a1b4da66a53e0bfd65340125a",
	"internal/unconfined/claude_test.go":               "32fd4ee772e629e493718aa8aa9db57a5ac52460a470d9c8a7f10f8179168f5e",
	"cmd/pql/detach_run_test.go":                       "812bd1486e8a32854200dce24bc243a073535dbad0498345fdc89991e9fe8824",
	"cmd/pql/steering_fault_proc_test.go":              "48ad13213273428582129b3279ac6f4abfc38cd45b9733324cff9405befb8fed",
	"cmd/pql/steering_teardown_scripted_test.go":       "0a5337ce00f1f455d3ab21c4b1096a15d034a71ffcd55e76fa861f85beef9134",
	"cmd/pql/steering_run_end_scripted_test.go":        "71b705bd1612545ebd7a8896a28b9d10a4beb0930be3204f5a0a2b633edecf1f",
	"cmd/pql/steering_run_trial_log_scripted_test.go":  "0bdaea00fe67c6b76062191587986e9a0e787e21df2d69e827cfee1ff6b99355",
	"cmd/pql/steering_trial_log_test.go":               "75b14cc24e0041a8de878f00e595228b01e7c6c15a6aa1ccfec655d5d19b577f",
	"cmd/pql/steering_report_process_test.go":          "2f59f3bbb08c8064a1df4bb6fc346db8d68ad4cc79b6440d7613fac5cb7a1834",
	"cmd/pql/steering_report_api_process_test.go":      "77a764209caeaa0ec24728a23278077c33d693c4db2752750d6b8af145bb7181",
	"cmd/pql/steering_launch_fault_test.go":            "b0017828cb2ab87c9fabe38df9f2b34699767d86b62c99e5377a911dc4fe0864",
	"internal/unconfined/steering_recovery_test.go":    "acda76304a860d031bc7f91e9cfcf5b748bfd5eb1a7ab52287d11a01fc39747c",
	"internal/corpusrunner/steering_walking_test.go":   "9df4a5fa56fe325c9434283d75335b1b9728581848c2b630dfdb94e777b64014",
	"cmd/pql/steering_run_scripted_test.go":            "6b559b0ea48a4e6714bbaa1105da287217a2ea95fef522ed7e422a7fac35ea21",
	"cmd/pql/steering_refusal_process_test.go":         "6d02488b934f43566ee28c0cfc6362aaf09f5fb24e8e93208565c82335239e27",
	"cmd/pql/trial_seams_scripted_test.go":             "108336825b16eee4f5e1e02168d24d58eba7ba65ec4f758d1a89e443043b3eb3",
	"internal/store/subject_lock_test.go":              "0138c166a47760f1ce2a8e70a999276ede9144a3cb2bf5981e067adf11afd3fe",
	"cmd/pql/steering_trial_test.go":                   "08a750a1dc36df18ad0b557d498b3a4a374e82b52d03a894a4731da0c91e14b5",
	"cmd/pql/steering_callbacks_test.go":               "b13908cceed300e021d32aa4e1105bd34eb952a9074b1d26090e5372cacaaa9d",
	"cmd/pql/steering_relay_process_test.go":           "5c1f7c128ecf4578d19e09c4ef83b0670b84ae23da165a78d83b6f2e6f3099a3",
	"internal/scripted/agent_test.go":                  "f630fc249895866f95490819cedcef79959e9b602acab985a0689cb4e7473fe3",
	"cmd/pql/steering_gateway_test.go":                 "e74420ed78a1c9ca37433169f2ec81183f1fdedb877a104b2998db53a890a8ae",
	"cmd/pql/steering_helper_test.go":                  "982200dda730ad82a24931e7529e8bfd5dbbbdae84579f4c9b06233e3e51c70c",
	"cmd/pql/smoke_api_released_test.go":               "1cc14995f04c5ac5dd351a06ff9ca3220a49e28571ce029560531d9ff4205104",
	"internal/livesubjecttest/steering_test.go":        "0d872de1271771206470e85640514bd082bb9adbeac766a4840ab5c59da936f6",
	"internal/gateway/server_process_test.go":          "5d86e5e4d5826e1e221b28c09a3a836627518a92770ede1e46a4d83a3549a714",
	"cmd/pql/u19_j_test.go":                            "8a83c96656ffb56eff3ef5738b6a20dd1db52dd6c2209afa55bb13aab2bef021",
	"internal/docrefs/u19_guards_test.go":              "2a4f3a45254fd69c298575526c8bd49e0739315eb9cb64c3f39ab288dd73168f",
	"internal/docrefs/parts_test.go":                   "9897f8e1abca75a29081353ea3d5cd2c1f12be3ecee54193e06e10deb3d0152f",
	"cmd/pql/u19h_test.go":                             "ea3a1a19866c7ac1e2afaa52154cd733939e7e0df10c5fd264c71683f2872a04",
	"internal/corpusrunner/u19_execution_test.go":      "3c8d45a86d3796b45f8a2ea91541e777307935210b25a201232df0f93053146b",
	"cmd/pql/u18_release_fixture_test.go":              "20fcffb9cb4126b806121627358f4fc8ef474dbb4ddcc6f85a63de4c17794279",
	"cmd/pql/u18_release_pipeline_test.go":             "5e814ef3b870c0db7dd0af98feac7289299a91f8d79a56790e21d6e53f5e6ce5",
	"internal/unconfined/u16a_fix4_test.go":            "8c394d04464e3758d8d8c35672a679d5b3cb308625bab2e118fc7dd324b8b4ca",
	"cmd/pql/u16a_fix4_process_test.go":                "ca302141d2962a35204775a5b6ebe33b6b920567997cfecb51e392ae9acba4ad",
	"internal/corpusrunner/u16a_mixed_test.go":         "d0eb53e3e18f0c1213360a92be7e80573e6d1c77a86f9b566f36b1090e87a85c",
	"cmd/pql/u16a_computation_test.go":                 "3de5c1a9367a5c2bcb466f933b05821b141004b027265eb5e911016d7f1328c7",
	"cmd/pql/u16a_observation_test.go":                 "a401dc1634dd20ea8eac0b3e54697712388664b6dec73a9c70d129680e1ad402",
	"cmd/pql/u15_leak_process_test.go":                 "20b3656ac125c270b4c45eabf9cc7710443eddea9dbe4d3c9b95a01eddb0e1fb",
	"internal/mcp/second_fix_test.go":                  "44636f08b50141c0e131cd3a8bdf77cfe0092de4d7025d2818f91b20aa29c4bb",
	"internal/mcp/round_fix_test.go":                   "48ec9402dc11b05aec8ffc4dbeadd1a920b237568911f2a4586b57a682041f57",
	"internal/mcp/start_fix_test.go":                   "b28c2a9d99df19ca5f03114aee6ee9373c6d218901cc070f5632429ddb0a2190",
	"cmd/pql/forced_budget_test.go":                    "d6165271306bdd70fed0bbf3d5516941ed53b943435fe12d9f5bdd0ede22bf94",
	"internal/mcp/ping_test.go":                        "35bb94ebfc0a94fa403dfba17d78459916f47e7bc638233aed1fcb9ec271ed1c",
	"cmd/pql/live_mcp_process_test.go":                 "17bc55dd6ca36cc91442e217dc891685828e9c90973078f0906ebacb7f130297",
	"cmd/pql/live_mcp_api_process_test.go":             "8bd365e361998a3041c10203e21be653265b6496f3ab5e1c0bcf73c44b073b92",
	"internal/mcp/client_test.go":                      "b33f576876018c152b980f176a0095c24d7f13536008472d449651726becc637",
	"internal/mcp/wire_test.go":                        "f00392ee5c022b440d96d4b19e457cb09b1788286aa5775bc2eb2b8b5d2f26ab",
	"cmd/pql/replay_grade_test.go":                     "4d0626d01554e1b05a0cb17a6e132083d15f9e6e3b9ef2c13169b40512f5a53d",
	"cmd/pql/live_real_api_process_test.go":            "dff28771be32a5a0ea0563e3e6ff07f15d9ca5beefd3973e266714434a157d74",
	"cmd/pql/live_real_process_test.go":                "85e457b8c31a3f97618d16dfaf5f344b38816ad6a801a638f9f0ef0078908b19",
	"cmd/pql/live_fault_process_test.go":               "1c7cf89e0f043a98cbecce4f72aa5e8ab834d8b564b8ae395b3b0035dcdebe6a",
	"cmd/pql/replay_masks_test.go":                     "a93c24fc9049f2a742c264c13c9994aba7fc6c8e0bb7c6202bc477d2348e9c30",
	"internal/corpusrunner/live_walking_test.go":       "ed187829e4424e4288f172eecc70d0b11374d0ba030a5c40c4a2921b8596191e",
	"cmd/pql/live_walking_scripted_test.go":            "a71bcdf0a29a2d0089d9644a34d23e8b30ad65c9d4591435b28c93093781be38",
	"cmd/pql/recording_schema_test.go":                 "9eec8298e683177f8197d1088430eb0206991064df2b5f5fa0291ff6b4a607f5",
	"internal/unconfined/relay_round6_test.go":         "41999757dc3360462accee3a1f3d93584e1a21da0bc14be3d215346263e65443",
	"cmd/pql/live_front_test.go":                       "eaaf29ac4ab7315c4ca519ffd756545c8e4523f631f5104cbe5b44912d9dcdb1",
	"cmd/pql/live_refusal_class_test.go":               "fb0b8a9cc8ef7571d83b6fc3bc13457115bfac9ac0cd7d97ea057cdc7130f300",
	"cmd/pql/live_origin_scripted_test.go":             "d7b329459a336610aa60b67458b2a39b93306d2262232c7f2717871e39f7c882",
	"cmd/pql/replay_placeholder_process_test.go":       "7c8d3b786359467eb6d07683e0d26295cad83600daaaf9c0ac34579bd5de2acf",
	"cmd/pql/live_front_process_test.go":               "2fe52cfb923386a219e1f4bdf21df21a7323bb95e957bfdb0a557c1f02d39d35",
	"cmd/pql/live_adapter_test.go":                     "d10de7dc70cc61d2a956606e3ad9e8734eb5ffc8953bb4a8b10e96e8162dfffe",
	"internal/unconfined/relay_client_test.go":         "4efc430552f8db4c6ed6c732995ecc1bc6fd0c180746acbf3cff67df64c21599",
	"cmd/pql/privacy_linux_test.go":                    "c5d79e826db958058fbd4bd53ce1de390df9e2d567fb9c0b6445066d44e8668a",
	"internal/unconfined/review_process_test.go":       "b6a1244a19d2ad90beee4ee68c6b6b64c78e381856dbd7158ff865fb5443f1ce",
	"internal/store/u10_test.go":                       "c6969e25dd5b45f17e7032aba8b5fb32d439a3d1cde3ecd17df169268ac817b3",
	"internal/livesubjecttest/seed_comparison_test.go": "51fae0ddece6db406a15b7b18003c6675f2d8e3bafbbf1c8a9e8f0a2a634933b",
	"internal/livesubjecttest/round4_test.go":          "09f60eab78ddfe70638912453c5e277ddf4e0c296e4e41dac4fc685865fcbca3",
	"internal/livesubjecttest/value_forms_test.go":     "14a7d8cab6487769895bdd7077f5674f80d686f2fd16307af7ca0cc54186d710",
	"internal/livesubjecttest/mcp_forms_test.go":       "5aa02fa31c5b7e3fbda7b1e2970ddc089ee9f9dd62e2c030dd2a3f024d203b61",
	"internal/livesubjecttest/enumeration_test.go":     "766f0f91747cb82bf0d4ccf5bca7b0842b8791622cb6752ae48414692f9949d4",
	"internal/formtest/offline_run_test.go":            "1b85dc9c43ad3c169a82823a6c2327a82d19a28907e828185c0a373d8c0ea5f5",
	"internal/formtest/live_test.go":                   "cbc0da1c01c3d67b798b18a1b5d4ae4c0eb3186a674cb8048da893daf47f35e9",
	"internal/livesubjecttest/forms_test.go":           "0dacd9f33b360bbbe01eb63e3ffed32d2e2a9f18672d4dc884fdd6357ac61ec4",
	"internal/livesubjecttest/live_test.go":            "56d804d7cc21f11d360a59b68980bbf486e346fc41abee6e1adc00d42f7ac9de",
	"cmd/pql-relay/certificates_test.go":               "8cf0b6523bb9a8932e054833a4ddd7accea50542f8230f2020f26a8dffef5767",
	"internal/formtest/suitebuild/build_test.go":       "fc86311cc093a3c78cf90765672a1179ea7e10b4d4fd226fb375a3d9afaa75aa",
	"internal/corpusrunner/main_test.go":               "465c4ce60aece6daf21dfda7ae5de2e429c282a6a863e93e285d178ee6aed231",
	"cmd/pql/main_isolation_test.go":                   "d0d3ea0ab45d084e11094b63f3419376f12a240ec92dba3ec5ebc0d2f634729a",
	"cmd/pql-suite/review_test.go":                     "083f1ae6084bd6d3f7919b3a53a9dd3ac4ce208de76f4a5e97230fed954f0f68",
	"cmd/pql-suite/checks_test.go":                     "1eaf9d728a025f2229f3dc033fa8d37083d392fc5bb4a953c71c660b4d7cf1fe",
	"internal/importguard/outcomes_test.go":            "76d61f37e5ad5b849651e8141a48691bcd0568dbdd228946a963e55bfc7196af",
	"cmd/pql/source_release_test.go":                   "d623912d69d2c97d2e60020ec03414fd219bb70654876e1d0fecedbf9f2717de",
	"cmd/pql/initlist_test.go":                         "3319cf326d8c44eb9270b8b72c507ea55c47f657f6523597ef5ed78fc225a36a",
	"internal/collectionkit/gate_test.go":              "94db9e57fa4cd5e034c7bcd1474e72f1a8f378bb050ecf3e7cfae4579e2a99c9",
	"cmd/pql/create_test.go":                           "2d705183ce18944486b0e145ac9812c83dd86f8bf5917c5ec03469f167e5aeb4",
	"cmd/pql/hidden_darwin_test.go":                    "d2e66d72ad94d8661fb9aca9660ed564b2551d7137270c6c5bddcf5438a91112",
	"cmd/pql/hidden_selftest_darwin_test.go":           "7383f99326b3013b444d991d25051a2a699941fe5184a8a5d30ffc8e5a95fa96",
	"cmd/pql/hidden_selftest_test.go":                  "8734be4fe52b4ff1780b7f23326d1b77d36b42ba4ac01598069f71f0e1c904e1",
	"cmd/pql/hidden_test.go":                           "4718f028bd2c08de46b20b3b7c206419db77cdc06ebc539413e1bac918119cf9",
	"cmd/pql/main_test.go":                             "6ca170f450e76e713ea5596908d746531ad398d34ec2fefdbda1517234d1100b",
	"cmd/pql/pipeline_test.go":                         "6a6b31b7648a397a09805b3bfe1c2e5d88691bbe021d9d5ac0a216adad1d33d3",
	"internal/collectionkit/subject_test.go":           "f46d81bc18ae8bcfcfc6be134b86af1c3bcb35fc65a1b044f4a49b3156158777",
	"internal/corpusrunner/controls_test.go":           "fe1101078b52cb5c5f46c259e084ebd7593f858da8ab2172d7e4557ab3370693",
	"internal/corpusrunner/fakeclaude_test.go":         "f0c6abd9c6b42ad578cf2845ca4f5a143525c87d3ea9dc187c1006fa5138c1bc",
	"internal/corpusrunner/placeholders_test.go":       "b1f6465e2b04c10dd94ed279f4741ece6c44ba755c951400017e017bcfd05434",
	"internal/corpusrunner/runner_test.go":             "ee91b42b832b39f5a9b0a84a5927838644eb5d9f488fb1c388141f1414473c86",
	"internal/docrefs/ledger_test.go":                  "2161823b4583e92f1980cd7cf2d820fc1ca4147e148b02c6b64847f0fc04f8f1",
	"internal/formtest/form_test.go":                   "f454bd1565f446b428f340fa11dd9eab00efd3900622ac1c5a8fa4c497c6e2de",
	"internal/importguard/gate_test.go":                "a54047988fb63eada0ea1e6085ebbb5398cf9a316af397cd1d558ff3d46022c4",
	"internal/importguard/importguard_test.go":         "ecaaecd6772d1f25db1dd27ecf076644565892c19bb563f56b63144fc48bd77e",
	"internal/judge/review_round3_test.go":             "d797481a7e9cba8096944408c1e67a008026a4bfecbff702caac90d390635e7e",
	"internal/confine/fix1_darwin_arm64_test.go":       "ac8f1f7174ec8a72ed8a70cf33d79fa6009a0cf804df2cc438e1408ed7e499de",
	"internal/confine/necessity_build_darwin_test.go":  "b4823e2dbfdc97e6c0c306f80328b13e2a6015e77f7bf108921fd4cb859e503a",
	"internal/confine/pr15b_test.go":                   "5931ca4ef0cb3f70c462a2179964da41c45929640a3c33b7d0f9c8bcebd40c75",
	"internal/grade/lifecycle_test.go":                 "28b7230900ac617b7c3dcc066fc141006b44478057fbdbf8a72719fbfd0319da",
	"internal/grade/signals_test.go":                   "437ca7799a79e1e9024f14f81538e406eaad7c52bccf809773714ecb9e4f1a53",
	"internal/throwaway/abandoned_test.go":             "1faaf2e326ffc29e29b12c09cd60e3524e24b29d9adc563c5deb02d4390f0628",
	"internal/throwaway/races_test.go":                 "0993871355230184ab18f3816a179412e97f5524a4bdee0899583e07d43a2fec",
	"internal/throwaway/selftest_decoy_darwin_test.go": "80d8e4c79c0713457c49d29c4a0f87be7e1cd5b7dfd8ddf80ca9a73df2f6a6e7",
	"cmd/pql/claude_compat_test.go":                    "3190d6951b120ddd2c09f337864547c9d5ffad3fc5c7ce5de3969f6c25da046a",
	"internal/ruleset/ruleset_test.go":                 "80c63accd88a252f45c11558b59f1f14fff020e661ce4a7574d694f89260d878",

	"internal/throwaway/directory_identity_darwin_test.go": "0be1cea2887b6aaed7ef95f372599152d92ae625c575d2221d0233c61e0c50e1",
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
	found := len(importAliases(f, "github.com/vinnyp/press-quality-lab/internal/unconfined", "unconfined")) > 0 || len(importAliases(f, "os/exec", "exec")) > 0 || len(importAliases(f, "github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild", "suitebuild")) > 0
	ast.Inspect(f, func(n ast.Node) bool {
		cacheName := func(name string) bool {
			return name == "CachedPackageBuild" || name == "CachedPackageBuildEnv" || name == "CachedCompileTest"
		}
		if id, ok := n.(*ast.Ident); ok && cacheName(id.Name) {
			found = true
		}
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
		name := filepath.ToSlash(strings.TrimPrefix(path, "../../"))
		if name == "cmd/pql/offline_decision_test.go" || name == "cmd/pql/offline_source_test.go" || name == "cmd/pql/u18_release_fixture_test.go" || name == "cmd/pql/u18_release_pipeline_test.go" || name == "internal/unconfined/u16a_fix4_test.go" || name == "internal/corpusrunner/u16a_mixed_test.go" || strings.HasPrefix(name, "internal/formtest/suitebuild/") || name == "internal/unconfined/relay_round6_test.go" || name == "cmd/pql/replay_placeholder_process_test.go" {
			found = true
		}
		if found {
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
		{"LiveSource", `import u "github.com/vinnyp/press-quality-lab/internal/unconfined"; func f(){s := u.Source{}; s.Observe(inv)}`},
		{"CachedLocalBuild", `func f(){CachedPackageBuild(t,"cmd/pql","",out)}`},
		{"CachedImportedBuild", `import p "github.com/vinnyp/press-quality-lab/cmd/pql"; func f(){p.CachedPackageBuild(t,"cmd/pql","",out)}`},
		{"CachedCompile", `func f(){CachedCompileTest(root,"cmd/pql","scripted",out,nil)}`},
		{"SuiteBuild", `import b "github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"; func f(){b.Build(t,"cmd/pql","",out)}`},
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
