package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

// QR10: this test checks the clause's behavior.
func TestHelperProvenanceIngestion(t *testing.T) {
	for _, name := range []string{"Good", "Tags", "Modified", "Malformed", "Directory", "Missing"} {
		t.Run(name, func(t *testing.T) {
			root, o, deps := evidenceFixture(t)
			o.Manifest.Roles = append(o.Manifest.Roles, role{Name: "pql", Packages: []string{"cmd/pql"}, TagSets: [][]string{{}}})
			run := deps.Run
			deps.Run = func(a, b, c, d string, env []string, timeout time.Duration) ([]byte, error) {
				var dir string
				for _, e := range env {
					if strings.HasPrefix(e, "PQL_SUITE_PROVENANCE_DIR=") {
						dir = strings.TrimPrefix(e, "PQL_SUITE_PROVENANCE_DIR=")
					}
				}
				info := goodBuildInfo()
				info.Path = "github.com/vinnyp/press-quality-lab/cmd/pql"
				if name == "Tags" {
					info.Settings = append(info.Settings, debug.BuildSetting{Key: "-tags", Value: "unlisted"})
				}
				if name == "Modified" {
					for i := range info.Settings {
						if info.Settings[i].Key == "vcs.modified" {
							info.Settings[i].Value = "true"
						}
					}
				}
				data, err := json.Marshal(info)
				if err != nil {
					t.Fatal(err)
				}
				if name == "Malformed" {
					data = []byte("{")
				}
				if name == "Directory" {
					if err := os.MkdirAll(filepath.Join(dir, "entry"), 0700); err != nil {
						t.Fatal(err)
					}
				} else if name != "Missing" {
					if err := os.WriteFile(filepath.Join(dir, "entry.json"), data, 0600); err != nil {
						t.Fatal(err)
					}
				}
				return run(a, b, c, d, env, timeout)
			}
			out := filepath.Join(root, "out")
			err := runSuite(root, out, 1, nil, o, deps)
			data, logErr := os.ReadFile(filepath.Join(out, "promotion-log.json"))
			_, entryErr := os.Stat(filepath.Join(out, "promotion-entry.jsonl"))
			if name == "Good" {
				if err != nil || logErr != nil || entryErr != nil {
					t.Fatalf("run=%v log=%v entry=%v", err, logErr, entryErr)
				}
				var log evidenceLog
				if err := json.Unmarshal(data, &log); err != nil {
					t.Fatal(err)
				}
				if len(log.Binaries) != 3 || log.Binaries[2].Role != "pql" || !reflect.DeepEqual(log.Tests, []loggedTest{{"confinement-census", "passed", 25, 25}}) {
					t.Fatalf("log=%+v", log)
				}
				return
			}
			wantError := map[string]string{"Tags": "unlisted binary role", "Modified": "suite did not pass", "Malformed": "invalid build information", "Directory": "invalid provenance file", "Missing": "suite did not pass"}[name]
			if err == nil || err.Error() != wantError || !os.IsNotExist(entryErr) {
				t.Fatalf("run=%v entry=%v", err, entryErr)
			}
			if name == "Modified" || name == "Missing" {
				if logErr != nil {
					t.Fatal(logErr)
				}
				var log evidenceLog
				if err := json.Unmarshal(data, &log); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(log.Tests, []loggedTest{{"confinement-census", "not_evaluated", 25, 25}}) {
					t.Fatalf("tests=%+v", log.Tests)
				}
			} else if !os.IsNotExist(logErr) {
				t.Fatalf("log present: %v", logErr)
			}
			for _, test := range o.Tests {
				if test.Result != "not_evaluated" {
					t.Fatalf("test=%+v", test)
				}
			}
		})
	}
}

