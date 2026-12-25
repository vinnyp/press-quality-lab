package docrefs

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

// Enable at the final seal: docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md U21.
const steeringPendingTestsMustBeEmpty = false

func steeringPendingProblems(tree fs.FS, cases, pending string, requireEmpty bool) []string {
	var problems []string
	listed := listEntries(pending)
	named := map[string]bool{}
	section := strings.SplitN(cases, "## Not expressible as a case\n", 2)
	if len(section) != 2 {
		return []string{"missing Not expressible as a case section"}
	}
	body := strings.SplitN(section[1], "\n## ", 2)[0]
	reference := regexp.MustCompile("`([^`]+_test.go:Test[A-Za-z0-9_]+)`")
	for _, line := range strings.Split(body, "\n") {
		if !regexp.MustCompile(`^- LS[0-9]+: `).MatchString(line) && !strings.Contains(line, "The live agent is built after this version") {
			continue
		}
		matches := reference.FindAllStringSubmatch(line, -1)
		if len(matches) == 0 && !steeringDeferredLimit(line) {
			problems = append(problems, "limit names no engine test: "+line)
		}
		for _, match := range matches {
			named[match[1]] = true
		}
	}
	all := map[string]bool{}
	for name := range named {
		all[name] = true
	}
	for name := range listed {
		all[name] = true
	}
	for name := range all {
		parts := strings.Split(name, ":")
		if len(parts) != 2 || !fs.ValidPath(parts[0]) || !strings.HasSuffix(parts[0], "_test.go") {
			problems = append(problems, "invalid test reference: "+name)
			continue
		}
		exists := false
		data, err := fs.ReadFile(tree, parts[0])
		if err == nil {
			file, parseErr := parser.ParseFile(token.NewFileSet(), parts[0], data, 0)
			if parseErr != nil {
				problems = append(problems, "cannot parse test file: "+name)
				continue
			}
			for _, decl := range file.Decls {
				f, ok := decl.(*ast.FuncDecl)
				if !ok || f.Recv != nil || f.Name.Name != parts[1] || f.Type.Results != nil || f.Type.Params == nil || len(f.Type.Params.List) != 1 {
					continue
				}
				star, ok := f.Type.Params.List[0].Type.(*ast.StarExpr)
				if !ok {
					continue
				}
				sel, ok := star.X.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				pkg, ok := sel.X.(*ast.Ident)
				exists = ok && pkg.Name == "testing" && sel.Sel.Name == "T"
			}
		} else if !os.IsNotExist(err) {
			problems = append(problems, "cannot read test file: "+name)
			continue
		}
		if listed[name] && exists {
			problems = append(problems, "implemented test still pending: "+name)
		}
		if named[name] && !exists && !listed[name] {
			problems = append(problems, "missing test is not pending: "+name)
		}
		if listed[name] && !named[name] {
			problems = append(problems, "pending test has no limit: "+name)
		}
	}
	if requireEmpty && len(listed) > 0 {
		problems = append(problems, "pending tests remain at seal")
	}
	sort.Strings(problems)
	return problems
}

func steeringDeferredLimit(line string) bool {
	if !strings.Contains(line, "The live agent is built after this version") {
		return false
	}
	id := strings.SplitN(strings.TrimPrefix(line, "- "), ": ", 2)[0]
	switch id {
	case "LS15", "LS16", "LS17", "LS23", "LS37", "LS44":
		return true
	default:
		tags := regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(strings.SplitN(line, ": ", 2)[0], -1)
		if len(tags) == 0 {
			return false
		}
		for _, tag := range tags {
			if tag[1] != "refusal:agent_policy_managed" && tag[1] != "refusal:agent_unavailable" {
				return false
			}
		}
		return true
	}
}

func TestSteeringPendingTests(t *testing.T) {
	cases, err := os.ReadFile("../../" + kitpath.Steering + "/CASES.md")
	if err != nil {
		t.Fatal(err)
	}
	pending, err := os.ReadFile("steering-pending-tests.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := steeringPendingProblems(os.DirFS("../.."), string(cases), string(pending), steeringPendingTestsMustBeEmpty); len(got) > 0 {
		t.Fatal(got)
	}
}

func TestSteeringPendingControls(t *testing.T) {
	const name = "internal/example/proof_test.go:TestProof"
	const cases = "## Not expressible as a case\n- LS20: Protocol requires engine test `" + name + "`.\n## Other\n"
	for _, row := range []struct {
		name                       string
		implemented, pending, seal bool
		want                       []string
	}{
		{"pending", false, true, false, nil},
		{"implemented", true, false, false, nil},
		{"implemented_still_pending", true, true, false, []string{"implemented test still pending: " + name}},
		{"missing_unlisted", false, false, false, []string{"missing test is not pending: " + name}},
		{"seal_pending", false, true, true, []string{"pending tests remain at seal"}},
		{"seal_complete", true, false, true, nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			tree := fstest.MapFS{}
			if row.implemented {
				tree["internal/example/proof_test.go"] = &fstest.MapFile{Data: []byte("package example\nimport \"testing\"\nfunc TestProof(t *testing.T) {}\n")}
			}
			pending := ""
			if row.pending {
				pending = name + "\n"
			}
			if got := steeringPendingProblems(tree, cases, pending, row.seal); !reflect.DeepEqual(got, row.want) {
				t.Fatalf("problems %v, want %v", got, row.want)
			}
		})
	}
}

func TestSteeringDeferredLimits(t *testing.T) {
	const heading = "## Not expressible as a case\n"
	deferred := "- LS16: The live agent is built after this version."
	if got := steeringPendingProblems(fstest.MapFS{}, heading+deferred+"\n", "", false); len(got) != 0 {
		t.Fatal(got)
	}
	unknown := "- LS20: The live agent is built after this version."
	want := []string{"limit names no engine test: " + unknown}
	if got := steeringPendingProblems(fstest.MapFS{}, heading+unknown+"\n", "", false); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems %v, want %v", got, want)
	}
	missing := "- LS20: Protocol needs engine evidence."
	want = []string{"limit names no engine test: " + missing}
	if got := steeringPendingProblems(fstest.MapFS{}, heading+missing+"\n", "", false); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems %v, want %v", got, want)
	}
	for _, row := range []struct {
		name string
		line string
		want []string
	}{
		{"known_tag", "- `refusal:agent_unavailable`: The live agent is built after this version.", nil},
		{"new_tag", "- `refusal:new`: The live agent is built after this version.", []string{"limit names no engine test: - `refusal:new`: The live agent is built after this version."}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := steeringPendingProblems(fstest.MapFS{}, heading+row.line+"\n", "", false); !reflect.DeepEqual(got, row.want) {
				t.Fatalf("problems %v, want %v", got, row.want)
			}
		})
	}

	named := deferred + " Engine test: `internal/example/proof_test.go:TestProof`."
	want = []string{"missing test is not pending: internal/example/proof_test.go:TestProof"}
	if got := steeringPendingProblems(fstest.MapFS{}, heading+named+"\n", "", false); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems %v, want %v", got, want)
	}
}
