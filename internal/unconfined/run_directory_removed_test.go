package unconfined

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFirstStartPublicationRefused(t *testing.T) {
	for _, refuse := range []bool{false, true} {
		t.Run(map[bool]string{false: "Control", true: "Refused"}[refuse], func(t *testing.T) {
			w := workspace(t)
			shell := shellFixture(t)
			copy, err := w.StageLive(shell, true, filepath.Dir(shell))
			if err != nil {
				t.Fatal(err)
			}
			home, err := w.LiveHome("")
			if err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(t.TempDir(), "started")
			if refuse {
				if err := os.WriteFile(filepath.Join(w.Path(), ".process-pending"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			source := Source{Workspace: w, KnownFastWithin: true}
			result, err := source.Observe(Invocation{Copy: copy, Args: []string{"-c", `printf ready > "$1"; printf control`, "subject", marker}, Settings: Settings{Home: home}, Budget: Budget{Duration: time.Second}, ImmediateKill: true})
			if refuse {
				if !errors.Is(err, os.ErrExist) || result.PID != 0 || !result.Started.IsZero() {
					t.Fatalf("pre-start result %+v: %v", result, err)
				}
				if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("subject started: %v", err)
				}
				return
			}
			if err != nil || string(result.Stdout) != "control" || result.ExitCode != 0 {
				t.Fatalf("control %+v: %v", result, err)
			}
			data, err := os.ReadFile(marker)
			if err != nil || string(data) != "ready" {
				t.Fatalf("control marker %q: %v", data, err)
			}
		})
	}
}

func TestRelayFirstStartPublicationRefused(t *testing.T) {
	for _, refuse := range []bool{false, true} {
		t.Run(map[bool]string{false: "Control", true: "Refused"}[refuse], func(t *testing.T) {
			checked := relayStub(t)
			if refuse {
				if err := os.WriteFile(filepath.Join(checked.workspace.Path(), ".process-pending"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			client, err := startRelay(context.Background(), checked, relayConfig("good"), time.Now(), &relayMemory{}, relayTestMask{}, relayTestBind)
			if client != nil {
				t.Cleanup(func() {
					if err := client.Abort(); err != nil {
						t.Error(err)
					}
				})
			}
			if refuse {
				if !errors.Is(err, os.ErrExist) || client != nil {
					t.Fatalf("pre-start relay %v: %v", client, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if client.Port() != 12345 {
				t.Fatalf("control port %d", client.Port())
			}
			if _, err := client.Stop(context.Background()); err != nil {
				t.Fatal(err)
			}
			requireGroupGone(t, client)
		})
	}
}
