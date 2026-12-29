package docrefs

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

func recordingIgnoreProblems(t *testing.T, rules string) []string {
	t.Helper()
	// Fail closed before git sees a path. This repo has no commits or identity.
	cmd := exec.Command("bash", "-eu", "-c", `dir=$(mktemp -d "${TMPDIR:-/tmp}/pql-recording-ignores.XXXXXX")
test -n "$dir"
git -C "$dir" init -q
printf '%s' "$dir"`)
	out, err := cmd.Output()
	if err != nil || len(out) == 0 || !filepath.IsAbs(string(out)) {
		t.Fatalf("scratch repo: %s %v", out, err)
	}
	dir := string(out)
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(rules), 0600); err != nil {
		t.Fatal(err)
	}
	var problems []string
	for _, name := range []string{"facts.json", "refusals.jsonl", "COMPLETE", "exchanges/part.jsonl"} {
		for _, prefix := range []string{"private/", "docs/specs/conformance-collection-1.2/recordings/set/"} {
			file := prefix + name
			cmd := exec.Command("git", "-C", dir, "check-ignore", "--no-index", "--", file)
			out, err := cmd.CombinedOutput()
			ignored := err == nil
			if err != nil {
				exit, ok := err.(*exec.ExitError)
				if !ok || exit.ExitCode() != 1 {
					t.Fatalf("check-ignore: %s %v", out, err)
				}
			}
			want := prefix == "private/"
			if ignored != want {
				problems = append(problems, fmt.Sprintf("%s: ignored=%t want=%t", file, ignored, want))
			}
		}
	}
	return problems
}

func TestU19RecordingIgnores(t *testing.T) {
	data, err := os.ReadFile("../../.gitignore")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Intact", "MissingFacts"} {
		t.Run(name, func(t *testing.T) {
			rules := string(data)
			var want []string
			if name == "MissingFacts" {
				rules = strings.Replace(rules, "\nfacts.json\n", "\n", 1)
				want = []string{"private/facts.json: ignored=false want=true"}
			}
			if got := recordingIgnoreProblems(t, rules); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v want %v", got, want)
			}
		})
	}
}

func TestU19WorkflowControls(t *testing.T) {
	for _, row := range []struct{ name, file, text, want string }{
		{"grade", "promotion.yml", "\n      - run: pql grade\n", "target command"},
		{"go", "promotion.yml", "\n      - run: go run ./cmd/pql\n", "target command"},
		{"check", "promotion.yml", "\n      - run: ./check.sh\n", "target command"},
		{"secret", "ci.yml", "\nvalue: ${{ toJSON(secrets) }}\n", "secret expression"},
		{"secret_case", "ci.yml", "\nvalue: ${{ SECRETS.other }}\n", "secret expression"},
		{"event", "extra.yml", "on: workflow_dispatch\n", "trigger"},
		{"target", "extra.yml", "on: [pull_request_target]\n", "target workflow"},
	} {
		t.Run(row.name, func(t *testing.T) {
			text := ""
			if row.file == "promotion.yml" {
				text = promotionWorkflow(t)
			}
			if row.file == "ci.yml" {
				text = ciWorkflow(t)
			}
			if got := workflowSafetyProblems(row.file, text+row.text); !reflect.DeepEqual(got, []string{row.want}) {
				t.Fatalf("got %v want %v", got, row.want)
			}
		})
	}
}

func TestU19Workflows(t *testing.T) {
	// QL62: workflows restrict target-triggered commands and secret expressions.
	entries, err := os.ReadDir("../../.github/workflows")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".yml") || strings.HasSuffix(entry.Name(), ".yaml") {
			data, err := os.ReadFile("../../.github/workflows/" + entry.Name())
			if err != nil {
				t.Fatal(err)
			}
			if got := workflowSafetyProblems(entry.Name(), string(data)); len(got) > 0 {
				t.Fatalf("%s: %v", entry.Name(), got)
			}
		}
	}
}

func TestU19CheckOrder(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, step := range []string{"kit", "collection-schemas", "recording-tests", "export"} {
		if !strings.Contains(text, "step "+step+" ") || strings.Index(text, "step rule-growth ") < strings.Index(text, "step "+step+" ") {
			t.Errorf("rule growth precedes %s", step)
		}
	}
	if !strings.Contains(text, "PQL_LIVE_CORPUS=1") || !strings.Contains(text, "./internal/corpusrunner -timeout=45m") {
		t.Fatal("live corpus invocation missing")
	}
}

