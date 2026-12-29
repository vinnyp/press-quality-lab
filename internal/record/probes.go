package record

import subjectfile "github.com/vinnyp/press-quality-lab/internal/subject"

func probeAction(subject Object, context ActionContext, id string) (string, string, bool) {
	ch, ok := context.ProbeChecks[id]
	if !ok {
		return "", "", false
	}
	switch ch.Preimage["probe"] {
	case "refusal":
		return refusalAction(context, id)
	case "unknown_flag", "flag_named", "long_argument":
	default:
		return "", "", false
	}
	cause := context.ProbeResults[id].Result.Cause
	action := ""
	switch cause {
	case "ordinary_run_failed":
		action = "The command did not succeed without the made-up argument. Declare an offline setting that lets it succeed, or opt it out of the probe with a reason. An offline setting applies to every generated check of the command and changes their ids."
	case "rejection_is_success":
		action = "The command turned the flag away with a code its file declares as success. Correct the declared codes, or opt it out."
	case "flag_check_not_held":
		action = "See the unknown-flag check of this command."
	case "stream_cut":
		action = "The command printed more than 1 MiB, so its error could not be read in full. Make its error shorter, or opt it out."
	case "confined_kill":
		action = "Cause: confined_kill. " + InvocationActions()["confined_kill"] + " Or opt the command out of this probe with a reason."
		if context.Flagged {
			action += " This release is not named and the kill may be the release's own."
		}
	default:
		return "", "", false
	}
	if !subjectfile.VersionAtLeast(subject["subject_file_version"], "1.3") && cause != "flag_check_not_held" {
		action += " Move the subject file to version 1.4, which allows the opt-out."
	}
	return cause, action, true
}