// QR10: this test checks the clause's behavior.
func TestRunDependencyEnvironment(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	caller := []string{"PATH=/synthetic/bin", "HOME=/synthetic/home", "TMPDIR=/synthetic/tmp", "GOEXPERIMENT=bad", "PLANTED=bad"}
	host := deps.Host
	deps.Host = func(env []string) (hostFacts, error) {
		if !reflect.DeepEqual(env, processEnvironment(caller)) {
			t.Fatalf("host env=%q", env)
		}
		return host(env)
	}
	run := deps.Run
	deps.Run = func(a, b, c, d string, env []string, timeout time.Duration) ([]byte, error) {
		if len(env) != len(processEnvironment(caller))+2 {
			t.Fatalf("env=%q", env)
		}
		want := append(processEnvironment(caller), "PQL_SUITE_SCALE=4", env[len(env)-1])
		if !reflect.DeepEqual(env, want) || !strings.HasPrefix(env[len(env)-1], "PQL_SUITE_PROVENANCE_DIR=") {
			t.Fatalf("env=%q", env)
		}
		if timeout != 1800*time.Second {
			t.Fatalf("timeout=%v", timeout)
		}
		return run(a, b, c, d, env, timeout)
	}
	if err := runSuite(root, filepath.Join(root, "out"), 4, caller, o, deps); err != nil {
		t.Fatal(err)
	}
}

