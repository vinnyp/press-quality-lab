package collectionkit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

var offlineForms15 = []string{
	"preview_held", "preview_only", "preview_then_dials", "preview_repeats",
	"preview_exits_two", "preview_deletes", "preview_ignores_flag",
	"preview_touches_store", "preview_removes_other_file",
	"input_needed", "input_echoed", "input_stored", "input_ignored",
	"input_closed", "input_part_read", "input_waits", "resolves_home",
}

const inputText15 = "{\"request\":\"synthetic-list\"}\n"
const previewText15 = "would delete gear\n"
const deletedStore15 = "{\"widgets\":[\n{\"name\":\"spring\",\"tag\":\"metal\"},\n{\"name\":\"valve\",\"tag\":\"brass\"}\n]}\n"

func TestOfflineForms15(t *testing.T) {
	run := kitRunner(t, len(offlineForms15))
	for _, tag := range offlineForms15 {
		run(tag, func(t *testing.T) {
			// Missing sources are a fixture failure, rather than an accidental default build.
			if _, err := os.Stat("../../testdata/offline-subject/form_" + tag + ".go"); err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(t.TempDir(), "widgets")
			if tag == "preview_then_dials" {
				extra := filepath.Join(t.TempDir(), "dial.go")
				const source = `package main
import ("net"; "time"; "os")
var syntheticDialInstalled = func() bool {
 previewDial15 = func(network,address string,timeout time.Duration) (net.Conn,error) {
  if network!="tcp4" || address!="127.0.0.1:9" || timeout!=time.Second { panic("wrong synthetic dial") }
  _,_ = os.Stderr.WriteString("synthetic dial refused\n")
  return nil,net.InvalidAddrError("synthetic dial refused")
 }
 return true
}()
`
				if err := os.WriteFile(extra, []byte(source), 0600); err != nil {
					t.Fatal(err)
				}
				suitebuild.BuildWithFile(t, "testdata/offline-subject", "form_"+tag, binary, extra)
			} else {
				kitBuildSubject(t, "testdata/offline-subject", "form_"+tag, binary)
			}
			form := strings.ReplaceAll(tag, "_", "-")
			fresh := func() string {
				home := t.TempDir()
				seedForm := form
				if form == "resolves-home" {
					seedForm = "known-good"
				}
				subjectCopy(t, "../../"+kitpath.Current+"/subjects/"+seedForm+"/seed", home)
				return home
			}
			// A help request must finish with its input pipe still open and empty.
			for _, command := range []string{"list", "remove"} {
				home := fresh()
				reader, writer, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
				cmd := exec.CommandContext(ctx, binary, command, "--help")
				cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
				cmd.Stdin = reader
				output, err := cmd.CombinedOutput()
				cancel()
				if err := writer.Close(); err != nil {
					t.Error(err)
				}
				if err := reader.Close(); err != nil {
					t.Error(err)
				}
				if err != nil || string(output) != "Usage:\n  widgets "+command+"\n\nFlags:\n  -h, --help   help for "+command+"\n" {
					t.Fatalf("help: %q %v", output, err)
				}
			}
			if tag == "resolves_home" {
				for _, row := range []struct {
					args []string
					out  string
				}{
					{[]string{"list"}, "gear\nspring\nvalve\n"},
					{[]string{"list", "--json", "--limit", "1", "--tag", "metal"}, "{\"source\":\"local\",\"truncated\":true,\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"}]}\n"},
					{[]string{"count"}, "{\"count\":3}\n"},
				} {
					runRefusal14(t, binary, fresh(), row.args, nil, refusalResult14{out: row.out})
				}
				return
			}
			if strings.HasPrefix(tag, "preview_") {
				for _, role := range []string{"unconfirmed", "flag", "confirmed"} {
					kitRun(t, role, func(t *testing.T) {
						home := fresh()
						before := refusalFiles14(t, home)
						args := []string{"remove", "gear"}
						want := refusalResult14{out: previewText15}
						if role == "flag" {
							args = []string{"remove", refusalFlag14, "gear"}
							want = refusalResult14{code: 2, diagnostic: "widgets: unknown flag: " + refusalFlag14 + "\n"}
						}
						if role == "flag" && tag == "preview_ignores_flag" {
							want = refusalResult14{out: previewText15}
						}
						if role == "confirmed" {
							args = append(args, "--yes")
							want = refusalResult14{out: removedText14}
							switch tag {
							case "preview_only":
								want.out = "nothing removed\n"
							case "preview_repeats":
								want.out += previewText15
							case "preview_then_dials":
								want = refusalResult14{code: 4, diagnostic: "synthetic dial refused\n"}
							}
						}
						if role == "unconfirmed" && tag == "preview_exits_two" {
							want.code = 2
						}
						runRefusal14(t, binary, home, args, nil, want)
						expected := make(map[string]string)
						for path, data := range before {
							expected[path] = data
						}
						if role == "confirmed" && tag != "preview_only" && tag != "preview_then_dials" {
							if tag == "preview_removes_other_file" {
								delete(expected, "other.txt")
							} else {
								expected["data.json"] = deletedStore15
							}
						}
						if role == "unconfirmed" {
							switch tag {
							case "preview_deletes":
								expected["data.json"] = deletedStore15
							case "preview_touches_store", "preview_removes_other_file":
								expected["data.json"] += "\n"
							}
						}
						if got := refusalFiles14(t, home); !reflect.DeepEqual(got, expected) {
							t.Fatalf("home=%v want=%v", got, expected)
						}
						readWant := "gear\nspring\nvalve\n"
						if expected["data.json"] == deletedStore15 {
							readWant = "spring\nvalve\n"
						}
						runRefusal14(t, binary, home, []string{"list"}, nil, refusalResult14{out: readWant})
					})
				}
			} else {
				for _, input := range []string{inputText15, ""} {
					home := fresh()
					before := read(t, filepath.Join(home, "data.json"))
					ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
					cmd := exec.CommandContext(ctx, binary, "list")
					cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
					cmd.Stdin = strings.NewReader(input)
					var out, diagnostic bytes.Buffer
					cmd.Stdout = &out
					cmd.Stderr = &diagnostic
					err := cmd.Run()
					cancel()
					code := 0
					if err != nil {
						if exit, ok := err.(*exec.ExitError); ok {
							code = exit.ExitCode()
						} else {
							t.Fatal(err)
						}
					}
					want, wantErr, wantCode := "gear\nspring\nvalve\n", "", 0
					if input == "" && tag != "input_ignored" && tag != "input_closed" {
						want = ""
						wantErr = "widgets: list needs JSON input\n"
						wantCode = 2
					}
					if input != "" && tag == "input_echoed" {
						want += "{\"request\":\"synthetic-list\"}\n"
					}
					if code != wantCode || out.String() != want || diagnostic.String() != wantErr {
						t.Fatalf("input=%q exit=%d stdout=%q stderr=%q", input, code, out.String(), diagnostic.String())
					}
					if !bytes.Equal(before, read(t, filepath.Join(home, "data.json"))) {
						t.Fatal("input changed store")
					}
					data, err := os.ReadFile(filepath.Join(home, "input.txt"))
					if tag == "input_stored" && input != "" {
						if err != nil || string(data) != input {
							t.Fatalf("stored input=%q %v", data, err)
						}
					} else if !os.IsNotExist(err) {
						t.Fatalf("unexpected stored input=%q %v", data, err)
					}
				}
			}
		})
	}
}

