package collect

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type refusalState struct {
	homes       map[string]string
	unavailable map[string]bool
	facts       observe.RefusalFacts
}

func (s *homeSource) refusalState(id string) *refusalState {
	if s.refusals == nil {
		s.refusals = map[string]*refusalState{}
	}
	state := s.refusals[id]
	if state == nil {
		state = &refusalState{homes: map[string]string{}, unavailable: map[string]bool{}}
		s.refusals[id] = state
	}
	return state
}

func refusalRole(key observe.Key) string { return homeText(discoveryObject(key["refusal"])["role"]) }
func refusalBooks(ch plan.Check) []string {
	var out []string
	for _, v := range discoveryArray(ch.Subject["bookkeeping"]) {
		out = append(out, homeText(v))
	}
	return out
}
func (s *homeSource) refusalControl(ch plan.Check, before observe.HomeSnapshot) (result *bool, err error) {
	store := homeText(ch.Subject["store"])
	target := observe.RefusalSeedFile(before, store, refusalBooks(ch))
	detected := false
	if target == "" {
		return &detected, nil
	}
	if store != "" {
		target = store
	}
	home, err := s.fresh(ch, "seed", false)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, s.removeHome(home)) }()
	initial, err := throwaway.SnapshotHome(home, s.workspace)
	if err != nil {
		return nil, err
	}
	if err := throwaway.AppendStoreControl(home, target, s.workspace); err != nil {
		return nil, err
	}
	after, err := throwaway.SnapshotHome(home, s.workspace)
	if err != nil {
		return nil, err
	}
	changes, unreadable := s.preparation.refusalCompare(initial, after)
	if unreadable {
		return nil, &plan.Fault{Rule: "QP21", Cause: "comparison control unreadable"}
	}
	for _, change := range changes {
		detected = detected || change.Path == target
	}
	return &detected, nil
}

func (s *homeSource) observeRefusal(ch plan.Check, key observe.Key, spec observe.Spec) (run observe.Run, err error) {
	if before, ok := s.source.(interface{ BeforeHome() error }); ok {
		if err := before.BeforeHome(); err != nil {
			return run, err
		}
	}
	state := s.refusalState(ch.ID)
	role := refusalRole(key)
	parent := ""
	switch role {
	case "read_refused":
		parent = "unconfirmed"
	case "read_confirmed":
		parent = "confirmed"
	case "read_repeat":
		parent = "read_last"
	case "read_first", "unconfirmed", "flag", "confirmed", "read_last":
	default:
		return run, &plan.Fault{Rule: "QP20", Cause: "unknown refusal role"}
	}
	home := ""
	if parent != "" {
		home = state.homes[parent]
		if home == "" {
			return run, &plan.Fault{Rule: "QP20", Cause: "missing reused refusal home"}
		}
	} else {
		home, err = s.fresh(ch, "seed", true)
		if errors.Is(err, throwaway.ErrWorkspaceUnavailable) {
			spec.HomeUnavailable = true
			home = filepath.Join(s.workspace.Path(), "unavailable-"+role, "home")
			state.unavailable[home] = true
			err = nil
		}
		if err != nil {
			return run, err
		}
		state.homes[role] = home
	}
	spec.HomeUnavailable = spec.HomeUnavailable || state.unavailable[home]
	workspace := s.homes[home]
	if !spec.HomeUnavailable && (workspace == nil || filepath.Join(workspace.Path(), "home") != home) {
		return run, &plan.Fault{Rule: "QH14", Cause: "refusal home was not made by engine"}
	}
	spec.HomePath, spec.HomeKind = home, "seed"
	spec.Before, err = throwaway.SnapshotHome(home, s.workspace)
	if err != nil {
		return run, err
	}
	if (role == "unconfirmed" || role == "confirmed") && !spec.HomeUnavailable {
		state.facts.SeedHasContent = observe.RefusalSeedFile(spec.Before, homeText(ch.Subject["store"]), refusalBooks(ch)) != ""
		spec.StoreControl, err = s.refusalControl(ch, spec.Before)
		if errors.Is(err, throwaway.ErrWorkspaceUnavailable) {
			spec.HomeUnavailable = true
			err = nil
		}
		if err != nil {
			return run, err
		}
	}
	// The resolver uses the declaration for the environment and the exact role's
	// command for its budget. Offline settings never enter a refusal invocation.
	spec.BudgetSeconds = refusalBudget(ch, key)
	run, err = s.source.Observe(key, spec)
	if err != nil {
		return run, err
	}
	if err := afterObserve(s.options, key, spec, run); err != nil {
		return run, err
	}
	if role == "unconfirmed" || role == "confirmed" {
		facts := observe.RefusalHome(spec.Before, homeText(ch.Subject["store"]), refusalBooks(ch), run.Details.Home)
		if role == "unconfirmed" {
			state.facts.UnconfirmedHome = &facts
		} else {
			state.facts.ConfirmedHome = &facts
		}
	}
	invocation := &observe.Invocation{Key: key, Run: run}
	switch role {
	case "read_first":
		state.facts.ReadFirst = invocation
	case "unconfirmed":
		state.facts.Unconfirmed = invocation
	case "read_refused":
		state.facts.ReadRefused = invocation
	case "flag":
		state.facts.Flag = invocation
	case "confirmed":
		state.facts.Confirmed = invocation
	case "read_confirmed":
		state.facts.ReadConfirmed = invocation
	case "read_last":
		state.facts.ReadLast = invocation
	case "read_repeat":
		state.facts.ReadRepeat = invocation
	}
	return run, nil
}

func refusalBudget(ch plan.Check, key plan.Object) int {
	budget := ch.Preimage["budget_seconds"]
	if strings.HasPrefix(refusalRole(key), "read_") {
		budget = discoveryObject(discoveryObject(ch.Preimage["parameters"])["read_back"])["budget_seconds"]
	}
	n, ok := budget.(strictjson.Number)
	if !ok {
		panic(&plan.Fault{Rule: "QP20", Cause: "missing invocation budget"})
	}
	seconds, err := strconv.Atoi(string(n))
	if err != nil {
		panic(&plan.Fault{Rule: "QP20", Cause: "invalid invocation budget"})
	}
	return seconds
}

func (s *homeSource) finishRefusal(id string) error {
	state := s.refusalState(id)
	var err error
	for _, home := range state.homes {
		err = errors.Join(err, s.removeHome(home))
	}
	state.homes = map[string]string{}
	return err
}
