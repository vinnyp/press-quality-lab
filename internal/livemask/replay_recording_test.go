package livemask

import "testing"

// QL56: a canary the subject sends matches the mask recorded for it.
func TestReplayRecordingWholeCanary(t *testing.T) {
	for _, test := range []struct {
		name string
		text Text
		want string
	}{
		{"path", Text{Raw: "items/CanaryValue", Target: true}, "items/2000000000"},
		{"query", Text{Raw: "items?q=CanaryValue", Target: true}, "items?q=2000000000"},
		{"percent", Text{Raw: "items?q=%43anaryValue", Target: true}, "items?q=2000000000"},
		{"string", Text{Raw: `{"page":"CanaryValue"}`, Body: true}, `{"page":"2000000000"}`},
		{"member", Text{Raw: `{"CanaryValue":true}`, Body: true}, `{"2000000000":true}`},
		{"inside", Text{Raw: "items/prefixCanaryValue", Target: true}, "items/prefixpqlmasked00000001"},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := Replay([]Credential{{Value: "CanaryValue"}})
			got := m.ReplayRecordingText(test.text, map[int]string{1: "2000000000"}, map[string]bool{"2000000000": true})
			if got != test.want {
				t.Fatalf("got %q want %q", got, test.want)
			}
		})
	}
}

// QL56: a canary inside a longer number is no match.
func TestReplayRecordingLongerNumber(t *testing.T) {
	m := Replay([]Credential{{Value: "87654321"}})
	for _, test := range []struct{ raw, want string }{
		{"items/876543210", "items/pqlmasked000000010"},
		{`{"page":876543210}`, `{"page":pqlmasked000000010}`},
		{"items/2000000000", "items/2000000000"},
	} {
		got := m.ReplayRecordingText(Text{Raw: test.raw, Body: true, Target: true}, map[int]string{1: "2000000000"}, map[string]bool{"2000000000": true})
		if got != test.want {
			t.Fatalf("got %q want %q", got, test.want)
		}
	}
}

// QL56: overlapping canaries are resolved as the masks were.
func TestReplayRecordingOverlappingCanary(t *testing.T) {
	m := Replay([]Credential{{Value: "87654321"}, {Value: "prefix87654321"}})
	got := m.ReplayRecordingText(Text{Raw: "items/prefix87654321", Target: true}, map[int]string{1: "2000000000"}, map[string]bool{"2000000000": true})
	if got != "items/pqlmasked00000002" {
		t.Fatalf("overlap=%s", got)
	}
}