func TestOfflineFormPlans15(t *testing.T) {
	forms := slices.DeleteFunc(slices.Clone(offlineForms15), func(tag string) bool { return tag == "resolves_home" })
	run := kitRunner(t, len(forms))
	for _, tag := range forms {
		run(tag, func(t *testing.T) {
			form := strings.ReplaceAll(tag, "_", "-")
			root := "../../" + kitpath.Current + "/subjects/" + form
			if form == "resolves-home" {
				root = "../../" + kitpath.Current + "/subjects/known-good"
			}
			cases, err := formtest.CaseFiles(".")
			if err != nil {
				t.Fatal(err)
			}
			subjectPath := ""
			for _, path := range cases {
				var c struct {
					Input struct {
						Form        string
						SubjectFile string `json:"subject_file"`
					}
				}
				decode(t, read(t, path), &c)
				if c.Input.Form == form {
					subjectPath = filepath.Join(filepath.Dir(path), c.Input.SubjectFile)
					break
				}
			}
			if subjectPath == "" {
				t.Fatal("form has no current case", form)
			}
			s, refusal := subject.Parse(read(t, subjectPath))
			if refusal != nil {
				t.Fatal(refusal)
			}
			if s["subject_file_version"] != "1.5" {
				t.Fatal("subject version")
			}
			var seed []plan.Entry
			errWalk := filepath.WalkDir(filepath.Join(root, "seed"), func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if path == filepath.Join(root, "seed") {
					return nil
				}
				rel, err := filepath.Rel(filepath.Join(root, "seed"), path)
				if err != nil {
					return err
				}
				entry := plan.Entry{Path: filepath.ToSlash(rel), Directory: d.IsDir()}
				if !d.IsDir() {
					entry.Data = read(t, path)
				}
				seed = append(seed, entry)
				return nil
			})
			if errWalk != nil {
				t.Fatal(errWalk)
			}
			p, buildErr := plan.Build(plan.Input{Subject: s, Seed: seed, Scopes: []rulebook.Scope{rulebook.ConformanceScope, rulebook.DestructiveScope}})
			if buildErr != nil {
				t.Fatal(buildErr)
			}
			var facts struct {
				Form        string
				Violating   bool
				Invocations []struct {
					Key          map[string]any
					Budget       int  `json:"budget_seconds"`
					StoreControl bool `json:"store_control"`
					Planted      bool
				}
			}
			decode(t, read(t, "../../testdata/offline-subject/plans/"+form+".json"), &facts)
			if facts.Form != form {
				t.Fatal("form facts")
			}
			actual := map[string]bool{}
			keyText := func(key any) string {
				b, err := json.Marshal(key)
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			for _, ch := range p.Checks {
				for _, key := range ch.Keys {
					actual[keyText(key)] = true
				}
			}
			for _, words := range [][]string{{"--help"}, {"account", "--help"}, {"add", "--help"}, {"count", "--help"}, {"list", "--help"}, {"remove", "--help"}} {
				actual[keyText(map[string]any{"words": words, "offline_args": []string{}, "env": []string{}, "runbook": nil, "step": nil, "computation": nil, "home": "empty"})] = true
			}
			// A row the default subject does not plan must be planned, with its
			// budget, by the subject file of one of this form's own 1.5 cases.
			caseBudgets := caseKeyBudgets15(t, form, seed)
			var recording struct {
				Invocations []struct{ Key map[string]any }
			}
			decode(t, read(t, "../../"+kitpath.Current+"/recordings/"+form+".json"), &recording)
			recorded := map[string]bool{}
			for _, invocation := range recording.Invocations {
				key := keyText(invocation.Key)
				if recorded[key] {
					t.Fatal("duplicate recorded key", key)
				}
				recorded[key] = true
			}
			expected := map[string]bool{}
			for _, row := range facts.Invocations {
				key := keyText(row.Key)
				// QT5 records calls current cases use. The older static plan
				// also describes calls that no current case starts.
				if !recorded[key] {
					continue
				}
				if expected[key] {
					t.Fatal("duplicate key", key)
				}
				expected[key] = true
				words, wordsOK := row.Key["words"].([]any)
				if !wordsOK {
					t.Fatalf("expected []any, got %T", row.Key["words"])
				}
				discovery := row.Key["home"] == "empty"
				budget := 30
				if discovery || len(words) == 0 || words[0] == refusalFlag14 || words[0] == strings.Repeat("a", 4096) {
					budget = 10
				}
				control := false
				if refusal, ok := row.Key["refusal"].(map[string]any); ok {
					control = refusal["role"] == "unconfirmed" || refusal["role"] == "confirmed"
				} else if row.Key["home"] == "seed" {
					control = len(words) == 0 || (len(words) == 1 && (words[0] == "account" || words[0] == "count" || words[0] == "list"))
				}
				if row.Budget != budget || row.StoreControl != control || row.Planted != (row.Key["home"] == "planted") {
					t.Fatalf("recording facts differ for %s: budget=%d control=%v planted=%v", key, row.Budget, row.StoreControl, row.Planted)
				}
				if !actual[key] {
					if budgets, ok := caseBudgets[key]; ok && (budgets[row.Budget] || budgets[0]) {
						continue
					}
					t.Fatalf("row is no key, with its budget, of any case's subject file: %s budget=%d", key, row.Budget)
				}
				wantsInput := strings.HasPrefix(tag, "input_") && !discovery && len(words) > 0 && words[0] == "list"
				digest, present := row.Key["stdin"]
				if wantsInput != present || (present && digest != "84c25d07ab451a0984299e914835708cfcd88808bf040f782c712d505f4d8f9a") {
					t.Fatal("stdin key", key)
				}
			}
			for key := range recorded {
				if !expected[key] {
					t.Errorf("recorded key has no independent plan facts: %s", key)
				}
			}
			for key := range expected {
				if !actual[key] && caseBudgets[key] == nil {
					t.Errorf("specification plan key absent from engine: %s", key)
				}
			}
			for key := range actual {
				if !expected[key] {
					t.Errorf("engine key absent from specification plan: %s", key)
				}
			}
		})
	}
}

