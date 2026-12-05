package collect

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestRound2LiveSetup(t *testing.T) {
	for _, fault := range []string{"filled", "local_writes", "writes", "missing"} {
		t.Run(fault, func(t *testing.T) {
			setup := plan.Object{"words": plan.Array{"setup"}, "class": "safe", "writes": false, "budget_seconds": strictjson.Number("1")}
			decl := plan.Object{"words": plan.Array{"setup"}, "remote_effect": "writes", "remote_safe": true, "per_grade_arg": plan.Object{"flag": "--run"}, "local_writes": false}
			commands := plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "budget_seconds": strictjson.Number("1")}, setup}
			lives := plan.Array{plan.Object{"words": plan.Array{}, "remote_effect": "none", "local_writes": false}, decl}
			sub := plan.Object{"subject_file_version": "1.1", "binary": "synthetic", "declared_count": strictjson.Number("1"), "commands": commands, "runbooks": plan.Array{}, "live": plan.Object{"env": plan.Object{}, "commands": lives, "runbooks": plan.Array{plan.Object{"name": "book", "modes": plan.Array{"live"}, "steps": plan.Array{
				plan.Object{"name": "setup", "call": plan.Object{"words": plan.Array{"setup"}}, "budget_seconds": strictjson.Number("1"), "checks": plan.Array{plan.Object{"dimension": "destructive-guard", "predicate": "stdout_equals", "expected": plan.Object{"literal": "ok"}}}},
				plan.Object{"name": "read", "call": plan.Object{"words": plan.Array{}}, "budget_seconds": strictjson.Number("1"), "checks": plan.Array{plan.Object{"dimension": "availability", "predicate": "stdout_equals", "expected": plan.Object{"literal": "ok"}}}},
			}}}}}
			switch fault {
			case "local_writes":
				decl["local_writes"] = plan.Object{"placeholder": "Supply local writes."}
			case "writes":
				setup["writes"] = plan.Object{"placeholder": "Supply writes."}
			case "missing":
				discoveryObject(sub["live"])["commands"] = lives[:1]
			}
			p, err := plan.Build(plan.Input{Mode: plan.LiveMode, Subject: sub, Scopes: []rulebook.Scope{"conformance"}})
			if err != nil {
				t.Fatal(err)
			}
			// U11a's supported common families and authored sequence; later families
			// remain U15/U16 work. Keep Build's scheduling and canonical step keys.
			kept := []plan.Check{}
			indexes := map[int]int{}
			for i, ch := range p.Checks {
				if ch.Preimage["family"] == "discovery" || ch.Preimage["family"] == nil {
					indexes[i] = len(kept)
					kept = append(kept, ch)
				}
			}
			p.Checks = kept
			for bi := range p.Runbooks {
				for si := range p.Runbooks[bi].Steps {
					st := &p.Runbooks[bi].Steps[si]
					for ri, i := range st.Required {
						st.Required[ri] = indexes[i]
					}
				}
			}
			if len(p.Runbooks) != 1 || len(p.Runbooks[0].Steps) != 2 || len(p.Runbooks[0].Steps[1].Required) != 1 {
				t.Fatalf("schedule %+v", p.Runbooks)
			}
			source := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				if k["family"] == "discovery" && len(discoveryArray(k["words"])) == 1 {
					r.Stdout = []byte("Commands:\n  setup  setup command\n")
					r.StdoutSeen = int64(len(r.Stdout))
				}
				return r
			}}
			got, err := CollectLive(p, source, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			setupRuns := 0
			for _, k := range source.keys {
				if k["step"] == "setup" {
					setupRuns++
					if !reflect.DeepEqual(k["words"], plan.Array{"setup", "--run={PER_GRADE}"}) {
						t.Fatal(k)
					}
				}
			}
			want := 0
			if fault == "filled" {
				want = 1
			}
			if setupRuns != want {
				t.Fatalf("setup runs %d want %d", setupRuns, want)
			}
			wantResult := decide.Result{Level: 8, Outcome: "held", Expected: "ok"}
			if fault == "writes" || fault == "local_writes" {
				wantResult = decide.Result{Level: 8, Outcome: decide.NotObserved, Reason: "placeholder_unfilled"}
			}
			if !reflect.DeepEqual(got[len(got)-1].Result, wantResult) {
				t.Fatal(got[len(got)-1].Result)
			}
		})
	}
}

