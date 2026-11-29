//go:build darwin && macos_evidence

package store

import (
	"path/filepath"
	"testing"
)

func TestApplicationSupportBaselineRoot(t *testing.T) {
	// QE17: the Darwin baseline store is under the current home's application support directory.
	home := t.TempDir()
	t.Setenv("HOME", home)
	root, err := ApplicationSupportRoot()
	if err != nil || root != filepath.Join(home, "Library", "Application Support", "pql") {
		t.Fatal(root, err)
	}
}
