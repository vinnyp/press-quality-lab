package main

import (
	"errors"
	"os"
	"syscall"
)

// Poll briefly so a signal ends an approval wait without a blocked reader.
func approvalInputReady(f *os.File) (bool, error) {
	fd := int(f.Fd())
	var set syscall.FdSet
	if fd < 0 || fd >= len(set.Bits)*64 {
		return false, errors.New("approval descriptor out of range")
	}
	set.Bits[fd/64] |= 1 << uint(fd%64)
	timeout := syscall.Timeval{Usec: 50000}
	_, err := syscall.Select(fd+1, &set, nil, nil, &timeout)
	return set.Bits[fd/64]&(1<<uint(fd%64)) != 0, err
}
