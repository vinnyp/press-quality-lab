//go:build scripted || necessity_test || (darwin && macos_evidence)

package caseassembly

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

type oracleHelp struct {
	state            string
	names            []string
	noCommandSection bool
}

// oracleHelpWalk reads the sealed synthetic observations, rather than discovery
// or a plan returned by the engine. QD2 and credit-and-routes section 5 govern it.
func oracleHelpWalk(c Case) (map[string]oracleHelp, []any, error) {
	help := map[string]oracleHelp{}
	found := []any{}
	if c.Input.Form == "" {
		return help, found, nil
	}
	var behaviour map[string]any
	path := filepath.Join(kitpath.Resolve(".", "."), kitpath.Certified, "behaviour", c.Input.Form+".json")
	if err := Read(path, &behaviour); err != nil {
		return nil, nil, err
	}
	runs := map[string]map[string]any{}
	for _, value := range oracleArray(behaviour["invocations"]) {
		inv := oracleObject(value)
		key := oracleObject(inv["key"])
		words := oracleArray(key["words"])
		if key["home"] != "empty" || len(words) == 0 || words[len(words)-1] != "--help" {
			continue
		}
		observations := oracleArray(inv["confined"])
		if len(observations) > 0 {
			runs[oracleKey(words[:len(words)-1])] = oracleObject(observations[0])
		}
	}
	visited := map[string]bool{}
	var walk func([]any)
	walk = func(words []any) {
		key := oracleKey(words)
		if visited[key] || len(visited) >= 4096 || len(words) > 64 {
			return
		}
		visited[key] = true
		run := runs[key]
		if run == nil {
			return
		}
		h := oracleHelp{state: "not_read"}
		stdout, stderr := oracleObject(run["stdout"]), oracleObject(run["stderr"])
		stream := stdout
		if fmt.Sprint(stdout["bytes"]) == "0" {
			stream = stderr
		}
		text := oracleString(stream["head"])
		if encoded, ok := stream["kept"].(string); ok {
			if data, err := base64.StdEncoding.DecodeString(encoded); err == nil {
				text = string(data)
			}
		}
		if end := oracleObject(run["end"]); end["kind"] == "exit" && fmt.Sprint(end["code"]) == "0" && len(text) > 0 && stdout["cut"] != true && stderr["cut"] != true {
			h.state = "read"
		}
		if oracleObject(c.Input.Host["confinement"])["applied"] == false && fmt.Sprint(oracleObject(c.Input.Host["confinement"])["sandbox_exec_exit"]) != "0" || c.Input.Host["private_copy"] == "changed" {
			h.state = "not_read"
		}
		children := []string{}
		section, heading := false, false
		for _, line := range strings.Split(text, "\n") {
			if line == "" || !strings.HasPrefix(line, " ") {
				section = line == "COMMANDS:" || line == "Commands:" || line == "SUBCOMMANDS:" || strings.HasSuffix(line, " Commands:")
				heading = heading || section
				continue
			}
			if !section {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			aliases := []string{}
			i := 0
			for ; i < len(fields); i++ {
				aliases = append(aliases, strings.Split(fields[i], ",")...)
				if !strings.HasSuffix(fields[i], ",") {
					i++
					break
				}
			}
			description := strings.Join(fields[i:], " ")
			hidden := strings.HasPrefix(description, "(hidden)") || strings.HasPrefix(description, "[hidden]") || strings.HasPrefix(description, "HIDDEN")
			for j, name := range aliases {
				if name == "" {
					continue
				}
				if !slices.Contains(h.names, name) {
					h.names = append(h.names, name)
				}
				if j == 0 && !hidden && name != "help" && name != "completion" && !slices.Contains(children, name) {
					children = append(children, name)
				}
			}
		}
		h.noCommandSection = !heading
		help[key] = h
		for _, name := range children {
			child := append(slices.Clone(words), name)
			found = append(found, child)
			walk(child)
		}
	}
	walk([]any{})
	return help, found, nil
}

// oracleUnstatedCall follows the six ordered QS15 steps. A nil row means a
// local/remote call, or an unstated declaration (reported separately).
func oracleUnstatedCall(subject map[string]any, call []any, help map[string]oracleHelp) map[string]any {
	words := []any{}
	var command map[string]any
	commands := oracleArray(subject["commands"])
	for _, value := range commands {
		c := oracleObject(value)
		prefix := oracleArray(c["words"])
		if len(prefix) <= len(call) && slices.Equal(prefix, call[:len(prefix)]) && (command == nil || len(prefix) > len(words)) {
			command, words = c, prefix
		}
	}
	if command != nil && command["changes_remote"] != false {
		return nil
	}
	rest := call[len(words):]
	if len(rest) > 0 && (rest[0] == "--pql-no-such-flag-7b3e" || rest[0] == strings.Repeat("a", 4096)) {
		rest = rest[1:]
	}
	h, asked := help[oracleKey(words)]
	state := h.state
	if !asked {
		state = "not_asked"
	}
	if h.state == "read" && h.noCommandSection {
		for _, value := range commands {
			longer := oracleArray(oracleObject(value)["words"])
			if len(longer) > len(words) && slices.Equal(longer[:len(words)], words) {
				h.state, state = "not_read", "not_read"
				break
			}
		}
	}
	known := slices.Clone(h.names)
	for _, value := range commands {
		prefix := oracleArray(oracleObject(value)["words"])
		if len(prefix) > len(words) && slices.Equal(prefix[:len(words)], words) {
			name := oracleString(prefix[len(words)])
			known = append(known, name)
		}
	}
	var matched any
	for _, arg := range rest {
		word := oracleString(arg)
		if slices.Contains(known, word) {
			matched = word
			break
		}
	}
	if matched == nil {
		flags := true
		for _, arg := range rest {
			word := oracleString(arg)
			flags = flags && strings.HasPrefix(word, "-")
		}
		if flags || h.state == "read" && len(h.names) == 0 || command["takes_arguments"] == true && (h.state == "read" || !asked) {
			return nil
		}
	}
	return map[string]any{"command": words, "matched": matched, "help": state}
}

func oracleUnstatedCalls(subject, preimages map[string]any, help map[string]oracleHelp) []any {
	out := []any{}
	seen := map[string]bool{}
	ids := []string{}
	for id := range preimages {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		pre := oracleObject(preimages[id])
		calls := []any{}
		for _, earlier := range oracleArray(pre["earlier"]) {
			key := oracleString(earlier)
			prior := oracleObject(preimages[key])
			if words, ok := prior["words"].([]any); ok {
				calls = append(calls, append(slices.Clone(words), oracleArray(prior["offline_args"])...))
			}
		}
		words, ok := pre["words"].([]any)
		parameters := oracleObject(pre["parameters"])
		if ok {
			words = slices.Clone(words)
			switch pre["probe"] {
			case "unknown_flag", "flag_named":
				words = append(words, "--pql-no-such-flag-7b3e")
			case "long_argument":
				words = append(words, strings.Repeat("a", 4096))
			case "refusal":
				words = append(words, oracleArray(parameters["args"])...)
			}
			calls = append(calls, append(words, oracleArray(pre["offline_args"])...))
		}
		if pre["probe"] == "planted_secret" {
			for _, value := range oracleArray(parameters["commands"]) {
				command := oracleObject(value)
				calls = append(calls, append(slices.Clone(oracleArray(command["words"])), oracleArray(command["offline_args"])...))
			}
		}
		for _, call := range calls {
			row := oracleUnstatedCall(subject, oracleArray(call), help)
			if row == nil {
				continue
			}
			key := oracleKey(row)
			if !seen[key] {
				seen[key] = true
				out = append(out, row)
			}
		}
	}
	return out
}

func oracleKey(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}
