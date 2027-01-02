package throwaway

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func syntheticMountDevice(f *os.File) (uint64, error) {
	d, err := fileDevice(f)
	if f.Name() == "mounted" {
		d++
	}
	return d, err
}

func TestSafetyDeviceInspection(t *testing.T) {
	// QH25: a foreign-device directory is visible but neither reset nor read.
	for _, operation := range []string{"snapshot", "scan", "comparison", "file"} {
		t.Run(operation, func(t *testing.T) {
			home := t.TempDir()
			mount := filepath.Join(home, "mounted")
			if err := os.Mkdir(mount, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(mount, "secret"), []byte("synthetic-secret"), 0400); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(mount, 0500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Chmod(mount, 0700); err != nil {
					t.Error(err)
				}
			})
			control, err := SnapshotHomeStandalone(home)
			if err != nil || control.Unreadable || len(control.Entries) != 2 || control.Entries[1].Digest == "" {
				t.Fatalf("same-device control %+v: %v", control, err)
			}
			if err := os.Chmod(mount, 0500); err != nil {
				t.Fatal(err)
			}
			h := defaultHomeHooks(openHomeFile)
			h.device = syntheticMountDevice
			chmod := h.chmod
			h.chmod = func(r *os.Root, n string, m os.FileMode) error {
				if n == "mounted" {
					t.Fatal("reset foreign device")
				}
				return chmod(r, n, m)
			}
			switch operation {
			case "snapshot", "comparison":
				got, err := snapshotHomeWith(home, h)
				if err != nil || !got.Unreadable || len(got.Entries) != 1 || got.Entries[0].Path != "mounted" {
					t.Fatalf("snapshot %+v: %v", got, err)
				}
				if operation == "comparison" {
					_, unreadable := CompareHomes(HomeSnapshot{}, got)
					if !unreadable {
						t.Fatal("comparison lost unreadable entry")
					}
				}
			case "scan":
				got, err := scanHomeWith(home, "", []ScanForm{{"plain", "synthetic-secret"}}, nil, nil, false, h, 100, 100)
				if err != nil || !got.Unreadable || len(got.Leaks) != 0 {
					t.Fatalf("scan %+v: %v", got, err)
				}
			case "file":
				root, err := os.OpenRoot(home)
				if err != nil {
					t.Fatal(err)
				}
				f, err := checkedHomeFile(root, "mounted", h)
				if f != nil {
					if e := f.Close(); e != nil {
						t.Error(e)
					}
				}
				if e := root.Close(); e != nil {
					t.Error(e)
				}
				if !errors.Is(err, errOtherDevice) {
					t.Fatalf("file guard: %v", err)
				}
			}
			info, err := os.Stat(mount)
			if err != nil || info.Mode().Perm() != 0500 {
				t.Fatalf("foreign mode: %v %v", info, err)
			}
		})
	}
}

func TestSafetyDeviceCleanup(t *testing.T) {
	// QE20: foreign-device failures leave their contents and remove siblings.
	for _, operation := range []string{"remove", "sweep", "durable"} {
		t.Run(operation, func(t *testing.T) {
			parent := t.TempDir()
			if err := os.Chmod(parent, 0700); err != nil {
				t.Fatal(err)
			}
			w, err := Create(parent)
			if err != nil {
				t.Fatal(err)
			}
			if err := w.Publish(Process{PID: 12345, StartTime: "synthetic-start"}); err != nil {
				t.Fatal(err)
			}
			mount := filepath.Join(w.Path(), "mounted")
			if err := os.Mkdir(mount, 0700); err != nil {
				t.Fatal(err)
			}
			sentinel := filepath.Join(mount, "kept")
			if err := os.WriteFile(sentinel, []byte("kept"), 0400); err != nil {
				t.Fatal(err)
			}
			sibling := filepath.Join(w.Path(), "sibling")
			if err := os.WriteFile(sibling, []byte("remove"), 0600); err != nil {
				t.Fatal(err)
			}
			if operation == "durable" {
				if err := os.WriteFile(filepath.Join(w.Path(), "started-sets.json"), []byte("[]"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if operation != "sweep" {
				err = w.remove(&budget{device: syntheticMountDevice, remaining: MaxWalkEntries, deadline: time.Now().Add(MaxWalkDuration), now: time.Now})
				// Check the protected contents before an error assertion can stop
				// the test: a cleanup error alone does not prove preservation.
				data, readErr := os.ReadFile(sentinel)
				if errors.Is(readErr, os.ErrNotExist) {
					t.Fatal("mounted file deleted")
				}
				if readErr != nil || string(data) != "kept" {
					t.Fatalf("foreign contents %q: %v", data, readErr)
				}
				if !errors.Is(err, errOtherDevice) {
					t.Fatalf("cleanup: %v", err)
				}
			} else {
				var report bytes.Buffer
				err = Sweep(parent, func(int) (string, error) { return "", os.ErrNotExist }, SweepOptions{device: syntheticMountDevice, Report: &report})
				if err != nil || !strings.Contains(report.String(), "mounted") {
					t.Fatalf("sweep %q: %v", report.String(), err)
				}
			}
			data, err := os.ReadFile(sentinel)
			if err != nil || string(data) != "kept" {
				t.Fatalf("foreign contents %q: %v", data, err)
			}
			if _, err := os.Stat(sibling); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("sibling left: %v", err)
			}
		})
	}
}
