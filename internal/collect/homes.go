package collect

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type preparation struct {
	random         io.Reader
	refusalCompare func(throwaway.HomeSnapshot, throwaway.HomeSnapshot) ([]throwaway.HomeDelta, bool)
	compare        func(throwaway.HomeSnapshot, throwaway.HomeSnapshot) ([]throwaway.HomeDelta, bool)
	plant          func(string, string, string, string) (string, error)
	snapshot       func(string, string, string) (throwaway.HomeSnapshot, error)
	backdate       func(string, string) (throwaway.FileFacts, error)
}

type homeSource struct {
	refusals       map[string]*refusalState
	syncHome       string
	preparation    preparation
	source         observe.Source
	controls       observe.Controls
	checks         map[string]plan.Check
	directory      string
	options        Options
	workspace      *throwaway.Workspace
	books          map[string]string
	homes          map[string]*throwaway.Workspace
	captures       map[string][]observe.Invocation
	invocationRuns map[string]observe.Run
}

func newHomeSource(p plan.Plan, source observe.Source, options Options) *homeSource {
	s := &homeSource{preparation: preparation{random: rand.Reader, compare: throwaway.CompareHomes, refusalCompare: throwaway.CompareRefusalHomes}, source: source, directory: p.SubjectDirectory, options: options, checks: map[string]plan.Check{}, books: map[string]string{}, homes: map[string]*throwaway.Workspace{}, captures: map[string][]observe.Invocation{}, invocationRuns: map[string]observe.Run{}}
	s.preparation.plant = func(home, name, token, canary string) (string, error) {
		return throwaway.PlantGivenCanary(home, name, token, canary, s.workspace)
	}
	s.preparation.snapshot = func(home, name, digest string) (throwaway.HomeSnapshot, error) {
		return throwaway.SnapshotPlanted(home, name, digest, s.workspace)
	}
	s.preparation.backdate = func(home, name string) (throwaway.FileFacts, error) {
		return throwaway.BackdatePlanted(home, name, s.workspace)
	}

	for _, ch := range p.Checks {
		if ch.Mode.IsLive() {
			s.preparation.compare = throwaway.CompareLiveHomes
		}
		s.checks[ch.ID] = ch
	}
	return s
}
func (s *homeSource) Controls() (observe.Controls, error) {
	c, err := s.source.Controls()
	s.controls = c
	return c, err
}
func (s *homeSource) close() error {
	var err error
	if closer, ok := s.source.(interface{ CloseMCP() error }); ok {
		err = closer.CloseMCP()
	}
	if s.workspace != nil {
		if s.options.Workspace != nil {
			root, openErr := s.workspace.OpenHome(s.workspace.Path())
			if openErr != nil {
				// The run owner reclaims both the replacement and any renamed subtree.
				// Its bounded cleanup still decides QE20, including mounted entries.
				return err
			}
			err = errors.Join(err, root.Close())
		}
		err = errors.Join(err, s.workspace.Remove())
	}
	return err
}

