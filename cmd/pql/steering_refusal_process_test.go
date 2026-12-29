package main_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"

	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// DR6, DKD4: a released build still refuses what the sealed specifications
// list; a live steering scope on its own is no longer one of them.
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
		{"live_destructive_steering", []string{"--mode", "live", "--scope", "destructive+steering"}, "QL1"},
		{"live_destructive_steering_plan", []string{"--mode", "live", "--scope", "destructive+steering", "--plan-only"}, "QL1"},
		{"live_compare_steering", []string{"--mode", "live", "--scope", "compare+steering"}, "QL1"},
		{"live_seam", []string{"--mode", "live", "--scope", "steering", "--seam", "live-agent=none"}, "QL58"},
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
			if code != 2 || len(out) != 0 || !ok || refusal["rule"] != row.rule || refusal["cause"] != "mode_usage" || report["live"] != nil || report["standing"] != map[bool]any{true: nil, false: "not_determined"}[row.name == "offline_steering"] {
				t.Fatalf("refusal: exit=%d out=%s diag=%s", code, out, diag)
			}
			if bytes.Contains(out, []byte(`"nonce"`)) || bytes.Contains(diag, []byte(`"nonce"`)) {
				t.Fatalf("refused run issued nonce: %s %s", out, diag)
			}
		})
	}
}

// releasedSteering is a released pql, a synthetic subject, a fake API and a
// plain-file stand-in for Claude Code, set up for a live steering grade.
type releasedSteering struct {
	engine, subject, installed, launches, root string
	args                                       []string
}

func releasedRead(t *testing.T, path string) strictjson.Object {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return releasedJSON(t, raw)
}

func releasedJSON(t *testing.T, raw []byte) strictjson.Object {
	t.Helper()
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 8}, nil)
	if !ok {
		t.Fatalf("invalid JSON: %s", raw)
	}
	return releasedObject(v)
}

