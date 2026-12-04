package subject

import "regexp"

// Live shapes follow QL9 to QL20. Literal JSON positions remain opaque: their
// object members do not become declarations or placeholder positions.
func liveShape() *shape {
	p := partPointer()
	boolean := func() *shape { return &shape{kind: "boolean"} }
	env := func() *shape { return patterned(str(1, 128), `^[A-Za-z_][A-Za-z0-9_]*$`) }
	flag := func() *shape { return patterned(str(2, 66), `^--?[A-Za-z0-9][A-Za-z0-9-]{0,63}$`) }
	anyValue := func() *shape { return &shape{kind: "any"} }
	choice := func(rule string, shapes ...*shape) *shape { return &shape{rule: rule, variants: shapes} }
	constant := func(v ...any) *shape { return &shape{literals: v} }
	calls := func(minimum int) *shape {
		return object("QL12", map[string]*shape{"min": integer(0, 65536), "max": integer(minimum, 65536)})
	}
	marker := optional(object("QL14", map[string]*shape{"pointer": p, "value": anyValue()}))
	requestPart := choice("QL14", object("QL14", map[string]*shape{"query": str(1, 256)}), object("QL14", map[string]*shape{"body": p}), object("QL14", map[string]*shape{"path": integer(0, 255)}))
	volatile := object("QL14", map[string]*shape{
		"request": array(0, 64, requestPart), "response": array(0, 64, p),
		"output": array(0, 64, choice("QL14", object("QL14", map[string]*shape{"pointer": p}), object("QL14", map[string]*shape{"pattern": str(1, 256)}))),
	})
	truncation := choice("QL52", object("QL52", map[string]*shape{"stream": enumeration("stdout", "stderr"), "contains": str(1, 4096)}), object("QL52", map[string]*shape{"pointer": p, "value": anyValue()}))
	arguments := &shape{kind: "object", max: 256, item: anyValue(), arbitraryNames: true}
	entry := func(tool bool) *shape {
		fields := map[string]*shape{
			"remote_effect": fill(enumeration("none", "writes")), "remote_safe": fill(constant(true, false, "once", nil)),
			"local_writes": fill(boolean()), "calls": fill(optional(calls(1))),
			"cost_per_call":    fill(patterned(str(1, 64), `^(0|[1-9][0-9]*)(\.[0-9]*[1-9])?$`)),
			"needs_credential": fill(boolean()), "volatile": volatile, "links": array(0, 64, p), "end_marker": marker,
		}
		if tool {
			fields["name"] = patterned(str(1, 128), `^[A-Za-z0-9_./-]+$`)
			fields["per_grade_arg"] = optional(object("QL12", map[string]*shape{"argument": str(1, 256)}))
			fields["budget_seconds"] = integer(1, 3600)
			fields["arguments"] = arguments
			fields["invalid_arguments"] = optional(&shape{kind: "object", max: 256, item: anyValue(), arbitraryNames: true})
			fields["result_bound"] = optional(integer(1, 1048576))
		} else {
			fields["words"] = words()
			fields["network_down"] = fill(enumeration("fails", "store"))
			fields["fallback"] = unique(array(0, 2, enumeration("server_error", "rate_limit")))
			fields["per_grade_arg"] = optional(object("QL12", map[string]*shape{"flag": flag()}))
			fields["live_args"] = words()
			fields["store_only_args"] = optional(words())
			fields["prints_source"] = fill(boolean())
		}
		return object("QL12", fields)
	}
	location := choice("QL11", object("QL11", map[string]*shape{"header": patterned(str(1, 128), `^[A-Za-z0-9-]+$`), "scheme": optional(patterned(str(1, 64), `^[A-Za-z0-9._-]+$`))}), object("QL11", map[string]*shape{"query": str(1, 256)}), object("QL11", map[string]*shape{"cookie": patterned(str(1, 128), "^[!#-+\\-.0-9A-Z^-z|~]+$")}))
	form := fill(optional(object("QL11", map[string]*shape{
		"prefix": str(0, 32), "length": choice("QL11", integer(1, 512), object("QL11", map[string]*shape{"min": integer(1, 511), "max": integer(2, 512)})),
		"alphabet": enumeration("alnum", "alnum-lower", "hex-lower", "hex-upper", "base64url", "base64", "printable", "digits"),
	})))
	credential := object("QL11", map[string]*shape{"env": fill(env()), "location": location, "secret": boolean(), "part_of": optional(env()), "form": form})
	response := object("QL52", map[string]*shape{"part": p, "key": p})
	list := object("QL52", map[string]*shape{"words": words(), "store_only_args": words(), "key": p, "truncation": optional(truncation), "response": optional(copyShape(response))})
	search := object("QL52", map[string]*shape{"words": words(), "store_only_args": words(), "key": p, "field": p, "truncation": optional(truncation), "response": optional(copyShape(response)), "empty_on_no_match": boolean(), "query": choice("QL52", object("QL52", map[string]*shape{"flag": flag()}), object("QL52", map[string]*shape{"positional": constant(true)}))})
	sync := object("QL52", map[string]*shape{
		"command": words(), "treatment": choice("QL52", enumeration("add_update", "remove_absent"), object("QL52", map[string]*shape{"deleted": p, "value": anyValue()})),
		"records": response, "list": list, "search": choice("QL52", constant("absent"), search),
		"count":        choice("QL52", constant("absent"), object("QL52", map[string]*shape{"words": words(), "store_only_args": words(), "pointer": p})),
		"seed_records": optional(computation()), "requests": choice("QL52", constant("not_pinned"), ruleTree(requestSequenceShape(), "QL52")), "end_marker": marker,
		"enumeration": optional(object("QL52", map[string]*shape{
			"request": ruleTree(requestShape(true), "QL52"), "paging": choice("QL52", constant("unpaged"), object("QL52", map[string]*shape{"link": p})),
			"end_marker": marker, "max_pages": integer(1, 10000), "seed_has_no_cursor": constant(true),
		})),
	})
	budget := object("QL48", map[string]*shape{
		"setting": choice("QL48", object("QL48", map[string]*shape{"argument": str(1, 256)}), object("QL48", map[string]*shape{"env": env()})),
		"unit":    enumeration("bytes", "items"), "items": optional(partPointer()), "tool": str(1, 128), "arguments": arguments,
		"budget_part": optional(requestPart), "signal": truncation,
	})
	mcp := object("QL13", map[string]*shape{
		"executable": optional(named("QL13", relative())), "args": words(), "revision": constant("2026-07-28", "2025-11-25", "2025-06-18", nil),
		"calls_per_start": named("QL13", calls(0)), "start_budget_seconds": integer(1, 60), "tools": array(0, 128, entry(true)),
		"output_budget": fill(choice("QL48", constant("none"), budget)),
	})
	live := object("QL9", map[string]*shape{
		"base_url": fill(named("QL10", object("QL10", map[string]*shape{"env": env()}))), "origin": fill(named("QL10", str(1, 300))), "base_path": fill(named("QL10", str(1, 1024))),
		"credentials": named("QL11", array(0, 16, credential)), "response_credentials": named("QL11", array(0, 64, choice("QL11", p, object("QL11", map[string]*shape{"header": patterned(str(1, 128), `^[A-Za-z0-9-]+$`)})))),
		"cost_unit": fill(named("QL18", patterned(str(1, 16), `^[A-Za-z_]+$`))), "pacing_ms": named("QL14", optional(integer(1, 60000))), "store_env": named("QL18", optional(env())),
		"store_max_bytes": fill(named("QL18", integer(0, 1073741824))), "config_paths": fill(named("QL18", array(0, 64, named("QL18", relative())))),
		"key_file":      fill(optional(object("QL18", map[string]*shape{"path": named("QL18", relative()), "form": constant("plain")}))),
		"source_field":  fill(choice("QL18", constant("none"), object("QL18", map[string]*shape{"pointer": p, "remote": anyValue(), "store": anyValue()}))),
		"env":           {kind: "object", rule: "QL18", max: 256, item: str(0, 4096), nameShape: env()},
		"personal_args": fill(named("QL18", array(0, 256, str(1, 256)))), "kept_headers": named("QL18", unique(array(0, 32, patterned(str(1, 256), "^[!#$%&'*+.^_`|~0-9a-z-]+$")))),
		"commands": named("QL12", array(0, 512, entry(false))), "mcp": fill(choice("QL13", constant("none"), mcp)), "sync": fill(choice("QL17", constant("none"), sync)),
		"modes":    named("QL16", array(0, 1024, object("QL16", map[string]*shape{"runbook": runbookName(), "modes": modesShape()}))),
		"runbooks": named("QL16", array(0, 1024, liveRunbookShape(arguments))),
	})
	return live
}

