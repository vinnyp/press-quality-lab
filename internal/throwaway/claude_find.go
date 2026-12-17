package throwaway

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// ClaudeUnavailable is an LS15 executable-resolution failure.
type ClaudeUnavailable struct{ Reason string }

func (e *ClaudeUnavailable) Error() string { return "claude unavailable: " + e.Reason }

// FindClaude searches only absolute PATH entries supplied by the caller.
func FindClaude(pathValue string) (string, error) {
	for _, directory := range filepath.SplitList(pathValue) {
		if !filepath.IsAbs(directory) {
			continue
		}
		candidate := filepath.Join(directory, "claude")
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() || info.Mode().Perm()&0111 == 0 {
			continue
		}
		if err := syscall.Access(candidate, 1); err != nil {
			continue
		}
		resolved, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			return "", &ClaudeUnavailable{err.Error()}
		}
		if !info.Mode().IsRegular() {
			return "", &ClaudeUnavailable{"not a regular file"}
		}
		in, err := openClaudeFile(resolved)
		if err != nil {
			return "", &ClaudeUnavailable{err.Error()}
		}
		var prefix [2]byte
		_, readErr := io.ReadFull(in, prefix[:])
		if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
			readErr = nil
		}
		err = errors.Join(in.Close(), readErr)
		if err != nil {
			return "", &ClaudeUnavailable{err.Error()}
		}
		if string(prefix[:]) == "#!" {
			return "", &ClaudeUnavailable{"scripts are not supported"}
		}
		return resolved, nil
	}
	return "", &ClaudeUnavailable{"no executable claude on PATH"}
}

func openClaudeFile(path string) (in *os.File, err error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	in, err = OpenChild(root, filepath.Base(path), syscall.O_RDONLY)
	if err != nil {
		return nil, err
	}
	info, err := in.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.Join(err, in.Close(), fmt.Errorf("claude file is not regular"))
	}
	return in, nil
}

// DigestClaude hashes a regular executable without following its final name.
func DigestClaude(path string) (sum [32]byte, err error) {
	in, err := openClaudeFile(path)
	if err != nil {
		return sum, err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	h := sha256.New()
	if _, err = io.Copy(h, in); err != nil {
		return sum, err
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}
