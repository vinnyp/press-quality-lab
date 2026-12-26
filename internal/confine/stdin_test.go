package confine

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestDeclaredStdinResolver(t *testing.T) {
	// QS7, QH13: only keys carrying the declaration's digest receive its bytes.
	r := resolverFixture()
	r.Planned.Subject["offline"] = plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"account"}}, "stdin": "{\"name\":\"gear\"}\n"}}
	for _, row := range []struct {
		name   string
		digest any
		want   string
	}{
		{"Declared", "1b00c3e1c22a4a49969ee94fabc50d88a3383aa3bc92bd35d45c29b76c2b48a8", "{\"name\":\"gear\"}\n"},
		{"Help", nil, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			words := plan.Array{"account"}
			if row.name == "Help" {
				words = append(words, "--help")
			}
			key := observe.Key{"words": words, "offline_args": plan.Array{}, "env": plan.Array{}}
			if row.digest != nil {
				key["stdin"] = row.digest
			}
			inv, err := r.Resolve(key, observe.Spec{})
			if err != nil {
				t.Fatal(err)
			}
			field := reflect.ValueOf(inv).FieldByName("Stdin")
			if !field.IsValid() || field.String() != row.want {
				t.Fatalf("standard input missing or wrong: %+v", inv)
			}
		})
	}
}

// QH13: discovery and refusal runs keep the empty standard input.
func TestDeclaredStdinExcludedInvocations(t *testing.T) {
	r := resolverFixture()
	r.Subject.Stdin = "foreign-template-input"
	r.Computation.Stdin = "foreign-template-input"
	r.Planned.Subject["offline"] = plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"account"}}, "stdin": "declared-input"}}
	commands, ok := r.Planned.Subject["commands"].(plan.Array)
	if !ok {
		t.Fatal("commands")
	}
	account, ok := commands[1].(plan.Object)
	if !ok {
		t.Fatal("command")
	}
	account["refusal"] = plan.Object{"env": plan.Object{}}
	for _, role := range []string{"unconfirmed", "read_first", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"} {
		key := plan.RefusalKey(plan.Array{"account"}, plan.Array{"account"}, role, plan.Object{})
		inv, err := r.Resolve(key, observe.Spec{})
		if err != nil || inv.Stdin != "" {
			t.Fatalf("refusal %s input %q error %v", role, inv.Stdin, err)
		}
	}
	comp := plan.Array{"computations/value", "{SEED}/data", "{SUBJECT_DIR}/declared", "{CAPTURE:first}"}
	inv, err := r.Resolve(observe.Key{"computation": comp}, observe.Spec{CheckID: "check", CapturePaths: map[string]string{"first": "/capture"}})
	if err != nil || inv.Stdin != "" {
		t.Fatalf("computation input %q error %v", inv.Stdin, err)
	}
}
