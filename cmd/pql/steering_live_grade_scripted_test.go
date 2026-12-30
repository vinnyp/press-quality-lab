//go:build scripted

package main_test

import (
	"bytes"
	"encoding/json"
	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// The plain grade runs through a fake application bundle, so the launch of a
// bundle copy stays covered end to end. The other rows use a plain file,
// because a running bundle copy stalls every other process start on macOS.
func TestLiveClaudeSteeringGrade(t *testing.T) { liveClaudeSteeringGrade(t, "", true) }

func TestLiveClaudeSteeringCredentialMask(t *testing.T) {
	for _, mode := range []string{"credential_result", "credential_stderr"} {
		t.Run(mode, func(t *testing.T) { liveClaudeSteeringGrade(t, mode, false) })
	}
}

func liveClaudeSteeringGrade(t *testing.T, mode string, bundle bool) {
	t.Helper()
	credentialOutput := mode != ""
	engine := walkingBinary(t)
	subject := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, subject, []int{0}, 0, false)
	dir := t.TempDir()
	contents, resources, layout := filepath.Join(dir, "Claude.app", "Contents"), "", []string{"MacOS", "Resources", "capture", "bin"}
	installed := filepath.Join(contents, "MacOS", "claude")
	if bundle {
		resources = filepath.Join(contents, "Resources")
	} else {
		contents, resources, layout = dir, filepath.Join(dir, "resources"), []string{"bin", "resources", "capture"}
		installed = filepath.Join(contents, "bin", "claude")
	}
	for _, name := range layout {
		if err := os.MkdirAll(filepath.Join(contents, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	pql.CachedPackageBuild(t, "internal/corpusrunner/testdata/fake-claude", "", installed)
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
	if bundle {
		write(filepath.Join(contents, "Info.plist"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>claude</string><key>CFBundleIdentifier</key><string>org.example.synthetic-claude</string><key>CFBundlePackageType</key><string>APPL</string></dict></plist>
`))
	} else {
		// The single-file copy carries this marker line to the fake.
		data, err := os.ReadFile(installed)
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, []byte("\nPQL-FAKE-RESOURCES:"+resources+"\n")...)
		if err = testexecfile.WriteFile(installed, data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	edits := []string{}
	if credentialOutput {
		edits = []string{mode}
	}
	config, err := json.Marshal(map[string]any{"edits": edits, "capture": capture, "version": "2.1.346 (Claude Code)", "control_log": filepath.Join(dir, "controls")})
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(resources, "fake-claude.json"), config)
	link := installed
	if bundle {
		link = filepath.Join(contents, "bin", "claude")
		if err = os.Symlink(filepath.Join("..", "MacOS", "claude"), link); err != nil {
			t.Fatal(err)
		}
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
	code, output, diag := walkingProcess(t, engine, append(approved, "--json")...)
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
		t.Fatalf("launch did not retain approved private copy: status=%v agent=%v digest_equal=%v", launch["status"], launch["agent"], copy["digest"] == checked["digest"])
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
	wantOutcome, wantEnd := "held", "result"
	if credentialOutput {
		wantOutcome, wantEnd = "not_held", "harness_stop"
	}
	if observation["tier"] != "live" || observation["claude_code_version"] != "2.1.346 (Claude Code)" || observation["outcome"] != wantOutcome || (!credentialOutput && observation["errored_row"] != nil) || (credentialOutput && observation["errored_row"] != "claude_credential_seen") || observation["end"] != wantEnd {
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
	if (mode != "credential_stderr" && (len(channels) < 4 || journal < 0)) || len(channels) < 2 || !strings.Contains(strings.Join(channels, ","), "stdin") || !strings.Contains(strings.Join(channels, ","), "stderr") {
		t.Fatalf("missing transcript channels: %v", channels)
	}
	wantStderr := "synthetic first line|synthetic second line|synthetic final fragment"
	if mode == "credential_stderr" {
		wantStderr += "***************************"
	}
	if strings.Join(stderr, "|") != wantStderr {
		t.Fatal("stderr lines differ")
	}
	if credentialOutput {
		if mode == "credential_result" && !bytes.Contains(transcript, []byte(`"content":"***************************"`)) {
			t.Fatal("tool result missing length preserving mask")
		}
		inspect := func(name string, data []byte) {
			t.Helper()
			for _, form := range []string{
				"synthetic-claude-credential",
				"73796e7468657469632d636c617564652d63726564656e7469616c",
				"73796E7468657469632D636C617564652D63726564656E7469616C",
				"%73%79%6E%74%68%65%74%69%63%2D%63%6C%61%75%64%65%2D%63%72%65%64%65%6E%74%69%61%6C",
				"%73%79%6e%74%68%65%74%69%63%2d%63%6c%61%75%64%65%2d%63%72%65%64%65%6e%74%69%61%6c",
				"\\u0073\\u0079\\u006e\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u002d\\u0063\\u006c\\u0061\\u0075\\u0064\\u0065\\u002d\\u0063\\u0072\\u0065\\u0064\\u0065\\u006e\\u0074\\u0069\\u0061\\u006c",
				"\\u0073\\u0079\\u006E\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u002D\\u0063\\u006C\\u0061\\u0075\\u0064\\u0065\\u002D\\u0063\\u0072\\u0065\\u0064\\u0065\\u006E\\u0074\\u0069\\u0061\\u006C",
				"c3ludGhldGljLWNsYXVkZS1jcmVkZW50aWFs",
				"N5bnRoZXRpYy1jbGF1ZGUtY3JlZGVudGlhb",
				"zeW50aGV0aWMtY2xhdWRlLWNyZWRlbnRpYW",
			} {
				if bytes.Contains(data, []byte(form)) {
					t.Errorf("credential form in %s", name)
				}
			}
		}
		if len(output) == 0 || len(diag) == 0 {
			t.Fatal("missing command streams")
		}
		inspect("stdout", []byte(output))
		inspect("stderr", []byte(diag))
		count := 0
		err := filepath.WalkDir(filepath.Join(root, "steering"), func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			count++
			inspect(entry.Name(), data)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if count < 4 {
			t.Fatal("missing trial artifacts")
		}
	}
	if mode != "credential_stderr" && (toolUse < 0 || journal <= toolUse || toolResult <= journal) {
		t.Fatalf("arrival order tool use=%d journal=%d result=%d", toolUse, journal, toolResult)
	}

}
