//go:build darwin && macos_evidence

package corpusrunner

import (
	"bytes"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

const realKit = "../../" + kitpath.Active

const realRepeats = 25

func realGrade(t *testing.T, binary string, c caseassembly.Case, l caseassembly.Layout, jsonMode ...bool) result {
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
	r := result{Stdout: stdout, Stderr: stderr.String(), ReportExpected: len(jsonMode) > 0 && jsonMode[0]}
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
	var baselines []string
	if c.ID == "case-143" {
		if c.Input.Request != "anchor" || r.Exit != 0 || object(object(r.Record["judge_output"])["anchor"])["result"] != "anchored" {
			t.Fatal("case-143 must anchor with exit zero", r.Exit, r.Record)
		}
		var err error
		baselines, err = filepath.Glob(filepath.Join(l.Home, "Library", "Application Support", "pql", "*", "baselines", "*.json"))
		if err != nil || len(baselines) != 1 {
			t.Fatal("published baseline set", baselines, err)
		}
		validator := exec.Command("uv", "run", "--with", "jsonschema==4.23.0", "python", "-I", "-B", "../../scripts/validate-engine-baselines.py", "--kit", realKit, "--baseline", baselines[0])
		validator.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
		if output, err := validator.CombinedOutput(); err != nil {
			t.Fatalf("baseline validator: %v %s", err, output)
		}
	}
	r.MachineHost = map[string]any{}
	for name, key := range map[string]string{"os_version": "kern.osproductversion", "os_build": "kern.osversion", "arch": "hw.machine"} {
		value, err := syscall.Sysctl(key)
		if err != nil || !utf8.ValidString(value) || utf8.RuneCountInString(value) > 32 {
			r.MachineHost[name] = nil
		} else {
			r.MachineHost[name] = value
		}
	}
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	r.BinaryCommit = "unknown"
	revision, modified := "", ""
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value
		}
	}
	if modified == "false" && regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(revision) {
		r.BinaryCommit = revision
	}
	if len(baselines) > 0 {
		if err := caseassembly.Read(baselines[0], &r.Baseline); err != nil {
			t.Fatal(err)
		}
	} else if l.Baseline != "" {
		if err := caseassembly.Read(l.Baseline, &r.ComparedBaseline); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func TestMacOSRealCorpus_QH2_QE9_QE19(t *testing.T) {
	// QA1, QT6, QE19, QE14, GR3, AE21: records come from runs of the built form under the subject's confinement and agree with literal expectations and U18.
	// QA1's "from the private copy QH8 describes" is QH8's, proved by QH8's entries.
	// QH2, QE9: a released binary must actually establish confinement and tiers.
	entries, err := os.ReadDir(filepath.Join(realKit, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []caseassembly.Case
	var ids []string
	for _, entry := range entries {
		var c caseassembly.Case
		if err := caseassembly.Read(filepath.Join(realKit, "cases", entry.Name(), "case.json"), &c); err != nil {
			t.Fatal(err)
		}
		if c.Input.Verifier == "real" {
			cases = append(cases, c)
			ids = append(ids, c.ID)
		}
	}
	if !slices.Equal(ids, []string{"case-069", "case-070", "case-143"}) {
		t.Fatalf("real cases %v", ids)
	}
	binary := filepath.Join(t.TempDir(), "pql")
	cmd := exec.Command("go", "build", "-tags", "scripted", "-o", binary, "../../cmd/pql")
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=readonly", "CGO_ENABLED=0")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, b)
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
	pendingData, err := os.ReadFile("pending.txt")
	if err != nil {
		t.Fatal(err)
	}
	pending := pendingSet(string(pendingData))
	if len(pending) != 0 {
		t.Fatal("QE19 requires an empty pending list", pending)
	}
	homes := map[string]bool{}
	for _, c := range cases {
		t.Run(strings.ReplaceAll(c.ID, "-", "_"), func(t *testing.T) {
			passed := 0
			for repeat := range realRepeats {
				source := filepath.Join(realKit, "cases", c.ID)
				l := caseassembly.Assemble(t, realKit, source, c)
				if homes[l.Home] {
					t.Fatal("repeat reused a home")
				}
				homes[l.Home] = true
				if err := os.WriteFile(filepath.Join(l.Subject, "bin/subject"), data, 0700); err != nil {
					t.Fatal(err)
				}
				started := time.Now()
				r := realGrade(t, binary, c, l)
				if repeat == 0 {
					t.Logf("first grade duration=%s", time.Since(started))
				}
				var want map[string]any
				if err := caseassembly.Read(filepath.Join(source, "input.json"), &want); err != nil {
					t.Fatal(err)
				}
				failure := compareResult(c, want, r)
				if err := ratchet(pending[c.ID], failure); err != nil {
					t.Fatal(err)
				}
				if pending[c.ID] {
					if err := checkRealPending(c.ID, r.Exit, r.Rule); err != nil {
						t.Fatal(err)
					}
					continue
				}
				if r.Record["judge_rejected"] != false {
					t.Fatal("judge_rejected must be false")
				}
				input := filepath.Join(l.Work, "judge-input.json")
				if err := os.WriteFile(input, []byte(spelling(r.Record["judge_input"])), 0600); err != nil {
					t.Fatal(err)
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
				outputFile := filepath.Join(l.Work, "judge-output.json")
				if err := os.WriteFile(outputFile, out, 0600); err != nil {
					t.Fatal(err)
				}
				if err := caseassembly.Read(outputFile, &output); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(output, r.Record["judge_output"]) {
					t.Fatal("rejudgement differs")
				}
				jsonLayout := caseassembly.Assemble(t, realKit, source, c)
				if err := os.WriteFile(filepath.Join(jsonLayout.Subject, "bin/subject"), data, 0700); err != nil {
					t.Fatal(err)
				}
				jsonRun := realGrade(t, binary, c, jsonLayout, true)
				if err := realJSONCaseAgreement(c, want, jsonRun, r); err != nil {
					t.Fatal(err)
				}

				if err := realJSONAgreement(jsonRun); err != nil {
					t.Fatal(err)
				}
				if jsonRun.Exit != r.Exit {
					t.Fatal("text and JSON exits differ")
				}
				if err := scorecardAgreement(c, r); err != nil {
					t.Fatal(err)
				}
				passed++
			}
			if passed != 25 {
				t.Fatalf("QE19 requires 25 of 25 passes, got %d", passed)
			}
		})
	}
}
