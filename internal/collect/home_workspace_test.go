package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"os"
	"path/filepath"
	"testing"
)

func TestRoundAHomeWorkspaceAndHook(t *testing.T) {
	// QE20, QH14: every home is below the run workspace and exists during observation only.
	parent := t.TempDir()
	called := 0
	var home string
	f := &homeFake{run: func(_ observe.Key, spec observe.Spec) (observe.Run, error) {
		called++
		home = spec.HomePath
		rel, err := filepath.Rel(parent, home)
		if err != nil || !filepath.IsLocal(rel) {
			t.Fatalf("home outside run directory: %s %v", rel, err)
		}
		if _, err := os.Stat(home); err != nil {
			t.Fatal(err)
		}
		return cleanLoopRun(), nil
	}}
	s, ch := homeFixture(t, f)
	s.options.RunDirectory = parent
	for _, kind := range []string{"seed", "empty", "planted", "scratch"} {
		if _, err := s.Observe(homeKey(kind), observe.Spec{CheckID: ch.ID}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(home); !os.IsNotExist(err) {
			t.Fatal("observed home retained", err)
		}
	}
	if called != 4 {
		t.Fatal(called)
	}
}
