package standing

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPromotionValidatorAcceptedLists cross-checks the independent Python
// validator's accepted fixtures against the released list parser.
// QR12, QR13, QR14: code-checkable part of the rule.
func TestPromotionValidatorAcceptedLists(t *testing.T) {
	paths := os.Getenv("PQL_PROMOTION_LISTS")
	if paths == "" {
		t.Skip("the Python fixture runner supplies the lists for this cross-check")
	}
	for _, path := range filepath.SplitList(paths) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(data); err != nil {
			t.Fatalf("%s: %v", filepath.Base(path), err)
		}
	}
}
