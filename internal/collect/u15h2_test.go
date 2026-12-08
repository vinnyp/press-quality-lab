package collect

import (
	"errors"
	"os"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type failingMCPClose struct {
	fake
	failure error
}

func (s *failingMCPClose) CloseMCP() error { return s.failure }
func TestHomeCloseAfterMCPFailure(t *testing.T) {
	w, err := throwaway.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("synthetic close failure")
	s := &homeSource{source: &failingMCPClose{failure: failure}, workspace: w}
	err = s.close()
	if !errors.Is(err, failure) {
		t.Fatalf("lost close error: %v", err)
	}
	if _, err := os.Stat(w.Path()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("workspace retained: %v", err)
	}
}

func TestHomeCloseJoinsFailures(t *testing.T) {
	parent := t.TempDir()
	w, err := throwaway.Create(parent)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(w.Path()); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(parent); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("synthetic close failure")
	s := &homeSource{source: &failingMCPClose{failure: failure}, workspace: w}
	err = s.close()
	if !errors.Is(err, failure) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("errors not joined: %v", err)
	}
}
