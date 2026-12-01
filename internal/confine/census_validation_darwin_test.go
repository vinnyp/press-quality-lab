package confine

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"os"
	"path/filepath"
	"testing"
)

func TestCensusStartRequiresPermit(t *testing.T) {
	// No workspace: a missed permit guard returns the workspace error before any spawn.
	var copies Copies
	_, err := copies.Start(Invocation{Words: []string{CensusMode, "synthetic"}})
	if err == nil || err.Error() != "suite-only hidden invocation requires permit" {
		t.Fatalf("%v", err)
	}
}
func TestCensusRunValidation(t *testing.T) {
	w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "runs"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	}()
	newCopies := func() *Copies {
		c, err := NewCopies(w.Path(), "/bin/sh", "/bin/sh")
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	// A positive control reaches the injected start twice without executing a process.
	starts := 0
	start := func(_ *Copies, inv Invocation) (observe.Run, error) {
		starts++
		if err := permitInvocation(inv); err != nil {
			t.Fatal(err)
		}
		return observe.Run{Markers: observe.Markers{Confinement: true}, Stdout: []byte("attempt_census\ncensus rc=1 errno=0\n")}, nil
	}
	read := func(string) ([]byte, error) { return []byte(censusCatalogFixture), nil }
	if result, err := runCensusWithStart("synthetic", read, w, [2]*Copies{newCopies(), newCopies()}, Invocation{}, Invocation{Computation: true}, start); err != nil || !result.Passed || starts != 2 {
		t.Fatalf("positive %+v %v starts=%d", result, err, starts)
	}
	for _, name := range []string{"NilSubject", "NilComputation", "SamePair", "AliasedPair", "SwappedSubject", "SwappedComputation", "ChangedSubject", "ChangedComputation", "ChangedSubjectProgram", "ChangedComputationProgram"} {
		t.Run(name, func(t *testing.T) {
			cs := [2]*Copies{newCopies(), newCopies()}
			s := Invocation{}
			c := Invocation{Computation: true}
			want := "census workspace, copies and both profiles required"
			switch name {
			case "NilSubject":
				cs[0] = nil
			case "NilComputation":
				cs[1] = nil
			case "SamePair":
				cs[1] = cs[0]
			case "AliasedPair":
				clone := *cs[0]
				cs[1] = &clone
			case "SwappedSubject":
				s.Computation = true
			case "SwappedComputation":
				c.Computation = false
			case "ChangedSubject", "ChangedComputation", "ChangedSubjectProgram", "ChangedComputationProgram":
				i := 0
				if name == "ChangedComputation" || name == "ChangedComputationProgram" {
					i = 1
				}
				launcher, program := cs[i].CopyPaths()
				if name == "ChangedSubjectProgram" || name == "ChangedComputationProgram" {
					launcher = program
				}
				if err := os.WriteFile(launcher, []byte("changed"), 0700); err != nil {
					t.Fatal(err)
				}
				want = "census private copy changed"
			}
			starts = 0
			_, err := runCensusWithStart("synthetic", read, w, cs, s, c, start)
			if err == nil || err.Error() != want || starts != 0 {
				t.Fatalf("%v want %s", err, want)
			}
		})
	}
}

func TestCensusControlStartRefused(t *testing.T) {
	inv := selfTestInvocation(Invocation{Paths: Paths{Values: map[string]string{}}}, &throwaway.SelfTestFiles{}, nil)
	inv.Words = []string{CensusMode, "synthetic"}
	_, err := runControl(&Copies{}, inv)
	if err == nil || err.Error() != "suite-only hidden invocation requires permit" {
		t.Fatalf("%v", err)
	}
}
