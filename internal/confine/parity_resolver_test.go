//go:build necessity_test

package confine_test

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type parityResolver struct {
	plan                 plan.Plan
	subject, computation confine.Invocation
}

func parityStrings(v any) ([]string, error) {
	switch a := v.(type) {
	case []any:
		result := make([]string, 0, len(a))
		for _, v := range a {
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("non-string argv")
			}
			result = append(result, s)
		}
		return result, nil
	case plan.Array:
		result := make([]string, 0, len(a))
		for _, v := range a {
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("non-string argv")
			}
			result = append(result, s)
		}
		return result, nil
	}
	return nil, fmt.Errorf("missing argv")
}
func (g parityResolver) resolve(key observe.Key, spec observe.Spec) (confine.Invocation, error) {
	inv := g.subject
	inv.Directory = spec.HomePath
	if key["computation"] != nil {
		inv = g.computation
		argv, err := parityStrings(key["computation"])
		if err != nil {
			return inv, err
		}
		if len(argv) == 0 {
			return inv, fmt.Errorf("empty computation")
		}
		inv.Executable = argv[0]
		if !filepath.IsAbs(inv.Executable) {
			inv.Executable = filepath.Join(g.plan.SubjectDirectory, inv.Executable)
		}
		inv.Words = append([]string(nil), argv[1:]...)
		seed, ok := g.plan.Checks[0].Subject["seed"].(string)
		if !ok {
			return inv, fmt.Errorf("missing seed")
		}
		seedPath := filepath.Join(g.plan.SubjectDirectory, seed)
		for i, arg := range inv.Words {
			arg = strings.ReplaceAll(arg, "{SEED}", seedPath)
			for name, path := range spec.CapturePaths {
				arg = strings.ReplaceAll(arg, "{CAPTURE:"+name+"}", path)
			}
			inv.Words[i] = arg
		}
		inv.Paths.Declared = []string{inv.Executable}
		// Permit only this computation's declared files and pristine seed files.
		for _, ch := range g.plan.Checks {
			if ch.ID != spec.CheckID {
				continue
			}
			for _, comp := range decide.Computations(ch) {
				if parityJSON(comp["argv"]) != parityJSON(key["computation"]) {
					continue
				}
				if names, ok := comp["files"].(plan.Object); ok {
					for name := range names {
						inv.Paths.Declared = append(inv.Paths.Declared, filepath.Join(g.plan.SubjectDirectory, name))
					}
				}
			}
		}
		for _, entry := range g.plan.Checks[0].Seed {
			if !entry.Directory {
				inv.Paths.Seed = append(inv.Paths.Seed, filepath.Join(seedPath, entry.Path))
			}
		}
		// Captures are copied by collect into scratch and already readable there.
		slices.Sort(inv.Paths.Declared)
		inv.Paths.Declared = slices.Compact(inv.Paths.Declared)
		return inv, nil
	}
	words, err := parityStrings(key["words"])
	if err != nil {
		return inv, err
	}
	offline, err := parityStrings(key["offline_args"])
	if err != nil {
		return inv, err
	}
	inv.Words = append(words, offline...)
	names, err := parityStrings(key["env"])
	if err != nil {
		return inv, err
	}
	inv.Env, err = parityDeclarations(g.plan.Checks[0].Subject, words, names)
	if err != nil {
		return inv, err
	}

	return inv, nil
}
func parityContext(t *testing.T, p plan.Plan, key observe.Key) plan.Check {
	t.Helper()
	for _, ch := range p.Checks {
		for _, k := range ch.Keys {
			if parityJSON(k) == parityJSON(key) {
				// Probe preimages need not carry the command budget (for example
				// the planted leak probe). Replay still needs the subject's limit.
				if ch.Preimage["budget_seconds"] == nil && key["home"] == "planted" {
					pre := make(plan.Object, len(ch.Preimage)+1)
					for name, value := range ch.Preimage {
						pre[name] = value
					}
					commands, ok := ch.Subject["commands"].(plan.Array)
					if !ok {
						t.Fatal("missing subject commands")
					}
					for _, raw := range commands {
						command, ok := raw.(plan.Object)
						if ok && parityJSON(command["words"]) == parityJSON(key["words"]) {
							pre["budget_seconds"] = command["budget_seconds"]
							break
						}
					}
					ch.Preimage = pre
				}
				return ch
			}
		}
	}
	if key["home"] == "empty" {
		for _, ch := range p.Checks {
			if ch.Preimage["probe"] == "discovery" {
				return ch
			}
		}
	}
	t.Fatal("recorded key has no planned context: ", parityJSON(key))
	return plan.Check{}
}

// Convert only key containers to the planner's JSON types. Record facts retain
// json.Number so comparisons never pass through floating point.
func parityPlanKey(key observe.Key) plan.Object {
	out := plan.Object{}
	for name, value := range key {
		if array, ok := value.([]any); ok {
			out[name] = plan.Array(array)
		} else {
			out[name] = value
		}
	}
	return out
}
func parityDeclarations(s subject.File, words, names []string) ([]string, error) {
	var command []string
	commands, ok := s["commands"].(plan.Array)
	if !ok {
		return nil, fmt.Errorf("invalid command declarations")
	}
	for _, v := range commands {
		o, ok := v.(plan.Object)
		if !ok {
			continue
		}
		w, err := parityStrings(o["words"])
		if err != nil {
			return nil, err
		}
		if len(w) >= len(command) && len(w) <= len(words) && slices.Equal(w, words[:len(w)]) {
			command = w
		}
	}
	values := map[string]string{}
	settings, ok := s["offline"].(plan.Array)
	if !ok {
		return nil, fmt.Errorf("invalid offline declarations")
	}
	for _, v := range settings {
		o, ok := v.(plan.Object)
		if !ok {
			continue
		}
		applies, ok := o["applies_to"].(plan.Array)
		if !ok {
			return nil, fmt.Errorf("invalid offline applicability")
		}
		for _, a := range applies {
			w, err := parityStrings(a)
			if err != nil {
				return nil, err
			}
			if !slices.Equal(w, command) {
				continue
			}
			env, ok := o["env"].(plan.Object)
			if !ok {
				return nil, fmt.Errorf("invalid offline environment")
			}
			for name, v := range env {
				value, ok := v.(string)
				if !ok {
					return nil, fmt.Errorf("non-string environment")
				}
				values[name] = value
			}
			break
		}
	}
	result := make([]string, 0, len(names))
	for _, name := range names {
		value, ok := values[name]
		if !ok {
			return nil, fmt.Errorf("missing environment value %s", name)
		}
		result = append(result, name+"="+value)
	}
	return result, nil
}

