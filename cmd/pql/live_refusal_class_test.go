package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

// QL59: a relay refusal from the source hook is a QL29 refusal with exit 70 in
// a live grade as in a replay grade, so grade does not call it an engine
// fault and drops LS34's steering lines.
func TestLiveSourceClassifiesRelayRefusalInEveryMode(t *testing.T) {
	savedLive, savedReplay := newLiveSource, newReplaySource
	t.Cleanup(func() { newLiveSource, newReplaySource = savedLive, savedReplay })
	for _, mode := range []string{"live", "replay"} {
		for _, cause := range []string{"relay_bind", "copy_changed"} {
			t.Run(mode+"_"+cause, func(t *testing.T) {
				detail := errors.New("synthetic relay detail")
				fail := &unconfined.RelayRefusal{Cause: cause, Err: detail}
				newLiveSource = func(commandOptions, grade.Planned, *throwaway.Workspace, *record.Masker, *unconfined.CheckedRelay) (observe.LiveSource, func() error, error) {
					return nil, nil, errors.Join(fail, errors.New("cleanup"))
				}
				newReplaySource = func(commandOptions, grade.Planned, *throwaway.Workspace, *record.Masker, *unconfined.CheckedRelay, *recording.ReplaySet) (observe.LiveSource, func() error, error) {
					return nil, nil, errors.Join(fail, errors.New("cleanup"))
				}
				var d grade.Dependencies
				prepareLiveDependencies(commandOptions{Mode: mode}, &d)
				_, _, err := d.LiveSource(grade.Planned{}, nil, nil)
				var classified *grade.Error
				if !errors.As(err, &classified) || classified.Code != 70 || classified.Rule != "QL29" || classified.Cause != cause {
					t.Fatalf("not a QL29 %s refusal: %v", cause, err)
				}
				if !errors.Is(err, detail) {
					t.Fatalf("lost cause: %v", err)
				}
			})
		}
	}
	if err := classifyRelayRefusal(nil); err != nil {
		t.Fatal(err)
	}
	other := errors.New("not a refusal")
	if classifyRelayRefusal(other) != other {
		t.Fatal("a plain error was wrapped")
	}
}

// StubLiveSourceRefusal makes the live source hook fail the way the relay
// start does: a relay refusal joined with its cleanup error. A test binary has
// no sibling relay executable, so the relay preflight is replaced with a fixed
// digest; the source hook is the seam under test.
func StubLiveSourceRefusal(cause string) (restore func()) {
	savedSource, savedDependencies := newLiveSource, collectionDependencies
	newLiveSource = func(commandOptions, grade.Planned, *throwaway.Workspace, *record.Masker, *unconfined.CheckedRelay) (observe.LiveSource, func() error, error) {
		return nil, nil, errors.Join(&unconfined.RelayRefusal{Cause: cause, Err: errors.New("synthetic relay detail")}, errors.New("synthetic cleanup"))
	}
	collectionDependencies = func(o commandOptions) grade.Dependencies {
		d := savedDependencies(o)
		d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
			return strings.Repeat("ab", 32), func() (bool, error) { return false, nil }, nil
		}
		return d
	}
	return func() { newLiveSource, collectionDependencies = savedSource, savedDependencies }
}
