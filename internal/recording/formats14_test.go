package recording

import "testing"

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
