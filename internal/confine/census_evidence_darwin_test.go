//go:build darwin && macos_evidence

package confine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// TestConfinementCensus is the manifest-addressable QH29–QH33 host census.
func TestConfinementCensus(t *testing.T) {
	_, binary := evidenceLauncher(t)
	w, subjectCopies, subject, _ := controlFixture(t, binary)
	_, computationCopies, _, computation := controlFixture(t, binary)
	path := filepath.Join(kitpath.Resolve(".", kitpath.Active), "census/catalog.json")
	result, err := confine.RunCensus(path, os.ReadFile, w, [2]*confine.Copies{subjectCopies, computationCopies}, subject, computation)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Passed || len(result.Unknown) != 0 {
		t.Fatalf("census failed: %+v", result)
	}
}
