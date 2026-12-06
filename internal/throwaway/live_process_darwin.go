package throwaway

import (
	"fmt"
	"golang.org/x/sys/unix"
	"os"
)

func ProcessExited(pid int) (bool, error) {
	return processExitedFrom(pid, unix.SysctlKinfoProcSlice)
}

func processExitedFrom(pid int, lookup func(string, ...int) ([]unix.KinfoProc, error)) (bool, error) {
	procs, err := lookup("kern.proc.pid", pid)
	if err != nil {
		return false, processLookupError(err)
	}
	if len(procs) == 0 {
		return false, os.ErrNotExist
	}
	if len(procs) != 1 {
		return false, fmt.Errorf("leader identity unavailable")
	}
	return procs[0].Proc.P_stat == 5, nil
}
