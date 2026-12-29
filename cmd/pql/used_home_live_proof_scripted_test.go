//go:build scripted

package main_test

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestWholeGradeLiveHomeProof(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("home permission proof requires a non-root user; root defeats the locks")
	}
	engine := walkingBinary(t)
	locks := []string{"chmod 400"}
	if runtime.GOOS == "darwin" {
		locks = append(locks, "chmod +a 'everyone deny readattr'")
	}
	for _, transport := range []string{"cli", "mcp"} {
		for _, lock := range locks {
			for _, target := range []string{"file", "home"} {
				for _, deleted := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/%s/deleted=%t", transport, lock, target, deleted), func(t *testing.T) {
						t.Parallel()
						liveHomeProofGrade(t, engine, transport, lock, target, deleted)
					})
				}
			}
		}
		for _, target := range []string{"replace-home", "replace-parent", "replace-above"} {
			for _, deleted := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/deleted=%t", transport, target, deleted), func(t *testing.T) {
					t.Parallel()
					liveHomeProofGrade(t, engine, transport, "", target, deleted)
				})
			}
		}

	}
}

func liveHomeProofGrade(t *testing.T, engine, transport, lock, target string, deleted bool) {
	t.Helper()
	dir := t.TempDir()
	seed := filepath.Join(dir, "seed")
	if err := os.Mkdir(seed, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"data", "locked"} {
		if err := os.WriteFile(filepath.Join(seed, name), []byte("synthetic seed"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	action := ""
	if deleted {
		action = "rm -f \"$HOME/data\"\n"
	}
	locked := "$HOME/locked"
	if target == "home" {
		locked = "$HOME"
	}
	if strings.HasPrefix(target, "replace-") {
		parent := "$HOME"
		if target == "replace-parent" {
			parent = "${HOME%/*}"
		}
		if target == "replace-above" {
			parent = "$(dirname \"${HOME%/*}\")"
		}
		action += "target=\"" + parent + "\"\nmv \"$target\" \"$target-original\"\nmkdir -p \"$HOME\"\n"
	} else {
		action += lock + " \"" + locked + "\"\n"
	}
	action = "if test \"${acted:-0}\" -eq 0; then\n" + action + "acted=1\nfi\n"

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
` + action + `fi
printf value
`
	if err := os.WriteFile(filepath.Join(dir, "tool"), []byte(script), 0700); err != nil {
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
	if code == 70 || code == 2 || code < 0 {
		t.Fatalf("grade: %d %s %s", code, out, diag)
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
		for _, v := range liveArray(input["required"]) {
			row := liveObject(v)
			required[liveString(row["id"])] = row
		}
		authored, held, unavailable, deletions := 0, 0, 0, 0
		for _, v := range liveArray(input["evidence"]) {
			row := liveObject(v)
			req := required[liveString(row["check_id"])]
			if req["record"] == "book" {
				authored++
				if row["outcome"] == "held" {
					held++
				}
				if row["outcome"] == "not_observed" && row["reason"] == "harness_fault" {
					unavailable++
				}
			}
			if req["dimension"] == "side-effect-integrity" && row["outcome"] == "not_held" {
				deletions++
				if !deleted && !strings.HasPrefix(target, "replace-") {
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
		if target == "replace-above" && (held != 0 || unavailable == 0) {
			t.Errorf("replaced collection ancestor: held=%d unavailable=%d", held, unavailable)
		}
		if (target == "file" || target == "replace-home" || target == "replace-parent") && held != 2 {
			t.Errorf("readable home: observed responses held=%d want 2", held)
		}
		if target == "file" && !strings.Contains(lock, "readattr") && deleted && deletions == 0 {
			t.Error("later listing proved store deletion, but no side-effect check was not held")
		}

		return nil
	})
	if err != nil || found != 1 {
		t.Fatalf("stored complete grades=%d: %v", found, err)
	}
	err = filepath.WalkDir(tmp, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), "pql-run-") {
			t.Errorf("cleanup left %s", d.Name())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
