package unconfined

import "golang.org/x/sys/unix"

// pipeHungUp distinguishes a closed writer from a live inherited writer after
// the drain deadline. Queued bytes do not hide the hangup.
func pipeHungUp(fd int) (bool, error) {
	for {
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		_, err := unix.Poll(fds, 0)
		if err == unix.EINTR {
			continue
		}
		return fds[0].Revents&unix.POLLHUP != 0, err
	}
}
