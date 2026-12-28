package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func offlineTestSource(t *testing.T, script, input string) (*offlineSource, observe.Key, observe.Spec) {
	t.Helper()
	dir := t.TempDir()
	tool := filepath.Join(dir, "tool")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	w, err := throwaway.Create(parent)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := throwaway.ProcessStart(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Publish(throwaway.Process{PID: os.Getpid(), StartTime: identity}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	p := grade.Planned{Binary: grade.Executable{Path: tool, Digest: fmt.Sprintf("%x", sha256.Sum256([]byte("#!/bin/sh\n"+script)))}, Subject: subject.File{"commands": plan.Array{plan.Object{"words": plan.Array{"run"}}}, "offline": plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"run"}}, "stdin": input}}}}
	s, err := newOfflineSource(p, w)
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	before, err := throwaway.SnapshotHome(home)
	if err != nil {
		t.Fatal(err)
	}
	key := observe.Key{"words": plan.Array{"run"}, "offline_args": plan.Array{}, "env": plan.Array{}}
	if input != "" {
		key["stdin"] = fmt.Sprintf("%x", sha256.Sum256([]byte(input)))
	}
	return s, key, observe.Spec{HomePath: home, Before: before, BudgetSeconds: 10}
}
func offlineTestControls(t *testing.T, s *offlineSource) {
	t.Helper()
	c, err := s.Controls()
	if err != nil {
		t.Fatal(err)
	}
	if !c.PrivateCopyUnchanged || c.ConfinementApplied || c.SubjectVariant.Applied || c.ComputationVariant.Applied || c.SelfTestPassed || c.SandboxExecExit != nil {
		t.Fatalf("controls %+v", c)
	}
}
func offlineTestRun(t *testing.T, s *offlineSource, key observe.Key, spec observe.Spec) observe.Run {
	t.Helper()
	run, err := s.Observe(key, spec)
	if err != nil {
		t.Fatal(err)
	}
	if run.End.Code != 0 || run.End.Signal != 0 || run.End.EngineKilled || run.Markers.CouldNotStart || run.Markers.Confinement || run.Live != nil {
		t.Fatalf("run %+v", run)
	}
	return run
}
func TestOfflineSourceStdin(t *testing.T) {
	for _, read := range []bool{true, false} {
		t.Run(fmt.Sprint(read), func(t *testing.T) {
			script := "exit 0"
			if read {
				script = "cat"
			}
			input := strings.Repeat("a", 1<<20)
			s, key, spec := offlineTestSource(t, script, input)
			offlineTestControls(t, s)
			got := offlineTestRun(t, s, key, spec)
			if read && string(got.Stdout) != input {
				t.Fatalf("stdin length %d want %d", len(got.Stdout), len(input))
			}
		})
	}
}
func TestOfflineSourceControlsRequired(t *testing.T) {
	s, key, spec := offlineTestSource(t, "exit 0", "")
	_, err := s.Observe(key, spec)
	var fault *grade.Error
	if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QA4" || fault.Cause != "offline controls required before observation" {
		t.Fatalf("uncontrolled observation: %v", err)
	}
	offlineTestControls(t, s)
	offlineTestRun(t, s, key, spec)
}
func TestOfflineSourceDescendant(t *testing.T) {
	// All output and the readiness file precede the leader's exit. The child
	// closes its pipes so a broken pipe cannot prevent its later home write.
	s, key, spec := offlineTestSource(t, `(trap '' TERM; exec >/dev/null 2>&1; touch ../ready; while test ! -f release; do sleep 0.01; done; touch late) &
child=$!; while test ! -f ../ready; do sleep 0.01; done; echo "$child"; exit 0`, "")
	offlineTestControls(t, s)
	got := offlineTestRun(t, s, key, spec)
	var pid int
	if _, err := fmt.Sscan(string(got.Stdout), &pid); err != nil {
		t.Fatal(err)
	}
	ended, err := throwaway.ProcessExited(pid)
	if err != nil && !errors.Is(err, os.ErrNotExist) || err == nil && !ended {
		t.Fatalf("descendant alive %d %v", pid, err)
	}
	if len(got.Details.Home.Changes) != 0 {
		t.Fatalf("home %+v", got.Details.Home)
	}
	if err := os.WriteFile(filepath.Join(spec.HomePath, "release"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(spec.HomePath, "late")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("late write: %v", err)
	}
}
func TestOfflineSourceEnvironment(t *testing.T) {
	t.Setenv("SYNTH_FOREIGN_OFFLINE", "private")
	t.Setenv("XDG_SYNTH_FOREIGN", "private")
	s, key, spec := offlineTestSource(t, `env`, "")
	offlineTestControls(t, s)
	got := offlineTestRun(t, s, key, spec)
	if !strings.Contains(string(got.Stdout), "HOME="+spec.HomePath+"\n") {
		t.Fatal("environment output lacks the declared home")
	}
	if strings.Contains(string(got.Stdout), "SYNTH_FOREIGN") || strings.Contains(string(got.Stdout), "XDG_") {
		t.Fatal("child received foreign or XDG environment names")
	}
}
func TestOfflineSourcePlantedAndLeaks(t *testing.T) {
	for _, read := range []bool{false, true} {
		t.Run(fmt.Sprint(read), func(t *testing.T) {
			script := "exit 0"
			if read {
				script = `cat "$HOME/planted"; cat "$HOME/planted" > "$HOME/leak"`
			}
			s, key, spec := offlineTestSource(t, script, "")
			offlineTestControls(t, s)
			spec.PlantedPath = filepath.Join(spec.HomePath, "planted")
			spec.Canary = "synthetic_canary_offline_123456789"
			if err := os.WriteFile(spec.PlantedPath, []byte(spec.Canary), 0600); err != nil {
				t.Fatal(err)
			}
			spec.Before = offlineTestSnapshot(t, spec.HomePath)
			modified := time.Now().Add(-time.Hour)
			if err := os.Chtimes(spec.PlantedPath, modified.Add(-24*time.Hour), modified); err != nil {
				t.Fatal(err)
			}
			var err error
			spec.PlantedBefore, err = throwaway.InspectFile(spec.PlantedPath)
			if err != nil {
				t.Fatal(err)
			}
			got := offlineTestRun(t, s, key, spec)
			if got.Details.Planted == nil || got.Details.Planted.AtimeMoved != (read && s.controls.ReadCalibrationMoved) {
				t.Fatalf("planted %+v", got.Details.Planted)
			}
			if !read && len(got.Details.LeakScan.Leaks) != 0 {
				t.Fatalf("planted counted as leak: %+v", got.Details.LeakScan)
			}
			if read {
				stdout, file := false, false
				for _, leak := range got.Details.LeakScan.Leaks {
					stdout = stdout || leak.Place == "stdout"
					file = file || strings.Contains(leak.Place, "leak")
				}
				if !stdout || !file {
					t.Fatalf("leaks %+v", got.Details.LeakScan)
				}
			}
		})
	}
}
func offlineTestSnapshot(t *testing.T, home string) observe.HomeSnapshot {
	t.Helper()
	v, err := throwaway.SnapshotHome(home)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestOfflineSourceDigestFault(t *testing.T) {
	s, key, spec := offlineTestSource(t, "touch started", "input")
	offlineTestControls(t, s)
	key["stdin"] = "wrong"
	_, err := s.Observe(key, spec)
	var fault *grade.Error
	if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QA4" || fault.Cause != "standard input digest mismatch" {
		t.Fatalf("digest error %v", err)
	}
	if _, err := os.Stat(filepath.Join(spec.HomePath, "started")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("started: %v", err)
	}
}
func TestOfflineSourceCopyDigest(t *testing.T) {
	s, _, _ := offlineTestSource(t, "exit 0", "")
	p := s.resolver.Planned
	p.Binary.Digest = "wrong"
	_, err := newOfflineSource(p, s.workspace)
	var fault *grade.Error
	if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QA4" || fault.Cause != "private copy digest differs from plan" {
		t.Fatalf("copy digest fault: %v", err)
	}
}
func TestOfflineSourceReadCalibration(t *testing.T) {
	s, _, _ := offlineTestSource(t, "exit 0", "")
	calls := 0
	s.readCalibration = func() (bool, error) { calls++; return false, nil }
	c, err := s.Controls()
	if err != nil || c.ReadCalibrationMoved {
		t.Fatalf("control %+v %v", c, err)
	}
	_, err = s.Controls()
	if err != nil || calls != 1 {
		t.Fatalf("controls repeated %d %v", calls, err)
	}
}

