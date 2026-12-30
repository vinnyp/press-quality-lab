package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// The first operation of the synthetic subject records every start outside HOME.
func remoteStartSource(t *testing.T, listing string, helpCode int, rootHelp ...string) (*offlineSource, string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "starts")
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	root := "Commands:\n  records  records\n"
	if len(rootHelp) > 0 {
		root = rootHelp[0]
	}
	script := "printf '%s\\n' \"$*\" >> " + quote(log) + "\n" +
		"case \"$*\" in\n '--help') printf '%s' " + quote(root) + ";;\n 'records --help') printf '%s' " + quote(listing) + "; exit " + fmt.Sprint(helpCode) + ";;\n *' --help') printf 'leaf';;\n *--pql-no-such-flag-7b3e*) printf 'unknown --pql-no-such-flag-7b3e' >&2; exit 2;;\n *" + strings.Repeat("a", 4096) + "*) printf 'argument too long' >&2; exit 2;;\n *) printf 'value';;\n esac\n"
	s, _, _ := offlineTestSource(t, script, "")
	return s, log
}

func remoteStartPlan(t *testing.T, s *offlineSource, words plan.Array, statement any, takes bool, offline plan.Array) plan.Plan {
	t.Helper()
	c := plan.Object{"words": plan.Array{"records"}, "class": "safe", "writes": true, "budget_seconds": strictjson.Number("1")}
	if statement != nil {
		c["changes_remote"] = statement
	}
	if takes {
		c["takes_arguments"] = true
	}
	sub := subject.File{"subject_file_version": "1.5", "commands": plan.Array{c}, "declared_count": strictjson.Number("1"), "runbooks": plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "step", "words": words, "budget_seconds": strictjson.Number("1"), "checks": plan.Array{plan.Object{"dimension": "execution", "predicate": "stdout_equals", "expected": plan.Object{"literal": "value"}}}}}}}, "offline": offline}
	s.resolver.Planned.Subject = sub
	s.callGuard.Subject = sub
	p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
	if err != nil {
		t.Fatal(err)
	}
	// Keep the discovery and authored checks under test; all planning rules still run.
	kept := []plan.Check{}
	remap := map[int]int{}
	for i, ch := range p.Checks {
		if ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == nil {
			remap[i] = len(kept)
			kept = append(kept, ch)
		}
	}
	p.Checks = kept
	for bi := range p.Runbooks {
		for si := range p.Runbooks[bi].Steps {
			step := &p.Runbooks[bi].Steps[si]
			for j, index := range step.Required {
				step.Required[j] = remap[index]
			}
		}
	}
	return p
}

func assertRemoteStarts(t *testing.T, log string, want []string) {
	t.Helper()
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("starts %q want %q", got, want)
	}
}

