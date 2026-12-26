package store

var parameters15 = parameter15Shapes()

// copyShape keeps a later format from widening an earlier format's reader.
func copyShape(s *shape) *shape {
	if s == nil {
		return nil
	}
	out := *s
	if s.fields != nil {
		out.fields = map[string]*shape{}
		for name, field := range s.fields {
			out.fields[name] = copyShape(field)
		}
	}
	out.item = copyShape(s.item)
	out.choices = nil
	for _, choice := range s.choices {
		out.choices = append(out.choices, copyShape(choice))
	}
	return &out
}
func withOptionalField(s *shape, name string, value *shape) *shape {
	extended := copyShape(s)
	extended.fields[name] = value
	return anyOf(s, extended)
}
func parameter15Shapes() []*shape {
	ps := parameter14Shapes()
	for i, s := range ps {
		ps[i] = copyShape(s)
	}
	// Only locations whose format is json can declare a single record.
	for _, index := range []int{9, 10, 11} {
		location := ps[index].fields["rows"].fields["location"]
		single := copyShape(location)
		single.fields["format"] = enum("json")
		single.fields["single_record"] = &shape{kind: "true"}
		ps[index].fields["rows"].fields["location"] = anyOf(location, single)
	}
	command := ps[4].fields["commands"].item
	ps[4].fields["commands"].item = withOptionalField(command, "stdin", hash())
	preview := copyShape(ps[8])
	preview.fields["preview"] = preview.fields["text"]
	delete(preview.fields, "text")
	ps[8] = anyOf(ps[8], preview)
	for _, index := range []int{0, 2, 3, 6, 7, 9, 10, 11} {
		ps[index] = withOptionalField(ps[index], "stdin", hash())
	}
	return ps
}
func preimage15Shape() *shape {
	s := preimage14Shape()
	s.fields["parameters"] = anyOf(parameters15...)
	return s
}
func newBaseline15Shape() *shape {
	s := newBaseline12Shape()
	s.fields["baseline_version"], s.fields["spec_version"] = enum("1.5"), enum("1.5")
	s.fields["preimages"] = dictionary(preimage15Shape())
	s.fields["preimages"].pattern = hashPattern
	return s
}
func validParameters15(p object) bool {
	ps := parameters15
	value := p["parameters"]
	switch p["probe"] {
	case "discovery":
		return ps[1].valid(value)
	case "bare", nil:
		return ps[2].valid(value)
	case "planted_secret":
		return parameters14[0].valid(value) || ps[4].valid(value) || ps[5].valid(value)
	case "unknown_flag", "flag_named", "long_argument", "refusal":
		if p["words"] == nil {
			return parameters14[0].valid(value)
		}
		index := 6
		if p["probe"] == "long_argument" {
			index = 7
		}
		if p["probe"] == "refusal" {
			index = 8
		}
		return ps[index].valid(value)
	case "store_unchanged":
		return ps[0].valid(value) || ps[9].valid(value)
	case "byte_bound":
		if p["words"] == nil {
			return parameters14[0].valid(value)
		}
		return ps[3].valid(value) || ps[11].valid(value)
	case "exit_codes":
		if p["words"] == nil {
			return parameters14[0].valid(value)
		}
		return obj(value)["exit_codes"] != nil && (ps[2].valid(value) || ps[10].valid(value))
	}
	return false
}
