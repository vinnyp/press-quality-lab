package steering

import "testing"

func TestStreamFixedEnd(t *testing.T) {
	s := NewStream([]string{"echo_result"})
	s.FixEnd("")
	streamFeed(s, streamAssistant("first", "model", streamTool))
	s.FixEnd("harness_stop")
	streamFeed(s, streamAssistant("second", "later_model", streamTool))
	streamFeed(s, streamSuccess)
	out := s.Finish("no_result")
	if out.End != "harness_stop" || out.Cost != nil || len(out.Models) != 1 || out.Models[0] != "model" || len(out.Calls) != 1 || len(out.Messages) != 1 || len(out.Evidence) != 0 {
		t.Fatalf("fixed stream: %+v", out)
	}
	s = NewStream(nil)
	streamFeed(s, streamSuccess)
	s.FixEnd("harness_stop")
	out = s.Finish("timeout")
	if out.End != "result" || out.Cost == nil || *out.Cost != "0.1234567890123456789" {
		t.Fatalf("result changed: %+v", out)
	}
}
