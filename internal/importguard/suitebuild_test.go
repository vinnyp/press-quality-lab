package importguard

import (
	"encoding/json"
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

// These engine controls are not evidence a manifest may use to promote a
// release. The runner pin query reads GOVERSION without building a binary.
var suiteBuildExemptions = map[string]string{
	"internal/importguard/TestToolMutations":                  "Linux gate control compiles deliberately invalid throwaway modules.",
	"cmd/pql/TestSteeringRunRequestBound":                     "Engine control lowers the relay request limit; it is not release evidence.",
	"cmd/pql-suite/goVersion":                                 "Runner pin query reads go env GOVERSION without building.",
	"internal/confine/TestMacOSEnvironmentDescriptorProbe":    "Engine knockout overlays the descriptor environment probe.",
	"internal/confine/TestMacOSSelfTestWrongOutput":           "Engine knockout overlays a self-test's output.",
	"internal/confine/TestMacOSProductionSelfTestFailure_QH1": "Engine knockout overlays a production self-test failure.",
}

func suiteGoProblems(data []byte) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "source.go", data, 0)
	if err != nil {
		return nil, err
	}
	execNames := importAliases(f, "os/exec", "exec")
	osNames := importAliases(f, "os", "os")
	syscallNames := importAliases(f, "syscall", "syscall")
	// Follow local Go executable aliases, including LookPath and GOROOT paths.
	goNames := map[string]bool{}
	var isGo func(ast.Expr) bool
	isGo = func(e ast.Expr) bool {
		switch value := e.(type) {
		case *ast.BasicLit:
			if value.Kind == token.STRING {
				text, err := strconv.Unquote(value.Value)
				return err == nil && filepath.Base(text) == "go"
			}
		case *ast.Ident:
			return goNames[value.Name]
		case *ast.BinaryExpr:
			return isGo(value.X) || isGo(value.Y)
		case *ast.CallExpr:
			if id, ok := value.Fun.(*ast.Ident); ok {
				return goNames[id.Name]
			}
			if sel, ok := value.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "LookPath" || sel.Sel.Name == "Join" || sel.Sel.Name == "Abs") {
				for _, arg := range value.Args {
					if isGo(arg) {
						return true
					}
				}
			}
		}
		return false
	}
	for {
		before := len(goNames)
		ast.Inspect(f, func(n ast.Node) bool {
			var names []ast.Expr
			var values []ast.Expr
			if fn, ok := n.(*ast.FuncDecl); ok && fn.Body != nil {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if ret, ok := n.(*ast.ReturnStmt); ok {
						for _, e := range ret.Results {
							if isGo(e) {
								goNames[fn.Name.Name] = true
							}
						}
					}
					return true
				})
			}
			switch node := n.(type) {
			case *ast.AssignStmt:
				names, values = node.Lhs, node.Rhs
			case *ast.ValueSpec:
				for _, name := range node.Names {
					names = append(names, name)
				}
				values = node.Values
			}
			for i, value := range values {
				if i >= len(names) {
					continue
				}
				if name, ok := names[i].(*ast.Ident); ok && isGo(value) {
					goNames[name.Name] = true
				}
			}
			return true
		})
		if len(goNames) == before {
			break
		}
	}
	var problems []string
	for _, decl := range f.Decls {
		caller := "<package>"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			caller = fn.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				value, err := strconv.Unquote(lit.Value)
				if err == nil && (value == "-"+"overlay" || strings.HasPrefix(value, "-"+"overlay=") || strings.HasPrefix(value, "GOFLAGS=") && strings.Contains(value, "-"+"overlay")) {
					problems = append(problems, caller+": overlay")
				}
			}
			if lit, ok := n.(*ast.CompositeLit); ok {
				if typ, ok := lit.Type.(*ast.SelectorExpr); ok {
					if id, ok := typ.X.(*ast.Ident); ok && execNames[id.Name] && typ.Sel.Name == "Cmd" {
						for _, e := range lit.Elts {
							if field, ok := e.(*ast.KeyValueExpr); ok {
								if key, ok := field.Key.(*ast.Ident); ok && key.Name == "Path" && isGo(field.Value) {
									problems = append(problems, caller+": direct go command")
								}
							}
						}
					}
				}
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			index := -1
			if execNames[id.Name] && sel.Sel.Name == "Command" {
				index = 0
			}
			if execNames[id.Name] && sel.Sel.Name == "CommandContext" {
				index = 1
			}
			if osNames[id.Name] && sel.Sel.Name == "StartProcess" {
				index = 0
			}
			if syscallNames[id.Name] && (sel.Sel.Name == "Exec" || sel.Sel.Name == "ForkExec" || sel.Sel.Name == "StartProcess") {
				index = 0
			}
			shellGo := false
			if index >= 0 && len(call.Args) > index+2 {
				shell, sok := call.Args[index].(*ast.BasicLit)
				flag, fok := call.Args[index+1].(*ast.BasicLit)
				body, bok := call.Args[index+2].(*ast.BasicLit)
				if sok && fok && bok {
					sh, shellErr := strconv.Unquote(shell.Value)
					fl, flagErr := strconv.Unquote(flag.Value)
					script, bodyErr := strconv.Unquote(body.Value)
					if shellErr != nil || flagErr != nil || bodyErr != nil {
						return true
					}
					words := strings.Fields(script)
					shellGo = (filepath.Base(sh) == "sh" || filepath.Base(sh) == "bash") && fl == "-c" && len(words) > 0 && filepath.Base(words[0]) == "go"
				}
			}
			if index >= 0 && len(call.Args) > index && (isGo(call.Args[index]) || shellGo) {
				problems = append(problems, caller+": direct go command")
			}
			return true
		})
	}
	sort.Strings(problems)
	return problems, nil
}

