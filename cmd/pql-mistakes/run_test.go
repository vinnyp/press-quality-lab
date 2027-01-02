package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, root, name, data string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
func scratch(t *testing.T) string {
	t.Helper()
	x := executor{Env: []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.Getenv("TMPDIR")}, Limit: 10 * time.Second}
	out, err := x.command(".", "sh", "-c", `set -eu
scratch_dir=$(mktemp -d "${TMPDIR:-/tmp}/pql-mistake-controls.XXXXXX")
[ -n "$scratch_dir" ]
printf '%s' "$scratch_dir"`)
	dir := string(out)
	if err != nil || dir == "" || !filepath.IsAbs(dir) {
		t.Fatalf("scratch path: %q: %v", out, err)
	}

	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}
func fixture(t *testing.T) (engine, []mistake) {
	t.Helper()
	work := scratch(t)
	root := filepath.Join(work, "source")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	put(t, root, "go.mod", "module example.invalid/controls\n\ngo 1.27.3\n")
	put(t, root, "engine.go", `package controls
var Value = 1
var Probe = 1
var Dead = false
var _ = TagValue
// ordinary comment
// repeated repeated
func Read() int { return Value }
`)
	put(t, root, "plain.go", "//go:build !scripted\n\npackage controls\nconst TagValue = 1\n")
	put(t, root, "scripted.go", "//go:build scripted\n\npackage controls\nconst TagValue = \"scripted\"\n")
	put(t, root, "cmd/pql/main.go", `package main
import ("os"; controls "example.invalid/controls")
func main() {
 _ = controls.Read(); os.Exit(0) }
`)
	put(t, root, "internal/judge/judge.go", "package judge\nfunc Judge(input []byte) (output []byte, exitCode int) { return []byte(`{\"outcome\":\"verdict\"}`), 0 }\n")
	put(t, root, "cmd/pql-relay/main.go", "package main\nfunc main(){}\n")
	put(t, root, "engine_test.go", `package controls
import("os";"os/exec";"strings";"testing";"time")
var _ = Probe + 1
func TestProbe(t *testing.T){
 if Dead { t.Fatal("dead engine output") }
 if Read()==1 {t.Log("baseline printed")}
 switch Read(){
 case 2: t.Error("wrong value 2")
 case 3: t.Log("wrong value 3"); t.Error("different assertion")
 case 4: t.Run("Child",func(t *testing.T){t.Error("wrong value 4")})
 case 5: panic("test process crash")
 case 6: child:=exec.Command(os.Args[0],"-test.run=^TestChildPanic$");child.Env=append(os.Environ(),"RUN_CHILD_PANIC=1");child.Stderr=os.Stderr;if err:=child.Run();err!=nil{t.Error("wrong value 6")}
 case 7: t.Skip("skipped named test")
 case 8: t.Run("Child",func(t *testing.T){t.Skip("skipped child")});t.Error("wrong value 8")
 case 9: time.Sleep(time.Hour)
 case 11: func(){defer func(){if recover()!=nil{t.Error("recovered panic: wrong value 11")}}();panic("recovered")}()
 case 10: out,err:=exec.Command("git","show","HEAD:engine.go").Output();if err!=nil{t.Fatal(err)};if strings.Contains(string(out),"var Value = 10"){t.Error("wrong value 10")}
 }
}
func TestParent(t *testing.T){t.Run("Exact",func(t *testing.T){if Dead{t.Fatal("dead engine output")};if Read()==2{t.Error("wrong value 2")}});t.Error("parent only error")}
func TestSkippedParent(t *testing.T){t.Skip("unsupported fixture platform");t.Run("Exact",func(t *testing.T){t.Error("wrong value 2")})}
func TestSkippedAncestor(t *testing.T){t.Run("Middle",func(t *testing.T){t.Skip("unsupported nested platform");t.Run("Exact",func(t *testing.T){t.Error("wrong value 2")})})}
func TestBlind(t *testing.T){if Read()==2{t.Error("wrong value 2")}}
func TestAlwaysFails(t *testing.T){t.Fatal("unchanged failure")}
func TestDeadSkip(t *testing.T){if Dead{t.Skip("dead control skipped")};if Read()==2{t.Error("wrong value 2")}}
func TestChildPanic(t *testing.T){if os.Getenv("RUN_CHILD_PANIC")=="1"{panic("child program")}}
func TestSub(t *testing.T){t.Run("Exact",func(t *testing.T){if Dead{t.Fatal("dead engine output")};if Read()==2{t.Error("wrong value 2")}})}
`)
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GOPROXY=off", "GOTOOLCHAIN=local", "GOWORK=off", "GOENV=off", "CGO_ENABLED=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
	// Resolve the host cache without importing os/exec: all processes go through
	// the runner's executor, including the fixture's repository operations.
	x := executor{Env: env, Limit: 10 * time.Second}
	cache, err := x.command(root, "go", "env", "GOCACHE")
	if err != nil {
		t.Fatal(err)
	}
	moduleCache, err := x.command(root, "go", "env", "GOMODCACHE")
	if err != nil {
		t.Fatal(err)
	}
	x.Env = environmentWith(x.Env, "GOCACHE", strings.TrimSpace(string(cache)))
	x.Env = environmentWith(x.Env, "GOMODCACHE", strings.TrimSpace(string(moduleCache)))
	x.Env = environmentWith(x.Env, "HOME", testHome(t, work))
	if out, err := x.git(root, "init", "--quiet"); err != nil {
		t.Fatalf("init: %s: %v", out, err)
	}
	if err := x.commit(root); err != nil {
		t.Fatal(err)
	}
	for _, pkg := range []string{"importguard", "docrefs"} {
		put(t, root, "internal/"+pkg+"/probe.go", "package probe\n")
		put(t, root, "internal/"+pkg+"/probe_test.go", `package probe
import ("testing"; controls "example.invalid/controls")
func TestProbe(t *testing.T){if controls.Dead{t.Fatal("dead engine output")};if controls.Read()==2{t.Error("wrong value 2")}}
`)
	}
	if err := x.commit(root); err != nil {
		t.Fatal(err)
	}
	jobs := []job{{ID: "fixture", Packages: []string{"./..."}}, {ID: "scripted", Tags: "scripted", Packages: []string{"./..."}}}
	e := engine{Root: root, Work: filepath.Join(work, "workers"), X: x, Jobs: jobs, Commands: []string{"./cmd/pql", "./cmd/pql-relay"}, Break: []edit{{File: "engine.go", Find: "var Dead = false", Replace: "var Dead = true"}, {File: "cmd/pql/main.go", Find: "os.Exit(0)", Replace: "os.Exit(70)"}}, Workers: 4}
	base := mistake{ID: "caught", Rules: []string{"X1"}, Fault: "wrong value", Status: "runnable", Edits: []edit{{File: "engine.go", Find: "var Value = 1", Replace: "var Value = 2"}}, Test: testRef{Job: "fixture", Package: "./", Name: "TestProbe"}, Expect: "wrong value 2", Wrong: "2"}
	return e, []mistake{base}
}

