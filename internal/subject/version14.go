package subject

// version14Shape adds the declarations of QS1 without changing older shapes.
func version14Shape(root *shape) {
	root.fields["offline"].item.fields["stdin"] = absent(named("QS7", str(1, 4096)))
	refusal := root.fields["commands"].item.fields["refusal"]
	refusal.fields["text"].absentAllowed = true
	refusal.fields["preview"] = absent(named("QS6", str(8, 1024)))
	addRows := func(rows *shape, tool bool) {
		fields := rows.variants[1].fields
		if !tool {
			fields["store"] = absent(object("QS13", map[string]*shape{"format": named("QS13", enumeration("json", "ndjson")), "pointer": named("QS13", partPointer())}))
		}
		for _, name := range []string{"offline", "live", "store"} {
			location := fields[name]
			if location == nil {
				continue
			}
			location.fields["may_be_empty"] = absent(named("QS13", str(1, 512)))
			if tool {
				location.fields["item"] = absent(named("QS13", integer(0, 65535)))
			} else {
				location.fields["single_record"] = absent(&shape{rule: "QS13", literals: []any{true}})
			}
		}
	}
	addRows(root.fields["commands"].item.fields["rows"], false)
	if live := root.fields["live"]; live != nil {
		for _, variant := range live.fields["mcp"].variants {
			if variant.kind == "object" {
				addRows(variant.fields["tools"].item.fields["rows"], true)
			}
		}
	}
}

func version14Availability(s File, bad map[string]bool) {
	if VersionAtLeast(s["subject_file_version"], "1.4") {
		return
	}
	check := func(value any, names ...string) {
		for _, name := range names {
			if _, present := obj(value)[name]; present {
				bad["QS1"] = true
			}
		}
	}
	for _, v := range arr(s["offline"]) {
		check(v, "stdin")
	}
	rows := func(value any) {
		r := obj(value)
		check(r, "store")
		for _, name := range []string{"offline", "live", "store"} {
			check(r[name], "may_be_empty", "single_record", "item")
		}
	}
	for _, v := range arr(s["commands"]) {
		c := obj(v)
		check(c["refusal"], "preview")
		rows(c["rows"])
	}
	for _, v := range arr(obj(obj(s["live"])["mcp"])["tools"]) {
		rows(obj(v)["rows"])
	}
}

func version14Semantic(s File, bad map[string]bool) {
	if !VersionAtLeast(s["subject_file_version"], "1.4") {
		return
	}
	supplied := map[string]bool{}
	for _, v := range arr(s["offline"]) {
		setting := obj(v)
		if value, present := setting["stdin"]; present {
			input, ok := value.(string)
			if !ok || len(input) < 1 || len(input) > 4096 {
				bad["QS7"] = true
			}
			// Repeated words within one setting still give one input to that command.
			own := map[string]bool{}
			for _, words := range arr(setting["applies_to"]) {
				own[key(words)] = true
			}
			for command := range own {
				if supplied[command] {
					bad["QS7"] = true
				}
				supplied[command] = true
			}
		}
	}
	for _, v := range arr(s["commands"]) {
		c := obj(v)
		if r := obj(c["refusal"]); r != nil {
			_, text := r["text"]
			_, preview := r["preview"]
			if text == preview {
				bad["QS6"] = true
			}
		}
		version14Rows(c["rows"], false, bad)
	}
	for _, v := range arr(obj(obj(s["live"])["mcp"])["tools"]) {
		version14Rows(obj(v)["rows"], true, bad)
	}
}
func version14Rows(value any, tool bool, bad map[string]bool) {
	if tool {
		for _, name := range []string{"offline", "store"} {
			if _, present := obj(value)[name]; present {
				bad["QS13"] = true
			}
		}
	}
	for _, name := range []string{"offline", "live", "store"} {
		location := obj(obj(value)[name])
		if _, present := location["single_record"]; present && (location["format"] != "json" || location["source"] != nil) {
			bad["QS13"] = true
		}
		if _, present := location["item"]; present && location["source"] != "text" {
			bad["QS13"] = true
		}
	}
}
