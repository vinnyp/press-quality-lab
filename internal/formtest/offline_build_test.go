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
	for _, plan := range plans {
		form := strings.TrimSuffix(filepath.Base(plan), ".json")
		t.Run(strings.ReplaceAll(form, "-", "_"), func(t *testing.T) {
			binary := BuildOffline(t, form)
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
