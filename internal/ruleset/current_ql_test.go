package ruleset

import (
	"strings"
	"testing"
)

// LS0: the current specification identities are paired in one approval;
// changing any member of the approved triple invalidates that approval.
func TestCurrentQLSteeringPair(t *testing.T) {
	files := copyRules(t)
	info := cleanInfo(strings.Repeat("a", 40))
	current := answer(t, files, []byte(`{"approved":[]}`), info)
	if current.Judge.Version != "1.1" || current.Conformance.Version != "2.0" || current.Steering.Version != "1.3" {
		t.Fatalf("wrong pairing: %+v", current)
	}
	approved := approvedBytes(t, current, "rules-1")
	held := answer(t, files, approved, info)
	if held.Name == nil || *held.Name != "rules-1" {
		t.Fatal("approved triple not accepted")
	}
	for _, path := range []string{"judge/rulebook.md", "conformance/collection-rules.md", "steering/steering-rules.md"} {
		changed := copyRules(t)
		changed[path].Data = append([]byte("changed\n"), changed[path].Data...)
		got := answer(t, changed, approved, info)
		if got.Name != nil || got.Reason == nil || *got.Reason != "no_match" {
			t.Fatalf("changed %s still approved: %+v", path, got)
		}
	}
}
