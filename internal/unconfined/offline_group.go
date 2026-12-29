package unconfined

import (
	"errors"
	"syscall"
	"time"
)

// offlineGroupExists includes zombies, unlike live grading's liveness query.
// The caller has already collected the leader before consulting it.
func offlineGroupExists(pid int) (bool, error) {
	err := syscall.Kill(-pid, 0)
	if errors.Is(err, syscall.ESRCH) {
		return false, nil
	}
	if errors.Is(err, syscall.EPERM) {
		return true, nil
	}
	return err == nil, err
}

func waitOfflineGroup(pid int, deadline time.Time, exists func(int) (bool, error)) (bool, error) {
	for {
		left, err := exists(pid)
		if err != nil || !left {
			return false, err
		}
		if !time.Now().Before(deadline) {
			return true, nil
		}
		time.Sleep(time.Millisecond)
	}
}
