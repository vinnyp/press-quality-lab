package main

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// QE17 QD6 QE26: actual remote/destructive help runs after the complete warning
// and store disclosure. Ignoring help can write outside HOME; the only target
// here is a file owned by this test. The grade retains the limit in its result.
func TestCurrentHelpActionAndStoreDisclosure(t *testing.T) {
	// QE17 QD6 QE26

	marker := filepath.Join(t.TempDir(), "help-action")
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	script := "case \"$*\" in\n '--help') printf 'Commands:\\n  purge  purge\\n';;\n 'purge --help') printf '%s' \"$HOME\" > " + quote(marker) + "; printf leaf;;\n *) exit 8;;\n esac\n"
	s, _, _ := offlineTestSource(t, script, "")
	sub, parseErr := subject.Parse([]byte(pipelineSubject))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	sub["subject_file_version"], sub["binary"], sub["declared_count"] = "1.5", "tool", strictjson.Number("1")
	sub["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{"purge"}, "changes_remote": true, "class": "destructive", "writes": true, "exit_codes": nil, "byte_bound": nil, "budget_seconds": strictjson.Number("1")}}
	file := filepath.Join(filepath.Dir(s.resolver.Subject.Executable), "subject.json")
	if err := os.WriteFile(file, strictjson.Write(sub), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := store.ApplicationSupportRoot()
	if err != nil {
		t.Fatal(err)
	}
	var diagnostic bytes.Buffer
	var result grade.Result
	approved := false
	d := grade.Dependencies{Result: &result, IDs: func() (int, int) { return 1000, 1000 }, Stderr: io.Discard,
		ReadStoreRoot: func() (string, error) { return filepath.Join(t.TempDir(), "absent"), nil },
		Workspace:     func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(t.TempDir(), "run")) },
		Write:         func(store.Record) error { return nil },
		OfflineApproval: func(p grade.Planned) error {
			if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("help started before approval", err)
			}
			err := approveOffline(commandOptions{ApproveUnconfined: true, Diagnostic: &diagnostic}, p)
			approved = err == nil
			return err
		},
		Source: func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
			text := diagnostic.String()
			list := strings.Index(text, "No commands or calls without a statement.")
			warning := strings.Index(text, "The subject and the subject file's computations run with your own privileges.")
			disclosure := strings.Index(text, fmt.Sprintf("The store is %q.", root))
			if !approved || list < 0 || warning <= list || disclosure <= warning {
				t.Fatal("start before ordered warning/store disclosure", text)
			}
			source, err := newOfflineSource(p, w)
			return source, nil, err
		}}
	code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance"}}, d, io.Discard)
	if err != nil || code == 70 {
		t.Fatal(code, err)
	}
	home, err := os.ReadFile(marker)
	if err != nil || len(home) == 0 || string(home) == filepath.Dir(marker) {
		t.Fatal("remote help did not act outside its temporary home", string(home), err)
	}
	if !strings.Contains(diagnostic.String(), "Every command is asked for help, remote ones included. A subject that ignores the request runs the command.") {
		t.Fatal(diagnostic.String())
	}
	report := string(strictjson.Write(result.Report()))
	if !strings.Contains(report, "ignores") || !strings.Contains(report, "help") {
		t.Fatal("help limit missing from result", report)
	}
}

// QE17: the promised deletion instructions distinguish records from baselines
// and give the native store location on both supported operating systems.
func TestCurrentRecordDeletionGuide(t *testing.T) {
	// QE17

	raw, err := os.ReadFile("../../docs/offline-checks.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, fragment := range []string{"### Delete one offline record", "Library/Application Support/pql/", "XDG_CONFIG_HOME", `ls -lt "$dir"/*.json`, `rm "$dir/<name>.json"`, "Do not remove anything in the `baselines` directory"} {
		if !strings.Contains(text, fragment) {
			t.Errorf("missing deletion instruction %q", fragment)
		}
	}
}

