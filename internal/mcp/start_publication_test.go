package mcp

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type countingLauncher struct {
	Launcher
	starts int
}

func (l *countingLauncher) StartInDirectory(path, directory string, args, env []string, files []*os.File) (*os.Process, error) {
	l.starts++
	return l.Launcher.StartInDirectory(path, directory, args, env, files)
}

func TestFirstStartPublicationRefused(t *testing.T) {
	for _, phase := range []string{"Control", "First", "Later"} {
		t.Run(phase, func(t *testing.T) {
			o := options(t, "known_good")
			if phase == "Later" {
				earlier := start(t, o)
				if err := earlier.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if phase != "Control" {
				if err := os.WriteFile(filepath.Join(o.Workspace.Path(), ".process-pending"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			launcher := &countingLauncher{Launcher: o.Launcher}
			o.Launcher = launcher
			c, a, err := Start(o)
			if c != nil {
				defer func() {
					if err := c.Close(); err != nil {
						t.Error(err)
					}
				}()
			}
			if phase == "First" {
				if !errors.Is(err, os.ErrExist) || c != nil || launcher.starts != 0 {
					t.Fatalf("first start: client_returned=%v launches=%d error=%v", c != nil, launcher.starts, err)
				}
			} else if err != nil || a.Kind != "result" || launcher.starts != 1 {
				t.Fatalf("allowed start: answer=%+v launches=%d error=%v", a, launcher.starts, err)
			}
		})
	}
}
