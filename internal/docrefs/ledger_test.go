package docrefs

import (
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

type ruleProof struct {
	Kind     string `json:"kind"`
	Case     string `json:"case"`
	Section  string `json:"section"`
	Route    string `json:"route"`
	File     string `json:"file"`
	Function string `json:"function"`
}

// Definitions are the active Markdown's bullet followed by a bold id and dot,
// never an inline citation. collectionDefinition is shared with root-doc checks.
func ledgerRules(root string) (map[string]bool, error) {
	return kitLedgerRules(root, kitpath.Current, collectionDefinition, `\*\*(Q[A-Z]+[0-9]+)\b`)
}

func kitLedgerRules(root, kit string, definition *regexp.Regexp, loosePattern string) (map[string]bool, error) {
	files, err := filepath.Glob(filepath.Join(root, kit+"/*.md"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no rule files in %s", kit)
	}
	rules := map[string]bool{}
	loose := map[string]bool{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		for _, match := range regexp.MustCompile(loosePattern).FindAllStringSubmatch(string(data), -1) {
			loose[match[1]] = true
		}
		for _, match := range definition.FindAllStringSubmatch(string(data), -1) {
			if rules[match[1]] {
				return nil, fmt.Errorf("duplicate rule %s", match[1])
			}
			rules[match[1]] = true
		}
	}
	if !reflect.DeepEqual(rules, loose) {
		return nil, fmt.Errorf("rule definition extraction differs from bold ids")
	}
	return rules, nil
}

// Require an actual build constraint that cannot admit a build without the
// evidence tag. Evaluate every assignment of the other tags, not a substring
// that could be a comment or one side of an OR.
func evidenceOnly(source string) bool {
	// The parser locates the package token even with leading block comments or
	// unusual whitespace; constraints in declarations or raw strings are not headers.
	fset := token.NewFileSet()
	if file, err := parser.ParseFile(fset, "proof.go", source, parser.PackageClauseOnly); err == nil {
		source = source[:fset.Position(file.Package).Offset]
	}
	for _, line := range strings.Split(source, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "package ") {
			break
		}
		if !strings.HasPrefix(line, "//go:build ") {
			continue
		}
		expr, err := constraint.Parse(line)
		if err != nil {
			return false
		}
		tags := map[string]bool{}
		for _, tag := range regexp.MustCompile(`[A-Za-z0-9_]+`).FindAllString(expr.String(), -1) {
			tags[tag] = true
		}
		if !tags["macos_evidence"] || len(tags) > 16 {
			return false
		}
		var others []string
		for tag := range tags {
			if tag != "macos_evidence" {
				others = append(others, tag)
			}
		}
		sort.Strings(others)
		satisfiable := false
		for bits := 0; bits < 1<<len(others); bits++ {
			enabled := map[string]bool{}
			for i, tag := range others {
				enabled[tag] = bits&(1<<i) != 0
			}
			if expr.Eval(func(tag string) bool { return enabled[tag] }) {
				return false
			}
			enabled["macos_evidence"] = true
			satisfiable = satisfiable || expr.Eval(func(tag string) bool { return enabled[tag] })
		}
		return satisfiable
	}
	return false
}

// GR15: derive the not-cited list from the sealed text. These additional
// ids come from the process/profile/system-version limits in Not expressible.
var gr15Additional = []string{"QH11", "QH13", "QH18", "QH23"}

func gr15Rules(cases string) map[string]bool {
	out := map[string]bool{}
	parts := strings.SplitN(cases, "and the cases do not cite them:", 2)
	if len(parts) == 2 {
		for _, line := range strings.Split(strings.TrimSpace(parts[1]), "\n") {
			if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
				break
			}
			for _, m := range regexp.MustCompile(`^- (Q[A-Z]+[0-9]+):`).FindAllStringSubmatch(line, -1) {
				out[m[1]] = true
			}
		}
	}
	for _, id := range gr15Additional {
		out[id] = true
	}
	return out
}

func listEntries(data string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			out[line] = true
		}
	}
	return out
}

