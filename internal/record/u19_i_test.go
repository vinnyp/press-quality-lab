package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"reflect"
	"testing"
)

func TestU19EnumerationTargets(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			keys := []Object{plan.EnumerationKey("before", 1), plan.EnumerationKey("before", 2), plan.EnumerationKey("after", 1), plan.EnumerationKey("after", 2), plan.ProbeKey("sync", "list", Array{"list"}, 1)}
			ch := plan.Check{ID: "enumeration", Required: Object{}, Preimage: Object{"family": "sync", "probe": "enumeration"}, Keys: keys}
			doc, _, err := Build(Input{Mode: mode, Plan: plan.Plan{Checks: []plan.Check{ch}}, Results: map[string]Resolution{"enumeration": {Result: decide.Result{Outcome: "held"}}}})
			if err != nil {
				t.Fatal(err)
			}
			ev := assertType[Object](t, assertType[Array](t, doc["evidence"])[0])
			want := Array{Object{"kind": "invocation", "id": "enumeration#1", "tier": string(mode)}, Object{"kind": "invocation", "id": "enumeration#2", "tier": string(mode)}, Object{"kind": "invocation", "id": "enumeration#3", "tier": string(mode)}}
			if !reflect.DeepEqual(ev["targets"], want) {
				t.Fatalf("targets %v", ev["targets"])
			}
			if len(ch.Keys) != 5 {
				t.Fatal("recording page keys changed")
			}
		})
	}
}
