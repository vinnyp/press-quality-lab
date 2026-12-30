//go:build scripted

package main_test

import (
	"bytes"
	"context"
	"fmt"
	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestWholeGradeLiveHomeProof(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("home permission proof requires a non-root user; root defeats the locks")
	}
	t.Run("unavailable_result", func(t *testing.T) {
		w, err := throwaway.Create(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		home, err := w.LiveHome("")
		if err != nil {
			t.Fatal(err)
		}
		fixture := filepath.Join(filepath.Dir(w.Path()), "fixture")
		if err := testexecfile.WriteFile(fixture, []byte("#!/bin/sh\nprintf forbidden\n"), 0700); err != nil {
			t.Fatal(err)
		}
		copy, err := w.StageLive(fixture, true, filepath.Dir(fixture))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(w.Path(), w.Path()+"_original"); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(w.Path(), 0700); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Remove(w.Path()); err != nil {
				t.Error(err)
			}
			if err := os.Rename(w.Path()+"_original", w.Path()); err != nil {
				t.Error(err)
			}
			if err := w.Remove(); err != nil {
				t.Error(err)
			}
		})
		source := unconfined.Source{Workspace: w}
		result, err := source.Observe(unconfined.Invocation{Copy: copy, Settings: unconfined.Settings{Home: home}, Budget: unconfined.Budget{Duration: time.Second}})
		if err != nil || !result.HomeUnavailable || result.PID != 0 || !result.Started.IsZero() || len(result.Stdout) != 0 {
			t.Fatalf("unavailable result: %+v err=%v", result, err)
		}
	})
	engine := walkingBinary(t)
	locks := []string{"chmod 400"}
	if runtime.GOOS == "darwin" {
		locks = append(locks, "chmod +a 'everyone deny readattr'")
	}
	// Linux: two transports x (six mode-lock rows + ten replacement or
	// missing-run rows). Darwin adds, per transport, six readattr ACL rows,
	// two shared rows and two combined ACL rows.
	total := 32
	if runtime.GOOS == "darwin" {
		total = 52
	}
	run := pql.CompleteGradeRunner(t, total)
	for _, transport := range []string{"cli", "mcp"} {
		for _, lock := range locks {
			for _, target := range []string{"file", "folder", "home"} {
				for _, deleted := range []bool{false, true} {
					run(liveProofName(fmt.Sprintf("%s/%s/%s/deleted=%t", transport, lock, target, deleted)), true, func(t *testing.T) {
						liveHomeProofGrade(t, engine, transport, lock, target, deleted)
					})
				}
			}
		}
		if runtime.GOOS == "darwin" {
			for _, lock := range []string{"chflags uchg", "chmod +a 'everyone deny delete'"} {
				run(transport+"_shared_"+fmt.Sprint(len(lock)), true, func(t *testing.T) { liveHomeProofGrade(t, engine, transport, lock, "shared", false) })
			}

			for _, lock := range []string{"chmod +a 'everyone deny list,readattr'", "chmod +a 'everyone deny readattr,delete' \"$HOME/folder/hidden\" && chmod +a 'everyone deny delete_child'"} {
				run(transport+"_combined_acl_"+fmt.Sprint(len(lock)), true, func(t *testing.T) { liveHomeProofGrade(t, engine, transport, lock, "folder", false) })
			}
		}
		for _, target := range []string{"replace-home", "replace-parent", "replace-above", "replace-run", "missing-run"} {
			for _, deleted := range []bool{false, true} {
				run(liveProofName(fmt.Sprintf("%s/%s/deleted=%t", transport, target, deleted)), true, func(t *testing.T) {
					liveHomeProofGrade(t, engine, transport, "", target, deleted)
				})
			}
		}

	}
}