// scriptProofExists checks the small, explicit unittest declaration style used
// by the script suites. Only a direct method of a unittest.TestCase counts.
func scriptProofExists(root string, p ruleProof) bool {
	if !regexp.MustCompile(`^scripts/test_[A-Za-z0-9_]+\.py$`).MatchString(p.File) {
		return false
	}
	data, err := os.ReadFile(filepath.Join(root, p.File))
	if err != nil {
		return false
	}
	check, err := os.ReadFile(filepath.Join(root, "check.sh"))
	if err != nil {
		return false
	}
	run := regexp.MustCompile(`(?m)^[^#\n]*\bpython(?:3)?[ \t]+-I[ \t]+-B[ \t]+` + regexp.QuoteMeta(p.File) + `[ \t]*$`)
	if !run.Match(check) {
		return false
	}
	class := regexp.MustCompile(`^class [A-Za-z_][A-Za-z0-9_]*\(unittest\.TestCase\):[ \t]*(?:#.*)?$`)
	method := regexp.MustCompile(`^    def ` + regexp.QuoteMeta(p.Function) + `\(`)
	inCase := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			inCase = class.MatchString(line)
		}
		if inCase && strings.HasPrefix(p.Function, "test_") && method.MatchString(line) {
			return true
		}
	}
	return false
}

func proofExists(root, cases, id string, p ruleProof) bool {
	if p.Kind == "case" {
		if !regexp.MustCompile(`^case-[0-9]{3,}$`).MatchString(p.Case) {
			return false
		}
		kits := []string{kitpath.Current}
		if strings.HasPrefix(id, "LS") {
			kits = []string{kitpath.Steering}
		}
		for _, kit := range kits {
			data, err := os.ReadFile(filepath.Join(root, kit, "cases", p.Case, "case.json"))
			if err != nil {
				continue
			}
			var document struct {
				ID    string   `json:"id"`
				Rules []string `json:"rules"`
			}
			if json.Unmarshal(data, &document) != nil || document.ID != p.Case {
				continue
			}
			for _, rule := range document.Rules {
				if rule == id {
					return true
				}
			}
		}
		return false
	}
	if p.Kind == "script" {
		return scriptProofExists(root, p)
	}
	if p.Kind == "limit" {
		if p.Section != "Not expressible as a case" {
			return false
		}
		section := strings.SplitN(cases, "## "+p.Section+"\n", 2)
		if len(section) != 2 || !strings.HasPrefix(p.Route, "- "+id+": ") {
			return false
		}
		body := strings.SplitN(section[1], "\n## ", 2)[0]
		for _, line := range strings.Split(body, "\n") {
			if line == p.Route {
				return true
			}
		}
		return false
	}
	if p.Kind != "test" && p.Kind != "macos_evidence" {
		return false
	}
	if !filepath.IsLocal(p.File) || !strings.HasSuffix(p.File, "_test.go") {
		return false
	}
	data, err := os.ReadFile(filepath.Join(root, p.File))
	if err != nil {
		return false
	}
	if p.Kind == "test" {
		builds := false
		for _, tags := range [][]string{nil, {"scripted"}, {"real_cases"}} {
			ctx := build.Default
			ctx.GOOS = "linux"
			ctx.GOARCH = "amd64"
			ctx.CgoEnabled = false
			ctx.BuildTags = tags
			ok, err := ctx.MatchFile(filepath.Join(root, filepath.Dir(p.File)), filepath.Base(p.File))
			builds = builds || (err == nil && ok)
		}
		if !builds {
			return false
		}
	}
	if p.Kind == "macos_evidence" {
		if !evidenceOnly(string(data)) {
			return false
		}
		gate, err := os.ReadFile(filepath.Join("../..", "gate.sh"))
		if err != nil {
			return false
		}
		loops := regexp.MustCompile(`(?ms)^for tags in ([^\n]+); do\n(.*?)^done$`).FindAllStringSubmatch(string(gate), -1)
		builds := false
		for _, loop := range loops {
			if !strings.Contains(loop[2], "compile_evidence") {
				continue
			}
			for _, tags := range strings.Fields(loop[1]) {
				tags = strings.Trim(tags, "'")
				ctx := build.Default
				ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled = "darwin", "arm64", false
				ctx.BuildTags = nil
				if tags != "" {
					ctx.BuildTags = strings.Split(tags, ",")
				}
				without, err := ctx.MatchFile(filepath.Join(root, filepath.Dir(p.File)), filepath.Base(p.File))
				if err != nil || without {
					return false
				}
				ctx.BuildTags = append(ctx.BuildTags, "macos_evidence")
				with, err := ctx.MatchFile(filepath.Join(root, filepath.Dir(p.File)), filepath.Base(p.File))
				builds = builds || (err == nil && with)
			}
		}
		if !builds {
			return false
		}
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, p.File, data, parser.ParseComments)
	if err != nil {
		return false
	}
	for _, decl := range file.Decls {
		f, ok := decl.(*ast.FuncDecl)
		if !ok || f.Recv != nil || f.Name.Name != p.Function || !strings.HasPrefix(p.Function, "Test") || f.Type.Results != nil || f.Type.Params == nil || len(f.Type.Params.List) != 1 {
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
		if ok && pkg.Name == "testing" && sel.Sel.Name == "T" {
			cites := func(text string) bool {
				for _, cited := range clauseToken.FindAllString(text, -1) {
					if cited == id {
						return true
					}
				}
				return false
			}
			if cites(f.Name.Name) {
				return true
			}
			for _, group := range file.Comments {
				if group == f.Doc || (group.Pos() >= f.Pos() && group.End() <= f.End()) {
					if cites(group.Text()) {
						return true
					}
				}
			}
			citedSubtest := false
			ast.Inspect(f.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || selector.Sel.Name != "Run" {
					return true
				}
				name, ok := call.Args[0].(*ast.BasicLit)
				if ok && name.Kind == token.STRING && cites(name.Value) {
					citedSubtest = true
				}
				return true
			})
			return citedSubtest
		}
	}
	return false
}

