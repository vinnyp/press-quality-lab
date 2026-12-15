package importguard

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

const module = "github.com/vinnyp/press-quality-lab"

// necessity_test is KTD7's test-only renderer tag. Evidence is compiled, never run.
var tagSets = []string{"", "scripted", "necessity_test", "scripted,necessity_test", "macos_evidence", "scripted,macos_evidence", "necessity_test,macos_evidence", "scripted,necessity_test,macos_evidence"}

type listedPackage struct {
	ImportPath string
	Imports    []string
	Deps       []string
	CgoFiles   []string
	Standard   bool
}

func packagesFrom(r io.Reader) ([]listedPackage, error) {
	var result []listedPackage
	dec := json.NewDecoder(r)
	for {
		var p listedPackage
		if err := dec.Decode(&p); err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		result = append(result, p)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("empty dependency list")
	}
	return result, nil
}

func packageName(s string) string {
	return strings.SplitN(s, " [", 2)[0]
}

func dependencyProblems(packages []listedPackage, target string) []string {
	var problems []string
	standard := map[string]bool{}
	for _, p := range packages {
		standard[packageName(p.ImportPath)] = p.Standard
	}
	for _, p := range packages {
		name := packageName(p.ImportPath)
		if !strings.HasPrefix(name, module+"/") {
			continue
		}
		if name == module+"/internal/plan" || name == module+"/internal/rulebook" {
			for _, dep := range append(append([]string(nil), p.Imports...), p.Deps...) {
				dep = packageName(dep)
				if name == module+"/internal/plan" && dep == module+"/internal/judge" {
					problems = append(problems, name+": forbidden dependency "+dep)
				}
				if name == module+"/internal/rulebook" && !standard[dep] {
					problems = append(problems, name+": nonstandard dependency "+dep)
				}
			}
		}
		if slices.Contains([]string{"collect", "observe", "confine", "decide", "record"}, strings.TrimPrefix(name, module+"/internal/")) {
			for _, raw := range append(append([]string(nil), p.Imports...), p.Deps...) {
				if dep := packageName(raw); dep == module+"/internal/standing" {
					problems = append(problems, name+": forbidden standing dependency "+dep)
				}
			}
		}
		footprint := []string{"relay", "relaywire", "recording", "mcp", "unconfined"}
		local := strings.TrimPrefix(name, module+"/internal/")
		for _, raw := range append(append([]string(nil), p.Imports...), p.Deps...) {
			dep := packageName(raw)
			d := strings.TrimPrefix(dep, module+"/internal/")
			if local == "steering" && slices.Contains([]string{"mcp", "gateway", "relay", "relaywire", "unconfined", "confine"}, d) {
				problems = append(problems, name+": forbidden steering dependency "+dep)
			}
			if local == "agent" && !standard[dep] {
				problems = append(problems, name+": nonstandard agent dependency "+dep)
			}
			if local == "gateway" && slices.Contains([]string{"unconfined", "relay", "confine", "judge", "store", "standing"}, d) {
				problems = append(problems, name+": forbidden gateway dependency "+dep)
			}
			if local == "gatewaywire" && strings.HasPrefix(dep, module+"/") && dep != module+"/internal/strictjson" {
				problems = append(problems, name+": forbidden gatewaywire dependency "+dep)
			}
			if (slices.Contains([]string{"confine", "grade", "decide", "collect", "observe"}, local) && slices.Contains(footprint, d)) ||
				(slices.Contains(footprint, local) && slices.Contains([]string{"judge", "store", "standing"}, d)) {
				problems = append(problems, name+": forbidden footprint dependency "+dep)
			}
			if name == module+"/cmd/pql" && dep == module+"/internal/relay" {
				problems = append(problems, name+": forbidden relay dependency")
			}
			if local == "relay" && slices.Contains([]string{"recording", "mcp", "unconfined"}, d) {
				problems = append(problems, name+": forbidden relay dependency "+dep)
			}
			// Test-only imports do not enter the companion executable.
			if name == module+"/cmd/pql-relay" && p.ImportPath == name && !standard[dep] && dep != module+"/internal/relay" && dep != module+"/internal/relaywire" && dep != module+"/internal/credentialtext" {
				problems = append(problems, name+": nonstandard relay command dependency "+dep)
			}
			if p.ImportPath == name && !strings.HasSuffix(name, ".test") && !strings.HasSuffix(name, "_test") && dep == module+"/internal/fakeapi" {
				problems = append(problems, name+": production fakeapi dependency")
			}
			if (local == "confine" || (name == module+"/cmd/pql" && target == "darwin")) && slices.Contains([]string{"crypto/tls", "crypto/x509", "net/http"}, dep) {
				problems = append(problems, name+": forbidden TLS dependency "+dep)
			}
		}
		for _, raw := range p.Imports {
			dep := packageName(raw)
			if name == module+"/internal/confine" && (dep == "net" || dep == "os/exec") {
				problems = append(problems, name+": forbidden spawn dependency "+dep)
			}
			if strings.HasPrefix(dep, "github.com/spf13/") && !strings.HasPrefix(name, module+"/cmd/") {
				problems = append(problems, name+": Cobra outside cmd")
			}
			if (dep == "golang.org/x/sys" || strings.HasPrefix(dep, "golang.org/x/sys/")) && target != "darwin" {
				problems = append(problems, name+": x/sys outside darwin")
			}
			if name == module+"/internal/collect" && (dep == module+"/internal/store" || dep == module+"/internal/judge") {
				problems = append(problems, name+": forbidden dependency "+dep)
			}
			// go list -test also emits augmented packages whose Imports and
			// Deps include test files. Only the original package selects the
			// binary's source; all other rules still inspect test variants.
			if p.ImportPath == name && (dep == module+"/internal/scripted" || dep == module+"/internal/confine" || dep == module+"/internal/unconfined") && name != module+"/cmd/pql" && !(name == module+"/cmd/pql-suite" && dep == module+"/internal/confine") && name != dep && name != dep+".test" && !strings.HasSuffix(name, "_test") {
				problems = append(problems, name+": source selected outside cmd/pql")
			}
		}
		for _, dep := range p.Deps {
			if slices.Contains(p.Imports, dep) {
				continue
			}
			if name == module+"/internal/confine" && (dep == "net" || dep == "os/exec") {
				problems = append(problems, name+": forbidden spawn dependency "+dep)
			}
			if name == module+"/internal/collect" && (dep == module+"/internal/store" || dep == module+"/internal/judge") {
				problems = append(problems, name+": forbidden dependency "+dep)
			}
		}
		// Check transitive dependencies too: a wrapper must not bypass the ban.
		if !strings.HasPrefix(name, module+"/cmd/") {
			for _, dep := range p.Deps {
				if strings.HasPrefix(dep, "github.com/spf13/") && !slices.Contains(p.Imports, dep) {
					problems = append(problems, name+": transitive Cobra outside cmd")
				}
			}
		}
	}
	// x/sys anywhere in the resolved graph is a violation on Linux, including
	// dependencies of third-party packages.
	if target != "darwin" {
		for _, p := range packages {
			if p.ImportPath == "golang.org/x/sys" || strings.HasPrefix(p.ImportPath, "golang.org/x/sys/") {
				problems = append(problems, p.ImportPath+": x/sys outside darwin")
			}
		}
	}
	slices.Sort(problems)
	return slices.Compact(problems)
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func goOutput(t *testing.T, root, target, tags, cgo string, args ...string) []byte {
	t.Helper()
	// os.Environ may already hold any of these keys. Strip them before adding
	// the explicit configuration so nested invocations cannot inherit tags.
	environment := scrubbedEnv()
	flags := "-mod=readonly"
	if tags != "" {
		flags += " -tags=" + tags
	}
	environment = append(environment, "GOOS="+target, "GOARCH=arm64", "CGO_ENABLED="+cgo, "GOFLAGS="+flags, "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off")
	out := suitebuild.List(t, root, environment, args[1:]...)
	return out
}

func TestDependencyMatrix(t *testing.T) {
	root := moduleRoot(t)
	for _, target := range []string{"linux", "darwin"} {
		for _, tags := range tagSets {
			t.Run(target+"/"+tags, func(t *testing.T) {
				out := goOutput(t, root, target, tags, "0", "list", "-deps", "-test", "-json", "./...")
				packages, err := packagesFrom(strings.NewReader(string(out)))
				if err != nil {
					t.Fatal(err)
				}
				if got := dependencyProblems(packages, target); len(got) != 0 {
					t.Fatalf("dependency violations: %v", got)
				}
			})
		}
	}
}

func dependencyDifference(plain, tagged []string) []string {
	var problems []string
	for _, pair := range [][2][]string{{plain, tagged}, {tagged, plain}} {
		for _, dep := range pair[0] {
			if dep != module+"/internal/scripted" && !slices.Contains(pair[1], dep) {
				problems = append(problems, dep)
			}
		}
	}
	slices.Sort(problems)
	return problems
}

func forbiddenDependencies(deps []string) []string {
	var problems []string
	for _, dep := range deps {
		// pflag (required by Cobra) imports net; the launcher inittrace check
		// covers its initialisation.
		if slices.Contains([]string{"crypto/x509", "crypto/tls", "net/http"}, dep) {
			problems = append(problems, dep)
		}
	}
	slices.Sort(problems)
	return problems
}

func TestCommandDependencies(t *testing.T) {
	// QL61: the frozen darwin dependency list guards the launcher evidence boundary.
	root := moduleRoot(t)
	for _, target := range []string{"linux", "darwin"} {
		plain := strings.Fields(string(goOutput(t, root, target, "", "0", "list", "-deps", "./cmd/pql")))
		for _, base := range []string{"", "necessity_test", "macos_evidence", "necessity_test,macos_evidence"} {
			untagged := strings.Fields(string(goOutput(t, root, target, base, "0", "list", "-deps", "./cmd/pql")))
			tagged := strings.Fields(string(goOutput(t, root, target, strings.Trim(base+",scripted", ","), "0", "list", "-deps", "./cmd/pql")))
			if got := dependencyDifference(untagged, tagged); len(got) != 0 {
				t.Errorf("%s %s scripted dependency difference: %v", target, base, got)
			}
			if got := scriptedBuildProblem(untagged, tagged); got != "" {
				t.Error(got)
			}
		}
		if target == "darwin" {
			want, err := os.ReadFile("testdata/pql-darwin-deps.txt")
			if err != nil {
				t.Fatal(err)
			}
			if !dependencyListMatches(want, plain) {
				t.Error("darwin dependency list changed; update requires launcher evidence")
			}
			confined := append(append([]string(nil), plain...), strings.Fields(string(goOutput(t, root, target, "", "0", "list", "-deps", "./internal/confine")))...)
			if got := forbiddenDependencies(confined); len(got) != 0 {
				t.Errorf("forbidden darwin dependencies: %v", got)
			}
		}
	}
}

func scriptedBuildProblem(plain, _ []string) string {
	if slices.Contains(plain, module+"/internal/scripted") {
		return "scripted package present in untagged build"
	}
	return ""
}

func scrubbedEnv(extraKeys ...string) []string {
	keys := append([]string{"GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS", "GOWORK", "GOTOOLCHAIN", "GOPROXY"}, extraKeys...)
	var env []string
	for _, e := range os.Environ() {
		if !slices.Contains(keys, strings.SplitN(e, "=", 2)[0]) {
			env = append(env, e)
		}
	}
	return env
}

func gateStep(t *testing.T, gate, prefix string) string {
	t.Helper()
	var commands []string
	for _, line := range strings.Split(gate, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), prefix) {
			commands = append(commands, line)
		}
	}
	if len(commands) != 1 {
		t.Fatalf("want one gate step %q, got %d", prefix, len(commands))
	}
	return commands[0]
}

