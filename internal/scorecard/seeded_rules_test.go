package scorecard

import (
	"github.com/vinnyp/press-quality-lab/internal/record"
	"strings"
	"testing"
)

// QL7 requires QE22's approval and digest lines in both live modes.
func TestSeededLiveRulesLines(t *testing.T) {
	for _, mode := range []string{"live", "replay"} {
		t.Run(mode, func(t *testing.T) {
			d := fixture()
			d["mode"] = "offline"
			d["rules"] = object{"approved": nil, "reason": "commit_unknown", "judge": object{"digest": "judge-digest"}, "conformance": object{"digest": "conformance-digest"}, "steering": object{"digest": "steering-digest"}}
			lines := []string{"These rules are not approved: the build's commit is unknown.", "Judge rules digest: judge-digest", "Conformance rules digest: conformance-digest", "Steering rules digest: steering-digest"}
			offline := render(t, d, record.EvidenceCopy{})
			for _, line := range lines {
				if !strings.Contains(offline, line+"\n") {
					t.Fatal("offline rules control failed")
				}
			}
			d["mode"] = mode
			got := render(t, d, record.EvidenceCopy{})
			for _, line := range lines {
				if !strings.Contains(got, line+"\n") {
					t.Errorf("QL7 %s scorecard omitted rules line %q; scorecard=%q", mode, line, got)
				}
			}
		})
	}
}
