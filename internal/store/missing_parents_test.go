package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMissingStoreParents(t *testing.T) {
	// QE17: a fresh account needs no pre-created application-support directory.
	parent := t.TempDir()
	root := filepath.Join(parent, "config", "application", "pql")
	if _, err := New(root); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(parent, "config"), filepath.Join(parent, "config", "application"), root} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0700 {
			t.Fatalf("directory mode: %o", info.Mode().Perm())
		}
	}
}

func TestMissingParentsPreserveStoreRefusals(t *testing.T) {
	for _, kind := range []string{"link", "mode", "file", "dangling"} {
		t.Run(kind, func(t *testing.T) {
			parent := t.TempDir()
			if _, err := New(filepath.Join(parent, "valid")); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(parent, "target")
			root := filepath.Join(parent, "pql")
			switch kind {
			case "link":
				if err := os.Mkdir(target, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, root); err != nil {
					t.Fatal(err)
				}
			case "dangling":
				if err := os.Symlink(target, root); err != nil {
					t.Fatal(err)
				}
			case "mode":
				if err := os.Mkdir(root, 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(root, 0755); err != nil {
					t.Fatal(err)
				}
			case "file":
				if err := os.WriteFile(root, []byte("foreign"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := New(root)
			if err == nil {
				t.Fatal("unsafe store accepted")
			}
			switch kind {
			case "link":
				if err.Error() != "store directory must not contain links" {
					t.Fatal("wrong refusal", err)
				}
			case "mode", "file":
				if err.Error() != "store directory must have mode 0700" {
					t.Fatal("wrong refusal", err)
				}
			case "dangling":
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatal("wrong refusal", err)
				}
			}
			if kind == "dangling" {
				if _, err := os.Lstat(target); !os.IsNotExist(err) {
					t.Fatal("followed dangling store link", err)
				}
			}
		})
	}
}
