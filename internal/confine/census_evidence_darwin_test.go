//go:build darwin && macos_evidence

package confine_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// TestConfinementCensus is the manifest-addressable QH29–QH33 host census.
// QH29, QH31, QH32, QH33: this test checks the clause's behavior.
func TestConfinementCensus(t *testing.T) {
	_, binary := evidenceLauncher(t)
	w, subjectCopies, subject, _ := controlFixture(t, binary)
	_, computationCopies, _, computation := controlFixture(t, binary)
	path := filepath.Join(kitpath.Resolve(".", kitpath.Certified), "census/catalog.json")
	result, err := confine.RunCensus(path, os.ReadFile, w, [2]*confine.Copies{subjectCopies, computationCopies}, subject, computation)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range result.Entries {
		if entry.Subject == confine.CensusUnknown {
			fmt.Printf("pql-census-unknown: subject %s\n", entry.Operation)
		}
		if entry.Computation == confine.CensusUnknown {
			fmt.Printf("pql-census-unknown: computation %s\n", entry.Operation)
		}
	}
	if !result.Passed || len(result.Unknown) != 0 {
		t.Fatalf("census failed: %+v", result)
	}
}

// TestConfinementCensusUnknown checks the spike's unknown signal on both profiles.
// QH31, QH32: this test checks the clause's behavior.
func TestConfinementCensusUnknown(t *testing.T) {
	_, binary := evidenceLauncher(t)
	w, subjectCopies, subject, _ := controlFixture(t, binary)
	_, computationCopies, _, computation := controlFixture(t, binary)
	const catalog = `{"catalog_version":"1","source":"synthetic","entries":[{"operation":"pql-census-not-an-operation","subject":{"named_by_profile":false,"accepted":"refused"},"computation":{"named_by_profile":false,"accepted":"refused"}}]}`
	result, err := confine.RunCensus("synthetic", func(string) ([]byte, error) { return []byte(catalog), nil }, w, [2]*confine.Copies{subjectCopies, computationCopies}, subject, computation)
	if err != nil {
		t.Fatal(err)
	}
	if result.Passed || len(result.Entries) != 1 || result.Entries[0].Subject != confine.CensusUnknown || result.Entries[0].Computation != confine.CensusUnknown || len(result.Unknown) != 1 || result.Unknown[0] != "pql-census-not-an-operation" {
		t.Fatalf("%+v", result)
	}
}
