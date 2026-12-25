package confine

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// named returns every entry of a child's environment under one name.
func named(env []string, name string) []string {
	var out []string
	for _, entry := range env {
		if strings.HasPrefix(entry, name+"=") {
			out = append(out, entry)
		}
	}
	return out
}

func TestRefusalResolveEnvironment(t *testing.T) {
	const value = "synthetic-dummy-credential"
	t.Setenv("SYNTHETIC_KEY", "inherited-foreign-value")
	s := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"delete"}, "refusal": plan.Object{"env": plan.Object{"SYNTHETIC_KEY": value}}}}, "offline": plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"delete"}}, "args": plan.Array{"--offline"}, "env": plan.Object{"OFFLINE_ONLY": "synthetic-offline"}}}}
	resolver := Resolver{Planned: grade.Planned{Subject: s}}
	for _, role := range []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"} {
		t.Run(role, func(t *testing.T) {
			words := plan.Array{"delete", "gear"}
			if strings.HasPrefix(role, "read_") {
				words = plan.Array{"list"}
			}
			k := plan.RefusalKey(plan.Array{"delete"}, words, role, plan.Object{"SYNTHETIC_KEY": value})
			inv, err := resolver.Resolve(k, observe.Spec{HomePath: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(inv.Env, []string{"SYNTHETIC_KEY=" + value}) || len(inv.Words) != len(words) {
				t.Fatal("refusal environment or arguments")
			}
			env, err := Environment(inv.Directory, os.Getuid(), inv.Env)
			if err != nil {
				t.Fatal(err)
			}
			if got := named(env, "SYNTHETIC_KEY"); !reflect.DeepEqual(got, []string{"SYNTHETIC_KEY=" + value}) || len(named(env, "OFFLINE_ONLY")) != 0 {
				t.Fatal("child environment differs")
			}
			// A key from another declaration must fail without printing the value.
			other := plan.RefusalKey(plan.Array{"delete"}, words, role, plan.Object{"SYNTHETIC_KEY": "another-synthetic-value"})
			_, err = resolver.Resolve(other, observe.Spec{})
			if err == nil || strings.Contains(err.Error(), value) || strings.Contains(err.Error(), "another-synthetic-value") {
				t.Fatal("digest mismatch not safely rejected")
			}
			var fault *grade.Error
			if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QA4" || fault.Cause != "refusal environment mismatch" {
				t.Fatal("wrong mismatch fault")
			}

		})
	}
	ordinary := plan.SubjectKey(s, plan.Array{"delete"}, "seed", nil, nil)
	inv, err := resolver.Resolve(ordinary, observe.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(inv.Env, []string{"OFFLINE_ONLY=synthetic-offline"}) {
		t.Fatal("refusal environment escaped its run")
	}

	s["commands"] = plan.Array{plan.Object{"words": plan.Array{"delete"}, "refusal": plan.Object{}}}
	key := plan.RefusalKey(plan.Array{"delete"}, plan.Array{"delete", "gear"}, "unconfirmed", nil)
	inv, err = resolver.Resolve(key, observe.Spec{HomePath: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	env, err := Environment(inv.Directory, os.Getuid(), inv.Env)
	if err != nil {
		t.Fatal(err)
	}
	if got := named(env, "PATH"); !reflect.DeepEqual(got, []string{"PATH=/usr/bin:/bin"}) || len(named(env, "SYNTHETIC_KEY")) != 0 {
		t.Fatal("undeclared inherited variable reached child")
	}
}

func TestRefusalReservedEnvironment(t *testing.T) {
	home := t.TempDir()
	const value = "synthetic-reserved-value"
	if _, err := Environment(home, os.Getuid(), []string{"SYNTHETIC_KEY=" + value}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"HOME", "TMPDIR", "PATH", "LANG", "LC_ALL", "TZ", "__CF_USER_TEXT_ENCODING", "DYLD_SYNTHETIC", "__CF_SYNTHETIC"} {
		t.Run(name, func(t *testing.T) {
			_, err := Environment(home, os.Getuid(), []string{name + "=" + value})
			if err == nil || err.Error() != "reserved environment declaration" {
				t.Fatal("reserved name not safely refused")
			}
		})
	}
}
