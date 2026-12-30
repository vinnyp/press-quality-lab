package subject

import (
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Statement is the author's claim about a whole offline call (QS14, QS15).
type Statement string

const (
	Local    Statement = "local"
	Remote   Statement = "remote"
	Unstated Statement = "unstated"
)

// CallHelp retains names even when the request failed or either stream was cut.
// State is read, failed, cut, or not_asked. Its zero value means not_asked.
type CallHelp struct {
	State string
	Names []string
	// NoCommandSection records QD5 for an actual help request.
	NoCommandSection bool
}
type HelpStatements map[string]CallHelp

// CallStatement explains the first QS15 rule that decided a call.
type CallStatement struct {
	Statement Statement
	Command   strictjson.Array
	Call      strictjson.Array // Full call, including offline and probe arguments.
	Help      string
	Matched   string
	Argument  string // First possible subcommand in step 6.
	Step      int
}

// HelpStatementKey identifies exactly the command whose help was requested.
func HelpStatementKey(words strictjson.Array) string { return string(strictjson.Write(words)) }

// StatementByFile decides only what QS15 says the file alone can establish.
// Local here means no file-only obstacle; discovery may still find one.
func StatementByFile(s File, call strictjson.Array) CallStatement {
	return callStatement(s, call, nil, true)
}

// StatementForCall applies QS15 to the full argument list, offline settings included.
func StatementForCall(s File, call strictjson.Array, help HelpStatements) CallStatement {
	return callStatement(s, call, help, false)
}

func callStatement(s File, call strictjson.Array, help HelpStatements, fileOnly bool) CallStatement {
	words := offlineCommandWords(s, call)
	var command File
	for _, value := range arr(s["commands"]) {
		c := obj(value)
		if strictjson.EqualJSON(arr(c["words"]), words) {
			command = c
			break
		}
	}
	h := help[HelpStatementKey(words)]
	if h.State == "" {
		h.State = "not_asked"
	}
	if !fileOnly && h.State == "read" && h.NoCommandSection {
		for _, value := range arr(s["commands"]) {
			longer := arr(obj(value)["words"])
			if len(longer) > len(words) && strictjson.EqualJSON(longer[:len(words)], words) {
				h.State = "failed"
				break
			}
		}
	}
	result := CallStatement{Statement: Local, Command: words, Call: append(strictjson.Array{}, call...), Help: h.State}
	if command != nil {
		result.Statement = Unstated
		if s["subject_file_version"] == "1.5" {
			if command["changes_remote"] == true {
				result.Statement = Remote
			}
			if command["changes_remote"] == false {
				result.Statement = Local
			}
		}
	}
	if result.Statement != Local {
		return result
	}
	rest := call[len(words):]
	if len(rest) > 0 && (rest[0] == "--pql-no-such-flag-7b3e" || rest[0] == strings.Repeat("a", 4096)) {
		rest = rest[1:]
	}
	known := map[string]bool{}
	for _, value := range arr(s["commands"]) {
		longer := arr(obj(value)["words"])
		if len(longer) > len(words) && strictjson.EqualJSON(longer[:len(words)], words) {
			if name, ok := longer[len(words)].(string); ok {
				known[name] = true
			}
		}
	}
	if !fileOnly {
		for _, name := range h.Names {
			known[name] = true
		}
	}
	for _, value := range rest {
		if name, ok := value.(string); ok && known[name] {
			result.Statement, result.Matched, result.Step = Unstated, name, 2
			return result
		}
	}
	flags := true
	for _, value := range rest {
		name, ok := value.(string)
		flags = flags && ok && strings.HasPrefix(name, "-")
	}
	result.Step = 3
	if flags || fileOnly {
		return result
	}
	if h.State == "read" && len(h.Names) == 0 {
		result.Step = 4
		return result
	}
	if command["takes_arguments"] == true && (h.State == "read" || h.State == "not_asked") {
		result.Step = 5
		return result
	}
	result.Statement, result.Step = Unstated, 6
	for _, value := range rest {
		if word, ok := value.(string); ok && !strings.HasPrefix(word, "-") {
			result.Argument = word
			break
		}
	}
	return result
}