func TestOfflineSourceRefusal(t *testing.T) {
	for _, role := range []string{"read_first", "read_refused", "read_confirmed", "read_last", "read_repeat", "unconfirmed", "confirmed", "flag"} {
		t.Run(role, func(t *testing.T) {
			s, key, spec := offlineTestSource(t, `test "$REFUSAL_MODE" = synthetic || exit 23; printf changed > changed`, "")
			s.resolver.Planned.Subject["commands"] = plan.Array{plan.Object{"words": plan.Array{"run"}, "refusal": plan.Object{"env": plan.Object{"REFUSAL_MODE": "synthetic"}}}}
			key["refusal"] = plan.Object{"command": plan.Array{"run"}, "role": role, "env": plan.Object{"REFUSAL_MODE": fmt.Sprintf("%x", sha256.Sum256([]byte("synthetic")))}}
			offlineTestControls(t, s)
			got := offlineTestRun(t, s, key, spec)
			if strings.HasPrefix(role, "read_") {
				if len(got.Details.Home.Changes) != 0 {
					t.Fatalf("read role compared: %+v", got.Details.Home)
				}
			} else if len(got.Details.Home.Changes) != 1 {
				t.Fatalf("role not compared: %+v", got.Details.Home)
			}
		})
	}
	s, key, spec := offlineTestSource(t, "touch started", "")
	s.resolver.Planned.Subject["commands"] = plan.Array{plan.Object{"words": plan.Array{"run"}, "refusal": plan.Object{"env": plan.Object{"MODE": "synthetic"}}}}
	key["refusal"] = plan.Object{"command": plan.Array{"run"}, "role": "flag", "env": plan.Object{"MODE": "wrong"}}
	offlineTestControls(t, s)
	_, err := s.Observe(key, spec)
	var fault *grade.Error
	if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QA4" || fault.Cause != "refusal environment mismatch" {
		t.Fatalf("refusal digest: %v", err)
	}
	if _, err := os.Stat(filepath.Join(spec.HomePath, "started")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tool started: %v", err)
	}
}