func TestPositiveControls(t *testing.T) {
	e, initial := fixture(t)
	base := initial[0]
	type control struct {
		Name, State, Reason string
		Change              func(*mistake)
	}
	rows := []control{
		{"review_importguard", "Caught", "wrong value 2", func(m *mistake) { m.Test.Package = "./internal/importguard" }},
		{"review_docrefs", "Caught", "wrong value 2", func(m *mistake) { m.Test.Package = "./internal/docrefs" }},
		{"unchanged_failure", "Not evaluated", "unchanged test did not pass", func(m *mistake) { m.Test.Name = "TestAlwaysFails" }},
		{"control_skipped", "Not evaluated", "skipped", func(m *mistake) { m.Test.Name = "TestDeadSkip" }},
		{"caught", "Caught", "wrong value 2", func(m *mistake) {}},
		{"no_match", "Not evaluated", "matches 0", func(m *mistake) {
			m.Edits[0].Find = "absent"
			m.Edits = append(m.Edits, edit{File: "engine.go", Find: "var Value = 1", Replace: "var Value = 2"})
		}},
		{"two_matches", "Not evaluated", "matches 2", func(m *mistake) { m.Edits[0].Find = "repeated" }},
		{"cancel", "Not evaluated", "do not change", func(m *mistake) {
			m.Edits = append(m.Edits, edit{File: "engine.go", Find: "var Value = 2", Replace: "var Value = 1"})
		}},
		{"broken_plain", "Not evaluated", "commands tag \"\"", func(m *mistake) {
			m.Test.Job = "scripted"
			m.Edits[0] = edit{File: "engine.go", Find: "var _ = TagValue", Replace: "var checked string = TagValue"}
		}},
		{"broken_scripted", "Not evaluated", "commands tag \"scripted\"", func(m *mistake) {
			m.Edits[0] = edit{File: "engine.go", Find: "var _ = TagValue", Replace: "var checked int = TagValue"}
		}},
		{"broken_test_compile", "Not evaluated", "test compile", func(m *mistake) {
			m.Edits[0] = edit{File: "engine.go", Find: "var Probe = 1", Replace: "var Probe = \"bad\""}
		}},
		{"committed", "Caught", "wrong value 10", func(m *mistake) { m.Edits[0].Replace = "var Value = 10"; m.Expect = "wrong value 10"; m.Wrong = "10" }},
		{"blind_control", "Caught", "control had no effect", func(m *mistake) { m.Test.Name = "TestBlind" }},
		{"unchanged_text", "Not evaluated", "unchanged run prints", func(m *mistake) { m.Expect = "baseline printed"; m.Wrong = "baseline" }},
		{"dead_text", "Not evaluated", "broken engine also", func(m *mistake) { m.Expect = "dead engine output"; m.Wrong = "dead" }},
		{"log_only", "Not evaluated", "expected assertion", func(m *mistake) { m.Edits[0].Replace = "var Value = 3"; m.Expect = "wrong value 3"; m.Wrong = "3" }},
		{"child_text", "Not evaluated", "expected assertion", func(m *mistake) { m.Edits[0].Replace = "var Value = 4"; m.Expect = "wrong value 4"; m.Wrong = "4" }},
		{"panic", "Not evaluated", "panic outside", func(m *mistake) { m.Edits[0].Replace = "var Value = 5" }},
		{"recovered_panic", "Caught", "wrong value 11", func(m *mistake) { m.Edits[0].Replace = "var Value = 11"; m.Expect = "wrong value 11"; m.Wrong = "11" }},
		{"child_panic", "Not evaluated", "panic outside", func(m *mistake) { m.Edits[0].Replace = "var Value = 6"; m.Expect = "wrong value 6"; m.Wrong = "6" }},
		{"skip", "Not evaluated", "skipped", func(m *mistake) { m.Edits[0].Replace = "var Value = 7" }},
		{"skip_child", "Not evaluated", "skipped", func(m *mistake) { m.Edits[0].Replace = "var Value = 8"; m.Expect = "wrong value 8"; m.Wrong = "8" }},
		{"time_limit", "Not evaluated", "time limit", func(m *mistake) { m.Edits[0].Replace = "var Value = 9" }},
		{"skip_parent", "Not evaluated", "parent TestSkippedParent skipped:", func(m *mistake) { m.Test.Name = "TestSkippedParent/Exact" }},
		{"skip_ancestor", "Not evaluated", "parent TestSkippedAncestor/Middle skipped:", func(m *mistake) { m.Test.Name = "TestSkippedAncestor/Middle/Exact" }},
		{"misspelt", "Not evaluated", "missing", func(m *mistake) { m.Test.Name = "TestSub/Misspelt" }},
		{"test_edit", "Not evaluated", "not allowed", func(m *mistake) {
			m.Edits[0] = edit{File: "engine_test.go", Find: "wrong value 2", Replace: "wrong value 22"}
		}},
		{"excluded_file", "Not evaluated", "not allowed", func(m *mistake) { m.Edits[0] = edit{File: "scripted.go", Find: "scripted\"", Replace: "broken\""} }},
		{"excluded_by_test_tag", "Not evaluated", "not allowed", func(m *mistake) {
			m.Test.Job = "scripted"
			m.Edits[0] = edit{File: "plain.go", Find: "const TagValue = 1", Replace: "const TagValue = 2"}
		}},
		{"outside_table", "Not evaluated", "outside the job table", func(m *mistake) { m.Test.Job = "foreign" }},
		{"comment", "Not caught", "named test passed", func(m *mistake) {
			m.Edits[0] = edit{File: "engine.go", Find: "ordinary comment", Replace: "different comment"}
		}},
		{"pending", "Pending", "no edits", func(m *mistake) { m.Status = "pending"; m.Edits = nil }},
		{"parent_only_failure", "Not caught", "named test passed", func(m *mistake) {
			m.Test.Name = "TestParent/Exact"
			m.Edits[0] = edit{File: "engine.go", Find: "ordinary comment", Replace: "different comment"}
		}},
		{"subtest", "Caught", "wrong value 2", func(m *mistake) { m.Test.Name = "TestSub/Exact" }},
	}
	var ms []mistake
	for _, row := range rows {
		m := base
		m.ID = row.Name
		m.Edits = append([]edit(nil), base.Edits...)
		row.Change(&m)
		ms = append(ms, m)
	}
	rs, err := e.run(ms, nil)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]result{}
	for _, r := range rs {
		if _, ok := byID[r.ID]; ok {
			t.Fatalf("duplicate result: %+v", r)
		}
		byID[r.ID] = r
	}
	if len(rs) != len(rows) {
		t.Fatalf("results=%d want=%d: %+v", len(rs), len(rows), rs)
	}
	for _, row := range rows {
		t.Run(row.Name, func(t *testing.T) {
			r := byID[row.Name]
			expectedStep := 0
			switch row.Name {
			case "no_match", "two_matches", "cancel", "broken_plain", "broken_scripted", "broken_test_compile":
				expectedStep = 4
			case "dead_text", "control_skipped":
				expectedStep = 3
			case "unchanged_failure", "unchanged_text", "misspelt", "skip_parent", "skip_ancestor":
				expectedStep = 2
			case "log_only", "child_text":
				expectedStep = 6
			case "panic", "child_panic", "skip", "skip_child", "time_limit":
				expectedStep = 5
			case "test_edit", "excluded_file", "excluded_by_test_tag", "outside_table":
				expectedStep = 1
			}
			if row.Name == "skip_parent" && !strings.Contains(r.Reason, "unsupported fixture platform") || row.Name == "skip_ancestor" && !strings.Contains(r.Reason, "unsupported nested platform") {
				t.Fatalf("skip message missing: %+v", r)
			}
			if r.Step != expectedStep {
				t.Fatalf("step=%d want=%d: %+v", r.Step, expectedStep, r)
			}
			if strings.HasPrefix(row.Name, "review_") && !r.Review {
				t.Fatalf("source-reading test not marked: %+v", r)
			}
			if r.State != row.State || !strings.Contains(r.Reason, row.Reason) {
				t.Fatalf("result=%+v want %s with %q", r, row.State, row.Reason)
			}
		})
	}
	// A worker must leave the caller's repository and source byte-for-byte intact.
	data, err := os.ReadFile(filepath.Join(e.Root, "engine.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "var Value = 1") || strings.Contains(string(data), "var Dead = true") {
		t.Fatal("source tree changed")
	}
	status, err := e.X.git(e.Root, "status", "--porcelain")
	if err != nil || len(status) != 0 {
		t.Fatalf("fixture source dirtied: %s %v", status, err)
	}
}

