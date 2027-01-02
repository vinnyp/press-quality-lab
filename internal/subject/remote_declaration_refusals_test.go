package subject

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QS5 forbids a new-field placeholder; QS1 and QS6 reserve changes_remote
// for version 1.5. Each refusal differs from its accepted control in one value.
func TestRemoteDeclarationRefusals(t *testing.T) {
	for _, row := range []struct {
		name, version, rule string
		remote              any
	}{
		{"new_placeholder", "1.5", "QS5", File{"placeholder": "State whether this command can change remote data."}},
		{"older_file", "1.4", "QS1", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := version15Fixture(t)
			s["subject_file_version"] = row.version
			if row.version == "1.5" {
				v13Read(s)["changes_remote"] = true
			}
			checkFixture(t, s, "")
			v13Read(s)["changes_remote"] = row.remote
			_, fault := Parse(strictjson.Write(s))
			got := ""
			if fault != nil {
				got = fault.Rule
			}
			if got != row.rule {
				t.Fatalf("got rule %q want %q", got, row.rule)
			}
		})
	}
}