func dependencyListMatches(want []byte, deps []string) bool {
	return string(want) == strings.Join(deps, "\n")+"\n"
}

func cgoProblems(packages []listedPackage) []string {
	var problems []string
	for _, p := range packages {
		for _, file := range p.CgoFiles {
			problems = append(problems, p.ImportPath+": "+file)
		}
	}
	slices.Sort(problems)
	return problems
}

func TestNoDarwinCgo(t *testing.T) {
	for _, tags := range tagSets {
		// CGO_ENABLED=1 is essential: cross builds otherwise silently omit CgoFiles.
		out := goOutput(t, moduleRoot(t), "darwin", tags, "1", "list", "-test", "-json", "./...")
		packages, err := packagesFrom(strings.NewReader(string(out)))
		if err != nil {
			t.Fatal(err)
		}
		if got := cgoProblems(packages); len(got) != 0 {
			t.Errorf("darwin cgo files: %v", got)
		}
	}
}

func TestCgoListMutation(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":  "module example.invalid/cgoprobe\n\ngo 1.27.4\n",
		"base.go": "package probe\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want []string) {
		t.Helper()
		out := goOutput(t, root, "darwin", "", "1", "list", "-test", "-json", "./...")
		packages, err := packagesFrom(strings.NewReader(string(out)))
		if err != nil {
			t.Fatal(err)
		}
		if got := cgoProblems(packages); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v; want %v", got, want)
		}
	}
	check(nil)
	if err := os.WriteFile(filepath.Join(root, "probe_darwin.go"), []byte("package probe\nimport \"C\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	check([]string{"example.invalid/cgoprobe: probe_darwin.go"})
}

// Inspect source rather than the host's selected build files: this covers
// unsupported platforms, additional tags, and files hidden by cgo selection.
func sourceProblems(root string) ([]string, error) {
	var problems []string
	var selectors []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			// Like go list ./..., skip testdata: synthetic subjects are
			// separate programs, not packages of this module.
			if entry.Name() == ".git" || entry.Name() == "vendor" || entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			if path != root {
				if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
					return filepath.SkipDir
				} else if !os.IsNotExist(err) {
					return err
				}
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
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		problems = append(problems, probeSourceProblems(filepath.ToSlash(rel), string(data))...)
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "init" {
				problems = append(problems, filepath.ToSlash(rel)+": func init")
			}
		}
		selects := false
		for _, imp := range file.Imports {
			dep, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if filepath.ToSlash(filepath.Dir(rel)) == "cmd/pql-suite" && dep == module+"/internal/confine" && !suiteUtilityOnly(file, imp) {
				problems = append(problems, filepath.ToSlash(rel)+": source selected outside cmd/pql")
			}
			if strings.HasPrefix(filepath.ToSlash(rel), "cmd/") && dep == module+"/internal/steeringprobe" {
				problems = append(problems, filepath.ToSlash(rel)+": forbidden steering probe import")
			}
			if dep == "C" {
				problems = append(problems, filepath.ToSlash(rel)+": import C")
			}
			if dep == module+"/internal/scripted" || (dep == module+"/internal/confine" && !hiddenOnly(file, imp)) {
				selects = true
			}
		}
		if selects && strings.HasPrefix(filepath.ToSlash(rel), "cmd/pql/") && !strings.HasSuffix(rel, "_test.go") {
			selectors = append(selectors, rel)
		}
		return nil
	})
	if len(selectors) > 2 {
		problems = append(problems, "cmd/pql: source selection in more than two files")
	}
	slices.Sort(problems)
	return problems, err
}

