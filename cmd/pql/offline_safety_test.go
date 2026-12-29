package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func offlineSafetySource(t *testing.T, binary, mode string) (*offlineSource, observe.Key, observe.Spec) {
	t.Helper()
	s, key, spec := offlineTestSource(t, "printf complete", "")
	p := s.resolver.Planned
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	p.Binary.Path, p.Binary.Digest = binary, fmt.Sprintf("%x", sha256.Sum256(data))
	p.Subject["commands"] = plan.Array{plan.Object{"words": plan.Array{mode}, "changes_remote": false, "takes_arguments": true}}
	p.Subject["offline"] = plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{mode}}}}
	s, err = newOfflineSource(p, s.workspace)
	if err != nil {
		t.Fatal(err)
	}
	key["words"] = plan.Array{mode}
	return s, key, spec
}

func TestOfflineSafety(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "subject")
	suitebuild.Build(t, "testdata/offline-subject", "form_offline_safety", binary)
	for _, mode := range []string{"clean", "descriptor", "terminal", "copy", "link", "budget"} {
		t.Run(mode, func(t *testing.T) {
			s, key, spec := offlineSafetySource(t, binary, mode)
			// QH13: an engine-owned descriptor deliberately lacks close-on-exec.
			// The child checks precisely this descriptor, excluding its own runtime fds.
			if mode == "descriptor" {
				f, err := os.Open(binary)
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := f.Close(); err != nil {
						t.Error(err)
					}
				}()
				var stat syscall.Stat_t
				if err := syscall.Fstat(200, &stat); err != syscall.EBADF {
					t.Fatalf("descriptor 200 already occupied: %v", err)
				}
				// F_DUPFD is portable across Darwin and both Linux architectures.
				// It deliberately leaves this witness descriptor inheritable.
				if err := func() error {
					fd, _, errno := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_DUPFD, 200)
					if errno != 0 {
						return errno
					}
					if fd != 200 {
						return errors.Join(fmt.Errorf("duplicate descriptor: got %d", fd), syscall.Close(int(fd)))
					}
					return nil
				}(); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := syscall.Close(200); err != nil {
						t.Error(err)
					}
				}()
			}
			offlineTestControls(t, s)
			spec.BudgetSeconds = 1
			got, err := s.Observe(key, spec)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "budget" {
				// QH23: SIGKILL on budget, not a successful late exit or TERM grace.
				if !got.End.EngineKilled || !got.End.BudgetExpired || !got.End.RunningAtBudget || got.End.Signal != 9 || len(got.Stdout) != 0 || len(got.Stderr) != 0 || got.GroupLeft {
					t.Fatalf("budget result: %+v", got)
				}
				return
			}
			if got.End.Code != 0 || got.End.Signal != 0 || got.End.EngineKilled || got.Markers.CouldNotStart || got.CopyChanged || got.GroupLeft || string(got.Stdout) != "complete" || len(got.Stderr) != 0 {
				t.Fatalf("safety result: %+v", got)
			}
			if mode == "copy" {
				// QH8: a program changes its own copy; the next use must not recreate it.
				again, err := s.Observe(key, spec)
				if err != nil || !reflect.DeepEqual(again, observe.Run{CopyChanged: true}) {
					t.Fatalf("changed running copy: %+v %v", again, err)
				}
			}
			if mode == "link" {
				// QH25: even a dangling link is a change, and is never followed.
				if len(got.Details.Home.Changes) != 1 || got.Details.Home.Changes[0].Path != "link" || got.Details.Home.Changes[0].Kind != "link" || got.Details.Home.Changes[0].Change != "created" || got.Details.Home.Unreadable {
					t.Fatalf("link changes: %+v", got.Details.Home)
				}
			} else if len(got.Details.Home.Changes) != 0 || got.Details.Home.Unreadable {
				t.Fatalf("clean home: %+v", got.Details.Home)
			}
		})
	}
}

// QH34: a subject's write beneath a root config directory is compared in the
// supplied synthetic real home. Its clean twin leaves that same place alone.
func TestOfflineSafetyRealHome(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "subject")
	suitebuild.Build(t, "testdata/offline-subject", "form_offline_safety", binary)
	for _, mode := range []string{"clean", "realhome"} {
		t.Run(mode, func(t *testing.T) {
			home, account := t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			if err := os.Mkdir(filepath.Join(home, "config"), 0700); err != nil {
				t.Fatal(err)
			}
			place := filepath.Join(home, "config", "nested")
			if err := os.WriteFile(place, []byte("before"), 0600); err != nil {
				t.Fatal(err)
			}
			s, key, spec := offlineSafetySource(t, binary, mode)
			s.guardAccountHome = account
			s.resolver.Planned.Subject["config_paths"] = plan.Array{"config"}
			s.resolver.Planned.Subject["offline"] = plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{mode}}, "env": plan.Object{"SYNTHETIC_REAL_HOME": home}}}
			key["env"] = plan.Array{"SYNTHETIC_REAL_HOME"}
			offlineTestControls(t, s)
			got := offlineTestRun(t, s, key, spec)
			if string(got.Stdout) != "complete" || len(got.Stderr) != 0 {
				t.Fatalf("program output %q %q", got.Stdout, got.Stderr)
			}
			changed, facts, err := s.OfflineHomeChanges()
			if err != nil {
				t.Fatal(err)
			}
			want := []string{}
			if mode == "realhome" {
				want = []string{"config/nested"}
			}
			if !reflect.DeepEqual(changed, want) || !reflect.DeepEqual(facts.Compared, []string{"config"}) || facts.NothingCompared || facts.LiveConfigPathsUnused {
				t.Fatalf("real home changes=%v facts=%+v want=%v", changed, facts, want)
			}
		})
	}
}