// QR10: this test checks the clause's behavior.
func TestSuiteBuildBoundary(t *testing.T) {
	root := moduleRoot(t)
	data, err := os.ReadFile(filepath.Join(root, kitpath.Certified+"/suite/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	tagSets, err := manifestRoleTagSets(data)
	if err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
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
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "internal/formtest/suitebuild/build.go" {
			return nil
		}
		if strings.HasSuffix(path, "_test.go") {
			included := false
			for _, arch := range []string{"arm64", "amd64"} {
				for _, tags := range tagSets {
					ctx := build.Default
					ctx.GOOS = "darwin"
					ctx.GOARCH = arch
					ctx.CgoEnabled = false
					ctx.BuildTags = tags
					match, err := ctx.MatchFile(filepath.Dir(path), filepath.Base(path))
					if err != nil {
						return err
					}
					included = included || match
				}
			}
			if !included {
				return nil
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		problems, err := suiteGoProblems(data)
		if err != nil {
			return err
		}
		for _, problem := range problems {
			fn, _, _ := strings.Cut(problem, ":")
			key := filepath.ToSlash(filepath.Dir(rel)) + "/" + fn
			if suiteBuildExemptions[key] == "" {
				t.Errorf("%s: %s", rel, problem)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func manifestExemptionProblems(data []byte) ([]string, error) {
	var manifest struct {
		Tests []struct{ Package, Test string }
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	var problems []string
	for _, test := range manifest.Tests {
		key := strings.TrimPrefix(strings.TrimSuffix(test.Package, "/"), "./") + "/" + test.Test
		if reason, ok := suiteBuildExemptions[key]; ok {
			problems = append(problems, key+": "+reason)
		}
	}
	sort.Strings(problems)
	return problems, nil
}

func TestSuiteBuildExemptionsOutsideManifest(t *testing.T) {
	// Literal oracle: removing or adding an exemption must not shrink or expand
	// this control's coverage along with the implementation table.
	expected := map[string]string{
		"internal/importguard/TestToolMutations":                  "Linux gate control compiles deliberately invalid throwaway modules.",
		"cmd/pql/TestSteeringRunRequestBound":                     "Engine control lowers the relay request limit; it is not release evidence.",
		"cmd/pql-suite/goVersion":                                 "Runner pin query reads go env GOVERSION without building.",
		"internal/confine/TestMacOSEnvironmentDescriptorProbe":    "Engine knockout overlays the descriptor environment probe.",
		"internal/confine/TestMacOSSelfTestWrongOutput":           "Engine knockout overlays a self-test's output.",
		"internal/confine/TestMacOSProductionSelfTestFailure_QH1": "Engine knockout overlays a production self-test failure.",
	}
	if !reflect.DeepEqual(suiteBuildExemptions, expected) {
		t.Fatalf("exemptions=%v want=%v", suiteBuildExemptions, expected)
	}

	data, err := os.ReadFile("../../" + kitpath.Certified + "/suite/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := manifestExemptionProblems(data)
	if err != nil || len(got) != 0 {
		t.Fatalf("problems=%v err=%v", got, err)
	}
	for key, reason := range expected {
		pkg := filepath.ToSlash(filepath.Dir(key))
		name := filepath.Base(key)
		data, err := json.Marshal(map[string]any{"tests": []map[string]string{{"package": pkg, "test": name}}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := manifestExemptionProblems(data)
		want := []string{key + ": " + reason}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("got=%v want=%v err=%v", got, want, err)
		}
	}
}

// QR10: this test checks the clause's behavior.
func TestSuiteBuildBoundaryControls(t *testing.T) {
	for _, row := range []struct {
		name, source string
		want         []string
	}{
		{"Ordinary", `import "os/exec";func TestProbe(){exec.Command("subject")}`, nil},
		{"Direct", `import "os/exec";func TestProbe(){exec.Command("go","build",".")}`, []string{"TestProbe: direct go command"}},
		{"Alias", `import e "os/exec";func TestProbe(){e.Command("go","build",".")}`, []string{"TestProbe: direct go command"}},
		{"Context", `import "os/exec";func TestProbe(){exec.CommandContext(ctx,"go","build",".")}`, []string{"TestProbe: direct go command"}},
		{"Start", `import("os";"os/exec");func TestProbe(){goPath,e:=exec.LookPath("go");os.StartProcess(goPath,args,attrs)}`, []string{"TestProbe: direct go command"}},
		{"Root", `import("os";"path/filepath");func TestProbe(){goPath:=filepath.Join(root,"bin","go");os.StartProcess(goPath,args,attrs)}`, []string{"TestProbe: direct go command"}},
		{"InlineStart", `import("os";"path/filepath");func TestProbe(){os.StartProcess(filepath.Join(root,"bin","go"),args,attrs)}`, []string{"TestProbe: direct go command"}},
		{"Variable", `import "os";var command="go";func TestProbe(){os.StartProcess(command,args,attrs)}`, []string{"TestProbe: direct go command"}},
		{"GOROOTBinary", `import("os/exec";"runtime");func TestProbe(){exec.Command(runtime.GOROOT()+"/bin/go","build")}`, []string{"TestProbe: direct go command"}},
		{"Function", `import "os/exec";func tool()string{return "go"};func TestProbe(){exec.Command(tool(),"build")}`, []string{"TestProbe: direct go command"}},
		{"Shell", `import "os/exec";func TestProbe(){exec.Command("sh","-c","go build .")}`, []string{"TestProbe: direct go command"}},
		{"Composite", `import "os/exec";func TestProbe(){_=&exec.Cmd{Path:"go"}}`, []string{"TestProbe: direct go command"}},
		{"Syscall", `import "syscall";func TestProbe(){syscall.Exec("go",args,env)}`, []string{"TestProbe: direct go command"}},
		{"GOFLAGS", `func TestProbe(){env:=[]string{"GOFLAGS=-overlay=overlay.json"}}`, []string{"TestProbe: overlay"}},
		{"Overlay", `func TestProbe(){args:=[]string{"-overlay","file"}}`, []string{"TestProbe: overlay"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := suiteGoProblems([]byte("package probe\n" + row.source))
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got=%v want=%v err=%v", got, row.want, err)
			}
		})
	}
}

func manifestRoleTagSets(data []byte) ([][]string, error) {
	var manifest struct {
		Roles []struct {
			TagSets [][]string `json:"tag_sets"`
		}
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	tagSets := [][]string{}
	for _, role := range manifest.Roles {
		tagSets = append(tagSets, role.TagSets...)
	}
	return tagSets, nil
}

// QR9: this test checks the clause's behavior.
func TestManifestRoleTagSets(t *testing.T) {
	got, err := manifestRoleTagSets([]byte(`{"roles":[{"tag_sets":[[],["custom_tag"]]},{"tag_sets":[["other_tag","necessity_test"]]}]}`))
	want := [][]string{{}, {"custom_tag"}, {"other_tag", "necessity_test"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("tags=%v want=%v err=%v", got, want, err)
	}
}
