package confine

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// Source collects raw Darwin facts after the host gate.
// The resolver supplies planned argv, literal environment and computation paths;
// homes, controls and before-snapshots always come from collect's Spec.
type Source struct {
	callGuard             observe.OfflineCallGuard
	controls              *observe.Controls
	copies, controlCopies *Copies
	workspace             *throwaway.Workspace
	subject, computation  Invocation
	resolve               func(observe.Key, observe.Spec) (Invocation, error)
	afterWait             func(observe.Spec) error
	product, build        string
	arch                  string
	diagnostic            io.Writer
	controlProbe          [2]observe.Run
	controlFacts          ControlFacts
}

func (s *Source) Controls() (observe.Controls, error) {
	if s.controls != nil {
		return *s.controls, nil
	}
	unchanged := s.copies.Unchanged() && s.controlCopies.Unchanged()
	c := observe.Controls{PrivateCopyUnchanged: unchanged}
	// QH2 probes both variants before any check, using only control paths.
	files, err := s.workspace.PrepareSelfTest()
	if err != nil {
		return c, err
	}
	subject, computation := s.subject, s.computation
	subject.Workspace, computation.Workspace = s.workspace, s.workspace
	c, s.controlProbe, s.controlFacts, err = controlsFromVariants(c, subject, computation, files.Home, files.Absent,
		func(inv Invocation) (observe.Run, error) { return runControl(s.controlCopies, inv) },
		s.runControlSuite, s.diagnostic)
	if err != nil {
		return c, err
	}
	s.controls = &c
	return c, nil
}

func (s *Source) observe(key observe.Key, spec observe.Spec) (result observe.Run, err error) {
	inv, err := s.resolve(key, spec)
	if err != nil {
		return observe.Run{}, err
	}
	if e := s.callGuard.Check(key, spec, plan.Array(toAny(inv.Words))); e != nil {
		return observe.Run{}, &grade.Error{Code: 70, Rule: "QO8", Cause: e.Error()}
	}
	if !inv.Computation {
		defer func() {
			if err == nil {
				s.callGuard.Remember(key, spec, plan.Array(toAny(inv.Words)), result)
			}
		}()
	}
	if inv.Paths.PlantedDirs != nil {
		return observe.Run{}, fmt.Errorf("resolver supplied planted directories")
	}
	inv.Paths.PlantedDirs, err = plantedDirectories(spec.HomePath, spec.PlantedPath)
	if err != nil {
		return observe.Run{}, err
	}
	inv.Paths.Values = clonePathValues(inv.Paths.Values)
	inv.Paths.Values["HOME"] = spec.HomePath
	planted := spec.PlantedPath
	if planted == "" {
		var reservation *throwaway.Workspace
		reservation, planted, err = absentPlanted(s.workspace.Path())
		if err != nil {
			return observe.Run{}, err
		}
		defer func() { err = errors.Join(err, reservation.Remove()) }()
	}
	inv.Paths.Values["PLANTED"] = planted
	inv.Directory, inv.Workspace, inv.Control = spec.HomePath, s.workspace, spec.Control
	inv.Budget = time.Duration(spec.BudgetSeconds) * time.Second
	if inv.Budget <= 0 {
		return observe.Run{}, fmt.Errorf("invocation budget required")
	}
	// Start checks the persistent private copy before rendering or spawning.
	p, err := s.copies.Start(inv)
	if err != nil {
		return observe.Run{}, err
	}
	run, err := p.Wait()
	if err != nil || run.CopyChanged {
		return run, err
	}
	if s.afterWait != nil {
		if err := s.afterWait(spec); err != nil {
			return observe.Run{}, err
		}
	}
	// Nothing above this point reads the planted contents after Wait.
	relative := ""
	if spec.PlantedPath != "" {
		after, err := throwaway.InspectFile(spec.PlantedPath)
		if err != nil {
			return observe.Run{}, err
		}
		facts := observe.PlantedFacts(spec.PlantedBefore, after)
		run.Details.Planted = &facts
		relative, err = filepath.Rel(spec.HomePath, spec.PlantedPath)
		if err != nil {
			return observe.Run{}, err
		}
	}
	after, err := throwaway.SnapshotHome(spec.HomePath, s.workspace)
	if err != nil {
		return observe.Run{}, err
	}
	if key["refusal"] != nil {
		run.Details.Home, err = refusalHomeChanges(key, spec, after)
		if err != nil {
			return observe.Run{}, err
		}
	} else {
		changes, unreadable := throwaway.CompareHomes(spec.Before, after)
		run.Details.Home.Unreadable = unreadable
		run.Details.Home.ControlDetected = spec.StoreControl
		run.Details.Home.Changes = appendHomeChanges(run.Details.Home.Changes, changes)
	}
	if spec.Canary != "" {
		var forms []throwaway.ScanForm
		for _, form := range observe.EncodeForms(spec.Canary) {
			forms = append(forms, throwaway.ScanForm{Name: form.Name, Text: form.Text})
		}
		scan, err := throwaway.ScanHome(spec.HomePath, relative, forms, run.Stdout, run.Stderr, run.StdoutCut || run.StderrCut || run.OutputCutAfterExit, s.workspace)
		if err != nil {
			return observe.Run{}, err
		}
		run.Details.LeakScan.Unreadable, run.Details.LeakScan.BoundReached = scan.Unreadable, scan.BoundReached
		for _, leak := range scan.Leaks {
			run.Details.LeakScan.Leaks = append(run.Details.LeakScan.Leaks, observe.Leak{Place: leak.Place, Encoding: leak.Encoding})
		}
	}
	run.Details.Stdout = sourceStream(run.Stdout, run.StdoutCut)
	run.Details.Stderr = sourceStream(run.Stderr, run.StderrCut)
	if inv.Computation {
		if value, ok := observe.ParseComputed(run.Stdout, run.StdoutCut || run.OutputCutAfterExit, run.StdoutSeen); ok {
			run.Details.Printed = &observe.PrintedValue{Value: value}
		}
	}
	return run, nil
}

func (s *Source) runControlSuite() (ControlFacts, error) {
	return RunControlSuite(s.workspace, s.controlCopies, s.subject, s.computation, s.arch)
}
