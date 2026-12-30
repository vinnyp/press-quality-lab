package ruleset

import (
	"strings"
	"testing"
)

// QE1: unpublished conformance text can change while its 2.0 version stays.
// Its identity still changes, and an approval of the earlier bytes never
// approves the edited draft. The judge independently publishes version 1.1.
func TestCurrentDraftVersion(t *testing.T) {
	// QE1

	info := cleanInfo(strings.Repeat("a", 40))
	files := copyRules(t)
	before := answer(t, files, []byte(`{"approved":[]}`), info)
	if before.Conformance.Version != "2.0" || before.Judge.Version != "1.1" {
		t.Fatal(before)
	}
	list := approvedBytes(t, before, "rules-1")
	files["conformance/collection-rules.md"].Data = append(files["conformance/collection-rules.md"].Data, []byte("\nDraft correction.\n")...)
	after := answer(t, files, []byte(`{"approved":[]}`), info)
	if after.Conformance.Version != "2.0" || after.Conformance.Digest == before.Conformance.Digest || after.Name != nil || after.Reason == nil || *after.Reason != "no_match" {
		t.Fatal(after)
	}
	approved := answer(t, files, list, info)
	if approved.Name != nil || approved.Reason == nil || *approved.Reason != "no_match" {
		t.Fatal("old approval followed changed text", approved)
	}
}
