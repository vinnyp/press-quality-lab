package decide

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"testing"
)

// QP21 row 6 is independent of seed content; row 5 precedes it when
// the seed has content. Empty output from an unstarted call is no refusal.
func TestClauseRefusalUnstartedHome(t *testing.T) {
	for _, seed := range []bool{false, true} {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			ch, f := refusalFixture()
			f.SeedHasContent = seed
			f.Unconfirmed.Run = observe.Run{HomeUnavailable: true}
			f.UnconfirmedHome.Unreadable = true
			got := refusal(ch, passing(), Evidence{Refusal: f})
			cause := ""
			if seed {
				cause = "home_not_inspected"
			}
			if got.Outcome != NotObserved || got.Reason != "harness_fault" || got.Cause != cause {
				t.Fatalf("%+v", got)
			}
		})
	}
}
