package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestOfflineRunDirectoryBeforeCopy(t *testing.T) {
	s, key, spec := offlineTestSource(t, "printf value", "")
	offlineTestControls(t, s)
	control, err := s.Observe(key, spec)
	if err != nil || string(control.Stdout) != "value" || control.HomeUnavailable || control.CopyChanged {
		t.Fatalf("healthy control %+v: %v", control, err)
	}
	path := s.workspace.Path()
	if err := os.Rename(path, path+"_original"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Rename(path+"_original", path); err != nil {
			t.Error(err)
		}
	})
	run, err := s.Observe(key, spec)
	if err != nil || run.CopyChanged || !run.Details.Home.Unreadable {
		t.Fatalf("run %+v err %v", run, err)
	}
}

var removedGradeSlots = make(chan struct{}, 4)

func runDirectoryActions() []struct{ name, command string } {
	rows := []struct{ name, command string }{
		{"Removed", `rm -rf "$run"`},
		{"Pending", `touch "$run/.process-pending"`},
		{"PublicationDirectory", `rm -f "$run/process.json"; mkdir "$run/process.json"`},
		{"Mode", `chmod 500 "$run"`},
	}
	if runtime.GOOS == "darwin" {
		rows = append(rows, struct{ name, command string }{"Flags", `chflags uchg "$run"`}, struct{ name, command string }{"ACL", `chmod +a 'everyone deny add_file' "$run"`})
	}
	return rows
}

func TestRemovedRunDirectoryOfflineGrades(t *testing.T) {
	dir := t.TempDir()
	engine := filepath.Join(dir, "pql")
	suitebuild.Build(t, "cmd/pql", "", engine)
	for _, row := range runDirectoryActions() {
		for _, computation := range []bool{false, true} {
			name := row.name
			if computation {
				name += "Computation"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				removedGradeSlots <- struct{}{}
				defer func() { <-removedGradeSlots }()
				removedDirectoryGrade(t, engine, row.name, row.command, "offline", computation, false, "")
			})
		}
	}
}