func newReleasedSteering(t *testing.T) releasedSteering {
	t.Helper()
	// Every build happens first: the steps below replace HOME and PATH.
	engine := pql.U18ReleaseBinary(t, "")
	subjectBinary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	dir := t.TempDir()
	installed := filepath.Join(dir, "claude", "bin", "claude")
	suitebuild.Build(t, "internal/corpusrunner/testdata/fake-claude", "", installed)

	cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	api := fakeapi.Start(t, cfg, false)
	t.Setenv("LIVE_SUBJECT_API_KEY", cfg.Credential.Key)
	t.Setenv("SYNTHETIC_SUBSCRIPTION", "synthetic-claude-credential")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	for _, name := range []string{".config", filepath.Join("Library", "Application Support")} {
		if err = os.MkdirAll(filepath.Join(home, name), 0700); err != nil {
			t.Fatal(err)
		}
	}

	// The subject: the sealed steering fixture's file, pointed at the fake API.
	subjectDir := filepath.Join(dir, "subject")
	if err = os.CopyFS(subjectDir, os.DirFS("../../testdata/live-subject/assets")); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(subjectDir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(subjectBinary)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(subjectDir, "bin", "subject"), raw, 0700); err != nil {
		t.Fatal(err)
	}
	s := releasedRead(t, "../../"+kitpath.Steering+"/cases/case-018/subject.json")
	releasedObject(s["live"])["origin"] = api.URL
	subjectPath := filepath.Join(subjectDir, "subject.json")
	if err = os.WriteFile(subjectPath, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	if subjectPath, err = filepath.EvalSymlinks(subjectPath); err != nil {
		t.Fatal(err)
	}

	// The stand-in: a plain file whose resources directory a marker line names.
	capture, resources := filepath.Join(dir, "claude", "capture"), filepath.Join(dir, "claude", "resources")
	for _, d := range []string{capture, resources} {
		if err = os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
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
	if err = os.WriteFile(filepath.Join(capture, "control.jsonl"), controls.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"stream.jsonl", "meta.json"} {
		data, err := os.ReadFile(filepath.Join("../../docs/specs/steering-collection-1.0/captures/t01-task", name))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(capture, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	file, err := os.OpenFile(installed, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := file.WriteString("\nPQL-FAKE-RESOURCES:" + resources + "\n")
	if err = file.Close(); writeErr != nil || err != nil {
		t.Fatal(writeErr, err)
	}
	log := filepath.Join(dir, "controls")
	config, err := json.Marshal(map[string]any{"edits": []string{}, "capture": capture, "version": "2.1.346 (Claude Code)", "control_log": log})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(resources, "fake-claude.json"), config, 0600); err != nil {
		t.Fatal(err)
	}
	if installed, err = filepath.EvalSymlinks(installed); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(installed))
	root, err := store.ApplicationSupportRoot()
	if err != nil {
		t.Fatal(err)
	}
	return releasedSteering{engine: engine, subject: subjectPath, installed: installed, launches: log + ".launches", root: filepath.Join(root, "steering"),
		args: []string{"grade", subjectPath, "--mode", "live", "--scope", "steering"}}
}

// plan states the plan for the given cap and returns its document and approval.
func (f releasedSteering) plan(t *testing.T, cap string) (strictjson.Object, []string) {
	t.Helper()
	args := append(append([]string{}, f.args...), "--steering-cap", cap)
	code, out, diag := pql.U18ReleaseProcess(t, f.engine, append(append([]string{}, args...), "--plan-only", "--json")...)
	if code != 6 {
		t.Fatalf("plan: exit %d out=%s diag=%s", code, out, diag)
	}
	doc := releasedJSON(t, out)
	return doc, append(args, "--approve", pql.U18ReleaseApproval(t, f.engine, args))
}

func (f releasedSteering) sessions(t *testing.T) int {
	t.Helper()
	data, err := os.ReadFile(f.launches)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(strings.Split(strings.TrimSpace(string(data)), "\n"))
}

func releasedStop(t *testing.T, diag []byte) strictjson.Object {
	t.Helper()
	for _, line := range bytes.Split(diag, []byte{'\n'}) {
		if bytes.HasPrefix(line, []byte(`{"`)) {
			if v := releasedJSON(t, line); v["report_version"] != nil {
				return releasedObject(v["steering"])
			}
		}
	}
	t.Fatalf("no report: %s", diag)
	return nil
}

// DR6, DKD4, DF1: a released binary with a stand-in claude states a plan with
// the installed program's path, digest and version, and starts no session.
func TestReleasedSteeringPlanNamesClaudeCode(t *testing.T) {
	f := newReleasedSteering(t)
	doc, _ := f.plan(t, "5.78")
	section := releasedObject(doc["steering"])
	checked := releasedObject(section["claude_code"])
	data, err := os.ReadFile(f.installed)
	if err != nil {
		t.Fatal(err)
	}
	if section["agent"] != "claude-code" || section["agent_script"] != nil || checked["path"] != f.installed || checked["version"] != "2.1.346 (Claude Code)" || checked["digest"] != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatalf("plan does not name the installed agent: %s", strictjson.Write(section))
	}
	if n := f.sessions(t); n != 0 {
		t.Fatalf("a plan started %d sessions", n)
	}
}

// Covers DAE9 and the second-plan scenario: a first run at cap 0 stores the
// subject's tool list, stops with condition_changed, runs no trial and starts
// no session, and the next plan reads that list.
func TestReleasedSteeringFirstRunStoresList(t *testing.T) {
	f := newReleasedSteering(t)
	first, approved := f.plan(t, "0")
	before := releasedObject(first["steering"])
	if before["frozen"] != nil || len(releasedArray(before["forwarded"])) != 0 || releasedObject(releasedArray(before["prompts"])[0])["condition"] != nil {
		t.Fatalf("first plan already reads a stored list: %s", strictjson.Write(before))
	}
	code, out, diag := pql.U18ReleaseProcess(t, f.engine, append(approved, "--json")...)
	stop := releasedStop(t, diag)
	want := strictjson.Object{"stop": "condition_changed", "trials": strictjson.Number("0"), "launch_failures": strictjson.Number("0"), "errored": strictjson.Number("0"), "spent": "0", "complete": false}
	if code != 4 || !reflect.DeepEqual(stop, want) {
		t.Fatalf("first run: exit %d stop=%s out=%s", code, strictjson.Write(stop), out)
	}
	if !bytes.Contains(diag, []byte("Setup succeeded")) {
		t.Fatalf("the first run did not say setup succeeded: %s", diag)
	}
	if n := f.sessions(t); n != 0 {
		t.Fatalf("a run at cap 0 started %d sessions", n)
	}
	trials, err := store.NewTrialStore(f.root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := trials.ReadFrozen(f.subject, 0)
	if err != nil {
		t.Fatalf("first run stored no list: %v", err)
	}
	if launches, err := trials.Launches(f.subject); err != nil || len(launches) != 0 {
		t.Fatalf("first run left launches %v: %v", launches, err)
	}
	second, _ := f.plan(t, "5.78")
	after := releasedObject(second["steering"])
	prompt := releasedObject(releasedArray(after["prompts"])[0])
	if after["frozen"] != stored.Digest || len(releasedArray(after["forwarded"])) != 8 || prompt["condition"] == nil {
		t.Fatalf("second plan did not read the stored list: %s", strictjson.Write(after))
	}
	// The full subject_calls_max needs the list: DAE9's closing clause.
	if releasedNumber(after["subject_calls_max"]) <= releasedNumber(before["subject_calls_max"]) {
		t.Fatalf("subject_calls_max did not grow: %v then %v", before["subject_calls_max"], after["subject_calls_max"])
	}
}

// Covers DAE6: charges plus one worst case above the cap stop the run with
// cap_reached before the next launch.
func TestReleasedSteeringCapReached(t *testing.T) {
	f := newReleasedSteering(t)
	// The first run only stores the list; the second can plan trials.
	_, approved := f.plan(t, "0")
	if code, out, diag := pql.U18ReleaseProcess(t, f.engine, append(approved, "--json")...); code != 4 {
		t.Fatalf("setup run: exit %d %s %s", code, out, diag)
	}
	if n := f.sessions(t); n != 0 {
		t.Fatalf("setup run started %d sessions", n)
	}
	// One worst case fits the cap exactly, so one trial may start; its charge
	// plus the next worst case then exceeds the cap.
	_, approved = f.plan(t, "5.78")
	code, out, diag := pql.U18ReleaseProcess(t, f.engine, append(approved, "--json")...)
	stop := releasedStop(t, diag)
	if code != 4 || stop["stop"] != "cap_reached" || stop["trials"] != strictjson.Number("1") || stop["complete"] != false {
		t.Fatalf("cap run: exit %d stop=%s out=%s diag=%s", code, strictjson.Write(stop), out, diag)
	}
	if bytes.Contains(diag, []byte("Setup succeeded")) {
		t.Fatalf("a run that ran a trial said setup succeeded: %s", diag)
	}
	if n := f.sessions(t); n != 1 {
		t.Fatalf("got %d sessions, want exactly the one trial", n)
	}
	trials, err := store.NewTrialStore(f.root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	launches, err := trials.Launches(f.subject)
	if err != nil || len(launches) != 1 || launches[0].Launch.Agent != "claude-code" || launches[0].Observation == nil || launches[0].Observation.Tier != "live" {
		t.Fatalf("launch records: %+v %v", launches, err)
	}
}

func releasedObject(v any) strictjson.Object {
	if o, ok := v.(strictjson.Object); ok {
		return o
	}
	return nil
}

func releasedArray(v any) strictjson.Array {
	if a, ok := v.(strictjson.Array); ok {
		return a
	}
	return nil
}

func releasedNumber(v any) int {
	n, err := strconv.Atoi(fmt.Sprint(v))
	if err != nil {
		return 0
	}
	return n
}
