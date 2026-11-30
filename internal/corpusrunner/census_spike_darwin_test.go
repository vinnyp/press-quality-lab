//go:build darwin && macos_evidence && censusspike

package corpusrunner

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func censusSpikeGrade(t *testing.T, binary string, c caseassembly.Case, l caseassembly.Layout, jsonMode ...bool) (result, []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(l.Home, "Library", "Application Support"), 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{c.Input.Request, filepath.Join(l.Subject, c.Input.SubjectFile)}
	args = append(args, "--scope", strings.Join(c.Input.Scope, ","))
	if l.Baseline != "" {
		args = append(args, "--baseline", l.Baseline)
	}
	if len(jsonMode) > 0 && jsonMode[0] {
		args = append(args, "--json")
	}
	cmd := exec.Command(binary, args...)
	cmd.Dir = l.Work
	cmd.Env = append(os.Environ(), "HOME="+l.Home, "XDG_CONFIG_HOME="+l.Config, "TMPDIR="+l.Work)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	r := result{Stdout: stdout}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		r.Exit = exit.ExitCode()
	}
	t.Logf("exit=%d stderr=%s", r.Exit, stderr.String())
	r.Rule = realRejectionRule(stderr.String())
	for _, root := range []string{l.Home, l.Config} {
		if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.IsDir() && (d.Name() == "baselines" || d.Name() == "missing") {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".json") {
				return nil
			}
			if r.Record != nil {
				return fmt.Errorf("multiple stored records")
			}
			var err error
			r.RecordBytes, err = os.ReadFile(path)
			if err != nil {
				return err
			}
			return caseassembly.Read(path, &r.Record)
		}); err != nil {
			t.Fatal(err)
		}
	}
	return r, stderr.Bytes()
}

