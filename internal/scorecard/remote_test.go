package scorecard

import (
	"bytes"
	"strings"
	"testing"
)

func TestNotCheckedWordsAndCount(t *testing.T) {
	doc := fixture()
	doc["judge_output"] = object{"verdict": object{"plain": "green"}, "checks": array{object{"id": "check", "result": "not_run", "rule": "C0", "reason": "remote"}}, "dimensions": array{object{"dimension": "execution", "state": "NOT-CHECKED", "rule": "D7a"}}, "groups": array{object{"group": "Operability", "state": "NOT-CHECKED", "rule": "G5a"}}, "counts": object{"xfail": 0, "xpass": 0}}
	doc["judge_input"] = object{"required": array{object{"id": "check", "dimension": "execution", "not_run": "remote"}}, "evidence": array{}}
	var output bytes.Buffer
	if err := Render(&output, doc, nil, func(s string) string { return s }, nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"dimension execution: not checked", "check check: not checked reason=remote", "not checked checks: 1", "held checks: 0", "unobserved=0 failed=0 failed_expected=0 held_crediting=0 held_non_crediting=0"} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("missing %q in %s", want, &output)
		}
	}
	if strings.Contains(output.String(), "probe: missing") {
		t.Fatal("left-out check displayed invented evidence")
	}
}
