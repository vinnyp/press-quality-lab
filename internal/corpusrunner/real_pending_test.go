//go:build scripted || (darwin && macos_evidence)

package corpusrunner

import (
	"fmt"
	"regexp"
	"testing"
)

var realPredictions = map[string]struct {
	exit int
	rule string
}{}

func checkRealPending(id string, exit int, rule string) error {
	prediction, ok := realPredictions[id]
	if !ok || exit != prediction.exit || rule != prediction.rule {
		return fmt.Errorf("pending ending %s exit=%d rule=%s", id, exit, rule)
	}
	return nil
}

func realRejectionRule(stderr string) string {
	match := regexp.MustCompile(`(?m)^pql: rejected: (Q[A-Z]+[0-9]+): [^\n]+$`).FindStringSubmatch(stderr)
	if len(match) == 2 {
		return match[1]
	}
	return ""
}

func TestRealPendingEnding(t *testing.T) {
	// QT6, KTD18: every pending repeat must end with its own predicted exit and rule.
	for _, row := range []struct {
		name, id      string
		exit          int
		rule, message string
	}{
		{"RetiredPrediction", "case-143", 70, "QE4", "pending ending case-143 exit=70 rule=QE4"},
		{"WrongExit", "case-143", 2, "QE4", "pending ending case-143 exit=2 rule=QE4"},
		{"WrongRule", "case-143", 70, "QE16", "pending ending case-143 exit=70 rule=QE16"},
		{"MissingPrediction", "case-absent", 70, "QE4", "pending ending case-absent exit=70 rule=QE4"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := checkRealPending(row.id, row.exit, row.rule)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != row.message {
				t.Fatalf("got %q want %q", got, row.message)
			}
		})
	}
}

func TestRealRejectionRule(t *testing.T) {
	// QT6, QE4: only the rejection line's rule token identifies a pending ending.
	for _, row := range []struct{ name, diagnostic, want string }{
		{"Exact", "pql: rejected: QE4: unavailable\n", "QE4"},
		{"OtherRuleMentionsQE4", "pql: rejected: QE16: QE4 unavailable\n", "QE16"},
		{"LongerToken", "pql: rejected: QE40: unavailable\n", "QE40"},
		{"BareMention", "QE4\n", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := realRejectionRule(row.diagnostic); got != row.want {
				t.Fatalf("got %q want %q", got, row.want)
			}
		})
	}
}
