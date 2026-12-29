//go:build scripted || necessity_test || (darwin && macos_evidence)

package caseassembly

import "testing"

// QS15: the independent expectation denies leaf treatment for the bare binary
// when QD5 found no command section and another command is declared.
func TestOracleBareHelpMissingCommandSection(t *testing.T) {
	for _, child := range []bool{false, true} {
		for _, takes := range []bool{false, true} {
			commands := []any{map[string]any{"words": []any{}, "changes_remote": false, "takes_arguments": takes}}
			if child {
				commands = append(commands, map[string]any{"words": []any{"read"}, "changes_remote": false})
			}
			sub := map[string]any{"commands": commands}
			for _, section := range []bool{false, true} {
				help := map[string]oracleHelp{"[]": {state: "read", noCommandSection: !section}}
				got := oracleUnstatedCall(sub, []any{"purge"}, help)
				if (got != nil) != (child && !section) {
					t.Fatalf("child=%v takes=%v section=%v: %v", child, takes, section, got)
				}
				if got != nil && got["help"] != "not_read" {
					t.Fatal(got)
				}
			}
		}
	}
}
