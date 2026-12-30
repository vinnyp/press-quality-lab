package collect

import (
	"path/filepath"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func (s *homeSource) checkComputationSeed(ch plan.Check) error {
	seed := homeText(ch.Subject["seed"])
	if seed == "" {
		return nil
	}
	name := s.options.SeedDirectory
	if name == "" {
		name = filepath.Join(s.directory, seed)
	}
	snapshot, err := throwaway.SnapshotSeed(name)
	if err != nil || snapshot.Unreadable || snapshot.Incomplete {
		return &plan.Fault{Rule: "QA4", Cause: "seed cannot be read after computation"}
	}
	entries := make([]plan.Entry, 0, len(snapshot.Entries))
	for _, e := range snapshot.Entries {
		entries = append(entries, plan.Entry{Path: e.Path, Directory: e.Kind == "directory", Digest: e.Digest})
	}
	actual, err := plan.SeedDigest(entries)
	if err != nil {
		return err
	}
	expected, err := plan.SeedDigest(ch.Seed)
	if err != nil {
		return err
	}
	if actual != expected {
		return &plan.Fault{Rule: "QA4", Cause: "seed changed by computation"}
	}
	return nil
}
