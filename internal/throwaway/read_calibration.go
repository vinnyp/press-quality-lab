package throwaway

import (
	"errors"
	"io"
	"os"
	"time"
)

// CalibrateRead measures access-time movement on the workspace's own volume.
func (w *Workspace) CalibrateRead() (bool, error) {
	return w.calibrateRead(InspectFile)
}

func (w *Workspace) calibrateRead(inspect func(string) (FileFacts, error)) (_ bool, err error) {
	f, err := os.CreateTemp(w.path, "read-control-")
	if err != nil {
		return false, err
	}
	name := f.Name()
	w.RecordPath(name)
	defer func() { err = errors.Join(err, f.Close()) }()
	if _, err := f.WriteString("calibration_value\n"); err != nil {
		return false, err
	}
	modified := time.Now().Add(-time.Hour)
	if err := os.Chtimes(name, modified.Add(-24*time.Hour), modified); err != nil {
		return false, err
	}
	before, err := inspect(name)
	if err != nil {
		return false, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	if _, err := io.Copy(io.Discard, f); err != nil {
		return false, err
	}
	after, err := inspect(name)
	if err != nil {
		return false, err
	}
	return after.Access.After(before.Access), nil
}
