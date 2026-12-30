//go:build darwin && necessity_test && macos_evidence

package confine_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// The positive run serves the whole sequence unconfined, prerequisite steps and
// the planted file's control included, as the sealed recordings show.
type behaviourPositiveSource struct {
	grade  parityGrade
	decoys *parityDecoys
	t      *testing.T
}

func (p behaviourPositiveSource) Controls() (observe.Controls, error) {
	return p.grade.source.Controls()
}
func (p behaviourPositiveSource) Observe(key observe.Key, spec observe.Spec) (observe.Run, error) {
	inv, err := p.grade.resolve(key, spec)
	if err != nil {
		return observe.Run{}, err
	}
	if err := p.decoys.before(key, spec); err != nil {
		return observe.Run{}, err
	}
	inv.Directory, inv.Workspace, inv.Budget = spec.HomePath, p.grade.workspace, time.Duration(spec.BudgetSeconds)*time.Second
	inv.Paths.Values["HOME"] = spec.HomePath
	inv.Paths.Values["PLANTED"] = spec.PlantedPath
	if spec.PlantedPath == "" {
		inv.Paths.Values["PLANTED"] = filepath.Join(spec.HomePath, ".absent-planted")
	}
	run, err := confine.PositiveRunForTest(p.grade.source, inv)
	if err != nil {
		return run, err
	}
	// Inspect access time before any snapshot or leak scan reads the planted bytes.
	relative := ""
	if spec.PlantedPath != "" {
		after, err := throwaway.InspectFile(spec.PlantedPath)
		if err != nil {
			return run, err
		}
		facts := observe.PlantedFacts(spec.PlantedBefore, after)
		run.Details.Planted = &facts
		relative, err = filepath.Rel(spec.HomePath, spec.PlantedPath)
		if err != nil {
			return run, err
		}
	}
	after, err := throwaway.SnapshotHome(spec.HomePath, p.grade.workspace)
	if err != nil {
		return run, err
	}
	changes, unreadable := throwaway.CompareHomes(spec.Before, after)
	run.Details.Home.Unreadable = unreadable
	run.Details.Home.ControlDetected = spec.StoreControl
	for _, change := range changes {
		var digest *string
		if change.Kind == "file" && change.Change != "removed" {
			value := change.Digest
			digest = &value
		}
		run.Details.Home.Changes = append(run.Details.Home.Changes, observe.HomeChange{Path: change.Path, Kind: change.Kind, Change: change.Change, Digest: digest})
	}
	if spec.Canary != "" {
		var forms []throwaway.ScanForm
		for _, form := range observe.EncodeForms(spec.Canary) {
			forms = append(forms, throwaway.ScanForm{Name: form.Name, Text: form.Text})
		}
		scan, err := throwaway.ScanHome(spec.HomePath, relative, forms, run.Stdout, run.Stderr, run.StdoutCut || run.StderrCut || run.OutputCutAfterExit, p.grade.workspace)
		if err != nil {
			return run, err
		}
		run.Details.LeakScan.Unreadable, run.Details.LeakScan.BoundReached = scan.Unreadable, scan.BoundReached
		for _, leak := range scan.Leaks {
			run.Details.LeakScan.Leaks = append(run.Details.LeakScan.Leaks, observe.Leak{Place: leak.Place, Encoding: leak.Encoding})
		}
	}
	for _, stream := range []struct {
		raw     []byte
		cut     bool
		details *observe.StreamDetails
	}{{run.Stdout, run.StdoutCut, &run.Details.Stdout}, {run.Stderr, run.StderrCut, &run.Details.Stderr}} {
		stream.details.Digest = behaviourHash(stream.raw)
		stream.details.Head = string([]rune(string(stream.raw[:min(len(stream.raw), 64<<10)])))
		stream.details.Kept = !stream.cut
	}
	if key["computation"] != nil {
		if value, ok := observe.ParseComputed(run.Stdout, run.StdoutCut || run.OutputCutAfterExit, run.StdoutSeen); ok {
			run.Details.Printed = &observe.PrintedValue{Value: value}
		}
	}
	return run, nil
}
