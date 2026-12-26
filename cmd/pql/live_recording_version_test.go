package main

import (
	"bytes"
	"testing"
)

// QE1, QL54, QL55: a recorded set names version 1.5 and recording version 2.
func TestRecordingFactsVersion(t *testing.T) {
	s := &liveCommandSource{}
	data := s.recordingFacts()
	for _, literal := range []string{`"spec_version":"1.5"`, `"recording_version":"2"`} {
		if !bytes.Contains(data, []byte(literal)) {
			t.Fatalf("missing %s in %s", literal, data)
		}
	}
}
