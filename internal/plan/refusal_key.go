package plan

// RefusalKey constructs QT5's key for a QP20 run. Words holds the complete
// call, while command identifies the destructive declaration for every role.
// Environment values are retained only as digests, independently of offline settings.
func RefusalKey(command, words Array, role string, env Object) Object {
	digests := refusalEnvDigests(env)
	return Object{"words": words, "offline_args": Array{}, "env": Array{}, "home": "seed", "runbook": nil, "step": nil, "computation": nil, "refusal": Object{"command": command, "role": role, "env": digests}}
}

func refusalEnvDigests(env Object) Object {
	digests := Object{}
	for name, value := range env {
		digests[name] = hash([]byte(text(value)))
	}
	return digests
}
