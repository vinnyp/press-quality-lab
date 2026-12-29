package unconfined

import (
	"errors"
	"testing"
	"time"
)

// QH23 counts any remaining member, including an uncollected ended process.
func TestOfflineGroupWait(t *testing.T) {
	for _, left := range []bool{false, true} {
		calls := 0
		got, err := waitOfflineGroup(123, time.Now().Add(-time.Second), func(pid int) (bool, error) {
			calls++
			if pid != 123 {
				t.Fatalf("group %d", pid)
			}
			return left, nil
		})
		if got != left || err != nil || calls != 1 {
			t.Fatalf("left=%t got=%t calls=%d err=%v", left, got, calls, err)
		}
	}
	calls := 0
	left, err := waitOfflineGroup(123, time.Now().Add(time.Hour), func(int) (bool, error) { calls++; return calls == 1, nil })
	if left || err != nil || calls != 2 {
		t.Fatalf("settled=%t calls=%d err=%v", left, calls, err)
	}
	fault := errors.New("group lookup failed")
	left, err = waitOfflineGroup(123, time.Now(), func(int) (bool, error) { return false, fault })
	if left || !errors.Is(err, fault) {
		t.Fatalf("lookup: %t %v", left, err)
	}
}
