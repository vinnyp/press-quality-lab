package unconfined

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// QH12: portable offline process boundary.
func TestOfflineEnvironment(t *testing.T) {
	t.Setenv("FOREIGN_OFFLINE", "must_not_escape")
	home := t.TempDir()
	s := Settings{Home: home, Offline: true, realUID: func() int { return 501 }, Declared: map[string]string{"Z": "last", "A": "first", "LD_LIBRARY_PATH": "synthetic", "HTTP_PROXY": "synthetic"}}
	want := []string{"HOME=" + home, "TMPDIR=" + filepath.Join(home, ".pql-tmp") + "/", "PATH=/usr/bin:/bin", "LANG=C", "LC_ALL=C", "TZ=UTC"}
	if runtime.GOOS == "darwin" {
		want = append(want, "__CF_USER_TEXT_ENCODING=0x1F5:0x0:0x0")
	}
	want = append(want, "A=first", "HTTP_PROXY=synthetic", "LD_LIBRARY_PATH=synthetic", "Z=last")
	got, err := Environment(s)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("environment %q want %q: %v", got, want, err)
	}
	for _, name := range []string{"HOME", "TMPDIR", "PATH", "LANG", "LC_ALL", "TZ", "__CF_USER_TEXT_ENCODING", "DYLD_TEST", "__CF_TEST"} {
		t.Run(name, func(t *testing.T) {
			row := s
			row.Declared = map[string]string{name: "x"}
			if _, err := Environment(row); err == nil || !strings.Contains(err.Error(), "reserved environment name") {
				t.Fatalf("name %s: %v", name, err)
			}
		})
	}
	for _, change := range []func(*Settings){func(s *Settings) { s.StoreName = "STORE" }, func(s *Settings) { s.StorePath = "/store" }, func(s *Settings) { s.BaseName = "BASE" }, func(s *Settings) { s.BaseURL = "http://synthetic" }, func(s *Settings) { s.Credentials = map[string]string{"KEY": "synthetic"} }, func(s *Settings) { s.NeedsCredential = true }, func(s *Settings) { s.AccountHome = home }} {
		row := s
		change(&row)
		if _, err := Environment(row); err == nil || !strings.Contains(err.Error(), "offline settings") {
			t.Fatalf("live settings accepted: %v", err)
		}
	}
}

func offlineInvocation(t *testing.T) (*Source, Invocation) {
	t.Helper()
	w := workspace(t)
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	return &Source{Workspace: w, KnownFastWithin: true}, Invocation{SystemExecutable: "/bin/sh", Settings: Settings{Home: home}, Budget: Budget{Duration: 10 * time.Second}}
}

func TestOfflineChildEnvironment(t *testing.T) {
	t.Setenv("FOREIGN_OFFLINE", "must_not_escape")
	s, inv := offlineInvocation(t)
	inv.Settings.Offline = true
	inv.Args = []string{"-c", `test -z "${FOREIGN_OFFLINE+x}" && test -z "${XDG_CONFIG_HOME+x}" && printf clean`}
	got, err := s.Observe(inv)
	if err != nil || got.ExitCode != 0 || string(got.Stdout) != "clean" {
		t.Fatalf("child %+v %v", got, err)
	}
}

