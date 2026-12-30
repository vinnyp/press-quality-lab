// Package testexecfile writes executable fixtures without exposing a writable
// descriptor to a concurrently forked child. It is for test helpers only.
package testexecfile

import (
	"os"
	"syscall"
)

// WriteFile holds the fork lock from open through close, including error paths.
// Close-on-exec alone leaves a window between fork and exec on Linux in which
// the child holds the executable open for writing (ETXTBSY).
func WriteFile(name string, data []byte, mode os.FileMode) error {
	return withForkLock(func() error { return os.WriteFile(name, data, mode) })
}

func withForkLock(write func() error) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return write()
}
