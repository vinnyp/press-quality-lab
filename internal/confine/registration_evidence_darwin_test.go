//go:build darwin && macos_evidence

package confine

import (
	"golang.org/x/sys/unix"
	"os"
	"slices"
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
	boundExitWait(p)
	run, err := p.Wait()
	if err != nil || run.End.Code != 0 {
		t.Fatalf("ESRCH wait: %+v %v", run, err)
	}
}

func TestKeventRetriesEINTR(t *testing.T) {
	// QH21: interrupted registration and event retrieval retry the same operation.
	t.Run("Register", func(t *testing.T) {
		calls := 0
		p := &process{pid: 123, queue: 456, kevent: func(queue int, changes, events []unix.Kevent_t, timeout *unix.Timespec) (int, error) {
			calls++
			if queue != 456 || len(changes) != 1 || changes[0].Ident != 123 || len(events) != 0 || timeout != nil {
				t.Fatal("registration arguments changed")
			}
			if calls == 1 {
				return 0, unix.EINTR
			}
			return 0, unix.ESRCH
		}}
		if err := p.registerExit(); err != nil || calls != 2 || !p.registrationMissing {
			t.Fatalf("registration calls=%d missing=%t err=%v", calls, p.registrationMissing, err)
		}
	})
	t.Run("Wait", func(t *testing.T) {
		p := shellProcess(t, "exit 0")
		calls := 0
		p.kevent = func(queue int, changes, events []unix.Kevent_t, timeout *unix.Timespec) (int, error) {
			calls++
			if calls == 1 {
				return 0, unix.EINTR
			}
			return unix.Kevent(queue, changes, events, timeout)
		}
		r, err := p.Wait()
		if err != nil || r.End.Code != 0 || calls != 2 {
			t.Fatalf("wait calls=%d run=%+v err=%v", calls, r, err)
		}
	})
}

func TestStartEnvironment(t *testing.T) {
	// QH4, QH6: every start uses the absolute sandbox launcher with an empty parent environment.
	c, err := NewCopies(t.TempDir(), "/usr/bin/true", "/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, name := range commonNames {
		values[name] = "/"
	}
	called := false
	_, err = c.startWith(Invocation{Workspace: fakeWorkspace{}, Paths: Paths{Values: values}, Env: []string{"SUBJECT=private"}}, func(path string, argv []string, _ string, env []string, _ string) (Process, error) {
		called = true
		if path != SandboxExec || len(argv) == 0 || argv[0] != SandboxExec {
			t.Fatalf("launch path=%q argv=%q", path, argv)
		}
		if len(env) != 0 {
			t.Fatalf("spawn inherited program environment: %q", env)
		}
		return &process{changed: true, pid: os.Getpid()}, nil
	})
	if err != nil || !called {
		t.Fatalf("spawn seam not reached: %v", err)
	}
}

func TestGroupEndBeforeReap(t *testing.T) {
	// QH21: end the group before the first reap, including an interrupted reap.
	p := shellProcess(t, "exit 0")
	var calls []string
	p.endGroup = func(pid int) error {
		calls = append(calls, "end")
		return endGroup(pid)
	}
	p.wait4 = func(pid int, status *syscall.WaitStatus, options int, usage *syscall.Rusage) (int, error) {
		calls = append(calls, "reap")
		if len(calls) == 2 {
			return 0, syscall.EINTR
		}
		return syscall.Wait4(pid, status, options, usage)
	}
	run, err := p.Wait()
	if err != nil || run.End.Code != 0 || !slices.Equal(calls, []string{"end", "reap", "reap"}) {
		t.Fatalf("calls=%v run=%+v err=%v", calls, run, err)
	}
}