// The suite reads confinement metadata; it never selects a subject source.
func suiteUtilityOnly(file *ast.File, imp *ast.ImportSpec) bool {
	name := "confine"
	if imp.Name != nil {
		name = imp.Name.Name
	}
	if name == "." || name == "_" {
		return false
	}
	allowed := map[string]bool{"Paths": true, "Arguments": true, "LoadCensusCatalog": true}
	valid := true
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == name && !allowed[sel.Sel.Name] {
				valid = false
			}
		}
		return true
	})
	return valid
}

// hiddenOnly exempts uses by identifier, independent of the file name.
func hiddenOnly(file *ast.File, imp *ast.ImportSpec) bool {
	name := "confine"
	if imp.Name != nil {
		name = imp.Name.Name
	}
	seen, only := false, true
	allowed := map[string]bool{
		"HiddenPrefix":         true,
		"SelfTestMode":         true,
		"SelfTestHidden":       true,
		"DecoyMode":            true,
		"CensusMode":           true,
		"CensusHidden":         true,
		"ValidCensusOperation": true,
		"DecoyHidden":          true,
		"LauncherMode":         true,
		"FastMode":             true,
		"LauncherArgs":         true,
		"Hidden":               true,
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
				seen = true
				if !allowed[sel.Sel.Name] {
					only = false
				}
			}
		}
		return true
	})
	return seen && only
}

func TestModuleSource(t *testing.T) {
	problems, err := sourceProblems(moduleRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("source violations: %v", problems)
	}
}

