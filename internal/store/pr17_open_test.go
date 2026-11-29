package store

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestPR17OpenedBaseline(t *testing.T) {
	// QE17: flags prevent link/FIFO races and fstat checks the descriptor, including its mode.
	for _, name := range []string{"Flags", "Mode", "Directory", "FIFO"} {
		t.Run(name, func(t *testing.T) {
			// QE17: the normal private regular descriptor is a positive control.
			path := filepath.Join(t.TempDir(), "baseline.json")
			if err := os.WriteFile(path, []byte("bytes"), 0600); err != nil {
				t.Fatal(err)
			}
			f, err := openBaselineWith(path, os.OpenFile)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			f, err = openBaselineWith(path, func(p string, flags int, mode os.FileMode) (*os.File, error) {
				if flags&syscall.O_NOFOLLOW == 0 || flags&syscall.O_NONBLOCK == 0 {
					t.Fatal("missing safe open flags", flags)
				}
				switch name {
				case "Mode":
					if err := os.Chmod(p, 0644); err != nil {
						t.Fatal(err)
					}
				case "Directory":
					directory := filepath.Join(filepath.Dir(p), "directory")
					if err := os.Mkdir(directory, 0600); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() {
						if err := os.Chmod(directory, 0700); err != nil {
							t.Error(err)
						}
					})
					return os.Open(directory)
				case "FIFO":
					fifo := filepath.Join(filepath.Dir(p), "fifo")
					if err := syscall.Mkfifo(fifo, 0600); err != nil {
						t.Fatal(err)
					}
					return os.OpenFile(fifo, os.O_RDONLY|syscall.O_NONBLOCK, 0)
				}
				return os.OpenFile(p, flags, mode)
			})
			if name == "Flags" {
				if err != nil {
					t.Fatal(err)
				}
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
				return
			}
			if f != nil {
				if e := f.Close(); e != nil {
					t.Fatal(e)
				}
			}
			if err == nil || err.Error() != "baseline must be a regular file with mode 0600" {
				t.Fatal(err)
			}
		})
	}
}
