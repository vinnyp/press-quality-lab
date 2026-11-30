package confine

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type proofSource struct {
	controls             observe.Controls
	subject, computation int
}

func (s *proofSource) Controls() (observe.Controls, error) { return s.controls, nil }
func (s *proofSource) Observe(k observe.Key, _ observe.Spec) (observe.Run, error) {
	if k["computation"] != nil {
		s.computation++
	} else {
		s.subject++
	}
	return observe.Run{Markers: observe.Markers{Confinement: true}}, nil
}

func TestProofBothVariantsBeforeChecks(t *testing.T) {
	// QH2, QO1: either variant's exit 65 suppresses all required checks.
	for _, reject := range []int{-1, 0, 1} {
		t.Run(map[int]string{-1: "Applied", 0: "SubjectExit65", 1: "ComputationExit65"}[reject], func(t *testing.T) {
			starts := []bool{}
			base := Invocation{Paths: Paths{Values: map[string]string{"HOME": "original", "PLANTED": "original"}, PlantedDirs: []string{"planted"}, Declared: []string{"declared"}, Seed: []string{"seed"}}}
			comp := base
			comp.Computation = true
			runs, err := probeVariants(base, comp, "/controls/home", "/controls/absent", func(inv Invocation) (observe.Run, error) {
				index := len(starts)
				starts = append(starts, inv.Computation)
				if !inv.Fast || inv.Control || inv.Directory != "/controls/home" || inv.Paths.Values["HOME"] != "/controls/home" || inv.Paths.Values["PLANTED"] != "/controls/absent" || len(inv.Paths.PlantedDirs)+len(inv.Paths.Declared)+len(inv.Paths.Seed) != 0 || len(inv.Words)+len(inv.Env) != 0 {
					t.Fatalf("probe %+v", inv)
				}
				if index == reject {
					return observe.Run{End: observe.End{Code: 65}}, nil
				}
				return observe.Run{Markers: observe.Markers{Confinement: true}}, nil
			})
			if err != nil || len(starts) != 2 || starts[0] || !starts[1] {
				t.Fatalf("starts %v error %v", starts, err)
			}
			if base.Paths.Values["HOME"] != "original" {
				t.Fatal("probe mutated base")
			}
			c := applyVariantProbes(observe.Controls{PrivateCopyUnchanged: true, SelfTestPassed: true}, runs)
			if reject >= 0 {
				result := c.SubjectVariant
				if reject == 1 {
					result = c.ComputationVariant
				}
				if result.Applied || result.SandboxExecExit == nil || *result.SandboxExecExit != 65 || c.ConfinementApplied {
					t.Fatalf("lost rejection %+v", c)
				}
			}
			source := &proofSource{controls: c}
			// Include an invocation-free required check as well as subject and computation keys.
			p := plan.Plan{Checks: []plan.Check{
				{Subject: plan.Object{"commands": plan.Array{}, "runbooks": plan.Array{}}, Preimage: plan.Object{"probe": "byte_bound"}, Keys: []plan.Object{{"computation": nil, "words": plan.Array{}}}},
				{Preimage: plan.Object{"probe": "byte_bound"}, Keys: []plan.Object{{"computation": plan.Array{"/usr/bin/true"}, "home": "scratch"}}},
				{Preimage: plan.Object{"probe": "byte_bound"}},
			}}
			if reject >= 0 {
				checks, e := collect.Collect(p, source, collect.Options{RunDirectory: t.TempDir()})
				if e != nil || len(checks) != 3 || source.subject != 0 || source.computation != 0 {
					t.Fatalf("checks %v err %v calls %d/%d", checks, e, source.subject, source.computation)
				}
				for _, check := range checks {
					if check.Result != (decide.Result{Level: 1, Outcome: decide.NotObserved, Reason: decide.NetworkUnverifiable}) {
						t.Fatalf("result %+v", check.Result)
					}
				}
			} else if !controlsPermitObservation(c) {
				t.Fatal("positive proof refused")
			}
		})
	}
}

func TestProofUnnamedReleaseObserves(t *testing.T) {
	// QH2: the release never decides whether a proven source can observe.
	c := observe.Controls{ConfinementApplied: true, SelfTestPassed: true, PrivateCopyUnchanged: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}}
	fake := &proofSource{controls: c}
	built := 0
	source, err := NewSource(grade.Planned{}, grade.Host{OperatingSystem: "darwin", ProductVersion: "27.4"}, nil, "", func(grade.Planned, grade.Host, *throwaway.Workspace, string) (observe.Source, error) {
		built++
		return fake, nil
	})
	if err != nil || built != 1 {
		t.Fatalf("builder %d error %v", built, err)
	}
	got, err := source.Controls()
	if err != nil || !controlsPermitObservation(got) {
		t.Fatalf("controls %+v error %v", got, err)
	}
	if _, err := source.Observe(observe.Key{}, observe.Spec{}); err != nil || fake.subject != 1 {
		t.Fatalf("observe %d error %v", fake.subject, err)
	}
}

func TestProofUnsupportedArchitecture(t *testing.T) {
	// QH9, QO1: architecture failure alone refuses even a check with no invocation.
	c := observe.Controls{ConfinementApplied: true, SelfTestPassed: true, PrivateCopyUnchanged: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}}
	if !controlsPermitObservation(c) {
		t.Fatal("positive control refused")
	}
	c, err := ApplySelfTestError(c, SelfTestArchitecture("amd64"))
	if err != nil || c.SelfTestPassed || controlsPermitObservation(c) {
		t.Fatalf("unsupported %+v error %v", c, err)
	}
	source := &proofSource{controls: c}
	checks, err := collect.Collect(plan.Plan{Checks: []plan.Check{{Preimage: plan.Object{"probe": "byte_bound"}}}}, source, collect.Options{RunDirectory: t.TempDir()})
	if err != nil || len(checks) != 1 || source.subject != 0 || source.computation != 0 {
		t.Fatalf("checks %v error %v source %+v", checks, err, source)
	}
	if checks[0].Result != (decide.Result{Level: 1, Outcome: decide.NotObserved, Reason: decide.NetworkUnverifiable}) {
		t.Fatal(checks[0].Result)
	}
}
