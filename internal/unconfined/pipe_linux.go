package unconfined

import (
	"errors"
	"syscall"
)

// pipeHungUp uses epoll so Linux needs neither x/sys nor a fixed-size fd set.
func pipeHungUp(fd int) (hungUp bool, err error) {
	poll, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, syscall.Close(poll)) }()
	if err = syscall.EpollCtl(poll, syscall.EPOLL_CTL_ADD, fd, &syscall.EpollEvent{Events: syscall.EPOLLIN | syscall.EPOLLHUP, Fd: int32(fd)}); err != nil {
		return false, err
	}
	events := make([]syscall.EpollEvent, 1)
	for {
		n, e := syscall.EpollWait(poll, events, 0)
		if e == syscall.EINTR {
			continue
		}
		return n > 0 && events[0].Events&syscall.EPOLLHUP != 0, e
	}
}