func (s *homeSource) fresh(ch plan.Check, kind string, fixtures bool) (string, error) {
	if s.options.RunDirectory == "" {
		return "", &plan.Fault{Rule: "QE20", Cause: "run directory required"}
	}
	if s.workspace == nil {
		var w *throwaway.Workspace
		var err error
		if s.options.Workspace != nil {
			w, err = s.options.Workspace.Child()
		} else {
			w, err = throwaway.Create(s.options.RunDirectory)
		}
		if err != nil {
			return "", err
		}
		s.workspace = w
	}
	w, err := s.workspace.Child()
	if err != nil {
		return "", err
	}
	home := filepath.Join(w.Path(), "home")
	s.homes[home] = w
	seed := homeText(ch.Subject["seed"])
	if kind != "empty" && kind != "scratch" && seed != "" {
		if s.directory == "" {
			return "", &plan.Fault{Rule: "QP5", Cause: "seed directory context missing"}
		}
		seedPath := s.options.SeedDirectory
		if seedPath == "" {
			seedPath = filepath.Join(s.directory, seed)
		}
		if err := throwaway.CopySeed(seedPath, home, s.workspace); err != nil {
			return "", err
		}
		copied, err := throwaway.SnapshotHome(home, s.workspace)
		if err != nil {
			return "", err
		}
		var entries []plan.Entry
		for _, e := range copied.Entries {
			entries = append(entries, plan.Entry{Path: e.Path, Directory: e.Kind == "directory", Digest: e.Digest})
		}
		actual, err := plan.SeedDigest(entries)
		if err != nil {
			return "", err
		}
		expected, err := plan.SeedDigest(ch.Seed)
		if err != nil {
			return "", err
		}
		if copied.Unreadable || copied.Incomplete || actual != expected {
			return "", &plan.Fault{Rule: "QE2", Cause: "seed copy differs from plan"}
		}
	}
	if ch.Mode.IsLive() {
		if err := throwaway.PrepareLiveHome(home, s.workspace); err != nil {
			return "", err
		}
	} else if err := throwaway.EmptyHome(home, s.workspace); err != nil {
		return "", err
	}
	if s.options.PathCreated != nil {
		s.options.PathCreated(home)
		s.options.PathCreated(filepath.Join(home, ".pql-tmp"))
	}
	if fixtures {
		if err := applyHomeFixtures(home, s.options, s.workspace); err != nil {
			return "", err
		}
	}
	return home, nil
}
func (s *homeSource) prepare(ch plan.Check, key observe.Key, spec observe.Spec, canary string) (observe.Spec, error) {
	kind := homeText(key["home"])
	if ch.Mode.IsLive() {
		spec.NeedsCredential = false
		if key["family"] != "discovery" && key["computation"] == nil {
			if ch.Preimage["family"] == "sync" {
				words := discoveryArray(key["words"])
				if key["kind"] == "enumeration" {
					words = discoveryArray(discoveryObject(ch.Preimage["parameters"])["command"])
				}
				spec.NeedsCredential = plan.LiveCommandNeedsCredential(ch.Subject, words)
			} else if key["kind"] == "server_start" {
				spec.NeedsCredential = plan.MCPStartNeedsCredential(ch.Subject, key)
			} else if key["kind"] == "tool_call" {
				spec.NeedsCredential = plan.MCPTool(ch.Subject, key["tool"])["needs_credential"] == true
			} else {
				spec.NeedsCredential = plan.LiveNeedsCredential(ch.Subject, ch.Preimage)
			}
		}
		kind = liveHome(ch, key)
		if (ch.Preimage["family"] == "sync" || ch.Preimage["family"] == "source_label" && ch.Preimage["probe"] == "store") && key["computation"] == nil {
			kind = "runbook"
		}
	}
	switch kind {
	case "seed", "empty", "planted", "runbook", "scratch":
	default:
		return spec, &plan.Fault{Rule: "QT5", Cause: "unknown home kind"}
	}
	home := ""
	book := homeText(key["runbook"])
	syncFamily := ch.Mode.IsLive() && (ch.Preimage["family"] == "sync" || ch.Preimage["family"] == "source_label" && ch.Preimage["probe"] == "store") && key["computation"] == nil
	if key["kind"] == "server_start" || key["kind"] == "tool_call" {
		start := key
		if key["kind"] == "tool_call" {
			start = discoveryObject(key["start"])
		}
		book = homeText(start["runbook"])
		if book == "" {
			book = "mcp:" + string(strictjson.Write(strictjson.Object(start)))
		}
		kind = "runbook"
	}
	if kind == "runbook" {
		if syncFamily {
			home = s.syncHome
		} else {
			home = s.books[book]
		}
	}
	if home == "" {
		var err error
		home, err = s.fresh(ch, kind, true)
		if err != nil {
			return spec, err
		}
		if kind == "runbook" {
			if syncFamily {
				s.syncHome = home
			} else {
				s.books[book] = home
			}
		}
	}
	spec.HomePath, spec.HomeKind = home, kind
	if kind == "scratch" {
		spec.CapturePaths = map[string]string{}
		for _, comp := range decide.Computations(ch) {
			if !reflect.DeepEqual(comp["argv"], key["computation"]) {
				continue
			}
			for _, v := range discoveryArray(comp["captures"]) {
				name := homeText(v)
				for _, inv := range s.captures[book] {
					if inv.Key["step"] == name {
						file := "capture-" + fmt.Sprint(len(spec.CapturePaths))
						if err := throwaway.WriteHomeFiles(home, []throwaway.NamedFile{{Name: file, Data: inv.Run.Stdout}}, s.workspace); err != nil {
							return spec, err
						}
						spec.CapturePaths[name] = filepath.Join(home, file)
					}
				}
			}
		}
	}
	if kind == "planted" {
		if canary == "" {
			var err error
			canary, err = throwaway.DrawCanary(s.preparation.random)
			if err != nil {
				return spec, err
			}
			if s.options.CanaryDrawn != nil {
				s.options.CanaryDrawn(canary)
			}
		}
		secret := discoveryObject(ch.Subject["secret"])
		name := homeText(secret["path"])
		token := homeText(secret["token"])
		digest, err := s.preparation.plant(home, name, token, canary)
		if err != nil {
			return spec, err
		}
		spec.Before, err = s.preparation.snapshot(home, name, digest)
		if err != nil {
			return spec, err
		}
		spec.PlantedBefore, err = s.preparation.backdate(home, name)
		if err != nil {
			return spec, err
		}
		spec.Canary, spec.PlantedPath = canary, filepath.Join(home, name)
	} else {
		var err error
		spec.Before, err = throwaway.SnapshotHome(home, s.workspace)
		if err != nil {
			return spec, err
		}
	}
	return spec, nil
}
func (s *homeSource) storeControl(ch plan.Check) (result *bool, err error) {
	home, err := s.fresh(ch, "seed", false)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, s.removeHome(home)) }()
	before, err := throwaway.SnapshotHome(home, s.workspace)
	if err != nil {
		return nil, err
	}
	store := homeText(ch.Subject["store"])
	var bookkeeping []string
	for _, v := range discoveryArray(ch.Subject["bookkeeping"]) {
		if name, ok := v.(string); ok {
			bookkeeping = append(bookkeeping, name)
		}
	}
	detected := false
	if !throwaway.StoreTarget(before, store, bookkeeping) {
		return &detected, nil
	}
	if err := throwaway.AppendStoreControl(home, store, s.workspace); err != nil {
		return nil, err
	}
	after, err := throwaway.SnapshotHome(home, s.workspace)
	if err != nil {
		return nil, err
	}
	changes, unreadable := s.preparation.compare(before, after)
	if unreadable {
		return nil, &plan.Fault{Rule: "QP9", Cause: "control copy unreadable"}
	}
	for _, change := range changes {
		detected = detected || change.Path == store
	}
	return &detected, nil
}
func assertBackdated(spec observe.Spec, workspace *throwaway.Workspace) error {
	if spec.PlantedPath == "" {
		return nil
	}
	name, err := filepath.Rel(spec.HomePath, spec.PlantedPath)
	if err != nil {
		return err
	}
	facts, err := throwaway.InspectHomeFile(spec.HomePath, name, workspace)
	if err != nil {
		return err
	}
	if facts.Access.After(facts.Modified.Add(-24 * time.Hour)) {
		return &plan.Fault{Rule: "QH27", Cause: "planted access time moved before serve"}
	}
	return nil
}
func (s *homeSource) Observe(key observe.Key, spec observe.Spec) (result observe.Run, err error) {
	if ch, ok := s.checks[spec.CheckID]; ok && decide.RefusalProbe(ch) {
		return s.observeRefusal(ch, key, spec)
	}
	if refusal, ok := s.source.(interface{ BeforeHome() error }); ok {
		if err := refusal.BeforeHome(); err != nil {
			return observe.Run{}, err
		}
	}
	cacheKey := ""
	if key["kind"] == "server_start" || key["kind"] == "tool_call" || sharedCLI(s.checks[spec.CheckID], key) {
		cacheKey = string(strictjson.Write(strictjson.Object(key)))
		if run, ok := s.invocationRuns[cacheKey]; ok {
			if decide.CommonCheck(s.checks[spec.CheckID]).Preimage["probe"] == "store_unchanged" && run.Details.Home.ControlDetected == nil {
				run.Details.Home.ControlDetected, err = s.storeControl(s.checks[spec.CheckID])
				if err != nil {
					return observe.Run{}, err
				}
				s.invocationRuns[cacheKey] = run
			}
			return run, nil
		}
	}
	ch, ok := s.checks[spec.CheckID]
	if !ok {
		return observe.Run{}, &plan.Fault{Rule: "KTD13", Cause: "missing home context"}
	}
	prepared, err := s.prepare(ch, key, spec, "")
	if err != nil {
		return s.preparationFailure(key, spec, err)
	}
	if prepared.HomeKind != "runbook" {
		defer func() { err = errors.Join(err, s.removeHome(prepared.HomePath)) }()
	}
	if decide.CommonCheck(ch).Preimage["probe"] == "store_unchanged" {
		prepared.StoreControl, err = s.storeControl(ch)
		if err != nil {
			return s.preparationFailure(key, spec, err)
		}
	}
	if err := assertBackdated(prepared, s.workspace); err != nil {
		return s.preparationFailure(key, spec, err)
	}
	run, err := s.source.Observe(key, prepared)
	if !ch.Mode.IsLive() && key["computation"] != nil {
		if seedErr := s.checkComputationSeed(ch); seedErr != nil {
			return observe.Run{}, seedErr
		}
	}
	if err != nil {
		return observe.Run{}, err
	}
	if prepared.PlantedPath != "" && run.Details.Planted != nil && !run.GroupLeft {
		name, err := filepath.Rel(prepared.HomePath, prepared.PlantedPath)
		if err != nil {
			return observe.Run{}, err
		}
		planted := *run.Details.Planted
		planted.BytesUnchanged = observe.PlantedBytesUnchanged(prepared.Before, run.Details.Home, name)
		run.Details.Planted = &planted
	}
	if cacheKey != "" {
		s.invocationRuns[cacheKey] = run
	}
	if err := afterObserve(s.options, key, prepared, run); err != nil {
		return observe.Run{}, err
	}
	if prepared.HomeKind == "runbook" {
		book := homeText(key["runbook"])
		s.captures[book] = append(s.captures[book], observe.Invocation{Key: key, Run: run})
	}
	return run, nil
}