func TestDependencyClassifier(t *testing.T) {
	for _, tc := range []struct {
		name, json, target string
		want               []string
	}{
		{"transitive spawn", `{"ImportPath":"` + module + `/internal/confine","Deps":["os/exec","net"]}`, "darwin", []string{module + "/internal/confine: forbidden spawn dependency net", module + "/internal/confine: forbidden spawn dependency os/exec"}},
		{"transitive collect", `{"ImportPath":"` + module + `/internal/collect","Deps":["` + module + `/internal/judge","` + module + `/internal/store"]}`, "darwin", []string{module + "/internal/collect: forbidden dependency " + module + "/internal/judge", module + "/internal/collect: forbidden dependency " + module + "/internal/store"}},
		{"pflag", `{"ImportPath":"` + module + `/internal/a","Imports":["github.com/spf13/pflag"]}`, "darwin", []string{module + "/internal/a: Cobra outside cmd"}},
		{"transitive pflag", `{"ImportPath":"` + module + `/internal/a","Deps":["github.com/spf13/pflag"]}`, "darwin", []string{module + "/internal/a: transitive Cobra outside cmd"}},
		{"clean command", `{"ImportPath":"` + module + `/cmd/pql","Imports":["github.com/spf13/cobra"]}`, "linux", nil},
		{"spawn exec", `{"ImportPath":"` + module + `/internal/confine","Imports":["os/exec"]}`, "darwin", []string{module + "/internal/confine: forbidden spawn dependency os/exec"}},
		{"spawn net", `{"ImportPath":"` + module + `/internal/confine","Imports":["net"]}`, "darwin", []string{module + "/internal/confine: forbidden spawn dependency net"}},
		{"darwin cobra", `{"ImportPath":"` + module + `/internal/confine","Imports":["github.com/spf13/cobra"]}`, "darwin", []string{module + "/internal/confine: Cobra outside cmd"}},
		{"test variant cobra", `{"ImportPath":"` + module + `/internal/a [` + module + `/internal/a.test]","Imports":["github.com/spf13/cobra"]}`, "darwin", []string{module + "/internal/a: Cobra outside cmd"}},
		{"transitive cobra", `{"ImportPath":"` + module + `/internal/a","Deps":["github.com/spf13/cobra"]}`, "linux", []string{module + "/internal/a: transitive Cobra outside cmd"}},
		{"linux syscall", `{"ImportPath":"golang.org/x/sys/unix"}`, "linux", []string{"golang.org/x/sys/unix: x/sys outside darwin"}},
		{"darwin syscall", `{"ImportPath":"golang.org/x/sys/unix"}`, "darwin", nil},
		{"collect store", `{"ImportPath":"` + module + `/internal/collect","Imports":["` + module + `/internal/store"]}`, "linux", []string{module + "/internal/collect: forbidden dependency " + module + "/internal/store"}},
		{"collect judge", `{"ImportPath":"` + module + `/internal/collect","Imports":["` + module + `/internal/judge"]}`, "linux", []string{module + "/internal/collect: forbidden dependency " + module + "/internal/judge"}},
		{"collect inputs", `{"ImportPath":"` + module + `/internal/collect","Imports":["` + module + `/internal/observe","` + module + `/internal/plan","` + module + `/internal/decide"]}`, "linux", nil},
		{"confine test driver", `{"ImportPath":"` + module + `/internal/confine.test","Imports":["` + module + `/internal/confine"]}`, "darwin", nil},
		{"source selection", `{"ImportPath":"` + module + `/internal/grade","Imports":["` + module + `/internal/confine"]}`, "darwin", []string{module + "/internal/grade: source selected outside cmd/pql"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			packages, err := packagesFrom(strings.NewReader(tc.json))
			if err != nil {
				t.Fatal(err)
			}
			if got := dependencyProblems(packages, tc.target); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v; want %v", got, tc.want)
			}
		})
	}
	for _, input := range []string{"", "not json", "{} trailing"} {
		if _, err := packagesFrom(strings.NewReader(input)); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestSourceSelectionClassifier(t *testing.T) {
	// KTD11: only production imports choose the binary's source.
	for _, tc := range []struct {
		name, path string
		want       []string
	}{
		{"ProductionScripted", module + "/internal/grade", []string{module + "/internal/grade: source selected outside cmd/pql"}},
		{"TestScripted", module + "/internal/grade [" + module + "/internal/grade.test]", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			packages := []listedPackage{{ImportPath: tc.path, Imports: []string{module + "/internal/scripted"}, Deps: []string{module + "/internal/scripted"}}}
			if got := dependencyProblems(packages, "darwin"); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v; want %v", got, tc.want)
			}
		})
	}
}

func TestScopeDependencyClassifier(t *testing.T) {
	// KTD11: plan cannot reach judge; rulebook imports only the standard library.
	for _, tc := range []struct {
		name string
		pkg  listedPackage
		want []string
	}{
		{"PlanDirect", listedPackage{ImportPath: module + "/internal/plan", Imports: []string{module + "/internal/judge"}}, []string{module + "/internal/plan: forbidden dependency " + module + "/internal/judge"}},
		{"PlanTransitive", listedPackage{ImportPath: module + "/internal/plan", Deps: []string{module + "/internal/judge"}}, []string{module + "/internal/plan: forbidden dependency " + module + "/internal/judge"}},
		{"RulebookInternal", listedPackage{ImportPath: module + "/internal/rulebook", Imports: []string{module + "/internal/jcs"}}, []string{module + "/internal/rulebook: nonstandard dependency " + module + "/internal/jcs"}},
		{"RulebookExternal", listedPackage{ImportPath: module + "/internal/rulebook", Imports: []string{"example.invalid/library"}}, []string{module + "/internal/rulebook: nonstandard dependency example.invalid/library"}},
		{"RulebookTransitive", listedPackage{ImportPath: module + "/internal/rulebook", Deps: []string{module + "/internal/jcs"}}, []string{module + "/internal/rulebook: nonstandard dependency " + module + "/internal/jcs"}},
		{"RulebookStandard", listedPackage{ImportPath: module + "/internal/rulebook", Imports: []string{"fmt"}, Deps: []string{"fmt"}}, nil},
		{"PlanLeaf", listedPackage{ImportPath: module + "/internal/plan", Imports: []string{module + "/internal/rulebook"}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			packages := []listedPackage{tc.pkg, {ImportPath: "fmt", Standard: true}}
			if got := dependencyProblems(packages, "darwin"); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v; want %v", got, tc.want)
			}
		})
	}
}

