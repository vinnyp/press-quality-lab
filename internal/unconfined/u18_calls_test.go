package unconfined

import (
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"sync"
	"testing"
)

func TestU18CallSnapshot(t *testing.T) {
	c := &RelayClient{}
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