func TestRunExitError(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	run := deps.Run
	deps.Run = func(a, b, c, d string, e []string, timeout time.Duration) ([]byte, error) {
		data, err := run(a, b, c, d, e, timeout)
		if err != nil {
			t.Fatal(err)
		}
		return data, errors.New("synthetic exit")
	}
	out := filepath.Join(root, "out")
	if err := runSuite(root, out, 1, nil, o, deps); err == nil || err.Error() != "suite did not pass" {
		t.Fatalf("accepted exit error: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(out, "promotion-log.json"))
	if err != nil {
		t.Fatal(err)
	}
	var log evidenceLog
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(log.Tests, []loggedTest{{"confinement-census", "failed", 0, 25}}) {
		t.Fatalf("tests=%+v", log.Tests)
	}
	if _, err := os.Stat(filepath.Join(out, "promotion-entry.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("entry=%v", err)
	}
}

// QR9, QR10: this test checks the clause's behavior.
func TestRealTestJSONRoundTrip(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module synthetic.invalid/suite\n\ngo 1.27.4\n")
	// Literal environment oracle is independent of processEnvironment.
	env := []string{"GOTOOLCHAIN=local", "GOENV=off", "GOWORK=off", "GOPROXY=off", "GOFLAGS=-mod=readonly -buildvcs=true", "CGO_ENABLED=0", "UV_OFFLINE=1", "UV_NO_CONFIG=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "PQL_SUITE_SCALE=4", "PQL_SUITE_PROVENANCE_DIR=" + filepath.Join(root, "provenance")}
	for _, key := range []string{"PATH", "HOME", "TMPDIR"} {
		if value, set := os.LookupEnv(key); set {
			env = append(env, key+"="+value)
		}
	}
	sort.Strings(env)
	expected, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "pkg/environment.json", string(expected))
	writeFile(t, root, "pkg/control_test.go", `package pkg
import("testing";"os";"encoding/json";"sort";"reflect")
func TestControl(t *testing.T){data,err:=os.ReadFile("environment.json");if err!=nil{t.Fatal(err)};var want []string;if err:=json.Unmarshal(data,&want);err!=nil{t.Fatal(err)};got:=os.Environ();sort.Strings(got);if !reflect.DeepEqual(got,want){t.Fatalf("environment=%q want=%q",got,want)}}
func TestSkipped(t *testing.T){t.Run("Child",func(t *testing.T){t.Skip("synthetic")})}
`)
	binary := filepath.Join(root, "control.test")
	if err := suitebuild.CompileTest(root, "pkg", "", binary, env); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ name, want string }{{"TestControl", "passed"}, {"TestSkipped", "not_evaluated"}, {"TestMissing", "not_evaluated"}} {
		t.Run(row.name, func(t *testing.T) {
			data, err := suitebuild.TestJSON(root, binary, "pkg", row.name, env)
			if err != nil {
				t.Fatalf("run=%v events=%s", err, data)
			}
			got, err := readRun(bytes.NewReader(data), row.name, nil)
			if err != nil || got != row.want {
				t.Fatalf("result=%s err=%v events=%s", got, err, data)
			}
		})
	}
}

// QR11: this test checks the clause's behavior.
func TestUnknownCannotPromote(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	out := filepath.Join(root, "out")
	log := evidenceLog{LogVersion: "1", SpecVersion: kitpath.CertifiedVersion, Host: hostFacts{"X-test.1", "TEST1", "arm64"}, Commit: o.TestedCommit, Manifest: o.ManifestSHA256, Subject: o.SubjectSHA256, Computation: o.ComputationSHA256, Requirements: strings.Repeat("e", 64), Scale: 1, TreeClean: true, Unknown: []unknownEntry{{"socket-option-get", "subject"}}, Tests: []loggedTest{{"confinement-census", "passed", 25, 25}}, Binaries: []binaryProvenance{}}
	p, err := provenance(goodBuildInfo(), runnerRole)
	if err != nil {
		t.Fatal(err)
	}
	log.Binaries = append(log.Binaries, p)
	o.Tests[0] = testResult{"confinement-census", "passed", 25}
	if err := publishEvidence(root, out, &log, o, deps.Now()); err == nil || err.Error() != "suite did not pass" {
		t.Fatal("unknown promoted")
	}
	if _, err := os.Stat(filepath.Join(out, "promotion-log.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "promotion-entry.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("entry=%v", err)
	}
}

// QR11: this test checks the clause's behavior.
func TestMissingCensus(t *testing.T) {
	controlRoot, control, controlDeps := evidenceFixture(t)
	if err := runSuite(controlRoot, filepath.Join(controlRoot, "confinement-census"), 1, nil, control, controlDeps); err != nil {
		t.Fatal("positive control", err)
	}
	for _, name := range []string{"Missing", "OtherPackage"} {
		t.Run(name, func(t *testing.T) {
			root, o, deps := evidenceFixture(t)
			o.Manifest.Tests[0].ID = "other"
			o.Tests[0].ID = "other"
			if name == "Missing" {
				o.Manifest.Tests[0].Test = "TestOther"
			} else {
				o.Manifest.Tests[0].Package = "other"
			}
			deps.Run = func(_, _, _, test string, _ []string, _ time.Duration) ([]byte, error) {
				return []byte("{\"Action\":\"run\",\"Test\":\"" + test + "\"}\n{\"Action\":\"pass\",\"Test\":\"" + test + "\"}\n"), nil
			}
			out := filepath.Join(root, "out")
			if err := runSuite(root, out, 1, nil, o, deps); err == nil || err.Error() != "suite did not pass" {
				t.Fatalf("missing census accepted: %v", err)
			}
			data, err := os.ReadFile(filepath.Join(out, "promotion-log.json"))
			if err != nil {
				t.Fatal(err)
			}
			var log evidenceLog
			if err := json.Unmarshal(data, &log); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(log.Tests, []loggedTest{{"other", "not_evaluated", 25, 25}}) {
				t.Fatalf("tests=%+v", log.Tests)
			}
			if _, err := os.Stat(filepath.Join(out, "promotion-entry.jsonl")); !os.IsNotExist(err) {
				t.Fatalf("entry=%v", err)
			}
		})
	}
}

// QR9: this test checks the clause's behavior.
func TestTimeoutRefusals(t *testing.T) {
	controlRoot, control, controlDeps := evidenceFixture(t)
	if err := runSuite(controlRoot, filepath.Join(controlRoot, "confinement-census"), 1, nil, control, controlDeps); err != nil {
		t.Fatal("positive control", err)
	}
	for _, name := range []string{"Missing", "Zero", "Scaled"} {
		t.Run(name, func(t *testing.T) {
			root, o, deps := evidenceFixture(t)
			switch name {
			case "Missing":
				o.Manifest.Budgets = nil
			case "Zero":
				o.Manifest.Budgets[0].Seconds = "0"
			case "Scaled":
				o.Manifest.Budgets[0].Kind = "scaled"
			}
			deps.Build = func(string, string, string, string, []string) error {
				t.Fatal("built after invalid timeout")
				return nil
			}
			out := filepath.Join(root, "out")
			err := runSuite(root, out, 1, nil, o, deps)
			want := "missing fixed test run timeout"
			if name == "Zero" {
				want = "invalid test run timeout"
			}
			if err == nil || err.Error() != want {
				t.Fatalf("got=%v want=%s", err, want)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("published output: %v", err)
			}
			if o.Tests[0].Result != "not_evaluated" {
				t.Fatalf("tests=%+v", o.Tests)
			}
		})
	}
}

// QH32, QR9: this test checks the clause's behavior.
func TestCensusManifestPair(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	o.Manifest.Tests[0].Test = "TestSyntheticCensus"
	o.Manifest.Tests = append(o.Manifest.Tests, suiteTest{ID: "other", Package: "other", Test: "TestSyntheticCensus", Role: "test", Runs: 25})
	o.Tests = append(o.Tests, testResult{ID: "other"})
	deps.Run = func(_, _, pkg, test string, _ []string, _ time.Duration) ([]byte, error) {
		events := []map[string]string{{"Action": "run", "Test": test}}
		if pkg == "other" {
			events = append(events, map[string]string{"Action": "output", "Test": test, "Output": "pql-census-unknown: computation socket-option-get\n"})
		}
		events = append(events, map[string]string{"Action": "pass", "Test": test})
		var data []byte
		for _, event := range events {
			line, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, append(line, '\n')...)
		}
		return data, nil
	}
	out := filepath.Join(root, "out")
	if err := runSuite(root, out, 1, nil, o, deps); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "promotion-log.json"))
	if err != nil {
		t.Fatal(err)
	}
	var log evidenceLog
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	if len(log.Unknown) != 0 || !reflect.DeepEqual(log.Tests, []loggedTest{{"confinement-census", "passed", 25, 25}, {"other", "passed", 25, 25}}) {
		t.Fatalf("log=%+v", log)
	}
	if _, err := os.Stat(filepath.Join(out, "promotion-entry.jsonl")); err != nil {
		t.Fatal(err)
	}
}

