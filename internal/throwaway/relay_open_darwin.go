package throwaway

import (
	"golang.org/x/sys/unix"
	"os"
	"runtime"
)

func openRelayAt(directory *os.File) (*os.File, error) {
	fd, err := unix.Openat(int(directory.Fd()), "pql-relay", unix.O_CLOEXEC|unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	runtime.KeepAlive(directory)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "pql-relay"), nil
}
