package main

import (
	"errors"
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
			t.Run(mode+"/"+cause, func(t *testing.T) {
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
