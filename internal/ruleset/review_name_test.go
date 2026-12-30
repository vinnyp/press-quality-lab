package ruleset

import (
	"strings"
	"testing"
)

// QR20: approved names are positive, unpadded decimal rule-set numbers.
func TestApprovedNameSpelling(t *testing.T) {
	rules := answer(t, copyRules(t), []byte(`{"approved":[]}`), cleanInfo(strings.Repeat("a", 40)))
	for _, name := range []string{"rules-1", "rules-10", "rules-999", "rules-0", "rules-01", "rules-", "rules-a", "rules-1x", "other-1"} {
		_, err := readList(approvedBytes(t, rules, name))
		want := name == "rules-1" || name == "rules-10" || name == "rules-999"
		if (err == nil) != want {
			t.Fatalf("name %q: %v", name, err)
		}
	}
}
