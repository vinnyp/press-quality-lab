package throwaway

import (
	"os"
	"syscall"
)

func openRelayAt(directory *os.File) (*os.File, error) {
	fd, err := syscall.Openat(int(directory.Fd()), "pql-relay", syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "pql-relay"), nil
}
