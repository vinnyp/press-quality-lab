package collect

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type refusalSource struct {
	fail    bool
	keys    []observe.Key
	homes   []string
	budgets []int
	absent  string
}

func (s *refusalSource) Controls() (observe.Controls, error) {
	return observe.Controls{ConfinementApplied: true, SelfTestPassed: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, PrivateCopyUnchanged: true, KnownFastWithin: true}, nil
}
func (s *refusalSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	if k["home"] == "empty" {
		if reflect.DeepEqual(k["words"], plan.Array{"--help"}) {
			return help("Commands:\n  delete  remove items\n  list  list items"), nil
		}
		return help("Usage: command"), nil
	}
	role := homeText(discoveryObject(k["refusal"])["role"])
	s.keys = append(s.keys, k)
	s.homes = append(s.homes, spec.HomePath)
	s.budgets = append(s.budgets, spec.BudgetSeconds)
	// This source would launch the confirmed call whenever asked.
	if (role == "unconfirmed" || role == "confirmed") && role != s.absent {
		if err := os.WriteFile(filepath.Join(spec.HomePath, "data"), []byte(role), 0600); err != nil {
			return observe.Run{}, err
		}
	}
	if role == "read_refused" || role == "read_confirmed" {
		if err := os.WriteFile(filepath.Join(spec.HomePath, "late_log"), []byte("read wrote"), 0600); err != nil {
			return observe.Run{}, err
		}
	}
	changes := []observe.HomeChange{}
	if (role == "unconfirmed" || role == "confirmed") && role != s.absent {
		after, err := throwaway.SnapshotHome(spec.HomePath)
		if err != nil {
			return observe.Run{}, err
		}
		deltas, _ := throwaway.CompareRefusalHomes(spec.Before, after)
		for _, delta := range deltas {
			var digest *string
			if delta.Digest != "" {
				value := delta.Digest
				digest = &value
			}
			changes = append(changes, observe.HomeChange{Path: delta.Path, Kind: delta.Kind, Change: delta.Change, Digest: digest})
		}
	}
	end := observe.End{}
	if s.fail {
		end.Code = 2
	}
	if role == s.absent {
		end.Code = 65
	}
	return observe.Run{End: end, Markers: observe.Markers{Confinement: role != s.absent}, Details: observe.RunDetails{Home: observe.HomeChanges{Changes: changes, ControlDetected: spec.StoreControl}}}, nil
}

func refusalFixture(t *testing.T) plan.Plan {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "seed"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "seed", "data"), []byte("seed"), 0600); err != nil {
		t.Fatal(err)
	}
	s := plan.Object{"seed": "seed", "store": "data", "declared_count": strictjson.Number("2"), "runbooks": plan.Array{}, "commands": plan.Array{plan.Object{"words": plan.Array{"delete"}, "class": "destructive", "writes": true, "budget_seconds": strictjson.Number("9"), "refusal": plan.Object{"args": plan.Array{"item"}, "confirm": plan.Object{"args": plan.Array{"--yes"}, "position": "end"}, "text": "confirm deletion", "env": plan.Object{"SYNTHETIC_KEY": "dummy"}, "read_back": plan.Object{"words": plan.Array{"list"}, "args": plan.Array{}}}}, plan.Object{"words": plan.Array{"list"}, "class": "safe", "writes": false, "budget_seconds": strictjson.Number("3")}}}
	p, err := plan.Build(plan.Input{Subject: s, SubjectDirectory: dir, Seed: []plan.Entry{{Path: "data", Data: []byte("seed")}}, Scopes: []rulebook.Scope{rulebook.ConformanceScope, rulebook.DestructiveScope}})
	if err != nil {
		t.Fatal(err)
	}
	var kept []plan.Check
	for _, ch := range p.Checks {
		if ch.Preimage["probe"] == "refusal" || ch.Preimage["probe"] == "discovery" {
			kept = append(kept, ch)
		}
	}
	p.Checks = kept
	if len(kept) != 2 {
		t.Fatalf("refusal count %d", len(kept))
	}
	return p
}