func TestCensusSpike(t *testing.T) {
	reportPath := os.Getenv("PQL_CENSUS_SPIKE_REPORT")
	if reportPath == "" {
		t.Fatal("PQL_CENSUS_SPIKE_REPORT is required")
	}
	report, err := os.OpenFile(reportPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := report.Chmod(0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := report.Close(); err != nil {
			t.Error(err)
		}
	})
	catalog, err := os.ReadFile("testdata/census-spike-operations.txt")
	if err != nil {
		t.Fatal(err)
	}
	names := append(strings.Fields(string(catalog)), "pql-census-not-an-operation")
	t.Setenv("PQL_CENSUS_SPIKE_NAMES", strings.Join(names, " "))
	binary := filepath.Join(t.TempDir(), "pql")
	build := exec.Command("go", "build", "-tags", "censusspike", "-o", binary, "../../cmd/pql")
	build.Env = append(os.Environ(), "GOFLAGS=-mod=readonly", "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	form, _ := formtest.Build(t, root, "known-good")
	data, err := os.ReadFile(form)
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(kit, "cases", "case-069")
	var c caseassembly.Case
	if err := caseassembly.Read(filepath.Join(source, "case.json"), &c); err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := caseassembly.Read(filepath.Join(source, "input.json"), &want); err != nil {
		t.Fatal(err)
	}
	answers := map[string]map[string]bool{}
	encoder := json.NewEncoder(report)
	for repeat := 1; repeat <= 25; repeat++ {
		layout := caseassembly.Assemble(t, kit, source, c)
		if err := os.WriteFile(filepath.Join(layout.Subject, "bin/subject"), data, 0700); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		r, stderr := censusSpikeGrade(t, binary, c, layout)
		wall := time.Since(start).Nanoseconds()
		counts := map[string]map[string]int{}
		seen := map[string]int{}
		durations := map[string]int64{}
		for _, line := range strings.Split(string(stderr), "\n") {
			if !strings.HasPrefix(line, "pql-census-spike: ") {
				continue
			}
			var row map[string]json.RawMessage
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "pql-census-spike: ")), &row); err != nil {
				t.Fatal(err)
			}
			var profile string
			if err := json.Unmarshal(row["profile"], &profile); err != nil {
				t.Fatal(err)
			}
			if value, ok := row["duration_ns"]; ok {
				var duration int64
				if err := json.Unmarshal(value, &duration); err != nil {
					t.Fatal(err)
				}
				if _, exists := durations[profile]; exists {
					t.Fatalf("duplicate duration for %s", profile)
				}
				durations[profile] = duration
			} else {
				var name string
				if err := json.Unmarshal(row["name"], &name); err != nil {
					t.Fatal(err)
				}
				key := profile + "/" + name
				seen[key]++
				if profile != "control" {
					var run observe.Run
					if err := json.Unmarshal(row["run"], &run); err != nil {
						t.Fatal(err)
					}
					answer, raw, attribution, attributionErr := censusSpikeAnswer(run)
					derived := map[string]any{
						"answer": answer, "rc": raw.RC, "errno": raw.Errno, "marker": raw.MarkerSeen,
						"exit_code": run.End.Code, "signal": run.End.Signal, "attribution": attribution,
					}
					if attributionErr != nil {
						derived["attribution_error"] = attributionErr.Error()
					}
					for field, value := range derived {
						encoded, err := json.Marshal(value)
						if err != nil {
							t.Fatal(err)
						}
						row[field] = encoded
					}
					if counts[profile] == nil {
						counts[profile] = map[string]int{}
					}
					counts[profile][answer]++
					if answers[key] == nil {
						answers[key] = map[string]bool{}
					}
					answers[key][string(answer)] = true
				}
				encoded, err := json.Marshal(row)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("repeat=%d query=%s", repeat, encoded)
			}
			row["repeat"] = json.RawMessage(fmt.Sprintf("%d", repeat))
			row["grade_duration_ns"] = json.RawMessage(fmt.Sprintf("%d", wall))
			if err := encoder.Encode(row); err != nil {
				t.Fatal(err)
			}
		}
		for _, profile := range []string{"subject", "computation"} {
			for _, name := range names {
				if seen[profile+"/"+name] != 1 {
					t.Fatalf("repeat %d missing or duplicate query %s/%s", repeat, profile, name)
				}
			}
		}
		if seen["control/file-read-data"] != 25 {
			t.Fatal("expected 25 control queries")
		}
		for _, profile := range []string{"subject", "computation", "control", "total"} {
			if _, ok := durations[profile]; !ok {
				t.Fatalf("missing %s duration", profile)
			}
		}
		t.Logf("repeat=%d grade_duration_ns=%d census_duration_ns=%d answers=%v", repeat, wall, durations["total"], counts)
		if failure := compareResult(c, want, r); failure != nil {
			t.Fatal(failure)
		}
		if r.Record["judge_rejected"] != false {
			t.Fatal("judge_rejected must be false")
		}
		judge := exec.Command(binary, "judge")
		judge.Stdin = strings.NewReader(spelling(r.Record["judge_input"]))
		out, err := judge.Output()
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != r.Exit {
				t.Fatalf("rejudge: %v", err)
			}
		}
		var output map[string]any
		// Read through the shared decoder so numeric representations match.
		outputFile := filepath.Join(layout.Work, "judge-output.json")
		if err := os.WriteFile(outputFile, out, 0600); err != nil {
			t.Fatal(err)
		}
		if err := caseassembly.Read(outputFile, &output); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(output, r.Record["judge_output"]) {
			t.Fatal("rejudgement differs")
		}
		if err := scorecardAgreement(c, r); err != nil {
			t.Fatal(err)
		}
	}
	var differing []string
	for key, values := range answers {
		if len(values) > 1 {
			differing = append(differing, key)
		}
	}
	sort.Strings(differing)
	for _, key := range differing {
		t.Logf("answer differed between grades: %s answers=%v", key, answers[key])
	}
	t.Logf("names with differing answers: %d", len(differing))
}
