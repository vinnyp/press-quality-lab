package plan

import "github.com/vinnyp/press-quality-lab/internal/subject"

// JudgeRequired copies the fixed required entry and adds only applicable QE7 marks.
func JudgeRequired(ch Check) Object {
	required := Object{}
	for key, value := range ch.Required {
		required[key] = value
	}
	if ch.Mode.IsLive() || required["kind"] != "plain" {
		return required
	}
	if ch.Remote.LeftOut {
		required["not_run"] = "remote"
	}
	if surfaceCheck(ch) {
		required["surface"] = true
	}
	return required
}

func surfaceCheck(ch Check) bool {
	if ch.Preimage["probe"] == "discovery" {
		return true
	}
	keys := ch.Keys
	// QP15's ordinary run is only a control; QP20 judges unconfirmed runs only.
	if probe := ch.Preimage["probe"]; probe == "unknown_flag" || probe == "flag_named" || probe == "long_argument" {
		if len(keys) > 0 {
			keys = keys[len(keys)-1:]
		}
	}
	count := 0
	for _, key := range keys {
		if key["computation"] != nil {
			continue
		}
		if ch.Preimage["probe"] == "refusal" && obj(key["refusal"])["role"] != "unconfirmed" {
			continue
		}
		count++
		words := arr(key["words"])
		command := subject.StatementByFile(ch.Subject, words).Command
		help := false
		for _, word := range words {
			help = help || word == "--help" || word == "-h"
		}
		help = help || len(words) > 0 && words[0] == "help" || len(words) > len(command) && words[len(command)] == "help"
		if help {
			continue
		}
		if len(command) == 0 && DeclaredCommand(ch.Subject, Array{}) == nil {
			continue
		}
		return false
	}
	return count > 0
}