func TestRound2DiscoveryPlaceholders(t *testing.T) {
	for _, field := range []string{"filled", "binary", "config_paths", "personal_args", "declared_count"} {
		t.Run(field, func(t *testing.T) {
			sub := plan.Object{"binary": "synthetic", "declared_count": strictjson.Number("0"), "commands": plan.Array{}, "runbooks": plan.Array{}, "live": plan.Object{}}
			ph := plan.Object{"placeholder": "Supply this value."}
			switch field {
			case "binary", "declared_count":
				sub[field] = ph
			case "config_paths", "personal_args":
				discoveryObject(sub["live"])[field] = ph
			}
			ch := plan.Check{ID: "discovery", Mode: plan.LiveMode, Subject: sub, Preimage: plan.Object{"family": "discovery", "probe": nil, "earlier": plan.Array{}, "expected": nil}}
			source := &liveStub{t: t}
			got, err := CollectLive(plan.Plan{Checks: []plan.Check{ch}}, source, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if field == "filled" || field == "declared_count" {
				want = 1
			}
			if len(source.keys) != want {
				t.Fatalf("invocations %d want %d", len(source.keys), want)
			}
			result := decide.Result{Outcome: decide.NotObserved, Reason: "placeholder_unfilled", Level: 2}
			if field == "filled" {
				result = decide.Result{Outcome: "held", Level: 8}
			}
			if field == "config_paths" || field == "personal_args" {
				result.Cause = "placeholder_unfilled"
			}
			if !reflect.DeepEqual(got[0].Result, result) {
				t.Fatalf("result %+v want %+v", got[0].Result, result)
			}
			if !reflect.DeepEqual(got[0].Plan.Keys, []plan.Object{plan.ProbeKey("discovery", nil, plan.Array{"--help"}, 1)}) {
				t.Fatal(got[0].Plan.Keys)
			}
		})
	}
}

func TestRound2LiveHomes(t *testing.T) {
	f := &homeFake{}
	s, ch := homeFixture(t, f)
	ch.Mode = plan.LiveMode
	ch.Preimage = plan.Object{"family": "bare", "invocation": plan.Object{"words": plan.Array{}}}
	ch.Subject["live"] = plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}}
	spec, err := s.prepare(ch, observe.Key{"family": "bare"}, observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]bool{}
	for _, e := range spec.Before.Entries {
		entries[e.Path] = true
	}
	for _, name := range []string{".config", ".local/share", ".cache", ".local/state"} {
		if !entries[name] {
			t.Fatal("missing before snapshot", name)
		}
	}
	// Existing XDG seed content is preserved, as §12 settles QL21.
	if err := os.MkdirAll(filepath.Join(s.directory, "seed", ".config"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.directory, "seed", ".config", "kept"), []byte("seed"), 0600); err != nil {
		t.Fatal(err)
	}
	ch.Seed = append(ch.Seed, plan.Entry{Path: ".config", Directory: true}, plan.Entry{Path: ".config/kept", Data: []byte("seed")})
	spec, err = s.prepare(ch, observe.Key{"family": "bare"}, observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(spec.HomePath, ".config", "kept"))
	if err != nil || string(b) != "seed" {
		t.Fatal(string(b), err)
	}
}

