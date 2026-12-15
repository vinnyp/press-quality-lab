//go:build scripted

package corpusrunner

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// QT6: a retired table row removes that id from the inventory, whatever its id.
func TestCaseInventoryRetiredRows(t *testing.T) {
	base, err := os.ReadDir("../../" + kitpath.Collection10 + "/cases")
	if err != nil {
		t.Fatal(err)
	}
	for _, first := range []int{900, 902} {
		t.Run(fmt.Sprintf("case_%d", first), func(t *testing.T) {
			kit := t.TempDir()
			text := fmt.Sprintf("`case-%d` through `case-%d`\n| case-%d | retired | removed |\n| case-%d | live | kept |\n", first, first+1, first, first+1)
			if err := os.WriteFile(filepath.Join(kit, "CASES.md"), []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
			cases := t.TempDir()
			for n := first; n <= first+1; n++ {
				if err := os.Mkdir(filepath.Join(cases, fmt.Sprintf("case-%d", n)), 0700); err != nil {
					t.Fatal(err)
				}
			}
			added, err := os.ReadDir(cases)
			if err != nil {
				t.Fatal(err)
			}
			control := append(append([]os.DirEntry{}, base...), added[1])
			if err := caseInventory(kit, control); err != nil {
				t.Fatalf("retired id absent: %v", err)
			}
			planted := append(control, added[0])
			if err := caseInventory(kit, planted); err == nil || err.Error() != "case directories differ from sealed inventory and CASES.md additions" {
				t.Fatalf("retired id present: %v", err)
			}
		})
	}
}
