package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// processStart spells a process's start as the engine does on Linux: the kernel
// start tick, the 22nd field of the process's stat record. The fake cannot
// import the engine's code, because a driver build copies this directory into a
// module of its own.
func processStart(pid int) (string, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", err
	}
	i := strings.LastIndexByte(string(b), ')')
	if i < 0 {
		return "", errors.New("invalid process stat")
	}
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 20 {
		return "", errors.New("short process stat")
	}
	return f[19], nil
}
