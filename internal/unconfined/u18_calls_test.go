package unconfined

import (
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"sync"
	"testing"
)

func TestU18CallSnapshot(t *testing.T) {
	c := &RelayClient{callWindows: map[string]relaywire.Open{"inflight": {Invocation: "inflight"}}}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				if e := c.dispatch(&relaywire.Call{Invocation: "inflight"}); e != nil {
					t.Error(e)
				}
			}
		})
	}
	wg.Wait()
	got := c.CallSnapshot()
	if len(got) != 1 || got["inflight"] != 160 {
		t.Fatalf("snapshot %v", got)
	}
	got["inflight"] = 0
	if c.CallSnapshot()["inflight"] != 160 {
		t.Fatal("snapshot aliases live state")
	}
}

func TestU18UnknownCall(t *testing.T) {
	c := &RelayClient{callWindows: map[string]relaywire.Open{"known": {Invocation: "known"}}}
	if err := c.dispatch(&relaywire.Call{Invocation: "known"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"unknown", "identity"} {
		err := c.dispatch(&relaywire.Call{Invocation: id})
		if err == nil || err.Error() != "call for unopened invocation" {
			t.Fatalf("fault for %s: %v", id, err)
		}
	}
	if got := c.CallSnapshot(); len(got) != 1 || got["known"] != 1 {
		t.Fatal("unknown call counted", got)
	}
	c.identityRequested = true
	if err := c.dispatch(&relaywire.Call{Invocation: "identity"}); err != nil {
		t.Fatal(err)
	}
	if c.CallSnapshot()["identity"] != 1 {
		t.Fatal("issued identity call dropped")
	}
}
