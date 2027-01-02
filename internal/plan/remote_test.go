package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"testing"
)

func remoteRunbook(t *testing.T, second, third any) Plan {
	t.Helper()
	commands, steps := Array{}, Array{}
	for i, name := range []string{"first", "second", "third"} {
		c := Object{"words": Array{name}, "class": "safe", "writes": true, "budget_seconds": strictjson.Number("1")}
		value := []any{false, second, third}[i]
		if value != nil {
			c["changes_remote"] = value
		}
		commands = append(commands, c)
		steps = append(steps, Object{"name": name, "words": Array{name}, "budget_seconds": strictjson.Number("1"), "checks": Array{Object{"dimension": "execution", "predicate": "exit_code", "expected": Object{"literal": strictjson.Number("0")}}}})
	}
	s := subject.File{"subject_file_version": "1.5", "commands": commands, "runbooks": Array{Object{"name": "book", "steps": steps}}}
	p, err := Build(Input{Subject: s, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// QO8
func TestRemoteRunbookMarks(t *testing.T) {
	for _, r := range []struct {
		name             string
		second, third    any
		remote, unstated bool
	}{
		{"remote second", true, false, true, false}, {"unstated second", nil, false, false, true}, {"unstated third outranks remote second", true, nil, false, true}, {"all local", false, false, false, false},
	} {
		t.Run(r.name, func(t *testing.T) {
			p := remoteRunbook(t, r.second, r.third)
			for i, step := range p.Runbooks[0].Steps {
				if step.Remote.LeftOut != (i > 0 && r.remote) || step.Remote.Unstated != (i > 0 && r.unstated) {
					t.Fatalf("step %d: %+v", i, step.Remote)
				}
				for _, index := range step.Required {
					ch := p.Checks[index]
					if ch.Remote.LeftOut != step.Remote.LeftOut || ch.Remote.Unstated != step.Remote.Unstated {
						t.Fatalf("probe %s left_out=%v unstated=%v", ch.Preimage["probe"], ch.Remote.LeftOut, ch.Remote.Unstated)
					}
				}
			}
			local := remoteRunbook(t, false, false)
			for i, ch := range p.Checks {
				if ch.ID != local.Checks[i].ID {
					t.Fatal("statement entered check identity")
				}
			}
		})
	}
}

// QO8 QP20
func TestRemoteRefusalAndSecretMarks(t *testing.T) {
	for _, unstated := range []bool{false, true} {
		t.Run(map[bool]string{false: "remote", true: "unstated wins"}[unstated], func(t *testing.T) {
			d := Object{"words": Array{"delete"}, "class": "destructive", "changes_remote": false, "budget_seconds": strictjson.Number("1"), "refusal": Object{"args": Array{"42"}, "confirm": Object{"args": Array{"--yes"}, "position": "end"}, "text": "confirm", "read_back": Object{"words": Array{"read"}, "args": Array{}}}}
			if unstated {
				delete(d, "changes_remote")
			}
			s := subject.File{"subject_file_version": "1.5", "commands": Array{d, Object{"words": Array{"read"}, "class": "safe", "changes_remote": true, "budget_seconds": strictjson.Number("1")}}, "secret": Object{"commands": Array{Array{"delete"}, Array{"read"}}}}
			p, err := Build(Input{Subject: s, Scopes: []rulebook.Scope{rulebook.ConformanceScope, rulebook.DestructiveScope}})
			if err != nil {
				t.Fatal(err)
			}
			seen := 0
			for _, ch := range p.Checks {
				if ch.Preimage["probe"] == "refusal" || ch.Preimage["probe"] == "planted_secret" {
					seen++
					if ch.Remote.LeftOut == unstated || ch.Remote.Unstated != unstated {
						t.Fatalf("probe %s left_out=%v unstated=%v", ch.Preimage["probe"], ch.Remote.LeftOut, ch.Remote.Unstated)
					}
				}
			}
			if seen != 2 {
				t.Fatal(seen)
			}
		})
	}
}

// QE3: help cannot change exclusions fixed from the file before collection.
// QO8
func TestHelpKeepsFileExclusion(t *testing.T) {
	p := remoteRunbook(t, true, false)
	// Help makes an earlier call unstated. The already excluded suffix stays excluded.
	in := Input{Subject: p.Checks[0].Subject, Scopes: p.Scopes}
	first := obj(arr(obj(arr(in.Subject["runbooks"])[0])["steps"])[0])
	first["words"] = Array{"first", "42"}
	var err error
	p, err = Build(in)
	if err != nil {
		t.Fatal(err)
	}
	ApplyHelpStatements(&p, subject.HelpStatements{subject.HelpStatementKey(Array{"first"}): subject.CallHelp{State: "read", Names: []string{"purge"}}})
	if !p.Runbooks[0].Steps[0].Remote.Unstated {
		t.Fatal("help did not refine the earlier call")
	}
	for _, step := range p.Runbooks[0].Steps[1:] {
		if !step.Remote.LeftOut {
			t.Fatal("help changed fixed step exclusion")
		}
		for _, i := range step.Required {
			if !p.Checks[i].Remote.LeftOut {
				t.Fatal("help changed fixed check exclusion")
			}
		}
	}
}
