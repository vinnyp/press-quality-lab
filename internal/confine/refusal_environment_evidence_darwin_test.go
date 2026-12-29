//go:build darwin && macos_evidence

package confine_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"golang.org/x/sys/unix"
)

func TestSourceRefusalEnvironment(t *testing.T) {
	// QP20, QH12: the production builder, resolver and Source deliver literal declarations only.
	t.Setenv("SYNTHETIC_REFUSAL", "caller_value")
	_, launcher := evidenceLauncher(t)
	program := evidenceProgram(t, "descriptor-environment")
	physical := func(path string) string {
		t.Helper()
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatal(err)
		}
		return resolved
	}
	launcher, program = physical(launcher), physical(program)
	data, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	sysctl := func(name string) string {
		t.Helper()
		value, err := unix.Sysctl(name)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	arch := sysctl("hw.machine")
	host := grade.Host{OperatingSystem: "darwin", ProductVersion: sysctl("kern.osproductversion"), Build: sysctl("kern.osversion"), Architecture: arch, System: grade.System{Arch: &arch}}
	for _, declared := range []bool{true, false} {
		name := "absent"
		if declared {
			name = "declared"
		}
		t.Run(name, func(t *testing.T) {
			settings, digests := plan.Object{}, plan.Object{}
			if declared {
				settings["env"] = plan.Object{"SYNTHETIC_REFUSAL": "declared_value"}
				digests["SYNTHETIC_REFUSAL"] = fmt.Sprintf("%x", sha256.Sum256([]byte("declared_value")))
			}
			s := subject.File{"commands": plan.Array{plan.Object{"words": plan.Array{"remove"}, "refusal": settings}}, "offline": plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"remove"}}, "env": plan.Object{"OFFLINE_ONLY": "must_not_pass"}}}}
			w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "runs"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := w.Remove(); err != nil {
					t.Error(err)
				}
			})
			p := grade.Planned{Subject: s, Binary: grade.Executable{Path: program, Digest: fmt.Sprintf("%x", sha256.Sum256(data))}}
			source, err := confine.NewSource(p, host, w, launcher, confine.BuildDarwinSource)
			if err != nil {
				t.Fatal(err)
			}
			facts, err := source.Controls()
			if err != nil {
				t.Fatal(err)
			}
			if !facts.GatePassed() || !facts.ConfinementApplied || !facts.PrivateCopyUnchanged {
				t.Fatalf("source prerequisites: %+v", facts)
			}
			home, err := throwaway.Create(w.Path())
			if err != nil {
				t.Fatal(err)
			}
			homePath := physical(home.Path())
			if err := os.Mkdir(filepath.Join(homePath, ".pql-tmp"), 0700); err != nil {
				t.Fatal(err)
			}
			before, err := throwaway.SnapshotHomeStandalone(homePath)
			if err != nil {
				t.Fatal(err)
			}
			key := observe.Key{"words": plan.Array{"remove"}, "offline_args": plan.Array{}, "env": plan.Array{}, "refusal": plan.Object{"command": plan.Array{"remove"}, "role": "unconfirmed", "env": digests}}
			run, err := source.Observe(key, observe.Spec{HomePath: homePath, Before: before, BudgetSeconds: 10})
			if err != nil {
				t.Fatal(err)
			}
			if run.End != (observe.End{}) || run.Markers != (observe.Markers{Confinement: true}) || run.StdoutCut || run.StderrCut || run.OutputCutAfterExit || len(run.Stderr) != 0 {
				t.Fatalf("invalid confined run: end=%+v markers=%+v stderr=%q", run.End, run.Markers, run.Stderr)
			}
			output := string(run.Stdout)
			if !strings.HasPrefix(output, "fd_closed=true\n") {
				t.Fatalf("program did not report its environment: %q", output)
			}
			entries := strings.Split(strings.TrimPrefix(output, "fd_closed=true\n"), "\x00")
			if !slices.Contains(entries, "LANG=C") {
				t.Fatalf("missing environment control: %q", entries)
			}
			var got []string
			for _, entry := range entries {
				if strings.HasPrefix(entry, "SYNTHETIC_REFUSAL=") || strings.HasPrefix(entry, "OFFLINE_ONLY=") {
					got = append(got, entry)
				}
			}
			want := []string{}
			if declared {
				want = []string{"SYNTHETIC_REFUSAL=declared_value"}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("delivered environment=%q want %q", got, want)
			}
		})
	}
}
