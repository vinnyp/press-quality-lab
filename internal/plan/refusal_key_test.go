package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

// The SHA-256 of "1".
const digestOfOne = "6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b"

// QT5: refusal keys use literal call spelling, empty offline settings and value digests.
func TestRefusalKey(t *testing.T) {
	// QT5: literal spelling and digest, independent of the production encoder.
	got := RefusalKey(Array{"delete"}, Array{"delete", "gear"}, "unconfirmed", Object{"SYNTHETIC_KEY": "1"})
	want := `{"computation":null,"env":[],"home":"seed","offline_args":[],"refusal":{"command":["delete"],"env":{"SYNTHETIC_KEY":"` + digestOfOne + `"},"role":"unconfirmed"},"runbook":null,"step":null,"words":["delete","gear"]}`
	if string(strictjson.Write(got)) != want+"\n" {
		t.Fatalf("key: %s", strictjson.Write(got))
	}
	empty := RefusalKey(Array{}, Array{"--help"}, "flag", nil)
	if string(strictjson.Write(empty)) != `{"computation":null,"env":[],"home":"seed","offline_args":[],"refusal":{"command":[],"env":{},"role":"flag"},"runbook":null,"step":null,"words":["--help"]}`+"\n" {
		t.Fatal("empty declaration", empty)
	}
}
