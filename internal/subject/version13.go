package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strings"
)

// version13Shape adds only declarations allowed by QS1. Absent and null are
// distinct: the new optional declarations do not accept an explicit null.
func version13Shape(root *shape) {
	command := root.fields["commands"].item
	command.fields["probe_opt_outs"] = absent(object("QS6", map[string]*shape{
		"unknown_flag": absent(named("QS6", str(1, 512))), "long_argument": absent(named("QS6", str(1, 512))),
	}))
	args := func(min int) *shape { return named("QS6", minimumRule(array(min, 64, named("QS6", str(1, 4096))))) }
	command.fields["refusal"] = absent(object("QS6", map[string]*shape{
		"args": args(0), "confirm": object("QS6", map[string]*shape{"args": args(1), "position": named("QS6", enumeration("end", "after_words"))}), "text": named("QS6", str(8, 1024)),
		"env":       absent(&shape{kind: "object", rule: "QS7", max: 64, item: named("QS7", str(0, 4096))}),
		"read_back": absent(object("QS6", map[string]*shape{"words": named("QS6", words()), "args": args(0)})),
	}))
	command.fields["rows"] = absent(rowsShape(false))
	if live := root.fields["live"]; live != nil {
		add := func(entry *shape, tool bool) {
			entry.fields["must_not_run"] = absent(named("QL12", str(1, 512)))
			for _, name := range []string{"calls", "cost_per_call"} {
				entry.fields[name].excludedOptional = true
			}
			if tool {
				entry.fields["destructive"] = absent(named("QL12", &shape{kind: "boolean"}))
				entry.fields["rows"] = absent(rowsShape(true))
				for _, name := range []string{"arguments", "budget_seconds"} {
					entry.fields[name].excludedOptional = true
				}
			}
		}
		add(live.fields["commands"].item, false)
		for _, variant := range live.fields["mcp"].variants {
			if variant.kind == "object" {
				add(variant.fields["tools"].item, true)
			}
		}
	}
}
func absent(s *shape) *shape { s.absentAllowed = true; return s }
func rowsShape(tool bool) *shape {
	location := func() *shape {
		return object("QS13", map[string]*shape{"format": named("QS13", enumeration("json", "ndjson")), "pointer": named("QS13", partPointer())})
	}
	fields := map[string]*shape{"live": absent(location()), "may_be_empty": named("QS13", optional(str(1, 512)))}
	if tool {
		fields["live"].absentAllowed = false
		fields["live"].fields["source"] = named("QS13", enumeration("text", "structured"))
	} else {
		fields["offline"] = absent(location())
	}
	return &shape{rule: "QS13", variants: []*shape{{literals: []any{"none"}}, object("QS13", fields)}}
}
func version13Semantic(s File, bad map[string]bool) {
	if s["subject_file_version"] != "1.3" && s["subject_file_version"] != "1.4" {
		return
	}
	commands := map[string]File{}
	for _, v := range arr(s["commands"]) {
		c := obj(v)
		commands[key(c["words"])] = c
	}
	for _, v := range arr(s["commands"]) {
		c := obj(v)
		if opt, present := c["probe_opt_outs"]; present {
			if c["class"] == "destructive" || len(obj(opt)) == 0 {
				bad["QS6"] = true
			}
		}
		if value, present := c["refusal"]; present {
			r := obj(value)
			refusalCommands(s, c, r, bad)
			if c["class"] != "destructive" {
				bad["QS6"] = true
			}
			if read, present := r["read_back"]; present {
				target := commands[key(obj(read)["words"])]
				if target == nil || target["class"] == "destructive" {
					bad["QS6"] = true
				}
			}
			for name := range obj(r["env"]) {
				if liveReserved(name) || stringsReserved(name) {
					bad["QS7"] = true
				}
			}
		}
		rowsSemantic(c["rows"], false, bad)
	}
	for _, v := range arr(obj(s["live"])["commands"]) {
		version13LiveEntry(obj(v), bad)
	}
	for _, v := range arr(obj(obj(s["live"])["mcp"])["tools"]) {
		version13LiveEntry(obj(v), bad)
		rowsSemantic(obj(v)["rows"], true, bad)
	}
}
func rowsSemantic(value any, tool bool, bad map[string]bool) {
	o := obj(value)
	if o == nil {
		return
	}
	_, live := o["live"]
	_, offline := o["offline"]
	_, store := o["store"]
	if !tool && !live && !offline && !store {
		bad["QS13"] = true
	}
	if tool {
		l := obj(o["live"])
		if l["source"] == "structured" && l["format"] == "ndjson" {
			bad["QS13"] = true
		}
	}
}