func TestJobsStillRequired(t *testing.T) {
	for _, j := range jobs {
		t.Run(j.ID, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("../..", j.Source))
			if err != nil {
				t.Fatal(err)
			}
			if (j.Pattern != "") != strings.Contains(j.Command, " -run ") {
				t.Fatal("run pattern metadata omitted")
			}
			if (j.Tags != "") != strings.Contains(j.Command, "-tags") {
				t.Fatal("tag metadata omitted")
			}
			if want := regexp.MustCompile(`\./[a-zA-Z0-9_/.]+`).FindAllString(j.Command, -1); !reflect.DeepEqual(j.Packages, want) {
				t.Fatalf("packages=%v want=%v", j.Packages, want)
			}
			if !strings.Contains(string(data), j.Command) {
				t.Fatalf("required invocation changed: %s", j.Command)
			}
			for _, pkg := range j.Packages {
				if !strings.Contains(j.Command, pkg) {
					t.Fatalf("package metadata differs: %s", pkg)
				}
			}
			if j.Pattern != "" && !strings.Contains(j.Command, "'"+j.Pattern+"'") {
				t.Fatal("pattern metadata differs")
			}
			if j.UV != strings.Contains(j.Command, "uv run") {
				t.Fatal("uv metadata differs")
			}
			if j.Tags != "" && !strings.Contains(j.Command, "-tags "+j.Tags) && !(j.Tags == "scripted" && strings.Contains(j.Command, "-tags=$tags") && strings.Contains(string(data), "for tags in scripted; do")) {
				t.Fatal("tag metadata differs")
			}
			for key := range j.Environment {
				if !strings.Contains(string(data), key+"=") && !strings.Contains(string(data), key+":") {
					t.Fatalf("environment metadata differs: %s", key)
				}
			}
			if strings.Contains(j.Command, "-race") {
				t.Fatal("advisory race job in table")
			}
		})
	}
}
func TestPatternAndEventOwnership(t *testing.T) {
	if got := testPattern("TestA/a.b/[x]"); got != `^TestA$/^a\.b$/^\[x\]$` {
		t.Fatal(got)
	}
	events := `{"Action":"run","Package":"p","Test":"TestA"}
{"Action":"output","Package":"p","Test":"TestA/Child","Output":"wrong value 2","OutputType":"error"}
{"Action":"output","Package":"p","Test":"TestA","Output":"log text"}
{"Action":"fail","Package":"p","Test":"TestA"}`
	o, err := observe(strings.NewReader(events), "p", "TestA")
	if err != nil {
		t.Fatal(err)
	}
	if !o.Started || !o.Ended || !o.Failed || o.Assertion != "" || !strings.Contains(o.Output, "wrong value 2") {
		t.Fatalf("%+v", o)
	}
}
func TestFileForm(t *testing.T) {
	base := `{"id":"sample","rules":["X1"],"fault":"wrong value","status":"runnable","edits":[{"file":"engine.go","find":"one","replace":"two"}],"test":{"job":"fixture","package":"./","name":"TestProbe"},"expect":"wrong value 2","wrong":"2"}`
	for _, row := range []struct{ Name, Data, Want string }{
		{"valid", base, ""},
		{"bare", strings.Replace(base, `"expect":"wrong value 2"`, `"expect":"2"`, 1), "one bare word"},
		{"filename", strings.Replace(base, `"id":"sample"`, `"id":"other"`, 1), "id must match file name"},
		{"missing_wrong", strings.Replace(base, `,"wrong":"2"`, "", 1), "wrong is required"},
		{"parent_path", strings.Replace(base, `"file":"engine.go"`, `"file":"../engine.go"`, 1), "invalid edit path"},
		{"unknown", strings.Replace(base, `"id":"sample"`, `"id":"sample","unknown":1`, 1), "unknown field"},
		{"duplicate", strings.Replace(base, `"find":"one"`, `"find":"one","find":"two"`, 1), "duplicate key"},
		{"reason", strings.Replace(base, `"wrong":"2"`, `"wrong":{"reason":"assertion prints no wrong value"}`, 1), ""},
		{"case_alias", strings.Replace(base, `"expect":`, `"EXPECT":`, 1), "unknown member"},
		{"nested_case_alias", strings.Replace(base, `"find":"one"`, `"find":"one","FIND":"two"`, 1), "unknown member"},
		{"end_text", strings.Replace(strings.Replace(base, `"wrong value 2"`, `"did not reach its end"`, 1), `"wrong":"2"`, `"wrong":"end"`, 1), "did not reach its end"},
		{"unknown_rule", strings.Replace(base, `["X1"]`, `["X999"]`, 1), "unknown rule"},
		{"budget_allowed", strings.Replace(strings.Replace(base, `"expect":"wrong value 2"`, `"expect":"budget 2"`, 1), `"fault":"wrong value"`, `"fault":"budget value is wrong"`, 1), ""},
		{"budget", strings.Replace(base, `"expect":"wrong value 2"`, `"expect":"budget 2"`, 1), "budget assertion"},
		{"empty_find", strings.Replace(base, `"find":"one"`, `"find":""`, 1), "empty find"},
		{"missing_replace", strings.Replace(base, `,"replace":"two"`, "", 1), "missing or null edit member replace"},
		{"wrong", strings.Replace(base, `"wrong":"2"`, `"wrong":"3"`, 1), "not in expect"},
		{"pending_edits", strings.Replace(base, `"runnable"`, `"pending"`, 1), "pending file"},
		{"pending", `{"id":"sample","rules":["X1"],"fault":"wrong value","status":"pending"}`, ""},
	} {
		t.Run(row.Name, func(t *testing.T) {
			got, err := decodeMistake([]byte(row.Data), "sample.json", map[string]bool{"X1": true})
			if err == nil && row.Name == "reason" && (got.WrongReason != "assertion prints no wrong value" || got.Wrong != "") {
				t.Fatalf("reason was lost: %+v", got)
			}
			if row.Want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), row.Want) {
				t.Fatalf("error=%v want=%s", err, row.Want)
			}
		})
	}
}
func TestFolderControls(t *testing.T) {
	for _, name := range []string{"valid", "empty", "stray", "stale_waiver", "all_waived", "duplicate_id", "blank_waiver"} {
		t.Run(name, func(t *testing.T) {
			root := scratch(t)
			for _, spec := range []string{"judge", "conformance", "steering"} {
				put(t, root, "docs/specs/"+spec+"/rules.md", "- **X1.** synthetic rule")
				put(t, root, "docs/specs/"+spec+"/mistakes/"+spec+".json", fmt.Sprintf(`{"id":%q,"rules":["X1"],"fault":"wrong value","status":"pending"}`, spec))
			}
			want := ""
			switch name {
			case "duplicate_id":
				put(t, root, "docs/specs/steering/mistakes/judge.json", `{"id":"judge","rules":["X1"],"fault":"wrong value","status":"pending"}`)
				want = "duplicate id judge"
			case "blank_waiver":
				put(t, root, "docs/specs/waived-mistakes.json", `{"judge":" "}`)
				want = "empty waiver reason judge"
			case "empty":
				if err := os.Remove(filepath.Join(root, "docs/specs/judge/mistakes/judge.json")); err != nil {
					t.Fatal(err)
				}
				want = "empty mistake folder"
			case "stray":
				put(t, root, "docs/specs/judge/mistakes/stray.txt", "x")
				want = "stray entry"
			case "stale_waiver":
				put(t, root, "docs/specs/waived-mistakes.json", `{"absent":"owner reason"}`)
				want = "stale waiver"
			case "all_waived":
				put(t, root, "docs/specs/waived-mistakes.json", `{"judge":"owner reason"}`)
				want = "all mistakes waived"
			}
			ms, _, err := readMistakes(root)
			if want == "" {
				if err != nil || len(ms) != 3 {
					t.Fatalf("%v %+v", err, ms)
				}
			} else if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error=%v want=%s", err, want)
			}
		})
	}
}
func TestReportPriority(t *testing.T) {
	for _, row := range []struct {
		States  []string
		Partial bool
		Want    int
	}{{[]string{"Caught", "Waived"}, false, 0}, {[]string{"Not evaluated", "Not caught"}, false, 1}, {[]string{"Pending"}, false, 2}, {[]string{"Caught"}, true, 3}} {
		var out bytes.Buffer
		var rs []result
		for _, state := range row.States {
			rs = append(rs, result{ID: state, State: state, Reason: "control"})
		}
		if got := report(&out, rs, row.Partial, false); got != row.Want {
			t.Fatalf("%s got %d want %d", out.String(), got, row.Want)
		}
		if !strings.Contains(out.String(), fmt.Sprintf("total=%d exit=%d\n", len(rs), row.Want)) {
			t.Fatal(out.String())
		}
	}
}
func TestStrictJSONNested(t *testing.T) {
	var data map[string]any
	if err := strictJSON([]byte(`{"x":[{"a":1,"a":2}]}`), &data); err == nil {
		t.Fatal("duplicate accepted")
	}
	if err := strictJSON([]byte(`{"x":1} {}`), &data); err == nil {
		t.Fatal("trailing object accepted")
	}
	if err := strictJSON([]byte(`{"x":1}`), &data); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(data, map[string]any{"x": float64(1)}) {
		t.Fatal(data)
	}
}
func TestEventEncodingControl(t *testing.T) {
	var b bytes.Buffer
	if err := json.NewEncoder(&b).Encode(testEvent{Action: "output", Package: "p", Test: "TestA", Output: "wrong value 2", OutputType: "error"}); err != nil {
		t.Fatal(err)
	}
	o, err := observe(&b, "p", "TestA")
	if err != nil || o.Assertion != "wrong value 2" {
		t.Fatalf("%+v %v", o, err)
	}
}