func TestImmediateKillDescendant(t *testing.T) {
	for _, immediate := range []bool{true, false} {
		t.Run(fmt.Sprintf("Immediate_%t", immediate), func(t *testing.T) {
			s, inv := offlineInvocation(t)
			inv.ImmediateKill = immediate
			// The child closes both output pipes before announcing readiness. It
			// cannot be stopped by a broken pipe. The parent releases the delayed
			// write only after Observe returns, making the ordering deterministic.
			inv.Args = []string{"-c", `(trap '' TERM; exec >/dev/null 2>&1; touch ready; while test ! -f release; do sleep 0.01; done; sleep 0.02; touch late) &
child=$!; while test ! -f ready; do sleep 0.01; done; echo "$child"; exit 0`}
			if !immediate {
				inv.Budget.Duration = 5 * time.Second
			}
			got, err := s.Observe(inv)
			if err != nil {
				t.Fatal(err)
			}
			var pid int
			if _, err := fmt.Sscan(string(got.Stdout), &pid); err != nil {
				t.Fatal(err)
			}
			exited, e := throwaway.ProcessExited(pid)
			if !errors.Is(e, os.ErrNotExist) && (e != nil || !exited) {
				t.Fatalf("child still alive %d %v %v", pid, exited, e)
			}
			if err := os.WriteFile(filepath.Join(inv.Settings.Home, "release"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			_, lateErr := os.Stat(filepath.Join(inv.Settings.Home, "late"))
			if immediate {
				if got.ExitCode != 0 || got.EngineKilled || got.OutputCutAfterExit || !errors.Is(lateErr, os.ErrNotExist) {
					t.Fatalf("immediate %+v late=%v", got, lateErr)
				}
			} else if !got.EngineKilled || !got.Timing.OverBudget || !errors.Is(lateErr, os.ErrNotExist) {
				t.Fatalf("live changed %+v late=%v", got, lateErr)
			}
		})
	}
}

func TestImmediateKillBudget(t *testing.T) {
	s, inv := offlineInvocation(t)
	inv.ImmediateKill = true
	inv.Budget.Duration = 100 * time.Millisecond
	inv.Args = []string{"-c", `trap 'touch term' TERM; while :; do sleep 1; done`}
	got, err := s.Observe(inv)
	if err != nil || !got.EngineKilled || got.Signal != syscall.SIGKILL || !got.Timing.OverBudget {
		t.Fatalf("budget %+v err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(inv.Settings.Home, "term")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("TERM sent: %v", err)
	}
}

func TestImmediateKillNaturalExit(t *testing.T) {
	s, inv := offlineInvocation(t)
	inv.ImmediateKill = true
	inv.Args = []string{"-c", "printf complete; exit 7"}
	got, err := s.Observe(inv)
	if err != nil || got.ExitCode != 7 || got.EngineKilled || got.OutputCutAfterExit || string(got.Stdout) != "complete" {
		t.Fatalf("natural %+v %v", got, err)
	}
}

func TestImmediateKillCutOutput(t *testing.T) {
	if os.Getenv("SYNTH_OFFLINE_WRITER") == "true" {
		// Escape the leader's group while retaining its pipes. A bounded life
		// guarantees cleanup even if the parent test fails.
		deadline := time.Now().Add(10 * time.Second)
		for {
			if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "release_writer")); err == nil {
				break
			}
			if time.Now().After(deadline) {
				os.Exit(2)
			}
			time.Sleep(time.Millisecond)
		}
		os.Exit(0)
	}
	s, inv := offlineInvocation(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	copy, err := s.Workspace.StageLive(executable, true, filepath.Dir(executable))
	if err != nil {
		t.Fatal(err)
	}
	inv.SystemExecutable = ""
	inv.Copy = copy
	inv.ImmediateKill = true
	inv.Settings.Declared = map[string]string{"SYNTH_OFFLINE_LEADER": "true"}
	inv.Settings.Offline = true
	inv.Args = []string{"-test.run=TestOfflineEscapedLeader"}
	got, err := s.Observe(inv)
	if e := os.WriteFile(filepath.Join(inv.Settings.Home, "release_writer"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	// Wait for the escaped writer to end before returning.
	var pid int
	if _, err := fmt.Sscan(string(got.Stdout), &pid); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		ended, e := throwaway.ProcessExited(pid)
		if errors.Is(e, os.ErrNotExist) || e == nil && ended {
			break
		}
		if e != nil || time.Now().After(deadline) {
			t.Fatalf("escaped writer %v", e)
		}
		time.Sleep(time.Millisecond)
	}
	if err != nil || got.ExitCode != 0 || got.EngineKilled || !got.OutputCutAfterExit || got.StdoutCut || got.StderrCut {
		t.Fatalf("cut %+v %v", got, err)
	}
}

func TestOfflineEscapedLeader(t *testing.T) {
	if os.Getenv("SYNTH_OFFLINE_LEADER") != "true" {
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "SYNTH_OFFLINE_WRITER=true")
	p, err := os.StartProcess(executable, []string{executable, "-test.run=TestImmediateKillCutOutput"}, &os.ProcAttr{Env: env, Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}, Sys: &syscall.SysProcAttr{Setsid: true}})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println(p.Pid)
	os.Exit(0)
}

func TestImmediateCaptureExpiredDeadline(t *testing.T) {
	for _, closed := range []bool{true, false} {
		t.Run(fmt.Sprintf("Closed_%t", closed), func(t *testing.T) {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := r.Close(); err != nil {
					t.Error(err)
				}
			}()
			if _, err := w.WriteString("queued"); err != nil {
				t.Fatal(err)
			}
			if closed {
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
			} else {
				defer func() {
					if err := w.Close(); err != nil {
						t.Error(err)
					}
				}()
			}
			if err := r.SetReadDeadline(time.Now().Add(-time.Second)); err != nil {
				t.Fatal(err)
			}
			head, seen, cut, post, err := captureMode(r, true)
			if err != nil || cut || post == closed {
				t.Fatalf("capture %q %d %t %t %v", head, seen, cut, post, err)
			}
			if closed && (string(head) != "queued" || seen != 6) {
				t.Fatalf("queued output lost %q %d", head, seen)
			}
		})
	}
}

func TestImmediateKillSampleRace(t *testing.T) {
	for _, natural := range []bool{true, false} {
		t.Run(fmt.Sprint(natural), func(t *testing.T) {
			s, inv := offlineInvocation(t)
			inv.ImmediateKill = true
			inv.Budget.Duration = 20 * time.Millisecond
			inv.Args = []string{"-c", `while test ! -f release; do sleep 0.001; done; exit 7`}
			inv.endImmediateGroup = func(pid int) (bool, error) {
				if natural {
					if err := os.WriteFile(filepath.Join(inv.Settings.Home, "release"), nil, 0600); err != nil {
						return false, err
					}
					deadline := time.Now().Add(5 * time.Second)
					for {
						exited, err := throwaway.ProcessExited(pid)
						if err != nil {
							return false, err
						}
						if exited {
							break
						}
						if time.Now().After(deadline) {
							return false, fmt.Errorf("leader did not exit")
						}
						time.Sleep(time.Millisecond)
					}
				}
				_, err := throwaway.EndImmediateGroup(pid)
				// A repeat may finish the kill after the first attempt reported no signal.
				return natural, err
			}
			got, err := s.Observe(inv)
			if err != nil {
				t.Fatal(err)
			}
			if natural {
				if got.ExitCode != 7 || got.EngineKilled || got.Timing.OverBudget || got.Timing.AtCeiling {
					t.Fatalf("natural race %+v", got)
				}
			} else if !got.EngineKilled || got.Signal != syscall.SIGKILL || !got.Timing.OverBudget {
				t.Fatalf("repeat kill %+v", got)
			}
		})
	}
}

func TestImmediateKillNaturalSignal(t *testing.T) {
	s, inv := offlineInvocation(t)
	inv.ImmediateKill = true
	inv.Args = []string{"-c", "kill -KILL $$"}
	got, err := s.Observe(inv)
	if err != nil || got.Signal != syscall.SIGKILL || got.EngineKilled || got.Timing.OverBudget || got.Timing.AtCeiling {
		t.Fatalf("natural signal %+v %v", got, err)
	}
}
