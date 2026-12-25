//go:build necessity_test

package confine_test

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestParityRefusalEnvironment(t *testing.T) {
	// QP20, QT5: every role uses only the destructive command's bound declarations.
	t.Setenv("SYNTHETIC_REFUSAL", "caller_value")
	for _, role := range []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"} {
		for _, mode := range []string{"declared", "absent", "empty", "wrong_digest", "missing_name", "extra_name", "missing_declaration", "missing_command", "prefix_command"} {
			t.Run(role+"_"+mode, func(t *testing.T) {
				settings := plan.Object{}
				digests := plan.Object{}
				if mode != "absent" && mode != "empty" {
					settings["env"] = plan.Object{"SYNTHETIC_REFUSAL": "declared_value", "A_SYNTHETIC": "first"}
					digests["SYNTHETIC_REFUSAL"] = fmt.Sprintf("%x", sha256.Sum256([]byte("declared_value")))
					digests["A_SYNTHETIC"] = fmt.Sprintf("%x", sha256.Sum256([]byte("first")))
				}
				if mode == "empty" {
					settings["env"] = plan.Object{}
				}
				command := plan.Object{"words": plan.Array{"remove"}, "refusal": settings}
				s := subject.File{"commands": plan.Array{command, plan.Object{"words": plan.Array{"read"}}}, "offline": plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"read"}, plan.Array{"remove"}}, "env": plan.Object{"OFFLINE_ONLY": "must_not_pass"}}}}
				key := observe.Key{"words": plan.Array{"read", "--json"}, "offline_args": plan.Array{}, "env": plan.Array{}, "refusal": plan.Object{"command": plan.Array{"remove"}, "role": role, "env": digests}}
				wantFault := ""
				switch mode {
				case "wrong_digest":
					digests["SYNTHETIC_REFUSAL"] = strings.Repeat("0", 64)
					wantFault = "refusal environment mismatch"
				case "missing_name":
					delete(digests, "SYNTHETIC_REFUSAL")
					wantFault = "refusal environment mismatch"
				case "extra_name":
					digests["EXTRA"] = strings.Repeat("0", 64)
					wantFault = "refusal environment mismatch"
				case "missing_declaration":
					delete(command, "refusal")
					wantFault = "missing refusal declaration"
				case "prefix_command":
					refusal, ok := key["refusal"].(plan.Object)
					if !ok {
						t.Fatal("invalid fixture refusal")
					}
					refusal["command"] = plan.Array{"remove", "child"}
					wantFault = "missing refusal command"
				case "missing_command":
					command["words"] = plan.Array{"other"}
					wantFault = "missing refusal command"
				}
				base := confine.Invocation{Env: []string{"STALE=must_not_pass"}}
				recorder := parityResolver{plan: plan.Plan{Checks: []plan.Check{{Subject: s}}}, subject: base}
				engine := confine.Resolver{Planned: grade.Planned{Subject: s}, Subject: base}
				got, err := recorder.resolve(key, observe.Spec{})
				actual, engineErr := engine.Resolve(key, observe.Spec{})
				if wantFault != "" {
					if err == nil || !strings.Contains(err.Error(), wantFault) || engineErr == nil || !strings.Contains(engineErr.Error(), wantFault) {
						t.Fatalf("want %s; recorder=%v engine=%v", wantFault, err, engineErr)
					}
					return
				}
				wantEnv := []string{}
				if mode == "declared" {
					wantEnv = []string{"A_SYNTHETIC=first", "SYNTHETIC_REFUSAL=declared_value"}
				}
				if err != nil || engineErr != nil || !slices.Equal(got.Words, []string{"read", "--json"}) || !slices.Equal(got.Env, wantEnv) || !slices.Equal(got.Words, actual.Words) || !slices.Equal(got.Env, actual.Env) {
					t.Fatalf("recorder words=%q env=%q err=%v; engine words=%q env=%q err=%v; want env=%q", got.Words, got.Env, err, actual.Words, actual.Env, engineErr, wantEnv)
				}
			})
		}
	}
}

func TestParityRefusalEnvironmentValues(t *testing.T) {
	// QE18: mask every command's refusal values, even without offline declarations.
	p := plan.Plan{Checks: []plan.Check{{Subject: subject.File{"commands": plan.Array{
		plan.Object{"refusal": plan.Object{"env": plan.Object{"ONE": "first_value"}}},
		plan.Object{"words": plan.Array{"other"}, "refusal": plan.Object{"env": plan.Object{"TWO": "second_value"}}},
	}}}}}
	got := parityEnvironmentValues(p)
	slices.Sort(got)
	if !slices.Equal(got, []string{"first_value", "second_value"}) {
		t.Fatalf("mask values=%q", got)
	}
}
