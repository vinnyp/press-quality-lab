package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"reflect"
	"testing"
)

// QE2, QE7, QP23: assertions below cover the rules named in the proof ledger.
// QL8, QS13: row locations affect the covered checks only in the declared modes.
func TestRowsPlacement(t *testing.T) {
	for _, mode := range []Mode{OfflineMode, LiveMode, ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			in := liveFixture(t, "case-184")
			in.Mode = mode
			in.Scopes = []rulebook.Scope{rulebook.ConformanceScope}
			base, err := Build(in)
			if err != nil {
				t.Fatal(err)
			}
			c := obj(arr(in.Subject["commands"])[0])
			for _, declaration := range []struct {
				name    string
				rows    any
				changed bool
				empty   bool
			}{
				{"none", "none", false, false},
				{"other_mode", Object{map[bool]string{true: "offline", false: "live"}[mode.IsLive()]: Object{"format": "json", "pointer": ""}, "may_be_empty": "empty account"}, false, false},
				{"required", Object{"offline": Object{"format": "json", "pointer": ""}, "live": Object{"format": "json", "pointer": ""}, "may_be_empty": nil}, true, false},
				{"may_be_empty", Object{"offline": Object{"format": "json", "pointer": ""}, "live": Object{"format": "json", "pointer": ""}, "may_be_empty": "empty account"}, true, true},
			} {
				t.Run(declaration.name, func(t *testing.T) {
					c["rows"] = declaration.rows
					p, err := Build(in)
					if err != nil {
						t.Fatal(err)
					}
					if len(p.Checks) != len(base.Checks) {
						t.Fatalf("checks %d want %d", len(p.Checks), len(base.Checks))
					}
					for i, ch := range p.Checks {
						old := base.Checks[i]
						if !reflect.DeepEqual(ch.Keys, old.Keys) {
							t.Fatal("row declaration changed invocations")
						}
						pre := ch.Preimage
						family := pre["family"]
						if !mode.IsLive() {
							family = pre["probe"]
						}
						words := pre["words"]
						if mode.IsLive() {
							words = obj(pre["invocation"])["words"]
						}
						named := family == "exit_codes" || family == "byte_bound" || family == "store_unchanged" || family == "determinism" || family == "source_label"
						applies := declaration.changed && named && reflect.DeepEqual(words, c["words"])
						if applies {
							if ch.ID == old.ID {
								t.Fatal("row location did not enter id", family)
							}
							if declaration.empty && (ch.Required["crediting"] != false || ch.Required["empty_satisfiable"] != false) {
								t.Fatal("empty rows still credit", family, ch.Required)
							}
							if ch.Rows == nil {
								t.Fatal("missing typed rows")
							}
							if !declaration.empty && (ch.Required["crediting"] != old.Required["crediting"] || ch.Required["empty_satisfiable"] != old.Required["empty_satisfiable"]) {
								t.Fatal("required rows changed credit fields")
							}
							want := Object{"location": Object{"format": "json", "pointer": ""}, "may_be_empty": declaration.empty}
							if !reflect.DeepEqual(obj(pre["parameters"])["rows"], want) {
								t.Fatal("wrong row id parameter", pre)
							}
						} else if !reflect.DeepEqual(ch.Preimage, old.Preimage) || !reflect.DeepEqual(ch.Required, old.Required) {
							t.Fatalf("unrelated check changed: %v", family)
						}
					}
				})
			}
		})
	}
}

// QE2, QE7, QP23: assertions below cover the rules named in the proof ledger.
func TestToolRowsPlacement(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			in := liveFixture(t, "case-184")
			in.Mode = mode
			tool := obj(arr(obj(obj(in.Subject["live"])["mcp"])["tools"])[0])
			base := mustLive(t, in)
			location := Object{"source": "text", "format": "ndjson", "pointer": "/item"}
			tool["rows"] = Object{"live": location, "may_be_empty": "empty account"}
			p := mustLive(t, in)
			count := 0
			for i, ch := range p.Checks {
				applies := ch.Preimage["family"] == "mcp" && (ch.Preimage["probe"] == "call" || ch.Preimage["probe"] == "bounding") && obj(ch.Preimage["invocation"])["tool"] == tool["name"]
				if applies {
					count++
					if ch.ID == base.Checks[i].ID || ch.Required["crediting"] != false || ch.Required["empty_satisfiable"] != false || ch.Rows == nil {
						t.Fatal(ch)
					}
					want := Object{"location": location, "may_be_empty": true}
					if !reflect.DeepEqual(obj(ch.Preimage["parameters"])["rows"], want) {
						t.Fatal(ch.Preimage)
					}
				} else if !reflect.DeepEqual(ch.Preimage, base.Checks[i].Preimage) || !reflect.DeepEqual(ch.Required, base.Checks[i].Required) {
					t.Fatalf("unrelated tool check changed: %v", ch.Preimage)
				}
			}
			if count != 2 {
				t.Fatalf("tested %d checks", count)
			}
			obj(tool["rows"])["may_be_empty"] = "another empty reason"
			q := mustLive(t, in)
			for i, ch := range q.Checks {
				if ch.ID != p.Checks[i].ID {
					t.Fatal("reason changed id")
				}
			}
		})
	}
}

// QE7, QP23: assertions below cover the rules named in the proof ledger.
func TestRowsScope(t *testing.T) {
	s := Object{"commands": Array{Object{"words": Array{"list"}, "rows": Object{"offline": Object{"format": "json", "pointer": ""}, "live": Object{"format": "json", "pointer": ""}, "may_be_empty": "empty account"}}}}
	for _, mode := range []Mode{OfflineMode, LiveMode, ReplayMode} {
		for _, family := range []string{"bare", "discovery", "unknown_flag", "flag_named", "long_argument", "refusal", "error_path", "sync", "key_leak", "authored"} {
			t.Run(string(mode)+"_"+family, func(t *testing.T) {
				pre := Object{"words": Array{"list"}, "parameters": Object{}, "probe": family}
				if mode.IsLive() {
					pre["family"] = family
					pre["invocation"] = Object{"words": Array{"list"}}
				}
				if family == "authored" {
					pre["probe"] = nil
					if mode.IsLive() {
						pre["family"] = nil
					}
				}
				before := copyObject(pre)
				rows, credit, empty := placeRows(s, mode, pre, true, true)
				if rows != nil || !credit || !empty || !reflect.DeepEqual(pre, before) {
					t.Fatalf("unrelated check changed: %v %v %v %v", rows, credit, empty, pre)
				}
			})
		}
	}
}