func TestSourceMutations(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         []string
	}{
		{"clean", "package fixture\n// func init() is only a comment\n", nil},
		{"init", "package fixture\nfunc init() {}\n", []string{"probe.go: func init"}},
		{"cgo", "//go:build darwin && unexpected_tag\n\npackage fixture\nimport `C`\n", []string{"probe.go: import C"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "probe.go"), []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := sourceProblems(root)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v; want %v", got, tc.want)
			}
		})
	}

	for _, tc := range []struct {
		name  string
		files int
		want  []string
	}{
		{"TwoSelectors", 2, nil},
		{"ThreeSelectors", 3, []string{"cmd/pql: source selection in more than two files"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "cmd", "pql")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < tc.files; i++ {
				path := filepath.Join(dir, fmt.Sprintf("selector%d.go", i))
				if err := os.WriteFile(path, []byte("package main\nimport _ \""+module+"/internal/confine\"\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := sourceProblems(root)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v; want %v", got, tc.want)
			}
		})
	}
}

func TestSourceScope(t *testing.T) {
	root := t.TempDir()
	for name, source := range map[string]string{
		"testdata/subject/probe.go": "package main\nfunc init() {}\n",
		"probe_test.go":             "//go:build unexpected_tag\n\npackage probe\nfunc init() {}\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := sourceProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"probe_test.go: func init"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v; want %v", got, want)
	}
}

func TestDependencyListMutations(t *testing.T) {
	for _, tc := range []struct {
		name          string
		plain, tagged []string
		want          string
	}{
		{"ScriptedBoth", []string{module + "/internal/scripted"}, []string{module + "/internal/scripted"}, "scripted package present in untagged build"},
		{"ScriptedTaggedOnly", nil, []string{module + "/internal/scripted"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := scriptedBuildProblem(tc.plain, tc.tagged); got != tc.want {
				t.Fatalf("scripted build problem: got %q want %q", got, tc.want)
			}
		})
	}

	if !dependencyListMatches([]byte("fmt\nos\n"), []string{"fmt", "os"}) {
		t.Fatal("clean dependency list rejected")
	}
	for _, changed := range []string{"fmt\n", "fmt\nos\nnet\n", "os\nfmt\n"} {
		if dependencyListMatches([]byte(changed), []string{"fmt", "os"}) {
			t.Fatalf("accepted changed dependency list %q", changed)
		}
	}
	if got := dependencyDifference([]string{"fmt"}, []string{"fmt", module + "/internal/scripted"}); len(got) != 0 {
		t.Fatal(got)
	}
	if got := dependencyDifference([]string{"fmt"}, []string{"fmt", "os"}); !reflect.DeepEqual(got, []string{"os"}) {
		t.Fatal(got)
	}
	for _, dep := range []string{"crypto/x509", "crypto/tls", "net/http"} {
		if got := forbiddenDependencies([]string{"fmt", dep}); !reflect.DeepEqual(got, []string{dep}) {
			t.Fatal(got)
		}
		for _, name := range []string{module + "/internal/confine", module + "/cmd/pql"} {
			if got := dependencyProblems([]listedPackage{{ImportPath: name}}, "darwin"); len(got) != 0 {
				t.Fatal(got)
			}
			want := []string{name + ": forbidden TLS dependency " + dep}
			if got := dependencyProblems([]listedPackage{{ImportPath: name, Deps: []string{dep}}}, "darwin"); !reflect.DeepEqual(got, want) {
				t.Fatalf("%s dependency: got %v want %v", name, got, want)
			}
		}
	}
	if got := forbiddenDependencies([]string{"fmt", "net"}); len(got) != 0 {
		t.Fatal(got)
	}
}

// These controls use throwaway modules, never the real tree. They exercise the
// same vet and compile-only commands as the gate without running any binary.
func TestToolMutations(t *testing.T) {
	for _, tc := range []struct {
		name, target, tag, filename string
		args                        []string
		clean, defect, diagnostic   string
	}{
		{"scripted vet", "linux", "scripted", "probe.go", []string{"vet", "./..."}, "//go:build scripted\n\npackage probe\nimport \"fmt\"\nfunc Probe() string { return fmt.Sprintf(\"%d\", 1) }\n", "//go:build scripted\n\npackage probe\nimport \"fmt\"\nfunc Probe() string { return fmt.Sprintf(\"%d\", \"bad\") }\n", "format %d has arg"},
		{"darwin vet", "darwin", "", "probe_darwin.go", []string{"vet", "./..."}, "package probe\nimport \"fmt\"\nfunc Probe() string { return fmt.Sprintf(\"%d\", 1) }\n", "package probe\nimport \"fmt\"\nfunc Probe() string { return fmt.Sprintf(\"%d\", \"bad\") }\n", "format %d has arg"},
		{"evidence compile", "darwin", "macos_evidence", "probe_test.go", []string{"test", "-c", "-vet=off", "-o", "probe.test", "."}, "//go:build macos_evidence\n\npackage probe\nimport \"testing\"\nfunc TestEvidence(t *testing.T) { t.Log(\"compiled only\") }\n", "//go:build macos_evidence\n\npackage probe\nimport \"testing\"\nfunc TestEvidence(t *testing.T) { missingEvidenceSymbol() }\n", "undefined: missingEvidenceSymbol"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for name, content := range map[string]string{"go.mod": "module example.invalid/gateprobe\n\ngo 1.27.3\n", "base.go": "package probe\n", tc.filename: tc.clean} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			run := func() ([]byte, error) {
				cmd := exec.Command("go", tc.args...)
				cmd.Dir = root
				cmd.Env = scrubbedEnv()
				cmd.Env = append(cmd.Env, "GOOS="+tc.target, "GOARCH=arm64", "CGO_ENABLED=0", "GOFLAGS=-mod=readonly -tags="+tc.tag, "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off")
				return cmd.CombinedOutput()
			}
			if out, err := run(); err != nil {
				t.Fatalf("clean control: %v\n%s", err, out)
			}
			if err := os.WriteFile(filepath.Join(root, tc.filename), []byte(tc.defect), 0600); err != nil {
				t.Fatal(err)
			}
			out, err := run()
			if err == nil || !strings.Contains(string(out), tc.diagnostic) {
				t.Fatalf("defect was not caught by expected check: %v\n%s", err, out)
			}
		})
	}
}