func TestChangesRows(t *testing.T) {
	for _, row := range []struct {
		Name, Cell string
		Want       bool
	}{{"id", "sample", true}, {"reason", "none: named control", true}, {"missing", "", false}, {"empty_reason", "none:", false}, {"unknown", "missing_id", false}, {"rule_word", "a rule without a mistake", false}} {
		t.Run(row.Name, func(t *testing.T) {
			root := scratch(t)
			for _, spec := range []string{"judge", "conformance", "steering"} {
				put(t, root, "docs/specs/"+spec+"/CHANGES.md", "| Rule | Seeded mistake | Notes |\n| --- | --- | --- |\n| X1 | "+row.Cell+" | notes |\n")
			}
			err := checkChanges(root, []mistake{{ID: "sample", Rules: []string{"X1"}}})
			if (err == nil) != row.Want {
				t.Fatalf("error=%v want accepted=%v", err, row.Want)
			}
		})
	}
}
func TestChangesTables(t *testing.T) {
	for _, row := range []struct {
		name, text, problem string
	}{
		{"missing_bar", "| Rule | Seeded mistake |\n| --- | --- |\n| X1 | sample |\nX2 | none: reason |\n", "table row lacks leading bar"},
		{"unknown_alongside_valid", "| Rule | Seeded mistake |\n| --- | --- |\n| X1 | sample, `judge-absent` |\n", "unknown mistake judge-absent"},
		{"unknown_custom_id", "| Rule | Seeded mistake |\n| --- | --- |\n| X1 | sample, `custom_id-absent` |\n", "unknown mistake custom_id-absent"},
		{"other_table", "| Rule | Notes |\n| --- | --- |\n| X2 | removed |\n\n| Rule | Seeded mistake |\n| --- | --- |\n| X1 | sample |\n", ""},
		{"no_table", "| Rule | Notes |\n| --- | --- |\n| X1 | sample |\n", "no table with a Seeded mistake column"},
		{"id_in_notes", "| Rule | Seeded mistake | Notes |\n| --- | --- | --- |\n| X1 | absent | sample |\n", "row needs a mistake id"},
		{"reason_in_notes", "| Rule | Notes | Seeded mistake |\n| --- | --- | --- |\n| X1 | none: control | absent |\n", "row needs a mistake id"},
		{"missing_cell", "| Rule | Notes | Seeded mistake |\n| --- | --- | --- |\n| X1 | sample |\n", "missing Seeded mistake cell"},
		{"contract", "| Rule | Seeded mistake |\n| --- | --- |\n| Contract §2, §4 and output schema | sample |\n", ""},
		{"section", "| Rule | Seeded mistake |\n| --- | --- |\n| §1 Left out, Surface | sample |\n", ""},
		{"contract_unknown", "| Rule | Seeded mistake |\n| --- | --- |\n| Contract §2 | absent |\n", "row needs a mistake id"},
		{"wrong_rule", "| Rule | Seeded mistake |\n| --- | --- |\n| X2 | sample |\n", "lists no rule from this row"},
	} {
		t.Run(row.name, func(t *testing.T) {
			root := scratch(t)
			for _, spec := range specifications {
				put(t, root, "docs/specs/"+spec+"/CHANGES.md", row.text)
			}
			err := checkChanges(root, []mistake{{ID: "sample", Rules: []string{"X1"}}})
			if row.problem == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), row.problem) {
				t.Fatalf("got %v; want %s", err, row.problem)
			}
		})
	}
}

