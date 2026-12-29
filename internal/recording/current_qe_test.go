package recording

import (
	"strings"
	"testing"
)

// QE1: current 2.0 and sealed 1.5 recording sets both use format 2; their
// version pair is checked through the complete on-disk replay reader.
func TestCurrentRecordingVersions(t *testing.T) {
	// QE1

	for _, spec := range []string{"1.5", "2.0"} {
		t.Run(strings.ReplaceAll(spec, ".", "_"), func(t *testing.T) {
			root, _ := recordingWithMasks(t)
			editReplayJSON(t, root, "facts.json", func(doc map[string]any) { doc["spec_version"], doc["recording_version"] = spec, "2" })
			completeReplayFixture(t, root)
			assertReplayUsable(t, root)
		})
	}
}
