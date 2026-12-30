package throwaway

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRelayOwnership(t *testing.T) {
	for _, row := range []struct {
		uid, euid uint32
		allowed   bool
	}{{0, 501, true}, {501, 501, true}, {502, 501, false}} {
		if err := checkRelayOwnership(row.uid, row.euid); (err == nil) != row.allowed {
			t.Fatalf("%+v: %v", row, err)
		}
	}
}

func TestRelaySymlinkAfterLstat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pql-relay")
	if err := testexecfile.WriteFile(path, []byte("synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := directory.Close(); err != nil {
			t.Error(err)
		}
	}()
	file, err := openRelayAt(directory)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("pql-relay.original", path); err != nil {
		t.Fatal(err)
	}
	file, err = openRelayAt(directory)
	if err == nil {
		if closeErr := file.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal("swapped symlink followed")
	}
	if !errors.Is(err, syscall.ELOOP) {
		t.Fatal(err)
	}
}

func TestStageRelaySymlinkSwap(t *testing.T) {
	dir := t.TempDir()
	engine := filepath.Join(dir, "pql")
	relay := filepath.Join(dir, "pql-relay")
	for _, path := range []string{engine, relay} {
		if err := testexecfile.WriteFile(path, []byte("synthetic"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := w.StageRelay(engine); err != nil {
		t.Fatal("stage control", err)
	}
	_, err = w.stageRelay(engine, func() {
		if err := os.Rename(relay, relay+".original"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("pql-relay.original", relay); err != nil {
			t.Fatal(err)
		}
	})
	if !errors.Is(err, syscall.ELOOP) {
		t.Fatalf("StageRelay followed swapped symlink: %v", err)
	}
}

func TestRelayDescriptorCloseOnExec(t *testing.T) {
	dir := t.TempDir()
	if err := testexecfile.WriteFile(filepath.Join(dir, "pql-relay"), []byte("synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := directory.Close(); err != nil {
			t.Error(err)
		}
	}()
	file, err := openRelayAt(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	}()
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), syscall.F_GETFD, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	if flags&syscall.FD_CLOEXEC == 0 {
		t.Fatal("relay descriptor inheritable")
	}
}