// QS6 QS14 QS15
// QO8
func TestOfflineRemoteStarts(t *testing.T) {
	for _, r := range []struct {
		name, listing      string
		words              plan.Array
		statement          any
		takes, run, remote bool
		code               int
		offline            plan.Array
		extraHelp          bool
	}{
		{name: "remote help only", words: plan.Array{"records"}, statement: true, remote: true},
		{name: "unstated help only", words: plan.Array{"records"}},
		{name: "authored help is not discovery", words: plan.Array{"records", "--help"}, statement: true, remote: true},
		{name: "visible purge", words: plan.Array{"records", "purge", "42"}, statement: false, listing: "Commands:\n  purge  purge\n", extraHelp: true},
		{name: "hidden purge", words: plan.Array{"records", "purge", "42"}, statement: false, listing: "Commands:\n  purge  (hidden) purge\n"},
		{name: "flag before purge", words: plan.Array{"records", "--json", "purge", "42"}, statement: false, listing: "Commands:\n  purge  (hidden) purge\n"},
		{name: "alias", words: plan.Array{"records", "rm", "42"}, statement: false, takes: true, listing: "Commands:\n  delete, rm  (hidden) delete\n"},
		{name: "cut help", words: plan.Array{"records", "42"}, statement: false, takes: true, listing: "Commands:\n  purge  (hidden) purge\n" + strings.Repeat("x", (1<<20)+1)},
		{name: "failed help", words: plan.Array{"records", "42"}, statement: false, takes: true, listing: "Commands:\n  purge  (hidden) purge\n", code: 2},
		{name: "arguments", words: plan.Array{"records", "42"}, statement: false, takes: true, listing: "Commands:\n  purge  (hidden) purge\n", run: true},
		{name: "arguments still reject purge", words: plan.Array{"records", "purge", "42"}, statement: false, takes: true, listing: "Commands:\n  purge  (hidden) purge\n"},
		{name: "leaf arguments", words: plan.Array{"records", "42"}, statement: false, listing: "leaf", run: true},
		{name: "4095 letters", words: plan.Array{"records", strings.Repeat("a", 4095)}, statement: false, listing: "Commands:\n  purge  (hidden) purge\n"},
		{name: "offline purge", words: plan.Array{"records"}, statement: false, takes: true, listing: "Commands:\n  purge  (hidden) purge\n", offline: plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"records"}}, "args": plan.Array{"purge"}}}},
	} {
		t.Run(r.name, func(t *testing.T) {
			s, log := remoteStartSource(t, r.listing, r.code)
			p := remoteStartPlan(t, s, r.words, r.statement, r.takes, r.offline)
			checks, err := collect.Collect(p, s, collect.Options{RunDirectory: s.workspace.Path()})
			if err != nil {
				t.Fatalf("err %v", err)
			}
			want := []string{"--help", "records --help"}
			if r.extraHelp {
				want = append(want, "records purge --help")
			}
			if r.run {
				want = append(want, strings.Join(mustRemoteStrings(t, r.words), " "))
			}
			assertRemoteStarts(t, log, want)
			authored := 0
			for _, ch := range checks {
				if ch.Plan.Preimage["probe"] == nil {
					authored++
					if !r.run && (ch.Result.Reason != "input_missing" || ch.Result.Cause != "remote_effect_unstated") {
						t.Fatal(ch.Result)
					}
					if r.run && ch.Result.Outcome != "held" {
						t.Fatal(ch.Result)
					}
				}
			}
			if authored != map[bool]int{true: 0, false: 1}[r.remote] {
				t.Fatal("authored results", authored)
			}
		})
	}
}

