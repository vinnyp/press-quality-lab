package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

func evidenceFixture(t *testing.T) (string, *outcome, runDependencies) {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"promotion-log.schema.json", "named-list.schema.json"} {
		data, err := os.ReadFile(filepath.Join("../..", kitpath.Certified, "schema", name))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, root, kitpath.Certified+"/schema/"+name, string(data))
	}
	writeFile(t, root, ".go-version", "1.27.4\n")
	writeFile(t, root, "scripts/suite-requirements.txt", "synthetic requirements\n")
	writeFile(t, root, kitpath.Certified+"/census/catalog.json", `{"catalog_version":"1","source":"synthetic","entries":[{"operation":"socket-option-get","subject":{"named_by_profile":false,"accepted":"refused"},"computation":{"named_by_profile":false,"accepted":"refused"}}]}`)
	o := &outcome{Manifest: manifest{Budgets: []budget{{Name: "test_run_timeout", Kind: "fixed", Seconds: "1800"}}, Roles: []role{{Name: runnerRole, Packages: []string{"cmd/pql-suite"}, TagSets: [][]string{{}}}, {Name: "test", Packages: []string{"internal/confine"}, TagSets: [][]string{{"macos_evidence"}}}}, Tests: []suiteTest{{ID: "confinement-census", Package: "internal/confine", Test: "TestConfinementCensus", Role: "test", Runs: 25}}}, Tests: []testResult{{ID: "confinement-census", Result: "not_evaluated"}}, TestedCommit: strings.Repeat("a", 40), ManifestSHA256: strings.Repeat("b", 64), SubjectSHA256: strings.Repeat("c", 64), ComputationSHA256: strings.Repeat("d", 64), TreeClean: true}
	deps := runDependencies{
		Host: func([]string) (hostFacts, error) { return hostFacts{"X-test.1", "TEST1", "arm64"}, nil },
		Self: func() (*debug.BuildInfo, bool) {
			info := goodBuildInfo()
			info.Path = "github.com/vinnyp/press-quality-lab/cmd/pql-suite"
			return info, true
		},
		Info: func(string) (*debug.BuildInfo, error) {
			info := goodBuildInfo()
			info.Path = "github.com/vinnyp/press-quality-lab/internal/confine.test"
			info.Settings = append(info.Settings, debug.BuildSetting{Key: "-tags", Value: "macos_evidence"})
			return info, nil
		},
		Build: func(string, string, string, string, []string) error { return nil },
		Run: func(string, string, string, string, []string, time.Duration) ([]byte, error) {
			return []byte("{\"Action\":\"run\",\"Test\":\"TestConfinementCensus\"}\n{\"Action\":\"pass\",\"Test\":\"TestConfinementCensus\"}\n"), nil
		},
		Now: func() time.Time { return time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC) },
	}
	return root, o, deps
}

