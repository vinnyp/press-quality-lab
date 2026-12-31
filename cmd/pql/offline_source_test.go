package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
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
	return offlineTestSourceMode(t, script, input, 0700)
}

func offlineTestSourceMode(t *testing.T, script, input string, mode os.FileMode) (*offlineSource, observe.Key, observe.Spec) {
	t.Helper()
	dir := t.TempDir()
	tool := filepath.Join(dir, "tool")
	if err := testexecfile.WriteFile(tool, []byte("#!/bin/sh\n"+script), mode); err != nil {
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
	p := grade.Planned{Binary: grade.Executable{Path: tool, Digest: fmt.Sprintf("%x", sha256.Sum256([]byte("#!/bin/sh\n"+script)))}, Subject: subject.File{"subject_file_version": "1.5", "commands": plan.Array{plan.Object{"words": plan.Array{"run"}, "changes_remote": false, "takes_arguments": true}}, "offline": plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"run"}}, "stdin": input}}}}
	s, err := newOfflineSource(p, w)
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	before, err := throwaway.SnapshotHomeStandalone(home)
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

// QH12: portable offline process boundary.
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
	v, err := throwaway.SnapshotHomeStandalone(home)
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
	// QH26: a stationary read calibration is retained and measured once per grade.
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
			s.resolver.Planned.Subject["commands"] = plan.Array{plan.Object{"words": plan.Array{"run"}, "changes_remote": false, "refusal": plan.Object{"env": plan.Object{"REFUSAL_MODE": "synthetic"}}}}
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
	s.resolver.Planned.Subject["commands"] = plan.Array{plan.Object{"words": plan.Array{"run"}, "changes_remote": false, "refusal": plan.Object{"env": plan.Object{"MODE": "synthetic"}}}}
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
				if err := testexecfile.WriteFile(path, data, 0700); err != nil {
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
				_, resolveErr := s.resolver.Resolve(key, spec)
				var resolveFault *grade.Error
				if !errors.As(resolveErr, &resolveFault) || resolveFault.Code != 70 || resolveFault.Rule != "QA4" || resolveFault.Cause != "system executable outside allowed directories" {
					t.Fatalf("outside resolver: %v", resolveErr)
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
				err = testexecfile.WriteFile(c.Path, []byte("#!/bin/sh\nexit 7\n"), 0700)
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

func TestOfflineSourceExecutePermission(t *testing.T) {
	for _, mode := range []os.FileMode{0600, 0700} {
		t.Run(fmt.Sprintf("%o", mode), func(t *testing.T) {
			s, key, spec := offlineTestSourceMode(t, "printf ran", "", mode)
			offlineTestControls(t, s)
			got, err := s.Observe(key, spec)
			if err != nil || got.Markers.CouldNotStart != (mode == 0600) {
				t.Fatalf("mode %o: could_not_start=%t err=%v", mode, got.Markers.CouldNotStart, err)
			}
			if mode == 0700 && string(got.Stdout) != "ran" {
				t.Fatalf("executable output %q", got.Stdout)
			}
		})
	}
}

func TestOfflineSourceRemovedPlanted(t *testing.T) {
	s, key, spec := offlineTestSource(t, `cat "$HOME/planted"; rm "$HOME/planted"; printf changed > changed`, "")
	offlineTestControls(t, s)
	spec.PlantedPath = filepath.Join(spec.HomePath, "planted")
	spec.Canary = "synthetic_removed_canary_123456789"
	if err := os.WriteFile(spec.PlantedPath, []byte(spec.Canary), 0600); err != nil {
		t.Fatal(err)
	}
	spec.Before = offlineTestSnapshot(t, spec.HomePath)
	var err error
	spec.PlantedBefore, err = throwaway.InspectFile(spec.PlantedPath)
	if err != nil {
		t.Fatal(err)
	}
	got := offlineTestRun(t, s, key, spec)
	if got.Details.Planted == nil || got.Details.Planted.SameFile || got.Details.Planted.AtimeMoved {
		t.Fatalf("planted %+v", got.Details.Planted)
	}
	found := false
	for _, leak := range got.Details.LeakScan.Leaks {
		found = found || leak.Place == "stdout"
	}
	if !found || len(got.Details.Home.Changes) != 2 {
		t.Fatalf("details %+v", got.Details)
	}
}

func TestOfflineSourceHomeControl(t *testing.T) {
	for _, role := range []string{"ordinary", "confirmed", "flag"} {
		t.Run(role, func(t *testing.T) {
			s, key, spec := offlineTestSource(t, "exit 0", "")
			control := true
			spec.StoreControl = &control
			if role != "ordinary" {
				s.resolver.Planned.Subject["commands"] = plan.Array{plan.Object{"words": plan.Array{"run"}, "changes_remote": false, "refusal": plan.Object{"env": plan.Object{}}}}
				key["refusal"] = plan.Object{"command": plan.Array{"run"}, "role": role, "env": plan.Object{}}
			}
			offlineTestControls(t, s)
			got := offlineTestRun(t, s, key, spec)
			if role == "flag" {
				if got.Details.Home.ControlDetected != nil {
					t.Fatalf("flag control %+v", got.Details.Home)
				}
			} else if got.Details.Home.ControlDetected == nil || !*got.Details.Home.ControlDetected {
				t.Fatalf("missing control %+v", got.Details.Home)
			}
		})
	}
}

// QH25: an unfinished earlier inspection cannot prove a new path was created.
func TestOfflineSourceRefusalIncomplete(t *testing.T) {
	for _, role := range []string{"unconfirmed", "confirmed", "flag"} {
		t.Run(role, func(t *testing.T) {
			before := observe.HomeSnapshot{Incomplete: true, ListedDirectories: []string{""}}
			after := observe.HomeSnapshot{Entries: []observe.HomeEntry{{Path: "created", Kind: "file", Digest: "synthetic"}}}
			got, err := offlineRefusalHomeChanges(observe.Key{"refusal": plan.Object{"role": role}}, observe.Spec{Before: before}, after)
			if err != nil || !got.Incomplete || !got.Unreadable {
				t.Fatalf("incomplete %+v %v", got, err)
			}
			want := 0
			if len(got.Changes) != want {
				t.Fatalf("role %s changes %+v want %d", role, got.Changes, want)
			}
		})
	}
}

// QH25: a locked child is readable after the parent-relative mode reset.
func TestOfflineSourceModeReset(t *testing.T) {
	s, key, spec := offlineTestSource(t, "mkdir locked; printf value > locked/data; chmod 000 locked", "")
	t.Cleanup(func() {
		if err := os.Chmod(filepath.Join(spec.HomePath, "locked"), 0700); err != nil {
			t.Error(err)
		}
	})
	offlineTestControls(t, s)
	got := offlineTestRun(t, s, key, spec)
	if got.Details.Home.Unreadable || len(got.Details.Home.Changes) != 2 || got.Details.Home.Changes[1].Path != "locked/data" || got.Details.Home.Changes[1].Change != "created" {
		t.Fatalf("mode reset %+v", got.Details.Home)
	}
}

func TestOfflineSourceControlsChangedBeforeFirstCall(t *testing.T) {
	s, _, _ := offlineTestSource(t, "exit 0", "")
	c := s.copies[s.resolver.Planned.Binary.Path]
	if err := testexecfile.WriteFile(c.Path, []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	got, err := s.Controls()
	if err != nil || got.PrivateCopyUnchanged {
		t.Fatalf("changed controls %+v %v", got, err)
	}
}

func TestOfflineStream(t *testing.T) {
	for _, row := range []struct {
		name string
		raw  []byte
		cut  bool
		head string
	}{
		{"large", []byte(strings.Repeat("a", (64<<10)+17)), false, strings.Repeat("a", 64<<10)},
		{"invalid", []byte{'a', 0xff, 'b'}, false, "a\ufffdb"},
		{"cut", []byte("synthetic"), true, "synthetic"},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := offlineStream(row.raw, row.cut)
			digest := fmt.Sprintf("%x", sha256.Sum256(row.raw))
			if got.Head != row.head || got.Digest != digest || got.Kept == row.cut {
				t.Fatalf("stream head bytes=%d digest=%s kept=%t", len(got.Head), got.Digest, got.Kept)
			}
		})
	}
}
