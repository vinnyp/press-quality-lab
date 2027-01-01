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
	root := "../../" + kitpath.Current
	b, err := os.ReadFile(filepath.Join(root, "cases", name, "subject.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, parseErr := subject.Parse(b)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	s["subject_file_version"] = "1.5"
	for _, v := range array(s["commands"]) {
		object(v)["changes_remote"] = false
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
	if len(in.Files) == 0 {
		t.Fatal("no computation fixtures")
	}
	p, err := plan.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Checks) == 0 {
		t.Fatal("no planned checks")
	}
	return p
}
func passing() observe.Controls {
	return observe.Controls{PrivateCopyUnchanged: true}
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
	p := corpusPlan(t, "case-069")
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
			assertPlanFault(t, row.rule, func() { levels[row.n-2](row.yes, passing(), Evidence{}) })
			if row.no != nil {
				if r := levels[row.n-2](*row.no, passing(), Evidence{}); r != (Result{}) {
					t.Fatalf("negative: %+v", r)
				}
			}
		})
	}
}

func TestOwnRuleNames(t *testing.T) {
	// QD2: discovery's own rule faults when discovery evidence is absent.
	kinds := map[any]bool{nil: true, "discovery": true, "bare": true, "byte_bound": true, "exit_codes": true, "store_unchanged": true, "planted_secret": true, "unknown_flag": true, "flag_named": true, "long_argument": true}
	seen := map[any]bool{}
	for _, ch := range corpusPlan(t, "case-069").Checks {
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
	for _, ch := range corpusPlan(t, "case-069").Checks {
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
