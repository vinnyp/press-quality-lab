package subject

import "github.com/vinnyp/press-quality-lab/internal/strictjson"

// Create describes the supplied binary without inspecting or executing it.
func Create(binary string) File {
	placeholder := func(sentence string) any { return strictjson.Object{"placeholder": sentence} }
	return File{
		"subject_file_version": "1.5", "binary": binary,
		"comment": "An offline grade runs a command only when changes_remote is false. False claims that every offline call cannot change remote data; true says it can change remote data. A command without changes_remote leaves the grade not green. Set takes_arguments to true when words after the command are arguments rather than subcommands, including a command group that also acts by itself.",
		"facts": strictjson.Object{
			"read_only":           placeholder("State whether the subject is read only so applicability can be judged."),
			"has_destructive_ops": placeholder("State whether destructive operations exist so applicability can be judged."),
			"store_backed":        placeholder("State whether a store exists so applicability can be judged."),
			"has_cli":             placeholder("State whether a CLI exists so applicability can be judged."),
			"bounding":            placeholder("Describe output bounding so applicability can be judged."),
		},
		"declared_count": placeholder("Supply the command count so discovery completeness can be measured."),
		"seed":           placeholder("Supply the pristine seed so runs can start from known state."),
		"store":          placeholder("Name the store so changes can be measured."),
		"secret":         placeholder("Describe a planted secret so leakage can be measured."),
		"commands":       strictjson.Array{}, "runbooks": strictjson.Array{}, "markers": strictjson.Array{},
		"offline": strictjson.Array{}, "bookkeeping": strictjson.Array{},
		"prompts": strictjson.Object{"version": ""},
		"live":    createLive(),
	}
}

func createLive() File {
	live := File{}
	for field, sentence := range map[string]string{
		"base_url":        "Name the base URL environment variable so live traffic can pass through the relay.",
		"origin":          "Supply the upstream origin so the relay knows which API to contact.",
		"base_path":       "Supply the API base path so requests stay within the approved API.",
		"cost_unit":       "Name the cost unit so the live plan can state its cost.",
		"store_max_bytes": "Bound the expected store size so the leak scan can read it completely.",
		"config_paths":    "List the configuration paths so the real home guard can detect changes.",
		"key_file":        "Declare the key file or null so the leak scan can distinguish key storage.",
		"source_field":    "Declare the source field or none so fallback provenance can be measured.",
		"personal_args":   "List arguments exposing personal data so generated probes avoid them.",
		"mcp":             "Declare the MCP server or none so its checks can be planned.",
		"sync":            "Declare sync or none so record completeness can be measured.",
	} {
		live[field] = strictjson.Object{"placeholder": sentence}
	}
	for _, field := range []string{"credentials", "response_credentials", "kept_headers", "modes", "runbooks", "commands"} {
		live[field] = strictjson.Array{}
	}
	live["env"] = strictjson.Object{}
	live["pacing_ms"], live["store_env"] = nil, nil
	return live
}
