package recording

import "testing"

// QE1: assertions below cover the rules named in the proof ledger.
// QL54, QL55: replay accepts sets written under versions 1.2, 1.3 and 1.4.
func TestReplaySpecVersions(t *testing.T) {
	for _, version := range []string{"1.2", "1.3", "1.4"} {
		t.Run(version, func(t *testing.T) {
			root := copyReplayFixture(t)
			editReplayJSON(t, root, "facts.json", func(doc map[string]any) { doc["spec_version"] = version })
			completeReplayFixture(t, root)
			assertReplayUsable(t, root)
		})
	}
}
