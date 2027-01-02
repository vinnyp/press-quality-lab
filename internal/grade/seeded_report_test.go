package grade

import "testing"

// QL59: an unknown mode has no standing, including before host facts are read.
func TestUnknownModeHasNoStanding(t *testing.T) {
	report := (Result{}).Report()
	if value, exists := report["standing"]; exists {
		t.Fatalf("unknown mode standing=%v", value)
	}
}

// QL60: live reports use version 6 even before collection starts.
func TestLiveReportVersion(t *testing.T) {
	report := (Result{Mode: "live"}).Report()
	if report["report_version"] != "6" {
		t.Fatalf("live report_version=%v", report["report_version"])
	}
}
