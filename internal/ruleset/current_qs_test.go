package ruleset

import (
	"runtime/debug"
	"strings"
	"testing"
)

// QR19 QR20: all three embedded specifications participate independently in
// approval; changing one cannot be hidden by matches for the other two.
func TestCurrentApprovalEverySpecification(t *testing.T) {
	info := cleanInfo(strings.Repeat("a", 40))
	original := copyRules(t)
	current := answer(t, original, []byte(`{"approved":[]}`), info)
	list := approvedBytes(t, current, "rules-1")
	for _, file := range []string{"judge/rulebook.md", "conformance/collection-rules.md", "steering/steering-rules.md"} {
		t.Run(strings.Split(file, "/")[0], func(t *testing.T) {
			files := copyRules(t)
			files[file].Data = append([]byte("Changed rule.\n"), files[file].Data...)
			got := answer(t, files, list, info)
			if got.Name != nil || got.Reason == nil || *got.Reason != "no_match" {
				t.Fatal("partial match approved", got)
			}
			for _, row := range []struct {
				before, after Specification
				changed       bool
			}{
				{current.Judge, got.Judge, strings.HasPrefix(file, "judge/")},
				{current.Conformance, got.Conformance, strings.HasPrefix(file, "conformance/")},
				{current.Steering, got.Steering, strings.HasPrefix(file, "steering/")},
			} {
				if (row.before.Digest != row.after.Digest) != row.changed {
					t.Fatal("wrong digest changed", got)
				}
			}
		})
	}
}

// QR4 QR20: missing or non-false modified status never identifies a clean
// build, even when the supplied revision is a valid approved commit.
func TestCurrentModifiedStatus(t *testing.T) {
	files := copyRules(t)
	info := cleanInfo(strings.Repeat("a", 40))
	current := answer(t, files, []byte(`{"approved":[]}`), info)
	list := approvedBytes(t, current, "rules-1")
	for _, status := range []string{"", "true", "FALSE", "0"} {
		t.Run("status_"+status, func(t *testing.T) {
			got := answer(t, files, list, debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: strings.Repeat("a", 40)}, {Key: "vcs.modified", Value: status}}})
			if got.Commit != "unknown" || got.Name != nil || got.Reason == nil || *got.Reason != "unknown_commit" {
				t.Fatalf("commit=%q want %q: %+v", got.Commit, "unknown", got)
			}
		})
	}
}

// QR19: rule identity remains available when the process has no repository
// beside its working directory; the build carries the bytes it describes.
func TestCurrentEmbeddedRulesAwayFromTree(t *testing.T) {
	info := cleanInfo(strings.Repeat("b", 40))
	before, err := Describe(info)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	after, err := Describe(info)
	if err != nil || before.Judge != after.Judge || before.Conformance != after.Conformance || before.Steering != after.Steering {
		t.Fatal("rules required runtime files", after, err)
	}
}
