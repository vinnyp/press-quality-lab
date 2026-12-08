package throwaway

import (
	"errors"
	"os"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestProcessExitedLookupError(t *testing.T) {
	for _, row := range []struct{ source, want error }{{syscall.ESRCH, os.ErrNotExist}, {syscall.EPERM, syscall.EPERM}} {
		exited, err := processExitedFrom(1, func(string, ...int) ([]unix.KinfoProc, error) { return nil, row.source })
		if exited || !errors.Is(err, row.want) {
			t.Fatalf("lookup %v: %v %v", row.source, exited, err)
		}
	}
}