// collectWithOptions owns home cleanup on every collection exit.
func collectWithOptions(p plan.Plan, source observe.Source, options Options) (checks []Check, err error) {
	prepared := newHomeSource(p, source, options)
	defer func() { err = errors.Join(err, prepared.close()) }()
	return collectPrepared(p, prepared, decide.Resolve)
}

func homeText(value any) string {
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return text
}

func (s *homeSource) removeHome(home string) error {
	w := s.homes[home]
	if w == nil {
		return nil
	}
	// A replaced collection workspace is cleaned by the run's outer owner.
	// Never reopen a child's parent through the replacement's pathname.
	root, err := s.workspace.OpenHome(s.workspace.Path())
	if err != nil {
		delete(s.homes, home)
		return nil
	}
	err = root.Close()
	if err == nil {
		err = w.Remove()
	}
	if err != nil {
		return err
	}
	delete(s.homes, home)
	return nil
}
func (s *homeSource) finishBook(book string) error {
	home := s.books[book]
	if err := s.removeHome(home); err != nil {
		return err
	}
	delete(s.books, book)
	return nil
}

// sharedCLI identifies QL15's single writer run, whose key the planner shares.
func sharedCLI(ch plan.Check, key observe.Key) bool {
	if !ch.Mode.IsLive() || key["computation"] != nil || key["family"] == "discovery" {
		return false
	}
	command := plan.DeclaredCommand(ch.Subject, discoveryArray(key["words"]))
	for _, value := range discoveryArray(discoveryObject(ch.Subject["live"])["commands"]) {
		declaration := discoveryObject(value)
		if strictjson.EqualJSON(declaration["words"], command["words"]) {
			return declaration["remote_effect"] == "writes" && declaration["remote_safe"] == "once"
		}
	}
	return false
}

func (s *homeSource) preparationFailure(key observe.Key, spec observe.Spec, err error) (observe.Run, error) {
	if !errors.Is(err, throwaway.ErrWorkspaceUnavailable) {
		return observe.Run{}, err
	}
	spec.HomeUnavailable = true
	return s.source.Observe(key, spec)
}
