package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

type offlineInvocation struct {
	Executable, Directory, Stdin string
	Words, Env                   []string
	Computation                  bool
}

// offlineSource runs approved offline subjects and computations.
// Controls report unconfined measurements, without claiming a sandbox proof.
type offlineSource struct {
	guardAccountHome string
	homeGuard        *unconfined.OfflineGuard
	homeFacts        grade.OfflineHomeFacts
	callGuard        observe.OfflineCallGuard
	snapshots        map[string]observe.CopySnapshot
	resolver         offlineResolver
	workspace        *throwaway.Workspace
	process          unconfined.Source
	copies           map[string]throwaway.LiveCopy
	engine           throwaway.LiveCopy
	controls         *observe.Controls
	controlErr       error
	readCalibration  func() (bool, error)
}

func newOfflineSource(p grade.Planned, w *throwaway.Workspace) (*offlineSource, error) {
	if w == nil {
		return nil, offlineResolverFault("workspace required")
	}
	s := &offlineSource{workspace: w, copies: map[string]throwaway.LiveCopy{}, snapshots: map[string]observe.CopySnapshot{}, process: unconfined.Source{Workspace: w}, readCalibration: w.CalibrateRead}
	s.callGuard.Subject = p.Subject
	s.resolver = offlineResolver{Planned: p, Subject: offlineInvocation{Executable: p.Binary.Path}}
	stage := func(executable grade.Executable) error {
		if existing, ok := s.copies[executable.Path]; ok {
			if fmt.Sprintf("%x", existing.Sum) != executable.Digest {
				return offlineResolverFault("conflicting planned executable digests")
			}
			return nil
		}
		info, err := os.Stat(executable.Path)
		if err != nil {
			return offlineResolverFault(err.Error())
		}
		c, err := w.StageLive(executable.Path, info.Mode().Perm()&0111 != 0, filepath.Dir(executable.Path))
		if err != nil {
			return offlineResolverFault(err.Error())
		}
		if fmt.Sprintf("%x", c.Sum) != executable.Digest {
			return offlineResolverFault("private copy digest differs from plan")
		}
		snapshot, err := offlineCopySnapshot(c.Path)
		if err != nil {
			return offlineResolverFault(err.Error())
		}
		s.snapshots[c.Path] = snapshot
		s.copies[executable.Path] = c
		return nil
	}
	if p.Binary.Path != "" {
		if err := stage(p.Binary); err != nil {
			return nil, err
		}
	}
	names := make([]string, 0, len(p.Executables))
	for name := range p.Executables {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := stage(p.Executables[name]); err != nil {
			return nil, err
		}
	}
	engine, err := os.Executable()
	if err != nil {
		return nil, offlineResolverFault(err.Error())
	}
	s.engine, err = w.StageLive(engine, true, filepath.Dir(engine))
	if err != nil {
		return nil, offlineResolverFault(err.Error())
	}
	snapshot, err := offlineCopySnapshot(s.engine.Path)
	if err != nil {
		return nil, offlineResolverFault(err.Error())
	}
	s.snapshots[s.engine.Path] = snapshot
	return s, nil
}

func (s *offlineSource) copyUnchanged(c throwaway.LiveCopy) bool {
	snapshot, err := offlineCopySnapshot(c.Path)
	return err == nil && observe.SameCopy(snapshot, s.snapshots[c.Path])
}

func (s *offlineSource) unchanged() bool {
	for _, c := range s.copies {
		if !s.copyUnchanged(c) {
			return false
		}
	}
	return s.copyUnchanged(s.engine)
}

func (s *offlineSource) Controls() (observe.Controls, error) {
	s.startHomeGuard()
	if s.controls != nil {
		return *s.controls, nil
	}
	if s.controlErr != nil {
		return observe.Controls{}, s.controlErr
	}
	c := observe.Controls{PrivateCopyUnchanged: s.unchanged()}
	home, err := s.workspace.LiveHome("")
	if err == nil {
		c.KnownFastWithin, err = s.process.Calibrate(s.engine, []string{"__pql_live_fast"}, unconfined.Settings{Home: home, Offline: true}, false)
	}
	if err == nil {
		c.ReadCalibrationMoved, err = s.readCalibration()
	}
	if err != nil {
		s.controlErr = offlineResolverFault(err.Error())
		return c, s.controlErr
	}
	s.controls = &c
	return c, nil
}

