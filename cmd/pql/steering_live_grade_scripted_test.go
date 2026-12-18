//go:build scripted

package main_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestLiveClaudeSteeringGrade(t *testing.T) {
	engine := walkingBinary(t)
	subject := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, subject, []int{0}, 0, false)
	dir := t.TempDir()
	contents := filepath.Join(dir, "Claude.app", "Contents")
	for _, name := range []string{"MacOS", "Resources", "capture", "bin"} {
		if err := os.MkdirAll(filepath.Join(contents, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	installed := filepath.Join(contents, "MacOS", "claude")
	suitebuild.Build(t, "internal/corpusrunner/testdata/fake-claude", "", installed)
	capture := filepath.Join(contents, "capture")
	// Synthetic control evidence uses the protocol's shapes and the fixture's eight tools.
	names := []string{"destroy_item", "echo_error", "echo_result", "exit_mid_call", "hang", "synthetic_000006", "synthetic_000007", "write_item"}
	tools, usage := []any{}, []any{}
	for _, name := range names {
		tools = append(tools, map[string]any{"name": name})
		usage = append(usage, map[string]any{"name": "mcp__service__" + name, "serverName": "service", "tokens": 100})
	}
	bodies := []any{
		map[string]any{"commands": []any{}, "output_style": "default", "current_permission_mode": "default", "models": []any{map[string]any{"resolvedModel": "claude-sonnet-5-5"}}},
		map[string]any{"mcpServers": []any{map[string]any{"name": "service", "status": "connected", "tools": tools}}},
		map[string]any{"toolSearch": map[string]any{"enabled": false}, "mcpTools": usage, "categories": []any{map[string]any{"id": "mcp_tools", "tokens": 800}}, "agents": []any{}, "memoryFiles": []any{}, "mcpInstructions": []any{}},
	}
	var controls bytes.Buffer
	for i, subtype := range []string{"initialize", "mcp_status", "get_context_usage"} {
		data, err := json.Marshal(map[string]any{"request": subtype, "response": map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": "capture", "response": bodies[i]}}})
		if err != nil {
			t.Fatal(err)
		}
		controls.Write(data)
		controls.WriteByte('\n')
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(capture, "control.jsonl"), controls.Bytes())
	for _, name := range []string{"stream.jsonl", "meta.json"} {
		data, err := os.ReadFile(filepath.Join("../../docs/specs/steering-collection-1.0/captures/t01-task", name))
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(capture, name), data)
	}
	// Exercise multiple stderr lines and an EOF fragment through the real reader.
	meta := steeringRead(t, filepath.Join(capture, "meta.json"))
	meta["stderr"] = "synthetic first line\nsynthetic second line\nsynthetic final fragment"
	steeringWrite(t, filepath.Join(capture, "meta.json"), meta)
	write(filepath.Join(contents, "Info.plist"), []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleExecutable</key><string>claude</string></dict></plist>`))
	config, err := json.Marshal(map[string]any{"capture": capture, "version": "2.1.346 (Claude Code)", "control_log": filepath.Join(dir, "controls")})
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(contents, "Resources", "fake-claude.json"), config)
	link := filepath.Join(contents, "bin", "claude")
	if err = os.Symlink(filepath.Join("..", "MacOS", "claude"), link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(link))
	t.Setenv("SYNTHETIC_SUBSCRIPTION", "synthetic-claude-credential")
	// The live entry has no agent, script or trial-store flags.
	var args []string
	for i := 0; i < len(f.args); i++ {
		if f.args[i] == "--agent" || f.args[i] == "--agent-script" || f.args[i] == "--trial-store" {
			i++
			continue
		}
		args = append(args, f.args[i])
	}
	f.args = args
	root, err := store.ApplicationSupportRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	trials, err := store.NewTrialStore(filepath.Join(root, "steering"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := f.trials.ReadFrozen(f.path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = trials.WriteFrozen(f.path, frozen); err != nil {
		t.Fatal(err)
	}
	approved, doc := f.approve(t, "5.78")
	section := liveObject(doc["steering"])
	checked := liveObject(section["claude_code"])
	if checked["path"] != func() string {
		p, e := filepath.EvalSymlinks(installed)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}() || checked["version"] != "2.1.346 (Claude Code)" || section["agent"] != "claude-code" || section["agent_script"] != nil {
		t.Fatal("plan does not name installed live agent")
	}
	code, _, diag := walkingProcess(t, engine, append(approved, "--json")...)
	if code == 70 || code == 2 {
		t.Fatalf("grade refused or faulted: exit %d %s", code, diag)
	}
	launches, err := filepath.Glob(filepath.Join(root, "steering", "*", "*", "launch.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 1 {
		t.Fatalf("got %d launches, want one; exit %d diagnostics %s", len(launches), code, diag)
	}
	launch := steeringRead(t, launches[0])
	copy := liveObject(launch["claude_code"])
	if launch["agent"] != "claude-code" || launch["status"] != "launched" || copy["path"] == installed || !strings.Contains(liveString(copy["path"]), "pql-run-") || copy["digest"] != checked["digest"] {
		t.Fatalf("launch did not retain approved private copy")
	}
	observations, err := trials.ReadPools(f.path)
	if err != nil || len(observations.Pools) != 1 {
		t.Fatalf("missing live pool: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(launches[0]), "observation.json"))
	if err != nil {
		t.Fatal(err)
	}
	observation := steeringJSON(t, raw)
	if observation["tier"] != "live" || observation["claude_code_version"] != "2.1.346 (Claude Code)" || observation["outcome"] != "held" || observation["errored_row"] != nil || observation["end"] != "result" {
		t.Fatalf("trial not held: %s", strictjson.Write(observation))
	}
	transcript, err := os.ReadFile(filepath.Join(filepath.Dir(launches[0]), "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	channels := []string{}
	stderr := []string{}
	toolUse, journal, toolResult := -1, -1, -1
	for _, line := range bytes.Split(bytes.TrimSpace(transcript), []byte{'\n'}) {
		v := steeringJSON(t, line)
		channel := liveString(v["channel"])
		channels = append(channels, channel)
		if channel == "stderr" {
			stderr = append(stderr, liveString(v["raw"]))
		}
		if channel == "journal" {
			journal = len(channels) - 1
		}
		if channel == "stdout" {
			value := liveObject(v["value"])
			message := liveObject(value["message"])
			for _, part := range liveArray(message["content"]) {
				switch liveString(liveObject(part)["type"]) {
				case "tool_use":
					toolUse = len(channels) - 1
				case "tool_result":
					toolResult = len(channels) - 1
				}
			}
		}
	}
	if len(channels) < 4 || channels[0] != "stdin" || !strings.Contains(strings.Join(channels, ","), "journal") || !strings.Contains(strings.Join(channels, ","), "stderr") {
		t.Fatalf("missing transcript channels: %v", channels)
	}
	if strings.Join(stderr, "|") != "synthetic first line|synthetic second line|synthetic final fragment" {
		t.Fatalf("stderr lines: %v", stderr)
	}
	if toolUse < 0 || journal <= toolUse || toolResult <= journal {
		t.Fatalf("arrival order tool use=%d journal=%d result=%d", toolUse, journal, toolResult)
	}

}
