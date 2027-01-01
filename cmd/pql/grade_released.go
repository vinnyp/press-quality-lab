//go:build !scripted

package main

import "os"

func liveApprovalTerminal(f *os.File) bool { return liveTerminal(f) }