// QE23 QE16: every removed offline infrastructure flag is now a malformed
// command line, before subject access, with the current report on --json.
func TestCurrentRemovedFlags(t *testing.T) {
	// QE16 QE23

	if scriptedSteeringFlags() {
		t.Skip("removed flags apply to the released build")
	}
	for _, command := range []string{"grade", "anchor"} {
		for _, flag := range []string{"--named-list", "--verifier", "--host", "--behaviour"} {
			var out, diagnostic bytes.Buffer
			code := run([]string{command, "absent", flag, "old", "--json"}, strings.NewReader(""), &out, &diagnostic)
			lines := strings.Split(strings.TrimSpace(diagnostic.String()), "\n")
			var report strictjson.Object
			if code != 64 || out.Len() != 0 || len(lines) == 0 {
				t.Fatal(command, flag, code, out.String(), diagnostic.String())
			}
			value, ok := strictjson.Read([]byte(lines[len(lines)-1]), strictjson.Bounds{Bytes: 1 << 20, Depth: 64}, nil)
			if !ok {
				t.Fatal(diagnostic.String())
			}
			report = requireFixtureType[strictjson.Object](t, value)
			if report["report_version"] != "6" || report["rules"] != nil || report["host"] != "not_determined" {
				t.Fatal(report)
			}
		}
	}
}

// QE26 QE23: a foreign-baseline refusal names every file-level edit without
// asking for approval or constructing a source, even with the approval flag.
func TestCurrentForeignRefusalEdits(t *testing.T) {
	// QE23 QE26

	s, _, _ := offlineTestSource(t, "exit 8\n", "")
	sub, parseErr := subject.Parse([]byte(pipelineSubject))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	sub["binary"] = "tool"
	commands := requireFixtureType[strictjson.Array](t, sub["commands"])
	delete(requireFixtureType[strictjson.Object](t, commands[0]), "changes_remote")
	file := filepath.Join(filepath.Dir(s.resolver.Subject.Executable), "subject.json")
	if err := os.WriteFile(file, strictjson.Write(sub), 0600); err != nil {
		t.Fatal(err)
	}
	baseline, err := os.ReadFile("../../docs/specs/conformance-collection-1.0/examples/baseline-01.json")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "baseline.json")
	if err := os.WriteFile(path, baseline, 0600); err != nil {
		t.Fatal(err)
	}
	old := collectionDependencies
	t.Cleanup(func() { collectionDependencies = old })
	collectionDependencies = func(o commandOptions) grade.Dependencies {
		d := old(o)
		d.IDs = func() (int, int) { return 1000, 1000 }
		d.Workspace = func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(t.TempDir(), "run")) }
		d.Source = func(grade.Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
			t.Fatal("foreign baseline started source")
			return nil, nil, nil
		}
		return d
	}
	var out, diagnostic bytes.Buffer
	code := run([]string{"grade", file, "--baseline", path, "--json", "--approve-unconfined"}, strings.NewReader("yes\n"), &out, &diagnostic)
	text := diagnostic.String()
	if code != 2 || out.Len() != 0 || !strings.Contains(text, `Command []: set changes_remote to true or false`) || !strings.Contains(text, "Anchor again. Accepted regressions and retired checks must be entered again.") || !strings.Contains(text, `"refusal":{"cause":"baseline_confined","rule":"QR22"}`) {
		t.Fatal(code, text)
	}
	if strings.Contains(text, "Approve this offline run?") {
		t.Fatal("question before foreign refusal", text)
	}
}

