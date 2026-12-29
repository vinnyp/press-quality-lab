package unconfined

import (
	"os"
	"syscall"
	"testing"
)

func TestUsedHomeDescriptorNamesOnly(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("descriptor ACL proof requires a non-root user; root defeats the lock")
	}
	home := t.TempDir()
	file, err := os.Open(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
	chmod := func(args ...string) {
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
	chmod("+a", "everyone deny readattr", home)
	t.Cleanup(func() { chmod("-N", home) })
	if _, err := os.ReadDir("/dev/fd"); !os.IsPermission(err) {
		t.Fatalf("control did not encounter unreadable descriptor: %v", err)
	}
	if err := closeInherited(); err != nil {
		t.Fatalf("descriptor enumeration must not inspect locked home metadata: %v", err)
	}
}
