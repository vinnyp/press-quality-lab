package confine

import (
	"testing"
	"time"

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
			base := Invocation{Control: true, Words: []string{"word"}, Env: []string{"KEY=value"}, Budget: time.Minute, Paths: Paths{Values: map[string]string{"HOME": "original", "PLANTED": "original"}, PlantedDirs: []string{"planted"}, Declared: []string{"declared"}, Seed: []string{"seed"}}}
			comp := base
			comp.Computation = true
			runs, err := probeVariants(base, comp, "/controls/home", "/controls/absent", func(inv Invocation) (observe.Run, error) {
				index := len(starts)
				starts = append(starts, inv.Computation)
				if inv.Budget != 10*time.Second || !inv.Fast || inv.Control || inv.Directory != "/controls/home" || inv.Paths.Values["HOME"] != "/controls/home" || inv.Paths.Values["PLANTED"] != "/controls/absent" || len(inv.Paths.PlantedDirs)+len(inv.Paths.Declared)+len(inv.Paths.Seed) != 0 || len(inv.Words)+len(inv.Env) != 0 {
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
			var wantExit *int
			if reject >= 0 {
				wantExit = intPointer(65)
			}
			if !sameExit(c.SandboxExecExit, wantExit) {
				t.Fatalf("combined exit %v want %v", c.SandboxExecExit, wantExit)
			}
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

func TestVariantProbeExitOrder(t *testing.T) {
	// QE12: profile rejection precedes nesting, then other unapplied exits.
	marked := observe.Run{Markers: observe.Markers{Confinement: true}}
	exit := func(code int) observe.Run { return observe.Run{End: observe.End{Code: code}} }
	killed := observe.Run{End: observe.End{Signal: 9}}
	for _, row := range []struct {
		name   string
		runs   [2]observe.Run
		want   *int
		copyOK bool
	}{
		{"Applied", [2]observe.Run{marked, marked}, nil, true},
		{"Subject65", [2]observe.Run{exit(65), marked}, intPointer(65), true},
		{"Computation65", [2]observe.Run{marked, exit(65)}, intPointer(65), true},
		{"Subject71", [2]observe.Run{exit(71), marked}, intPointer(71), true},
		{"Computation71", [2]observe.Run{marked, exit(71)}, intPointer(71), true},
		{"Subject71Computation65", [2]observe.Run{exit(71), exit(65)}, intPointer(65), true},
		{"KilledComputation65", [2]observe.Run{killed, exit(65)}, intPointer(65), true},
		{"Subject1Computation71", [2]observe.Run{exit(1), exit(71)}, intPointer(71), true},
		{"OtherSubject", [2]observe.Run{exit(1), exit(2)}, intPointer(1), true},
		{"OtherComputation", [2]observe.Run{marked, exit(2)}, intPointer(2), true},
		{"Killed", [2]observe.Run{killed, marked}, nil, true},
		{"ComputationCopyChanged", [2]observe.Run{marked, {CopyChanged: true}}, nil, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := applyVariantProbes(observe.Controls{PrivateCopyUnchanged: true, SandboxExecExit: intPointer(99)}, row.runs)
			if !sameExit(c.SandboxExecExit, row.want) || c.PrivateCopyUnchanged != row.copyOK || c.ConfinementApplied != (row.runs[0].Markers.Confinement && row.runs[1].Markers.Confinement) {
				t.Fatalf("controls %+v want exit %v copy %t", c, row.want, row.copyOK)
			}
			for i, variant := range []observe.VariantResult{c.SubjectVariant, c.ComputationVariant} {
				raw := row.runs[i]
				var want *int
				if !raw.CopyChanged && !raw.Markers.Confinement && raw.End.Signal == 0 {
					want = intPointer(raw.End.Code)
				}
				if variant.Applied != raw.Markers.Confinement || !sameExit(variant.SandboxExecExit, want) {
					t.Fatalf("variant %d: %+v", i, variant)
				}
			}
		})
	}
}

func sameExit(a, b *int) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func TestControlsVariantComposition(t *testing.T) {
	// QH2, QH8, QO1: the production composition starts both stripped variants
	// before the suite, retains both runs, and refuses on either failed proof.
	for _, row := range []struct {
		name         string
		reject, code int
		changed      bool
	}{
		{"Applied", -1, 0, false},
		{"Subject65", 0, 65, false},
		{"Subject71", 0, 71, false},
		{"Computation65", 1, 65, false},
		{"ComputationCopyChanged", 1, 0, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			base := Invocation{Control: true, Words: []string{"word"}, Env: []string{"KEY=value"}, Budget: time.Minute, Paths: Paths{Values: map[string]string{"HOME": "original", "PLANTED": "original"}, PlantedDirs: []string{"planted"}, Declared: []string{"declared"}, Seed: []string{"seed"}}}
			comp := base
			comp.Computation = true
			starts, suites := 0, 0
			c, runs, _, err := controlsFromVariants(observe.Controls{PrivateCopyUnchanged: true}, base, comp, "/controls/home", "/controls/absent", func(inv Invocation) (observe.Run, error) {
				i := starts
				starts++
				if suites != 0 || i > 1 || inv.Computation != (i == 1) {
					t.Fatalf("start %d computation %t suites %d", i, inv.Computation, suites)
				}
				if inv.Control || !inv.Fast || len(inv.Words)+len(inv.Env)+len(inv.Paths.PlantedDirs)+len(inv.Paths.Declared)+len(inv.Paths.Seed) != 0 || inv.Paths.Values["HOME"] != "/controls/home" || inv.Paths.Values["PLANTED"] != "/controls/absent" || inv.Directory != "/controls/home" || inv.Budget != 10*time.Second {
					t.Fatalf("probe %+v", inv)
				}
				r := observe.Run{Markers: observe.Markers{Confinement: true}, Stdout: []byte{byte('a' + i)}}
				if i == row.reject {
					r.Markers.Confinement = false
					r.End.Code = row.code
					r.CopyChanged = row.changed
				}
				return r, nil
			}, func() (ControlFacts, error) {
				if starts != 2 {
					t.Fatalf("suite before both starts: %d", starts)
				}
				suites++
				return ControlFacts{}, &ErrSelfTestUnsupported{Architecture: "synthetic"}
			}, nil)
			if starts != 2 || (err != nil) != row.changed || string(runs[0].Stdout) != "a" || string(runs[1].Stdout) != "b" {
				t.Fatalf("starts %d runs %+v err %v", starts, runs, err)
			}
			if row.reject < 0 {
				if suites != 1 || !c.ConfinementApplied {
					t.Fatalf("positive %+v suites %d", c, suites)
				}
			} else {
				if suites != 0 || c.ConfinementApplied || c.PrivateCopyUnchanged == row.changed {
					t.Fatalf("rejection %+v suites %d", c, suites)
				}
				// A passed self-test cannot override a rejected gate proof.
				c.SelfTestPassed = true
				s := &Source{controls: &c}
				if s.BeforeHome() == nil {
					t.Fatal("BeforeHome accepted rejected proof")
				}
				if _, err := s.Observe(nil, observe.Spec{}); err == nil {
					t.Fatal("Observe accepted rejected proof")
				}
			}
		})
	}
}