func recordingEmail(value any, email *regexp.Regexp) bool {
	switch value := value.(type) {
	case string:
		return email.MatchString(value)
	case []any:
		for _, item := range value {
			if recordingEmail(item, email) {
				return true
			}
		}
	case map[string]any:
		for key, item := range value {
			if email.MatchString(key) || recordingEmail(item, email) {
				return true
			}
		}
		if value["body_encoding"] == "base64" {
			if body, ok := value["body"].(string); ok {
				decoded, err := base64.StdEncoding.DecodeString(body)
				if err == nil && email.Match(decoded) {
					return true
				}
			}
		}
	}
	return false
}

func recordingProblems(tree fs.FS, names []string, floor int) []string {
	var problems []string
	sets := map[string]bool{}
	var malformedNames []string
	pattern, err := fs.ReadFile(tree, "scripts/check-recordings.py")
	if err != nil {
		return []string{"email pattern unreadable"}
	}
	match := regexp.MustCompile(`EMAIL = re.compile\(r"(.*)"\)`).FindSubmatch(pattern)
	if len(match) != 2 {
		return []string{"email pattern missing"}
	}
	email, err := regexp.Compile(string(match[1]))
	if err != nil {
		return []string{"email pattern invalid"}
	}
	for _, name := range names {
		if strings.HasPrefix(name, "docs/specs/conformance-collection-1.2/examples/") || strings.HasPrefix(name, "docs/specs/conformance-collection-1.3/examples/") || strings.HasPrefix(name, "docs/specs/conformance-collection-1.4/examples/") || strings.HasPrefix(name, "docs/specs/conformance-collection-1.5/examples/") || strings.HasPrefix(name, "docs/specs/conformance/examples/") {
			continue
		}
		data, err := fs.ReadFile(tree, name)
		if err != nil {
			problems = append(problems, name+": unreadable")
			continue
		}
		decoder := json.NewDecoder(strings.NewReader(string(data)))
		var values []any
		malformed := false
		for {
			var value any
			err := decoder.Decode(&value)
			if err == io.EOF {
				break
			}
			if err != nil {
				malformed = true
				// A bad line must not hide a recording later in the file. Keep
				// already decoded objects too, including pretty-printed facts.
				for _, line := range strings.Split(string(data), "\n") {
					var item any
					if json.Unmarshal([]byte(line), &item) == nil {
						values = append(values, item)
					}
				}
				break
			}
			values = append(values, value)
		}
		for _, value := range values {
			doc, ok := value.(map[string]any)
			if !ok {
				continue
			}
			part, ok := doc["part"].(string)
			if !ok {
				continue
			}
			if part != "facts" && part != "exchange" && part != "refusal" && part != "outcomes" {
				continue
			}
			set := path.Dir(name)
			if path.Base(set) == "exchanges" {
				set = path.Dir(set)
			}
			sets[set] = true
			if recordingEmail(doc, email) {
				problems = append(problems, name+": email-like value")
				break
			}
		}
		if malformed && len(strings.TrimSpace(string(data))) != 0 {
			malformedNames = append(malformedNames, name)
		}
	}
	// Recognition by content identifies a set even when another file in it is
	// too malformed to salvage. COMPLETE is a digest marker, not JSON facts.
	for _, name := range malformedNames {
		set := path.Dir(name)
		if path.Base(set) == "exchanges" {
			set = path.Dir(set)
		}
		if sets[set] && path.Base(name) != "COMPLETE" {
			problems = append(problems, name+": not JSON lines")
		}
	}
	observed := len(sets)
	ordered := make([]string, 0, len(sets))
	for set := range sets {
		ordered = append(ordered, set)
	}
	sort.Strings(ordered)
	for _, set := range ordered {
		data, err := fs.ReadFile(tree, path.Join(set, "facts.json"))
		var facts struct {
			Part      string `json:"part"`
			Synthetic struct {
				Identity    bool `json:"loopback_identity"`
				Credentials bool `json:"synthetic_credentials"`
			} `json:"synthetic"`
		}
		if err != nil || json.Unmarshal(data, &facts) != nil || facts.Part != "facts" || !facts.Synthetic.Identity || !facts.Synthetic.Credentials {
			problems = append(problems, set+": synthetic facts")
		}
	}
	if observed < floor {
		problems = append(problems, "recording count")
	}
	return problems
}

