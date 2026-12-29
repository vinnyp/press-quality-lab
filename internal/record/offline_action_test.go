package record

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	subjectfile "github.com/vinnyp/press-quality-lab/internal/subject"
)

// QE24: independently read every cause, reason and static action from the rule.
func TestOfflineActionRuleTable(t *testing.T) {
	data, err := os.ReadFile("../../docs/specs/conformance/collection-contract.md")
	if err != nil {
		t.Fatal(err)
	}
	section := strings.Split(strings.Split(string(data), "- **QE24.")[1], "- **QE13.")[0]
	rows := regexp.MustCompile("(?m)^  \\| `([^`]+)` \\| `([^`]+)` \\| [^|]+ \\| (.*?) \\|$").FindAllStringSubmatch(section, -1)
	if len(rows) == 0 {
		t.Fatal("no rule rows")
	}
	table := OfflineActions()
	if len(table) != len(rows) {
		t.Fatalf("%d actions for %d rows", len(table), len(rows))
	}
	for _, row := range rows {
		t.Run(row[1], func(t *testing.T) {
			cell, ok := table[row[1]]
			if !ok || cell.Reason != row[2] || cell.Action != row[3] {
				t.Fatalf("table mismatch: %+v", cell)
			}
			ctx := ActionContext{OfflineChecks: map[string]OfflineCheck{"a": {Result: decide.Result{Cause: row[1], Reason: decide.Reason(row[2])}}}, HomePath: "data/store"}
			actions, _, _ := Interim(Object{"subject_file_version": "1.5"}, Object{"checks": Array{Object{"id": "a", "reason": row[2]}}}, nil, ctx)
			if len(actions) != 1 {
				t.Fatalf("actions: %#v", actions)
			}
			got := object(actions[0])
			if got["cause"] != row[1] || got["reason"] != row[2] {
				t.Fatalf("action: %#v", got)
			}
			if row[1] != "remote_effect_unstated" && row[1] != "real_home_changed" && got["action"] != row[3] {
				t.Fatalf("text: %#v", got)
			}
		})
	}
}

// QO8, QD3, QE24: every needed unstated command gets its own repair;
// remote commands do not get a repair, and repeated calls do not duplicate it.
func TestOfflineUnstatedActions(t *testing.T) {
	s := Object{"subject_file_version": "1.4", "commands": Array{Object{"words": Array{"records"}}, Object{"words": Array{"other"}}}}
	statements := DiscoveryStatements(s, []Array{{"new"}})
	statements = append(statements, subjectfile.CallStatement{Statement: subjectfile.Remote, Command: Array{"remote"}}, statements[0])
	ctx := ActionContext{OfflineChecks: map[string]OfflineCheck{"a": {Result: decide.Result{Cause: "remote_effect_unstated"}, Statements: statements}}}
	actions, _, _ := Interim(s, Object{"checks": Array{Object{"id": "a", "reason": "input_missing"}}}, nil, ctx)
	if len(actions) != 1 {
		t.Fatal(actions)
	}
	got := object(actions[0])
	want := "Command [\"records\"]: Set `changes_remote` to `false` if no call to the command can change data in a remote service, and to `true` if any can. Command [\"other\"]: Set `changes_remote` to `false` if no call to the command can change data in a remote service, and to `true` if any can. Command [\"new\"]: Declare it. Move the subject file to version 1.5."
	if got["cause"] != "remote_effect_unstated" || got["action"] != want {
		t.Fatalf("%#v", got)
	}
	s["subject_file_version"] = "1.5"
	object(array(s["commands"])[1])["changes_remote"] = false
	statements = DiscoveryStatements(s, nil)
	if len(statements) != 1 || !strictjson.EqualJSON(statements[0].Command, Array{"records"}) {
		t.Fatal(statements)
	}
}

// QS15, QE24: help state and the actual suspect word survive from the subject
// classifier, including step 6 and an injected probe argument.
func TestOfflineUnstatedCallActions(t *testing.T) {
	s := Object{"subject_file_version": "1.5", "commands": Array{Object{"words": Array{"records"}, "changes_remote": false}}}
	for _, state := range []string{"read", "failed", "cut", "not_asked"} {
		for _, step := range []int{2, 6} {
			t.Run(state+string(rune('0'+step)), func(t *testing.T) {
				names := []string{"delete"}
				if step == 6 {
					names = []string{"help"}
				}
				call := Array{"records", "--pql-no-such-flag-7b3e", "delete"}
				statement := subjectfile.StatementForCall(s, call, subjectfile.HelpStatements{subjectfile.HelpStatementKey(Array{"records"}): {State: state, Names: names}})
				if statement.Step != step || !strictjson.EqualJSON(statement.Call, call) {
					t.Fatal(statement)
				}
				ctx := ActionContext{OfflineChecks: map[string]OfflineCheck{"a": {Result: decide.Result{Cause: "remote_effect_unstated"}, Statements: []subjectfile.CallStatement{statement}}}}
				actions, _, _ := Interim(s, Object{"checks": Array{Object{"id": "a", "reason": "input_missing"}}}, nil, ctx)
				read := "was not read in full"
				if state == "read" {
					read = "was read in full"
				}
				want := "Command [\"records\"]: word \"delete\" may be a subcommand; help " + read + ". Declare that subcommand with its own `changes_remote`, or set `takes_arguments` when the words are only arguments."
				if len(actions) != 1 || object(actions[0])["action"] != want {
					t.Fatalf("%#v", actions)
				}
			})
		}
	}
}

