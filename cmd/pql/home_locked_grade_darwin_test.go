package main

import "syscall"

func lockedGradeFlags(path string, flags int) error { return syscall.Chflags(path, flags) }
