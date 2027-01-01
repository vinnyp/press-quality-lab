package main

import (
	"runtime/debug"

	"github.com/vinnyp/press-quality-lab/internal/ruleset"
)

func binaryCommit() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	return ruleset.BinaryCommit(*info)
}
