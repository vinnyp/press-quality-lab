//go:build scripted

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestLiveClaudeDescription(t *testing.T) {
	trials, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	copy := store.ClaudeCodeCopy{Path: "/synthetic/copied/claude", Digest: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
	description, err := (steeringLiveAgent{credential: "synthetic-claude-key", copy: copy}).description(commandOptions{Mode: "live", Seams: []string{"trial-timeout=1"}}, grade.Planned{StatedPlan: plan.Object{"steering": plan.Object{"model": "claude-sonnet-5-5", "claude_code": plan.Object{"path": "/synthetic/installed/claude", "version": "2.1.346 (Claude Code)"}}}}, nil, trials)
	if err != nil {
		t.Fatal(err)
	}
	driver, ok := description.Agent.(*steeringClaude)
	if !ok {
		t.Fatal("live driver missing")
	}
	helper, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if driver.command != helper || !reflect.DeepEqual(driver.arguments, []string{"__pql_gateway"}) || driver.copy != copy || driver.model != "claude-sonnet-5-5" || driver.timeout != time.Second || !driver.ContainsClaudeCredential("synthetic-claude-key") {
		t.Fatal("live driver construction lost its inputs")
	}
	if description.Name != "claude-code" || description.Tier != "live" || string(description.RawSampling) != "null" || description.Sampling != nil || description.ClaudeCodeVersion == nil || *description.ClaudeCodeVersion != "2.1.346 (Claude Code)" || description.ClaudeCode == nil || *description.ClaudeCode != copy || description.BuildID == "" || description.Transcript == nil {
		t.Fatal("live description lost stored fields")
	}
}