func patterned(s *shape, expression string) *shape {
	s.expression = regexp.MustCompile(expression)
	return s
}
func unique(s *shape) *shape { s.unique = true; return s }
func partPointer() *shape    { return patterned(str(0, 1024), `^(/([^/~]|~[01])*)*$`) }
func modesShape() *shape     { return unique(array(1, 2, enumeration("live", "replay"))) }
func requestShape(get bool) *shape {
	method := patterned(str(1, 16), `^[A-Z]+$`)
	body := &shape{kind: "any"}
	if get {
		method = enumeration("GET")
		body = &shape{literals: []any{nil}}
	}
	pair := array(2, 2, str(0, 4096))
	return object("QL46", map[string]*shape{"method": method, "path": patterned(str(0, 4096), `^([^/].*)?$`), "query": array(0, 256, pair), "body": body})
}
func requestSequenceShape() *shape {
	paging := object("QL46", map[string]*shape{
		"kind": enumeration("link", "cursor", "counter"), "part": optional(partPointer()), "param": optional(str(1, 256)), "step": optional(integer(1, 1000000)),
		"limit": optional(integer(1, 100000)), "limit_arg": optional(object("QL46", map[string]*shape{"flag": patterned(str(2, 66), `^--?[A-Za-z0-9][A-Za-z0-9-]{0,63}$`)})),
	})
	return object("QL46", map[string]*shape{"requests": array(1, 256, requestShape(false)), "paging": optional(paging)})
}
func liveRunbookShape(arguments *shape) *shape {
	comp := computation()
	comp.fields["captures"] = named("QL45", array(0, 0, name()))
	comp.fields["reads"] = unique(array(0, 256, name()))
	check := subjectShape().fields["runbooks"].item.fields["steps"].item.fields["checks"].item
	check.fields["predicate"] = enumeration("exit_code", "stdout_equals", "stdout_json_equals", "stdout_contains", "stdout_not_contains", "stderr_contains", "stdout_bytes_at_most", "json_path_equals", "row_count", "stdout_empty", "request_equals", "request_sequence")
	check.fields["expected"] = &shape{choices: []*shape{object("", map[string]*shape{"literal": {kind: "any"}}), object("QA4", map[string]*shape{"computation": comp})}}
	check.fields["precondition"] = optional(object("QA4", map[string]*shape{"computation": comp}))
	check.fields["expects_truncation"] = &shape{kind: "boolean"}
	check.fields["compares"] = optional(object("QL39", map[string]*shape{"steps": unique(array(2, 2, name()))}))
	call := &shape{variants: []*shape{object("QL16", map[string]*shape{"words": words()}), object("QL16", map[string]*shape{"tool": str(1, 128), "arguments": arguments})}}
	return object("QL16", map[string]*shape{"name": runbookName(), "modes": modesShape(), "steps": array(1, 256, object("QL16", map[string]*shape{"name": runbookName(), "call": call, "budget_seconds": integer(1, 3600), "checks": array(1, 64, check)}))})
}