func removedDirectoryGrade(t *testing.T, engine, action, command, mode string, computation, mcp bool, origin string) {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() { resetRemovedDirectory(t, dir) })
	home, tmp := filepath.Join(dir, "account"), filepath.Join(dir, "tmp")
	for _, p := range []string{home, tmp} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	witness := filepath.Join(dir, "actions")
	members, ready := filepath.Join(dir, "members"), filepath.Join(dir, "ready")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removedDirectoryMembers(t, members, true) })
	q := homeProofShellQuote
	// Find the run ancestor without assuming how deeply this invocation is nested.
	mutate := `run="$HOME"
while :; do
 case "${run##*/}" in pql-run-*) break;; esac
 test "$run" != / || exit 95
 run="${run%/*}"
done
` + `if test ! -e ` + q(witness) + `; then
PQL_TRIAL_KILL_HELPER=1 PQL_REMOVED_MEMBER_LOG=` + q(members) + ` PQL_REMOVED_MEMBER_READY=` + q(ready) + ` ` + q(self) + ` -test.run=^TestRemovedDirectoryGroupMember$ >/dev/null 2>&1 &
for attempt in 1 2 3 4 5 6 7 8 9 10; do
 test -e ` + q(ready) + ` && break
 sleep 0.05
done
test -e ` + q(ready) + ` || exit 94
printf '%s\n' "$run" > ` + q(witness) + `
` + command + ` || exit 96
fi
`
	cliMutation := mutate
	if computation || mcp {
		cliMutation = ""
	}
	script := `#!/bin/sh
` + `if test "$1" = mcp; then
 while IFS= read -r line; do
 id=$(printf '%s' "$line" | sed -n 's/.*"id":\([^,}]*\).*/\1/p')
 case "$line" in
 *'"method":"server/discover"'*) printf '{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2026-07-28","capabilities":{"tools":{}}}}\n' "$id";;
 *'"method":"initialize"'*) printf '{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2026-07-28","capabilities":{"tools":{}},"serverInfo":{"name":"synthetic","version":"1"}}}\n' "$id";;
 *'"method":"tools/list"'*) printf '{"jsonrpc":"2.0","id":%s,"result":{"tools":[{"name":"read","description":"synthetic","inputSchema":{"type":"object"}}]}}\n' "$id";;
 *'"method":"tools/call"'*)
` + mutate + `printf '{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"value"}]}}\n' "$id";;
 esac
 done
 exit 0
fi
case "$*" in --help) printf 'Commands:\n  first  first\n  last  last\n'; exit 0;; *--help*) printf 'Usage: leaf\n'; exit 0;; *--pql-no-such-flag-7b3e*) exit 2;; esac
if test "$1" = first; then
` + cliMutation + `fi
printf value
`
	reviewWrite(t, filepath.Join(dir, "tool"), script, 0700)
	raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	sf := removedObject(t, raw)
	sf["subject_file_version"], sf["binary"], sf["seed"], sf["store"], sf["secret"], sf["bookkeeping"] = "1.5", "tool", nil, nil, nil, plan.Array{}
	requireFixtureType[plan.Object](t, sf["facts"])["store_backed"] = false
	sf["commands"], sf["declared_count"] = plan.Array{reviewCommand("first", false), reviewCommand("last", false)}, strictjson.Number("2")
	sf["offline"] = plan.Array{}
	check := reviewCheck()
	if computation {
		reviewWrite(t, filepath.Join(dir, "compute"), "#!/bin/sh\n"+mutate+"printf '\"value\"'\n", 0700)
		check["expected"] = plan.Object{"computation": plan.Object{"argv": plan.Array{"compute"}, "budget_seconds": strictjson.Number("2"), "captures": plan.Array{}, "declared_files": plan.Array{}}}
	}
	sf["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{reviewStep("first", check), reviewStep("last", reviewCheck())}}}
	if mode != "offline" {
		removedLiveSubject(t, sf, mcp)
	} else {
		delete(sf, "live")
	}
	file := filepath.Join(dir, "subject.json")
	reviewWrite(t, file, string(strictjson.Write(sf)), 0600)
	args := []string{"grade", file, "--json", "--mode", mode}
	if mode == "offline" {
		args = append(args, "--approve-unconfined")
	} else {
		args = append(args, "--seam", "account-home="+home, "--seam", "origin-map=http://127.0.0.1:1="+origin)
	}
	if mode == "record" {
		for i := range args {
			if args[i] == "record" {
				args[i] = "live"
			}
		}
		args = append(args, "--record-to", filepath.Join(dir, "set"))
	}
	run := func(args []string) (int, []byte, []byte) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, engine, args...)
		replacement := map[string]string{"HOME": home, "XDG_CONFIG_HOME": home, "XDG_STATE_HOME": home, "XDG_DATA_HOME": home, "TMPDIR": tmp}
		for _, entry := range os.Environ() {
			key, _, _ := strings.Cut(entry, "=")
			if _, ok := replacement[key]; !ok {
				cmd.Env = append(cmd.Env, entry)
			}
		}
		for key, value := range replacement {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
		var out, diag bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &diag
		err := cmd.Run()
		code := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatal(err)
			}
			code = exit.ExitCode()
		}
		if ctx.Err() != nil {
			t.Fatalf("grade deadline: %s", diag.Bytes())
		}
		return code, out.Bytes(), diag.Bytes()
	}
	authorize := func(base []string) []string {
		code, out, diag := run(append(append([]string{}, base...), "--plan-only"))
		if code != 6 {
			t.Fatalf("plan %d: %s %s", code, out, diag)
		}
		doc := removedObject(t, out)
		digest, err := plan.PlanDigest(doc)
		if err != nil {
			t.Fatal(err)
		}
		totals := requireFixtureType[plan.Object](t, doc["totals"])
		return append(append([]string{}, base...), "--approve", fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], doc["nonce"]))
	}

	if mode != "offline" {
		args = authorize(args)
	}

	// Replay needs a usable set. A run-directory lock may prevent the recording
	// registry from publishing its digest, independently of group bookkeeping.
	if mode == "record" {
		reviewWrite(t, witness, "control", 0600)
		c, _, d := run(args)
		if c != 1 {
			t.Fatalf("healthy recording exit %d: %s", c, d)
		}
		if _, err := os.Stat(filepath.Join(dir, "set", "COMPLETE")); err != nil {
			t.Fatal("healthy recording incomplete", err)
		}
		if err := os.Rename(filepath.Join(dir, "set"), filepath.Join(dir, "control_set")); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(witness); err != nil {
			t.Fatal(err)
		}
		args = authorize(args[:len(args)-2])
	}
	codes := []int{}
	diagnostics := [][]byte{}
	code, out, diag := run(args)
	codes = append(codes, code)
	diagnostics = append(diagnostics, diag)
	if mode == "record" {
		if err := os.Remove(ready); err != nil {
			t.Fatalf("record member absent: %v; code %d: %s", err, code, diag)
		}
		if err := os.Remove(witness); err != nil {
			t.Fatalf("record action: %v; grade %d: %s %s", err, code, out, diag)
		}
		replay := []string{"grade", file, "--json", "--mode", "replay", "--replay-from", filepath.Join(dir, "control_set"), "--seam", "account-home=" + home}
		c, o, d := run(replay)
		codes = append(codes, c)
		diagnostics = append(diagnostics, d)
		out = append(out, o...)
	}
	paths, err := os.ReadFile(witness)
	if err != nil {
		t.Fatalf("mutation absent: %v grade %v: %s %s", err, codes, out, diag)
	}
	if len(strings.Fields(string(paths))) != 1 {
		t.Fatal("action witness", string(paths))
	}
	records := []strictjson.Object{}
	err = filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		data, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		if bytes.Contains(data, []byte(`"judge_input"`)) {
			records = append(records, removedObject(t, data))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantRecords := len(codes)
	if mode == "record" {
		wantRecords++
	}
	if len(records) != wantRecords {
		t.Fatalf("stored records %d want %d; codes %v: %s %s", len(records), wantRecords, codes, out, diag)
	}
	for _, r := range records {
		_, judgeCode := judge.Judge(strictjson.Write(r["judge_input"]))
		if fmt.Sprint(r["exit_code"]) != fmt.Sprint(judgeCode) {
			t.Fatalf("record exit %v judge %d", r["exit_code"], judgeCode)
		}

		if mode != "offline" {
			member := requireFixtureType[plan.Object](t, r["live"])
			summary := requireFixtureType[plan.Object](t, member["summary"])
			if summary["complete"] != true && (mode != "record" || r["mode"] == "replay") {
				t.Fatal("live collection ended early", summary)
			}
		}
		if r["judge_output"] == nil {
			t.Fatal("no judge output")
		}
	}
	for i, code := range codes {
		if action == "Removed" {
			if code != 70 || !bytes.Contains(diagnostics[i], []byte("cleanup failed; directory left behind:")) {
				t.Fatalf("missing-run exit %d: %s", code, diagnostics[i])
			}
		} else {
			// The incomplete offline coverage is provisional; live error-path probes fail.
			want := 1
			if mode == "offline" && !computation {
				want = 4
			}
			if code != want {
				t.Fatalf("locked-run exit %d want %d: %s", code, want, diagnostics[i])
			}
		}
	}
	err = filepath.WalkDir(tmp, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), "pql-run-") {
			entries, e := os.ReadDir(path)
			if e != nil {
				return e
			}
			// Recording-set recovery lists are durable until delete-recording (QL55).
			for _, entry := range entries {
				if entry.Name() == "process.json" && !entry.Type().IsRegular() {
					t.Error("cleanup retained a hostile publication entry")
				}
				if entry.Name() != "started-sets.json" && entry.Name() != "process.json" {
					t.Errorf("cleanup left %s", entry.Name())
				}
			}
			if mode != "record" {
				t.Errorf("cleanup left run directory %s", d.Name())
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	removedDirectoryMembers(t, members, false)

}

func removedLiveSubject(t *testing.T, sf strictjson.Object, mcp bool) {
	sf["runbooks"] = plan.Array{}
	live := requireFixtureType[plan.Object](t, sf["live"])
	live["commands"], live["credentials"], live["config_paths"], live["mcp"], live["sync"] = plan.Array{}, plan.Array{}, plan.Array{}, "none", "none"
	steps := plan.Array{}
	for _, name := range []string{"first", "last"} {
		live["commands"] = append(requireFixtureType[plan.Array](t, live["commands"]), plan.Object{"words": plan.Array{name}, "remote_effect": "none", "remote_safe": nil, "local_writes": false, "calls": plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}, "cost_per_call": "0", "needs_credential": false, "network_down": "fails", "live_args": plan.Array{}, "fallback": plan.Array{}, "store_only_args": nil, "prints_source": false, "per_grade_arg": nil, "volatile": plan.Object{"request": plan.Array{}, "response": plan.Array{}, "output": plan.Array{}}, "links": plan.Array{}, "end_marker": nil})
		call := plan.Object{"words": plan.Array{name}}
		if mcp {
			call = plan.Object{"tool": "read", "arguments": plan.Object{}}
		}
		ch := reviewCheck()
		ch["expects_truncation"], ch["compares"] = false, nil
		steps = append(steps, plan.Object{"name": name, "call": call, "budget_seconds": strictjson.Number("2"), "checks": plan.Array{ch}})
	}
	live["runbooks"] = plan.Array{plan.Object{"name": "book", "modes": plan.Array{"live", "replay"}, "steps": steps}}
	if mcp {
		tool := plan.Object{"name": "read", "remote_effect": "none", "remote_safe": nil, "local_writes": false, "calls": plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}, "cost_per_call": "0", "needs_credential": false, "per_grade_arg": nil, "budget_seconds": strictjson.Number("2"), "arguments": plan.Object{}, "invalid_arguments": nil, "result_bound": nil, "volatile": plan.Object{"request": plan.Array{}, "response": plan.Array{}, "output": plan.Array{}}, "links": plan.Array{}, "end_marker": nil}
		live["mcp"] = plan.Object{"executable": nil, "args": plan.Array{"mcp"}, "revision": "2026-07-28", "calls_per_start": plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}, "start_budget_seconds": strictjson.Number("2"), "tools": plan.Array{tool}, "output_budget": "none"}
	}
}