// stringsReserved includes the platform environment namespace QS7 protects.
func stringsReserved(name string) bool { return strings.HasPrefix(name, "__CF_") }

// declarationPart names declaration structure, never a subject-supplied value.
func declarationPart(s File, rule string) string {
	if rule != "QS6" {
		return ""
	}
	for _, v := range arr(s["commands"]) {
		r := obj(obj(v)["refusal"])
		if r == nil {
			continue
		}
		for _, name := range []string{"args", "confirm", "text"} {
			if name == "text" && s["subject_file_version"] == "1.4" && r["preview"] != nil {
				continue
			}
			if _, ok := r[name]; !ok {
				return "refusal." + name + " missing"
			}
		}
		for _, group := range []string{"confirm", "read_back"} {
			o := obj(r[group])
			if o == nil {
				continue
			}
			names := []string{"args", "position"}
			if group == "read_back" {
				names = []string{"words", "args"}
			}
			for _, name := range names {
				if _, ok := o[name]; !ok {
					return "refusal." + group + "." + name + " missing"
				}
			}
		}
	}
	return ""
}

func version13LiveEntry(c File, bad map[string]bool) {
	if _, present := c["must_not_run"]; present && c["remote_effect"] != "none" {
		bad["QL12"] = true
	}
	if c["destructive"] == true && c["remote_effect"] != "writes" {
		bad["QL12"] = true
	}
}

// version13Availability attributes version-specific declarations to QS1 before
// schema validation attributes other unknown members to QS2.
func version13Availability(s File, bad map[string]bool) {
	if s["subject_file_version"] == "1.3" || s["subject_file_version"] == "1.4" {
		return
	}
	check := func(value any, members ...string) {
		for _, member := range members {
			if _, present := obj(value)[member]; present {
				bad["QS1"] = true
			}
		}
	}
	for _, command := range arr(s["commands"]) {
		check(command, "probe_opt_outs", "refusal", "rows")
	}
	live := obj(s["live"])
	for _, command := range arr(live["commands"]) {
		check(command, "must_not_run")
	}
	for _, tool := range arr(obj(live["mcp"])["tools"]) {
		check(tool, "must_not_run", "destructive", "rows")
	}
}

// refusalCommands checks the full call words, including arguments, under QS6.
// The planner imports subject, so this boundary cannot import its resolver.
func refusalCommands(s, command, r File, bad map[string]bool) {
	join := func(parts ...strictjson.Array) strictjson.Array {
		out := strictjson.Array{}
		for _, part := range parts {
			out = append(out, part...)
		}
		return out
	}
	resolves := func(words strictjson.Array, expected any) bool {
		var selected File
		best := -1
		for _, value := range arr(s["commands"]) {
			c := obj(value)
			prefix := arr(c["words"])
			if len(prefix) > best && len(prefix) <= len(words) && strictjson.EqualJSON(prefix, words[:len(prefix)]) {
				selected, best = c, len(prefix)
			}
		}
		return selected != nil && strictjson.EqualJSON(selected["words"], expected)
	}
	words, args := arr(command["words"]), arr(r["args"])
	confirm := obj(r["confirm"])
	confirmed := join(words, args, arr(confirm["args"]))
	if confirm["position"] == "after_words" {
		confirmed = join(words, arr(confirm["args"]), args)
	}
	for _, call := range []strictjson.Array{join(words, args), join(words, strictjson.Array{"--pql-no-such-flag-7b3e"}, args), confirmed} {
		if !resolves(call, command["words"]) {
			bad["QS6"] = true
		}
	}
	if read := obj(r["read_back"]); read != nil && !resolves(join(arr(read["words"]), arr(read["args"])), read["words"]) {
		bad["QS6"] = true
	}
}