func mustRemoteStrings(t *testing.T, a plan.Array) []string {
	t.Helper()
	s, err := offlineKeyStrings(a)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// QO8
func TestOfflineGuardWithoutPlanningRule(t *testing.T) {
	s, log := remoteStartSource(t, "Commands:\n  purge  (hidden) purge\n", 0)
	p := remoteStartPlan(t, s, plan.Array{"records", "purge", "42"}, false, true, nil)
	// Deliberately remove all planning and collection policy; call the source itself.
	offlineTestControls(t, s)
	home, e := s.workspace.LiveHome("")
	if e != nil {
		t.Fatal(e)
	}
	key := plan.DiscoveryKey(plan.Array{"records"})
	_, err := s.Observe(observe.Key(key), observe.Spec{HomePath: home, BudgetSeconds: 1, Preimage: map[string]any{"probe": "discovery"}})
	if err != nil {
		t.Fatal(err)
	}
	key = p.Runbooks[0].Steps[0].Key
	_, err = s.Observe(observe.Key(key), observe.Spec{HomePath: home, BudgetSeconds: 1})
	if err == nil || !strings.Contains(err.Error(), "QO8") {
		t.Fatalf("second guard: %v", err)
	}
	assertRemoteStarts(t, log, []string{"records --help"})
}

func selectRemoteChecks(p plan.Plan, keep func(plan.Check) bool) plan.Plan {
	kept := []plan.Check{}
	remap := map[int]int{}
	for i, ch := range p.Checks {
		if keep(ch) {
			remap[i] = len(kept)
			kept = append(kept, ch)
		}
	}
	p.Checks = kept
	for bi := range p.Runbooks {
		for si := range p.Runbooks[bi].Steps {
			step := &p.Runbooks[bi].Steps[si]
			for j, index := range step.Required {
				step.Required[j] = remap[index]
			}
		}
	}
	return p
}

// QO8
func TestOfflineRemoteRunbookStarts(t *testing.T) {
	for _, third := range []any{false, nil} {
		t.Run(fmt.Sprint(third), func(t *testing.T) {
			s, log := remoteStartSource(t, "Commands:\n  first  first\n  second  second\n  third  third\n", 0)
			_ = remoteStartPlan(t, s, plan.Array{"records"}, false, false, nil)
			sub := s.resolver.Planned.Subject
			commands := requireFixtureType[plan.Array](t, sub["commands"])
			steps := plan.Array{}
			for i, name := range []string{"first", "second", "third"} {
				c := plan.Object{"words": plan.Array{"records", name}, "class": "safe", "writes": true, "budget_seconds": strictjson.Number("1")}
				statement := []any{false, true, third}[i]
				if statement != nil {
					c["changes_remote"] = statement
				}
				commands = append(commands, c)
				steps = append(steps, plan.Object{"name": name, "words": plan.Array{"records", name}, "budget_seconds": strictjson.Number("1"), "checks": plan.Array{plan.Object{"dimension": "execution", "predicate": "stdout_equals", "expected": plan.Object{"literal": "value"}}}})
			}
			sub["commands"], sub["declared_count"], sub["runbooks"] = commands, strictjson.Number("4"), plan.Array{plan.Object{"name": "book", "steps": steps}}
			p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
			if err != nil {
				t.Fatal(err)
			}
			p = selectRemoteChecks(p, func(ch plan.Check) bool { return ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == nil })
			checks, err := collect.Collect(p, s, collect.Options{RunDirectory: s.workspace.Path()})
			if err != nil {
				t.Fatal(err)
			}
			assertRemoteStarts(t, log, []string{"--help", "records --help", "records first --help", "records second --help", "records third --help", "records first"})
			for _, ch := range checks {
				if ch.Plan.Preimage["step"] == "second" || ch.Plan.Preimage["step"] == "third" {
					if third != nil || ch.Result.Cause != "remote_effect_unstated" {
						t.Fatal(ch.Result)
					}
				}
			}
		})
	}
}

// QO8 QP20
func TestOfflineRemoteRefusalStarts(t *testing.T) {
	for _, unstated := range []bool{false, true} {
		t.Run(fmt.Sprint(unstated), func(t *testing.T) {
			s, log := remoteStartSource(t, "Commands:\n  read  read\n", 0)
			_ = remoteStartPlan(t, s, plan.Array{"records"}, false, true, nil)
			sub := s.resolver.Planned.Subject
			c := requireFixtureType[plan.Object](t, requireFixtureType[plan.Array](t, sub["commands"])[0])
			c["class"] = "destructive"
			if unstated {
				delete(c, "changes_remote")
			}
			c["refusal"] = plan.Object{"args": plan.Array{"42"}, "confirm": plan.Object{"args": plan.Array{"--yes"}, "position": "end"}, "text": "confirm", "read_back": plan.Object{"words": plan.Array{"records", "read"}, "args": plan.Array{}}}
			sub["commands"] = append(requireFixtureType[plan.Array](t, sub["commands"]), plan.Object{"words": plan.Array{"records", "read"}, "changes_remote": true, "class": "safe", "writes": false, "budget_seconds": strictjson.Number("1")})
			sub["runbooks"], sub["declared_count"] = plan.Array{}, strictjson.Number("2")
			p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope, rulebook.DestructiveScope}})
			if err != nil {
				t.Fatal(err)
			}
			p = selectRemoteChecks(p, func(ch plan.Check) bool {
				return ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == "refusal"
			})
			checks, err := collect.Collect(p, s, collect.Options{RunDirectory: s.workspace.Path()})
			if err != nil {
				t.Fatal(err)
			}
			assertRemoteStarts(t, log, []string{"--help", "records --help", "records read --help"})
			if unstated {
				if len(checks) != 2 || checks[1].Result.Cause != "remote_effect_unstated" {
					t.Fatal(checks)
				}
			} else if len(checks) != 1 {
				t.Fatal(checks)
			}
		})
	}
}

