package plan

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/rulebook"
)

// QL3, QL43: the worked store description. A store check of a command whose store
// description has its own reason carries that description and the presence of the
// reason; the remote check of the same command does not.
func TestWorkedStoreDescription(t *testing.T) {
	in := liveFixture(t, "case-998")
	in.Scopes = []rulebook.Scope{rulebook.ConformanceScope}
	in.Seed = []Entry{{Path: "data.json", Data: []byte("{\"widgets\":[]}\n")}}
	s := in.Subject
	s["store"], s["bookkeeping"] = "data.json", Array{".local/state/widgets"}
	list := obj(arr(s["commands"])[0])
	list["rows"] = Object{"live": Object{"format": "json", "pointer": "/items"}, "store": Object{"format": "json", "pointer": "/items", "may_be_empty": "The store cannot apply the filter."}, "may_be_empty": nil}
	live := obj(s["live"])
	live["origin"], live["base_path"] = "https://api.widgets.example", "/v1"
	live["source_field"] = Object{"pointer": "/source", "remote": "api", "store": "local"}
	obj(arr(live["commands"])[0])["live_args"] = Array{"--json"}
	p := mustLive(t, in)
	const want = `{"base_path":"/v1","bookkeeping":[".local/state/widgets"],"budget_seconds":30,"dimension":"provenance-honesty","earlier":[],"env":{},"expected":null,"family":"source_label","index":null,"invocation":{"args":["--json"],"words":["list"]},"origin":"https://api.widgets.example","parameters":{"pointer":"/source","remote":"api","rows":{"location":{"format":"json","pointer":"/items"},"may_be_empty":true},"store":"local"},"path":null,"predicate":null,"probe":"store","runbook":null,"scheme":"pql-check-id-live-1","seed":"d450f3278f1a38baa7d5306dc2a5fd3de089508bdd1f4b22e1d8d5355b5fc2ee","step":null,"store":"data.json","volatile":[]}`
	store := findLive(t, p, "source_label", "store", Array{"list"})
	if got := liveCanonical(t, store.Preimage); got != want || store.ID != "78ce703d68862f9336816cacffc60d2ef12df6b13480ec7858c5870703c064f8" {
		t.Fatalf("id %s preimage %s", store.ID, got)
	}
	remote := findLive(t, p, "source_label", "remote", Array{"list"})
	if got := liveCanonical(t, obj(remote.Preimage["parameters"])["rows"]); got != `{"location":{"format":"json","pointer":"/items"},"may_be_empty":false}` {
		t.Fatal(got)
	}
	if store.Required["crediting"] != false || remote.Required["crediting"] != true {
		t.Fatalf("crediting store=%v remote=%v", store.Required["crediting"], remote.Required["crediting"])
	}
}
