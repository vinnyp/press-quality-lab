package main

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// Resolver consumes only planning's resolved paths, never subject-file links.
type offlineResolver struct {
	Planned              grade.Planned
	Subject, Computation offlineInvocation
}

func offlineResolverFault(cause string) error {
	return &grade.Error{Code: 70, Rule: "QA4", Cause: cause}
}
func offlineKeyStrings(v any) ([]string, error) {
	var a []any
	switch x := v.(type) {
	case plan.Array:
		a = []any(x)
	case []any:
		a = x
	default:
		return nil, offlineResolverFault("missing argument array")
	}
	out := make([]string, len(a))
	for i, v := range a {
		s, ok := v.(string)
		if !ok {
			return nil, offlineResolverFault("non-string argument")
		}
		out[i] = s
	}
	return out, nil
}

func (r offlineResolver) Resolve(key observe.Key, spec observe.Spec) (result offlineInvocation, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			if message, ok := failure.(string); ok && message == "QA4: missing capture path" {
				err = offlineResolverFault(message)
			} else {
				panic(failure)
			}
		}
	}()
	inv := r.Subject
	inv.Directory = spec.HomePath
	inv.Words = nil
	inv.Env = nil
	inv.Stdin = ""
	if _, refusal := key["refusal"]; refusal {
		return r.resolveRefusal(key, inv)
	}
	if key["computation"] == nil {
		words, err := offlineKeyStrings(key["words"])
		if err != nil {
			return inv, err
		}
		args, err := offlineKeyStrings(key["offline_args"])
		if err != nil {
			return inv, err
		}
		names, err := offlineKeyStrings(key["env"])
		if err != nil {
			return inv, err
		}
		inv.Words = append(words, args...)
		if digest, present := key["stdin"]; present {
			input := plan.StandardInput(r.Planned.Subject, plan.Array(offlineToAny(words)))
			if input == "" || digest != fmt.Sprintf("%x", sha256.Sum256([]byte(input))) {
				return inv, offlineResolverFault("standard input digest mismatch")
			}
			inv.Stdin = input
		}
		_, values, _ := plan.Offline(r.Planned.Subject, plan.Array(offlineToAny(words)))
		slices.Sort(names)
		for _, name := range names {
			value, ok := values[name].(string)
			if !ok {
				return inv, offlineResolverFault("missing environment value " + name)
			}
			inv.Env = append(inv.Env, name+"="+value)
		}
		return inv, nil
	}
	inv = r.Computation
	inv.Stdin = ""
	inv.Computation = true
	inv.Directory = spec.HomePath
	inv.Env = nil
	argv, err := offlineKeyStrings(key["computation"])
	if err != nil {
		return inv, err
	}
	if len(argv) == 0 {
		return inv, offlineResolverFault("empty computation")
	}
	inv.Executable = argv[0]
	if !filepath.IsAbs(inv.Executable) {
		executable, ok := r.Planned.Executables[inv.Executable]
		if !ok {
			return inv, offlineResolverFault("missing planned executable")
		}
		inv.Executable = executable.Path
	} else if inv.Executable = filepath.Clean(inv.Executable); !offlineSystemExecutable(inv.Executable) {
		return inv, offlineResolverFault("system executable outside allowed directories")
	}
	argv = decide.Substitute(argv, r.Planned.SeedDirectory, r.Planned.Plan.SubjectDirectory, spec.CapturePaths)
	inv.Words = argv[1:]
	found := false
	for _, ch := range r.Planned.Plan.Checks {
		if ch.ID != spec.CheckID {
			continue
		}
		for _, comp := range decide.Computations(ch) {
			if !offlinePlanEqual(comp["argv"], key["computation"]) {
				continue
			}
			found = true
			files, ok := comp["files"].(plan.Object)
			if !ok {
				return inv, offlineResolverFault("missing planned computation files")
			}
			for name := range files {
				_, ok := r.Planned.DeclaredFiles[name]
				if !ok {
					return inv, offlineResolverFault("missing planned declared file")
				}
			}
		}
	}
	if !found {
		return inv, offlineResolverFault("missing planned computation")
	}
	return inv, nil
}
func offlineToAny(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}
func offlinePlanEqual(a, b any) bool {
	x, e := offlineKeyStrings(a)
	y, f := offlineKeyStrings(b)
	return e == nil && f == nil && slices.Equal(x, y)
}

// resolveRefusal takes values from the declaration, never from a key or caller's
// environment. The digests bind every role to that exact declaration.
func (r offlineResolver) resolveRefusal(key observe.Key, inv offlineInvocation) (offlineInvocation, error) {
	refusal, ok := key["refusal"].(plan.Object)
	if !ok {
		return inv, offlineResolverFault("invalid refusal key")
	}
	command, err := offlineKeyStrings(refusal["command"])
	if err != nil {
		return inv, err
	}
	declaration := plan.DeclaredCommand(r.Planned.Subject, plan.Array(offlineToAny(command)))
	if declaration == nil || !offlinePlanEqual(declaration["words"], refusal["command"]) {
		return inv, offlineResolverFault("missing refusal command")
	}
	settings, ok := declaration["refusal"].(plan.Object)
	if !ok {
		return inv, offlineResolverFault("missing refusal declaration")
	}
	values := plan.Object{}
	if raw, present := settings["env"]; present {
		var valid bool
		values, valid = raw.(plan.Object)
		if !valid {
			return inv, offlineResolverFault("invalid refusal environment")
		}
	}
	digests, ok := refusal["env"].(plan.Object)
	if !ok || len(digests) != len(values) {
		return inv, offlineResolverFault("refusal environment mismatch")
	}
	names := make([]string, 0, len(values))
	for name, raw := range values {
		value, ok := raw.(string)
		if !ok || digests[name] != fmt.Sprintf("%x", sha256.Sum256([]byte(value))) {
			return inv, offlineResolverFault("refusal environment mismatch")
		}
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		value, ok := values[name].(string)
		if !ok {
			return inv, offlineResolverFault("invalid refusal environment")
		}
		inv.Env = append(inv.Env, name+"="+value)
	}
	words, err := offlineKeyStrings(key["words"])
	if err != nil {
		return inv, err
	}
	inv.Words = words
	return inv, nil
}
