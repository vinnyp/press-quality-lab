package confine

import (
	"golang.org/x/sys/unix"
	"testing"
)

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