func TestParityResolver(t *testing.T) {
	// QT5, QS7, QA4: argv comes from the key; environment values and computation files come from the subject and plan.
	root := t.TempDir()
	s := subject.File{
		"seed":     "seed",
		"commands": plan.Array{plan.Object{"words": plan.Array{}}, plan.Object{"words": plan.Array{"list"}}},
		"offline": plan.Array{
			plan.Object{"applies_to": plan.Array{plan.Array{"list"}}, "env": plan.Object{"MODE": "recorded_value"}},
			plan.Object{"applies_to": plan.Array{plan.Array{"other"}}, "env": plan.Object{"MODE": "wrong"}},
		},
	}
	comp := plan.Object{"argv": plan.Array{"computations/count.sh", "{SEED}/data.json", "{CAPTURE:first}"}, "files": plan.Object{"computations/count.sh": "digest", "declared.txt": "digest"}}
	ch := plan.Check{ID: "check", Subject: s, Seed: []plan.Entry{{Path: "data.json"}}, Preimage: plan.Object{"expected": plan.Object{"computation": comp}}}
	g := parityResolver{plan: plan.Plan{SubjectDirectory: root, Checks: []plan.Check{ch}}, computation: confine.Invocation{Computation: true}}
	key := observe.Key{"words": []any{"list", "--json"}, "offline_args": []any{"--recorded"}, "env": []any{"MODE"}}
	inv, err := g.resolve(key, observe.Spec{HomePath: root})
	if err != nil || !slices.Equal(inv.Words, []string{"list", "--json", "--recorded"}) || !slices.Equal(inv.Env, []string{"MODE=recorded_value"}) || inv.Directory != root {
		t.Fatalf("subject resolution %+v %v", inv, err)
	}
	key["env"] = []any{"ABSENT"}
	if _, err := g.resolve(key, observe.Spec{}); err == nil || err.Error() != "missing environment value ABSENT" {
		t.Fatal(err)
	}
	key = observe.Key{"computation": comp["argv"]}
	inv, err = g.resolve(key, observe.Spec{CheckID: "check", CapturePaths: map[string]string{"first": filepath.Join(root, "capture")}})
	if err != nil || !inv.Computation || inv.Executable != filepath.Join(root, "computations/count.sh") || !slices.Equal(inv.Words, []string{filepath.Join(root, "seed/data.json"), filepath.Join(root, "capture")}) || !slices.Equal(inv.Paths.Declared, []string{filepath.Join(root, "computations/count.sh"), filepath.Join(root, "declared.txt")}) || !slices.Equal(inv.Paths.Seed, []string{filepath.Join(root, "seed/data.json")}) {
		t.Fatalf("computation resolution %+v %v", inv, err)
	}
	for _, value := range []any{nil, []any{1}, plan.Array{1}} {
		if _, err := parityStrings(value); err == nil {
			t.Fatal("invalid argv accepted")
		}
	}
}

func TestParityPlantedBudget(t *testing.T) {
	// QT5: replay uses the subject command's budget for the planted key.
	p := parityLoadPlan(t, "../..", "leak-file")
	key := observe.Key{"words": []any{"account"}, "offline_args": []any{"--offline"}, "env": []any{}, "home": "planted", "runbook": nil, "step": nil, "computation": nil}
	ch := parityContext(t, p, key)
	if ch.Preimage["budget_seconds"] != strictjson.Number("30") {
		t.Fatalf("planted budget = %v, want 30", ch.Preimage["budget_seconds"])
	}
}
func TestParityPositiveEnvironment(t *testing.T) {
	// QH12: the direct control uses the complete built table, including canonical home paths.
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(home, alias); err != nil {
		t.Fatal(err)
	}
	declarations := []string{"SYNTHETIC_MODE=offline"}
	for _, path := range []string{home, alias} {
		got, err := parityPositiveEnvironment(path, 501, declarations)
		if err != nil {
			t.Fatal(err)
		}
		want, err := confine.Environment(path, 501, declarations)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("environment mismatch: got %v want %v", parityMaskedEnvironment(got), parityMaskedEnvironment(want))
		}
	}
}
func parityPositiveEnvironment(home string, uid int, declarations []string) ([]string, error) {
	env, err := confine.Environment(home, uid, declarations)
	if err != nil {
		return nil, err
	}
	physical, err := filepath.EvalSymlinks(home)
	if err != nil {
		return nil, err
	}
	expected, err := confine.Environment(physical, uid, declarations)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(env, expected) {
		return nil, fmt.Errorf("positive control environment mismatch: actual=%v expected=%v", parityMaskedEnvironment(env), parityMaskedEnvironment(expected))
	}
	return env, nil
}
func parityMaskedEnvironment(env []string) []string {
	result := make([]string, len(env))
	for i, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		result[i] = name + "=<masked>"
	}
	return result
}