func TestPromotionEntryAcceptedByChecker(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	out := filepath.Join(root, "out")
	if err := runSuite(root, out, 1, nil, o, deps); err != nil {
		t.Fatal(err)
	}
	checker, err := filepath.Abs("../../scripts/check-promotion.py")
	if err != nil {
		t.Fatal(err)
	}
	schema, err := filepath.Abs(filepath.Join("../..", kitpath.Certified, "schema/named-list.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	entry, err := os.ReadFile(filepath.Join(out, "promotion-entry.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	script := `import importlib.util, pathlib, sys
spec = importlib.util.spec_from_file_location("promotion", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
schema = m.load(pathlib.Path(sys.argv[2]).read_bytes())
m.check_keywords(schema)
entries, active = m.parse_list(b'{"format_version":"1"}\n' + sys.stdin.buffer.read(), schema)
assert len(entries) == 1 and len(active) == 1
print("accepted one promotion")
`
	for _, mutant := range []bool{false, true} {
		data := entry
		if mutant {
			data = bytes.ReplaceAll(entry, []byte(`"spec_version":"`+kitpath.CertifiedVersion+`"`), []byte(`"spec_version":"wrong"`))
			if bytes.Equal(data, entry) {
				t.Fatal("mutation did not apply")
			}
		}
		command := exec.Command("python3", "-I", "-B", "-c", script, checker, schema)
		command.Stdin = bytes.NewReader(data)
		output, err := command.CombinedOutput()
		if mutant {
			if err == nil {
				t.Fatal("checker accepted invalid entry")
			}
		} else if err != nil || string(output) != "accepted one promotion\n" {
			t.Fatalf("checker: %v %s", err, output)
		}
	}
}