// QO8
func TestOfflineSharedProbeStarts(t *testing.T) {
	for _, injected := range []bool{false, true} {
		t.Run(fmt.Sprint(injected), func(t *testing.T) {
			s, log := remoteStartSource(t, "Commands:\n  purge  (hidden) purge\n", 0)
			var settings plan.Array
			if injected {
				settings = plan.Array{plan.Object{"applies_to": plan.Array{plan.Array{"records"}}, "args": plan.Array{"purge"}}}
			}
			_ = remoteStartPlan(t, s, plan.Array{"records"}, false, false, settings)
			sub := s.resolver.Planned.Subject
			sub["runbooks"] = plan.Array{}
			sub["facts"] = plan.Object{"store_backed": true}
			p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
			if err != nil {
				t.Fatal(err)
			}
			p = selectRemoteChecks(p, func(ch plan.Check) bool {
				switch ch.Preimage["probe"] {
				case "discovery", "unknown_flag", "flag_named", "long_argument":
					return true
				}
				return false
			})
			_, err = collect.Collect(p, s, collect.Options{RunDirectory: s.workspace.Path()})
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"--help", "records --help"}
			if !injected {
				want = append(want, "records", "records --pql-no-such-flag-7b3e", "records "+strings.Repeat("a", 4096))
			}
			assertRemoteStarts(t, log, want)
		})
	}
}

// QO8
func TestOfflineGuardGradeExit(t *testing.T) {
	// QE16

	s, log := remoteStartSource(t, "Commands:\n  purge  (hidden) purge\n", 0)
	sub, parseErr := subject.Parse([]byte(pipelineSubject))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	sub["subject_file_version"], sub["binary"], sub["declared_count"] = "1.5", "tool", strictjson.Number("1")
	sub["commands"] = plan.Array{plan.Object{"words": plan.Array{"records"}, "changes_remote": false, "class": "safe", "writes": true, "exit_codes": nil, "byte_bound": nil, "budget_seconds": strictjson.Number("1")}}
	file := filepath.Join(filepath.Dir(s.resolver.Subject.Executable), "subject.json")
	if err := os.WriteFile(file, strictjson.Write(sub), 0600); err != nil {
		t.Fatal(err)
	}
	judges := 0
	var actual *offlineSource
	d := grade.Dependencies{OfflineApproval: func(grade.Planned) error { return nil }, IDs: func() (int, int) { return 1000, 1000 }, ReadStoreRoot: func() (string, error) { return filepath.Join(t.TempDir(), "absent"), nil }, Stderr: io.Discard,
		Workspace: func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(t.TempDir(), "run")) },
		Judge:     func(raw []byte) ([]byte, int) { judges++; return judge.Judge(raw) },
		Source: func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
			var err error
			actual, err = newOfflineSource(p, w)
			return actual, func() error { return nil }, err
		},
		Collect: func(_ plan.Plan, source observe.Source) ([]collect.Check, error) {
			// Bypass the planner and collector, preserving the source's real help history.
			if _, err := source.Controls(); err != nil {
				return nil, err
			}
			home, err := actual.workspace.LiveHome("")
			if err != nil {
				return nil, err
			}
			_, err = source.Observe(observe.Key(plan.DiscoveryKey(plan.Array{"records"})), observe.Spec{HomePath: home, BudgetSeconds: 1, Preimage: map[string]any{"probe": "discovery"}})
			if err != nil {
				return nil, err
			}
			_, err = source.Observe(observe.Key(plan.SubjectKey(sub, plan.Array{"records", "purge", "42"}, "seed", nil, nil)), observe.Spec{HomePath: home, BudgetSeconds: 1})
			return nil, err
		}, Write: func(store.Record) error { t.Fatal("guard fault stored a verdict"); return nil },
	}
	var out bytes.Buffer
	code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance"}, JSON: true}, d, &out)
	if code != 70 || err == nil || !strings.Contains(err.Error(), "QO8") || judges != 1 || bytes.Contains(out.Bytes(), []byte(`"verdict"`)) {
		t.Fatalf("code %d err %v judges %d output %s", code, err, judges, out.String())
	}
	assertRemoteStarts(t, log, []string{"records --help"})
}