func ledgerProblems(root, cases string, rules map[string]bool, mapping map[string][]ruleProof, pending map[string]bool) []string {
	return ledgerProblemsWithPolicy(root, cases, rules, mapping, pending, false)
}

// portable applies only to the current collection; sealed evidence policy stays intact.
func ledgerProblemsWithPolicy(root, cases string, rules map[string]bool, mapping map[string][]ruleProof, pending map[string]bool, portable bool) []string {
	var problems []string
	gr15 := gr15Rules(cases)
	if portable {
		gr15 = currentEvidenceRules(cases)
	}
	for id := range rules {
		proofs := mapping[id]
		if len(proofs) == 0 && !pending[id] {
			problems = append(problems, id+": neither mapped nor listed")
		}
		if len(proofs) > 0 && pending[id] {
			problems = append(problems, id+": mapped and listed")
		}
		if gr15[id] && !pending[id] {
			kind := "macos_evidence"
			if portable {
				kind = "test"
			}
			evidence := false
			for _, p := range proofs {
				evidence = evidence || (p.Kind == kind && proofExists(root, cases, id, p))
			}
			if !evidence {
				problems = append(problems, id+": "+kind+" required")
			}
		}
		for _, p := range proofs {
			namesRule := false
			for _, token := range clauseToken.FindAllString(p.Route, -1) {
				if token == id {
					namesRule = true
				}
			}
			if strings.HasPrefix(id, "cause:") && strings.HasPrefix(p.Route, "- "+id+": ") {
				namesRule = true
			}
			if !proofExists(root, cases, id, p) || (p.Kind == "limit" && !namesRule) {
				problems = append(problems, id+": invalid proof")
			}
		}
	}
	for id := range mapping {
		if !rules[id] {
			problems = append(problems, id+": unknown mapping")
		}
	}
	for id := range pending {
		if !rules[id] {
			problems = append(problems, id+": unknown listed rule")
		}
	}
	sort.Strings(problems)
	return problems
}

// Current host/process and masking proofs require engine tests rather than
// a healthy corpus observation. Keep their source in the current case guide.
func currentEvidenceRules(cases string) map[string]bool {
	out := map[string]bool{}
	_, section, _ := strings.Cut(cases, "## Not expressible as a case")
	section, _, _ = strings.Cut(section, "\n## ")
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		heading, _, _ := strings.Cut(line, ":")
		for _, id := range clauseToken.FindAllString(heading, -1) {
			switch id {
			case "QE18", "QH12", "QH13", "QH23":
				out[id] = true
			}
		}
	}

	return out
}

