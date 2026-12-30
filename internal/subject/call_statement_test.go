package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"strings"
	"testing"
)

// QS14 QS15
func TestCallStatementTable(t *testing.T) {
	type row struct {
		name     string
		words    strictjson.Array
		state    string
		names    []string
		takes    bool
		remote   any
		declared bool
		version  string
		want     Statement
		file     Statement
		matched  string
		step     int
	}
	rows := []row{
		{name: "remote", words: strictjson.Array{"records", "--help"}, remote: true, want: Remote, file: Remote},
		{name: "unstated", words: strictjson.Array{"records"}, want: Unstated, file: Unstated},
		{name: "older", words: strictjson.Array{"records"}, version: "1.4", remote: false, want: Unstated, file: Unstated},
		{name: "flags", words: strictjson.Array{"records", "--json"}, remote: false, want: Local, file: Local, step: 3},
		{name: "declared subcommand anywhere", words: strictjson.Array{"records", "--mode", "purge", "42"}, declared: true, remote: false, want: Unstated, file: Unstated, matched: "purge", step: 2},
		{name: "known subcommand", words: strictjson.Array{"records", "purge", "42"}, names: []string{"purge"}, state: "read", remote: false, want: Unstated, file: Local, matched: "purge", step: 2},
		{name: "hidden", words: strictjson.Array{"records", "purge", "42"}, names: []string{"purge"}, state: "read", takes: true, remote: false, want: Unstated, file: Local, matched: "purge", step: 2},
		{name: "alias", words: strictjson.Array{"records", "rm", "42"}, names: []string{"delete", "rm"}, state: "read", takes: true, remote: false, want: Unstated, file: Local, matched: "rm", step: 2},
		{name: "help only", words: strictjson.Array{"records", "42"}, names: []string{"help"}, state: "read", remote: false, want: Unstated, file: Local, step: 6},
		{name: "completion only", words: strictjson.Array{"records", "42"}, names: []string{"completion"}, state: "read", remote: false, want: Unstated, file: Local, step: 6},
		{name: "leaf", words: strictjson.Array{"records", "42"}, state: "read", remote: false, want: Local, file: Local, step: 4},
		{name: "empty", words: strictjson.Array{"records"}, remote: false, want: Local, file: Local, step: 3},
		{name: "arguments", words: strictjson.Array{"records", "42"}, state: "read", names: []string{"purge"}, takes: true, remote: false, want: Local, file: Local, step: 5},
		{name: "never asked arguments", words: strictjson.Array{"records", "42"}, takes: true, remote: false, want: Local, file: Local, step: 5},
		{name: "never asked", words: strictjson.Array{"records", "42"}, remote: false, want: Unstated, file: Local, step: 6},
		{name: "failed arguments", words: strictjson.Array{"records", "42"}, takes: true, state: "failed", remote: false, want: Unstated, file: Local, step: 6},
		{name: "cut arguments", words: strictjson.Array{"records", "42"}, takes: true, state: "cut", remote: false, want: Unstated, file: Local, step: 6},
		{name: "failed known", words: strictjson.Array{"records", "purge", "42"}, takes: true, state: "failed", names: []string{"purge"}, remote: false, want: Unstated, file: Local, matched: "purge", step: 2},
		{name: "cut known", words: strictjson.Array{"records", "purge", "42"}, state: "cut", names: []string{"purge"}, remote: false, want: Unstated, file: Local, matched: "purge", step: 2},
		{name: "flag value equals", words: strictjson.Array{"records", "--mode=purge"}, names: []string{"purge"}, remote: false, want: Local, file: Local, step: 3},
		{name: "probe flag", words: strictjson.Array{"records", "--pql-no-such-flag-7b3e"}, names: []string{"purge"}, remote: false, want: Local, file: Local, step: 3},
		{name: "probe long", words: strictjson.Array{"records", strings.Repeat("a", 4096)}, names: []string{"purge"}, remote: false, want: Local, file: Local, step: 3},
		{name: "not probe", words: strictjson.Array{"records", strings.Repeat("a", 4095)}, names: []string{"purge"}, state: "read", remote: false, want: Unstated, file: Local, step: 6},
		{name: "probe offline subcommand", words: strictjson.Array{"records", strings.Repeat("a", 4096), "purge"}, names: []string{"purge"}, remote: false, want: Unstated, file: Local, matched: "purge", step: 2},
		{name: "longest prefix overrides remote parent", words: strictjson.Array{"records", "purge", "--json"}, declared: true, remote: true, want: Local, file: Local, step: 3},
		{name: "no prefix", words: strictjson.Array{"--json"}, remote: true, want: Local, file: Local, step: 3},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			c := File{"words": strictjson.Array{"records"}}
			if r.remote != nil {
				c["changes_remote"] = r.remote
			}
			if r.takes {
				c["takes_arguments"] = true
			}
			s := File{"subject_file_version": "1.5", "commands": strictjson.Array{c}}
			if r.version != "" {
				s["subject_file_version"] = r.version
			}
			if r.declared {
				s["commands"] = append(arr(s["commands"]), File{"words": strictjson.Array{"records", "purge"}, "changes_remote": false})
			}
			h := HelpStatements{HelpStatementKey(strictjson.Array{"records"}): CallHelp{State: r.state, Names: r.names}}
			got := StatementForCall(s, r.words, h)
			wantCommand := strictjson.Array{"records"}
			if r.name == "no prefix" {
				wantCommand = strictjson.Array{}
			}
			if r.name == "longest prefix overrides remote parent" {
				wantCommand = strictjson.Array{"records", "purge"}
			}
			wantHelp := r.state
			if wantHelp == "" {
				wantHelp = "not_asked"
			}
			if !reflect.DeepEqual(got.Command, wantCommand) || got.Help != wantHelp {
				t.Fatalf("reason %+v; command %v help %s", got, wantCommand, wantHelp)
			}
			if got.Statement != r.want || got.Matched != r.matched || got.Step != r.step {
				t.Fatalf("got %+v want %s step %d matched %q", got, r.want, r.step, r.matched)
			}
			if got := StatementByFile(s, r.words); got.Statement != r.file {
				t.Fatalf("file: %+v want %s", got, r.file)
			}
		})
	}
}
