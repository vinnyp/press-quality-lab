package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"reflect"
	"testing"
)

func TestU18OmissionNotes(t *testing.T) {
	p := plan.Plan{Omitted: []plan.Omission{
		{Runbook: "other_mode", Cause: "mode"},
		{Family: "error_path", Probe: "canary_bad_key", Cause: "run_once", Target: plan.Object{"words": plan.Array{"create"}}},
	}}
	want := []string{"left out runbook other_mode: mode", `left out check: family=error_path probe=canary_bad_key cause=run_once target={"words":["create"]}`}
	if got := omissionNotes(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}
