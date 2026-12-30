package throwaway

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

func cleanupACLBytes(t *testing.T, name string) []byte {
	t.Helper()
	path, err := unix.BytePtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	attrs := unix.Attrlist{Bitmapcount: 5, Commonattr: unix.ATTR_CMN_EXTENDED_SECURITY}
	var data [4096]byte
	//lint:ignore SA1019 x/sys has no getattrlist wrapper.
	_, _, errno := syscall.Syscall6(unix.SYS_GETATTRLIST, uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), unix.FSOPT_NOFOLLOW, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	size := int(binary.LittleEndian.Uint32(data[:]))
	if size < 12 || size > len(data) {
		t.Fatalf("ACL length %d", size)
	}
	return append([]byte(nil), data[:size]...)
}

func TestCleanupAccessRightsProduct(t *testing.T) {
	rights := []string{"list", "search", "readattr", "readsecurity", "delete", "delete_child"}
	combinations := append([]string(nil), rights...)
	for i, a := range rights {
		for _, b := range rights[i+1:] {
			combinations = append(combinations, a+","+b)
		}
	}
	for _, deny := range combinations {
		for _, target := range []string{"file", "directory", "hidden", "parent_and_hidden", "run"} {
			t.Run(strings.ReplaceAll(deny, ",", "_")+"_"+target, func(t *testing.T) {
				base := t.TempDir()
				w, err := Create(base)
				if err != nil {
					t.Fatal(err)
				}
				home, err := w.LiveHome("")
				if err != nil {
					t.Fatal(err)
				}
				dir := filepath.Join(home, "locked")
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				leaf := filepath.Join(dir, "hidden")
				if err := os.WriteFile(leaf, []byte("synthetic"), 0600); err != nil {
					t.Fatal(err)
				}
				outside := filepath.Join(base, "outside")
				if err := os.WriteFile(outside, []byte("outside"), 0400); err != nil {
					t.Fatal(err)
				}
				if err := unix.Chflags(outside, unix.UF_HIDDEN); err != nil {
					t.Fatal(err)
				}
				proofChmod(t, "+a", "everyone allow read", outside)
				if err := os.Link(outside, filepath.Join(home, "outside_link")); err != nil {
					t.Fatal(err)
				}
				before, err := os.Lstat(outside)
				if err != nil {
					t.Fatal(err)
				}
				acl := cleanupACLBytes(t, outside)
				// Unlock named test entries in ancestor order, even if Remove fails.
				t.Cleanup(func() {
					for _, name := range []string{w.Path(), filepath.Dir(home), home, dir, leaf, outside} {
						proofChmodIfPresent(t, name)
					}
					if err := w.Remove(); err != nil {
						t.Error(err)
					}
				})
				locked := leaf
				if target == "run" {
					locked = w.Path()
				}
				if target == "directory" {
					locked = dir
				}
				if target == "file" {
					locked = filepath.Join(home, "file")
					if err := os.WriteFile(locked, []byte("synthetic"), 0600); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { proofChmodIfPresent(t, locked) })
				}
				proofChmod(t, "+a", "everyone deny "+deny, locked)
				if target == "parent_and_hidden" {
					proofChmod(t, "+a", "everyone deny "+deny, dir)
				}
				if err := w.Remove(); err != nil {
					t.Fatalf("remove: %v", err)
				}
				if _, err := os.Lstat(w.Path()); !os.IsNotExist(err) {
					t.Fatalf("workspace remains: %v", err)
				}
				after, err := os.Lstat(outside)
				if err != nil {
					t.Fatal(err)
				}
				if after.Mode() != before.Mode() || statFlags(t, after) != statFlags(t, before) || !bytes.Equal(acl, cleanupACLBytes(t, outside)) {
					t.Fatal("outside metadata changed")
				}
			})
		}
	}
}

