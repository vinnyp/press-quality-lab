package plan

// addStdinParameter fixes the declared input's digest, never its text, in an id.
func addStdinParameter(s Object, words Array, parameters Object) {
	if input := StandardInput(s, words); input != "" {
		parameters["stdin"] = hash([]byte(input))
	}
}

// StandardInput returns the literal bytes for the command that words resolve to.
// Callers exclude help, refusal, live and computation invocations.
func StandardInput(s Object, words Array) string {
	command := DeclaredCommand(s, words)
	declared := Array{}
	if command != nil {
		declared = arr(command["words"])
	}
	for _, value := range arr(s["offline"]) {
		setting := obj(value)
		input, present := setting["stdin"]
		if !present {
			continue
		}
		for _, target := range arr(setting["applies_to"]) {
			if same(target, declared) {
				return text(input)
			}
		}
	}
	return ""
}
