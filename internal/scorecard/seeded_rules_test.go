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
			d["mode"] = mode
			d["rules"] = object{"approved": nil, "reason": "commit_unknown", "judge": object{"digest": "judge-digest"}, "conformance": object{"digest": "conformance-digest"}, "steering": object{"digest": "steering-digest"}}
			got := render(t, d, record.EvidenceCopy{})
			for _, line := range []string{"These rules are not approved: the build's commit is unknown.", "Judge rules digest: judge-digest", "Conformance rules digest: conformance-digest", "Steering rules digest: steering-digest"} {
				if !strings.Contains(got, line+"\n") {
					t.Errorf("QL7 %s scorecard omitted rules line %q; scorecard=%q", mode, line, got)
				}
			}
		})
	}
}
