package confine

import (
	"path/filepath"
	"slices"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// Resolver consumes only planning's resolved paths, never subject-file links.
type Resolver struct {
	Planned              grade.Planned
	Subject, Computation Invocation
}

func resolverFault(cause string) error { return &grade.Error{Code: 70, Rule: "QA4", Cause: cause} }
func keyStrings(v any) ([]string, error) {
	var a []any
	switch x := v.(type) {
	case plan.Array:
		a = []any(x)
	case []any:
		a = x
	default:
		return nil, resolverFault("missing argument array")
	}
	out := make([]string, len(a))
	for i, v := range a {
		s, ok := v.(string)
		if !ok {
			return nil, resolverFault("non-string argument")
		}
		out[i] = s
	}
	return out, nil
}

func (r Resolver) Resolve(key observe.Key, spec observe.Spec) (Invocation, error) {
	inv := r.Subject
	inv.Directory = spec.HomePath
	inv.Words = nil
	inv.Env = nil
	if key["computation"] == nil {
		words, err := keyStrings(key["words"])
		if err != nil {
			return inv, err
		}
		args, err := keyStrings(key["offline_args"])
		if err != nil {
			return inv, err
		}
		names, err := keyStrings(key["env"])
		if err != nil {
			return inv, err
		}
		inv.Words = append(words, args...)
		_, values, _ := plan.Offline(r.Planned.Subject, plan.Array(toAny(words)))
		slices.Sort(names)
		for _, name := range names {
			value, ok := values[name].(string)
			if !ok {
				return inv, resolverFault("missing environment value " + name)
			}
			inv.Env = append(inv.Env, name+"="+value)
		}
		return inv, nil
	}
	inv = r.Computation
	inv.Computation = true
	inv.Directory = spec.HomePath
	inv.Env = nil
	argv, err := keyStrings(key["computation"])
	if err != nil {
		return inv, err
	}
	if len(argv) == 0 {
		return inv, resolverFault("empty computation")
	}
	inv.Executable = argv[0]
	if !filepath.IsAbs(inv.Executable) {
		executable, ok := r.Planned.Executables[inv.Executable]
		if !ok {
			return inv, resolverFault("missing planned executable")
		}
		inv.Executable = executable.Path
	} else if inv.Executable = filepath.Clean(inv.Executable); !systemExecutable(inv.Executable) {
		return inv, resolverFault("system executable outside allowed directories")
	}
	argv = decide.Substitute(argv, r.Planned.SeedDirectory, r.Planned.Plan.SubjectDirectory, spec.CapturePaths)
	inv.Words = argv[1:]
	inv.Paths.Declared = nil
	inv.Paths.Seed = nil
	found := false
	for _, ch := range r.Planned.Plan.Checks {
		if ch.ID != spec.CheckID {
			continue
		}
		for _, comp := range decide.Computations(ch) {
			if !planEqual(comp["argv"], key["computation"]) {
				continue
			}
			found = true
			files, ok := comp["files"].(plan.Object)
			if !ok {
				return inv, resolverFault("missing planned computation files")
			}
			for name := range files {
				value, ok := r.Planned.DeclaredFiles[name]
				if !ok {
					return inv, resolverFault("missing planned declared file")
				}
				inv.Paths.Declared = append(inv.Paths.Declared, value)
			}
		}
	}
	if !found {
		return inv, resolverFault("missing planned computation")
	}
	for _, entry := range seedEntries(r.Planned) {
		if !entry.Directory {
			inv.Paths.Seed = append(inv.Paths.Seed, filepath.Join(r.Planned.SeedDirectory, entry.Path))
		}
	}
	slices.Sort(inv.Paths.Declared)
	inv.Paths.Declared = slices.Compact(inv.Paths.Declared)
	slices.Sort(inv.Paths.Seed)
	return inv, nil
}
func toAny(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}
func planEqual(a, b any) bool {
	x, e := keyStrings(a)
	y, f := keyStrings(b)
	return e == nil && f == nil && slices.Equal(x, y)
}
func seedEntries(p grade.Planned) []plan.Entry {
	if p.SeedDirectory == "" {
		return nil
	}
	if len(p.Plan.Checks) == 0 {
		return nil
	}
	return p.Plan.Checks[0].Seed
}
