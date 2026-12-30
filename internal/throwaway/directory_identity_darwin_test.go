package throwaway

import (
	"os/exec"
	"reflect"
	"syscall"
	"testing"
)

func protectReplacement(t *testing.T, path string) func() {
	t.Helper()
	if out, err := exec.Command("/bin/chmod", "+a", "everyone deny add_file", path).CombinedOutput(); err != nil {
		t.Fatalf("ACL: %s %v", out, err)
	}
	if err := syscall.Chflags(path, 1); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Chflags(path, 0); err != nil {
			t.Error(err)
		}
		if out, err := exec.Command("/bin/chmod", "-N", path).CombinedOutput(); err != nil {
			t.Errorf("ACL reset: %s %v", out, err)
		}
	})
	var before syscall.Stat_t
	if err := syscall.Lstat(path, &before); err != nil {
		t.Fatal(err)
	}
	acl, err := exec.Command("/bin/ls", "-lde", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	return func() {
		var after syscall.Stat_t
		if err := syscall.Lstat(path, &after); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before, after) {
			t.Errorf("replacement metadata changed: before %+v after %+v", before, after)
		}
		actual, err := exec.Command("/bin/ls", "-lde", path).Output()
		if err != nil {
			t.Fatal(err)
		}
		if string(acl) != string(actual) {
			t.Errorf("replacement ACL changed: %s -> %s", acl, actual)
		}
	}
}