// QS1: ledger control fixture cites a binding rule without claiming its proof.
func TestRuleLedger(t *testing.T) {
	root := "../.."
	rules, err := ledgerRules(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) == 0 {
		t.Fatalf("extracted %d binding rules, want nonempty definitions", len(rules))
	}
	data, err := os.ReadFile("rule-ledger.json")
	if err != nil {
		t.Fatal(err)
	}
	var ledger struct {
		Rules map[string][]ruleProof `json:"rules"`
	}
	if err := json.Unmarshal(data, &ledger); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile("unmapped-rules.txt")
	if err != nil {
		t.Fatal(err)
	}
	pending := listEntries(string(data))
	cases, err := os.ReadFile(filepath.Join(root, kitpath.Current+"/CASES.md"))
	if err != nil {
		t.Fatal(err)
	}
	gr15 := currentEvidenceRules(string(cases))
	checked, err := os.ReadFile("gr15-rules.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gr15, listEntries(string(checked))) {
		t.Fatalf("GR15 set differs: %v", gr15)
	}
	if len(pending)+len(ledger.Rules) != len(rules) {
		t.Fatal("ledger must account for every active rule")
	}
	if ps := ledgerProblemsWithPolicy(root, string(cases), rules, ledger.Rules, pending, true); len(ps) != 0 {
		t.Fatalf("%v", ps)
	}
}