func TestU19RecordingControls(t *testing.T) {
	exchange, err := os.ReadFile("../../docs/specs/conformance-collection-1.2/recordings/known-good-get/exchanges/360a1874dfb5ea9d4d772ef480216961e3f2b03bf23a7cbe6ca719f0d9b8886d.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	pattern, err := os.ReadFile("../../scripts/check-recordings.py")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []string{"missing_facts", "facts_part", "false_identity", "false_credentials", "renamed_exchange", "email", "encoded_email", "binary_email", "floor", "content_floor", "json_lines", "invalid_json_lines", "invalid_tail", "invalid_pretty_exchange", "foreign_text", "example"} {
		t.Run(row, func(t *testing.T) {
			tree := fstest.MapFS{"scripts/check-recordings.py": {Data: pattern}, "renamed/facts.json": {Data: []byte(`{"part":"facts","synthetic":{"loopback_identity":true,"synthetic_credentials":true}}`)}, "renamed/exchanges/part": {Data: exchange}}
			names := []string{"renamed/facts.json", "renamed/exchanges/part"}
			if got := recordingProblems(tree, names, 0); len(got) > 0 {
				t.Fatal(got)
			}
			want := []string{"renamed: synthetic facts"}
			switch row {
			case "foreign_text":
				tree["unrelated.go"] = &fstest.MapFile{Data: []byte("package unrelated")}
				names = append(names, "unrelated.go")
				want = nil
			case "invalid_tail":
				tree["renamed/exchanges/part"].Data = append(append([]byte{}, exchange...), []byte("\nnot JSON")...)
				want = []string{"renamed/exchanges/part: not JSON lines"}
			case "invalid_json_lines":
				tree["renamed/exchanges/part"].Data = []byte("not JSON\n" + string(exchange))
				want = []string{"renamed/exchanges/part: not JSON lines"}
			case "invalid_pretty_exchange":
				tree["renamed/exchanges/part"].Data = []byte("garbage\n{\n  \"part\": \"exchange\",\n  \"value\": \"a" + "@" + "example.invalid\"\n}\n")
				want = []string{"renamed/exchanges/part: not JSON lines"}
			case "missing_facts":
				tree["renamed/facts.json"].Data = []byte(`{"part":"facts"}`)
			case "json_lines":
				tree["renamed/exchanges/part"].Data = []byte(`"unrelated"` + "\n" + `{"part":"refusal","value":"a` + "@" + `example.invalid"}`)
				want = []string{"renamed/exchanges/part: email-like value"}
			case "example":
				name := "docs/specs/conformance-collection-1.2/examples/renamed"
				tree[name] = &fstest.MapFile{Data: []byte(`{"part":"facts"}`)}
				if got := recordingProblems(tree, append(names, name), 0); len(got) != 0 {
					t.Fatal(got)
				}
				return
			case "facts_part":
				tree["renamed/facts.json"].Data = []byte(`{"synthetic":{"loopback_identity":true,"synthetic_credentials":true}}`)
			case "false_identity":
				tree["renamed/facts.json"].Data = []byte(`{"part":"facts","synthetic":{"loopback_identity":false,"synthetic_credentials":true}}`)
			case "false_credentials":
				tree["renamed/facts.json"].Data = []byte(`{"part":"facts","synthetic":{"loopback_identity":true,"synthetic_credentials":false}}`)
			case "renamed_exchange":
				delete(tree, "renamed/facts.json")
				names = names[1:]
			case "content_floor":
				tree["renamed/facts.json"].Data = []byte(`{}`)
				tree["renamed/exchanges/part"].Data = []byte(`{}`)
				if got := recordingProblems(tree, names, 1); !reflect.DeepEqual(got, []string{"recording count"}) {
					t.Fatal(got)
				}
				return
			case "floor":
				if got := recordingProblems(tree, names, 2); !reflect.DeepEqual(got, []string{"recording count"}) {
					t.Fatal(got)
				}
				return
			case "encoded_email":
				tree["renamed/exchanges/part"].Data = []byte(`{"part":"exchange","value":"a\u0040example.invalid"}`)
				want = []string{"renamed/exchanges/part: email-like value"}
			case "binary_email":
				tree["renamed/exchanges/part"].Data = []byte(`{"part":"exchange","body_encoding":"base64","body":"` + base64.StdEncoding.EncodeToString([]byte("a"+"@"+"example.invalid")) + `"}`)
				want = []string{"renamed/exchanges/part: email-like value"}
			case "email":
				tree["renamed/exchanges/part"].Data = []byte(`{"part":"exchange","value":"a` + "@" + `example.invalid"}`)
				want = []string{"renamed/exchanges/part: email-like value"}
			}
			if got := recordingProblems(tree, names, 0); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v want %v", got, want)
			}
		})
	}
}

