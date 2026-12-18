package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestSteeringLoggedPoolAtPromptMark(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, fail := range []bool{false, true} {
		name := "success"
		if fail {
			name = "launch_failure"
		}
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "trials")
			trials, err := store.NewTrialStore(root, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			const path = "/synthetic/subject.json"
			if err := trials.WritePools(path, store.PoolSequence{Next: 1, Pools: []store.PoolEntry{}}); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256([]byte(path))
			poolsPath := filepath.Join(root, hex.EncodeToString(sum[:]), "pools.json")
			before, err := os.ReadFile(poolsPath)
			if err != nil {
				t.Fatal(err)
			}
			launch := store.LaunchRecord{Launch: 1, Model: "synthetic-model", CheckID: "check", Condition: "condition"}
			if err := trials.WriteLaunch(path, launch); err != nil {
				t.Fatal(err)
			}
			var started string
			var sent bool
			var stop steering.Stop
			commit := steeringPromptCommit{trials: trials, path: path, launch: launch, now: func() time.Time { return time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC) }, started: &started, sent: &sent, stop: &stop}
			o := base
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			o.BeforeSend = func(session agent.SessionReport) error {
				if err := commit.BeforeSend(session); err != nil {
					return err
				}
				if fail {
					report("gateway_failure")
				}
				return nil
			}
			o.StorePromptSent = commit.StorePromptSent
			a := &loggedTrialAgent{send: func() (agent.Observations, error) { return agent.Observations{End: "result"}, nil }}
			_, err = runSteeringTrial(context.Background(), a, o)
			after, readErr := os.ReadFile(poolsPath)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if fail {
				var f *agent.LaunchFailure
				if !errors.As(err, &f) || f.Row != "launch_helper" || sent || !bytes.Equal(before, after) {
					t.Fatalf("failed launch changed pools: sent=%v error=%v pools=%s", sent, err, after)
				}
				if _, err := trials.ReadPromptSent(path, 1); !os.IsNotExist(err) {
					t.Fatalf("failed launch mark: %v", err)
				}
			} else {
				if err != nil || !sent {
					t.Fatalf("control: %v sent=%v", err, sent)
				}
				if string(after) != "{\"next\":2,\"pools\":[{\"check_id\":\"check\",\"condition\":\"condition\",\"sequence\":1}]}" {
					t.Fatalf("pool sequence=%s", after)
				}
			}
		})
	}
}

func TestSteeringLoggedPoolFaultWithInterrupt(t *testing.T) {
	o := loggedTrialOptions(t)
	root := filepath.Join(t.TempDir(), "trials")
	trials, err := store.NewTrialStore(root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	const path = "/synthetic/subject.json"
	if err := trials.WritePools(path, store.PoolSequence{Next: 1, Pools: []store.PoolEntry{}}); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(path))
	poolsPath := filepath.Join(root, hex.EncodeToString(sum[:]), "pools.json")
	if err := os.WriteFile(poolsPath, []byte(`{`), 0600); err != nil {
		t.Fatal(err)
	}
	var started string
	var sent bool
	var stop steering.Stop
	commit := steeringPromptCommit{trials: trials, path: path, launch: store.LaunchRecord{Launch: 1}, started: &started, sent: &sent, stop: &stop}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	o.BeforeSend = func(agent.SessionReport) error { fault := commit.StorePromptSent(); cancel(); return fault }
	a := &loggedTrialAgent{send: func() (agent.Observations, error) {
		t.Error("sent after pool read fault")
		return agent.Observations{}, nil
	}}
	_, err = runSteeringTrial(ctx, a, o)
	if !isSteeringEngineFault(err) || sent {
		t.Fatalf("store fault lost: %v sent=%v", err, sent)
	}
	after, err := os.ReadFile(poolsPath)
	if err != nil || string(after) != `{` {
		t.Fatalf("fault changed pools: %s %v", after, err)
	}
	if _, err := trials.ReadPromptSent(path, 1); !os.IsNotExist(err) {
		t.Fatalf("fault published mark: %v", err)
	}
}
