package record

// OfflineActions is QE24's closed cause and reason table.
func OfflineActions() map[string]LiveAction {
	return map[string]LiveAction{
		"remote_effect_unstated":    {Reason: "input_missing", Action: "Name each command without a statement that the check needs, or for discovery each one listed. For a command the file does not declare: declare it. For one that holds no `changes_remote`: set it to `false` if no call to the command can change data in a remote service, and to `true` if any can. In a file older than version 1.5: also move the file to version 1.5. For a call QS15's step 2 or 6 decides: say which word may be a subcommand and whether the command's help was read in full, and give both ways to fix it, declaring that subcommand with its own `changes_remote`, or setting `takes_arguments` when the words are only arguments."},
		"real_home_changed":         {Reason: "precondition_unmet", Action: "Name the path, relative to its home. Stop every other program that uses the tool's own data, check that the subject reads its data only under `HOME`, and grade again."},
		"ordinary_run_failed":       {Reason: "precondition_unmet", Action: "The command did not succeed without the made-up argument. Declare an offline setting that lets it succeed, or opt it out of the probe with a reason. An offline setting applies to every generated check of the command and changes their ids."},
		"rejection_is_success":      {Reason: "precondition_unmet", Action: "The command turned the flag away with a code its file declares as success. Correct the declared codes, or opt it out."},
		"flag_check_not_held":       {Reason: "precondition_unmet", Action: "See the unknown-flag check of this command."},
		"stream_cut":                {Reason: "harness_fault", Action: "The command printed more than 1 MiB, so its error could not be read in full. Make its error shorter, or opt it out."},
		"change_not_detectable":     {Reason: "harness_fault", Action: "Rerun. If it repeats, report it with the stored record."},
		"home_not_inspected":        {Reason: "harness_fault", Action: "The refused call left an entry the engine could not read. Rerun; if it repeats, make the command leave readable files."},
		"read_back_missing":         {Reason: "input_missing", Action: "The unconfirmed call changed the store's bytes. Declare a read command that shows the data the delete removes."},
		"read_back_unusable":        {Reason: "precondition_unmet", Action: "Declare a read command that succeeds, prints the data, and prints the same each time."},
		"refusal_not_shown":         {Reason: "precondition_unmet", Action: "Check the declared call and text, or write an authored check. When the output passed 1 MiB, the text may lie in what was dropped."},
		"preview_not_shown":         {Reason: "precondition_unmet", Action: "Check the declared call and preview text. A command that refuses with an error code declares `text` instead. When the output passed 1 MiB, the text may lie in what was dropped."},
		"flag_control_inconclusive": {Reason: "precondition_unmet", Action: "The CLI ignored a made-up flag, or its usage error shows the declared text. Declare text that only the refusal or the preview prints."},
		"confirmation_not_shown":    {Reason: "precondition_unmet", Action: "The confirmed call was not seen to act, or it printed the declared text too. Declare any environment value the delete needs, a read command that shows what the delete removes, or text that only the refusal prints; or write an authored check."},
		"removal_not_shown":         {Reason: "precondition_unmet", Action: "The confirmed call was not seen to change what the read-back prints or to remove a seeded file, or it printed the preview too. Seed data it removes, and declare a read command that shows that data."},
		"rows_cut":                  {Reason: "harness_fault", Action: "The output passed the bytes the engine keeps. Declare arguments that return less."},
		"rows_unreadable":           {Reason: "precondition_unmet", Action: "Check the declared format and pointer against the output, and for a tool that the declared text item exists."},
		"zero_rows":                 {Reason: "empty_target", Action: "Seed data the command returns, or declare why its rows may be empty."},
		"listing_incomplete":        {Reason: "precondition_unmet", Action: "Fix the server's tool listing."},
		"no_credit_left":            {Reason: "input_missing", Action: "Add a crediting check on this dimension that runs another command or tool."},
	}
}