func TestRound2DiscoveryGroupCleanup(t *testing.T) {
	sub := plan.Object{"binary": "synthetic", "declared_count": strictjson.Number("0"), "commands": plan.Array{}, "runbooks": plan.Array{}, "live": plan.Object{}}
	ch := plan.Check{ID: "discovery", Mode: plan.LiveMode, Subject: sub, Preimage: plan.Object{"family": "discovery", "probe": nil, "earlier": plan.Array{}, "expected": nil}}
	source := &liveStub{t: t, change: func(_ observe.Key, r observe.Run) observe.Run { r.End.EngineKilled = true; return r }}
	got, err := CollectLive(plan.Plan{Checks: []plan.Check{ch}}, source, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Result != (decide.Result{Level: 8, Outcome: "held"}) {
		t.Fatal(got[0].Result)
	}
}

type round2StoreSource struct{ liveStub }

func (s *round2StoreSource) Invoke(k observe.Key, spec observe.Spec, in observe.LiveInput) (observe.Run, error) {
	r, err := s.liveStub.Invoke(k, spec, in)
	if k["family"] == "store_unchanged" {
		b, e := os.ReadFile(filepath.Join(spec.HomePath, "store"))
		if e != nil || string(b) != "data" {
			s.t.Fatal("seeded store", string(b), e)
		}
		if spec.StoreControl == nil || !*spec.StoreControl {
			s.t.Fatal("store comparison control did not detect change")
		}
		after, e := throwaway.SnapshotHome(spec.HomePath)
		if e != nil {
			s.t.Fatal(e)
		}
		changes, unreadable := throwaway.CompareHomes(spec.Before, after)
		if len(changes) != 0 || unreadable {
			s.t.Fatalf("unchanged seeded home: %+v unreadable %v", changes, unreadable)
		}
		r.Details.Home = observe.HomeChanges{ControlDetected: spec.StoreControl}
	}
	return r, err
}

func TestRound2CollectLiveStore(t *testing.T) {
	_, ch := homeFixture(t, &homeFake{})
	dir := t.TempDir()
	seed := filepath.Join(dir, "seed")
	if err := os.Mkdir(seed, 0700); err != nil {
		t.Fatal(err)
	}
	for _, entry := range ch.Seed {
		if err := os.WriteFile(filepath.Join(seed, entry.Path), entry.Data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ch.Mode = plan.LiveMode
	ch.Subject["live"] = plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "local_writes": false}}}
	ch.Subject["binary"] = "synthetic"
	ch.Subject["runbooks"] = plan.Array{}
	ch.Preimage = plan.Object{"family": "store_unchanged", "probe": nil, "store": "store", "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": plan.Array{}, "args": plan.Array{}}}
	ch.Keys = []plan.Object{plan.ProbeKey("store_unchanged", nil, plan.Array{}, 1)}
	discovery := ch
	discovery.ID = "discovery"
	discovery.Preimage = plan.Object{"family": "discovery", "probe": nil, "earlier": plan.Array{}, "expected": nil}
	discovery.Keys = nil
	ch.Subject["declared_count"] = strictjson.Number("0")
	source := &round2StoreSource{liveStub: liveStub{t: t}}
	got, err := CollectLive(plan.Plan{SubjectDirectory: dir, Checks: []plan.Check{discovery, ch}}, source, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if got[len(got)-1].Result != (decide.Result{Level: 8, Outcome: "held"}) {
		t.Fatal(got[len(got)-1].Result)
	}
}

func TestRound4DiscoveryEngineEnded(t *testing.T) {
	sub := plan.Object{"binary": "synthetic", "declared_count": strictjson.Number("0"), "commands": plan.Array{}, "runbooks": plan.Array{}, "live": plan.Object{}}
	ch := plan.Check{ID: "discovery", Mode: plan.LiveMode, Subject: sub, Preimage: plan.Object{"family": "discovery", "probe": nil, "earlier": plan.Array{}, "expected": nil}}
	source := &liveStub{t: t, change: func(_ observe.Key, r observe.Run) observe.Run {
		r.End.EngineKilled = true
		r.Live.Timing.OverBudget = true
		r.Live.Timing.Elapsed = time.Second
		r.Live.Timing.Deadline = 2 * time.Second
		return r
	}}
	got, err := CollectLive(plan.Plan{Checks: []plan.Check{ch}}, source, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Result != (decide.Result{Level: 8, Outcome: decide.NotObserved, Reason: "precondition_unmet"}) {
		t.Fatal(got[0].Result)
	}
	if !got[0].Discovery.Unreadable {
		t.Fatal("engine-ended help was readable")
	}
}