func TestU19TrackedRecordings(t *testing.T) {
	// QL24: tracked recording sets must carry both synthetic facts and no email-like data.
	cmd := exec.Command("git", "ls-files", "-z")
	cmd.Dir = "../.."
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
	// The index still names unstaged deletions. Scan the tracked files that
	// remain in the working tree; recordingProblems still requires facts for
	// every set it recognises from the remaining contents.
	names, err = existingTrackedFiles(os.DirFS("../.."), names)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir("../../docs/specs/conformance-collection-1.2/recordings")
	if err != nil {
		t.Fatal(err)
	}
	floor := 0
	for _, entry := range entries {
		if entry.IsDir() {
			for _, file := range []string{"facts.json", "COMPLETE"} {
				if _, err := os.Stat("../../docs/specs/conformance-collection-1.2/recordings/" + entry.Name() + "/" + file); err == nil {
					floor++
					break
				}
			}
		}
	}
	if floor == 0 {
		t.Fatal("no corpus sets")
	}
	if got := recordingProblems(os.DirFS("../.."), names, floor); len(got) > 0 {
		t.Fatal(got)
	}
}

func TestU19CasesBudget(t *testing.T) {
	if !casesBudget(ciWorkflow(t)) {
		t.Fatal("cases job budget missing")
	}
}

func casesBudget(text string) bool {
	section, job := "", ""
	var budgets []string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, value, found := strings.Cut(trimmed, ":")
		if !found {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 0 {
			section = key
		}
		if section == "jobs" && indent == 2 {
			job = key
		}
		if section == "jobs" && job == "cases-part" && indent == 4 && key == "timeout-minutes" {
			budgets = append(budgets, strings.TrimSpace(value))
		}
	}
	return reflect.DeepEqual(budgets, []string{"60"})
}

func TestU19CasesBudgetControls(t *testing.T) {
	for _, row := range []struct {
		name, text string
		want       bool
	}{
		{"Reordered", "jobs:\n  cases-part:\n    runs-on: ubuntu-24.04\n    # budget\n    timeout-minutes: 60\n", true},
		{"Missing", "jobs:\n  cases-part:\n    runs-on: ubuntu-24.04\n", false},
		{"OtherJob", "jobs:\n  gate:\n    timeout-minutes: 60\n  cases-part:\n    timeout-minutes: 120\n", false},
		{"Nested", "jobs:\n  cases-part:\n    steps:\n      timeout-minutes: 60\n", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := casesBudget(row.text); got != row.want {
				t.Fatalf("got %t want %t", got, row.want)
			}
		})
	}
}

func TestU19WorkflowAllowlist(t *testing.T) {
	for _, value := range []string{"secrets.GITHUB_TOKEN", "SECRETS.github_token"} {
		if got := workflowSafetyProblems("extra.yml", "on: [push, pull_request]\nvalue: ${{ "+value+" }}\n"); len(got) != 0 {
			t.Fatal(got)
		}
	}
	text := promotionWorkflow(t)
	for _, row := range []struct {
		name, old, new string
		want           []string
	}{
		{"checkout_absent", "      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n", "", []string{"checkout count"}},
		{"validator_absent", "scripts/check-promotion.py", "scripts/other.py", []string{"promotion validator"}},
		{"promotion_secret", "name: promotion", "name: promotion # ${{ toJSON(SECRETS) }}", []string{"secret expression", "secrets"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := workflowSafetyProblems("promotion.yml", strings.Replace(text, row.old, row.new, 1)); !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %v want %v", got, row.want)
			}
		})
	}
}

func existingTrackedFiles(tree fs.FS, names []string) ([]string, error) {
	var existing []string
	for _, name := range names {
		if _, err := fs.Stat(tree, name); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		existing = append(existing, name)
	}
	return existing, nil
}

func TestTrackedRecordingSelection(t *testing.T) {
	pattern, err := os.ReadFile("../../scripts/check-recordings.py")
	if err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{"source.go", "set/facts.json"} {
		t.Run(removed, func(t *testing.T) {
			tree := fstest.MapFS{
				"scripts/check-recordings.py": {Data: pattern},
				"source.go":                   {Data: []byte("package source")},
				"set/facts.json":              {Data: []byte(`{"part":"facts","synthetic":{"loopback_identity":true,"synthetic_credentials":true}}`)},
				"set/exchanges/part":          {Data: []byte(`{"part":"exchange"}`)},
			}
			names := []string{"source.go", "set/facts.json", "set/exchanges/part"}
			if got := recordingProblems(tree, names, 1); len(got) != 0 {
				t.Fatalf("positive control: %v", got)
			}
			delete(tree, removed)
			selected, err := existingTrackedFiles(tree, names)
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			if removed == "set/facts.json" {
				want = []string{"set: synthetic facts"}
			}
			if got := recordingProblems(tree, selected, 1); !reflect.DeepEqual(got, want) {
				t.Fatalf("selection: got %v want %v", got, want)
			}
		})
	}
}