func TestOfflineNeverAskedStarts(t *testing.T) {
	s, log := remoteStartSource(t, "unused", 0, "leaf")
	p := remoteStartPlan(t, s, plan.Array{"records", "purge", "42"}, false, false, nil)
	checks, err := collect.Collect(p, s, collect.Options{RunDirectory: s.workspace.Path()})
	if err != nil {
		t.Fatal(err)
	}
	assertRemoteStarts(t, log, []string{"--help"})
	if len(checks) != 2 || checks[1].Result.Cause != "remote_effect_unstated" || checks[1].Plan.Remote.Reasons[0].Help != "not_asked" {
		t.Fatal(checks)
	}
}

func TestOfflineComputationStartsApart(t *testing.T) {
	s, subjectLog := remoteStartSource(t, "leaf", 0)
	_ = remoteStartPlan(t, s, plan.Array{"records", "42"}, false, false, nil)
	sub := s.resolver.Planned.Subject
	computationLog := filepath.Join(t.TempDir(), "computation-starts")
	script := []byte("#!/bin/sh\nprintf 'computation\\n' >> '" + computationLog + "'\nprintf '\"value\"'\n")
	executable := filepath.Join(filepath.Dir(s.resolver.Subject.Executable), "compute")
	if err := testexecfile.WriteFile(executable, script, 0700); err != nil {
		t.Fatal(err)
	}
	step := requireFixtureType[plan.Object](t, requireFixtureType[plan.Array](t, requireFixtureType[plan.Object](t, requireFixtureType[plan.Array](t, sub["runbooks"])[0])["steps"])[0])
	requireFixtureType[plan.Object](t, requireFixtureType[plan.Array](t, step["checks"])[0])["expected"] = plan.Object{"computation": plan.Object{"argv": plan.Array{"compute"}, "budget_seconds": strictjson.Number("1"), "declared_files": plan.Array{}, "captures": plan.Array{}}}
	p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}, Files: map[string][]byte{"compute": script}})
	if err != nil {
		t.Fatal(err)
	}
	p = selectRemoteChecks(p, func(ch plan.Check) bool { return ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == nil })
	planned := s.resolver.Planned
	planned.Plan = p
	planned.DeclaredFiles = map[string]string{"compute": executable}
	planned.Executables = map[string]grade.Executable{"compute": {Path: executable, Digest: fmt.Sprintf("%x", sha256.Sum256(script))}}
	s, err = newOfflineSource(planned, s.workspace)
	if err != nil {
		t.Fatal(err)
	}
	checks, err := collect.Collect(p, s, collect.Options{RunDirectory: s.workspace.Path()})
	if err != nil {
		t.Fatal(err)
	}
	assertRemoteStarts(t, subjectLog, []string{"--help", "records --help", "records 42"})
	assertRemoteStarts(t, computationLog, []string{"computation"})
	if len(checks) != 2 || checks[1].Result.Outcome != "held" {
		t.Fatal(checks)
	}
}