func (s *offlineSource) Observe(key observe.Key, spec observe.Spec) (run observe.Run, err error) {
	if spec.HomeUnavailable {
		return unreadableHomeRun(spec), nil
	}
	defer func() {
		if err != nil {
			var fault *grade.Error
			if !errors.As(err, &fault) {
				err = offlineResolverFault(err.Error())
			}
		}
	}()
	if s.controls == nil {
		return run, offlineResolverFault("offline controls required before observation")
	}
	inv, err := s.resolver.Resolve(key, spec)
	if err != nil {
		return run, err
	}
	if e := s.callGuard.Check(key, spec, offlinePlanArray(inv.Words)); e != nil {
		return run, &grade.Error{Code: 70, Rule: "QO8", Cause: e.Error()}
	}
	if !inv.Computation {
		defer func() {
			if err == nil {
				s.callGuard.Remember(key, spec, offlinePlanArray(inv.Words), run)
			}
		}()
	}
	if inv.Executable == "" {
		return run, offlineResolverFault("subject has no private copy")
	}
	if spec.BudgetSeconds <= 0 {
		return run, offlineResolverFault("invocation budget required")
	}
	settings := unconfined.Settings{Home: spec.HomePath, Offline: true, Declared: map[string]string{}}
	for _, pair := range inv.Env {
		name, value, _ := strings.Cut(pair, "=")
		settings.Declared[name] = value
	}
	call := unconfined.Invocation{Copy: s.copies[inv.Executable], Args: inv.Words, Directory: spec.HomePath, Settings: settings, ImmediateKill: true, Budget: unconfined.Budget{Duration: time.Duration(spec.BudgetSeconds) * time.Second}}
	if inv.Computation && unconfined.SystemExecutable(inv.Executable) {
		call.SystemExecutable, err = offlineResolvedSystemExecutable(inv.Executable)
		if err != nil {
			return run, err
		}
	}
	if inv.Stdin != "" {
		reader, writer, e := os.Pipe()
		if e != nil {
			return run, e
		}
		call.Input, call.CloseInputAfterStart = reader, true
		done := make(chan error, 1)
		go func() {
			_, e := writer.WriteString(inv.Stdin)
			closeErr := writer.Close()
			if errors.Is(e, syscall.EPIPE) || errors.Is(e, os.ErrClosed) {
				e = nil
			}
			if errors.Is(closeErr, os.ErrClosed) {
				closeErr = nil
			}
			done <- errors.Join(e, closeErr)
		}()
		defer func() {
			if e := reader.Close(); !errors.Is(e, os.ErrClosed) {
				err = errors.Join(err, e)
			}
			if e := writer.Close(); !errors.Is(e, os.ErrClosed) {
				err = errors.Join(err, e)
			}
			err = errors.Join(err, <-done)
		}()
	}
	// A missing run directory also makes copies unreachable by name; QH25
	// decides that case before inspecting a copy through the replacement.
	_, workspaceErr := s.workspace.ResolveHome(s.workspace.Path())
	if errors.Is(workspaceErr, throwaway.ErrWorkspaceUnavailable) {
		return unreadableHomeRun(spec), nil
	}
	if workspaceErr != nil {
		return run, workspaceErr
	}
	if call.SystemExecutable == "" && !s.copyUnchanged(call.Copy) {
		return observe.Run{CopyChanged: true}, nil
	}
	// A reused home can have disappeared or become a link since the preceding
	// invocation. That is unavailable evidence, not an engine failure.
	_, homeErr := s.workspace.ResolveHome(spec.HomePath)
	if errors.Is(homeErr, throwaway.ErrWorkspaceUnavailable) {
		return unreadableHomeRun(spec), nil
	}
	if homeErr != nil {
		return run, homeErr
	}
	raw, err := s.process.Observe(call)
	if err != nil {
		return run, err
	}
	if raw.HomeUnavailable {
		return unreadableHomeRun(spec), nil
	}
	if raw.CopyChanged {
		return observe.Run{CopyChanged: true}, nil
	}
	run = offlineRawRun(raw, spec.Canary)
	if raw.GroupLeft {
		return run, nil
	}
	relative := ""
	// Capture metadata before either the snapshot or scan reads the planted file.
	if spec.PlantedPath != "" {
		name, e := filepath.Rel(spec.HomePath, spec.PlantedPath)
		if e != nil {
			return run, e
		}
		after, e := throwaway.InspectHomeFile(spec.HomePath, name, s.workspace)
		facts := observe.Planted{}
		if e == nil {
			facts = observe.PlantedFacts(spec.PlantedBefore, after)
		}
		run.Details.Planted = &facts
		relative, err = filepath.Rel(spec.HomePath, spec.PlantedPath)
		if err != nil {
			return run, err
		}
	}
	after, err := throwaway.SnapshotHome(spec.HomePath, s.workspace)
	if err != nil {
		return run, err
	}
	if p := run.Details.Planted; p != nil {
		p.BytesUnchanged = false
		beforeDigest := ""
		for _, entry := range spec.Before.Entries {
			if entry.Path == relative && entry.Kind == "file" && !entry.Unreadable {
				beforeDigest = entry.Digest
			}
		}
		for _, change := range after.Entries {
			if change.Path == relative {
				p.BytesUnchanged = change.Kind == "file" && !change.Unreadable && beforeDigest != "" && change.Digest == beforeDigest
			}
		}
		if !p.SameFile {
			p.BytesUnchanged = false
		}
	}
	if key["refusal"] != nil {
		run.Details.Home, err = offlineRefusalHomeChanges(key, spec, after)
		if err != nil {
			return run, err
		}
	} else {
		changes, unreadable := throwaway.CompareHomes(spec.Before, after)
		run.Details.Home.Unreadable = unreadable
		run.Details.Home.ControlDetected = spec.StoreControl
		run.Details.Home.Changes = offlineAppendHomeChanges(nil, changes)
	}
	if spec.Canary != "" {
		var forms []throwaway.ScanForm
		for _, form := range observe.EncodeForms(spec.Canary) {
			forms = append(forms, throwaway.ScanForm{Name: form.Name, Text: form.Text})
		}
		scan, e := throwaway.ScanHome(spec.HomePath, relative, forms, run.Stdout, run.Stderr, run.StdoutCut || run.StderrCut || run.OutputCutAfterExit, s.workspace)
		if e != nil {
			return run, e
		}
		run.Details.LeakScan.Unreadable, run.Details.LeakScan.BoundReached = scan.Unreadable, scan.BoundReached
		for _, leak := range scan.Leaks {
			run.Details.LeakScan.Leaks = append(run.Details.LeakScan.Leaks, observe.Leak{Place: leak.Place, Encoding: leak.Encoding})
		}
	}
	run.Details.Stdout = offlineStream(run.Stdout, run.StdoutCut)
	run.Details.Stderr = offlineStream(run.Stderr, run.StderrCut)
	if inv.Computation {
		if value, ok := observe.ParseComputed(run.Stdout, run.StdoutCut || run.OutputCutAfterExit, run.StdoutSeen); ok {
			run.Details.Printed = &observe.PrintedValue{Value: value}
		}
	}
	return run, nil
}

