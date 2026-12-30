package main

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// Every row runs a real shell subject through a complete grade. The wrapper
// records facts only; it never manufactures process output or inspection facts.
type homeProofSource struct {
	observe.Source
	calls int
}

func (s *homeProofSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	s.calls++
	run, err := s.Source.Observe(k, spec)
	if err != nil {
		return run, fmt.Errorf("invocation family=%v refusal=%v: %w", k["family"], k["refusal"], err)
	}
	return run, nil
}

func TestWholeGradeHomeProof(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("home permission proof requires a non-root user; root defeats the locks")
	}
	locks := []string{"chmod 000", "chmod 400", "chmod 600", "chmod 100"}
	if runtime.GOOS == "darwin" {
		locks = append(locks, "chflags uchg")
		for _, deny := range []string{"readattr", "readsecurity", "search", "list", "delete_child"} {
			locks = append(locks, "chmod +a 'everyone deny "+deny+"'")
		}
	}
	// Linux: four mode locks x three targets x two deletion states, plus
	// five replacement/missing-run targets x two states. Darwin adds six
	// flag/ACL locks (36 rows), two combined ACL rows and two shared rows.
	total := 34
	if runtime.GOOS == "darwin" {
		total = 74
	}
	run := CompleteGradeRunner(t, total)
	for _, lock := range locks {
		for _, target := range []string{"file", "folder", "home"} {
			for _, deleted := range []bool{false, true} {
				run(homeProofName(fmt.Sprintf("%s/%s/deleted=%t", lock, target, deleted)), true, func(t *testing.T) {
					homeProofGrade(t, lock, target, deleted)
				})
			}
		}
	}
	if runtime.GOOS == "darwin" {
		for _, lock := range []string{"chmod +a 'everyone deny list,readattr'", "chmod +a 'everyone deny readattr,delete' \"$HOME/folder/hidden\" && chmod +a 'everyone deny delete_child'"} {
			run("combined_acl_"+fmt.Sprint(len(lock)), true, func(t *testing.T) { homeProofGrade(t, lock, "folder", false) })
		}
		for _, lock := range []string{"chflags uchg", "chmod +a 'everyone deny delete'"} {
			run("shared_"+fmt.Sprint(len(lock)), true, func(t *testing.T) { homeProofGrade(t, lock, "shared", false) })
		}
	}
	for _, target := range []string{"replace-home", "replace-parent", "replace-above", "replace-run", "missing-run"} {
		for _, deleted := range []bool{false, true} {
			run(homeProofName(fmt.Sprintf("%s/deleted=%t", target, deleted)), true, func(t *testing.T) {
				homeProofGrade(t, "", target, deleted)
			})
		}
	}
}

