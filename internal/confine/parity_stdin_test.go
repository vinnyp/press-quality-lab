//go:build necessity_test

package confine_test

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestParityStandardInput(t *testing.T) {
	// QT5: the recorder gives a run the same standard input as the engine does.
	const input = "{\"request\":\"synthetic-list\"}\n"
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(input)))
	s := subject.File{
		"commands": plan.Array{plan.Object{"words": plan.Array{"list"}}, plan.Object{"words": plan.Array{"count"}}},
		"offline":  plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"list"}}, "args": plan.Array{}, "env": plan.Object{}, "stdin": input}},
	}
	for _, row := range []struct {
		name, word string
		stdin      any
		want       string
		fault      bool
	}{
		{"declared", "list", digest, input, false},
		{"no key", "list", nil, "", false},
		{"other digest", "list", fmt.Sprintf("%064d", 0), "", true},
		{"undeclared command", "count", digest, "", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			key := observe.Key{"words": plan.Array{row.word}, "offline_args": plan.Array{}, "env": plan.Array{}}
			if row.stdin != nil {
				key["stdin"] = row.stdin
			}
			// A template's own input must never reach a run whose key states none.
			base := confine.Invocation{Stdin: "stale"}
			recorder, err := parityResolver{plan: plan.Plan{Checks: []plan.Check{{Subject: s}}}, subject: base}.resolve(key, observe.Spec{})
			engine, engineErr := confine.Resolver{Planned: grade.Planned{Subject: s}, Subject: base}.Resolve(key, observe.Spec{})
			if (err != nil) != row.fault || (engineErr != nil) != row.fault {
				t.Fatalf("want fault %t; recorder=%v engine=%v", row.fault, err, engineErr)
			}
			if !row.fault && (recorder.Stdin != row.want || engine.Stdin != row.want) {
				t.Fatalf("recorder=%q engine=%q want %q", recorder.Stdin, engine.Stdin, row.want)
			}
		})
	}
}
