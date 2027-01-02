package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"testing"
)

// QE24 assigns the dedicated cause after a witnessed real-home change.
func TestSeededRealHomeCause(t *testing.T) {
	checks := []collect.Check{{Result: decide.Result{Outcome: "held"}}}
	applyOfflineHomeGuard(checks, []string{"store"})
	if got := checks[0].Result; got.Cause != "real_home_changed" {
		t.Fatalf("QE24 changed real home: outcome=%s reason=%s cause=%q", got.Outcome, got.Reason, got.Cause)
	}
}