// QO8 QP20
func TestOfflineRefusalConfirmationSubcommandStarts(t *testing.T) {
	s, log := remoteStartSource(t, "Commands:\n  purge  (hidden) purge\n", 0)
	_ = remoteStartPlan(t, s, plan.Array{"records"}, false, true, nil)
	sub := s.resolver.Planned.Subject
	c := requireFixtureType[plan.Object](t, requireFixtureType[plan.Array](t, sub["commands"])[0])
	c["class"] = "destructive"
	c["refusal"] = plan.Object{"args": plan.Array{"42"}, "confirm": plan.Object{"args": plan.Array{"purge"}, "position": "after_words"}, "text": "confirm"}
	sub["runbooks"] = plan.Array{}
	p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope, rulebook.DestructiveScope}})
	if err != nil {
		t.Fatal(err)
	}
	p = selectRemoteChecks(p, func(ch plan.Check) bool {
		return ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == "refusal"
	})
	checks, err := collect.Collect(p, s, collect.Options{RunDirectory: s.workspace.Path()})
	if err != nil {
		t.Fatal(err)
	}
	assertRemoteStarts(t, log, []string{"--help", "records --help"})
	if len(checks) != 2 || checks[1].Result.Cause != "remote_effect_unstated" {
		t.Fatal(checks)
	}
}

func TestOfflineUnstatedDestructiveDiscoveryStarts(t *testing.T) {
	s, log := remoteStartSource(t, "leaf", 0)
	_ = remoteStartPlan(t, s, plan.Array{"records"}, nil, false, nil)
	sub := s.resolver.Planned.Subject
	requireFixtureType[plan.Object](t, requireFixtureType[plan.Array](t, sub["commands"])[0])["class"] = "destructive"
	sub["runbooks"] = plan.Array{}
	p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
	if err != nil {
		t.Fatal(err)
	}
	p = selectRemoteChecks(p, func(ch plan.Check) bool { return ch.Preimage["probe"] == "discovery" })
	checks, err := collect.Collect(p, s, collect.Options{RunDirectory: s.workspace.Path()})
	if err != nil {
		t.Fatal(err)
	}
	assertRemoteStarts(t, log, []string{"--help", "records --help"})
	if len(checks) != 1 || checks[0].Result.Cause != "remote_effect_unstated" {
		t.Fatal(checks)
	}
}

func TestOfflineBareAndGroupProbeStarts(t *testing.T) {
	s, log := remoteStartSource(t, "Commands:\n  purge  (hidden) purge\n", 0)
	_ = remoteStartPlan(t, s, plan.Array{"records"}, false, false, nil)
	sub := s.resolver.Planned.Subject
	sub["commands"] = append(requireFixtureType[plan.Array](t, sub["commands"]), plan.Object{"words": plan.Array{}, "changes_remote": false, "class": "safe", "writes": true, "budget_seconds": strictjson.Number("1")})
	sub["runbooks"], sub["facts"] = plan.Array{}, plan.Object{"store_backed": true}
	p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
	if err != nil {
		t.Fatal(err)
	}
	p = selectRemoteChecks(p, func(ch plan.Check) bool {
		switch ch.Preimage["probe"] {
		case "discovery", "unknown_flag", "flag_named", "long_argument":
			return true
		}
		return false
	})
	checks, err := collect.Collect(p, s, collect.Options{RunDirectory: s.workspace.Path()})
	if err != nil {
		t.Fatal(err)
	}
	assertRemoteStarts(t, log, []string{"--help", "records --help", "records", "records --pql-no-such-flag-7b3e", "", "--pql-no-such-flag-7b3e", "records " + strings.Repeat("a", 4096), strings.Repeat("a", 4096)})
	if len(checks) != 7 {
		t.Fatal(len(checks))
	}
	for _, ch := range checks {
		if ch.Result.Outcome != "held" {
			t.Fatal(ch.Plan.Preimage["probe"], ch.Result)
		}
	}
}
