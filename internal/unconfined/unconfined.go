// Package unconfined starts approved subjects outside confinement.
package unconfined

import (
	"os"
	"syscall"
)

// Launcher starts a subject in its own session.
type Launcher struct{}

// Source holds the launcher for future live and replay observations.
type Source struct{ Launcher Launcher }

// Start starts path with an explicit environment and file descriptors.
// The caller owns waiting for the process and tracking its process group.
func (Launcher) Start(path string, args, env []string, files []*os.File) (*os.Process, error) {
	return os.StartProcess(path, args, &os.ProcAttr{Env: env, Files: files, Sys: &syscall.SysProcAttr{Setsid: true}})
}