func liveHomeProofGrade(t *testing.T, engine, transport, lock, target string, deleted bool) {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() { liveProofReset(t, dir) })
	seed := filepath.Join(dir, "seed")
	if err := os.MkdirAll(filepath.Join(seed, "folder"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"data", "locked", "folder/hidden"} {
		if err := os.WriteFile(filepath.Join(seed, name), []byte("synthetic seed"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	action := ""
	if deleted {
		action = "rm -f \"$HOME/data\"\n"
	}
	locked := "$HOME/locked"
	if target == "folder" {
		locked = "$HOME/folder"
	}
	if target == "home" {
		locked = "$HOME"
	}
	if target == "shared" {
		outside := filepath.Join(dir, "outside")
		if err := os.Mkdir(outside, 0700); err != nil {
			t.Fatal(err)
		}
		action += "outside=$(mktemp " + liveProofShellQuote(filepath.Join(outside, "inode.XXXXXX")) + ")\nprintf outside > \"$outside\"\nln \"$outside\" \"$HOME/shared\"\n" + lock + " \"$HOME/shared\"\n"
	} else if strings.HasPrefix(target, "replace-") || target == "missing-run" {
		parent := "$HOME"
		if target == "replace-parent" {
			parent = "${HOME%/*}"
		}
		if target == "replace-above" {
			parent = "$(dirname \"${HOME%/*}\")"
		}
		if target == "replace-run" || target == "missing-run" {
			parent = "$(dirname $(dirname $(dirname \"$HOME\")))"
		}
		action += "target=\"" + parent + "\"\nmv \"$target\" \"$target-original\"\n"
		if target != "missing-run" {
			action += "mkdir -p \"$HOME\"\n"
		}
	} else {
		action += lock + " \"" + locked + "\"\n"
	}
	if target == "replace-run" {
		action += "printf replacement > \"$target/replacement\"\n"
	}
	actionLog := filepath.Join(dir, "actions")
	action = "printf '%s\\n' \"$1\" >> " + liveProofShellQuote(actionLog) + "\n" + action
	guardedAction := ""
	for _, line := range strings.Split(strings.TrimSpace(action), "\n") {
		guardedAction += line + " || { printf failed >> " + liveProofShellQuote(actionLog) + "; exit 97; }\n"
	}
	action = guardedAction

	action = "if test \"${acted:-0}\" -eq 0; then\n" + action + "acted=1\nfi\n"

	cliAction := action
	if transport == "mcp" {
		cliAction = ":\n"
	}

	script := `#!/bin/sh
if test "$1" = mcp; then
 while IFS= read -r line; do
  id=$(printf '%s' "$line" | sed -n 's/.*"id":\([^,}]*\).*/\1/p')
  case "$line" in
   *'"method":"server/discover"'*) printf '{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2026-07-28","capabilities":{"tools":{}}}}\n' "$id";;
   *'"method":"initialize"'*) printf '{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2026-07-28","capabilities":{"tools":{}},"serverInfo":{"name":"synthetic","version":"1"}}}\n' "$id";;
   *'"method":"tools/list"'*) printf '{"jsonrpc":"2.0","id":%s,"result":{"tools":[{"name":"read","description":"synthetic","inputSchema":{"type":"object"}}]}}\n' "$id";;
   *'"method":"tools/call"'*)
` + action + `printf '{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"value"}]}}\n' "$id";;
  esac
 done
 exit 0
fi
case "$*" in --help) printf 'Commands:\n  first  first\n  last  last\n'; exit 0;; *--help*) printf 'Synthetic leaf'; exit 0;; esac
if test "$1" = first; then
` + cliAction + `fi
printf value
`
	if err := testexecfile.WriteFile(filepath.Join(dir, "tool"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	sub := currentQLRead(t, raw)
	sub["subject_file_version"], sub["binary"], sub["seed"], sub["store"], sub["secret"], sub["bookkeeping"] = "1.5", "tool", "seed", "data", nil, strictjson.Array{}
	sub["runbooks"] = strictjson.Array{}
	commands := strictjson.Array{}
	liveCommands := strictjson.Array{}
	steps := strictjson.Array{}
	for _, name := range []string{"first", "last"} {
		commands = append(commands, strictjson.Object{"words": strictjson.Array{name}, "class": "safe", "writes": false, "changes_remote": false, "exit_codes": strictjson.Array{strictjson.Number("0")}, "budget_seconds": strictjson.Number("1"), "byte_bound": nil})
		liveCommands = append(liveCommands, strictjson.Object{"words": strictjson.Array{name}, "remote_effect": "none", "remote_safe": nil, "local_writes": false, "calls": strictjson.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}, "cost_per_call": "0", "needs_credential": false, "network_down": "fails", "live_args": strictjson.Array{}, "fallback": strictjson.Array{}, "store_only_args": nil, "prints_source": false, "per_grade_arg": nil, "volatile": strictjson.Object{"request": strictjson.Array{}, "response": strictjson.Array{}, "output": strictjson.Array{}}, "links": strictjson.Array{}, "end_marker": nil})
		call := strictjson.Object{"words": strictjson.Array{name}}
		if transport == "mcp" {
			call = strictjson.Object{"tool": "read", "arguments": strictjson.Object{}}
		}
		check := strictjson.Object{"dimension": "response-correctness", "predicate": "stdout_equals", "expected": strictjson.Object{"literal": "value"}, "path": nil, "precondition": nil, "exit_codes": nil, "expects_truncation": false, "compares": nil}
		steps = append(steps, strictjson.Object{"name": name, "call": call, "budget_seconds": strictjson.Number("1"), "checks": strictjson.Array{check}})
	}
	sub["commands"], sub["declared_count"] = commands, strictjson.Number("2")
	live := liveObject(sub["live"])
	live["commands"], live["credentials"], live["config_paths"], live["mcp"], live["sync"] = liveCommands, strictjson.Array{}, strictjson.Array{}, "none", "none"
	live["runbooks"] = strictjson.Array{strictjson.Object{"name": "book", "modes": strictjson.Array{"live", "replay"}, "steps": steps}, strictjson.Object{"name": "fresh", "modes": strictjson.Array{"live", "replay"}, "steps": strictjson.Array{steps[1]}}}
	if transport == "mcp" {
		tool := strictjson.Object{"name": "read", "remote_effect": "none", "remote_safe": nil, "local_writes": false, "calls": strictjson.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}, "cost_per_call": "0", "needs_credential": false, "per_grade_arg": nil, "budget_seconds": strictjson.Number("1"), "arguments": strictjson.Object{}, "invalid_arguments": nil, "result_bound": nil, "volatile": strictjson.Object{"request": strictjson.Array{}, "response": strictjson.Array{}, "output": strictjson.Array{}}, "links": strictjson.Array{}, "end_marker": nil}
		live["mcp"] = strictjson.Object{"executable": nil, "args": strictjson.Array{"mcp"}, "revision": "2026-07-28", "calls_per_start": strictjson.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}, "start_budget_seconds": strictjson.Number("1"), "tools": strictjson.Array{tool}, "output_budget": "none"}
	}
	file := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(file, strictjson.Write(sub), 0600); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(dir, "account")
	tmp := filepath.Join(dir, "tmp")
	for _, p := range []string{home, tmp} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	api := fakeapi.Start(t, cfg, false)
	args := []string{"grade", file, "--mode", "live", "--json", "--seam", "account-home=" + home, "--seam", "origin-map=http://127.0.0.1:1=" + strings.TrimPrefix(api.URL, "http://")}
	run := func(args []string) (int, []byte, []byte) {
		ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, engine, args...)
		replacements := map[string]string{"HOME": home, "XDG_CONFIG_HOME": home, "XDG_STATE_HOME": home, "XDG_DATA_HOME": home, "TMPDIR": tmp}
		for _, entry := range os.Environ() {
			name, _, _ := strings.Cut(entry, "=")
			if _, replace := replacements[name]; !replace {
				cmd.Env = append(cmd.Env, entry)
			}
		}
		for name, value := range replacements {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
		var out, diagnostic bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &diagnostic
		err := cmd.Run()
		code := 0
		if err != nil {
			if e, ok := err.(*exec.ExitError); ok {
				code = e.ExitCode()
			} else {
				t.Fatal(err)
			}
		}
		if ctx.Err() != nil {
			t.Fatalf("%v: %s %s", ctx.Err(), out.Bytes(), diagnostic.Bytes())
		}
		return code, out.Bytes(), diagnostic.Bytes()
	}
	if target == "replace-run" || target == "missing-run" || target == "shared" {
		args = append(args, "--record-to", filepath.Join(dir, "set"))
	}
	code, out, diag := run(append(append([]string{}, args...), "--plan-only"))
	if code != 6 {
		t.Fatalf("plan: %d %s %s", code, out, diag)
	}
	doc := currentQLRead(t, out)
	digest, err := plan.PlanDigest(doc)
	if err != nil {
		t.Fatal(err)
	}
	totals := liveObject(doc["totals"])
	approval := fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], doc["nonce"])
	code, out, diag = run(append(args, "--approve", approval))
	if target == "replace-run" || target == "missing-run" || target == "shared" {
		liveProofFailureReport(t, diag)
		if code != 70 {
			t.Fatalf("run replacement exit=%d: %s %s", code, out, diag)
		}
	} else if code == 70 || code == 2 || code < 0 {
		t.Fatalf("grade: %d %s %s", code, out, diag)
	}
	if target == "replace-run" || target == "missing-run" {
		replayArgs := []string{"grade", file, "--mode", "replay", "--replay-from", filepath.Join(dir, "set"), "--json", "--seam", "account-home=" + home}
		replayCode, replayOut, replayDiag := run(replayArgs)
		liveProofFailureReport(t, diag)
		liveProofFailureReport(t, replayDiag)
		if replayCode != 70 {
			t.Fatalf("replay replacement exit=%d: %s %s", replayCode, replayOut, replayDiag)
		}
	}
	witness, err := os.ReadFile(actionLog)
	if err != nil {
		t.Fatal(err)
	}
	events := strings.Fields(string(witness))
	if len(events) == 0 {
		t.Fatal("subject did not perform the home mutation")
	}
	expectedActor := "first"
	if transport == "mcp" {
		expectedActor = "mcp"
	}
	for _, event := range events {
		if event != expectedActor {
			t.Fatalf("home mutation actor=%q want %q", event, expectedActor)
		}
	}
	if (target == "replace-run" || target == "missing-run") && len(events) != 2 {
		t.Fatalf("live and replay mutation witnesses=%v", events)
	}
	found := 0
	err = filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".json") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if !bytes.Contains(raw, []byte(`"judge_input"`)) {
			return nil
		}
		found++
		record := currentQLRead(t, raw)
		if liveObject(liveObject(record["live"])["summary"])["complete"] != true {
			t.Error("live grade ended early")
		}
		required := map[string]strictjson.Object{}
		input := liveObject(record["judge_input"])
		_, judgeCode := judge.Judge(strictjson.Write(input))
		if fmt.Sprint(record["exit_code"]) != fmt.Sprint(judgeCode) {
			t.Errorf("record exit %v judge %d", record["exit_code"], judgeCode)
		}
		for _, v := range liveArray(input["required"]) {
			row := liveObject(v)
			required[liveString(row["id"])] = row
		}
		authored, held, unavailable, deletions := 0, 0, 0, 0
		earlierBlocked, freshUnavailable := 0, 0
		for _, v := range liveArray(input["evidence"]) {
			row := liveObject(v)
			req := required[liveString(row["check_id"])]
			if req["record"] == "fresh" && row["outcome"] == "not_observed" && row["reason"] == "harness_fault" {
				freshUnavailable++
			}
			if req["record"] == "book" {
				authored++
				if row["reason"] == "earlier_step_failed" {
					earlierBlocked++
				}
				if row["outcome"] == "held" {
					held++
				}
				if row["outcome"] == "not_observed" && row["reason"] == "harness_fault" {
					unavailable++
				}
			}
			if req["dimension"] == "side-effect-integrity" && row["outcome"] == "not_held" {
				deletions++
				if transport == "mcp" || !deleted && !strings.HasPrefix(target, "replace-") && target != "shared" {
					t.Errorf("nothing deleted, but side-effect check was not held: %v", row)
				}
			}
		}
		if authored != 2 {
			t.Errorf("authored population=%d", authored)
		}
		if target == "home" && (held != 1 || unavailable != 1) {
			t.Errorf("used home: held=%d unavailable=%d; want one observed response and one unstarted call", held, unavailable)
		}
		// Generated CLI probes run before authored books. Replacing their
		// shared collection ancestor makes the entire later book unavailable.
		if (target == "replace-above" || target == "replace-run" || target == "missing-run") && (held != 0 || unavailable != 1 || earlierBlocked != 1 || freshUnavailable != 1) {
			t.Errorf("replaced collection ancestor: held=%d unavailable=%d earlier=%d fresh=%d", held, unavailable, earlierBlocked, freshUnavailable)
		}
		if (target == "file" || target == "folder" || target == "replace-home" || target == "replace-parent") && held != 2 {
			t.Errorf("readable home: observed responses held=%d want 2", held)
		}
		// QL51 places store probes for commands; pure MCP actions leave their CLI homes unchanged.
		if transport == "cli" && target == "file" && !strings.Contains(lock, "readattr") && deleted && deletions == 0 {
			t.Error("later listing proved store deletion, but no side-effect check was not held")
		}

		return nil
	})
	wantRecords := 1
	if target == "replace-run" || target == "missing-run" {
		wantRecords = 2
	}
	if err != nil || found != wantRecords {
		t.Fatalf("stored complete grades=%d: %v", found, err)
	}
	replacementMarkers := 0
	recordingLists := 0
	err = filepath.WalkDir(tmp, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if (target == "replace-run" || target == "missing-run") && !d.IsDir() && d.Name() == "started-sets.json" {
			recordingLists++
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			complete, err := os.ReadFile(filepath.Join(dir, "set", "COMPLETE"))
			if err != nil {
				return err
			}
			digest := strings.TrimSpace(string(complete))
			if !strings.HasSuffix(filepath.Base(filepath.Dir(p)), "-original") || len(digest) != 64 || !bytes.Contains(data, []byte(`"digest":"`+digest+`"`)) {
				t.Errorf("recording recovery metadata lost or written behind replacement: %s: %s", p, data)
			}
		}
		if target == "replace-run" && !d.IsDir() && d.Name() == "replacement" {
			data, err := os.ReadFile(p)
			if err != nil || string(data) != "replacement" {
				t.Errorf("replacement changed: %q %v", data, err)
			}
			replacementMarkers++
		}
		if target != "replace-run" && target != "missing-run" && target != "shared" && d.IsDir() && strings.HasPrefix(d.Name(), "pql-run-") {
			t.Errorf("cleanup left %s", d.Name())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if target == "missing-run" && recordingLists != 1 {
		t.Errorf("missing-run recovery lists=%d want 1", recordingLists)
	}
	if target == "replace-run" && (replacementMarkers != 2 || recordingLists != 1) {
		t.Errorf("replacement markers=%d want 2; recording recovery lists=%d want 1", replacementMarkers, recordingLists)
	}
}

// Recover test-owned locks even when production cleanup is mutated.
func liveProofReset(t *testing.T, name string) {
	t.Helper()
	if runtime.GOOS == "darwin" {
		liveProofClearMetadata(t, name)
		for _, args := range [][]string{{"/usr/bin/chflags", "-h", "nouchg,nouappnd", name}, {"/bin/chmod", "-h", "-N", name}} {
			if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil && !bytes.Contains(out, []byte("No such file")) {
				t.Errorf("reset: %v: %s", err, out)
			}
		}
	}
	info, err := os.Lstat(name)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Error(err)
		return
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return
	}
	if err := os.Chmod(name, 0700); err != nil {
		t.Error(err)
		return
	}
	if !info.IsDir() {
		return
	}
	entries, err := os.ReadDir(name)
	if err != nil {
		t.Error(err)
		return
	}
	for _, entry := range entries {
		liveProofReset(t, filepath.Join(name, entry.Name()))
	}
}

func liveProofFailureReport(t *testing.T, diag []byte) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(string(diag)), "\n")
	last := lines[len(lines)-1]
	if !strings.Contains(last, `"report_version":"6"`) || !strings.Contains(string(diag), "cleanup failed; directory left behind:") {
		t.Fatalf("missing cleanup diagnostic or final report: %s", diag)
	}
}

func liveProofName(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' {
			return r
		}
		return '_'
	}, name)
}

func liveProofShellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", "'\\''") + "'"
}
