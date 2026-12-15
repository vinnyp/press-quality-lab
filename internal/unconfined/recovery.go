package unconfined

import (
	"errors"
	"os"
	"syscall"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// StopOrphan stops a recorded group only while its leader still has the recorded
// kernel start identity. Missing or reused leaders cannot confirm the orphan.
func StopOrphan(pgid uint64, start string) (bool, error) {
	return stopOrphan(pgid, start, throwaway.ProcessStart, throwaway.EndSteeringGroup)
}

func stopOrphan(pgid uint64, start string, identity func(int) (string, error), end func(int) error) (bool, error) {
	if pgid <= 1 || uint64(int(pgid)) != pgid || int(pgid) < 0 || int(pgid) == syscall.Getpgrp() {
		return false, nil
	}
	current, err := identity(int(pgid))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if err != nil || current != start {
		return false, nil
	}
	if err := end(int(pgid)); err != nil {
		return false, err
	}
	return true, nil
}
