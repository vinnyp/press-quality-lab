package plan

import (
	"reflect"
	"testing"
)

func TestRound3CredentialInvocation(t *testing.T) {
	subject := Object{"commands": Array{Object{"words": Array{}}}, "live": Object{"commands": Array{Object{"words": Array{}, "needs_credential": true}}, "mcp": Object{"tools": Array{Object{"name": "synthetic", "needs_credential": true}}}}}
	for _, invocation := range []Object{{"words": Array{}}, {"tool": "synthetic"}} {
		if !LiveNeedsCredential(subject, Object{"invocation": invocation}) {
			t.Fatal("declared credential omitted")
		}
	}
	if !LiveNeedsCredential(subject, Object{"family": "mcp", "invocation": nil}) {
		t.Fatal("MCP start credential omitted")
	}
	for _, row := range []struct {
		family any
		cause  string
	}{
		{nil, "live credential invocation is null"},
		{"sync", "sync credential selection requires U15"},
	} {
		t.Run(row.cause, func(t *testing.T) {
			defer func() {
				f, ok := recover().(*Fault)
				if !ok || f.Rule != "QL8" || f.Cause != row.cause {
					t.Fatalf("fault %+v", f)
				}
			}()
			LiveNeedsCredential(subject, Object{"family": row.family, "invocation": nil, "words": Array{}})
		})
	}
}

func TestRound3PreconditionComputationKey(t *testing.T) {
	in := liveFixture(t, "case-182")
	check := reviewCheck("availability")
	check["precondition"] = Object{"computation": Object{"argv": Array{"/usr/bin/printf", "true"}, "budget_seconds": number(1), "declared_files": Array{}, "captures": Array{}, "reads": Array{}}}
	obj(in.Subject["live"])["runbooks"] = Array{reviewBook("precondition", reviewStep("first", Object{"words": Array{"list"}}, check))}
	p := mustLive(t, in)
	found := 0
	for _, ch := range p.Checks {
		if ch.Preimage["runbook"] != "precondition" {
			continue
		}
		found++
		want := Object{"computation": Array{"/usr/bin/printf", "true"}, "runbook": "precondition", "step": "first", "words": nil, "home": "scratch"}
		if len(ch.Keys) != 2 || !reflect.DeepEqual(ch.Keys[1], want) {
			t.Fatalf("keys %+v", ch.Keys)
		}
	}
	if found != 1 {
		t.Fatalf("checks %d", found)
	}
}
