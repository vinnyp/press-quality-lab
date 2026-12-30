package observe

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// OfflineCallGuard independently checks launches and learns only from discovery.
// It is owned by the sequential offline source, never by live or replay sources.
type OfflineCallGuard struct {
	Subject subject.File
	Help    subject.HelpStatements
}

func discoveryCall(key Key, spec Spec, words strictjson.Array) bool {
	if spec.Preimage["probe"] != "discovery" || key["computation"] != nil || key["refusal"] != nil || key["home"] != "empty" || len(words) == 0 || words[len(words)-1] != "--help" {
		return false
	}
	args, argsOK := key["offline_args"].(strictjson.Array)
	env, envOK := key["env"].(strictjson.Array)
	return argsOK && envOK && len(args) == 0 && len(env) == 0
}

// Check exempts only discovery's own exact request, never an authored --help.
func (g *OfflineCallGuard) Check(key Key, spec Spec, words strictjson.Array) error {
	if key["computation"] != nil || discoveryCall(key, spec, words) {
		return nil
	}
	r := subject.StatementForCall(g.Subject, words, g.Help)
	if r.Statement != subject.Local {
		return fmt.Errorf("QO8: second guard refused %s call to %s (help %s, matched %q)", r.Statement, strictjson.Write(r.Command), r.Help, r.Matched)
	}
	return nil
}

// Remember keeps all QS15 names, including those from a failed or cut request.
func (g *OfflineCallGuard) Remember(key Key, spec Spec, words strictjson.Array, run Run) {
	if !discoveryCall(key, spec, words) {
		return
	}
	command := words[:len(words)-1]
	declared := len(command) == 0
	if commands, ok := g.Subject["commands"].(strictjson.Array); ok {
		for _, value := range commands {
			if c, ok := value.(strictjson.Object); ok && strictjson.EqualJSON(c["words"], command) {
				declared = true
				break
			}
		}
	}
	if !declared {
		return
	}
	if g.Help == nil {
		g.Help = subject.HelpStatements{}
	}
	g.Help[subject.HelpStatementKey(words[:len(words)-1])] = StatementHelp(run)
}
