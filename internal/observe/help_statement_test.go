package observe

import (
	"reflect"
	"testing"
)

func TestHelpStatementNames(t *testing.T) {
	text := "Commands:\n  delete, rm,erase  delete\n  hidden  (hidden) internal\n  help  help\n  completion  completion\n  list  [aliases: ls]\n"
	for _, state := range []string{"read", "failed", "cut"} {
		t.Run(state, func(t *testing.T) {
			run := Run{Stdout: []byte(text), StdoutSeen: int64(len(text))}
			if state == "failed" {
				run.End.Code = 2
			}
			if state == "cut" {
				run.StderrCut = true
			}
			got := StatementHelp(run)
			if got.State != state || !reflect.DeepEqual(got.Names, []string{"delete", "rm", "erase", "hidden", "help", "completion", "list"}) {
				t.Fatalf("%+v", got)
			}
			counted, _ := HelpCommands(run)
			if !reflect.DeepEqual(counted, []string{"delete", "list"}) {
				t.Fatalf("count changed: %v", counted)
			}
		})
	}
}