// QE23: the compared places are read before the engine's fast control starts.
// This synthetic control writes only the test-owned ambient home's store. A
// snapshot taken after that control would miss its change.
func TestCurrentSnapshotBeforeControls(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	s, _, _ := offlineTestSource(t, "exit 0\n", "")
	s.guardAccountHome = t.TempDir()
	s.resolver.Planned.Subject["store"] = "store"
	storePath := filepath.Join(home, "store")
	if err := os.WriteFile(storePath, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	control := filepath.Join(t.TempDir(), "control")
	quote := func(v string) string { return "'" + strings.ReplaceAll(v, "'", "'\\''") + "'" }
	if err := testexecfile.WriteFile(control, []byte("#!/bin/sh\nprintf changed-longer > "+quote(storePath)+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	staged, err := s.workspace.StageLive(control, true, filepath.Dir(control))
	if err != nil {
		t.Fatal(err)
	}
	s.engine = staged
	snapshot, err := offlineCopySnapshot(staged.Path)
	if err != nil {
		t.Fatal(err)
	}
	s.snapshots[staged.Path] = snapshot
	if _, err := s.Controls(); err != nil {
		t.Fatal(err)
	}
	changes, _, err := s.OfflineHomeChanges()
	if err != nil || len(changes) != 1 || changes[0] != "store" {
		t.Fatal("control change missed by late home snapshot", changes, err)
	}
}

// QE26: destructive names come from the parser and planner's actual required
// set. A declared local action outside that set, a remote action, and an
// unstated action must not appear beside the one local authored action.
func TestCurrentDestructiveWarningPlan(t *testing.T) {
	s, _, _ := offlineTestSource(t, "exit 8\n", "")
	sub, parseErr := subject.Parse([]byte(pipelineSubject))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	sub["binary"], sub["declared_count"] = "tool", strictjson.Number("4")
	requireFixtureType[strictjson.Object](t, sub["facts"])["has_destructive_ops"] = true
	commands, books := strictjson.Array{}, strictjson.Array{}
	for _, name := range []string{"local", "remote", "unstated", "outside"} {
		c := strictjson.Object{"words": strictjson.Array{name}, "class": "destructive", "writes": true, "exit_codes": nil, "byte_bound": nil, "budget_seconds": strictjson.Number("1")}
		if name != "unstated" {
			c["changes_remote"] = name == "remote"
		}
		commands = append(commands, c)
		if name != "outside" {
			books = append(books, strictjson.Object{"name": name, "steps": strictjson.Array{strictjson.Object{"name": "step", "words": strictjson.Array{name}, "budget_seconds": strictjson.Number("1"), "checks": strictjson.Array{strictjson.Object{"dimension": "execution", "predicate": "stdout_equals", "path": nil, "expected": strictjson.Object{"literal": "done"}, "precondition": nil, "exit_codes": nil}}}}})
		}
	}
	sub["commands"], sub["runbooks"] = commands, books
	file := filepath.Join(filepath.Dir(s.resolver.Subject.Executable), "subject.json")
	if err := os.WriteFile(file, strictjson.Write(sub), 0600); err != nil {
		t.Fatal(err)
	}
	var diagnostic bytes.Buffer
	seen := false
	d := grade.Dependencies{IDs: func() (int, int) { return 1000, 1000 }, Stderr: io.Discard,
		ReadStoreRoot: func() (string, error) { return filepath.Join(t.TempDir(), "absent"), nil },
		Workspace:     func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(t.TempDir(), "run")) },
		OfflineApproval: func(p grade.Planned) error {
			seen = true
			approvalErr := approveOffline(commandOptions{Input: strings.NewReader(""), Diagnostic: &diagnostic}, p)
			text := diagnostic.String()
			if !strings.Contains(text, `Destructive commands in the required set: ["local"].`) {
				t.Fatal("real required-set commands lost or misclassified", text)
			}
			return approvalErr
		},
		Source: func(grade.Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
			t.Fatal("source started after refusal")
			return nil, nil, nil
		}}
	code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance", "destructive"}}, d, io.Discard)
	var refusal *grade.Error
	if !seen || code != 2 || !errors.As(err, &refusal) || refusal.Rule != "QE26" || refusal.Cause != "approval_missing" {
		t.Fatal(seen, code, err)
	}
}
