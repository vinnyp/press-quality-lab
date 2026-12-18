//go:build scripted

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/store"
)

// QL58, QL59: each numbered usage condition has a valid scripted control.
func TestScriptedSteeringUsage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	root, err := store.ApplicationSupportRoot()
	if err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(root, "steering")
	if err := os.MkdirAll(live, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, "alias")
	if err := os.Symlink(live, alias); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(home, "dangling")
	if err := os.Symlink(filepath.Join(live, "not_created"), dangling); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(live, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	deepAlias := filepath.Join(home, "deep_alias")
	if err := os.Symlink(filepath.Join(live, "nested"), deepAlias); err != nil {
		t.Fatal(err)
	}
	base := []string{"--mode", "live", "--scope", "steering", "--agent", "scripted", "--agent-script", "agent.json", "--trial-store", filepath.Join(home, "trials")}
	for _, row := range []struct {
		name string
		args []string
		rule string
	}{
		{"control", base, ""},
		{"conformance_control", []string{"--mode", "live", "--scope", "conformance"}, ""},
		{"offline_control", []string{"--mode", "offline", "--scope", "conformance"}, ""},
		{"replay_control", []string{"--mode", "replay", "--scope", "conformance", "--replay-from", "set"}, ""},
		{"missing_script", append(append([]string{}, base[:6]...), base[8:]...), "QL58"},
		{"missing_agent", append(append([]string{}, base[:4]...), base[6:]...), "QL58"},
		{"destructive_steering", append(append([]string{}, base...), "--scope", "destructive+steering"), "QL1"},
		{"compare_steering", append(append([]string{}, base...), "--scope", "compare+steering"), "QL1"},
		{"offline_agent_mode", append(append([]string{}, base...), "--mode", "offline", "--scope", "conformance"), "QL1"},
		{"replay_agent_mode", append(append([]string{}, base...), "--mode", "replay", "--scope", "conformance", "--replay-from", "set"), "QL1"},
		{"offline_cap", []string{"--mode", "offline", "--steering-cap", "1"}, "QL1"},
		{"replay_cap", []string{"--mode", "replay", "--replay-from", "set", "--steering-cap", "1"}, "QL1"},
		{"clock_control", []string{"--mode", "live", "--seam", "clock=2026-12-13T00:00:00Z"}, ""},
		{"invalid_clock", []string{"--mode", "live", "--seam", "clock=2026-12-13T00:00:00.1Z"}, "QL58"},
		{"invalid_live_agent_seam", []string{"--mode", "live", "--seam", "live-agent=available"}, "QL58"},
		{"live_agent_seam_control", []string{"--mode", "live", "--seam", "live-agent=none"}, ""},
		{"plan_control", append(append([]string{}, base...), "--plan-only"), ""},
		{"missing_store", base[:8], "QL58"},
		{"wrong_agent", append(append([]string{}, base...), "--agent", "other"), "QL58"},
		{"orphan_script", []string{"--mode", "live", "--scope", "steering", "--agent-script", "agent.json"}, "QL58"},
		{"orphan_store", []string{"--mode", "live", "--scope", "steering", "--trial-store", "trials"}, "QL58"},
		{"conformance_agent", append(append([]string{}, base...), "--scope", "conformance"), "QL58"},
		{"live_root", append(append([]string{}, base...), "--trial-store", live), "QL58"},
		{"live_descendant", append(append([]string{}, base...), "--trial-store", filepath.Join(live, "missing", "trials")), "QL58"},
		{"live_link", append(append([]string{}, base...), "--trial-store", alias), "QL58"},
		{"live_link_descendant", append(append([]string{}, base...), "--trial-store", filepath.Join(alias, "missing", "trials")), "QL58"},
		{"dangling_link", append(append([]string{}, base...), "--trial-store", dangling), "QL58"},
		{"link_parent", append(append([]string{}, base...), "--trial-store", deepAlias+"/.."), "QL58"},
		{"sibling_control", append(append([]string{}, base...), "--trial-store", live+"_scripted"), ""},
		{"no_agent_plan", []string{"--mode", "live", "--scope", "steering", "--plan-only"}, ""},
		{"live_agent_control", []string{"--mode", "live", "--scope", "steering"}, ""},
		{"live_agent_mixed_control", []string{"--mode", "live", "--scope", "conformance+steering"}, ""},
		{"no_agent", []string{"--mode", "live", "--scope", "steering", "--seam", "live-agent=none"}, "QL1"},
		{"bad_cap", append(append([]string{}, base...), "--steering-cap", "1.0"), "QL58"},
		{"zero_cap_control", append(append([]string{}, base...), "--steering-cap", "0"), ""},
		{"fraction_cap_control", append(append([]string{}, base...), "--steering-cap", "0.01"), ""},
		{"cap_no_steering", []string{"--mode", "live", "--steering-cap", "1"}, "QL58"},
		{"record_steering", append(append([]string{}, base...), "--record-to", "set"), "QL58"},
		{"record_mixed_control", append(append([]string{}, base...), "--scope", "conformance+steering", "--record-to", "set"), ""},
		{"offline_flags", append(append([]string{}, base...), "--mode", "offline"), "QL1"},
		{"replay_flags", append(append([]string{}, base...), "--mode", "replay"), "QL1"},
	} {
		t.Run(row.name, func(t *testing.T) {
			cmd := collectionCommand("grade", nil)
			if err := cmd.ParseFlags(row.args); err != nil {
				t.Fatal(err)
			}
			value := func(name string) string {
				v, e := cmd.Flags().GetString(name)
				if e != nil {
					t.Fatal(e)
				}
				return v
			}
			planOnly, e := cmd.Flags().GetBool("plan-only")
			if e != nil {
				t.Fatal(e)
			}
			seams, e := cmd.Flags().GetStringArray("seam")
			if e != nil {
				t.Fatal(e)
			}
			result := &grade.Result{}
			err := validateLiveFlags(cmd, commandOptions{Mode: value("mode"), ReplayFrom: value("replay-from"), Agent: value("agent"), AgentScript: value("agent-script"), TrialStore: value("trial-store"), SteeringCap: value("steering-cap"), PlanOnly: planOnly, Seams: seams}, value("scope"), result)
			if row.rule == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var refusal *rejectionError
			if !errors.As(err, &refusal) || refusal.code != 2 || refusal.rule != row.rule || refusal.cause != "mode_usage" || result.Refusal["rule"] != row.rule {
				t.Fatalf("refusal=%v report=%v", err, result.Refusal)
			}
		})
	}
}
