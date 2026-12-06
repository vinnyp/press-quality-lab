package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"testing"
)

func TestSyncEnumerationPlaceholder(t *testing.T) {
	s := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"sync"}}, plan.Object{"words": plan.Array{"list"}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"sync"}}, plan.Object{"words": plan.Array{"list"}}}, "sync": plan.Object{"command": plan.Array{"sync"}, "list": plan.Object{"words": plan.Array{"list"}}}}}
	ch := plan.Check{Mode: plan.LiveMode, Subject: s, Preimage: plan.Object{"family": "sync", "probe": "run", "expected": nil, "earlier": plan.Array{}}}
	e := decide.Evidence{Discovery: &decide.Discovery{}}
	if !syncEnumerationRunnable(ch, observe.Controls{}, e) {
		t.Fatal("positive control refused")
	}
	discoveryObject(discoveryArray(discoveryObject(s["live"])["commands"])[1])["calls"] = plan.Object{"placeholder": "Supply the calls."}
	if syncEnumerationRunnable(ch, observe.Controls{}, e) {
		t.Fatal("enumeration would run with a placeholder list")
	}
}

func TestSyncHomeDoesNotReuseRunbook(t *testing.T) {
	source := newHomeSource(plan.Plan{}, nil, Options{RunDirectory: t.TempDir()})
	defer func() {
		if err := source.close(); err != nil {
			t.Error(err)
		}
	}()
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"live": plan.Object{}}, Preimage: plan.Object{"family": "sync", "probe": "run"}}
	first, err := source.prepare(ch, observe.Key(plan.ProbeKey("sync", "run", plan.Array{"sync"}, 1)), observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := source.prepare(ch, observe.Key(plan.ProbeKey("sync", "list", plan.Array{"list"}, 1)), observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if first.HomePath != second.HomePath {
		t.Fatal("sync and list did not share a home")
	}
	ch.Preimage = plan.Object{"family": nil, "probe": nil, "invocation": plan.Object{"words": plan.Array{"list"}}}
	book, err := source.prepare(ch, observe.Key{"runbook": "sync", "words": plan.Array{"list"}}, observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if book.HomePath == first.HomePath {
		t.Fatal("authored runbook reused the generated sync home")
	}
}
