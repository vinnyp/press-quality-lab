package throwaway

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"
)

func TestPrepareRunCleanupPreservesReplacement(t *testing.T) {
	for _, timing := range []string{"Before", "AtOpen", "During"} {
		for _, denied := range []bool{false, true} {
			name := timing + map[bool]string{false: "Open", true: "Denied"}[denied]
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				path := filepath.Join(dir, "run")
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
				expected, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				root, err := os.OpenRoot(dir)
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := root.Close(); err != nil {
						t.Error(err)
					}
				}()
				t.Cleanup(func() {
					for _, p := range []string{path, path + "_original"} {
						if _, err := os.Lstat(p); os.IsNotExist(err) {
							continue
						}
						if err := syscall.Chflags(p, 0); err != nil {
							t.Error(err)
						}
						if out, err := exec.Command("/bin/chmod", "-N", p).CombinedOutput(); err != nil {
							t.Errorf("reset %v %s", err, out)
						}
						if err := os.Chmod(p, 0700); err != nil {
							t.Error(err)
						}
					}
				})
				var before syscall.Stat_t
				var aclBefore []byte
				swap := func(int, string) {
					if err := os.Rename(path, path+"_original"); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(path, "kept"), []byte("replacement"), 0600); err != nil {
						t.Fatal(err)
					}
					if err := os.Chmod(path, 0511); err != nil {
						t.Fatal(err)
					}
					if out, err := exec.Command("/bin/chmod", "+a", "everyone deny add_file", path).CombinedOutput(); err != nil {
						t.Fatalf("acl: %v %s", err, out)
					}
					if err := syscall.Chflags(path, 2); err != nil {
						t.Fatal(err)
					}
					if err := syscall.Lstat(path, &before); err != nil {
						t.Fatal(err)
					}
					aclBefore, err = exec.Command("/bin/ls", "-lde", path).Output()
					if err != nil {
						t.Fatal(err)
					}
				}
				b := &budget{remaining: 100, deadline: time.Now().Add(time.Second * 5), now: time.Now}
				if timing == "During" {
					b.beforeCleanupChange = swap
					if denied {
						if err := os.Chmod(path, 0000); err != nil {
							t.Fatal(err)
						}
					}
				} else if timing == "AtOpen" {
					b.beforeCleanupOpen = swap
				} else {
					swap(0, "")
				}
				err = prepareRunCleanup(root, "run", expected, b)
				if timing != "During" && !errors.Is(err, errHomeUnreadable) {
					t.Fatalf("identity error: %v", err)
				}
				if timing == "During" && !denied && err != nil {
					t.Fatal(err)
				}
				if timing == "During" && denied && !errors.Is(err, errHomeUnreadable) {
					t.Fatalf("fallback identity error: %v", err)
				}
				var after syscall.Stat_t
				if err := syscall.Lstat(path, &after); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(before, after) {
					t.Fatalf("replacement metadata changed:\nbefore %+v\nafter %+v", before, after)
				}
				aclAfter, err := exec.Command("/bin/ls", "-lde", path).Output()
				if err != nil {
					t.Fatal(err)
				}
				if string(aclBefore) != string(aclAfter) {
					t.Fatalf("ACL changed: %s -> %s", aclBefore, aclAfter)
				}
				data, err := os.ReadFile(filepath.Join(path, "kept"))
				if err != nil || string(data) != "replacement" {
					t.Fatalf("content %q %v", data, err)
				}
			})
		}
	}
}
