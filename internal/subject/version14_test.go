package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strings"
	"testing"
)

func version14Fixture(t *testing.T) File {
	t.Helper()
	s := version13Fixture(t)
	s["subject_file_version"] = "1.4"
	return s
}
func stdinSetting(value string) File {
	return File{"applies_to": strictjson.Array{strictjson.Array{"read"}}, "args": strictjson.Array{}, "env": File{}, "stdin": value}
}

// QS6, QS7, QS13: each negative declaration has a valid control.
func TestVersion14Validation(t *testing.T) {
	for _, row := range []struct {
		name, rule string
		change     func(File)
	}{
		{"text", "", func(s File) { v13Command(s)["refusal"] = v13Refusal() }},
		{"preview", "", func(s File) {
			r := v13Refusal()
			delete(r, "text")
			r["preview"] = "would remove rows"
			v13Command(s)["refusal"] = r
		}},
		{"both", "QS6", func(s File) { r := v13Refusal(); r["preview"] = "would remove rows"; v13Command(s)["refusal"] = r }},
		{"neither", "QS6", func(s File) { r := v13Refusal(); delete(r, "text"); v13Command(s)["refusal"] = r }},
		{"stdin_empty", "QS7", func(s File) { s["offline"] = strictjson.Array{stdinSetting("")} }},
		{"stdin_limit", "", func(s File) { s["offline"] = strictjson.Array{stdinSetting(strings.Repeat("x", 4096))} }},
		{"stdin_over", "QS7", func(s File) { s["offline"] = strictjson.Array{stdinSetting(strings.Repeat("x", 4097))} }},
		{"stdin_utf8_limit", "", func(s File) { s["offline"] = strictjson.Array{stdinSetting(strings.Repeat("é", 2048))} }},
		{"stdin_utf8_over", "QS7", func(s File) { s["offline"] = strictjson.Array{stdinSetting(strings.Repeat("é", 2049))} }},
		{"stdin_duplicate", "QS7", func(s File) { s["offline"] = strictjson.Array{stdinSetting("a"), stdinSetting("b")} }},
		{"single_record_false", "QS13", func(s File) {
			v13Read(s)["rows"] = File{"offline": File{"format": "json", "pointer": "", "single_record": false}, "may_be_empty": nil}
		}},
		{"single_record_ndjson", "QS13", func(s File) {
			v13Read(s)["rows"] = File{"offline": File{"format": "ndjson", "pointer": "", "single_record": true}, "may_be_empty": nil}
		}},
		{"store_only", "", func(s File) {
			v13Read(s)["rows"] = File{"store": File{"format": "json", "pointer": "", "single_record": true, "may_be_empty": "empty store"}, "may_be_empty": nil}
		}},
		{"item_negative", "QS13", func(s File) { setToolItem(s, "text", strictjson.Number("-1")) }},
		{"item_limit", "", func(s File) { setToolItem(s, "text", strictjson.Number("65535")) }},
		{"item_over", "QS13", func(s File) { setToolItem(s, "text", strictjson.Number("65536")) }},
		{"item_structured", "QS13", func(s File) { setToolItem(s, "structured", strictjson.Number("0")) }},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := version14Fixture(t)
			checkFixture(t, s, "")
			row.change(s)
			checkFixture(t, s, row.rule)
		})
	}
}
func setToolItem(s File, source string, item any) {
	tool := v13Tool()
	tool["rows"] = File{"live": File{"format": "json", "pointer": "", "source": source, "item": item}, "may_be_empty": nil}
	obj(s["live"])["mcp"] = v13MCP(tool)
}

// QS1: additions remain unknown in every earlier file version.
func TestVersion14Availability(t *testing.T) {
	for _, version := range []string{"1.0", "1.1", "1.2", "1.3"} {
		for _, field := range []string{"stdin", "preview", "store", "single_record", "reason", "item"} {
			t.Run(strings.ReplaceAll(version, ".", "_")+"_"+field, func(t *testing.T) {
				s := version14Fixture(t)
				switch field {
				case "stdin":
					s["offline"] = strictjson.Array{stdinSetting("input")}
				case "preview":
					r := v13Refusal()
					delete(r, "text")
					r["preview"] = "would remove rows"
					v13Command(s)["refusal"] = r
				case "store":
					v13Read(s)["rows"] = File{"store": File{"format": "json", "pointer": ""}, "may_be_empty": nil}
				case "single_record", "reason":
					rows := v13Rows()
					location := obj(rows["offline"])
					if field == "reason" {
						location["may_be_empty"] = "empty account"
					} else {
						location[field] = true
					}
					v13Read(s)["rows"] = rows
				case "item":
					setToolItem(s, "text", strictjson.Number("0"))
				}
				checkFixture(t, s, "")
				live := s["live"]
				s["subject_file_version"] = version
				if version == "1.0" {
					delete(s, "live")
				}
				// A tool declaration must remain present to exercise its unknown member.
				if field == "item" && version == "1.0" {
					s["live"] = live
				}
				checkFixture(t, s, "QS1")
			})
		}
	}
}

// QS6, QS7, QS13: typed declarations preserve presence and author text.
func TestVersion14TypedDeclarations(t *testing.T) {
	s := version14Fixture(t)
	s["offline"] = strictjson.Array{stdinSetting("abc")}
	r := v13Refusal()
	delete(r, "text")
	r["preview"] = "would remove rows"
	v13Command(s)["refusal"] = r
	v13Read(s)["rows"] = File{"offline": File{"format": "json", "pointer": "", "single_record": true, "may_be_empty": "empty output"}, "store": File{"format": "json", "pointer": "/items"}, "may_be_empty": "empty account"}
	setToolItem(s, "text", strictjson.Number("0"))
	parsed, e := ParseSubject(strictjson.Write(s))
	if e != nil {
		t.Fatal(e)
	}
	if len(parsed.Offline) != 1 || parsed.Offline[0].Stdin == nil || *parsed.Offline[0].Stdin != "abc" || parsed.Offline[0].AppliesTo[0][0] != "read" {
		t.Fatal(parsed.Offline)
	}
	refusal := parsed.Commands[1].Refusal
	if refusal == nil || refusal.Text != "" || refusal.Preview != "would remove rows" {
		t.Fatal(refusal)
	}
	rows := parsed.Commands[0].Rows
	if rows == nil || rows.Store == nil || rows.Store.Pointer != "/items" || rows.Store.MayBeEmpty != nil || rows.Offline == nil || !rows.Offline.SingleRecord || rows.Offline.MayBeEmpty == nil || *rows.Offline.MayBeEmpty != "empty output" || rows.MayBeEmpty == nil || *rows.MayBeEmpty != "empty account" {
		t.Fatal(rows)
	}
	tool := parsed.Tools[0].Rows.Live
	if tool.Item == nil || *tool.Item != 0 || tool.Source != "text" {
		t.Fatal(tool)
	}
	delete(obj(arr(s["offline"])[0]), "stdin")
	parsed, e = ParseSubject(strictjson.Write(s))
	if e != nil || parsed.Offline[0].Stdin != nil {
		t.Fatal(parsed, e)
	}
}
