package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

// QE25: guarded and marked checks follow their ids.
func TestListedMasksSorted(t *testing.T) {
	// Repeat to exercise independently randomized map iteration orders.
	for range 40 {
		results := map[string]Resolution{}
		for _, id := range []string{"c", "a", "b"} {
			results[id] = Resolution{Result: decide.Result{ReplayMask: &decide.ReplayMaskDetail{Guarded: "broken", Marked: "masked", LiveOutcome: "held", NextAction: "settle"}}}
		}
		got := strictjson.Write(listedMasks(results))
		want := `{"guarded":[{"check_id":"a","exchange":"broken","live_outcome":"held"},{"check_id":"b","exchange":"broken","live_outcome":"held"},{"check_id":"c","exchange":"broken","live_outcome":"held"}],"marked":[{"check_id":"a","exchange":"masked","live_outcome":"held","next_action":"settle"},{"check_id":"b","exchange":"masked","live_outcome":"held","next_action":"settle"},{"check_id":"c","exchange":"masked","live_outcome":"held","next_action":"settle"}]}`
		if string(got) != want+"\n" {
			t.Fatalf("masks=%s want=%s", got, want)
		}
	}
}