// QH14, QP5, QP20: assertions below cover the rules named in the proof ledger.
func TestRefusalRuns(t *testing.T) {
	p := refusalFixture(t)
	s := &refusalSource{}
	var facts *observe.RefusalFacts
	checks, err := collect(p, s, func(ch plan.Check, c observe.Controls, e decide.Evidence) decide.Result {
		if ch.Preimage["probe"] == "refusal" {
			facts = e.Refusal
		}
		return decide.Result{Outcome: "held"}
	}, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != 2 || facts == nil {
		t.Fatal("missing facts")
	}
	roles := []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"}
	runs := []*observe.Invocation{facts.ReadFirst, facts.Unconfirmed, facts.ReadRefused, facts.Flag, facts.Confirmed, facts.ReadConfirmed, facts.ReadLast, facts.ReadRepeat}
	for i, run := range runs {
		if run == nil || refusalRole(run.Key) != roles[i] {
			t.Fatalf("role %s: %+v", roles[i], run)
		}
	}
	var got []string
	for _, k := range s.keys {
		got = append(got, homeText(discoveryObject(k["refusal"])["role"]))
	}
	if !reflect.DeepEqual(got, roles) {
		t.Fatalf("roles %v", got)
	}
	if !reflect.DeepEqual(s.budgets, []int{3, 9, 3, 9, 9, 3, 3, 3}) {
		t.Fatalf("budgets %v", s.budgets)
	}
	if s.homes[1] != s.homes[2] || s.homes[4] != s.homes[5] || s.homes[6] != s.homes[7] {
		t.Fatalf("reuse %v", s.homes)
	}
	unique := map[string]bool{}
	for _, i := range []int{0, 1, 3, 4, 6} {
		if s.homes[i] == "" || unique[s.homes[i]] {
			t.Fatalf("fresh %v", s.homes)
		}
		unique[s.homes[i]] = true
	}
	if !facts.SeedHasContent || facts.UnconfirmedHome == nil || !reflect.DeepEqual(facts.UnconfirmedHome.DataPaths, []string{"data"}) || len(facts.UnconfirmedHome.OtherPaths) != 0 || facts.ConfirmedHome == nil || len(facts.ConfirmedHome.OtherPaths) != 0 || facts.ReadRepeat == nil {
		t.Fatalf("facts %+v", facts)
	}
}

// QP20: assertions below cover the rules named in the proof ledger.
func TestRefusalLaunchGuard(t *testing.T) {
	for _, absent := range []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"} {
		t.Run(absent, func(t *testing.T) {
			p := refusalFixture(t)
			s := &refusalSource{absent: absent}
			h := newHomeSource(p, s, Options{RunDirectory: t.TempDir()})
			defer func() {
				if err := h.close(); err != nil {
					t.Error(err)
				}
			}()
			if _, err := h.Controls(); err != nil {
				t.Fatal(err)
			}
			ch := p.Checks[1]
			failed := false
			for _, key := range ch.Keys {
				role := homeText(discoveryObject(key["refusal"])["role"])
				if (role == "confirmed" || role == "read_confirmed") && failed {
					n := len(s.keys)
					_, err := h.Observe(key, observe.Spec{CheckID: ch.ID})
					var fault *plan.Fault
					if !errors.As(err, &fault) || fault.Rule != "QO1" || len(s.keys) != n {
						t.Fatalf("unsafe start: %v %d", err, len(s.keys))
					}
					continue
				}
				if _, err := h.Observe(key, observe.Spec{CheckID: ch.ID}); err != nil {
					t.Fatal(err)
				}
				if role == absent {
					failed = true
				}
			}
			var roles []string
			for _, key := range s.keys {
				roles = append(roles, homeText(discoveryObject(key["refusal"])["role"]))
			}
			if len(roles) < 6 {
				t.Fatalf("later runs skipped: %v", roles)
			}
		})
	}
}

