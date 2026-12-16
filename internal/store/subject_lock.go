package store

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

var ErrSubjectLocked = errors.New("subject_locked")

// SubjectLock keeps an advisory lock on the resolved subject-file path. The
// diagnostic file remains in the store after Close; its contents confer no lock.
type SubjectLock struct {
	file    *os.File
	Subject string
}

func (l *SubjectLock) Close() error {
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

// LockSubject takes the path's exclusive, nonblocking lock without reading any
// previous holder's diagnostic metadata. Only would-block means subject_locked.
func (s *Store) LockSubject(subject string) (*SubjectLock, error) {
	absolute, err := filepath.Abs(subject)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, err
	}
	return s.lockSubjectPath(resolved)
}

// LockTranscriptSubject resolves an existing subject, or uses its absolute path
// when it no longer exists. It shares live grades' lock namespace.
func (s *Store) LockTranscriptSubject(subject string) (*SubjectLock, error) {
	absolute, err := filepath.Abs(subject)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if errors.Is(err, os.ErrNotExist) {
		resolved = absolute
	} else if err != nil {
		return nil, err
	}
	return s.lockSubjectPath(resolved)
}

func (s *Store) lockSubjectPath(resolved string) (*SubjectLock, error) {
	dir := filepath.Join(s.root, "locks")
	if err := privateDirectory(dir); err != nil {
		return nil, err
	}
	name := filepath.Join(dir, fmt.Sprintf("%x", sha256.Sum256([]byte(resolved))))
	fd, err := syscall.Open(name, syscall.O_RDWR|syscall.O_CREAT|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), name)
	fail := func(err error) (*SubjectLock, error) { return nil, errors.Join(err, f.Close()) }
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return fail(ErrSubjectLocked)
		}
		return fail(err)
	}
	start, err := throwaway.ProcessStart(os.Getpid())
	if err != nil {
		return fail(err)
	}
	if err := f.Truncate(0); err != nil {
		return fail(err)
	}
	if _, err := fmt.Fprintf(f, "{\"pid\":%d,\"start\":%q}\n", os.Getpid(), start); err != nil {
		return fail(err)
	}
	return &SubjectLock{file: f, Subject: resolved}, nil
}
