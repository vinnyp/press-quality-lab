package throwaway

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func processFields(pid int) ([]string, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return nil, processLookupError(err)
	}
	i := strings.LastIndexByte(string(b), ')')
	if i < 0 {
		return nil, errors.New("invalid process stat")
	}
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 20 {
		return nil, errors.New("short process stat")
	}
	return f, nil
}

// ProcessStart returns the kernel start tick, independent of the process name.
func ProcessStart(pid int) (string, error) {
	f, err := processFields(pid)
	if err != nil {
		return "", err
	}
	return f[19], nil
}

// EndGroup ignores zombies, which cannot execute, while waiting for QH23.
func EndGroup(pid int) error {
	deadline := time.Now().Add(5 * time.Second)
	for {
		live, err := groupLive(pid)
		if err != nil {
			return err
		}
		if !live {
			return nil
		}
		killErr := syscall.Kill(-pid, syscall.SIGKILL)
		if killErr != nil && !errors.Is(killErr, syscall.ESRCH) && !errors.Is(killErr, syscall.EPERM) {
			return killErr
		}
		if time.Now().After(deadline) {
			return errors.Join(fmt.Errorf("process group %d did not end", pid), killErr)
		}
		time.Sleep(time.Millisecond)
	}
}

func openAt(dir int, name string, flags int, mode uint32) (int, error) {
	return syscall.Openat(dir, name, flags, mode)
}

func renameAt(fd int, from, to string) error { return syscall.Renameat(fd, from, fd, to) }

func unlinkAt(fd int, name string) error { return syscall.Unlinkat(fd, name) }

func groupLive(pid int) (bool, error) {
	return groupLiveAfterLeader(pid, processFields, scanGroup)
}

func scanGroup(pid int) (bool, error) {
	return scanGroupListings(pid, func() ([]int, error) {
		entries, err := os.ReadDir("/proc")
		if err != nil {
			return nil, err
		}
		var ids []int
		for _, entry := range entries {
			id, err := strconv.Atoi(entry.Name())
			if err == nil {
				ids = append(ids, id)
			}
		}
		return ids, nil
	}, processFields)
}