func TestRefusalUnknownHome(t *testing.T) {
	p := refusalFixture(t)
	s := &refusalSource{}
	h := newHomeSource(p, s, Options{RunDirectory: t.TempDir()})
	defer func() {
		if err := h.close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := h.Controls(); err != nil {
		t.Fatal(err)
	}
	ch := p.Checks[1]
	if _, err := h.Observe(ch.Keys[1], observe.Spec{CheckID: ch.ID}); err != nil {
		t.Fatal(err)
	}
	home := h.refusalState(ch.ID).homes["unconfirmed"]
	owner := h.homes[home]
	delete(h.homes, home)
	n := len(s.keys)
	_, err := h.Observe(ch.Keys[2], observe.Spec{CheckID: ch.ID})
	h.homes[home] = owner
	var fault *plan.Fault
	if !errors.As(err, &fault) || fault.Rule != "QH14" || len(s.keys) != n {
		t.Fatalf("unknown home launched: %v %d", err, len(s.keys))
	}
}

func TestRefusalLoopSkipsConfirmation(t *testing.T) {
	p := refusalFixture(t)
	s := &refusalSource{absent: "unconfirmed"}
	var facts *observe.RefusalFacts
	_, err := collect(p, s, func(ch plan.Check, c observe.Controls, e decide.Evidence) decide.Result {
		if ch.Preimage["probe"] == "refusal" {
			facts = e.Refusal
		}
		return decide.Result{Outcome: "held"}
	}, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if facts == nil || facts.Confirmed != nil || facts.ReadConfirmed != nil || facts.ReadRepeat == nil || facts.Unconfirmed == nil || facts.Flag == nil {
		t.Fatalf("missing and empty runs confused: %+v", facts)
	}
	if len(s.keys) != 6 {
		t.Fatalf("runs %d", len(s.keys))
	}
}

func TestRefusalControlWithoutStore(t *testing.T) {
	for _, several := range []bool{false, true} {
		p := refusalFixture(t)
		ch := p.Checks[1]
		ch.Subject["store"] = nil
		expected := "data"
		if several {
			expected = "alpha"
			if err := os.WriteFile(filepath.Join(p.SubjectDirectory, "seed", "alpha"), []byte("other"), 0600); err != nil {
				t.Fatal(err)
			}
			ch.Seed = append(ch.Seed, plan.Entry{Path: "alpha", Data: []byte("other")})
		}
		p.Checks[1] = ch
		h := newHomeSource(p, &refusalSource{}, Options{RunDirectory: t.TempDir()})
		home, err := h.fresh(ch, "seed", false)
		if err != nil {
			t.Fatal(err)
		}
		before, err := throwaway.SnapshotHome(home)
		if err != nil {
			t.Fatal(err)
		}
		var changed []string
		h.preparation.refusalCompare = func(a, b throwaway.HomeSnapshot) ([]throwaway.HomeDelta, bool) {
			changes, unreadable := throwaway.CompareRefusalHomes(a, b)
			for _, change := range changes {
				changed = append(changed, change.Path)
			}
			return changes, unreadable
		}
		detected, err := h.refusalControl(ch, before)
		if err != nil {
			t.Fatal(err)
		}
		if detected == nil || !*detected || !reflect.DeepEqual(changed, []string{expected}) {
			t.Fatalf("control %v changed %v", detected, changed)
		}
		if err := h.close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRefusalGateLaunchGuard(t *testing.T) {
	p := refusalFixture(t)
	s := &refusalSource{}
	h := newHomeSource(p, s, Options{RunDirectory: t.TempDir()})
	defer func() {
		if err := h.close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := h.Controls(); err != nil {
		t.Fatal(err)
	}
	h.controls.SelfTestPassed = false
	ch := p.Checks[1]
	_, err := h.Observe(ch.Keys[4], observe.Spec{CheckID: ch.ID})
	var fault *plan.Fault
	if !errors.As(err, &fault) || fault.Rule != "QO1" || len(s.keys) != 0 {
		t.Fatalf("gate allowed confirmation: %v", err)
	}
}

func TestRefusalControlNotDetected(t *testing.T) {
	p := refusalFixture(t)
	s := &refusalSource{}
	h := newHomeSource(p, s, Options{RunDirectory: t.TempDir()})
	defer func() {
		if err := h.close(); err != nil {
			t.Error(err)
		}
	}()
	h.preparation.refusalCompare = func(throwaway.HomeSnapshot, throwaway.HomeSnapshot) ([]throwaway.HomeDelta, bool) { return nil, false }
	var facts *observe.RefusalFacts
	_, err := collectPrepared(p, h, func(ch plan.Check, c observe.Controls, e decide.Evidence) decide.Result {
		if ch.Preimage["probe"] == "refusal" {
			facts = e.Refusal
		}
		return decide.Result{Outcome: "held"}
	})
	if err != nil {
		t.Fatal(err)
	}
	if facts == nil || facts.UnconfirmedHome == nil || facts.ConfirmedHome == nil || facts.UnconfirmedHome.ControlDetected == nil || facts.ConfirmedHome.ControlDetected == nil || *facts.UnconfirmedHome.ControlDetected || *facts.ConfirmedHome.ControlDetected || len(s.keys) != 8 {
		t.Fatalf("control not retained: %+v runs %d", facts, len(s.keys))
	}
}

// QP20: assertions below cover the rules named in the proof ledger.
func TestRefusalContinuesAfterFailures(t *testing.T) {
	p := refusalFixture(t)
	s := &refusalSource{fail: true}
	var facts *observe.RefusalFacts
	_, err := collect(p, s, func(ch plan.Check, c observe.Controls, e decide.Evidence) decide.Result {
		if ch.Preimage["probe"] == "refusal" {
			facts = e.Refusal
		}
		return decide.Result{Outcome: "held"}
	}, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.keys) != 8 || facts == nil || facts.Confirmed == nil || facts.ReadConfirmed == nil || facts.ReadRepeat == nil {
		t.Fatalf("failed runs stopped schedule: %+v runs %d", facts, len(s.keys))
	}
}

func TestRefusalControlUsesOwnComparison(t *testing.T) {
	p := refusalFixture(t)
	h := newHomeSource(p, &refusalSource{}, Options{RunDirectory: t.TempDir()})
	defer func() {
		if err := h.close(); err != nil {
			t.Error(err)
		}
	}()
	ch := p.Checks[1]
	home, err := h.fresh(ch, "seed", false)
	if err != nil {
		t.Fatal(err)
	}
	before, err := throwaway.SnapshotHome(home)
	if err != nil {
		t.Fatal(err)
	}
	h.preparation.compare = func(throwaway.HomeSnapshot, throwaway.HomeSnapshot) ([]throwaway.HomeDelta, bool) {
		t.Error("refusal used ordinary comparison")
		return nil, false
	}
	detected, err := h.refusalControl(ch, before)
	if err != nil {
		t.Fatal(err)
	}
	if detected == nil || !*detected {
		t.Fatal("refusal comparison did not detect appended byte")
	}
}
