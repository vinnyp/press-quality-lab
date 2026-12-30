package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"testing"
)

// QE2, QL6, QL9: an undeclared addition changes no id, and a reason contributes presence only.
func TestSubjectVersionStableID(t *testing.T) {
	s := Object{"commands": Array{Object{"words": Array{"list"}, "class": "safe", "writes": false, "exit_codes": nil, "byte_bound": strictjson.Number("65536"), "budget_seconds": strictjson.Number("30")}}, "offline": Array{Object{"applies_to": Array{Array{"list"}}, "args": Array{"--offline"}, "env": Object{}}}, "store": "data.json", "bookkeeping": Array{".local/state/widgets"}, "seed": "seed", "secret": nil, "declared_count": strictjson.Number("1"), "runbooks": Array{}}
	for name, value := range subject.Create("bin/synthetic") {
		if _, present := s[name]; !present && name != "comment" {
			s[name] = value
		}
	}
	seed := []Entry{{Path: "data.json", Data: []byte("{\"widgets\":[]}\n")}}
	var old []Check
	for _, version := range []string{"1.3", "1.4"} {
		s["subject_file_version"] = version
		if _, fault := subject.Parse(strictjson.Write(s)); fault != nil {
			t.Fatal("invalid subject", fault)
		}
		p, err := Build(Input{Subject: s, Seed: seed, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, c := range p.Checks {
			if c.Preimage["probe"] == "byte_bound" && c.Preimage["words"] != nil {
				found = true
			}
			if c.Preimage["probe"] == "byte_bound" && c.Preimage["words"] != nil && c.ID != "46c4884c4195f646969ad14aca889bb614643f7c5e7e88bdec87d1032c0344d7" {
				t.Fatal(c.ID)
			}
		}
		if !found {
			t.Fatal("byte-bound check missing")
		}
		if old != nil {
			if len(p.Checks) != len(old) {
				t.Fatal("check count changed")
			}
			for i, c := range p.Checks {
				if c.ID != old[i].ID {
					t.Fatal("version changed id")
				}
			}
		}
		old = p.Checks
	}
	pre := Object{"probe": "byte_bound", "words": Array{"list"}, "parameters": Object{"bound": strictjson.Number("65536")}}
	command := obj(arr(s["commands"])[0])
	location := Object{"format": "json", "pointer": "", "single_record": true, "may_be_empty": "empty account"}
	command["rows"] = Object{"offline": location, "may_be_empty": nil}
	policy, _, _ := placeRows(s, OfflineMode, pre, true, true)
	want := Object{"location": Object{"format": "json", "pointer": "", "single_record": true}, "may_be_empty": true}
	if policy == nil || !same(obj(pre["parameters"])["rows"], want) {
		t.Fatal(pre)
	}
	first, err := CheckID(pre)
	if err != nil {
		t.Fatal(err)
	}
	location["may_be_empty"] = "another reason"
	placeRows(s, OfflineMode, pre, true, true)
	second, err := CheckID(pre)
	if err != nil || first != second {
		t.Fatal("reason text changed id", err)
	}
}

// QE2, QT5: stdin enters identity as its digest only, and never discovery or refusal.
func TestStdinIdentity(t *testing.T) {
	s := Object{"commands": Array{Object{"words": Array{"list"}}}, "offline": Array{Object{"applies_to": Array{Array{"list"}}, "args": Array{}, "env": Object{}, "stdin": "abc"}}}
	key := SubjectKey(s, Array{"list"}, "seed", nil, nil)
	if key["stdin"] != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatal(key)
	}
	discovery := SubjectKey(s, Array{"list", "--help"}, "empty", nil, nil)
	if _, present := discovery["stdin"]; present {
		t.Fatal(discovery)
	}
}

// QE2: applicable probe and authored parameters include input, never the literal.
func TestStdinCheckParameters(t *testing.T) {
	in := liveFixture(t, "case-184")
	in.Mode = OfflineMode
	in.Scopes = []rulebook.Scope{rulebook.ConformanceScope}
	in.Subject["subject_file_version"] = "1.4"
	c := obj(arr(in.Subject["commands"])[0])
	words := arr(c["words"])
	c["exit_codes"] = Array{strictjson.Number("0")}
	c["byte_bound"] = strictjson.Number("1024")
	in.Subject["offline"] = Array{Object{"applies_to": Array{words}, "args": Array{}, "env": Object{}, "stdin": "abc"}}
	in.Subject["secret"] = Object{"path": "token", "kind": "credential", "token": "synthetic-token", "commands": Array{words}}
	in.Subject["runbooks"] = Array{Object{"name": "input", "steps": Array{Object{"name": "read", "words": words, "budget_seconds": strictjson.Number("10"), "checks": Array{Object{"dimension": "execution", "predicate": "exit_code", "path": nil, "expected": Object{"literal": strictjson.Number("0")}, "exit_codes": nil, "precondition": nil, "expects_truncation": false}}}}}}
	p, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, check := range p.Checks {
		pre := check.Preimage
		params := obj(pre["parameters"])
		probe := text(pre["probe"])
		if probe == "planted_secret" {
			commands := arr(params["commands"])
			if len(commands) != 1 || obj(commands[0])["stdin"] != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
				t.Fatal(pre)
			}
			seen[probe] = true
		} else if same(pre["words"], words) {
			if params["stdin"] != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
				t.Fatal(pre)
			}
			if pre["probe"] == nil {
				probe = "authored"
			}
			seen[probe] = true
		} else if _, present := params["stdin"]; present {
			t.Fatal("unrelated input", pre)
		}
	}
	for _, probe := range []string{"byte_bound", "exit_codes", "store_unchanged", "unknown_flag", "flag_named", "long_argument", "planted_secret", "authored"} {
		if !seen[probe] {
			t.Fatal("not exercised", probe)
		}
	}
}

// QE2: preview replaces text in a refusal's identity and gets no offline input.
func TestPreviewIdentity(t *testing.T) {
	s := Object{"commands": Array{Object{"words": Array{"remove"}}}, "offline": Array{Object{"applies_to": Array{Array{"remove"}}, "args": Array{}, "env": Object{}, "stdin": "abc"}}}
	command := obj(arr(s["commands"])[0])
	r := &subject.Refusal{Args: []string{}, Confirm: subject.Confirmation{Args: []string{"--yes"}, Position: "end"}, Preview: "would delete rows"}
	params, keys := refusalPlan(s, command, r)
	want := Object{"args": Array{}, "confirm": Object{"args": Array{"--yes"}, "position": "end"}, "preview": "would delete rows", "env": Object{}, "read_back": nil, "exit_codes": nil}
	if !same(params, want) {
		t.Fatal(params)
	}
	for _, key := range keys {
		if _, present := key["stdin"]; present {
			t.Fatal(key)
		}
	}
}
