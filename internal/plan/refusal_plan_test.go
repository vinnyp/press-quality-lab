package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"testing"
)

// QA8, QE2, QE7, QE9, QP1, QP20: assertions below cover the rules named in the proof ledger.
// QS7, QT5: every refusal role ignores offline settings and uses the declared call.
func TestRefusalPlan(t *testing.T) {
	for _, read := range []bool{false, true} {
		for _, position := range []string{"end", "after_words"} {
			r := Object{"args": Array{"gear"}, "confirm": Object{"args": Array{"--yes"}, "position": position}, "text": "pass --yes to delete", "env": Object{"SYNTHETIC_MODE": "dummy-key"}}
			if read {
				r["read_back"] = Object{"words": Array{"list"}, "args": Array{"--json"}}
			}
			s := Object{"commands": Array{Object{"words": Array{"delete"}, "class": "destructive", "writes": true, "budget_seconds": strictjson.Number("30"), "refusal": r}, Object{"words": Array{"list"}, "class": "safe", "writes": false, "budget_seconds": strictjson.Number("7"), "exit_codes": Array{strictjson.Number("0")}}}, "runbooks": Array{}, "offline": Array{Object{"applies_to": Array{Array{"delete"}, Array{"list"}}, "args": Array{"--offline"}, "env": Object{"OFFLINE": "1"}}}}
			p, err := Build(Input{Subject: s, Scopes: []rulebook.Scope{rulebook.DestructiveScope}})
			if err != nil {
				t.Fatal(err)
			}
			var checks []Check
			for _, ch := range p.Checks {
				if ch.Preimage["probe"] == "refusal" {
					checks = append(checks, ch)
				}
			}
			if len(checks) != 1 {
				t.Fatalf("refusal count %d", len(checks))
			}
			ch := checks[0]
			roles := []string{"unconfirmed", "flag", "confirmed"}
			calls := []Array{{"delete", "gear"}, {"delete", "--pql-no-such-flag-7b3e", "gear"}, {"delete", "gear", "--yes"}}
			if position == "after_words" {
				calls[2] = Array{"delete", "--yes", "gear"}
			}
			if read {
				roles = []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"}
				calls = []Array{{"list", "--json"}, calls[0], {"list", "--json"}, calls[1], calls[2], {"list", "--json"}, {"list", "--json"}, {"list", "--json"}}
			}
			if len(ch.Keys) != len(roles) {
				t.Fatalf("keys %#v", ch.Keys)
			}
			for i, k := range ch.Keys {
				if obj(k["refusal"])["role"] != roles[i] || !reflect.DeepEqual(k["words"], calls[i]) || !reflect.DeepEqual(k["offline_args"], Array{}) || !reflect.DeepEqual(k["env"], Array{}) || k["home"] != "seed" {
					t.Fatalf("key %d: %#v", i, k)
				}
			}
			if ch.Required["crediting"] != true || ch.Required["empty_satisfiable"] != false || !reflect.DeepEqual(ch.Preimage["offline_args"], Array{}) || !reflect.DeepEqual(ch.Preimage["env"], Object{}) {
				t.Fatalf("check %#v", ch)
			}
			if read && obj(obj(ch.Preimage["parameters"])["read_back"])["budget_seconds"] != strictjson.Number("7") {
				t.Fatal("read budget")
			}
			p, err = Build(Input{Subject: s, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
			if err != nil {
				t.Fatal(err)
			}
			for _, ch := range p.Checks {
				if ch.Preimage["probe"] == "refusal" {
					t.Fatal("outside destructive")
				}
			}
		}
	}
}

// QE2: assertions below cover the rules named in the proof ledger.
func TestRefusalWorkedID(t *testing.T) {
	s := Object{"seed": "seed", "store": "data.json", "bookkeeping": Array{".local/state/widgets"}, "runbooks": Array{}, "commands": Array{Object{"words": Array{"delete"}, "class": "destructive", "writes": true, "budget_seconds": strictjson.Number("30"), "refusal": Object{"args": Array{"gear"}, "confirm": Object{"args": Array{"--yes"}, "position": "end"}, "text": "pass --yes to delete", "env": Object{"WIDGETS_MODE": "dummy-key"}, "read_back": Object{"words": Array{"list"}, "args": Array{"--json"}}}}, Object{"words": Array{"list"}, "class": "safe", "writes": false, "budget_seconds": strictjson.Number("30"), "exit_codes": Array{strictjson.Number("0")}}}}
	seed := []Entry{{Path: "data.json", Digest: "3a8faa48b8f9b4a4ee9325929bebc6d41692a782586147918ae4b995fba81b8b"}, {Path: ".config/widgets/token", Digest: "b7a2426b2cad538728ed95180a5323b463b166d48bd1d3270ba46e72fd958d7f"}, {Path: ".config", Directory: true}, {Path: ".config/widgets", Directory: true}}
	p, err := Build(Input{Subject: s, Seed: seed, Scopes: []rulebook.Scope{rulebook.DestructiveScope}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Checks) != 1 || p.Checks[0].ID != "37f85109251599a0369b19f10e8a907385e386cf67c52c85f118e833656a1de4" {
		t.Fatalf("worked check %#v", p.Checks)
	}
}

// QL8: refusal probes are absent in live and replay.
func TestRefusalAbsentLiveAndReplay(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		in := liveFixture(t, "case-182")
		in.Mode = mode
		in.Scopes = append(in.Scopes, rulebook.DestructiveScope)
		in.Subject["commands"] = append(arr(in.Subject["commands"]), Object{"words": Array{"delete"}, "class": "destructive", "writes": true, "budget_seconds": strictjson.Number("7"), "refusal": Object{"args": Array{}, "confirm": Object{"args": Array{"--yes"}, "position": "end"}, "text": "confirm deletion"}})
		p, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		for _, ch := range p.Checks {
			if ch.Preimage["probe"] == "refusal" {
				t.Fatalf("refusal in %s", mode)
			}
		}
	}
}