func TestRemovedMistakes(t *testing.T) {
	e, _ := fixture(t)
	put(t, e.Root, "docs/specs/approved.json", `{"approved":[]}`)
	var out bytes.Buffer
	if err := removedMistakes(e.Root, e.X, &out); err != nil || out.String() != "No version is approved yet.\n" {
		t.Fatalf("%s %v", out.String(), err)
	}
	put(t, e.Root, "docs/specs/judge/mistakes/old.json", `{}`)
	if err := e.X.commit(e.Root); err != nil {
		t.Fatal(err)
	}
	if log, err := e.X.git(e.Root, "tag", "rules-control"); err != nil {
		t.Fatalf("tag: %s %v", log, err)
	}
	if err := os.Remove(filepath.Join(e.Root, "docs/specs/judge/mistakes/old.json")); err != nil {
		t.Fatal(err)
	}
	put(t, e.Root, "docs/specs/approved.json", `{"approved":[{"name":"rules-control"}]}`)
	out.Reset()
	if err := removedMistakes(e.Root, e.X, &out); err != nil || out.String() != "Removed since rules-control: old\n" {
		t.Fatalf("%s %v", out.String(), err)
	}
	put(t, e.Root, "docs/specs/steering/mistakes/old.json", `{}`)
	out.Reset()
	if err := removedMistakes(e.Root, e.X, &out); err != nil || out.String() != "Removed since rules-control: none\n" {
		t.Fatalf("%s %v", out.String(), err)
	}
}
func TestBreakingEditRefusal(t *testing.T) {
	e, ms := fixture(t)
	e.Break[0].Find = "stale breaking edit"
	rs, err := e.run(ms, nil)
	if err == nil || !strings.Contains(err.Error(), "breaking edit no longer applies") || len(rs) != 0 {
		t.Fatalf("%+v %v", rs, err)
	}
}
func TestWorkerEnvironment(t *testing.T) {
	root := scratch(t)
	x := executor{Env: []string{"PATH=/synthetic", "GOCACHE=/shared"}, Limit: time.Second}
	a, err := x.withWork(filepath.Join(root, "a"), 2)
	if err != nil {
		t.Fatal(err)
	}
	b, err := x.withWork(filepath.Join(root, "b"), 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"GOCACHE=/shared", "GOMAXPROCS=2", "HOME=" + filepath.Join(root, "a/home"), "TMPDIR=" + filepath.Join(root, "a/tmp")} {
		found := false
		for _, env := range a.Env {
			if env == item {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing %s in %v", item, a.Env)
		}
	}
	if reflect.DeepEqual(a.Env, b.Env) {
		t.Fatal("worker environments reused")
	}
	if !reflect.DeepEqual(x.Env, []string{"PATH=/synthetic", "GOCACHE=/shared"}) {
		t.Fatal("parent environment changed")
	}
}

func TestProcessGroupLimit(t *testing.T) {
	root := scratch(t)
	marker := filepath.Join(root, "survivor")
	x := executor{Env: []string{"PATH=" + os.Getenv("PATH")}, Limit: 500 * time.Millisecond}
	output, err := x.command(root, "sh", "-c", `(sleep 2; printf survivor > "$1") & printf 'started\n'; wait`, "sh", marker)
	if err == nil || !strings.Contains(err.Error(), "time limit") || !strings.Contains(string(output), "started") {
		t.Fatalf("output=%q error=%v", output, err)
	}
	// A surviving descendant would publish its marker and finish before this
	// bounded foreground command returns, even if its parent was killed.
	x.Limit = 5 * time.Second
	if output, err := x.command(root, "sleep", "2.5"); err != nil {
		t.Fatalf("settle: %s %v", output, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("descendant survived its process group: %v", err)
	}
}
func TestQuickCheckCore(t *testing.T) {
	e, ms := fixture(t)
	m := ms[0]
	j, err := chooseJob(e.Jobs, m.Test)
	if err != nil {
		t.Fatal(err)
	}
	if name, err := e.X.topTest(e.Root, j, m.Test); err != nil || name != "example.invalid/controls" {
		t.Fatalf("name=%q error=%v", name, err)
	}
	missing := m.Test
	missing.Name = "TestMissing"
	if _, err := e.X.topTest(e.Root, j, missing); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("missing: %v", err)
	}
	invalid := m.Test
	invalid.Package = "./foreign"
	j.Packages = []string{"./cmd/pql"}
	if _, err := chooseJob([]job{j}, invalid); err == nil || !strings.Contains(err.Error(), "outside job") {
		t.Fatalf("package: %v", err)
	}
	j.Packages = []string{"./..."}
	j.Pattern = "^TestOther$"
	if _, err := chooseJob([]job{j}, m.Test); err == nil || !strings.Contains(err.Error(), "pattern") {
		t.Fatalf("pattern: %v", err)
	}
	invalid = m.Test
	invalid.Name = "Testlower"
	if _, err := chooseJob(e.Jobs, invalid); err == nil || !strings.Contains(err.Error(), "invalid test name") {
		t.Fatalf("non-test name: %v", err)
	}

	allowed, err := e.X.allowed(e.Root, "scripted", e.Commands)
	if err != nil {
		t.Fatal(err)
	}
	if !allowed["engine.go"] || allowed["engine_test.go"] || allowed["scripted.go"] || allowed["plain.go"] {
		t.Fatalf("allowed=%v", allowed)
	}
	if _, err := changedFiles(e.Root, m.Edits, allowed); err != nil {
		t.Fatal(err)
	}
}
func TestWaivedNotRun(t *testing.T) {
	e, ms := fixture(t)
	ms[0].Edits[0].Find = "does not match"
	rs, err := e.run(ms, map[string]string{"caught": "owner reason"})
	if err != nil || len(rs) != 1 || rs[0].State != "Waived" || rs[0].Reason != "owner reason" {
		t.Fatalf("%+v %v", rs, err)
	}
}
func TestReasonNeedsReview(t *testing.T) {
	e, ms := fixture(t)
	ms[0].Wrong = ""
	ms[0].WrongReason = "assertion prints no wrong value"
	rs, err := e.run(ms, nil)
	if err != nil || len(rs) != 1 || rs[0].State != "Caught" || !rs[0].Review {
		t.Fatalf("%+v %v", rs, err)
	}
	var out bytes.Buffer
	if code := report(&out, rs, false, false); code != 0 || !strings.Contains(out.String(), "caught: reviewer attention required") {
		t.Fatalf("%s code=%d", out.String(), code)
	}
}

func TestCheckListsLinuxFiles(t *testing.T) {
	e, _ := fixture(t)
	put(t, e.Root, "host_linux.go", "package controls\nconst Host = \"linux\"\n")
	put(t, e.Root, "host_darwin.go", "package controls\nconst Host = \"darwin\"\n")
	e.X.Env = append(e.X.Env, "GOOS=linux", "GOARCH=amd64")
	allowed, err := e.X.allowed(e.Root, "", e.Commands)
	if err != nil {
		t.Fatal(err)
	}
	if !allowed["host_linux.go"] || allowed["host_darwin.go"] {
		t.Fatalf("linux file list: %v", allowed)
	}
}

type failingOutput struct{}

func (failingOutput) Write(_ []byte) (int, error) { return 0, fmt.Errorf("synthetic write failure") }
func TestOutputFailure(t *testing.T) {
	if got := cli([]string{"--jobs=0"}, failingOutput{}, failingOutput{}); got != 2 {
		t.Fatalf("output failure code=%d", got)
	}
}

func TestBuildOutputsOutsideClone(t *testing.T) {
	e, _ := fixture(t)
	work := filepath.Join(e.Work, "build-control")
	x, err := e.X.withWork(work, 2)
	if err != nil {
		t.Fatal(err)
	}
	j := job{Packages: []string{"./"}}
	if err := x.builds(e.Root, work, j, e.Commands); err != nil {
		t.Fatal(err)
	}
	status, err := e.X.git(e.Root, "status", "--porcelain")
	if err != nil || len(status) != 0 {
		t.Fatalf("build wrote in clone: %s %v", status, err)
	}
	for _, name := range []string{"build_/pql", "build_scripted/pql-relay", "named.test"} {
		if _, err := os.Stat(filepath.Join(work, name)); err != nil {
			t.Fatalf("output %s: %v", name, err)
		}
	}
}

func TestOverlappingMatches(t *testing.T) {
	root := scratch(t)
	put(t, root, "source.txt", "aaa")
	edits := []edit{{File: "source.txt", Find: "aa", Replace: "bb"}}
	if _, err := changedFiles(root, edits, map[string]bool{"source.txt": true}); err == nil || !strings.Contains(err.Error(), "matches 2") {
		t.Fatalf("overlap: %v", err)
	}
	put(t, root, "source.txt", "aba")
	edits[0].Find = "aba"
	out, err := changedFiles(root, edits, map[string]bool{"source.txt": true})
	if err != nil || string(out["source.txt"]) != "bb" {
		t.Fatalf("unique: %q %v", out, err)
	}
}

func TestCachesBeforeHome(t *testing.T) {
	root := scratch(t)
	original := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + testHome(t, filepath.Join(root, "old-home")), "GOENV=off", "GOPATH=" + filepath.Join(root, "custom-gopath"), "GOCACHE=" + filepath.Join(root, "custom-build-cache"), "UV_CACHE_DIR=" + filepath.Join(root, "uv-cache"), "UNTRUSTED_MARKER=fixture"}
	x, err := executorFromEnvironment(10*time.Second, original)
	if err != nil {
		t.Fatal(err)
	}
	child, err := x.withWork(filepath.Join(root, "worker"), 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"GOMODCACHE=" + filepath.Join(root, "custom-gopath/pkg/mod"), "GOCACHE=" + filepath.Join(root, "custom-build-cache"), "UV_CACHE_DIR=" + filepath.Join(root, "uv-cache")} {
		found := false
		for _, entry := range child.Env {
			if entry == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("effective cache missing: %s", want)
		}
	}
	for _, entry := range child.Env {
		if strings.HasPrefix(entry, "GOPATH=") || strings.HasPrefix(entry, "UNTRUSTED_MARKER=") {
			t.Fatalf("original configuration leaked: %s", entry)
		}
	}
}

