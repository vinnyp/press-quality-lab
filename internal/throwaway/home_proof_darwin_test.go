package throwaway

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func proofChmod(t *testing.T, args ...string) {
	t.Helper()
	pid, err := syscall.ForkExec("/bin/chmod", append([]string{"chmod"}, args...), &syscall.ProcAttr{Env: []string{"PATH=/bin:/usr/bin"}, Files: []uintptr{0, 1, 2}})
	if err != nil {
		t.Fatal(err)
	}
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil {
		t.Fatal(err)
	}
	if status != 0 {
		t.Fatalf("chmod %v: %v", args, status)
	}
}

func TestHomeMetadataDenialProof(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("metadata ACL proof requires a non-root user; root defeats the lock")
	}
	for _, deny := range []string{"readattr", "readsecurity"} {
		t.Run(deny, func(t *testing.T) {
			w, err := Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			home, err := w.LiveHome("")
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(home, "data")
			if err := os.WriteFile(file, []byte("synthetic seed"), 0600); err != nil {
				t.Fatal(err)
			}
			before, err := SnapshotHome(home, w)
			if err != nil {
				t.Fatal(err)
			}
			proofChmod(t, "+a", "everyone deny "+deny, file)
			t.Cleanup(func() {
				if _, err := os.Lstat(file); !os.IsNotExist(err) {
					proofChmod(t, "-N", file)
				}
				if err := w.Remove(); err != nil {
					t.Error(err)
				}
			})
			if _, err := os.Lstat(file); err == nil {
				t.Fatal("ACL did not deny metadata")
			}
			after, err := SnapshotHome(home, w)
			if err != nil {
				t.Fatal(err)
			}
			if !after.Unreadable || after.Incomplete || len(after.MissingMetadata) != 1 || after.MissingMetadata[0] != "data" {
				t.Fatalf("snapshot %+v", after)
			}
			for _, compare := range []func(HomeSnapshot, HomeSnapshot) ([]HomeDelta, bool){CompareHomes, CompareRefusalHomes} {
				changes, unreadable := compare(before, after)
				if !unreadable || len(changes) != 0 {
					t.Fatalf("unchanged unreadable file: %+v unreadable=%v", changes, unreadable)
				}
			}
			if err := w.Remove(); err != nil {
				t.Fatalf("cleanup must clear ACL before pathname stat: %v", err)
			}
			if _, err := os.Lstat(w.Path()); !os.IsNotExist(err) {
				t.Fatalf("cleanup left workspace: %v", err)
			}
		})
	}
}