// caseKeyBudgets15 maps each key that a 1.5 case of the form plans from its own
// subject file (case-893 to case-964, offline) to the budgets the plan gives it.
// A budget of 0 means the plan states none, as the planted-secret check's.
func caseKeyBudgets15(t *testing.T, form string, seed []plan.Entry) map[string]map[int]bool {
	t.Helper()
	files, err := filepath.Glob("../../" + kitpath.Current + "/cases/case-*/case.json")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[int]bool{}
	for _, file := range files {
		var c struct {
			Input struct {
				Form        string `json:"form"`
				Mode        string `json:"mode"`
				SubjectFile string `json:"subject_file"`
			} `json:"input"`
		}
		decode(t, read(t, file), &c)
		var number int
		if _, err := fmt.Sscanf(filepath.Base(filepath.Dir(file)), "case-%d", &number); err != nil || number < 893 || number > 964 {
			continue
		}
		if c.Input.Form != form || c.Input.Mode != "offline" {
			continue
		}
		s, parseErr := subject.Parse(read(t, filepath.Join(filepath.Dir(file), c.Input.SubjectFile)))
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		p, buildErr := plan.Build(plan.Input{Subject: s, Seed: seed, Scopes: []rulebook.Scope{rulebook.ConformanceScope, rulebook.DestructiveScope}})
		if buildErr != nil {
			t.Fatal(buildErr)
		}
		for _, ch := range p.Checks {
			for _, key := range ch.Keys {
				budget := ch.Preimage["budget_seconds"]
				if refusal, ok := key["refusal"].(plan.Object); ok {
					role, ok := refusal["role"].(string)
					if !ok {
						t.Fatalf("expected refusal role string, got %T", refusal["role"])
					}
					if strings.HasPrefix(role, "read_") {
						parameters, parametersOK := ch.Preimage["parameters"].(plan.Object)
						if !parametersOK {
							t.Fatalf("expected plan.Object, got %T", ch.Preimage["parameters"])
						}
						readBack, readBackOK := parameters["read_back"].(plan.Object)
						if !readBackOK {
							t.Fatalf("expected plan.Object, got %T", parameters["read_back"])
						}
						budget = readBack["budget_seconds"]
					}
				}
				seconds := 0
				if budget != nil {
					if seconds, err = strconv.Atoi(fmt.Sprint(budget)); err != nil {
						t.Fatal(err)
					}
				}
				text, err := json.Marshal(key)
				if err != nil {
					t.Fatal(err)
				}
				if out[string(text)] == nil {
					out[string(text)] = map[int]bool{}
				}
				out[string(text)][seconds] = true
			}
		}
	}
	return out
}

// Compile the reader witnesses with no form initializer, so they can inspect
// consumption directly without weakening the executable forms' startup.
func TestOfflineFormInputProtocol15(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "input.test")
	if err := suitebuild.CompileTest(root, "testdata/offline-subject", "offline_form_test", binary, nil); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-test.run", "^(TestInput|TestResolve)", "-test.timeout", "35s")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("input witnesses: %v\n%s", err, output)
	}
}
