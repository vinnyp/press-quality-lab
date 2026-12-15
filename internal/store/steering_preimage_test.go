package store

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strings"
	"testing"
)

func TestLivePromptPreimageEnvelope(t *testing.T) {
	good := object{"scheme": "pql-steering-prompt-1", "prompt": "find-listing"}
	if !LivePreimageValid(good) {
		t.Fatal("live prompt preimage rejected")
	}
	good["extra"] = "unexpected"
	if LivePreimageValid(good) {
		t.Fatal("live prompt preimage accepted an extra key")
	}
}

func TestLivePromptBaselineVersions(t *testing.T) {
	for _, version := range []string{"1.2", "1.3"} {
		t.Run("version_"+strings.ReplaceAll(version, ".", "_"), func(t *testing.T) {
			doc := u10Baseline(t, "live")
			doc["baseline_version"], doc["spec_version"] = version, version
			const id = "a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8"
			doc["baseline"] = object{"entries": array{object{"check_id": id, "kind": "prompt", "dimension": "steering", "result": "held", "rulebook_version": "1.0", "tier": "live", "condition": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "k": strictjson.Number("16"), "n": strictjson.Number("16")}}}
			doc["preimages"] = object{}
			doc["live_preimages"] = object{id: object{"scheme": "pql-steering-prompt-1", "prompt": "find-listing"}}
			doc["standings"] = object{id: object{"standing": "none", "grade_id": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "recording_digest": nil}}
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "" {
				t.Fatalf("live prompt baseline %s rejected: %s", version, rule)
			}
		})
	}
}
