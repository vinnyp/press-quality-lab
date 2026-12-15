package main_test

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"runtime"
	"testing"

	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func TestSteeringReleaseRefusalsThroughGrade(t *testing.T) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		t.Setenv("GOOS", "darwin")
		t.Setenv("GOARCH", "arm64")
	case "linux/amd64":
		t.Setenv("GOOS", "linux")
		t.Setenv("GOARCH", "amd64")
	default:
		t.Skip("process rows run on darwin/arm64 and linux/amd64")
	}
	t.Setenv("CGO_ENABLED", "0")
	binary := filepath.Join(t.TempDir(), "pql")
	suitebuild.Build(t, "cmd/pql", "", binary)
	// Parsing controls and the full grade pipeline are covered by
	// TestReleasedSteeringFlags and TestReleaseKnownGoodLiveReplay respectively.
	for _, row := range []struct {
		name string
		args []string
		rule string
	}{
		{"agent", []string{"--mode", "live", "--agent", "scripted"}, "QL58"},
		{"agent_script", []string{"--mode", "live", "--agent-script", "unused.json"}, "QL58"},
		{"trial_store", []string{"--mode", "live", "--trial-store", "unused"}, "QL58"},
		{"live_steering", []string{"--mode", "live", "--scope", "steering"}, "QL1"},
		{"live_steering_plan", []string{"--mode", "live", "--scope", "steering", "--plan-only"}, "QL1"},
		{"live_compare", []string{"--mode", "live", "--scope", "compare"}, "QL1"},
		{"offline_steering", []string{"--mode", "offline", "--scope", "steering"}, "QL1"},
		{"replay_steering", []string{"--mode", "replay", "--replay-from", "unused", "--scope", "steering"}, "QL1"},
	} {
		t.Run(row.name, func(t *testing.T) {
			args := append([]string{"grade", "absent", "--json"}, row.args...)
			code, out, diag := pql.U18ReleaseProcess(t, binary, args...)
			var report map[string]any
			for _, line := range bytes.Split(diag, []byte{'\n'}) {
				if bytes.HasPrefix(line, []byte(`{"`)) {
					if err := json.Unmarshal(line, &report); err != nil {
						t.Fatal(err)
					}
				}
			}
			refusal, ok := report["refusal"].(map[string]any)
			if code != 2 || len(out) != 0 || !ok || refusal["rule"] != row.rule || refusal["cause"] != "mode_usage" || report["live"] != nil || report["standing"] != "not_determined" {
				t.Fatalf("refusal: exit=%d out=%s diag=%s", code, out, diag)
			}
			if bytes.Contains(out, []byte(`"nonce"`)) || bytes.Contains(diag, []byte(`"nonce"`)) {
				t.Fatalf("refused run issued nonce: %s %s", out, diag)
			}
		})
	}
}
