// Package unconfined starts approved subjects outside confinement.
package unconfined

import (
	"os"
	"syscall"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// Launcher starts a subject in its own session.
type Launcher struct{}

// Source holds the launcher for future live and replay observations.
type Source struct {
	Launcher        Launcher
	Workspace       *throwaway.Workspace
	KnownFastWithin bool
	effectiveUID    func() int
}

// Start starts path with an explicit environment and file descriptors.
// The caller owns waiting for the process and tracking its process group.
func (Launcher) Start(path string, args, env []string, files []*os.File) (*os.Process, error) {
	if err := refuseRoot(os.Geteuid()); err != nil {
		return nil, err
	}
	return os.StartProcess(path, args, &os.ProcAttr{Env: env, Files: files, Sys: &syscall.SysProcAttr{Setsid: true}})
}
