package record

import (
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	subjectfile "github.com/vinnyp/press-quality-lab/internal/subject"
)

// OfflineCheck keeps the call statements as Go values for QE24 and QE28.
// It adds no stored member. Statements retain the command, full call and help state.
type OfflineCheck struct {
	Result     decide.Result
	Statements []subjectfile.CallStatement
}

// DiscoveryStatements names every listed command without a statement, including
// commands found by the walk that the file does not declare.
func DiscoveryStatements(s Object, undeclared []Array) []subjectfile.CallStatement {
	var statements []subjectfile.CallStatement
	for _, v := range array(s["commands"]) {
		c := object(v)
		if _, present := c["changes_remote"]; s["subject_file_version"] != "1.5" || !present {
			statements = append(statements, subjectfile.CallStatement{Statement: subjectfile.Unstated, Command: array(c["words"])})
		}
	}
	for _, words := range undeclared {
		statements = append(statements, subjectfile.CallStatement{Statement: subjectfile.Unstated, Command: words})
	}
	return statements
}

func offlineAction(s Object, context ActionContext, id string, masker *Masker) (string, string, bool) {
	facts, ok := context.OfflineChecks[id]
	if !ok {
		return "", "", false
	}
	cause := facts.Result.Cause
	cell, ok := OfflineActions()[cause]
	if !ok {
		return "", "", false
	}
	action := cell.Action
	switch cause {
	case "remote_effect_unstated":
		action = unstatedAction(s, facts.Statements, masker)
	case "real_home_changed":
		action = "Path relative to home: " + masker.Mask(context.HomePath) + ". Stop every other program that uses the tool's own data, check that the subject reads its data only under `HOME`, and grade again."
	case "stream_cut":
		if context.ProbeChecks[id].Preimage["probe"] == "refusal" {
			action = "The command printed more than 1 MiB, so its error could not be read in full. Make its error shorter, or write an authored check."
		}
	}
	if !subjectfile.VersionAtLeast(s["subject_file_version"], "1.3") &&
		(cause == "ordinary_run_failed" || cause == "rejection_is_success" || cause == "stream_cut" && context.ProbeChecks[id].Preimage["probe"] != "refusal") {
		action += " Move the subject file to version 1.5, which allows the opt-out."
	}
	return cause, action, true
}

func unstatedAction(s Object, statements []subjectfile.CallStatement, masker *Masker) string {
	var parts []string
	seen := map[string]bool{}
	for _, statement := range statements {
		if statement.Statement != subjectfile.Unstated {
			continue
		}
		words := statement.Command
		// Mask values before encoding, as for all other subject text.
		command := string(strictjson.AppendValue(nil, maskEngineValue(words, masker)))
		action := "Command " + command + ": "
		if statement.Step == 2 || statement.Step == 6 {
			possible := statement.Matched
			if statement.Step == 6 {
				possible = statement.Argument
			}
			word := string(strictjson.AppendValue(nil, masker.Mask(possible)))
			read := "was not read in full"
			if statement.Help == "read" {
				read = "was read in full"
			}
			action += "word " + word + " may be a subcommand; help " + read + ". Declare that subcommand with its own `changes_remote`, or set `takes_arguments` when the words are only arguments."
		} else {
			declared := false
			for _, value := range array(s["commands"]) {
				if strictjson.EqualJSON(object(value)["words"], words) {
					declared = true
					break
				}
			}
			if !declared {
				action += "Declare it."
			} else {
				action += "Set `changes_remote` to `false` if no call to the command can change data in a remote service, and to `true` if any can."
			}
		}
		key := string(strictjson.AppendValue(nil, Array{words, statement.Step, statement.Matched, statement.Argument, statement.Help}))
		if !seen[key] {
			parts = append(parts, action)
			seen[key] = true
		}
	}
	if !subjectfile.VersionAtLeast(s["subject_file_version"], "1.5") {
		parts = append(parts, "Move the subject file to version 1.5.")
	}
	return strings.Join(parts, " ")
}
