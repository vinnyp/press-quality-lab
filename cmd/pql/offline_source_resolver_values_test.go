package main

import (
	"errors"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestOfflineSourceResolverValues(t *testing.T) {
	s, key, spec := offlineTestSource(t, "exit 0", "declared input")
	s.resolver.Planned.Subject["offline"] = plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"run"}}, "stdin": "declared input", "env": plan.Object{"Z": "last", "A": "first"}}}
	key["env"] = plan.Array{"Z", "A"}
	key["offline_args"] = plan.Array{"--offline"}
	b, err := s.resolver.Resolve(key, spec)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b.Words, []string{"run", "--offline"}) || !reflect.DeepEqual(b.Env, []string{"A=first", "Z=last"}) || b.Stdin != "declared input" || b.Directory != spec.HomePath {
		t.Fatalf("resolved invocation: %+v", b)
	}
	// A missing stdin key must not feed the declaration (help uses this route).
	delete(key, "stdin")
	b, err = s.resolver.Resolve(key, observe.Spec{})
	if err != nil || b.Stdin != "" {
		t.Fatalf("absent stdin: %q %v", b.Stdin, err)
	}
}

func TestOfflineSourceComputationResolverValues(t *testing.T) {
	s, _, spec := offlineTestSource(t, "exit 0", "")
	argv := plan.Array{"/bin/cat", "{SUBJECT_DIR}/declared", "{SEED}/seed", "{CAPTURE:step}"}
	s.resolver.Planned.Plan.SubjectDirectory = "/synthetic/subject"
	s.resolver.Planned.SeedDirectory = "/synthetic/seed"
	s.resolver.Planned.DeclaredFiles = map[string]string{"declared": "/synthetic/subject/declared"}
	s.resolver.Planned.Plan.Checks = []plan.Check{{ID: "c", Preimage: plan.Object{"expected": plan.Object{"computation": plan.Object{"argv": argv, "files": plan.Object{"declared": "digest"}}}}}}
	spec.CheckID = "c"
	spec.CapturePaths = map[string]string{"step": "/synthetic/capture"}
	key := observe.Key{"computation": argv}
	b, err := s.resolver.Resolve(key, spec)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b.Words, []string{"/synthetic/subject/declared", "/synthetic/seed/seed", "/synthetic/capture"}) || len(b.Env) != 0 || b.Stdin != "" || b.Executable != "/bin/cat" || !b.Computation || b.Directory != spec.HomePath {
		t.Fatalf("computation resolution: %+v", b)
	}
	spec.CapturePaths = nil
	_, err = s.resolver.Resolve(key, spec)
	var fault *grade.Error
	if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QA4" || fault.Cause != "QA4: missing capture path" {
		t.Fatalf("missing capture: %v", err)
	}
}
