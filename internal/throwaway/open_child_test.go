package throwaway

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenChildBoundary(t *testing.T) {
	// QL55/QL25: the descriptor-relative primitive accepts one child only.
	parent := t.TempDir()
	rootDir := filepath.Join(parent, "root")
	if err := os.Mkdir(rootDir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(rootDir, "regular"), filepath.Join(parent, "outside")} {
		if err := os.WriteFile(path, []byte("same bytes"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("regular", filepath.Join(rootDir, "link")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	f, err := OpenChild(root, "regular", os.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 10)
	n, err := f.Read(data)
	closeErr := f.Close()
	if err != nil || closeErr != nil || string(data[:n]) != "same bytes" {
		t.Fatal(string(data[:n]), err, closeErr)
	}
	for _, name := range []string{"link", "../outside"} {
		f, err := OpenChild(root, name, os.O_RDONLY)
		if err == nil {
			if e := f.Close(); e != nil {
				t.Fatal(e)
			}
			t.Fatal("opened", name)
		}
	}
}