// QR7, QR10, QR11: this test checks the clause's behavior.
func TestSuiteEvidence(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	builds, runs := 0, 0
	deps.Build = func(_, pkg, tags, _ string, env []string) error {
		builds++
		if pkg != "internal/confine" || tags != "macos_evidence" {
			t.Fatalf("package=%q tags=%q", pkg, tags)
		}
		for _, v := range env {
			if strings.HasPrefix(v, "PLANTED=") || strings.HasPrefix(v, "GOEXPERIMENT=") {
				t.Fatal("environment leak")
			}
		}
		if !contains(env, "PQL_SUITE_SCALE=4") {
			t.Fatal("missing scale")
		}
		return nil
	}
	run := deps.Run
	deps.Run = func(root, binary, pkg, test string, env []string, timeout time.Duration) ([]byte, error) {
		runs++
		return run(root, binary, pkg, test, env, timeout)
	}
	out := filepath.Join(root, "evidence")
	planted := []string{"HOME=/synthetic/privatehome", "PATH=/synthetic/bin", "PLANTED=privateuserprivatehost", "GOEXPERIMENT=privateuserprivatehost"}
	if err := runSuite(root, out, 4, planted, o, deps); err != nil {
		t.Fatal(err)
	}
	if builds != 1 || runs != 25 {
		t.Fatalf("builds=%d runs=%d", builds, runs)
	}
	data, err := os.ReadFile(filepath.Join(out, "promotion-log.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 1<<20 {
		t.Fatal("oversized log")
	}
	var log map[string]any
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	if log["spec_version"] != kitpath.CertifiedVersion {
		t.Fatalf("log version: %v", log["spec_version"])
	}
	for _, field := range []string{"host", "binaries", "tests", "budget_scale"} {
		if _, ok := log[field]; !ok {
			t.Fatal("missing field", field)
		}
	}
	for _, secret := range []string{"privatehome", "privateuser", "privatehost", "/synthetic/bin"} {
		if strings.Contains(string(data), secret) {
			t.Fatal("environment value in log")
		}
	}
	schema, err := os.ReadFile(filepath.Join(root, kitpath.Certified, "schema/promotion-log.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateDocument(schema, data); err != nil {
		t.Fatal(err)
	}
	entryData, err := os.ReadFile(filepath.Join(out, "promotion-entry.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var entry map[string]string
	if err := json.Unmarshal(entryData, &entry); err != nil {
		t.Fatal(err)
	}
	if entry["spec_version"] != kitpath.CertifiedVersion {
		t.Fatalf("entry version: %v", entry["spec_version"])
	}
	if entry["evidence_sha256"] != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatal("wrong evidence digest")
	}
	if entry["release"] != "X-test.1" || entry["build"] != "TEST1" || entry["arch"] != "arm64" {
		t.Fatalf("%v", entry)
	}
}
func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// QR11: this test checks the clause's behavior.
func TestEvidenceRefusals(t *testing.T) {
	root, control, deps := evidenceFixture(t)
	if err := runSuite(root, filepath.Join(root, "confinement-census"), 1, nil, control, deps); err != nil {
		t.Fatal("positive control", err)
	}
	for _, name := range []string{"Failed", "NotEvaluated", "InvalidTag", "Oversized", "InvalidHost", "UnlistedRunner"} {
		t.Run(name, func(t *testing.T) {
			root, o, deps := evidenceFixture(t)
			if name == "Failed" || name == "NotEvaluated" {
				n := 0
				deps.Run = func(string, string, string, string, []string, time.Duration) ([]byte, error) {
					n++
					action := "pass"
					if n == 25 {
						action = "fail"
						if name == "NotEvaluated" {
							action = "skip"
						}
					}
					return []byte("{\"Action\":\"run\",\"Test\":\"TestConfinementCensus\"}\n{\"Action\":\"" + action + "\",\"Test\":\"TestConfinementCensus\"}\n"), nil
				}
			}
			if name == "UnlistedRunner" {
				o.Manifest.Roles = o.Manifest.Roles[1:]
			}
			if name == "InvalidTag" {
				deps.Info = func(string) (*debug.BuildInfo, error) {
					info := goodBuildInfo()
					info.Settings = append(info.Settings, debug.BuildSetting{Key: "-tags", Value: "bad-tag"})
					return info, nil
				}
			}
			if name == "InvalidHost" {
				deps.Host = func([]string) (hostFacts, error) { return hostFacts{"invalid\n", "TEST1", "arm64"}, nil }
			}
			if name == "Oversized" {
				tests := make([]suiteTest, 4095)
				results := make([]testResult, 4095)
				for i := range tests {
					id := fmt.Sprintf("%0190d", i)
					tests[i] = suiteTest{ID: id, Package: fmt.Sprintf("pkg/%d", i), Test: "TestConfinementCensus", Role: "test", Runs: 25}
					results[i] = testResult{ID: id, Result: "not_evaluated"}
				}
				o.Manifest.Tests = tests
				o.Tests = results
			}
			out := filepath.Join(root, "evidence")
			if err := runSuite(root, out, 1, nil, o, deps); err == nil {
				t.Error("refused run succeeded")
			}
			if _, err := os.Stat(filepath.Join(out, "promotion-entry.jsonl")); !os.IsNotExist(err) {
				t.Fatalf("entry present: %v", err)
			}
			if name == "InvalidTag" || name == "Oversized" || name == "InvalidHost" || name == "UnlistedRunner" {
				if _, err := os.Stat(filepath.Join(out, "promotion-log.json")); !os.IsNotExist(err) {
					t.Fatalf("log present: %v", err)
				}
				for _, test := range o.Tests {
					if test.Result != "not_evaluated" {
						t.Fatalf("%+v", test)
					}
				}
			} else {
				data, err := os.ReadFile(filepath.Join(out, "promotion-log.json"))
				if err != nil {
					t.Fatal(err)
				}
				var log evidenceLog
				if err := json.Unmarshal(data, &log); err != nil {
					t.Fatal(err)
				}
				want := "failed"
				if name == "NotEvaluated" {
					want = "not_evaluated"
				}
				if !reflect.DeepEqual(log.Tests, []loggedTest{{"confinement-census", want, 24, 25}}) {
					t.Fatalf("%+v", log.Tests)
				}
			}
		})
	}
}

func TestPackageBuiltOnce(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	o.Manifest.Tests = append(o.Manifest.Tests, suiteTest{ID: "second", Package: "internal/confine", Test: "TestConfinementCensus", Role: "test", Runs: 25})
	o.Tests = append(o.Tests, testResult{ID: "second"})
	builds, runs := 0, 0
	deps.Build = func(string, string, string, string, []string) error { builds++; return nil }
	base := deps.Run
	deps.Run = func(a, b, c, d string, e []string, timeout time.Duration) ([]byte, error) {
		runs++
		return base(a, b, c, d, e, timeout)
	}
	if err := runSuite(root, filepath.Join(root, "out"), 1, nil, o, deps); err != nil {
		t.Fatal(err)
	}
	data, readErr := os.ReadFile(filepath.Join(root, "out/promotion-log.json"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	var log evidenceLog
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(log.Tests, []loggedTest{{"confinement-census", "passed", 25, 25}, {"second", "passed", 25, 25}}) {
		t.Fatalf("test order=%+v", log.Tests)
	}
	if builds != 1 || runs != 50 {
		t.Fatalf("builds=%d runs=%d", builds, runs)
	}
}

// QH31, QR11: this test checks the clause's behavior.
func TestCensusUnknownEvidence(t *testing.T) {
	for _, name := range []string{"Known", "Unlisted", "OtherTest", "OtherPackage", "Renamed"} {
		t.Run(name, func(t *testing.T) {
			root, o, deps := evidenceFixture(t)
			test := "TestConfinementCensus"
			if name == "OtherTest" {
				test = "TestOther"
			}
			if name == "Renamed" {
				test = "TestSyntheticCensus"
			}
			o.Manifest.Tests[0].Test = test
			if name == "OtherPackage" {
				o.Manifest.Tests[0].Package = "other"
			}
			if name == "OtherPackage" || name == "OtherTest" {
				o.Manifest.Tests[0].ID = "other"
				o.Tests[0].ID = "other"
			}
			operation := "socket-option-get"
			if name == "Unlisted" {
				operation = "unlisted"
			}
			deps.Run = func(string, string, string, string, []string, time.Duration) ([]byte, error) {
				events := []map[string]string{{"Action": "run", "Test": test}, {"Action": "output", "Test": test, "Output": "pql-census-unknown: computation " + operation + "\n"}, {"Action": "fail", "Test": test}}
				var data []byte
				for _, event := range events {
					b, err := json.Marshal(event)
					if err != nil {
						t.Fatal(err)
					}
					data = append(data, append(b, '\n')...)
				}
				return data, nil
			}
			out := filepath.Join(root, "out")
			if err := runSuite(root, out, 1, nil, o, deps); err == nil {
				t.Fatal("failed census accepted")
			}
			data, err := os.ReadFile(filepath.Join(out, "promotion-log.json"))
			if name == "Unlisted" {
				if !os.IsNotExist(err) {
					t.Fatalf("unexpected log: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var log evidenceLog
			if err := json.Unmarshal(data, &log); err != nil {
				t.Fatal(err)
			}
			want := []unknownEntry{}
			if name == "Known" || name == "Renamed" {
				want = append(want, unknownEntry{"socket-option-get", "computation"})
			}
			if !reflect.DeepEqual(log.Unknown, want) {
				t.Fatalf("%+v", log.Unknown)
			}
		})
	}
}

// QR10, QR11: this test checks the clause's behavior.
func TestProvenanceMismatchKeepsCounts(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	deps.Self = func() (*debug.BuildInfo, bool) {
		info := goodBuildInfo()
		info.Path = "github.com/vinnyp/press-quality-lab/cmd/pql-suite"
		info.GoVersion = "go1.27.3"
		return info, true
	}
	out := filepath.Join(root, "out")
	if err := runSuite(root, out, 1, nil, o, deps); err == nil {
		t.Error("provenance mismatch accepted")
	}
	data, err := os.ReadFile(filepath.Join(out, "promotion-log.json"))
	if err != nil {
		t.Fatal(err)
	}
	var log evidenceLog
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(log.Tests, []loggedTest{{"confinement-census", "not_evaluated", 25, 25}}) {
		t.Fatalf("%+v", log.Tests)
	}
	if _, err := os.Stat(filepath.Join(out, "promotion-entry.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("unexpected entry: %v", err)
	}
}

// QR9: this test checks the clause's behavior.
func TestDistinctTagSets(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	o.Manifest.Roles = append(o.Manifest.Roles, role{Name: "other_test", Packages: []string{"internal/confine"}, TagSets: [][]string{{"necessity_test"}}})
	o.Manifest.Tests = append(o.Manifest.Tests, suiteTest{ID: "second", Package: "internal/confine", Test: "TestConfinementCensus", Role: "other_test", Runs: 25})
	o.Tests = append(o.Tests, testResult{ID: "second"})
	tagsByBinary := map[string]string{}
	builds := 0
	deps.Build = func(_, _, tags, out string, _ []string) error { builds++; tagsByBinary[out] = tags; return nil }
	deps.Info = func(binary string) (*debug.BuildInfo, error) {
		info := goodBuildInfo()
		info.Path = "github.com/vinnyp/press-quality-lab/internal/confine.test"
		info.Settings = append(info.Settings, debug.BuildSetting{Key: "-tags", Value: tagsByBinary[binary]})
		return info, nil
	}
	err := runSuite(root, filepath.Join(root, "out"), 1, nil, o, deps)
	if builds != 2 {
		t.Fatalf("builds=%d want 2", builds)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// QR11: this test checks the clause's behavior.
func TestExistingEvidenceDirectory(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	if err := runSuite(root, filepath.Join(root, "confinement-census"), 1, nil, o, deps); err != nil {
		t.Fatal("positive control", err)
	}
	out := filepath.Join(root, "existing")
	writeFile(t, root, "existing/promotion-log.json", "earlier log\n")
	writeFile(t, root, "existing/promotion-entry.jsonl", "earlier entry\n")
	if err := os.Symlink(filepath.Join(root, "absent"), filepath.Join(root, "dangling")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "regular", "file")
	for _, row := range []struct{ name, path, want string }{
		{"Existing", out, "evidence output directory must be new"},
		{"Dangling", filepath.Join(root, "dangling"), "evidence output directory must be new"},
		{"MissingParent", filepath.Join(root, "missing", "out"), "evidence output directory's parent must be an existing directory"},
		{"FileParent", filepath.Join(root, "regular", "out"), "evidence output directory's parent must be an existing directory"},
	} {
		t.Run(row.name, func(t *testing.T) {
			builds, runs := 0, 0
			counted := deps
			counted.Build = func(a, b, c, d string, env []string) error {
				builds++
				return deps.Build(a, b, c, d, env)
			}
			counted.Run = func(a, b, c, d string, env []string, timeout time.Duration) ([]byte, error) {
				runs++
				return deps.Run(a, b, c, d, env, timeout)
			}
			if err := runSuite(root, row.path, 1, nil, o, counted); err == nil || err.Error() != row.want {
				t.Errorf("%v", err)
			}
			if builds != 0 || runs != 0 {
				t.Errorf("builds=%d runs=%d; want zero", builds, runs)
			}
		})
	}

	for name, want := range map[string]string{"promotion-log.json": "earlier log\n", "promotion-entry.jsonl": "earlier entry\n"} {
		got, err := os.ReadFile(filepath.Join(out, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s changed: %q %v", name, got, err)
		}
	}
	for _, test := range o.Tests {
		if test.Result != "not_evaluated" {
			t.Fatalf("%+v", test)
		}
	}
}

// QR9: this test checks the clause's behavior.
func TestManifestRunCounts(t *testing.T) {
	for _, count := range []int{1, 25} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			root, o, deps := evidenceFixture(t)
			o.Manifest.Tests[0].Runs = count
			calls := 0
			original := deps.Run
			deps.Run = func(root, binary, pkg, test string, env []string, timeout time.Duration) ([]byte, error) {
				calls++
				return original(root, binary, pkg, test, env, timeout)
			}
			out := filepath.Join(root, "evidence")
			if err := runSuite(root, out, 1, nil, o, deps); err != nil {
				t.Fatal(err)
			}
			if calls != count {
				t.Fatalf("executions=%d want=%d", calls, count)
			}
			data, err := os.ReadFile(filepath.Join(out, "promotion-log.json"))
			if err != nil {
				t.Fatal(err)
			}
			var log evidenceLog
			if err := json.Unmarshal(data, &log); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(log.Tests, []loggedTest{{"confinement-census", "passed", count, count}}) {
				t.Fatalf("%+v", log.Tests)
			}
		})
	}
}

// QR9, QR11: this test checks the clause's behavior.
func TestLogRunCountSchema(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("../..", kitpath.Certified, "schema/promotion-log.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	item := schemaObject(t, schema, "properties", "tests", "items")
	for _, runs := range []int{1, 25} {
		for _, result := range []string{"passed", "failed", "not_evaluated"} {
			for _, count := range []int{-1, 0, 1, 24, 25, 26} {
				row := map[string]any{"id": "control", "runs": float64(runs), "result": result, "passed_runs": float64(count)}
				got, err := schemaAccepts(item, row, schema)
				if err != nil {
					t.Fatal(err)
				}
				want := count >= 0 && count <= runs && (result == "not_evaluated" || result == "passed" && count == runs || result == "failed" && count < runs)
				if got != want {
					t.Fatalf("runs=%d result=%s count=%d accepted=%v want=%v", runs, result, count, got, want)
				}
			}
		}
	}
}

// schemaObject walks nested schema objects by key, failing the test on any other shape.
func schemaObject(t *testing.T, value map[string]any, keys ...string) map[string]any {
	t.Helper()
	for _, key := range keys {
		next, ok := value[key].(map[string]any)
		if !ok {
			t.Fatalf("schema has no object at %q", key)
		}
		value = next
	}
	return value
}

// QR9, QR10: this test checks the clause's behavior.
func TestBuildTagOrder(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	o.Manifest.Roles[1].TagSets = [][]string{{"necessity_test", "macos_evidence"}}
	deps.Build = func(_, _, tags, _ string, _ []string) error {
		if tags != "necessity_test,macos_evidence" {
			t.Fatalf("build tags %q", tags)
		}
		return nil
	}
	original := deps.Info
	deps.Info = func(binary string) (*debug.BuildInfo, error) {
		info, err := original(binary)
		if err != nil {
			return nil, err
		}
		for i := range info.Settings {
			if info.Settings[i].Key == "-tags" {
				info.Settings[i].Value = "necessity_test,macos_evidence"
			}
		}
		return info, nil
	}
	if err := runSuite(root, filepath.Join(root, "output"), 1, nil, o, deps); err != nil {
		t.Fatal(err)
	}
}

// QR11: this test checks the clause's behavior.
func TestCensusCaptureUsesID(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	alias := o.Manifest.Tests[0]
	alias.ID = "alias"
	o.Manifest.Tests = append(o.Manifest.Tests, alias)
	o.Tests = append(o.Tests, testResult{ID: "alias", Result: "not_evaluated"})
	original := deps.Run
	calls := 0
	deps.Run = func(root, binary, pkg, test string, env []string, timeout time.Duration) ([]byte, error) {
		calls++
		data, err := original(root, binary, pkg, test, env, timeout)
		if calls > 25 {
			event := []byte(`{"Action":"output","Test":"TestConfinementCensus","Output":"pql-census-unknown: computation socket-option-get\n"}` + "\n")
			data = append(event, data...)
		}
		return data, err
	}
	if err := runSuite(root, filepath.Join(root, "output"), 1, nil, o, deps); err != nil {
		t.Fatal(err)
	}
}

// QH31, QR11: this test checks the clause's behavior.
func TestCensusUnknownCatalogOrder(t *testing.T) {
	root, o, deps := evidenceFixture(t)
	writeFile(t, root, kitpath.Certified+"/census/catalog.json", `{"catalog_version":"1","source":"synthetic","entries":[{"operation":"socket-option-get","subject":{"named_by_profile":false,"accepted":"refused"},"computation":{"named_by_profile":false,"accepted":"refused"}},{"operation":"socket-option-set","subject":{"named_by_profile":false,"accepted":"refused"},"computation":{"named_by_profile":false,"accepted":"refused"}}]}`)
	deps.Run = func(_, _, _, test string, _ []string, _ time.Duration) ([]byte, error) {
		var data []byte
		for _, operation := range []string{"socket-option-set", "socket-option-get", "socket-option-set"} {
			event, err := json.Marshal(map[string]string{"Action": "output", "Test": test, "Output": "pql-census-unknown: computation " + operation + "\n"})
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, append(event, '\n')...)
		}
		event, err := json.Marshal(map[string]string{"Action": "fail", "Test": test})
		if err != nil {
			t.Fatal(err)
		}
		return append(data, append(event, '\n')...), nil
	}
	out := filepath.Join(root, "output")
	if err := runSuite(root, out, 1, nil, o, deps); err == nil {
		t.Fatal("unknown entries accepted")
	}
	data, err := os.ReadFile(filepath.Join(out, "promotion-log.json"))
	if err != nil {
		t.Fatal(err)
	}
	var log evidenceLog
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	want := []unknownEntry{{"socket-option-get", "computation"}, {"socket-option-set", "computation"}}
	if !reflect.DeepEqual(log.Unknown, want) {
		t.Fatalf("unknown entries: %+v", log.Unknown)
	}
	if _, err := os.Lstat(filepath.Join(out, "promotion-entry.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("entry exists: %v", err)
	}
}
