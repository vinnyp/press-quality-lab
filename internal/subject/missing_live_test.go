package subject

import (
	"strings"
	"testing"
)

// QL9: every version that supports live declarations requires the live section.
func TestMissingLiveRule(t *testing.T) {
	for _, version := range []string{"1.1", "1.2", "1.3"} {
		t.Run("version_"+strings.ReplaceAll(version, ".", "_"), func(t *testing.T) {
			s := liveFixture(t)
			s["subject_file_version"] = version
			checkFixture(t, s, "")
			delete(s, "live")
			checkFixture(t, s, "QL9")
		})
	}
}

// QS1 takes precedence over QL9 when an independent version fault is present.
func TestMissingLiveQS1Precedence(t *testing.T) {
	for _, version := range []string{"1.1", "1.2", "1.3"} {
		for _, fault := range []string{"unknown_version", "older_steering", "nonobject_steering", "probe_opt_outs", "refusal", "rows"} {
			if fault == "older_steering" && version != "1.1" {
				continue
			}
			if (fault == "probe_opt_outs" || fault == "refusal" || fault == "rows") && version == "1.3" {
				continue
			}
			t.Run("version_"+strings.ReplaceAll(version, ".", "_")+"_"+fault, func(t *testing.T) {
				s := liveFixture(t)
				s["subject_file_version"] = version
				checkFixture(t, s, "")
				delete(s, "live")
				checkFixture(t, s, "QL9")
				switch fault {
				case "unknown_version":
					s["subject_file_version"] = "9.0"
				case "older_steering":
					s["steering"] = File{}
				case "nonobject_steering":
					s["steering"] = "invalid"
				default:
					obj(arr(s["commands"])[0])[fault] = "none"
				}
				checkFixture(t, s, "QS1")
			})
		}
	}
}
