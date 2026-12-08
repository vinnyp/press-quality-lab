package unconfined

import (
	"errors"
	"testing"
)

func TestRelayEndSignalClassified(t *testing.T) {
	c := &RelayClient{faulted: make(chan struct{})}
	select {
	case <-c.Faulted():
		t.Fatal("ended before fault")
	default:
	}
	c.fail(errors.New("synthetic transport end"))
	select {
	case <-c.Faulted():
	default:
		t.Fatal("identity waiter not released")
	}
	var fault *RelayFault
	if !errors.As(c.Err(), &fault) || !fault.RelayEnded() {
		t.Fatal("signal preceded classified relay end")
	}
}