func TestLedgerControls(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "ledger")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "outside_test.go"), []byte("package fixture\nimport \"testing\"\n// QS1\nfunc TestProof(t *testing.T) {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for name, source := range map[string]string{
		"outside_comment_test.go": "package fixture\nimport \"testing\"\n// QS1\nfunc TestOther(t *testing.T) {}\nfunc TestProof(t *testing.T) {}\n",
		"valid_test.go":           "package fixture\nimport \"testing\"\n// QS1 QH13\nfunc TestProof(t *testing.T) {}\n",
		"uncited_test.go":         "package fixture\nimport \"testing\"\nfunc TestProof(t *testing.T) { _ = \"QS1\" }\n",
		"hidden_test.go":          "//go:build never_ci\n\npackage fixture\nimport \"testing\"\n// QS1\nfunc TestProof(t *testing.T) {}\n",
		"named_test.go":           "package fixture\nimport \"testing\"\nfunc TestQS1(t *testing.T) {}\n",
		"subtest_test.go":         "package fixture\nimport \"testing\"\nfunc TestProof(t *testing.T) { t.Run(\"QS1\",func(t *testing.T){}) }\n",
		"scripted_test.go":        "//go:build scripted\n\npackage fixture\nimport \"testing\"\n// QS1\nfunc TestProof(t *testing.T) {}\n",

		"never_evidence_test.go": "//go:build macos_evidence && never_ci\n\npackage fixture\nimport \"testing\"\n// QS1\nfunc TestProof(t *testing.T) {}\n",
		"linux_evidence_test.go": "//go:build linux && macos_evidence\n\npackage fixture\nimport \"testing\"\n// QS1\nfunc TestProof(t *testing.T) {}\n",
		"evidence_linux_test.go": "//go:build macos_evidence\n\npackage fixture\nimport \"testing\"\n// QS1\nfunc TestProof(t *testing.T) {}\n",
		"raw_test.go":            "package fixture\nimport \"testing\"\nvar text = `\n//go:build macos_evidence\n`\n// QS1\nfunc TestProof(t *testing.T) {}\n",
		"evidence_test.go":       "//go:build macos_evidence\n\npackage fixture\nimport \"testing\"\n// QH13\nfunc TestProof(t *testing.T) {}\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cases := "## Stated limits\n- QS1: stated\n## Not expressible as a case\n- QS1: valid\n- QH13: starts no process\n- QH1: cites QT4\n"
	proof := ruleProof{Kind: "test", File: "valid_test.go", Function: "TestProof"}
	for _, tc := range []struct {
		name, id string
		proofs   []ruleProof
		pending  map[string]bool
		want     []string
	}{
		{"never_evidence", "QS1", []ruleProof{{Kind: "macos_evidence", File: "never_evidence_test.go", Function: proof.Function}}, nil, []string{"QS1: invalid proof"}},
		{"linux_evidence", "QS1", []ruleProof{{Kind: "macos_evidence", File: "linux_evidence_test.go", Function: proof.Function}}, nil, []string{"QS1: invalid proof"}},
		{"linux_filename", "QS1", []ruleProof{{Kind: "macos_evidence", File: "evidence_linux_test.go", Function: proof.Function}}, nil, []string{"QS1: invalid proof"}},
		{"raw_constraint", "QS1", []ruleProof{{Kind: "macos_evidence", File: "raw_test.go", Function: proof.Function}}, nil, []string{"QS1: invalid proof"}},
		{"inline_limit", "QT4", []ruleProof{{Kind: "limit", Section: "Not expressible as a case", Route: "- QH1: cites QT4"}}, nil, []string{"QT4: invalid proof"}},
		{"existing", "QS1", []ruleProof{proof}, nil, nil},
		{"outside_comment", "QS1", []ruleProof{{Kind: "test", File: "outside_comment_test.go", Function: proof.Function}}, nil, []string{"QS1: invalid proof"}},
		{"parent_path", "QS1", []ruleProof{{Kind: "test", File: "../outside_test.go", Function: proof.Function}}, nil, []string{"QS1: invalid proof"}},
		{"missing_test", "QS1", []ruleProof{{Kind: "test", File: proof.File, Function: "TestAbsent"}}, nil, []string{"QS1: invalid proof"}},
		{"removed_mapping", "QS1", nil, nil, []string{"QS1: neither mapped nor listed"}},
		{"both", "QS1", []ruleProof{proof}, map[string]bool{"QS1": true}, []string{"QS1: mapped and listed"}},
		{"unknown", "QS1", nil, map[string]bool{"QS1": true, "QZ99": true}, []string{"QZ99: unknown listed rule"}},
		{"gr15_limit", "QH13", []ruleProof{{Kind: "limit", Section: "Not expressible as a case", Route: "- QH13: starts no process"}}, nil, []string{"QH13: macos_evidence required"}},
		{"route_not_line", "QS1", []ruleProof{{Kind: "limit", Section: "Not expressible as a case", Route: "QS1: valid"}}, nil, []string{"QS1: invalid proof"}},
		{"stated_limit", "QS1", []ruleProof{{Kind: "limit", Section: "Stated limits", Route: "- QS1: stated"}}, nil, []string{"QS1: invalid proof"}},
		{"route_other_rule", "QS1", []ruleProof{{Kind: "limit", Section: "Not expressible as a case", Route: "- QH13: starts no process"}}, nil, []string{"QS1: invalid proof"}},
		{"untagged_evidence", "QS1", []ruleProof{{Kind: "macos_evidence", File: proof.File, Function: proof.Function}}, nil, []string{"QS1: invalid proof"}},
		{"hidden_test", "QS1", []ruleProof{{Kind: "test", File: "hidden_test.go", Function: proof.Function}}, nil, []string{"QS1: invalid proof"}},
		{"uncited_test", "QS1", []ruleProof{{Kind: "test", File: "uncited_test.go", Function: proof.Function}}, nil, []string{"QS1: invalid proof"}},
		{"named_test", "QS1", []ruleProof{{Kind: "test", File: "named_test.go", Function: "TestQS1"}}, nil, nil},
		{"subtest", "QS1", []ruleProof{{Kind: "test", File: "subtest_test.go", Function: proof.Function}}, nil, nil},
		{"scripted_test", "QS1", []ruleProof{{Kind: "test", File: "scripted_test.go", Function: proof.Function}}, nil, nil},

		{"valid_evidence", "QH13", []ruleProof{{Kind: "macos_evidence", File: "evidence_test.go", Function: proof.Function}}, nil, nil},
		{"valid_limit", "QS1", []ruleProof{{Kind: "limit", Section: "Not expressible as a case", Route: "- QS1: valid"}}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mapping := map[string][]ruleProof{}
			if tc.proofs != nil {
				mapping[tc.id] = tc.proofs
			}
			got := ledgerProblems(root, cases, map[string]bool{tc.id: true}, mapping, tc.pending)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRuleGrowthControls(t *testing.T) {
	cmd := exec.Command("python3", "-I", "-B", "../../scripts/test_rule_growth.py")
	cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", output, err)
	}
}

func TestEvidenceConstraint(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   bool
	}{
		{"//go:build macos_evidence", true},
		{"//go:build darwin && macos_evidence", true},
		{"//go:build darwin || macos_evidence", false},
		{"// macos_evidence", false},
		{"//go:build !macos_evidence", false},
	} {
		if got := evidenceOnly(tc.source); got != tc.want {
			t.Errorf("%q: got %v, want %v", tc.source, got, tc.want)
		}
	}
}

func TestListGrammar(t *testing.T) {
	got := listEntries("  # comment\n\n  QH1  \nQH2\n")
	want := map[string]bool{"QH1": true, "QH2": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries %v, want %v", got, want)
	}
}

func TestRuleExtractionControls(t *testing.T) {
	for _, definition := range []string{"- **QS1. Rule.** body", "* **QS1. Rule.** body"} {
		root := t.TempDir()
		directory := filepath.Join(root, kitpath.Current)
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "rules.md"), []byte(definition), 0600); err != nil {
			t.Fatal(err)
		}
		draft := filepath.Join(root, kitpath.Current)
		if err := os.MkdirAll(draft, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(draft, "live-and-replay.md"), []byte("- **QL1. Draft rule.** body"), 0600); err != nil {
			t.Fatal(err)
		}
		rules, err := ledgerRules(root)
		if strings.HasPrefix(definition, "-") {
			if err != nil || !rules["QS1"] || !rules["QL1"] {
				t.Fatal(rules, err)
			}
		} else if err == nil || err.Error() != "rule definition extraction differs from bold ids" {
			t.Fatal(err)
		}
	}
}

