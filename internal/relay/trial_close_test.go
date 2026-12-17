package relay

import (
	"strings"
	"testing"
)

// The lifetime acknowledgement retains a relay request fault after its report.
func TestRelayLifetimeRequestFault(t *testing.T) {
	sink := &observations{}
	h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234", Mode: "replay"}, roundTrip(answer), sink, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if stopErr := h.Stop(); stopErr == nil || !strings.Contains(stopErr.Error(), "missing playback hook") {
			t.Fatalf("fault history lost: %v", stopErr)
		}
	})
	if err := h.Open(Invocation{ID: "lifetime", Segment: testSegment, Server: "subject", Lifetime: true, CallLimit: 1}); err != nil {
		t.Fatal(err)
	}
	if got := request(h, "/"+testPrefix+"/"+testSegment+"/items").Code; got != 502 {
		t.Fatalf("fault response status=%d", got)
	}
	err = h.Close("lifetime", testSegment)
	if err == nil || err.Error() != "missing playback hook" {
		t.Fatalf("lifetime acknowledgement lost request fault: %v", err)
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.faults) != 1 || sink.faults[0] != "missing playback hook" || len(sink.ex) != 1 || sink.ex[0].Invocation != "lifetime" || sink.ex[0].Closed != "failed" {
		t.Fatalf("request reports: faults=%v exchanges=%+v", sink.faults, sink.ex)
	}
}
