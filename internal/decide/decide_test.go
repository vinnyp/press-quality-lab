package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func corpusPlan(t *testing.T, name string) plan.Plan {
	t.Helper()
	root := "../../" + kitpath.Active
	b, err := os.ReadFile(filepath.Join(root, "cases", name, "subject.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, parseErr := subject.Parse(b)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	in := plan.Input{Subject: s, Scopes: []rulebook.Scope{rulebook.ConformanceScope}, Files: map[string][]byte{}}
	// The corpus subject names computation files; their contents affect ids only.
	err = filepath.WalkDir(filepath.Join(root, "subjects", "known-good", "computations"), func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			b, e := os.ReadFile(p)
			if e != nil {
				return e
			}
			in.Files["computations/"+d.Name()] = b
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func passing() observe.Controls {
	return observe.Controls{ConfinementApplied: true, SelfTestPassed: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, PrivateCopyUnchanged: true}
}
func first(t *testing.T, p plan.Plan, match func(plan.Check) bool) plan.Check {
	t.Helper()
	for _, ch := range p.Checks {
		if match(ch) {
			return ch
		}
	}
	t.Fatal("no matching planned check")
	return plan.Check{}
}
func TestTriggers(t *testing.T) {
	// QD4: generated checks only.
	// QA7: an earlier runbook step.
	// QH8: any private copy can change.
	// QO6: expected computation, precondition or capture.
	// QO2: invocation-level rules only for a check with invocations.
	// QA9: own rule is always reached when earlier levels pass.
	p := corpusPlan(t, "case-004")
	generated := first(t, p, func(c plan.Check) bool { return c.Preimage["probe"] != nil })
	authored := first(t, p, func(c plan.Check) bool { return c.Preimage["probe"] == nil })
	for _, row := range []struct {
		name string
		n    int
		yes  plan.Check
		no   *plan.Check
		rule string
	}{
		{"Generated", 3, generated, &authored, "QD4"},
	} {
		t.Run(row.name, func(t *testing.T) {
			assertPlanFault(t, row.rule, func() { levels[row.n-1](row.yes, passing(), Evidence{}) })
			if row.no != nil {
				if r := levels[row.n-1](*row.no, passing(), Evidence{}); r != (Result{}) {
					t.Fatalf("negative: %+v", r)
				}
			}
		})
	}
}
func TestPassingHost(t *testing.T) {
	// QO1: a passing host does not itself decide a check.
	c := passing()
	c.ConfinementApplied = false
	for _, ch := range corpusPlan(t, "case-004").Checks {
		if r := level1(ch, c, Evidence{}); r != (Result{}) {
			t.Fatal(r)
		}
	}
}
func TestGradeWide(t *testing.T) {
	// QO1: the grade-wide conditions, including E-15's no-run check.
	// QH2: both variant facts are required independently.
	// QH9: failed self-test decides all 44 case-004 checks.
	p := corpusPlan(t, "case-004")
	if len(p.Checks) != 44 {
		t.Fatalf("checks %d", len(p.Checks))
	}
	p.Checks = append(p.Checks, plan.Check{Preimage: plan.Object{"probe": "byte_bound", "words": nil}, Required: plan.Object{}})
	for _, name := range []string{"SelfTest", "SubjectVariant", "ComputationVariant"} {
		t.Run(name, func(t *testing.T) {
			c := passing()
			switch name {
			case "Confinement":
				c.ConfinementApplied = false
			case "SelfTest":
				c.SelfTestPassed = false
			case "SubjectVariant":
				c.SubjectVariant.Applied = false
			case "ComputationVariant":
				c.ComputationVariant.Applied = false
			}
			for _, ch := range p.Checks {
				r := level1(ch, c, Evidence{})
				if r != (Result{Outcome: "not_observed", Reason: "network_unverifiable", Level: 1}) {
					t.Errorf("%s: %+v", ch.ID, r)
					continue
				}
				if r := Resolve(ch, c, Evidence{}); r != (Result{Outcome: "not_observed", Reason: "network_unverifiable", Level: 1}) {
					t.Errorf("%s: %+v", ch.ID, r)
				}
			}
		})
	}
}
func TestInvocationConfinement(t *testing.T) {
	// QO1, QH6, E-28: any end before the marker applies only to a subject run that happened.
	ch := corpusPlan(t, "case-004").Checks[0]
	for _, row := range []struct {
		name        string
		run         observe.Run
		computation any
		want        bool
	}{
		{"ExitWithoutMarker", observe.Run{}, nil, true},
		{"KilledBeforeMarker", observe.Run{End: observe.End{Signal: 9}}, nil, true},
		{"MarkedExit", observe.Run{Markers: observe.Markers{Confinement: true}}, nil, false},
		{"MarkedKill", observe.Run{Markers: observe.Markers{Confinement: true}, End: observe.End{Signal: 9, EngineKilled: true}}, nil, false},
		{"OtherSignal", observe.Run{End: observe.End{Signal: 11, EngineKilled: true}}, nil, true},
		{"Computation", observe.Run{}, plan.Array{"/bin/echo"}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			e := Evidence{Invocations: []observe.Invocation{{Key: observe.Key{"computation": row.computation}, Run: row.run}}}
			r := level1(ch, passing(), e)
			if row.want {
				if r != (Result{Outcome: "not_observed", Reason: "network_unverifiable", Level: 1}) {
					t.Fatalf("%+v", r)
				}
			} else if r != (Result{}) {
				t.Fatalf("%+v", r)
			}
		})
	}
	if r := level1(ch, passing(), Evidence{}); r != (Result{}) {
		t.Fatalf("absent run %+v", r)
	}
}

func TestOwnRuleNames(t *testing.T) {
	// QD2: discovery's own rule faults when discovery evidence is absent.
	kinds := map[any]bool{nil: true, "discovery": true, "bare": true, "byte_bound": true, "exit_codes": true, "store_unchanged": true, "planted_secret": true, "unknown_flag": true, "flag_named": true, "long_argument": true}
	seen := map[any]bool{}
	for _, ch := range corpusPlan(t, "case-004").Checks {
		probe := ch.Preimage["probe"]
		seen[probe] = true
		if !kinds[probe] {
			t.Fatalf("unexpected probe kind %v", probe)
		}
		if probe != "discovery" {
			continue
		}
		assertPlanFault(t, "QD2", func() { level8(ch, passing(), Evidence{}) })
	}
	if len(seen) != len(kinds) {
		t.Fatalf("covered %d kinds want %d", len(seen), len(kinds))
	}
}

func TestInvocationTriggers(t *testing.T) {
	// QO7, QO2, QP15: discovery and shared probes require their run facts.
	for _, ch := range corpusPlan(t, "case-004").Checks {
		if ch.Preimage["probe"] == "discovery" {
			assertPlanFault(t, "QO7", func() { level7(ch, passing(), Evidence{}) })
		} else if argumentProbe(ch) {
			assertPlanFault(t, "QP15", func() { level7(ch, passing(), Evidence{}) })
		} else if r := level7(ch, passing(), Evidence{}); r != (Result{}) {
			t.Fatal(r)
		}
	}
}
func TestUnknownTriggers(t *testing.T) {
	// QA2, QO2: absent computation or invocation context is an engine fault.
	mustFault(t, func() { level6(plan.Check{}, passing(), Evidence{}) })
	assertPlanFault(t, "QO2", func() { level7(plan.Check{}, passing(), Evidence{}) })
}

func assertPlanFault(t *testing.T, rule string, fn func()) {
	t.Helper()
	defer func() {
		f, ok := recover().(*plan.Fault)
		if !ok || f.Rule != rule {
			t.Fatalf("want plan fault %s, got %#v", rule, f)
		}
	}()
	fn()
}

func TestDiscoveryInvariantFault(t *testing.T) {
	// QD2: only a caller supplying walk facts may resolve discovery.
	assertPlanFault(t, "QD2", func() { discoveryLevel8(plan.Check{}, nil) })
}