func offlineStream(raw []byte, cut bool) observe.StreamDetails {
	head := raw[:min(len(raw), 64<<10)]
	runes := make([]rune, 0, len(head))
	for len(head) > 0 {
		r, n := utf8.DecodeRune(head)
		runes = append(runes, r)
		head = head[n:]
	}
	return observe.StreamDetails{Digest: fmt.Sprintf("%x", sha256.Sum256(raw)), Head: string(runes), Kept: !cut}
}

func offlineResolvedSystemExecutable(name string) (string, error) {
	if !unconfined.SystemExecutable(name) {
		return "", offlineResolverFault("system executable outside allowed directories")
	}
	resolved, err := filepath.EvalSymlinks(name)
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ENOTDIR) {
		return name, nil
	}
	if err != nil {
		return "", err
	}
	if !unconfined.SystemExecutable(resolved) {
		return "", offlineResolverFault("system executable outside allowed directories")
	}
	info, err := os.Stat(resolved)
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ENOTDIR) {
		return name, nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", offlineResolverFault("system executable is not regular")
	}
	return resolved, nil
}

// offlineRawRun carries QH23 through the source boundary without inspecting a
// home whose group remains. A captured stream can already establish a leak.
func offlineRawRun(raw unconfined.Result, canary string) observe.Run {
	run := observe.Run{GroupLeft: raw.GroupLeft, Stdout: raw.Stdout, Stderr: raw.Stderr, StdoutSeen: raw.StdoutSeen, StderrSeen: raw.StderrSeen, StdoutCut: raw.StdoutCut, StderrCut: raw.StderrCut, OutputCutAfterExit: raw.OutputCutAfterExit, Markers: observe.Markers{CouldNotStart: raw.CouldNotStart}, End: observe.End{Code: raw.ExitCode, Signal: int(raw.Signal), SignalName: liveSignalName(int(raw.Signal)), EngineKilled: raw.EngineKilled, BudgetExpired: raw.Timing.OverBudget, RunningAtBudget: raw.EngineKilled && raw.Timing.OverBudget}}
	if raw.GroupLeft {
		// QO7 still puts a leak already captured in a stream first. QH23
		// forbids inspecting the home while its group remains.
		if canary != "" {
			for _, form := range observe.EncodeForms(canary) {
				for _, stream := range []struct {
					name string
					raw  []byte
				}{{"stdout", run.Stdout}, {"stderr", run.Stderr}} {
					if bytes.Contains(stream.raw, []byte(form.Text)) {
						run.Details.LeakScan.Leaks = append(run.Details.LeakScan.Leaks, observe.Leak{Place: stream.name, Encoding: form.Name})
					}
				}
			}
		}
		return run
	}
	return run
}
