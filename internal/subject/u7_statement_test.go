package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

// QS15: a group without a recognised command section was not read in full.
func TestU7GroupHelp(t *testing.T) {
	s := File{"subject_file_version": "1.5", "commands": strictjson.Array{File{"words": strictjson.Array{"records"}, "changes_remote": false}, File{"words": strictjson.Array{"records", "list"}, "changes_remote": false}}}
	key := HelpStatementKey(strictjson.Array{"records"})
	help := HelpStatements{key: CallHelp{State: "read"}}
	if got := StatementForCall(s, strictjson.Array{"records", "purge"}, help); got.Statement != Local {
		t.Fatal("positive control", got)
	}
	help[key] = CallHelp{State: "read", NoCommandSection: true}
	got := StatementForCall(s, strictjson.Array{"records", "purge"}, help)
	if got.Statement != Unstated || got.Help != "failed" || got.Step != 6 {
		t.Fatal(got)
	}
}
