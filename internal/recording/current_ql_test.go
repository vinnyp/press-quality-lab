package recording

import "testing"

// QL54 QL55: 2.0 requires recording version 2; version 1 cannot be silently
// accepted merely because its exchange lines have no masks.
func TestCurrentQLRecordingPair(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		t.Run("version"+version, func(t *testing.T) {
			root, name := recordingWithMasks(t)
			editReplayJSON(t, root, "facts.json", func(doc map[string]any) { doc["spec_version"] = "2.0"; doc["recording_version"] = version })
			if version == "1" {
				editReplayJSON(t, root, name, func(doc map[string]any) { delete(doc, "masks") })
			}
			completeReplayFixture(t, root)
			set, err := ReadReplay(root, replayOrigin, "/api")
			if err != nil {
				t.Fatal(err)
			}
			want := ""
			if version == "1" {
				want = "recording schema: facts.json"
			}
			if set.Unusable != want {
				t.Fatalf("2.0/version%s: %q want %q", version, set.Unusable, want)
			}
		})
	}
}