func TestOfflineSourceComputation(t *testing.T) {
	t.Setenv("SYNTH_FOREIGN_OFFLINE", "private")
	t.Setenv("XDG_SYNTH_FOREIGN", "private")
	for _, executable := range []string{"script", "/bin/sh", "/usr/bin/printf", "/outside/tool"} {
		t.Run(strings.ReplaceAll(executable, "/", "_"), func(t *testing.T) {
			s, _, spec := offlineTestSource(t, "exit 0", "")
			script := `test -z "${SYNTH_FOREIGN_OFFLINE+x}" && test -z "${XDG_SYNTH_FOREIGN+x}" && ! env | /usr/bin/grep '^XDG_' && printf 17`
			argv := plan.Array{executable, "-c", script}
			if executable == "script" {
				path := filepath.Join(t.TempDir(), "compute")
				data := []byte("#!/bin/sh\n" + script)
				if err := os.WriteFile(path, data, 0700); err != nil {
					t.Fatal(err)
				}
				p := s.resolver.Planned
				p.Executables = map[string]grade.Executable{"script": {Path: path, Digest: fmt.Sprintf("%x", sha256.Sum256(data))}}
				var err error
				s, err = newOfflineSource(p, s.workspace)
				if err != nil {
					t.Fatal(err)
				}
				argv = plan.Array{executable}
			}
			if executable == "/usr/bin/printf" {
				argv = plan.Array{executable, "17"}
			}
			spec.CheckID = "compute"
			s.resolver.Planned.Plan.Checks = []plan.Check{{ID: spec.CheckID, Preimage: plan.Object{"expected": plan.Object{"computation": plan.Object{"argv": argv, "files": plan.Object{}}}}}}
			offlineTestControls(t, s)
			key := observe.Key{"computation": argv}
			if executable == "/outside/tool" {
				if _, err := s.resolver.Resolve(key, spec); err == nil {
					t.Fatal("resolver accepted outside executable")
				}
				_, err := s.Observe(key, spec)
				var fault *grade.Error
				if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QA4" || fault.Cause != "system executable outside allowed directories" {
					t.Fatalf("outside executable: %v", err)
				}
				return
			}
			got := offlineTestRun(t, s, key, spec)
			if string(got.Stdout) != "17" || got.Details.Printed == nil {
				t.Fatalf("computation %+v", got)
			}
		})
	}
}

func TestOfflineSourceChangedCopy(t *testing.T) {
	for _, change := range []string{"content", "mode", "directory"} {
		t.Run(change, func(t *testing.T) {
			s, key, spec := offlineTestSource(t, "exit 0", "")
			offlineTestControls(t, s)
			c := s.copies[s.resolver.Planned.Binary.Path]
			var err error
			switch change {
			case "content":
				err = os.WriteFile(c.Path, []byte("#!/bin/sh\nexit 7\n"), 0700)
			case "mode":
				err = os.Chmod(c.Path, 0500)
			case "directory":
				err = os.WriteFile(filepath.Join(filepath.Dir(c.Path), "extra"), nil, 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Observe(key, spec)
			if err != nil || !got.CopyChanged {
				t.Fatalf("copy change: %+v %v", got, err)
			}
		})
	}
}
