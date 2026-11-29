//go:build darwin && macos_evidence

package corpusrunner

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"golang.org/x/sys/unix"
)

const realRepeats = 25

var realPredictions = map[string]struct {
	exit int
	rule string
}{"case-143": {70, "QE4"}}

func realGrade(t *testing.T, binary string, c caseassembly.Case, l caseassembly.Layout, jsonMode ...bool) result {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(l.Home, "Library", "Application Support"), 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{c.Input.Request, filepath.Join(l.Subject, c.Input.SubjectFile)}
	if c.Input.Request == "grade" {
		args = append(args, "--scope", strings.Join(c.Input.Scope, ","))
	}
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
	if prediction, pending := realPredictions[c.ID]; pending && r.Exit == prediction.exit && strings.Contains(stderr.String(), prediction.rule) {
		r.Rule = prediction.rule
		return r
	}
	for _, root := range []string{l.Home, l.Config} {
		if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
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
	return r
}

func TestMacOSRealCorpus_QH1_QH2_QE9_QE19(t *testing.T) {
	// QT6, QE19, QE14, GR3, AE21: real cases use literal expectations and U18 agreement.
	// QH1, QH2, QE9: a released binary must actually establish confinement and tiers.
	entries, err := os.ReadDir(filepath.Join(kit, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []caseassembly.Case
	var ids []string
	for _, entry := range entries {
		var c caseassembly.Case
		if err := caseassembly.Read(filepath.Join(kit, "cases", entry.Name(), "case.json"), &c); err != nil {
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
	version, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		t.Fatal(err)
	}
	if !observe.SystemNamed(version) {
		for _, id := range ids {
			t.Errorf("%s not run: QH1 does not name %s", id, version)
		}
		return
	}
	binary := filepath.Join(t.TempDir(), "pql")
	cmd := exec.Command("go", "build", "-o", binary, "../../cmd/pql")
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
	for _, c := range cases {
		t.Run(strings.ReplaceAll(c.ID, "-", "_"), func(t *testing.T) {
			repeats := realRepeats
			if pending[c.ID] {
				repeats = 1
			}
			completed := 0
			for repeat := range repeats {
				source := filepath.Join(kit, "cases", c.ID)
				l := caseassembly.Assemble(t, kit, source, c)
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
					prediction, ok := realPredictions[c.ID]
					if !ok || r.Exit != prediction.exit || r.Rule != prediction.rule {
						t.Fatalf("pending ending %s exit=%d rule=%s", c.ID, r.Exit, r.Rule)
					}
					completed++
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
				jsonLayout := caseassembly.Assemble(t, kit, source, c)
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
				completed++
			}
			if completed != repeats {
				t.Fatalf("completed %d of %d", completed, repeats)
			}
		})
	}
}

func TestMacOSPendingPassControl(t *testing.T) {
	// QT6: a pending real case passing must trip the ratchet.
	if err := ratchet(true, nil); err == nil || err.Error() != "pending case passed; remove it from pending" {
		t.Fatalf("pending pass: %v", err)
	}
	if err := ratchet(true, errors.New("predicted failure")); err != nil {
		t.Fatal(err)
	}
}