// Read the actual gate steps so changes to their flags exercise these controls.
// Only the step wrapper is replaced; bash expands the gate's command verbatim.
func TestTaggedLintControls(t *testing.T) {
	gate, err := os.ReadFile(filepath.Join(moduleRoot(t), "gate.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, variant := range []struct{ target, tags string }{
		{"linux", "scripted"},
		{"darwin", ""},
		{"darwin", "scripted"},
		{"darwin", "necessity_test"},
		{"darwin", "scripted,necessity_test"},
	} {
		for _, lint := range []struct{ tool, clean, defect, diagnostic string }{
			{"vet", `return fmt.Errorf("%d", 1)`, `return fmt.Errorf("%d", "bad")`, "format %d has arg"},
			{"errcheck", "if err := F(); err != nil { return err }; return nil", "F(); return nil", "F()"},
			{"staticcheck", "return nil", "if v == v { return nil }; return nil", "SA4000"},
			{"exhaustive", "switch v { case First, Second: return nil }; return nil", "switch v { case First: return nil }; return nil", "missing cases in expression switch: Second"},
		} {
			t.Run(variant.target+"/"+variant.tags+"/"+lint.tool, func(t *testing.T) {
				prefix := "step \"" + lint.tool + "-$tags\" "
				if variant.target == "darwin" {
					prefix = "step \"darwin-" + lint.tool + "-$label\" "
				}
				command := gateStep(t, string(gate), prefix)
				root := t.TempDir()
				for name, content := range map[string]string{
					"go.mod":  "module example.invalid/lintprobe\n\ngo 1.27.3\n",
					"base.go": "package probe\n",
				} {
					if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
						t.Fatal(err)
					}
				}
				constraint := strings.ReplaceAll(variant.tags, ",", " && ")
				if variant.target == "darwin" {
					constraint = strings.TrimSuffix("darwin && "+constraint, " && ")
				}
				header := "//go:build " + constraint + "\n\npackage probe\nimport \"fmt\"\nvar _ = fmt.Sprint\ntype Value int\nconst (First Value = iota; Second)\nfunc F() error { return nil }\nfunc Probe(v Value) error { "
				for _, control := range []struct{ name, body string }{{"clean", lint.clean}, {"defect", lint.defect}} {
					if err := os.WriteFile(filepath.Join(root, "probe.go"), []byte(header+control.body+" }\n"), 0600); err != nil {
						t.Fatal(err)
					}
					cmd := exec.Command("bash", "-eu", "-c", `
step() { shift; "$@"; }
flags="-mod=readonly${tags:+ -tags=$tags}"
label="${tags:-plain}"
export PATH="${GATE_TOOLS_BIN:-$HOME/.gate-tools/go/bin}:$PATH"
`+command)
					cmd.Dir = root
					cmd.Env = scrubbedEnv("tags")
					cmd.Env = append(cmd.Env, "GOOS="+variant.target, "GOARCH=arm64", "CGO_ENABLED=0", "GOFLAGS=-mod=readonly", "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "tags="+variant.tags)
					out, err := cmd.CombinedOutput()
					if control.name == "clean" {
						if err != nil || len(out) != 0 {
							t.Fatalf("clean control: %v\n%s", err, out)
						}
					} else if err == nil || !strings.Contains(string(out), lint.diagnostic) {
						t.Fatalf("defect was not caught by %s: %v\n%s", lint.tool, err, out)
					}
				}
			})
		}
	}
}

func TestGateTagSets(t *testing.T) {
	// KTD7, QH9: pin supported architectures and execute the pure oracle variants.
	b, err := os.ReadFile(filepath.Join(moduleRoot(t), "gate.sh"))
	if err != nil {
		t.Fatal(err)
	}
	var lists []string
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "for tags in ") {
			lists = append(lists, line)
		}
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !supportedDarwinArchitecture(line) {
			t.Fatalf("darwin architecture not pinned: %s", line)
		}
	}
	want := []string{"for tags in scripted necessity_test scripted,necessity_test; do", "for tags in '' scripted necessity_test scripted,necessity_test; do"}
	if !reflect.DeepEqual(lists, want) {
		t.Fatalf("gate tag sets: got %q want %q", lists, want)
	}
}

// Execute the actual script's test and compile-only steps in a throwaway module.
func TestGateExecutionControls(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(moduleRoot(t), "gate.sh"))
	if err != nil {
		t.Fatal(err)
	}
	gate := string(b)
	for _, kind := range []string{"plain", "test", "evidence"} {
		t.Run(kind, func(t *testing.T) {
			prefix := `step "test-$tags" `
			if kind == "plain" {
				prefix = `step test `
			}
			if kind == "evidence" {
				prefix = `step "darwin-evidence-compile-$label" `
			}
			command := gateStep(t, gate, prefix)
			prelude := `step() { shift; "$@"; }
export GOPROXY=off GOTOOLCHAIN=local CGO_ENABLED=0 GOFLAGS=-mod=readonly
tags=scripted
label=scripted
`
			tag := "scripted"
			if kind == "plain" {
				tag = ""
			}
			if kind == "evidence" {
				start := strings.Index(gate, "compile_evidence() {")
				end := strings.Index(gate[start:], "\n}\n")
				if start < 0 || end < 0 {
					t.Fatal("missing compile_evidence function")
				}
				prelude += gate[start:start+end+3] + "\n"
				tag = "scripted && macos_evidence"
			}
			root := t.TempDir()
			for name, content := range map[string]string{"go.mod": "module example.invalid/executionprobe\n\ngo 1.27.4\n", "base.go": "package probe\n"} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			for _, defect := range []bool{false, true} {
				body := `t.Log("clean")`
				diagnostic := ""
				if defect {
					if kind != "evidence" {
						body = `t.Fatal("planted test failure")`
						diagnostic = "planted test failure"
					} else {
						body = `missingEvidenceSymbol()`
						diagnostic = "undefined: missingEvidenceSymbol"
					}
				}
				constraint := ""
				if tag != "" {
					constraint = "//go:build " + tag + "\n\n"
				}
				source := constraint + "package probe\nimport \"testing\"\nfunc TestProbe(t *testing.T){" + body + "}\n"
				if err := os.WriteFile(filepath.Join(root, "probe_test.go"), []byte(source), 0600); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("bash", "-eu", "-c", prelude+command)
				cmd.Dir = root
				cmd.Env = scrubbedEnv()
				target, arch := "darwin", "arm64"
				if kind != "evidence" {
					target, arch = runtime.GOOS, runtime.GOARCH
				}
				cmd.Env = append(cmd.Env, "GOOS="+target, "GOARCH="+arch)
				out, err := cmd.CombinedOutput()
				if !defect && err != nil {
					t.Fatalf("clean gate execution: %v %s", err, out)
				}
				if defect && (err == nil || !strings.Contains(string(out), diagnostic)) {
					t.Fatalf("gate execution missed defect: %v %s", err, out)
				}
			}
		})
	}
}

