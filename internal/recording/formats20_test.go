package recording

import "testing"

// QL55: both current recording-version-2 formats replay, and older sets
// remain covered by TestReplaySpecVersions.
func TestReplaySpec20(t *testing.T) {
	for _, v := range []string{"1.5", "2.0"} {
		name := "v15"
		if v == "2.0" {
			name = "v20"
		}
		t.Run(name, func(t *testing.T) {
			root, _ := recordingWithMasks(t)
			editReplayJSON(t, root, "facts.json", func(doc map[string]any) { doc["spec_version"] = v })
			completeReplayFixture(t, root)
			assertReplayUsable(t, root)
		})
	}
}
