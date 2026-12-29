package collect

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// macOS immutable flags prevent the production mode reset. A successful reset
// (including a privileged bypass) is a failure, never a silent test skip.
type lockedHomeSource struct {
	refusalSource
	t      *testing.T
	remove bool
	calls  int
}

func (s *lockedHomeSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	if k["home"] == "empty" {
		return s.refusalSource.Observe(k, spec)
	}
	role := refusalRole(k)
	if role != "unconfirmed" && role != "confirmed" && role != "" {
		r := help("rows")
		if role == "read_refused" && s.remove {
			r = help("deleted")
		}
		if role == "flag" {
			r = help("unknown flag")
			r.End.Code = 2
		}
		return r, nil
	}
	s.calls++
	lock := filepath.Join(spec.HomePath, "locked")
	if s.remove {
		if err := os.Remove(filepath.Join(spec.HomePath, "data")); err != nil {
			return observe.Run{}, err
		}
	}
	if err := os.Chmod(lock, 0000); err != nil {
		return observe.Run{}, err
	}
	if err := syscall.Chflags(lock, 0x00000002 /* UF_IMMUTABLE */); err != nil {
		return observe.Run{}, err
	}
	defer func() {
		if err := syscall.Chflags(lock, 0); err != nil {
			s.t.Error(err)
		}
		if err := os.Chmod(lock, 0700); err != nil {
			s.t.Error(err)
		}
	}()
	if err := os.Chmod(lock, 0700); err == nil {
		s.t.Fatal("immutable lock did not prevent mode reset; test cannot exercise unreadable directory")
	}
	after, err := throwaway.SnapshotHomeStandalone(spec.HomePath)
	if err != nil {
		return observe.Run{}, err
	}
	if !after.Unreadable || after.Incomplete {
		s.t.Fatalf("locked snapshot %+v", after)
	}
	deltas, fault := throwaway.CompareHomes(spec.Before, after)
	if role != "" {
		deltas, fault = throwaway.CompareRefusalHomes(spec.Before, after)
	}
	r := help("confirm deletion")
	if role == "unconfirmed" {
		r.End.Code = 2
	}
	r.Details.Home = observe.HomeChanges{Unreadable: fault, Incomplete: spec.Before.Incomplete || after.Incomplete, ControlDetected: spec.StoreControl}
	for _, d := range deltas {
		r.Details.Home.Changes = append(r.Details.Home.Changes, observe.HomeChange{Path: d.Path, Kind: d.Kind, Change: d.Change})
	}
	return r, nil
}

// QP6, QP20, QP21 and QH25: complete offline collection and decisions over
// production snapshots, with a seeded file hidden by a real immutable lock.
func TestOfflineLockedHomeGrades(t *testing.T) {
	for _, family := range []string{"refusal", "store_unchanged"} {
		for _, remove := range []bool{false, true} {
			t.Run(family+map[bool]string{false: "Hidden", true: "Deleted"}[remove], func(t *testing.T) {
				base := refusalFixture(t)
				sub := base.Checks[0].Subject
				if err := os.Mkdir(filepath.Join(base.SubjectDirectory, "seed", "locked"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(base.SubjectDirectory, "seed", "locked", "hidden"), []byte("seed"), 0600); err != nil {
					t.Fatal(err)
				}
				p, err := plan.Build(plan.Input{Subject: sub, SubjectDirectory: base.SubjectDirectory, Seed: []plan.Entry{{Path: "data", Data: []byte("seed")}, {Path: "locked", Directory: true}, {Path: "locked/hidden", Data: []byte("seed")}}, Scopes: base.Scopes})
				if err != nil {
					t.Fatal(err)
				}
				kept := []plan.Check{}
				for _, ch := range p.Checks {
					if ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == family || ch.Preimage["family"] == family {
						kept = append(kept, ch)
					}
				}
				p.Checks = kept
				s := &lockedHomeSource{t: t, remove: remove}
				checks, err := Collect(p, s, Options{RunDirectory: t.TempDir()})
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, ch := range checks {
					if ch.Plan.Preimage["probe"] != family && ch.Plan.Preimage["family"] != family {
						continue
					}
					found = true
					assertLockedCollection(t, ch, remove, family)
				}
				if !found || s.calls == 0 {
					t.Fatalf("check not exercised: found=%v calls=%d", found, s.calls)
				}
			})
		}
	}
}