func copyShape(s *shape) *shape { c := *s; return &c }
func liveShapeRules(s *shape, inherited string) {
	if s.rule == "" {
		s.rule = inherited
	}
	if liveBoundClause(s.rule) {
		s.boundRule = "QL20"
	}
	fields := make(map[string]*shape, len(s.fields))
	for name, child := range s.fields {
		c := copyShape(child)
		liveShapeRules(c, s.rule)
		fields[name] = c
	}
	s.fields = fields
	if s.item != nil {
		s.item = copyShape(s.item)
		liveShapeRules(s.item, s.rule)
	}
	for i, child := range s.variants {
		s.variants[i] = copyShape(child)
		liveShapeRules(s.variants[i], s.rule)
	}
	for i, child := range s.choices {
		s.choices[i] = copyShape(child)
		liveShapeRules(s.choices[i], s.rule)
	}
}

// ruleTree assigns the defining clause to a shape reused in another context.
func ruleTree(s *shape, rule string) *shape {
	s.rule = rule
	for _, child := range s.fields {
		ruleTree(child, rule)
	}
	if s.item != nil {
		ruleTree(s.item, rule)
	}
	for _, child := range s.variants {
		ruleTree(child, rule)
	}
	for _, child := range s.choices {
		ruleTree(child, rule)
	}
	return s
}

func liveBoundClause(rule string) bool {
	switch rule {
	case "QL9", "QL10", "QL11", "QL12", "QL13", "QL14", "QL16", "QL17", "QL18":
		return true
	}
	return false
}