func proofChmodIfPresent(t *testing.T, name string) {
	t.Helper()
	// A missing entry has nothing to reset. Access-denied entries still need reset.
	if _, err := os.Lstat(name); os.IsNotExist(err) {
		return
	}
	if err := unix.Chflags(name, 0); err != nil && !os.IsNotExist(err) {
		t.Error(err)
	}
	parent, err := unix.Open(filepath.Dir(name), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if err != nil {
		t.Error(err)
		return
	}
	err = clearCleanupSecurity(func(data unsafe.Pointer, size uintptr) error {
		return setattrAt(parent, filepath.Base(name), unix.ATTR_CMN_EXTENDED_SECURITY, data, size)
	})
	err = errors.Join(err, unix.Close(parent))
	if err != nil {
		t.Error(err)
		return
	}
	if err := unix.Chflags(name, 0); err != nil && !os.IsNotExist(err) {
		t.Error(err)
	}
	if err := os.Chmod(name, 0700); err != nil && !os.IsNotExist(err) {
		t.Error(err)
	}
}

func TestCleanupSharedLockedFilePreservesOutside(t *testing.T) {
	for _, lock := range []string{"acl", "immutable"} {
		t.Run(lock, func(t *testing.T) {
			base := t.TempDir()
			if err := os.Chmod(base, 0700); err != nil {
				t.Fatal(err)
			}
			w, err := Create(base)
			if err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(base, "outside")
			if err := os.WriteFile(outside, []byte("outside"), 0400); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(w.Path(), "link")
			if err := os.Link(outside, link); err != nil {
				t.Fatal(err)
			}
			sibling := filepath.Join(w.Path(), "sibling")
			if err := os.WriteFile(sibling, []byte("remove me"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				proofChmodIfPresent(t, outside)
				if err := w.Remove(); err != nil {
					t.Error(err)
				}
			})
			if lock == "acl" {
				proofChmod(t, "+a", "everyone deny delete", outside)
			} else if err := unix.Chflags(outside, unix.UF_IMMUTABLE); err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(outside)
			if err != nil {
				t.Fatal(err)
			}
			acl := cleanupACLBytes(t, outside)
			err = w.Remove()
			if err == nil || !strings.Contains(err.Error(), "link") {
				t.Fatalf("cleanup must name retained link: %v", err)
			}
			if _, err := os.Lstat(sibling); !os.IsNotExist(err) {
				t.Fatalf("sibling retained: %v", err)
			}
			if _, err := os.Lstat(link); err != nil {
				t.Fatalf("link missing: %v", err)
			}
			after, err := os.Lstat(outside)
			if err != nil {
				t.Fatal(err)
			}
			if before.Mode() != after.Mode() || statFlags(t, before) != statFlags(t, after) || !bytes.Equal(acl, cleanupACLBytes(t, outside)) {
				t.Fatal("shared metadata changed")
			}
		})
	}
}

// The caller's parent is outside the cleanup boundary even on failure and sweep.
func TestCleanupPreservesCallerParent(t *testing.T) {
	for _, operation := range []string{"remove", "failed", "sweep", "child", "kept", "kept_sweep"} {
		t.Run(operation, func(t *testing.T) {
			base := t.TempDir()
			if err := os.Chmod(base, 0700); err != nil {
				t.Fatal(err)
			}
			w, err := Create(base)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				proofChmodIfPresent(t, base)
				proofChmodIfPresent(t, w.Path())
				if err := w.Remove(); err != nil && !errors.Is(err, os.ErrNotExist) {
					t.Error(err)
				}
			})
			if operation == "sweep" || operation == "kept_sweep" {
				if err := w.Publish(Process{PID: 12345, StartTime: "synthetic"}); err != nil {
					t.Fatal(err)
				}
			}
			if operation == "kept" || operation == "kept_sweep" {
				if err := os.WriteFile(filepath.Join(w.Path(), "started-sets.json"), []byte("[]"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if operation == "kept" || operation == "kept_sweep" {
				proofChmod(t, "+a", "everyone deny delete_child", w.Path())
			}
			if operation == "failed" {
				proofChmod(t, "+a", "everyone deny delete_child", base)
			}
			proofChmod(t, "+a", "everyone allow read", base)
			if err := unix.Chflags(base, unix.UF_HIDDEN); err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(base)
			if err != nil {
				t.Fatal(err)
			}
			acl := cleanupACLBytes(t, base)
			switch operation {
			case "sweep", "kept_sweep":
				err = Sweep(base, func(int) (string, error) { return "", os.ErrNotExist })
			case "child":
				var child *Workspace
				child, err = Create(w.Path())
				if err == nil {
					child.parent = w
					err = child.Remove()
				}
				if err == nil {
					err = w.Remove()
				}
			default:
				err = w.Remove()
			}
			if operation == "failed" {
				if err == nil {
					t.Fatal("expected parent's delete_child denial")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			after, err := os.Lstat(base)
			if err != nil {
				t.Fatal(err)
			}
			if before.Mode() != after.Mode() || statFlags(t, before) != statFlags(t, after) || !bytes.Equal(acl, cleanupACLBytes(t, base)) {
				t.Fatal("caller parent metadata changed")
			}
		})
	}
}

func statFlags(t *testing.T, info os.FileInfo) uint32 {
	t.Helper()
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("no stat facts for %s", info.Name())
	}
	return st.Flags
}
