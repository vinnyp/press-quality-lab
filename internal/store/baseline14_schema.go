package store

import "regexp"

var parameters14 = parameter14Shapes()

func sizedString(minimum, maximum int) *shape {
	s := str()
	s.min, s.max = minimum, maximum
	return s
}
func boundedList(item *shape, minimum, maximum int) *shape {
	s := list(item)
	s.min, s.max = minimum, maximum
	return s
}
func parameter14Shapes() []*shape {
	ps := parameterShapes()
	codes := null(list(&shape{kind: "integer", minimum: 0, max: 255}))
	args := boundedList(sizedString(1, 4096), 0, 64)
	words := boundedList(sizedString(1, 256), 0, 64)
	env := dictionary(hash())
	env.max = 64
	budget := integer(1)
	budget.max = 3600
	pointer := str()
	pointer.pattern = regexp.MustCompile(`^(/([^/~]|~[01])*)*$`)
	pointer.max = 1024
	rows := fields(map[string]*shape{"location": fields(map[string]*shape{"format": enum("json ndjson"), "pointer": pointer}), "may_be_empty": {kind: "boolean"}})
	return append(ps,
		fields(map[string]*shape{"flag": enum("--pql-no-such-flag-7b3e"), "exit_codes": codes}),
		fields(map[string]*shape{"length": {kind: "integer", minimum: 4096, max: 4096}, "exit_codes": codes}),
		fields(map[string]*shape{"args": args, "confirm": fields(map[string]*shape{"args": boundedList(sizedString(1, 4096), 1, 64), "position": enum("end after_words")}), "text": sizedString(8, 1024), "env": env, "read_back": null(fields(map[string]*shape{"words": words, "args": args, "budget_seconds": budget, "exit_codes": codes})), "exit_codes": codes}),
		fields(map[string]*shape{"rows": rows}),
		fields(map[string]*shape{"exit_codes": list(&shape{kind: "integer", minimum: 0, max: 255}), "rows": rows}),
		fields(map[string]*shape{"bound": integer(1), "rows": rows}))
}
func preimage14Shape() *shape {
	s := preimageShape()
	s.fields["probe"] = null(enum("discovery bare byte_bound exit_codes planted_secret store_unchanged unknown_flag flag_named long_argument refusal"))
	s.fields["parameters"] = anyOf(parameters14...)
	return s
}
func newBaseline14Shape() *shape {
	s := newBaseline12Shape()
	s.fields["baseline_version"], s.fields["spec_version"] = enum("1.4"), enum("1.4")
	s.fields["preimages"] = dictionary(preimage14Shape())
	s.fields["preimages"].pattern = hashPattern
	return s
}
func validParameters14(p object) bool {
	ps := parameters14
	v := p["parameters"]
	switch p["probe"] {
	case "unknown_flag", "flag_named", "long_argument", "refusal":
		if p["words"] == nil {
			return ps[0].valid(v)
		}
		index := 6
		if p["probe"] == "long_argument" {
			index = 7
		}
		if p["probe"] == "refusal" {
			index = 8
		}
		return ps[index].valid(v)
	case "store_unchanged":
		return validParameters(p) || ps[9].valid(v)
	case "exit_codes":
		return validParameters(p) || p["words"] != nil && ps[10].valid(v)
	case "byte_bound":
		return validParameters(p) || p["words"] != nil && ps[11].valid(v)
	}
	return validParameters(p)
}
