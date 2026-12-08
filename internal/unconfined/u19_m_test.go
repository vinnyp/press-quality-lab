package unconfined

import (
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestU19RefusalOnlyInterval(t *testing.T) {
	clock := time.Now()
	c := &RelayClient{clock: clock, ready: clock, facts: map[string]RelayFacts{}, intervals: map[relayKey]int{}}
	if err := c.dispatch(&relaywire.ExchangeOpen{Invocation: "one", Position: -1, Own: true, OffsetNanoseconds: 2}); err != nil {
		t.Fatal(err)
	}
	if err := c.dispatch(&relaywire.ExchangeClose{Invocation: "one", Position: -1, Own: true, OffsetNanoseconds: 5}); err != nil {
		t.Fatal(err)
	}
	facts := c.facts["one"]
	if len(facts.Own) != 1 || facts.Own[0].Start != 2 || facts.Own[0].End == nil || *facts.Own[0].End != 5 || len(facts.Outstanding) != 0 || facts.Calls != 0 {
		t.Fatal(facts)
	}
	timing, err := (Budget{Duration: time.Second}).Measure(time.Second, facts, true)
	if err != nil || !timing.Extended {
		t.Fatal(timing, err)
	}
}
