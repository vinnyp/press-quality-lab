package main

// This temporary parity test intentionally imports confine. Delete this file
// with that package once the unconfined offline trial replaces confinement.
import (
	"errors"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestOfflineSourceResolverParity(t *testing.T) {
	s, key, spec := offlineTestSource(t, "exit 0", "declared input")
	s.resolver.Planned.Subject["offline"] = plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"run"}}, "stdin": "declared input", "env": plan.Object{"Z": "last", "A": "first"}}}
	key["env"] = plan.Array{"Z", "A"}
	key["offline_args"] = plan.Array{"--offline"}
	confined := confine.Resolver{Planned: s.resolver.Planned, Subject: confine.Invocation{Executable: s.resolver.Planned.Binary.Path}}
	a, err := confined.Resolve(key, spec)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.resolver.Resolve(key, spec)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.Words, b.Words) || !reflect.DeepEqual(a.Env, b.Env) || a.Stdin != b.Stdin || a.Directory != b.Directory {
		t.Fatalf("resolver differs: confined %+v offline %+v", a, b)
	}
	// A missing stdin key must not feed the declaration (help uses this route).
	delete(key, "stdin")
	a, err = confined.Resolve(key, observe.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	b, err = s.resolver.Resolve(key, observe.Spec{})
	if err != nil || a.Stdin != b.Stdin || b.Stdin != "" {
		t.Fatalf("absent stdin: %q %q %v", a.Stdin, b.Stdin, err)
	}
}

func TestOfflineSourceComputationResolverParity(t *testing.T) {
	s, _, spec := offlineTestSource(t, "exit 0", "")
	argv := plan.Array{"/bin/cat", "{SUBJECT_DIR}/declared", "{SEED}/seed", "{CAPTURE:step}"}
	s.resolver.Planned.Plan.SubjectDirectory = "/synthetic/subject"
	s.resolver.Planned.SeedDirectory = "/synthetic/seed"
	s.resolver.Planned.DeclaredFiles = map[string]string{"declared": "/synthetic/subject/declared"}
	s.resolver.Planned.Plan.Checks = []plan.Check{{ID: "c", Preimage: plan.Object{"expected": plan.Object{"computation": plan.Object{"argv": argv, "files": plan.Object{"declared": "digest"}}}}}}
	spec.CheckID = "c"
	spec.CapturePaths = map[string]string{"step": "/synthetic/capture"}
	key := observe.Key{"computation": argv}
	a, err := (confine.Resolver{Planned: s.resolver.Planned}).Resolve(key, spec)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.resolver.Resolve(key, spec)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.Words, b.Words) || !reflect.DeepEqual(a.Env, b.Env) || a.Stdin != b.Stdin || a.Executable != b.Executable {
		t.Fatalf("computation resolution differs: %+v %+v", a, b)
	}
	spec.CapturePaths = nil
	_, err = s.resolver.Resolve(key, spec)
	var fault *grade.Error
	if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QA4" || fault.Cause != "QA4: missing capture path" {
		t.Fatalf("missing capture: %v", err)
	}
}