func removedObject(t *testing.T, raw []byte) strictjson.Object {
	t.Helper()
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
	if !ok {
		t.Fatalf("invalid JSON: %s", raw)
	}
	o, ok := v.(strictjson.Object)
	if !ok {
		t.Fatalf("not object: %s", raw)
	}
	return o
}

func resetRemovedDirectory(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "darwin" {
		for _, args := range [][]string{{"/usr/bin/chflags", "-R", "nouchg,nouappnd", dir}, {"/bin/chmod", "-RN", dir}} {
			if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
				t.Errorf("reset: %v %s", err, out)
			}
		}
	}
	if out, err := exec.Command("/bin/chmod", "-R", "u+rwx", dir).CombinedOutput(); err != nil {
		t.Errorf("reset: %v %s", err, out)
	}
}

// The existing killed-helper switch bypasses TestMain's temporary directory.
// This helper uses only parent-owned paths and is deliberately left for the
// engine's process-group cleanup; the deadline also bounds a broken cleanup.
func TestRemovedDirectoryGroupMember(t *testing.T) {
	path := os.Getenv("PQL_REMOVED_MEMBER_LOG")
	if path == "" {
		return
	}
	start, err := throwaway.ProcessStart(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	leaderStart, err := throwaway.ProcessStart(syscall.Getpgrp())
	if err != nil {
		t.Fatal(err)
	}
	_, err = fmt.Fprintf(f, "%d %s %d %s\n", os.Getpid(), start, syscall.Getpgrp(), leaderStart)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	ready := os.Getenv("PQL_REMOVED_MEMBER_READY")
	if err := os.WriteFile(ready+".pending", []byte("ready"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(ready+".pending", ready); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Second)
}

func removedDirectoryMembers(t *testing.T, path string, cleanup bool) {
	t.Helper()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && cleanup {
		return
	}
	if err != nil {
		t.Fatal(err)
	}

	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 4 {
			t.Errorf("member identity %q", line)
			continue
		}
		for i := 0; i < 4; i += 2 {
			pid, err := strconv.Atoi(fields[i])
			if err != nil {
				t.Error(err)
				continue
			}
			start, err := throwaway.ProcessStart(pid)
			if errors.Is(err, os.ErrNotExist) || err == nil && start != fields[i+1] {
				continue
			}
			if err != nil {
				t.Error(err)
				continue
			}
			if !cleanup {
				t.Errorf("subject group process %d survived", pid)
			}
			if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
				t.Error(err)
			}
		}
	}

}

// RunRemovedDirectoryLiveGrades lets external process tests keep their fake
// HTTP server outside the command package's dependency boundary.
func RunRemovedDirectoryLiveGrades(t *testing.T, engine, origin string) {
	for _, row := range runDirectoryActions() {
		for _, mode := range []string{"live", "record", "mcp"} {
			t.Run(row.name+mode, func(t *testing.T) {
				t.Parallel()
				removedGradeSlots <- struct{}{}
				defer func() { <-removedGradeSlots }()
				actualMode := mode
				if mode == "mcp" {
					actualMode = "live"
				}
				removedDirectoryGrade(t, engine, row.name, row.command, actualMode, false, mode == "mcp", origin)
			})
		}
	}
}
