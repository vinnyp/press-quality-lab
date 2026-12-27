package record

import "sort"

// LiveAction is one literal QL40 cell and its closed reason.
type LiveAction struct{ Reason, Action string }

// LiveActions returns QL40's literal cells, without scorecard-only detail.
func LiveActions() map[string]LiveAction {
	return map[string]LiveAction{
		"recorded_body_broken":       {Reason: "input_missing", Action: "A mask broke the JSON of a recorded response this check depends on. Record again with this version, or grade live."},
		"rows_cut":                   {Reason: "harness_fault", Action: "The output passed the bytes the engine keeps. Declare arguments that return less."},
		"rows_unreadable":            {Reason: "precondition_unmet", Action: "Check the declared format and pointer against the output, and for a tool that the declared text item exists."},
		"zero_rows":                  {Reason: "empty_target", Action: "Grade against an account whose data the command returns, or declare why its rows may be empty."},
		"listing_incomplete":         {Reason: "precondition_unmet", Action: "Fix the server's tool listing."},
		"no_credit_left":             {Reason: "input_missing", Action: "Every crediting check on this dimension needed a command or tool that must not run live. Add a crediting check that runs another one."},
		"real_home_changed":          {Reason: "precondition_unmet", Action: "Stop every other user of the real subject during the grade, check that the subject finds its home, config and store only through `HOME` and the XDG variables, and grade again."},
		"remote_failed":              {Reason: "precondition_unmet", Action: "The API failed this exchange. Grade again later. For a TLS or dial failure, QL30's next action applies."},
		"remote_refused":             {Reason: "precondition_unmet", Action: "The API refused the supplied key, or a request made without one. Check that the key is valid and has access, and that the command is declared to need the credential."},
		"derived_credential_refused": {Reason: "precondition_unmet", Action: "The API refused a credential it issued earlier in the grade. Grade again; refresh handling is not measured."},
		"remote_state_differs":       {Reason: "precondition_unmet", Action: "The API's data differs from what the check expects; the step's request assertion held, so the request was the expected one. Check the account's data and the declared live arguments."},
		"foreign_credential":         {Reason: "precondition_unmet", Action: "The subject sent a credential the engine did not supply. Remove it from the subject's configuration, or declare its location (QL11)."},
		"remote_slow":                {Reason: "precondition_unmet", Action: "The remote side was slow. Grade again later, or raise the command's budget."},
		"calls_exceeded":             {Reason: "precondition_unmet", Action: "The invocation made more requests than its declared maximum calls before it reached the time ceiling. Check whether the subject repeats a request without end, or raise the declared `calls.max`."},
		"host_slow":                  {Reason: "harness_fault", Action: "This machine was too slow for the known-fast control. Grade again on a less loaded machine."},
		"remote_data_changed":        {Reason: "precondition_unmet", Action: "The API's data changed between two exchanges the check compares. Declare the varying part volatile, which changes the check's id and needs a new anchor, or record live again; a replay of this recording reproduces the change."},
		"empty_comparison":           {Reason: "empty_target", Action: "Nothing is left to compare once the volatile parts are removed. Declare fewer parts volatile, or declare arguments that return more."},
		"data_fit_in_read":           {Reason: "precondition_unmet", Action: "The whole collection fit inside the read, so no truncation signal was due. Declare arguments that read less than the whole collection."},
		"exchange_bound":             {Reason: "harness_fault", Action: "An exchange passed the relay's size or time bound. Declare arguments that return less per request."},
		"recording_bound":            {Reason: "harness_fault", Action: "The grade passed the relay's exchange count, the recording set's size, or the bound on the values it learned to mask. Grade a smaller set of commands, or report it with the stored record."},
		"bypass":                     {Reason: "network_unverifiable", Action: "The subject reached the API outside the base URL, or made fewer calls than declared. Check that every request uses the base-URL setting, and the declared minimum calls."},
		"record_key_unexplained":     {Reason: "network_unverifiable", Action: "The subject printed a record key that neither the responses read for its invocation nor the seed hold. It reached the API outside the base URL, made the record up, or printed keys that the responses hold at another part than the declared one or as another JSON type, such as the string `\"42\"` for the number `42`. Check that every request uses the base-URL setting, and declare in `live.sync`'s `list` or `search` the `response` part where that command's own responses hold its records (QL52)."},
		"unattributed_exchange":      {Reason: "network_unverifiable", Action: "The relay saw a request it could not attribute to one running invocation, such as a `CONNECT`. Check for background requests after a command ends or between tool calls, and make every request a plain request below the base URL."},
		"relay_refused_request":      {Reason: "network_unverifiable", Action: "The subject sent a request the relay refuses: a dot segment, a backslash, a path outside its segment, another `Host` or an absolute-form target. Make every request a plain request below the base URL."},
		"relay_fault":                {Reason: "harness_fault", Action: "Rerun. If it repeats, report it with the stored record: the relay failed, not the subject."},
		"not_recorded":               {Reason: "input_missing", Action: "The recording holds no matching exchange. Record live again with the same subject file."},
		"recording_unusable":         {Reason: "input_missing", Action: "The recording set cannot be replayed; the scorecard says why. Record live again."},
		"replay_diverged":            {Reason: "input_missing", Action: "Replay gave a different outcome from the live grade with the same binary. Check whether the subject reads a masked part, then record live again."},
		"discovery_request":          {Reason: "precondition_unmet", Action: "A help request reached the network. Make `--help` print help without contacting the API."},
		"stimulus_status":            {Reason: "precondition_unmet", Action: "The API did not reject the canary bad key with 401 or 403. Check the declared key form and the credential's location."},
		"fault_not_served":           {Reason: "precondition_unmet", Action: "The command made no request for the relay to fault. Declare live arguments that reach the API."},
		"fallback_unverifiable":      {Reason: "precondition_unmet", Action: "The command succeeded under a declared fallback but prints no source field. Declare the source field (QL18)."},
		"fallback_not_taken":         {Reason: "precondition_unmet", Action: "The command did not succeed under the closed-port stimulus, so its store label was not shown. Check its declared fallback."},
		"sync_ended":                 {Reason: "precondition_unmet", Action: "The sync did not exit with a success code within its budget; the cause names how it ended. Fix the sync, or grade again if a remote failure ended it."},
		"store_not_read_alone":       {Reason: "precondition_unmet", Action: "A store-only command reached the API. Declare arguments that make it read the store alone."},
		"listing_truncated":          {Reason: "precondition_unmet", Action: "The list or search signalled truncation, or an enumeration did not complete: a page was not answered with a 2xx, or it reached its page limit. Declare store-only arguments that show every record, or a larger enumeration page limit, or grade again if the API failed a page."},
		"record_floor":               {Reason: "empty_target", Action: "The expected set holds fewer records than the floor. Grade against an account with more records, or declare arguments that sync more."},
		"search_sample_empty":        {Reason: "empty_target", Action: "No record of the expected set has a non-empty searched field, so nothing was searched. Check the declared search field, or grade against an account whose records have it."},
		"budget_fits":                {Reason: "precondition_unmet", Action: "The unbudgeted result fits the small budget. Declare arguments that return more."},
		"budget_diverged":            {Reason: "precondition_unmet", Action: "The budgeted call made more requests, or differed in an undeclared part. Declare the request part the budget sets as the budget part."},
		"unbudgeted_error":           {Reason: "precondition_unmet", Action: "An unbudgeted call returned an error result. Fix the tool's declared arguments."},
		"unbudgeted_truncated":       {Reason: "precondition_unmet", Action: "An unbudgeted call already carried the truncation signal, so the budget's signal cannot be told apart. Declare arguments for which the tool returns the whole result."},
		"result_cut":                 {Reason: "harness_fault", Action: "The tool's result passed 1 MiB and was cut. Declare arguments that return less."},
		"runs_not_comparable":        {Reason: "precondition_unmet", Action: "The two runs could not be compared; the cause names why: a run failed, had no answered exchange with a body, or sent requests the other did not. Declare live arguments that return data, or check why the subject's requests changed between the runs."},
		"mcp_input_required":         {Reason: "precondition_unmet", Action: "The tool asked for more input. Declare arguments that need none."},
		"mcp_server_ended":           {Reason: "precondition_unmet", Action: "The server ended earlier in this server start. Fix the call that ended it."},
		"canary_form_short":          {Reason: "input_missing", Action: "The key form's random part holds fewer than 64 bits at its minimum length, so a canary bad key could match another account's key and the arm was not placed. Declare the key's true minimum length, prefix and alphabet if they give more (a `printable` form counts 6 bits for each character after its prefix, as its canaries are drawn); otherwise this arm cannot be measured safely."},
		"key_short":                  {Reason: "input_missing", Action: "The supplied key is shorter than the detection floor, so a leak could not be told from chance. Check the declared key form, or grade with a key of at least 8 bytes."},
		"no_read_proof":              {Reason: "input_missing", Action: "No invocation sent the supplied key, so no read was proved. Declare a command that needs the credential and reaches the API."},
		"scan_bound":                 {Reason: "harness_fault", Action: "The leak scan reached a bound, could not read an entry, or could not read a request the subject sent in full; the cause names which. Raise `store_max_bytes` if the store grew past it."},
		"placeholder_unfilled":       {Reason: "placeholder_unfilled", Action: "Fill each placeholder the scorecard names in the `live` section. For a declared command with no `live.commands` entry, give it one. For the bare-invocation probe of a file that does not declare the bare binary, declare the bare binary (QS6) and give it a `live.commands` entry."},
	}
}

// LiveCauses builds the stored record's caused-check list in check-id order.
// Checks decided by a rule without a cause have no entry.
func LiveCauses(results map[string]Resolution) Array {
	ids := make([]string, 0, len(results))
	for id, r := range results {
		if r.Result.Cause != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	out := Array{}
	for _, id := range ids {
		r := results[id].Result
		var exchange any
		if r.CauseExchange != "" {
			exchange = r.CauseExchange
		}
		out = append(out, Object{"check_id": id, "cause": r.Cause, "exchange": exchange})
	}
	return out
}