// QE24: opt-out version advice and refusal's stream-cut repair are conditional.
func TestOfflineActionConditionalText(t *testing.T) {
	for _, cause := range []string{"ordinary_run_failed", "rejection_is_success", "stream_cut"} {
		for _, version := range []string{"1.2", "1.3", "1.5"} {
			for _, probe := range []string{"unknown_flag", "refusal"} {
				ctx := ActionContext{OfflineChecks: map[string]OfflineCheck{"a": {Result: decide.Result{Cause: cause}}}, ProbeChecks: map[string]plan.Check{"a": {Preimage: Object{"probe": probe}}}}
				_, got, ok := offlineAction(Object{"subject_file_version": version}, ctx, "a", nil)
				want := version == "1.2" && !(probe == "refusal" && cause == "stream_cut")
				if !ok || strings.Contains(got, "Move the subject file to version 1.5") != want {
					t.Fatal(got)
				}
				if cause == "stream_cut" && probe == "refusal" && got != "The command printed more than 1 MiB, so its error could not be read in full. Make its error shorter, or write an authored check." {
					t.Fatal(got)
				}
			}
		}
	}
}

// QE24, QE16: secrets are masked as values before JSON quoting; every decided
// home check keeps its cause and one action, with a relative path only.
func TestOfflineActionMaskAndHome(t *testing.T) {
	secret := "synthetic<&\\secret"
	masker := NewMasker(nil, []string{secret})
	statement := subjectfile.CallStatement{Statement: subjectfile.Unstated, Command: Array{secret + "\n"}, Step: 2, Matched: secret, Help: "cut"}
	facts := map[string]OfflineCheck{
		"remote": {Result: decide.Result{Cause: "remote_effect_unstated"}, Statements: []subjectfile.CallStatement{statement}},
		"home":   {Result: decide.Result{Cause: "real_home_changed"}},
		"home2":  {Result: decide.Result{Cause: "real_home_changed"}},
	}
	output := Object{"checks": Array{Object{"id": "remote", "reason": "input_missing"}, Object{"id": "home", "reason": "precondition_unmet"}, Object{"id": "home2", "reason": "precondition_unmet"}}}
	actions, _, _ := Interim(Object{"subject_file_version": "1.5"}, output, masker, ActionContext{OfflineChecks: facts, HomePath: "data/" + secret})
	if len(actions) != 3 {
		t.Fatal(actions)
	}
	remote := object(actions[0])
	if remote["cause"] != "remote_effect_unstated" || !strings.Contains(requireFixtureType[string](t, remote["action"]), `\n`) || strings.Contains(requireFixtureType[string](t, remote["action"]), secret) || strings.Contains(requireFixtureType[string](t, remote["action"]), "synthetic") {
		t.Fatal(remote)
	}
	for _, value := range actions[1:] {
		a := object(value)
		if a["cause"] != "real_home_changed" || a["action"] != "Path relative to home: data/******************. Stop every other program that uses the tool's own data, check that the subject reads its data only under `HOME`, and grade again." {
			t.Fatal(a)
		}
	}
	// Offline facts must not alter a live or replay action.
	ctx := ActionContext{OfflineChecks: facts, HomePath: "data/store", LiveResults: map[string]Resolution{"home": {Result: decide.Result{Cause: "real_home_changed"}}}}
	actions, _, _ = Interim(nil, Object{"checks": Array{Object{"id": "home", "reason": "precondition_unmet"}}}, nil, ctx)
	want := "Stop every other user of the real subject during the grade, check that the subject finds its home, config and store only through `HOME` and the XDG variables, and grade again."
	if len(actions) != 1 || object(actions[0])["action"] != want {
		t.Fatal(actions)
	}
}

// QE24: a judge reason inconsistent with the cause is an engine fault, rather
// than a record claiming that a different rule decided the check.
func TestOfflineCauseReasonMismatch(t *testing.T) {
	defer func() {
		recovered := recover()
		fault, ok := recovered.(*Fault)
		if !ok || fault.Rule != "QE24" {
			t.Fatalf("got %#v, want QE24 fault", recovered)
		}
	}()
	Interim(Object{"subject_file_version": "1.5"}, Object{"checks": Array{Object{"id": "a", "reason": "input_missing"}}}, nil, ActionContext{HomePath: "data/store", OfflineChecks: map[string]OfflineCheck{"a": {Result: decide.Result{Cause: "real_home_changed"}}}})
}
