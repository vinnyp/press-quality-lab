//go:build darwin && macos_evidence

package confine

import (
	"golang.org/x/sys/unix"
	"os"
	"syscall"
	"testing"
)

func TestRegistrationESRCH(t *testing.T) {
	// QH21: ESRCH on an already-ended child still reaches reap and raw end facts.
	queue, err := unix.Kqueue()
	if err != nil {
		t.Fatal(err)
	}
	unix.CloseOnExec(queue)
	out, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	pid, err := syscall.ForkExec("/usr/bin/true", []string{"true"}, &syscall.ProcAttr{Files: []uintptr{0, outW.Fd(), errW.Fd()}, Sys: &syscall.SysProcAttr{Setsid: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := outW.Close(); err != nil {
		t.Fatal(err)
	}
	if err := errW.Close(); err != nil {
		t.Fatal(err)
	}
	p := &process{pid: pid, queue: queue, stdout: drain(out), stderr: drain(stderr)}
	waitZombie(t, pid)
	if err := p.registerExit(); err != nil {
		t.Fatal(err)
	}
	if !p.registrationMissing {
		t.Fatal("zombie registration did not record ESRCH")
	}
	run, err := p.Wait()
	if err != nil || run.End.Code != 0 {
		t.Fatalf("ESRCH wait: %+v %v", run, err)
	}
}
