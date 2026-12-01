package confine

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestPR16BuilderCallSite(t *testing.T) {
	// QH17, QH8, QE20: inspect the actual builder's bases and planned copies without starting them.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file := func(name string) string {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("synthetic "+name), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	launcher, binary, executable := file("launcher"), file("binary"), file("executable")
	second := file("second_executable")
	for _, placeholder := range []bool{false, true} {
		w, err := throwaway.BeginAt(filepath.Join(root, "runs"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := w.Remove(); err != nil {
				t.Error(err)
			}
		})
		var recorded []string
		w.PathCreated = func(path string) { recorded = append(recorded, path) }
		p := grade.Planned{Binary: grade.Executable{Path: binary, Digest: "planned_binary"}, Executables: map[string]grade.Executable{"comp": {Path: executable, Digest: "planned_executable"}, "second": {Path: second, Digest: "planned_second"}}}
		if placeholder {
			p.Binary = grade.Executable{}
		}
		built, err := BuildDarwinSource(p, grade.Host{}, w, launcher)
		if err != nil {
			t.Fatal(err)
		}
		s, ok := built.(*Source)
		if !ok {
			t.Fatalf("source %T", built)
		}
		if !placeholder {
			for _, c := range []privateCopy{s.copies.program, s.copies.programs[binary]} {
				if c.planned != "planned_binary" {
					t.Fatalf("binary digest %q", c.planned)
				}
			}
		}
		if s.copies.programs[executable].planned != "planned_executable" || s.copies.programs[second].planned != "planned_second" {
			t.Fatal("executable digest dropped")
		}
		wantSubject, wantCopy := binary, s.copies.program.path
		if placeholder {
			wantSubject = filepath.Join(w.Path(), "SUBJECT")
			wantCopy = wantSubject
			found := false
			for _, path := range recorded {
				found = found || path == wantSubject
			}
			if !found {
				t.Fatal("stand-in not recorded")
			}
		}
		gradeSubject, err := s.resolve(observe.Key{"words": []any{}, "offline_args": []any{}, "env": []any{}}, observe.Spec{})
		if err != nil {
			t.Fatal(err)
		}
		if placeholder && gradeSubject.Paths.Values["BIN"] != "" {
			t.Fatalf("placeholder BIN %q", gradeSubject.Paths.Values["BIN"])
		}
		if err := pr16SubjectCopy(gradeSubject.Paths.Values, s.copies.program.path); err != nil {
			t.Fatal(err)
		}
		if err := pr16LauncherPaths(gradeSubject.Paths.Values, s.copies.launcher.path); err != nil {
			t.Fatal(err)
		}

		// grade's base is captured by the bound resolver; a computation key exposes it before planned lookup refuses.
		gradeBase, resolveErr := s.resolve(observe.Key{"computation": []any{"/usr/bin/true"}}, observe.Spec{})
		if resolveErr == nil {
			t.Fatal("fixture unexpectedly has a planned computation")
		}
		if err := pr16LauncherPaths(gradeBase.Paths.Values, s.copies.launcher.path); err != nil {
			t.Fatal(err)
		}

		for _, base := range []Invocation{gradeBase, s.computation} {
			if base.Paths.Values["SUBJECT"] != wantSubject || base.Paths.Values["SUBJECT_COPY"] != wantCopy {
				t.Fatalf("wrong QH17 parameters %v", base.Paths.Values)
			}
		}
	}
}

func TestPR16SourceGuardWiring(t *testing.T) {
	// QO1: both entry points refuse before resolution for each missing fact and absent controls.
	base := observe.Controls{SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, ConfinementApplied: true, SelfTestPassed: true, PrivateCopyUnchanged: true}
	sentinel := errors.New("resolver reached")
	called := false
	resolve := func(observe.Key, observe.Spec) (Invocation, error) { called = true; return Invocation{}, sentinel }
	positive := &Source{product: "27.4", controls: &base, resolve: resolve}
	if err := positive.BeforeHome(); err != nil {
		t.Fatal(err)
	}
	if _, err := positive.Observe(nil, observe.Spec{}); !errors.Is(err, sentinel) || !called {
		t.Fatalf("positive %v %t", err, called)
	}
	for _, name := range []string{"SubjectVariant", "ComputationVariant", "Confinement", "SelfTest", "Copy", "Absent"} {
		t.Run(name, func(t *testing.T) {
			c := base
			switch name {
			case "SubjectVariant":
				c.SubjectVariant.Applied = false
			case "ComputationVariant":
				c.ComputationVariant.Applied = false
			case "Confinement":
				c.ConfinementApplied = false
			case "SelfTest":
				c.SelfTestPassed = false
			case "Copy":
				c.PrivateCopyUnchanged = false
			}
			s := &Source{controls: &c, resolve: resolve}
			if name == "Absent" {
				s.controls = nil
			}
			called = false
			check := func(err error) {
				var fault *grade.Error
				if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QO1" {
					t.Fatalf("refusal %v", err)
				}
			}
			check(s.BeforeHome())
			_, err := s.Observe(nil, observe.Spec{})
			check(err)
			if called {
				t.Fatal("resolver called")
			}
		})
	}
}

func TestHostSelfTestArchitecture(t *testing.T) {
	// QH9: the snapshot's arch, including unread, decides suite support.
	for _, row := range []struct {
		name, arch string
		unread     bool
	}{
		{"ARM64", "arm64", false}, {"Intel", "x86_64", false}, {"Unread", "", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "workspaces"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := w.Remove(); err != nil {
					t.Error(err)
				}
			}()
			launcher := filepath.Join(t.TempDir(), "launcher")
			if err := os.WriteFile(launcher, []byte("synthetic"), 0700); err != nil {
				t.Fatal(err)
			}
			launcher, err = filepath.EvalSymlinks(launcher)
			if err != nil {
				t.Fatal(err)
			}
			h := grade.Host{Architecture: "arm64"}
			if !row.unread {
				h.Arch = &row.arch
			}
			raw, err := BuildDarwinSource(grade.Planned{}, h, w, launcher)
			if err != nil {
				t.Fatal(err)
			}
			s, ok := raw.(*Source)
			if !ok {
				t.Fatalf("source type %T", raw)
			}
			if s.arch != row.arch {
				t.Fatalf("source arch %q want %q", s.arch, row.arch)
			}
			s.workspace, s.controlCopies = nil, nil
			_, err = s.runControlSuite()
			var unsupported *ErrSelfTestUnsupported
			if row.arch == "arm64" {
				if err == nil || errors.As(err, &unsupported) {
					t.Fatalf("arm64: %v", err)
				}
			} else if !errors.As(err, &unsupported) || unsupported.Architecture != row.arch {
				t.Fatalf("unsupported: %v", err)
			}
		})
	}
}
