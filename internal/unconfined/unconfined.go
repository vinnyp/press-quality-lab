// Package unconfined starts approved subjects outside confinement.
package unconfined

import (
	"os"
	"runtime"
	"strconv"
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

// Start is the dependency-footprint stub; Observe owns live invocation setup.
// It starts path with an explicit environment and file descriptors.
// The caller owns waiting for the process and tracking its process group.
func (l Launcher) Start(path string, args, env []string, files []*os.File) (*os.Process, error) {
	return l.StartInDirectory(path, "", args, env, files)
}

// StartInDirectory starts the approved process in the invocation's directory.
// The caller validates that directory against its workspace before launching.
func (Launcher) StartInDirectory(path, directory string, args, env []string, files []*os.File) (*os.Process, error) {
	if err := refuseRoot(os.Geteuid()); err != nil {
		return nil, err
	}
	if err := closeInherited(); err != nil {
		return nil, err
	}
	return os.StartProcess(path, args, &os.ProcAttr{Dir: directory, Env: env, Files: files, Sys: &syscall.SysProcAttr{Setsid: true}})
}

// closeInherited also covers descriptors inherited without FD_CLOEXEC. Go's
// own descriptors already have it. Nothing is closed in the engine itself.
func closeInherited() error {
	path := "/dev/fd"
	if runtime.GOOS == "linux" {
		path = "/proc/self/fd"
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		fd, err := strconv.Atoi(entry.Name())
		if err == nil && fd > 2 {
			syscall.CloseOnExec(fd)
		}
	}
	return nil
}
