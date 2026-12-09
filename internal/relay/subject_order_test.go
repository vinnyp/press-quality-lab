package relay

import (
	"testing"
	"time"
)

func TestSubjectRefusalReservations(t *testing.T) {
	h, s := fixture(t, answer)
	first, second := &subjectRead{}, &subjectRead{}
	segment := &segment{reads: []*subjectRead{first, second}}
	h.mu.Lock()
	h.closeReads(segment)
	// A later grade end must preserve the original window-close snapshot.
	first.clean = true
	h.closeReads(segment)
	changedClose := first.cleanBeforeClose
	h.mu.Unlock()
	if changedClose {
		t.Fatal("grade end replaced the window close with late EOF")
	}
	entered := make(chan struct{})
	done := make(chan struct{})
	go func() {
		close(entered)
		second.wait()
		if err := s.Refusal(Refusal{Invocation: "second"}); err != nil {
			panic(err)
		}
		second.release()
		close(done)
	}()
	awaitValue(t, entered)
	select {
	case <-done:
		t.Fatal("second refusal completed before the first reservation was released")
	case <-time.After(20 * time.Millisecond):
	}
	if first.reported == nil || second.reported == nil {
		t.Fatal("missing refusal reservations")
	}
	if second.previous != first.reported {
		t.Fatal("close did not reserve refusal order")
	}
	if err := s.Refusal(Refusal{Invocation: "first"}); err != nil {
		t.Fatal(err)
	}
	first.release()
	awaitValue(t, done)
	if len(s.ref) != 2 || s.ref[0].Invocation != "first" || s.ref[1].Invocation != "second" {
		t.Fatal(s.ref)
	}
}
