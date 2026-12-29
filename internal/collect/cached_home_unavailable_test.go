package collect

import (
	"os"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestCachedStoreControlUnavailable(t *testing.T) {
	calls := 0
	f := &homeFake{run: func(_ observe.Key, spec observe.Spec) (observe.Run, error) {
		calls++
		if !spec.HomeUnavailable {
			t.Fatal("unavailable cached control was not reported to source")
		}
		return observe.Run{Details: observe.RunDetails{Home: observe.HomeChanges{Unreadable: true}}}, nil
	}}
	s, ch := homeFixture(t, f)
	ch.Mode = plan.LiveMode
	ch.Preimage = plan.Object{"family": "store_unchanged"}
	s.checks[ch.ID] = ch
	if _, err := s.fresh(ch, "seed", false); err != nil {
		t.Fatal(err)
	}
	key := observe.Key{"kind": "server_start"}
	s.invocationRuns[string(strictjson.Write(strictjson.Object(key)))] = observe.Run{}
	if err := os.Rename(s.workspace.Path(), s.workspace.Path()+"-original"); err != nil {
		t.Fatal(err)
	}
	// Keep the original workspace recoverable by this fixture's cleanup.
	t.Cleanup(func() {
		if err := os.Rename(s.workspace.Path()+"-original", s.workspace.Path()); err != nil {
			t.Error(err)
		}
	})
	got, err := s.Observe(key, observe.Spec{CheckID: ch.ID})
	if err != nil || !got.Details.Home.Unreadable || calls != 1 {
		t.Fatalf("run %+v calls %d err %v", got, calls, err)
	}
}