func TestGR15ListBoundary(t *testing.T) {
	for _, boundary := range []string{"\n\n", "\n## Next\n"} {
		got := gr15Rules("and the cases do not cite them:\n\n- QE18: first" + boundary + "- QH2: second\n")
		want := map[string]bool{"QE18": true, "QH11": true, "QH13": true, "QH18": true, "QH23": true}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestScriptLedgerControls(t *testing.T) {
	for _, tc := range []struct {
		name, file, function, source, check string
		want                                []string
	}{
		{"valid", "scripts/test_proof.py", "test_proof", "class Proof(unittest.TestCase):\n    def test_proof(self): pass\n", "python3 -I -B scripts/test_proof.py\n", nil},
		{"missing_file", "scripts/test_absent.py", "test_proof", "", "python3 -I -B scripts/test_absent.py\n", []string{"QS1: invalid proof"}},
		{"missing_check", "scripts/test_proof.py", "test_proof", "class Proof(unittest.TestCase):\n    def test_proof(self): pass\n", "<missing>", []string{"QS1: invalid proof"}},
		{"not_run", "scripts/test_proof.py", "test_proof", "class Proof(unittest.TestCase):\n    def test_proof(self): pass\n", "", []string{"QS1: invalid proof"}},
		{"commented_run", "scripts/test_proof.py", "test_proof", "class Proof(unittest.TestCase):\n    def test_proof(self): pass\n", "# python3 -I -B scripts/test_proof.py\n", []string{"QS1: invalid proof"}},
		{"wrong_filename", "scripts/proof.py", "test_proof", "class Proof(unittest.TestCase):\n    def test_proof(self): pass\n", "python3 -I -B scripts/proof.py\n", []string{"QS1: invalid proof"}},
		{"missing_method", "scripts/test_proof.py", "test_absent", "class Proof(unittest.TestCase):\n    def test_proof(self): pass\n", "python3 -I -B scripts/test_proof.py\n", []string{"QS1: invalid proof"}},
		{"free_function", "scripts/test_proof.py", "test_proof", "def test_proof(self): pass\n", "python3 -I -B scripts/test_proof.py\n", []string{"QS1: invalid proof"}},
		{"other_class", "scripts/test_proof.py", "test_proof", "class Proof(object):\n    def test_proof(self): pass\n", "python3 -I -B scripts/test_proof.py\n", []string{"QS1: invalid proof"}},
		{"later_class", "scripts/test_proof.py", "test_proof", "class Proof(unittest.TestCase):\n    pass\nclass Other(object):\n    def test_proof(self): pass\n", "python3 -I -B scripts/test_proof.py\n", []string{"QS1: invalid proof"}},
		{"nested_function", "scripts/test_proof.py", "test_proof", "class Proof(unittest.TestCase):\n    def helper(self):\n        def test_proof(): pass\n", "python3 -I -B scripts/test_proof.py\n", []string{"QS1: invalid proof"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "scripts"), 0700); err != nil {
				t.Fatal(err)
			}
			if tc.source != "" {
				if err := os.WriteFile(filepath.Join(root, tc.file), []byte(tc.source), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.check != "<missing>" {
				if err := os.WriteFile(filepath.Join(root, "check.sh"), []byte(tc.check), 0600); err != nil {
					t.Fatal(err)
				}
			}
			proof := ruleProof{Kind: "script", File: tc.file, Function: tc.function}
			got := ledgerProblems(root, "", map[string]bool{"QS1": true}, map[string][]ruleProof{"QS1": {proof}}, nil)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// QT6: a ledger case must exist and cite the exact clause it proves.
func TestLedgerCaseProof(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, kitpath.Current+"/cases/case-999")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "case.json")
	if err := os.WriteFile(path, []byte(`{"id":"case-999","rules":["QL43"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	proof := ruleProof{Kind: "case", Case: "case-999"}
	if !proofExists(root, "", "QL43", proof) {
		t.Fatal("cited case refused")
	}
	if proofExists(root, "", "QL44", proof) {
		t.Fatal("uncited clause accepted")
	}
	proof.Case = "case-998"
	if proofExists(root, "", "QL43", proof) {
		t.Fatal("missing case accepted")
	}
	proof.Case = "../case-999"
	if proofExists(root, "", "QL43", proof) {
		t.Fatal("nonlocal case accepted")
	}
}

// QT6: an explicitly listed cause can be proved without a corpus case.
func TestLedgerCauseLimit(t *testing.T) {
	const id = "cause:relay_fault"
	const route = "- cause:relay_fault: engine test TestRelayFault"
	cases := "## Not expressible as a case\n" + route + "\n## Other\n"
	proof := ruleProof{Kind: "limit", Section: "Not expressible as a case", Route: route}
	rules := map[string]bool{id: true}
	mapping := map[string][]ruleProof{id: {proof}}
	if got := ledgerProblems(t.TempDir(), cases, rules, mapping, nil); len(got) != 0 {
		t.Fatalf("listed cause: %v", got)
	}
	for _, text := range []string{"## Other\n" + route + "\n", "## Not expressible as a case\n- cause:other: engine test\n"} {
		if got := ledgerProblems(t.TempDir(), text, rules, mapping, nil); !reflect.DeepEqual(got, []string{id + ": invalid proof"}) {
			t.Fatalf("unlisted cause: %v", got)
		}
	}
}

func TestSteeringRuleLedger(t *testing.T) {
	root := "../.."
	for _, kit := range kitpath.Kits {
		if kit.Family != "steering" {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, kit.Path)); err != nil {
			t.Fatal(err)
		}
		rules, err := kitLedgerRules(root, kit.Path, steeringDefinition, `\*\*(LS[0-9]+)\b`)
		if err != nil {
			t.Fatal(err)
		}
		if len(rules) == 0 {
			t.Fatal("no steering rules extracted")
		}
		data, err := os.ReadFile("steering-rule-ledger.json")
		if err != nil {
			t.Fatal(err)
		}
		var ledger struct {
			Rules map[string][]ruleProof `json:"rules"`
		}
		if err := json.Unmarshal(data, &ledger); err != nil {
			t.Fatal(err)
		}
		data, err = os.ReadFile("steering-unmapped-rules.txt")
		if err != nil {
			t.Fatal(err)
		}
		cases, err := os.ReadFile(filepath.Join(root, kit.Path, "CASES.md"))
		if err != nil {
			t.Fatal(err)
		}
		if ps := ledgerProblems(root, string(cases), rules, ledger.Rules, listEntries(string(data))); len(ps) != 0 {
			t.Fatal(ps)
		}
	}
}

func TestSteeringLedgerRules(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, kitpath.Steering)
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "rules.md"), []byte("- **LS3. steering\n- **QH8. foreign\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rules, err := kitLedgerRules(root, kitpath.Steering, steeringDefinition, `\*\*(LS[0-9]+)\b`)
	if err != nil || !reflect.DeepEqual(rules, map[string]bool{"LS3": true}) {
		t.Fatalf("rules %v: %v", rules, err)
	}
	if ps := ledgerProblems(root, "", rules, nil, map[string]bool{"LS3": true}); len(ps) != 0 {
		t.Fatal(ps)
	}
	if ps := ledgerProblems(root, "", rules, nil, nil); !reflect.DeepEqual(ps, []string{"LS3: neither mapped nor listed"}) {
		t.Fatal(ps)
	}
	directory = filepath.Join(directory, "cases/case-999")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "case.json"), []byte(`{"id":"case-999","rules":["LS3","QH8"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	proof := ruleProof{Kind: "case", Case: "case-999"}
	if !proofExists(root, "", "LS3", proof) {
		t.Fatal("steering case refused")
	}
	if proofExists(root, "", "QH8", proof) {
		t.Fatal("steering case satisfied conformance proof")
	}
}

// QH12 QH13 QH23: portable current proofs do not relax the sealed evidence policy.
func TestCurrentPortableProofPolicy(t *testing.T) {
	root := t.TempDir()
	for _, id := range []string{"QH12", "QH13", "QH23"} {
		source := "package fixture\nimport \"testing\"\n// " + id + "\nfunc TestProof(t *testing.T) {}\n"
		if err := os.WriteFile(filepath.Join(root, "proof_test.go"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		cases := "and the cases do not cite them:\n\n- " + id + ": rule\n\n## Not expressible as a case\n- " + id + ": rule\n"
		rules := map[string]bool{id: true}
		mapping := map[string][]ruleProof{id: {{Kind: "test", File: "proof_test.go", Function: "TestProof"}}}
		if got := ledgerProblemsWithPolicy(root, cases, rules, mapping, nil, true); len(got) != 0 {
			t.Fatal(got)
		}
		if got := ledgerProblems(root, cases, rules, mapping, nil); !reflect.DeepEqual(got, []string{id + ": macos_evidence required"}) {
			t.Fatal(got)
		}
		if got := ledgerProblemsWithPolicy(root, cases, rules, nil, nil, true); !reflect.DeepEqual(got, []string{id + ": neither mapped nor listed", id + ": test required"}) {
			t.Fatal(got)
		}
	}
}

func TestCurrentEvidenceRules(t *testing.T) {
	cases := "## Not expressible as a case\n- QE17, QE18: masking\n- QH12, QH13: environment and descriptors\n- QH23: group termination\n"
	want := listEntries("QE18\nQH12\nQH13\nQH23")
	if got := currentEvidenceRules(cases); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	for _, id := range []string{"QE18", "QH12", "QH13", "QH23"} {
		changed := strings.ReplaceAll(cases, id, "QS99")
		if currentEvidenceRules(changed)[id] {
			t.Fatalf("missing %s still counted", id)
		}
	}
	if got := currentEvidenceRules("- QE18: outside section"); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestCurrentEvidenceRuleBoundaries(t *testing.T) {
	for _, cases := range []string{
		"## Not expressible as a case\n- QE180: other id",
		"## Not expressible as a case\n## Other\n- QE18: other section",
		"## Not expressible as a case\n- QS1: cites QE18 in explanation",
	} {
		if got := currentEvidenceRules(cases); len(got) != 0 {
			t.Fatal(got)
		}
	}
}

func TestLedgerRejectsEmptyKit(t *testing.T) {
	if _, err := ledgerRules(t.TempDir()); err == nil {
		t.Fatal("empty kit accepted")
	}
}
