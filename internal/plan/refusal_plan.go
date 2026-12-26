package plan

import "github.com/vinnyp/press-quality-lab/internal/subject"

// refusalPlan fixes the calls and their identities without applying offline settings.
func refusalPlan(s Object, command Object, r *subject.Refusal) (Object, []Object) {
	env := Object{}
	for name, value := range r.Env {
		env[name] = value
	}
	digests := refusalEnvDigests(env)
	args := refusalWords(r.Args)
	params := Object{"args": args, "confirm": Object{"args": refusalWords(r.Confirm.Args), "position": r.Confirm.Position}, "text": r.Text, "env": digests, "read_back": nil, "exit_codes": command["exit_codes"]}
	if r.Preview != "" {
		delete(params, "text")
		params["preview"] = r.Preview
	}
	words := arr(command["words"])
	call := func(parts ...Array) Array {
		out := Array{}
		for _, part := range parts {
			out = append(out, part...)
		}
		return out
	}
	confirm := refusalWords(r.Confirm.Args)
	confirmed := call(words, args, confirm)
	if r.Confirm.Position == "after_words" {
		confirmed = call(words, confirm, args)
	}
	calls := map[string]Array{"unconfirmed": call(words, args), "flag": call(words, Array{"--pql-no-such-flag-7b3e"}, args), "confirmed": confirmed}
	roles := []string{"unconfirmed", "flag", "confirmed"}
	if read := r.ReadBack; read != nil {
		cmd := DeclaredCommand(s, refusalWords(read.Words))
		params["read_back"] = Object{"words": refusalWords(read.Words), "args": refusalWords(read.Args), "budget_seconds": cmd["budget_seconds"], "exit_codes": cmd["exit_codes"]}
		roles = []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"}
		for _, role := range []string{"read_first", "read_refused", "read_confirmed", "read_last", "read_repeat"} {
			calls[role] = call(refusalWords(read.Words), refusalWords(read.Args))
		}
	}
	keys := []Object{}
	for _, role := range roles {
		keys = append(keys, RefusalKey(words, calls[role], role, env))
	}
	return params, keys
}

func refusalWords(words []string) Array {
	out := Array{}
	for _, word := range words {
		out = append(out, word)
	}
	return out
}
