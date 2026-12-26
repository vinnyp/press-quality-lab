package livemask

import "testing"

func TestReplayRecordingDecodedQueryValues(t *testing.T) {
	for _, row := range []struct{ name, canary string }{{"plus", "a+b"}, {"escaped_plus", "a%2Bb"}, {"pair_delimiters", "a&b=c"}, {"slash", "a/b"}, {"semicolon", "a;b"}, {"hash", "a#b"}, {"space", "a b"}} {
		canary := row.canary
		t.Run(row.name, func(t *testing.T) {
			m := Replay([]Credential{{Value: canary}})
			got := m.ReplayRecordingRequestText(RequestText{Raw: canary, Part: RequestQueryValue}, map[int]string{1: "2000000000"}, map[string]bool{"2000000000": true})
			if got != "2000000000" {
				t.Fatalf("got %q", got)
			}
			// A query name has no whole-value substitution to a number mask.
			if got = m.ReplayRecordingRequestText(RequestText{Raw: canary, Part: RequestQueryName}, map[int]string{1: "2000000000"}, nil); got != "pqlmasked00000001" {
				t.Fatalf("name %q", got)
			}
			// Version 1 retains text masks, with no encoding or decoding of a pair.
			if got = m.ReplayRequestText(RequestText{Raw: canary, Part: RequestQueryValue}); got != "pqlmasked00000001" {
				t.Fatalf("version 1 value %q", got)
			}
		})
	}
}
