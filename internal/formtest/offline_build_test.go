//go:build !scripted && !necessity_test

package formtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineBuildAll(t *testing.T) {
	plans, err := filepath.Glob(filepath.Join(offlineSource(t), "plans/*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 104 {
		t.Fatalf("forms: %d", len(plans))
	}
	run := formRunner(t, 104)
	for _, plan := range plans {
		form := strings.TrimSuffix(filepath.Base(plan), ".json")
		run(strings.ReplaceAll(form, "-", "_"), true, func(t *testing.T) {
			binary := sharedOffline(t, form)
			info, err := os.Stat(binary)
			if err != nil || info.Size() == 0 {
				t.Fatalf("build: %v", err)
			}
			if form == "not-executable" && info.Mode().Perm() != 0600 {
				t.Fatalf("copied mode: %v", info.Mode())
			}
		})
	}
}
