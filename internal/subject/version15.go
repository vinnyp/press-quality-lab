package subject

import "github.com/vinnyp/press-quality-lab/internal/strictjson"

// VersionAtLeast compares supported subject-file versions only. Unknown versions
// never acquire the declarations or behaviour of a supported version.
func VersionAtLeast(value any, minimum string) bool {
	version, ok := value.(string)
	return ok && version >= "1.0" && version <= "1.5" && len(version) == 3 && version >= minimum
}

func version15Shape(root *shape) {
	paths := named("QS16", array(0, 64, named("QS16", relative())))
	paths.unique = true
	paths.boundRule = "QS16"
	paths.item.boundRule = "QS16"
	root.fields["config_paths"] = absent(paths)
	root.fields["comment"] = absent(named("QS16", str(0, 8192)))
	command := root.fields["commands"].item
	command.fields["changes_remote"] = absent(named("QS14", &shape{kind: "boolean"}))
	command.fields["takes_arguments"] = absent(named("QS15", &shape{literals: []any{true}}))
}

func version15Availability(s File, bad map[string]bool) {
	if s["subject_file_version"] == "1.5" {
		return
	}
	for _, name := range []string{"config_paths", "comment"} {
		if _, present := s[name]; present {
			bad["QS1"] = true
		}
	}
	for _, value := range arr(s["commands"]) {
		for _, name := range []string{"changes_remote", "takes_arguments"} {
			if _, present := obj(value)[name]; present {
				bad["QS1"] = true
			}
		}
	}
}

func version15Semantic(s File, bad map[string]bool) {
	if s["subject_file_version"] != "1.5" {
		return
	}
	for _, value := range arr(s["config_paths"]) {
		if name, ok := value.(string); ok && !HomePath(name) {
			bad["QS16"] = true
		}
	}
	live := map[string]File{}
	for _, value := range arr(obj(s["live"])["commands"]) {
		c := obj(value)
		live[key(c["words"])] = c
	}
	for _, value := range arr(s["commands"]) {
		c := obj(value)
		if c["changes_remote"] == false && live[key(c["words"])]["remote_effect"] == "writes" {
			bad["QS14"] = true
		}
	}
	invocations := strictjson.Array{strictjson.Array{}}
	for _, value := range arr(s["commands"]) {
		invocations = append(invocations, obj(value)["words"])
	}
	for _, value := range arr(s["runbooks"]) {
		for _, step := range arr(obj(value)["steps"]) {
			invocations = append(invocations, obj(step)["words"])
		}
	}
	for _, value := range invocations {
		words, ok := value.(strictjson.Array)
		if !ok {
			continue // Shape validation reports missing or malformed words.
		}
		command := offlineCommandWords(s, words)
		call := append(strictjson.Array{}, words...)
		for _, value := range arr(s["offline"]) {
			setting := obj(value)
			for _, applies := range arr(setting["applies_to"]) {
				if strictjson.EqualJSON(applies, command) {
					call = append(call, arr(setting["args"])...)
					break
				}
			}
		}
		if !strictjson.EqualJSON(command, offlineCommandWords(s, call)) {
			bad["QS7"] = true
		}
	}
}

// offlineCommandWords includes the implicit bare binary as a prefix of every call.
func offlineCommandWords(s File, words strictjson.Array) strictjson.Array {
	best := strictjson.Array{}
	for _, value := range arr(s["commands"]) {
		prefix := arr(obj(value)["words"])
		if len(prefix) > len(best) && len(prefix) <= len(words) && strictjson.EqualJSON(prefix, words[:len(prefix)]) {
			best = prefix
		}
	}
	return best
}