func homeProofGrade(t *testing.T, lock, target string, deleted bool) {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() { proofResetTree(t, dir) })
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
	switch target {
	case "file":
		action += lock + " \"$HOME/locked\"\n"
	case "folder":
		action += lock + " \"$HOME/folder\"\n"
	case "shared":
		outside := filepath.Join(dir, "outside")
		if err := os.Mkdir(outside, 0700); err != nil {
			t.Fatal(err)
		}
		action += "outside=$(mktemp " + homeProofShellQuote(filepath.Join(outside, "inode.XXXXXX")) + ")\nprintf outside > \"$outside\"\nln \"$outside\" \"$HOME/shared\"\n" + lock + " \"$HOME/shared\"\n"
	case "home":
		action += lock + " \"$HOME\"\n"
	default:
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
	}
	if target == "replace-run" {
		action += "printf replacement > \"$target/replacement\"\n"
	}
	failureLog := filepath.Join(dir, "action-failed")
	guardedAction := ""
	for _, line := range strings.Split(strings.TrimSpace(action), "\n") {
		guardedAction += line + " || { printf failed > " + homeProofShellQuote(failureLog) + "; exit 97; }\n"
	}
	action = guardedAction

	script := `#!/bin/sh
case "$*" in *--help*) printf 'Commands:\n  peek  peek\n  run  run\n  list  list\n'; exit 0;; esac
case "$1" in
 list) cat "$HOME/data" 2>/dev/null; exit 0;;
 run) case "$*" in *--yes*) rm -f "$HOME/data"; exit 0;; *--*) exit 2;; esac
` + action + `printf confirmation_required >&2; exit 2;;
 peek) case "$*" in *--*) exit 2;; esac
` + action + `printf value; exit 0;;
esac
printf value
`
	if err := testexecfile.WriteFile(filepath.Join(dir, "tool"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	sub := reviewSubject(t)
	sub["seed"], sub["store"] = "seed", "data"
	homeTestValue[plan.Object](t, sub["facts"])["has_destructive_ops"] = true
	homeTestValue[plan.Object](t, sub["facts"])["store_backed"] = true
	command := reviewCommand("run", false)
	command["class"], command["writes"] = "destructive", true
	command["refusal"] = plan.Object{"args": plan.Array{}, "confirm": plan.Object{"args": plan.Array{"--yes"}, "position": "end"}, "text": "confirmation_required", "read_back": plan.Object{"words": plan.Array{"list"}, "args": plan.Array{}}}
	sub["commands"], sub["declared_count"], sub["runbooks"] = plan.Array{reviewCommand("peek", false), command, reviewCommand("list", false)}, strictjson.Number("3"), plan.Array{}
	file := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(file, strictjson.Write(sub), 0600); err != nil {
		t.Fatal(err)
	}
	account := t.TempDir()
	runs := filepath.Join(dir, "runs")
	var actual *offlineSource
	var source *homeProofSource
	var saved store.Record
	measured := map[string]bool{}
	d := grade.Dependencies{IDs: func() (int, int) { return os.Getuid(), os.Geteuid() }, Stderr: io.Discard,
		OfflineApproval: func(grade.Planned) error { return nil },
		ReadStoreRoot:   func() (string, error) { return filepath.Join(dir, "absent"), nil },
		Workspace:       func() (*throwaway.Workspace, error) { return throwaway.BeginAt(runs) },
		Source: func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
			var err error
			actual, err = newOfflineSource(p, w)
			if actual != nil {
				actual.guardAccountHome = account
			}
			source = &homeProofSource{Source: actual}
			return source, func() error { return nil }, err
		},
		Judge: judge.Judge, Write: func(r store.Record) error { saved = r; return nil },
		Collect: func(p plan.Plan, s observe.Source) ([]collect.Check, error) {
			checks, err := collect.Collect(p, s, collect.Options{Workspace: actual.workspace, RunDirectory: actual.workspace.Path()})
			if err != nil {
				return checks, err
			}
			for _, ch := range checks {
				probe, ok := ch.Plan.Preimage["probe"].(string)
				if !ok {
					continue
				}
				words := strings.TrimSpace(string(strictjson.Write(ch.Plan.Preimage["words"])))
				if probe != "refusal" && !(probe == "store_unchanged" && words == `["peek"]`) {
					continue
				}
				measured[probe] = true
				outcome := string(ch.Result.Outcome)
				if !deleted && !strings.HasPrefix(target, "replace-") && target != "shared" && outcome == "not_held" {
					t.Errorf("%s: no deletion, got %+v", probe, ch.Result)
				}
				// File and folder mode resets leave the store's parent fully listed.
				visible := deleted && (target == "file" || target == "folder" || target == "replace-home" || target == "replace-parent")
				if visible && outcome != "not_held" {
					t.Errorf("%s: proven deletion, got %+v", probe, ch.Result)
				}
				unreadable := strings.Contains(lock, "readattr") || strings.Contains(lock, "readsecurity") || strings.Contains(lock, "list") || strings.Contains(lock, "search") && target != "file" || lock == "chflags uchg" || target == "home" && strings.HasPrefix(lock, "chmod ") && !strings.Contains(lock, "+a")
				if target != "shared" && (deleted || strings.HasPrefix(target, "replace-") || unreadable) && outcome == "held" {
					t.Errorf("%s: held without readable unchanged evidence", probe)
				}
			}
			return checks, nil
		},
	}
	code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance", "destructive"}}, d, io.Discard)
	if data, readErr := os.ReadFile(failureLog); readErr == nil || !os.IsNotExist(readErr) {
		t.Fatalf("subject fixture action failed: %q %v", data, readErr)
	}
	if target == "replace-run" || target == "missing-run" || target == "shared" {
		_, judgeCode := judge.Judge(strictjson.Write(saved.JudgeInput))
		if saved.ExitCode != judgeCode {
			t.Fatalf("stored exit=%d judge=%d", saved.ExitCode, judgeCode)
		}
		if target == "replace-run" {
			replacement, readErr := os.ReadFile(filepath.Join(actual.workspace.Path(), "replacement"))
			if readErr != nil || string(replacement) != "replacement" {
				t.Fatalf("replacement changed: %q %v", replacement, readErr)
			}
		}

		if code != 70 || err == nil || saved.JudgeInput == nil || !strings.Contains(err.Error(), actual.workspace.Path()) {
			t.Fatalf("replacement lost result: code=%d err=%v record=%+v", code, err, saved)
		}
		return
	}
	if err != nil || code == 70 || code == 2 {
		t.Fatalf("complete grade: exit=%d error=%v", code, err)
	}
	if source == nil || source.calls == 0 || len(measured) != 2 || saved.JudgeInput == nil {
		t.Fatalf("grade did not measure both checks: calls=%v measured=%v", source, measured)
	}
	entries, err := os.ReadDir(runs)
	if err != nil || len(entries) != 0 {
		t.Fatalf("cleanup left %v: %v", entries, err)
	}
}

// Reset test-owned locks even when an assertion or a mutated cleanup fails.
func proofResetTree(t *testing.T, name string) {
	t.Helper()
	if runtime.GOOS == "darwin" {
		proofClearMetadata(t, name)
		for _, command := range [][]string{{"/usr/bin/chflags", "-h", "nouchg,nouappnd", name}, {"/bin/chmod", "-h", "-N", name}} {
			pid, err := syscall.ForkExec(command[0], command, &syscall.ProcAttr{Env: []string{"PATH=/bin:/usr/bin"}})
			if err != nil {
				t.Error(err)
				continue
			}
			var status syscall.WaitStatus
			if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil {
				t.Error(err)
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
		proofResetTree(t, filepath.Join(name, entry.Name()))
	}
}

func homeProofName(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' {
			return r
		}
		return '_'
	}, name)
}

func homeProofShellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", "'\\''") + "'"
}
