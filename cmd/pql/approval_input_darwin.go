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
	if fd < 0 || fd >= len(set.Bits)*32 {
		return false, errors.New("approval descriptor out of range")
	}
	set.Bits[fd/32] |= 1 << uint(fd%32)
	timeout := syscall.Timeval{Usec: 50000}
	err := syscall.Select(fd+1, &set, nil, nil, &timeout)
	return set.Bits[fd/32]&(1<<uint(fd%32)) != 0, err
}
