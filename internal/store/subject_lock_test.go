package store

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSubjectLockExclusive(t *testing.T) {
	root := filepath.Join(t.TempDir(), "store")
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	subject := filepath.Join(t.TempDir(), "subject.json")
	if err := os.WriteFile(subject, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	link := subject + ".link"
	if err := os.Symlink(subject, link); err != nil {
		t.Fatal(err)
	}
	first, err := s.LockSubject(subject)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := first.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, path := range []string{subject, link} {
		second, err := s.LockSubject(path)
		if second != nil {
			if closeErr := second.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		}
		if !errors.Is(err, ErrSubjectLocked) {
			t.Fatalf("held subject lock: got %v, want subject_locked", err)
		}
	}
}

func TestSubjectLockKilledHolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "store")
	subject := filepath.Join(t.TempDir(), "subject.json")
	if err := os.WriteFile(subject, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSubjectLockHolder$", "--", root, subject)
	ready, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := input.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
	}()
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
				t.Error(err)
			}
			if err := cmd.Wait(); err != nil {
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) {
					t.Error(err)
				}
			}
		}
	}()
	var b [1]byte
	if _, err := io.ReadFull(ready, b[:]); err != nil || b[0] != 'R' {
		t.Fatalf("holder readiness: %q %v", b, err)
	}
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.LockSubject(subject)
	if other != nil {
		if closeErr := other.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}
	if !errors.Is(err, ErrSubjectLocked) {
		t.Fatalf("live holder lock: %v", err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("holder was not killed")
	}
	lock, err := s.LockSubject(subject)
	if err != nil {
		t.Fatalf("dead holder retained lock: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSubjectLockHolder(t *testing.T) {
	args := os.Args
	if len(args) < 4 || args[len(args)-3] != "--" {
		return
	}
	s, err := New(args[len(args)-2])
	if err != nil {
		t.Fatal(err)
	}
	lock, err := s.LockSubject(args[len(args)-1])
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lock.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := os.Stdout.Write([]byte("R")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		t.Fatal(err)
	}
}
