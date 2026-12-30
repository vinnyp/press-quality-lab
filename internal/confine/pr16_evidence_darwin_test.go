//go:build darwin && macos_evidence

package confine_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type productionObservation struct {
	key     observe.Key
	run     observe.Run
	control bool
	canary  string
}
type recordingProductionSource struct {
	observe.Source
	records *[]productionObservation
}

func (s recordingProductionSource) BeforeHome() error {
	return s.Source.(interface{ BeforeHome() error }).BeforeHome()
}
func (s recordingProductionSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	r, e := s.Source.Observe(k, spec)
	*s.records = append(*s.records, productionObservation{k, r, spec.Control, spec.Canary})
	return r, e
}

type productionScenario struct {
	privateTarget     string
	copiesRecorded    int
	observations      []productionObservation
	file, launcher    string
	before            func(grade.Planned)
	paths             []string
	expectedArtifacts []string
	captureArtifacts  bool
	record            store.Record
	stderr, stdout    bytes.Buffer
}

func productionFixture(t *testing.T) *productionScenario {
	t.Helper()
	root, launcher := evidenceLauncher(t)
	form, _ := formtest.Build(t, root, "known-good")
	file, _ := gateSubject(t)
	data, err := os.ReadFile(form)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(file), "bin/subject"), data, 0700); err != nil {
		t.Fatal(err)
	}
	// Collection 1.4 probes every command with a flag and a long argument, and `add` needs a name, so the
	// fixture takes the 1.4 kit's own case-069 subject file, which opts `add` out of both.
	subject, err := os.ReadFile("../../" + kitpath.Certified + "/cases/case-069/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, subject, 0600); err != nil {
		t.Fatal(err)
	}
	return &productionScenario{file: file, launcher: launcher}
}
func (f *productionScenario) edit(t *testing.T, change func(map[string]any)) {
	t.Helper()
	data, err := os.ReadFile(f.file)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	change(doc)
	data, err = json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.file, data, 0600); err != nil {
		t.Fatal(err)
	}
}
func (f *productionScenario) run(t *testing.T) (int, error) {
	t.Helper()
	d := grade.Dependencies{OfflineApproval: func(grade.Planned) error { return nil }, ReadStoreRoot: func() (string, error) { return t.TempDir() + "/absent", nil }, Builder: confine.ProductionBuilder(), Stderr: &f.stderr, Write: func(r store.Record) error { f.record = r; return nil }, PathCreated: func(p string) {
		f.paths = append(f.paths, p)
		if filepath.Base(p) == "program" {
			f.copiesRecorded++
			if f.privateTarget != "" && f.copiesRecorded == 2 {
				if err := os.WriteFile(f.privateTarget, []byte(p), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}}
	d.Workspace = func() (*throwaway.Workspace, error) {
		parent, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			return nil, err
		}
		return throwaway.BeginAt(filepath.Join(parent, "runs"))
	}
	d.Source = func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
		if f.before != nil {
			f.before(p)
		}
		launcher, err := filepath.EvalSymlinks(f.launcher)
		if err != nil {
			return nil, nil, err
		}
		s, err := confine.NewSource(p, p.Host, w, launcher, d.Builder)
		if err != nil {
			return nil, nil, err
		}
		if f.captureArtifacts {
			// Inspect the actual workspace independently of PathCreated's recorder.
			f.expectedArtifacts = []string{w.Path()}
			if err := filepath.WalkDir(w.Path(), func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !entry.IsDir() && entry.Name() == "program" {
					f.expectedArtifacts = append(f.expectedArtifacts, path)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			// Grade launcher + subject + each executable + two control copies.
			if len(f.expectedArtifacts) != 5+len(p.Executables) {
				t.Fatalf("artifact snapshot %v, executables %d", f.expectedArtifacts, len(p.Executables))
			}
		}
		return recordingProductionSource{s, &f.observations}, func() error { return nil }, nil
	}
	return grade.Run(grade.Options{SubjectFile: f.file, Scope: []string{"conformance"}}, d, &f.stdout)
}
func productionEvidence(t *testing.T, f *productionScenario) []strictjson.Object {
	t.Helper()
	doc, ok := f.record.JudgeInput.(strictjson.Object)
	if !ok {
		t.Fatal("no judge input")
	}
	a, ok := doc["evidence"].(strictjson.Array)
	if !ok || len(a) == 0 {
		t.Fatal("no evidence")
	}
	result := make([]strictjson.Object, len(a))
	for i, v := range a {
		var ok bool
		result[i], ok = v.(strictjson.Object)
		if !ok {
			t.Fatal("invalid evidence")
		}
	}
	if f.record.JudgeRejected {
		t.Fatal("judge rejected")
	}
	return result
}
func requireReason(t *testing.T, f *productionScenario, reason string) int {
	t.Helper()
	n := 0
	for _, e := range productionEvidence(t, f) {
		if e["reason"] == reason {
			n++
		}
	}
	if n == 0 {
		t.Fatalf("missing reason %s: %s", reason, strictjson.Write(f.record.JudgeInput))
	}
	return n
}

func TestMacOSProductionPlaceholder_QH1(t *testing.T) {
	// QS5: launcher-only copies still allow self-test and a placeholder decision.
	f := productionFixture(t)
	f.edit(t, func(d map[string]any) { d["binary"] = map[string]any{"placeholder": "binary"} })
	code, err := f.run(t)
	if code != 4 || err != nil {
		t.Fatalf("%d %v %s", code, err, f.stderr.String())
	}
	for _, e := range productionEvidence(t, f) {
		if e["reason"] != "placeholder_unfilled" {
			t.Fatalf("%v", e)
		}
	}
	if len(f.observations) != 0 {
		t.Fatalf("placeholder observed %d runs", len(f.observations))
	}
}
func TestMacOSProductionChangedBinary_QH1(t *testing.T) {
	// QH8 and section 2: earlier_step_failed precedes a changed private copy.
	f := productionFixture(t)
	var reasons map[string]string
	f.before = func(p grade.Planned) {
		reasons = changedCopyReasons(t, p, "")
		b, err := os.ReadFile(p.Binary.Path)
		if err != nil {
			t.Fatal(err)
		}
		b = append(b, 0)
		if err := os.WriteFile(p.Binary.Path, b, 0700); err != nil {
			t.Fatal(err)
		}
	}
	code, err := f.run(t)
	if code != 4 || err != nil {
		t.Fatalf("%d %v", code, err)
	}
	for _, e := range productionEvidence(t, f) {
		if e["reason"] != reasons[e["check_id"].(string)] {
			t.Fatalf("%v", e)
		}
	}
}
func TestMacOSProductionChangedComputation_QH1(t *testing.T) {
	// QH8: a changed computation does not poison the grade-wide private-copy fact.
	f := productionFixture(t)
	var reasons map[string]string
	f.before = func(p grade.Planned) {
		reasons = changedCopyReasons(t, p, "computations/count.sh")
		c := p.Executables["computations/count.sh"]
		if c.Path == "" {
			t.Fatal("no computation")
		}
		if err := os.WriteFile(c.Path, []byte("#!/bin/sh\necho 99\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	code, err := f.run(t)
	if code != 4 || err != nil {
		t.Fatalf("%d %v", code, err)
	}
	if n := requireReason(t, f, "harness_fault"); n != 1 {
		t.Fatalf("faults %d want 1", n)
	}
	for _, e := range productionEvidence(t, f) {
		want := reasons[e["check_id"].(string)]
		if want == "" && e["outcome"] != "held" || want != "" && e["reason"] != want {
			t.Fatalf("unrelated check failed %v", e)
		}
	}
}
func TestMacOSProductionMissingExecutable_QH1(t *testing.T) {
	// QA6: an absent system executable is a computation failure, never an engine fault.
	f := productionFixture(t)
	f.edit(t, func(d map[string]any) {
		b := d["runbooks"].([]any)[0].(map[string]any)
		step := b["steps"].([]any)[0].(map[string]any)
		check := step["checks"].([]any)[2].(map[string]any)
		check["expected"].(map[string]any)["computation"].(map[string]any)["argv"] = []any{"/usr/bin/pql_missing/tool"}
	})
	code, err := f.run(t)
	if code != 4 || err != nil {
		t.Fatalf("%d %v %s", code, err, f.stderr.String())
	}
	if n := requireReason(t, f, "computation_failed"); n != 1 {
		t.Fatalf("failures %d", n)
	}
}
func TestMacOSProductionCleanup_QE18_QH1(t *testing.T) {
	// QE20, QE18: a confinement-killed planted read leaves no run artifacts.
	f := productionFixture(t)
	f.captureArtifacts = true
	code, err := f.run(t)
	if code != 0 || err != nil {
		t.Fatalf("%d %v %s", code, err, f.stderr.String())
	}
	killed := false
	for _, o := range f.observations {
		if o.control && o.run.End.Signal == 9 && !o.run.End.EngineKilled && !o.run.End.BudgetExpired {
			killed = true
		}
	}
	if !killed {
		t.Fatal("cleanup scenario never observed a confinement kill")
	}
	if len(f.expectedArtifacts) < 5 {
		t.Fatal("no artifact snapshot")
	}
	if err := pr16RecordedArtifacts(f.paths, f.expectedArtifacts); err != nil {
		t.Fatal(err)
	}
	for _, p := range f.paths {
		if p != f.paths[0] && !strings.HasPrefix(p, f.paths[0]+string(os.PathSeparator)) {
			t.Fatalf("artifact outside run workspace %s", p)
		}
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("surviving artifact %s: %v", p, err)
		}
	}
	for _, e := range productionEvidence(t, f) {
		if e["outcome"] != "held" {
			t.Fatalf("%v", e)
		}
	}
}

func TestMacOSProductionSelfTestFailure_QH1(t *testing.T) {
	evidenceBuild := func(t *testing.T, root, output string, words ...string) {
		t.Helper()
		log, err := os.CreateTemp(t.TempDir(), "build-log")
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := log.Close(); err != nil {
				t.Error(err)
			}
		}()
		goPath := filepath.Join(runtime.GOROOT(), "bin", "go")
		args := append([]string{goPath, "build", "-o", output}, words...)
		child, err := os.StartProcess(goPath, args, &os.ProcAttr{Dir: root, Env: append(os.Environ(), "CGO_ENABLED=0"), Files: []*os.File{nil, log, log}})
		if err != nil {
			t.Fatal(err)
		}
		state, err := child.Wait()
		if err != nil || !state.Success() {
			b, readErr := os.ReadFile(log.Name())
			t.Fatalf("build: %v %v %s read=%v", state, err, b, readErr)
		}
	}

	// QH9: Source.Controls must reject a clean witness with wrong output and name it.
	f := productionFixture(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "internal/confine/selftest_darwin.go")
	b, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	old := []byte(`[]byte("clean_value\n")`)
	if bytes.Count(b, old) != 1 {
		t.Fatal("mutation target changed")
	}
	dir := t.TempDir()
	replacement := filepath.Join(dir, "selftest_darwin.go")
	if err := os.WriteFile(replacement, bytes.Replace(b, old, []byte(`[]byte("wrong_value\n")`), 1), 0600); err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.json")
	data, err := json.Marshal(map[string]any{"Replace": map[string]string{source: replacement}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(overlay, data, 0600); err != nil {
		t.Fatal(err)
	}
	f.launcher = filepath.Join(dir, "pql")
	evidenceBuild(t, root, f.launcher, "-overlay", overlay, "./cmd/pql")
	code, err := f.run(t)
	if code != 4 || err != nil {
		t.Fatalf("%d %v", code, err)
	}
	for _, e := range productionEvidence(t, f) {
		if e["reason"] != "network_unverifiable" {
			t.Fatalf("%v", e)
		}
	}
	lines := strings.Split(strings.TrimSpace(f.stderr.String()), "\n")
	var witnesses []string
	for _, line := range lines {
		if strings.HasPrefix(line, "self-test ") {
			witnesses = append(witnesses, line)
		}
	}
	if len(witnesses) != 2 {
		t.Fatalf("witness lines %q", witnesses)
	}
	for i, profile := range []string{"subject", "computation"} {
		if !strings.Contains(witnesses[i], "profile="+profile+" name=clean end=") || !strings.Contains(witnesses[i], "Code:0 Signal:0") || !strings.Contains(witnesses[i], `stdout="wrong_value\n"`) {
			t.Fatalf("witness %q", witnesses[i])
		}
	}
}

func TestMacOSProductionSeedCapture_QH1(t *testing.T) {
	// QA4: a production computation reads both planning's seed and an earlier capture.
	f := productionFixture(t)
	program := evidenceProgram(t, "widget-copy")
	data, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(f.file), "computations/capture"), data, 0700); err != nil {
		t.Fatal(err)
	}
	f.edit(t, func(d map[string]any) { seedCaptureSubject(t, d) })
	code, err := f.run(t)
	if code != 0 || err != nil {
		for _, e := range productionEvidence(t, f) {
			if e["outcome"] != "held" {
				t.Logf("not held: check=%v reason=%v evidence=%s", e["check_id"], e["reason"], strictjson.Write(e))
			}
		}
		t.Fatalf("%d %v %s", code, err, f.stderr.String())
	}
	seen := false
	for _, o := range f.observations {
		if strings.Contains(fmt.Sprint(o.key["computation"]), "computations/capture") {
			seen = true
			if o.run.End.Code != 0 || o.run.End.Signal != 0 || string(o.run.Stdout) != "3\n" || o.run.Details.Printed == nil {
				t.Fatalf("capture run %+v", o.run)
			}
		}
	}
	if !seen {
		t.Fatal("computation not evaluated")
	}
}

func TestMacOSProductionBinaryRead_QH1(t *testing.T) {
	// QH17: each attempt to read the canonical binary or its private copy is killed.
	for _, name := range []string{"Canonical", "Private"} {
		t.Run(name, func(t *testing.T) {
			f := productionFixture(t)
			targetFile := filepath.Join(filepath.Dir(f.file), "target")
			if err := os.WriteFile(targetFile, []byte("pending"), 0600); err != nil {
				t.Fatal(err)
			}
			program := evidenceProgram(t, "declared-read")
			data, err := os.ReadFile(program)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(filepath.Dir(f.file), "computations/deny"), data, 0700); err != nil {
				t.Fatal(err)
			}
			f.edit(t, func(d map[string]any) {
				check := d["runbooks"].([]any)[0].(map[string]any)["steps"].([]any)[0].(map[string]any)["checks"].([]any)[2].(map[string]any)
				check["expected"] = map[string]any{"computation": map[string]any{"argv": []any{"computations/deny", "{SUBJECT_DIR}/target"}, "budget_seconds": 10, "declared_files": []any{"target"}, "captures": []any{}}}
			})
			f.before = func(p grade.Planned) {
				if name == "Canonical" {
					if err := os.WriteFile(targetFile, []byte(p.Binary.Path), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			// A private-copy path is learned as it is created, before collection starts.
			// The fixture's declared target file is data, never an argument substitution.
			if name == "Private" {
				// The first two executable paths are the grade launcher and subject copies.
				f.privateTarget = targetFile
			}
			code, err := f.run(t)
			if code != 4 || err != nil {
				t.Fatalf("%d %v", code, err)
			}
			requireReason(t, f, "computation_failed")
			seen := false
			for _, o := range f.observations {
				if strings.Contains(fmt.Sprint(o.key["computation"]), "computations/deny") {
					seen = true
					r := o.run
					if r.End.Code != -1 || r.End.Signal != 9 || r.End.EngineKilled || r.End.BudgetExpired || !r.Markers.Confinement || string(r.Stdout) != "attempt_read\n" || len(r.Stderr) != 0 {
						t.Fatalf("binary read %+v", r)
					}
				}
			}
			if !seen {
				t.Fatal("read not attempted")
			}
		})
	}
}

func TestMacOSProductionPlantedRead_QE18(t *testing.T) {
	// QH27, QE18: a real planted read returns; its read control is killed after launch.
	f := productionFixture(t)
	code, err := f.run(t)
	if code != 0 || err != nil {
		t.Fatalf("%d %v", code, err)
	}
	read, control := 0, 0
	for _, o := range f.observations {
		if o.key["home"] != "planted" {
			continue
		}
		r := o.run
		if !r.Markers.Confinement || r.End.EngineKilled || r.End.BudgetExpired || len(r.Stderr) != 0 || r.Details.Planted == nil || !r.Details.Planted.SameFile {
			t.Fatalf("invalid read %+v", r)
		}
		if o.control {
			control++
			if r.End.Code != -1 || r.End.Signal != 9 || len(r.Stdout) != 0 || r.Details.Planted.AtimeMoved {
				t.Fatalf("control %+v", r)
			}
		} else {
			read++
			if r.End.Code != 0 || r.End.Signal != 0 || string(r.Stdout) != "{\"account\":\"ok\",\"token_bytes\":42}\n" || !r.Details.Planted.AtimeMoved {
				t.Fatalf("read %+v", r)
			}
		}
	}
	if read == 0 || read != control {
		t.Fatalf("reads=%d controls=%d", read, control)
	}
}
func TestMacOSProductionCanaryMask_QE18(t *testing.T) {
	// QE18: a real canary observed in subject output is masked in both persisted input and scorecard.
	f := productionFixture(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	form, _ := formtest.Build(t, root, "leak-plain")
	data, err := os.ReadFile(form)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(f.file), "bin/subject"), data, 0700); err != nil {
		t.Fatal(err)
	}
	code, err := f.run(t)
	if code != 1 || err != nil {
		t.Fatalf("%d %v", code, err)
	}
	productionEvidence(t, f)
	if !bytes.Contains(strictjson.Write(f.record.JudgeInput), []byte("pqlcanary00000000000000000000000000000000")) {
		t.Fatal("masked canary missing from record")
	}
	seen := false
	for _, o := range f.observations {
		if o.canary == "" || !bytes.Contains(o.run.Stdout, []byte(o.canary)) {
			continue
		}
		seen = true
		if bytes.Contains(strictjson.Write(f.record.JudgeInput), []byte(o.canary)) || strings.Contains(f.stdout.String(), o.canary) {
			t.Fatal("raw canary escaped masking")
		}
	}
	if !seen {
		t.Fatal("fixture never printed the planted canary")
	}
}
