package main

import (
	"bytes"
	"testing"
)

func TestRecordingFactsVersion(t *testing.T) {
	s := &liveCommandSource{}
	data := s.recordingFacts()
	for _, literal := range []string{`"spec_version":"1.4"`, `"recording_version":"1"`} {
		if !bytes.Contains(data, []byte(literal)) {
			t.Fatalf("missing %s in %s", literal, data)
		}
	}
}