func supportedDarwinArchitecture(line string) bool {
	if !strings.Contains(line, "GOOS=darwin") || strings.Contains(line, "GOARCH=arm64") {
		return true
	}
	return line == "step darwin-amd64-build env GOOS=darwin GOARCH=amd64 GOFLAGS=-mod=readonly go build ./..." || line == "step darwin-amd64-vet env GOOS=darwin GOARCH=amd64 GOFLAGS=-mod=readonly go vet ./..."
}

func TestGateDarwinArchitectureControl(t *testing.T) {
	// KTD7, QH9: only arm64 can execute the native self-test witnesses.
	for _, row := range []struct {
		name, line string
		want       bool
	}{
		{"Arm64", "GOOS=darwin GOARCH=arm64 go test", true},
		{"AMD64", "GOOS=darwin GOARCH=amd64 go test", false},
		{"AMD64Build", "step darwin-amd64-build env GOOS=darwin GOARCH=amd64 GOFLAGS=-mod=readonly go build ./...", true},
		{"AMD64Vet", "step darwin-amd64-vet env GOOS=darwin GOARCH=amd64 GOFLAGS=-mod=readonly go vet ./...", true},
		{"PrefixedBuild", "go test ./...; step darwin-amd64-build env GOOS=darwin GOARCH=amd64 GOFLAGS=-mod=readonly go build ./...", false},
		{"PrefixedVet", "go test ./...; step darwin-amd64-vet env GOOS=darwin GOARCH=amd64 GOFLAGS=-mod=readonly go vet ./...", false},
		{"Unpinned", "GOOS=darwin go test", false},
		{"Linux", "GOOS=linux GOARCH=amd64 go test", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := supportedDarwinArchitecture(row.line); got != row.want {
				t.Fatalf("got %t want %t", got, row.want)
			}
		})
	}
}

func TestPR16HiddenSelector(t *testing.T) {
	// KTD11: hidden dispatch alone is exempt, while a mixed file still selects.
	for _, row := range []struct {
		name, body string
		want       int
	}{
		{"HiddenOnly", `var _ = c.Hidden`, 0},
		{"Mixed", `var _ = c.Hidden; var _ = c.NewSource`, 1},
		{"Builder", `var _ = c.Hidden; var _ = c.ProductionBuilder`, 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "cmd/pql")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("selector%d.go", i)), []byte("package main\nimport _ \""+module+"/internal/confine\"\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "renamed.go"), []byte("package main\nimport c \""+module+"/internal/confine\"\n"+row.body), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := sourceProblems(root)
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			if row.want == 1 {
				want = []string{"cmd/pql: source selection in more than two files"}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v want %v", got, want)
			}
		})
	}
}

// Each row changes only the dependency named by its rule, beside a clean control.
func TestFootprintDependencyRules(t *testing.T) {
	for _, source := range []string{"confine", "grade", "decide", "collect", "observe", "relay", "relaywire", "recording", "mcp", "unconfined"} {
		targets := []string{"relay", "relaywire", "recording", "mcp", "unconfined"}
		if slices.Contains([]string{"relay", "relaywire", "recording", "mcp", "unconfined"}, source) {
			targets = []string{"judge", "store", "standing"}
		}
		for _, target := range targets {
			for _, transitive := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/transitive=%t", source, target, transitive), func(t *testing.T) {
					name := module + "/internal/" + source
					p := listedPackage{ImportPath: name}
					if got := dependencyProblems([]listedPackage{p}, "darwin"); len(got) != 0 {
						t.Fatal(got)
					}
					dep := module + "/internal/" + target
					if transitive {
						p.Deps = []string{dep}
					} else {
						p.Imports = []string{dep}
					}
					want := []string{name + ": forbidden footprint dependency " + dep}
					if target == "unconfined" && !transitive {
						want = append(want, name+": source selected outside cmd/pql")
					}
					slices.Sort(want)
					if got := dependencyProblems([]listedPackage{p}, "darwin"); !reflect.DeepEqual(got, want) {
						t.Fatalf("got %v want %v", got, want)
					}
				})
			}
		}
	}
	for _, target := range []string{"crypto/tls", "crypto/x509", "net/http"} {
		p := listedPackage{ImportPath: module + "/internal/confine"}
		if got := dependencyProblems([]listedPackage{p}, "darwin"); len(got) != 0 {
			t.Fatal(got)
		}
		p.Deps = []string{target}
		want := []string{module + "/internal/confine: forbidden TLS dependency " + target}
		if got := dependencyProblems([]listedPackage{p}, "darwin"); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	for _, name := range []string{module + "/cmd/pql", module + "/internal/relay", module + "/internal/relay [" + module + "/internal/relay.test]"} {
		p := listedPackage{ImportPath: name}
		if got := dependencyProblems([]listedPackage{p}, "linux"); len(got) != 0 {
			t.Fatal(got)
		}
		p.Imports = []string{module + "/internal/fakeapi"}
		var want []string
		if name == packageName(name) {
			want = []string{name + ": production fakeapi dependency"}
		}
		if got := dependencyProblems([]listedPackage{p}, "linux"); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	for _, target := range []string{"confine", "scripted", "unconfined"} {
		for _, name := range []string{module + "/cmd/pql", module + "/cmd/pql-other", module + "/internal/other"} {
			p := listedPackage{ImportPath: name, Imports: []string{module + "/internal/" + target}}
			var want []string
			if name != module+"/cmd/pql" {
				want = []string{name + ": source selected outside cmd/pql"}
			}
			if got := dependencyProblems([]listedPackage{p}, "darwin"); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v want %v", got, want)
			}
		}
	}
}