func TestCheckCLI(t *testing.T) {
	e, _ := fixture(t)
	for _, spec := range []string{"judge", "conformance", "steering"} {
		put(t, e.Root, "docs/specs/"+spec+"/rules.md", "- **X1.** synthetic rule")
		id := spec + "-sample"
		data := fmt.Sprintf(`{"id":%q,"rules":["X1"],"fault":"Value becomes two.","status":"pending"}`, id)
		if spec == "judge" {
			data = `{"id":"judge-sample","rules":["X1"],"fault":"Value becomes two.","status":"runnable","edits":[{"file":"engine.go","find":"var Value = 1","replace":"var Value = 2"}],"test":{"job":"gate","package":"./","name":"TestProbe"},"expect":"wrong value 2","wrong":"2"}`
		}
		put(t, e.Root, "docs/specs/"+spec+"/mistakes/"+id+".json", data)
		put(t, e.Root, "docs/specs/"+spec+"/CHANGES.md", "| Rule | Seeded mistake |\n| --- | --- |\n| X1 | "+id+" |\n")
	}
	put(t, e.Root, "docs/specs/approved.json", `{"approved":[]}`)
	marker := filepath.Join(e.Root, "test-started")
	testSource, err := os.ReadFile(filepath.Join(e.Root, "engine_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	replacement := fmt.Sprintf("func TestProbe(t *testing.T){\nif err:=os.WriteFile(%q,[]byte(\"started\"),0600);err!=nil{t.Fatal(err)}", marker)
	put(t, e.Root, "engine_test.go", strings.Replace(string(testSource), "func TestProbe(t *testing.T){", replacement, 1))
	original, err := os.ReadFile(filepath.Join(e.Root, "engine.go"))
	if err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(e.Root); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(cwd); err != nil {
			t.Error(err)
		}
	}()
	for _, entry := range e.X.Env {
		if strings.HasPrefix(entry, "GOCACHE=") {
			t.Setenv("GOCACHE", strings.TrimPrefix(entry, "GOCACHE="))
		}
	}
	t.Setenv("HOME", testHome(t, filepath.Join(e.Root, "control-home")))
	t.Setenv("GOENV", "off")
	t.Setenv("GOMODCACHE", filepath.Join(e.Root, "module-cache"))
	t.Setenv("UV_CACHE_DIR", filepath.Join(e.Root, "uv-cache"))
	t.Setenv("PATH", toolsWithoutUV(t, scratch(t)))
	for _, row := range []struct {
		Args []string
		Code int
		Last string
	}{
		{[]string{"--check"}, 0, "Result: checked (applies is not caught); caught=0 not_caught=0 not_evaluated=0 pending=2 waived=0 applies=1 total=3 exit=0"},
		{[]string{"--check", "--only=judge-sample"}, 3, "Result: partial; caught=0 not_caught=0 not_evaluated=0 pending=0 waived=0 applies=1 total=1 exit=3"},
	} {
		var out, errOut bytes.Buffer
		code := cli(row.Args, &out, &errOut)
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if code != row.Code || lines[len(lines)-1] != row.Last || !strings.Contains(out.String(), "judge-sample: Applies") {
			t.Fatalf("code=%d output=%s stderr=%s", code, out.String(), errOut.String())
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("check started a test: %v", err)
		}
		after, err := os.ReadFile(filepath.Join(e.Root, "engine.go"))
		if err != nil || !bytes.Equal(original, after) {
			t.Fatalf("check changed source: %v", err)
		}
	}
}
func TestCLIUsageRefusals(t *testing.T) {
	for _, args := range [][]string{{"--unknown"}, {"--jobs=0"}, {"--timeout=0s"}} {
		var out, errOut bytes.Buffer
		if code := cli(args, &out, &errOut); code != 2 || !strings.Contains(out.String(), "\nResult: refused; caught=0 not_caught=0 not_evaluated=0 pending=0 waived=0\n") {
			t.Fatalf("args=%v code=%d output=%s stderr=%s", args, code, out.String(), errOut.String())
		}
	}
}

func TestChangesRuleAssociation(t *testing.T) {
	for _, row := range []struct {
		name, cell, rule string
		want             bool
	}{
		{"unrelated", "X1", "X2", false}, {"group", "X1, X3", "X3", true},
		{"range", "X1 to X3", "X2", true}, {"outside_range", "X1 to X3", "X4", false},
		{"shorthand_range", "X1 to 3", "X2", true}, {"en_dash", "X1–X3", "X2", true},
		{"hyphen", "X1-X3", "X2", true},
		{"suffix_inside_range", "D7 to D8", "D7a", true}, {"suffix_endpoints", "D7a to D7c", "D7b", true}, {"before_suffix_range", "D7b to D8", "D7a", false}, {"cross_family", "X1 to Y3", "X2", false}, {"whole_id", "X11", "X1", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			root := scratch(t)
			for _, spec := range specifications {
				put(t, root, "docs/specs/"+spec+"/CHANGES.md", "| Rule | Seeded mistake |\n| --- | --- |\n| "+row.cell+" | sample |\n")
			}
			err := checkChanges(root, []mistake{{ID: "sample", Rules: []string{row.rule}}})
			if row.want {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || err.Error() != "judge CHANGES.md:3: mistake sample lists no rule from this row" {
				t.Fatalf("wrong refusal: %v", err)
			}
		})
	}
}
func TestBrokenEnginePanicControl(t *testing.T) {
	for _, expected := range []bool{false, true} {
		t.Run(fmt.Sprint(expected), func(t *testing.T) {
			e, ms := fixture(t)
			e.Break[0].Replace = "var Dead = true"
			put(t, e.Root, "engine_test.go", strings.ReplaceAll(readControl(t, filepath.Join(e.Root, "engine_test.go")), `t.Fatal("dead engine output")`, `panic("dead engine output")`))
			if err := e.X.commit(e.Root); err != nil {
				t.Fatal(err)
			}
			if expected {
				ms[0].Expect = "dead engine output"
				ms[0].Wrong = "dead"
			}
			rs, err := e.run(ms, nil)
			want := "Caught"
			if expected {
				want = "Not evaluated"
			}
			if err != nil || len(rs) != 1 || rs[0].State != want || (expected && !strings.Contains(rs[0].Reason, "also prints")) {
				t.Fatalf("results=%+v error=%v", rs, err)
			}
		})
	}
}

func readControl(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestChangesEveryNamedMistakeMatches(t *testing.T) {
	root := scratch(t)
	for _, spec := range specifications {
		put(t, root, "docs/specs/"+spec+"/CHANGES.md", "| Rule | Seeded mistake |\n| --- | --- |\n| X1 | valid, unrelated |\n")
	}
	err := checkChanges(root, []mistake{{ID: "valid", Rules: []string{"X1"}}, {ID: "unrelated", Rules: []string{"X2"}}})
	if err == nil || err.Error() != "judge CHANGES.md:3: mistake unrelated lists no rule from this row" {
		t.Fatalf("unrelated mistake accepted: %v", err)
	}
}
