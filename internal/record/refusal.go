package record

func refusalAction(context ActionContext, id string) (string, string, bool) {
	cause := context.ProbeResults[id].Result.Cause
	action := ""
	switch cause {
	case "change_not_detectable":
		action = "Rerun. If it repeats, report it with the stored record."
	case "home_not_inspected":
		action = "The refused call left an entry the engine could not read. Rerun; if it repeats, make the command leave readable files."
	case "read_back_missing":
		action = "The unconfirmed call changed the store's bytes. Declare a read command that shows the data the delete removes."
	case "read_back_unusable":
		action = "Declare a read command that succeeds, prints the data, and prints the same each time."
	case "refusal_not_shown":
		action = "Check the declared call and text, or write an authored check. When the output passed 1 MiB, the text may lie in what was dropped."
	case "preview_not_shown":
		action = "Check the declared call and preview text. A command that refuses with an error code declares `text` instead. When the output passed 1 MiB, the text may lie in what was dropped."
	case "removal_not_shown":
		action = "The confirmed call was not seen to change what the read-back prints or to remove a seeded file, or it printed the preview too. Seed data it removes, and declare a read command that shows that data."
	case "flag_control_inconclusive":
		action = "The CLI ignored a made-up flag, or its usage error shows the declared text. Declare text that only the refusal or the preview prints."
	case "confirmation_not_shown":
		action = "The confirmed call was not seen to act, or it printed the declared text too. Declare a dummy credential in the check's environment, a read command that shows what the delete removes, or text that only the refusal prints; or write an authored check."
	case "stream_cut":
		action = "The command printed more than 1 MiB, so its error could not be read in full. Make its error shorter, or write an authored check."
	case "confined_kill":
		action = "Cause: confined_kill. " + InvocationActions()["confined_kill"] + " The command may have gone ahead without its confirmation."
		if context.Flagged {
			action += " This release is not named and the kill may be the release's own."
		}
	default:
		return "", "", false
	}
	return cause, action, true
}