func TestSuiteUtilitySelection(t *testing.T) {
	for _, member := range []string{"Paths", "Arguments", "LoadCensusCatalog", "NewSource", "ProductionBuilder"} {
		t.Run(member, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "cmd/pql-suite")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			source := "package main\nimport c \"" + module + "/internal/confine\"\nvar _ = c." + member + "\n"
			if err := os.WriteFile(filepath.Join(dir, "probe.go"), []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := sourceProblems(root)
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			if member == "NewSource" || member == "ProductionBuilder" {
				want = []string{"cmd/pql-suite/probe.go: source selected outside cmd/pql"}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v want %v", got, want)
			}
		})
	}
}

func TestRelayCommandBoundaries(t *testing.T) {
	for _, row := range []struct{ name, dep, problem string }{
		{"cmd/pql", "relay", "forbidden relay dependency"},
		{"cmd/pql-relay", "judge", "nonstandard relay command dependency " + module + "/internal/judge"},
		{"internal/relay", "recording", "forbidden relay dependency " + module + "/internal/recording"},
		{"internal/relay", "mcp", "forbidden relay dependency " + module + "/internal/mcp"},
		{"internal/relay", "unconfined", "forbidden relay dependency " + module + "/internal/unconfined"},
	} {
		for _, transitive := range []bool{false, true} {
			p := listedPackage{ImportPath: module + "/" + row.name}
			if got := dependencyProblems([]listedPackage{p}, "darwin"); len(got) != 0 {
				t.Fatal(got)
			}
			dep := module + "/internal/" + row.dep
			if transitive {
				p.Deps = []string{dep}
			} else {
				p.Imports = []string{dep}
			}
			want := []string{p.ImportPath + ": " + row.problem}
			if row.dep == "unconfined" && !transitive {
				want = append(want, p.ImportPath+": source selected outside cmd/pql")
			}
			slices.Sort(want)
			if got := dependencyProblems([]listedPackage{p}, "darwin"); !reflect.DeepEqual(got, want) {
				t.Fatalf("%s: got %v want %v", row.name, got, want)
			}
		}
	}
	for _, dep := range []string{"fmt", module + "/internal/relay", module + "/internal/relaywire"} {
		p := listedPackage{ImportPath: module + "/cmd/pql-relay", Imports: []string{dep}}
		if got := dependencyProblems([]listedPackage{p, {ImportPath: "fmt", Standard: true}}, "linux"); len(got) != 0 {
			t.Fatal(got)
		}
	}
}

func TestGatewayDependencies(t *testing.T) {
	for _, local := range []string{"gateway", "gatewaywire"} {
		denied := []string{"unconfined", "relay", "confine", "judge", "store", "standing"}
		if local == "gatewaywire" {
			denied = append(denied, "gateway", "relaywire")
		}
		for _, dep := range denied {
			for _, transitive := range []bool{false, true} {
				p := listedPackage{ImportPath: module + "/internal/" + local}
				path := module + "/internal/" + dep
				if transitive {
					p.Deps = []string{path}
				} else {
					p.Imports = []string{path}
				}
				want := []string{p.ImportPath + ": forbidden " + local + " dependency " + path}
				if !transitive && (dep == "unconfined" || dep == "confine") {
					want = append(want, p.ImportPath+": source selected outside cmd/pql")
				}
				slices.Sort(want)
				if got := dependencyProblems([]listedPackage{p}, "darwin"); !reflect.DeepEqual(got, want) {
					t.Fatalf("%s %s: got %v want %v", local, dep, got, want)
				}
			}
		}
		p := listedPackage{ImportPath: module + "/internal/" + local, Imports: []string{module + "/internal/strictjson", "io"}}
		if got := dependencyProblems([]listedPackage{p}, "darwin"); len(got) != 0 {
			t.Fatal(got)
		}
	}
}

func TestAgentDependencies(t *testing.T) {
	name := module + "/internal/agent"
	for _, transitive := range []bool{false, true} {
		for _, dep := range []string{"fmt", module + "/internal/strictjson", "example.invalid/other"} {
			p := listedPackage{ImportPath: name}
			if transitive {
				p.Deps = []string{dep}
			} else {
				p.Imports = []string{dep}
			}
			var want []string
			if dep != "fmt" {
				want = []string{name + ": nonstandard agent dependency " + dep}
			}
			got := dependencyProblems([]listedPackage{p, {ImportPath: "fmt", Standard: true}}, "linux")
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("dependency %s transitive %t: got %v want %v", dep, transitive, got, want)
			}
		}
	}
}

func TestSteeringDependencies(t *testing.T) {
	for _, dep := range []string{"mcp", "gateway", "relay", "relaywire", "unconfined", "confine", "jcs"} {
		for _, transitive := range []bool{false, true} {
			p := listedPackage{ImportPath: module + "/internal/steering"}
			path := module + "/internal/" + dep
			if transitive {
				p.Deps = []string{path}
			} else {
				p.Imports = []string{path}
			}
			var want []string
			if dep != "jcs" {
				want = []string{p.ImportPath + ": forbidden steering dependency " + path}
			}
			if !transitive && (dep == "unconfined" || dep == "confine") {
				want = append(want, p.ImportPath+": source selected outside cmd/pql")
			}
			slices.Sort(want)
			if got := dependencyProblems([]listedPackage{p}, "darwin"); !reflect.DeepEqual(got, want) {
				t.Fatalf("%s transitive %t: got %v want %v", dep, transitive, got, want)
			}
		}
	}
}
