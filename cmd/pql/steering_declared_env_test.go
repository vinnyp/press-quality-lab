package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSteeringDeclaredCredentialHelper(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "claude")
	suitebuild.Build(t, "cmd/pql/testdata/claude-helper-env", "", binary)
	helper := buildPQL(t)
	f := newClaudeLaunchFixture(t, binary, helper, "", nil)
	trials, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	description, err := (steeringLiveAgent{copy: f.agent.copy, credential: "synthetic-claude-credential"}).description(commandOptions{}, grade.Planned{StatedPlan: strictjson.Object{"steering": strictjson.Object{"model": "synthetic-model", "credential": strictjson.Object{"env": "SYNTHETIC_DECLARED_CLAUDE", "kind": "subscription"}}}}, f.agent.workspace, trials)
	if err != nil {
		t.Fatal(err)
	}
	driver, ok := description.Agent.(*steeringClaude)
	if !ok {
		t.Fatal("description did not provide the live Claude driver")
	}
	f.agent = driver
	f.agent.command = helper
	t.Cleanup(func() {
		if err := f.agent.Stop(); err != nil {
			t.Error(err)
		}
	})
	f.options.Hello = make(chan struct{})
	f.options.Socket = filepath.Join(t.TempDir(), "unused.sock")
	f.options.Token = "synthetic-trial-token"
	f.options.BuildID = "synthetic-build"
	f.options.FrameBytes = 2097152
	var mu sync.Mutex
	var observed []byte
	f.agent.streamObserve = func(channel string, raw []byte) {
		if channel == "stdout" {
			mu.Lock()
			observed = append(observed, raw...)
			mu.Unlock()
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err = f.agent.Launch(ctx, f.options)
	var failure *agent.LaunchFailure
	if !errors.As(err, &failure) || failure.Row != "launch_helper" {
		t.Fatalf("helper refusal classification: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	var report struct {
		Args       []string
		Code       int
		Diagnostic string
	}
	if err := json.Unmarshal(observed, &report); err != nil {
		t.Fatal("helper report missing", err)
	}
	at := slices.Index(report.Args, "--credential-env")
	if at < 0 || at+1 >= len(report.Args) || report.Args[at+1] != "SYNTHETIC_DECLARED_CLAUDE" {
		t.Fatal("declared variable argument missing", report.Args)
	}
	if slices.Contains(report.Args, "synthetic-claude-credential") {
		t.Fatal("helper received the credential value")
	}
	if report.Code != 70 || !strings.Contains(report.Diagnostic, "Claude credential variable in helper environment") {
		t.Fatal("declared variable was not refused", report.Code)
	}
	f.cleaned(t)
}
