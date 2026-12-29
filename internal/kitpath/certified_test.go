package kitpath

import (
	"os"
	"strings"
	"testing"
)

func TestCertificationPathsAreIndependent(t *testing.T) {
	for _, name := range []string{
		"cmd/pql-suite/checks.go",
		"cmd/pql-suite/checks_test.go",
		"cmd/pql-suite/events.go",
		"cmd/pql-suite/events_test.go",
		"cmd/pql-suite/log_schema.go",
		"cmd/pql-suite/main.go",
		"cmd/pql-suite/manifest.go",
		"cmd/pql-suite/manifest_test.go",
		"cmd/pql-suite/provenance.go",
		"cmd/pql-suite/provenance_test.go",
		"cmd/pql-suite/repetition_test.go",
		"cmd/pql-suite/review_test.go",
		"cmd/pql-suite/run.go",
		"cmd/pql-suite/run_test.go",
		"cmd/pql/standing_scripted_test.go",
		"internal/confine/budget_test.go",
		"internal/confine/census_catalog_test.go",
		"internal/confine/census_evidence_darwin_test.go",
		"internal/confine/census_necessity_evidence_darwin_test.go",
		"internal/confine/profile_test.go",
		"internal/formtest/suitebuild/scale.go",
		"internal/importguard/suite_manifest_test.go",
		"internal/importguard/suitebuild_test.go",
		"internal/scripted/named_test.go",
		"internal/standing/carry_forward_test.go",
		"internal/standing/cause.go",
		"internal/standing/cause_test.go",
		"internal/standing/digests_test.go",
		"internal/standing/embed_test.go",
		"internal/standing/embedded.go",
		"internal/standing/embedded_released_test.go",
		"internal/standing/promotion_validator_test.go",
		"internal/standing/review_test.go",
		"internal/standing/standing.go",
		"internal/standing/standing_test.go",
	} {
		data, err := os.ReadFile("../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		for _, setting := range []string{"kitpath.Current", "kitpath.Offline", "kitpath.Version"} {
			if strings.Contains(string(data), setting) {
				t.Errorf("%s uses grading setting %s", name, setting)
			}
		}
	}
}

func TestCertifiedScriptKitPath(t *testing.T) {
	data, err := os.ReadFile("../../scripts/certified-kitpath.txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != Certified {
		t.Fatalf("script certified kit differs: %s", data)
	}
}
