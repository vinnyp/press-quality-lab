package plan

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QE2, QE7, QP1, QP15: assertions below cover the rules named in the proof ledger.
// QS6: opt-outs remove the named argument probes, including flag_named.
func TestProbePlacement(t *testing.T) {
	for _, row := range []struct {
		name  string
		fact  any
		opt   Object
		class any
		want  []string
	}{
		{"writer", true, nil, "safe", []string{"unknown_flag", "flag_named", "long_argument"}},
		{"reader", true, Object{}, "safe", []string{"unknown_flag", "flag_named", "long_argument"}},
		{"unknown_opt", true, Object{"unknown_flag": "accepts flags"}, "safe", []string{"long_argument"}},
		{"long_opt", true, Object{"long_argument": "accepts text"}, "safe", []string{"unknown_flag", "flag_named"}},
		{"both_opt", true, Object{"unknown_flag": "accepts flags", "long_argument": "accepts text"}, "safe", nil},
		{"not_store", false, nil, "safe", nil},
		{"placeholder", Object{"placeholder": "store"}, nil, "safe", nil},
		{"destructive", true, nil, "destructive", nil},
		{"class_placeholder", true, nil, Object{"placeholder": "class"}, []string{"unknown_flag", "flag_named", "long_argument"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := Object{"commands": Array{Object{"words": Array{"list"}, "class": row.class, "writes": row.name != "reader", "budget_seconds": strictjson.Number("7"), "probe_opt_outs": row.opt}}, "facts": Object{"store_backed": row.fact}, "runbooks": Array{}}
			p, err := Build(Input{Subject: s, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, ch := range p.Checks {
				probe := text(ch.Preimage["probe"])
				if probe != "unknown_flag" && probe != "flag_named" && probe != "long_argument" {
					continue
				}
				got = append(got, probe)
				dims := map[string]string{"unknown_flag": "graceful-failure", "flag_named": "error-message-quality", "long_argument": "robustness"}
				parameters := Object{"flag": "--pql-no-such-flag-7b3e", "exit_codes": nil}
				target := Array{"list", "--pql-no-such-flag-7b3e"}
				if probe == "long_argument" {
					parameters = Object{"length": strictjson.Number("4096"), "exit_codes": nil}
					target = Array{"list", strings.Repeat("a", 4096)}
				}
				if ch.Preimage["dimension"] != dims[probe] || !reflect.DeepEqual(ch.Preimage["parameters"], parameters) || ch.Preimage["budget_seconds"] != strictjson.Number("7") || len(ch.Keys) != 2 || !reflect.DeepEqual(ch.Keys[1]["words"], target) {
					t.Fatalf("preimage/keys: %#v %#v", ch.Preimage, ch.Keys)
				}
				if ch.Required["crediting"] != (probe != "long_argument") || ch.Required["empty_satisfiable"] != false {
					t.Fatalf("required: %#v", ch.Required)
				}
				if len(ch.Keys) != 2 || !reflect.DeepEqual(ch.Keys[0]["words"], Array{"list"}) {
					t.Fatalf("keys: %#v", ch.Keys)
				}
			}
			if !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %v want %v", got, row.want)
			}
		})
	}
}

// QE2: assertions below cover the rules named in the proof ledger.
func TestProbeWorkedID(t *testing.T) {
	const preimage = `{"bookkeeping":[".local/state/widgets"],"budget_seconds":30,"dimension":"graceful-failure","earlier":[],"env":{"WIDGETS_OFFLINE":"6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b"},"expected":null,"index":null,"offline_args":["--offline"],"parameters":{"exit_codes":null,"flag":"--pql-no-such-flag-7b3e"},"path":null,"predicate":null,"probe":"unknown_flag","runbook":null,"scheme":"pql-check-id-1","seed":"c7456dbd3a1fad65c51397e7f49302cba427ae628dd816e9f3b289439c01ff4a","step":null,"store":"data.json","words":["list"]}`
	value, ok := strictjson.Read([]byte(preimage), strictjson.Bounds{Bytes: 4096, Depth: 32, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("literal preimage")
	}
	id, err := CheckID(obj(value))
	if err != nil || id != "1908c57c77c8c7e408a76a261a31fb82ac91476fd5d5e354baf6014e29971f2c" {
		t.Fatalf("%s %v", id, err)
	}
	sub := Object{"commands": Array{Object{"words": Array{"list"}, "class": "safe", "writes": true, "budget_seconds": strictjson.Number("30")}}, "facts": Object{"store_backed": true}, "seed": "seed", "store": "data.json", "bookkeeping": Array{".local/state/widgets"}, "offline": Array{Object{"applies_to": Array{Array{"list"}}, "args": Array{"--offline"}, "env": Object{"WIDGETS_OFFLINE": "1"}}}, "runbooks": Array{}}
	p, err := Build(Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}, Seed: []Entry{{Path: "data.json", Digest: "3a8faa48b8f9b4a4ee9325929bebc6d41692a782586147918ae4b995fba81b8b"}, {Path: ".config/widgets/token", Digest: "b7a2426b2cad538728ed95180a5323b463b166d48bd1d3270ba46e72fd958d7f"}, {Path: ".config", Directory: true}, {Path: ".config/widgets", Directory: true}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range p.Checks {
		if ch.Preimage["probe"] == "unknown_flag" {
			if !reflect.DeepEqual(ch.Preimage, value) || ch.ID != id {
				t.Fatalf("%#v", ch.Preimage)
			}
			return
		}
	}
	t.Fatal("unknown-flag check missing")
}

// QP1: assertions below cover the rules named in the proof ledger.
func TestProbeDeclarationOrder(t *testing.T) {
	sub := Object{"facts": Object{"store_backed": true}, "commands": Array{Object{"words": Array{"list"}, "class": "safe", "writes": true}, Object{"words": Array{}, "class": "safe", "writes": false}, Object{"words": Array{"last"}, "class": "safe", "writes": false}}, "runbooks": Array{}}
	p, err := Build(Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
	if err != nil {
		t.Fatal(err)
	}
	for _, probe := range []string{"unknown_flag", "flag_named", "long_argument"} {
		var got Array
		for _, ch := range p.Checks {
			if ch.Preimage["probe"] == probe {
				got = append(got, ch.Preimage["words"])
			}
		}
		if !reflect.DeepEqual(got, Array{Array{"list"}, Array{}, Array{"last"}}) {
			t.Fatalf("%s: %#v", probe, got)
		}
	}
}
