package confine

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"testing"
)

// PrepareExecutableForTest uses the builder's copy path before any launch.
func PrepareExecutableForTest(w *throwaway.Workspace, copies *Copies, path, planned string) error {
	if err := canonicalExecutable(path); err != nil {
		return err
	}
	if _, exists := copies.programs[path]; exists {
		return nil
	}
	copy, err := makeCopy(w.Path(), path)
	if err != nil {
		return err
	}
	copy.planned = planned
	copies.programs[path] = copy
	w.RecordPath(copy.path)
	return nil
}

// NewSourceForTest is deliberately absent from a released binary.
func NewSourceForTest(w *throwaway.Workspace, copies, controls *Copies, subject, computation Invocation, resolve func(observe.Key, observe.Spec) (Invocation, error), afterWait func(observe.Spec) error) *Source {
	product, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		panic(err)
	}
	build, err := unix.Sysctl("kern.osversion")
	if err != nil {
		panic(err)
	}
	arch, err := unix.Sysctl("hw.machine")
	if err != nil {
		panic(err)
	}
	return &Source{arch: arch, product: product, build: build, workspace: w, copies: copies, controlCopies: controls, subject: subject, computation: computation, resolve: resolve, afterWait: afterWait}
}

func SourceControlsForTest(s *Source) (observe.Run, ControlFacts, string, string) {
	return s.controlProbe[0], s.controlFacts, s.product, s.build
}

func TestPrepareExecutablePlannedDigest(t *testing.T) {
	// QH8: parity's executable preparation preserves the planned digest check.
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "subject")
	if err := os.WriteFile(path, []byte("abc"), 0700); err != nil {
		t.Fatal(err)
	}
	w, err := throwaway.Create(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	copies := &Copies{programs: map[string]privateCopy{}}
	if err := PrepareExecutableForTest(w, copies, path, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"); err != nil {
		t.Fatal(err)
	}
	copy := copies.programs[path]
	if copy.planned != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" || !copy.unchanged() {
		t.Fatalf("planned=%q unchanged=%t", copy.planned, copy.unchanged())
	}
	stale := &Copies{programs: map[string]privateCopy{}}
	if err := PrepareExecutableForTest(w, stale, path, "wrong"); err != nil {
		t.Fatal(err)
	}
	if stale.programs[path].unchanged() {
		t.Fatal("copy ignored planned digest")
	}
}
