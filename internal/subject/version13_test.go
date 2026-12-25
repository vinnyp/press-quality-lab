package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strings"
	"testing"
)

func version13Fixture(t *testing.T) File {
	t.Helper()
	s := liveFixture(t)
	s["subject_file_version"] = "1.3"
	s["commands"] = strictjson.Array{
		File{"words": strictjson.Array{"read"}, "class": "safe", "writes": false, "exit_codes": nil, "byte_bound": nil, "budget_seconds": strictjson.Number("10")},
		File{"words": strictjson.Array{"remove"}, "class": "destructive", "writes": true, "exit_codes": nil, "byte_bound": nil, "budget_seconds": strictjson.Number("10")},
	}
	s["runbooks"], s["offline"], s["secret"] = strictjson.Array{}, strictjson.Array{}, nil
	l := obj(s["live"])
	l["commands"], l["modes"], l["runbooks"], l["sync"] = strictjson.Array{}, strictjson.Array{}, strictjson.Array{}, "none"
	l["mcp"] = "none"
	return s
}
func v13Command(s File) File { return obj(arr(s["commands"])[1]) }
func v13Read(s File) File    { return obj(arr(s["commands"])[0]) }
func v13Refusal() File {
	return File{"args": strictjson.Array{}, "confirm": File{"args": strictjson.Array{"--yes"}, "position": "end"}, "text": "confirm removal", "env": File{"SYNTHETIC_KEY": "pql-synthetic-dummy"}, "read_back": File{"words": strictjson.Array{"read"}, "args": strictjson.Array{}}}
}
func v13Rows() File {
	return File{"offline": File{"format": "json", "pointer": "/rows"}, "may_be_empty": nil}
}
func v13Entry() File {
	return File{"words": strictjson.Array{"read"}, "remote_effect": "none", "remote_safe": nil, "local_writes": false, "calls": nil, "cost_per_call": "0", "needs_credential": false, "per_grade_arg": nil, "network_down": "fails", "fallback": strictjson.Array{}, "live_args": strictjson.Array{}, "store_only_args": nil, "prints_source": false, "volatile": File{"request": strictjson.Array{}, "response": strictjson.Array{}, "output": strictjson.Array{}}, "links": strictjson.Array{}, "end_marker": nil}
}
func v13Tool() File {
	c := v13Entry()
	for _, k := range []string{"words", "network_down", "fallback", "live_args", "store_only_args", "prints_source"} {
		delete(c, k)
	}
	c["name"] = "read"
	c["budget_seconds"] = strictjson.Number("10")
	c["arguments"] = File{}
	c["invalid_arguments"], c["result_bound"] = nil, nil
	return c
}
func v13MCP(c File) File {
	return File{"executable": nil, "args": strictjson.Array{}, "revision": "2026-07-28", "calls_per_start": File{"min": strictjson.Number("0"), "max": strictjson.Number("0")}, "start_budget_seconds": strictjson.Number("10"), "tools": strictjson.Array{c}, "output_budget": "none"}
}

// QL9, QS6, QS13: version 1.3 accepts the added declarations and optional excluded fields.
func TestVersion13Declarations(t *testing.T) {
	s := version13Fixture(t)
	v13Read(s)["probe_opt_outs"] = File{"unknown_flag": "accepts arbitrary flags", "long_argument": "accepts arbitrary arguments"}
	v13Read(s)["rows"] = v13Rows()
	v13Command(s)["refusal"] = v13Refusal()
	c := v13Entry()
	c["must_not_run"] = "requires personal input"
	delete(c, "calls")
	delete(c, "cost_per_call")
	obj(s["live"])["commands"] = strictjson.Array{c}
	tool := v13Tool()
	tool["must_not_run"] = "requires personal input"
	for _, k := range []string{"calls", "cost_per_call", "arguments", "budget_seconds"} {
		delete(tool, k)
	}
	tool["rows"] = File{"live": File{"source": "text", "format": "ndjson", "pointer": ""}, "may_be_empty": "empty account"}
	obj(s["live"])["mcp"] = v13MCP(tool)
	checkFixture(t, s, "")
}

// QS6, QS13: new command declarations obey their shapes, bounds and command references.
func TestVersion13Refusals(t *testing.T) {
	rows := []struct {
		name, rule string
		setup      func(File)
		change     func(File)
	}{
		{"QS6_opt_out_destructive", "QS6", func(s File) {
			v13Read(s)["probe_opt_outs"] = File{"unknown_flag": "arbitrary flags"}
			delete(obj(v13Command(s)["refusal"]), "read_back")
		}, func(s File) { v13Read(s)["class"] = "destructive" }},
		{"QS6_opt_out_empty", "QS6", func(s File) { v13Read(s)["probe_opt_outs"] = File{"unknown_flag": "arbitrary flags"} }, func(s File) { v13Read(s)["probe_opt_outs"] = File{} }},
		{"QS6_refusal_safe", "QS6", nil, func(s File) { v13Command(s)["class"] = "safe" }},
		{"QS6_refusal_placeholder_class", "QS6", nil, func(s File) { v13Command(s)["class"] = File{"placeholder": "State the class."} }},
		{"QS6_read_back_unknown", "QS6", nil, func(s File) { obj(obj(v13Command(s)["refusal"])["read_back"])["words"] = strictjson.Array{"unknown"} }},
		{"QS6_read_back_destructive", "QS6", nil, func(s File) { obj(obj(v13Command(s)["refusal"])["read_back"])["words"] = strictjson.Array{"remove"} }},
		{"QS7_refusal_env_reserved", "QS7", nil, func(s File) { obj(v13Command(s)["refusal"])["env"] = File{"HOME": "dummy"} }},
		{"QS7_refusal_env_never_passed", "QS7", nil, func(s File) { obj(v13Command(s)["refusal"])["env"] = File{"http_proxy": "dummy"} }},
		{"QS13_rows_empty_reason", "QS13", func(s File) { v13Read(s)["rows"] = v13Rows() }, func(s File) { obj(v13Read(s)["rows"])["may_be_empty"] = "" }},
		{"QS13_rows_no_reason", "QS13", func(s File) { v13Read(s)["rows"] = v13Rows() }, func(s File) { delete(obj(v13Read(s)["rows"]), "may_be_empty") }},
		{"QS13_rows_no_location", "QS13", func(s File) { v13Read(s)["rows"] = v13Rows() }, func(s File) { delete(obj(v13Read(s)["rows"]), "offline") }},
		{"QS13_rows_pointer", "QS13", func(s File) { v13Read(s)["rows"] = v13Rows() }, func(s File) { obj(obj(v13Read(s)["rows"])["offline"])["pointer"] = "/~2" }},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			s := version13Fixture(t)
			v13Command(s)["refusal"] = v13Refusal()
			if r.setup != nil {
				r.setup(s)
			}
			checkFixture(t, s, "")
			r.change(s)
			checkFixture(t, s, r.rule)
		})
	}
	for _, part := range []string{"args", "confirm", "text", "confirm.args", "confirm.position", "read_back.words", "read_back.args"} {
		t.Run("QS6_missing_"+strings.ReplaceAll(part, ".", "_"), func(t *testing.T) {
			s := version13Fixture(t)
			v13Command(s)["refusal"] = v13Refusal()
			checkFixture(t, s, "")
			target := obj(v13Command(s)["refusal"])
			bits := strings.Split(part, ".")
			if len(bits) == 2 {
				target = obj(target[bits[0]])
			}
			delete(target, bits[len(bits)-1])
			_, e := Parse(strictjson.Write(s))
			assertRule(t, e, "QS6")
			if e == nil || !strings.Contains(e.Error(), part) {
				t.Fatalf("missing part %s not named: %v", part, e)
			}
		})
	}
}
func TestVersion13LiveRefusals(t *testing.T) {
	for _, tool := range []bool{false, true} {
		label := "command"
		if tool {
			label = "tool"
		}
		t.Run(label, func(t *testing.T) {
			rows := []struct {
				name, rule string
				change     func(File)
			}{
				{"QL12_writer_exclusion", "QL12", func(c File) { c["remote_effect"] = "writes"; c["remote_safe"] = true; c["must_not_run"] = "do not run" }},
				{"QL12_empty_exclusion_reason", "QL12", func(c File) { c["must_not_run"] = "" }},
				{"QL12_missing_calls", "QL12", func(c File) { delete(c, "calls") }},
				{"QL12_missing_price", "QL12", func(c File) { delete(c, "cost_per_call") }},
			}
			if tool {
				rows = append(rows, struct {
					name, rule string
					change     func(File)
				}{"QL12_read_destructive", "QL12", func(c File) { c["destructive"] = true }}, struct {
					name, rule string
					change     func(File)
				}{"QS5_destructive_placeholder", "QS5", func(c File) { c["destructive"] = File{"placeholder": "State destructive."} }}, struct {
					name, rule string
					change     func(File)
				}{"QS13_structured_ndjson", "QS13", func(c File) {
					c["rows"] = File{"live": File{"source": "structured", "format": "ndjson", "pointer": ""}, "may_be_empty": nil}
				}})
			}
			for _, r := range rows {
				t.Run(r.name, func(t *testing.T) {
					s := version13Fixture(t)
					c := v13Entry()
					if tool {
						c = v13Tool()
						obj(s["live"])["mcp"] = v13MCP(c)
					} else {
						obj(s["live"])["commands"] = strictjson.Array{c}
					}
					checkFixture(t, s, "")
					r.change(c)
					checkFixture(t, s, r.rule)
				})
			}
		})
	}
}

// QS1: older versions reject the added declarations.
func TestVersion13OlderUnknownMembers(t *testing.T) {
	for _, version := range []string{"1.0", "1.1", "1.2"} {
		for _, member := range []string{"probe_opt_outs", "refusal", "rows"} {
			t.Run("version_"+strings.ReplaceAll(version, ".", "_")+"_"+member, func(t *testing.T) {
				s := version13Fixture(t)
				s["subject_file_version"] = version
				if version == "1.0" {
					delete(s, "live")
				}
				checkFixture(t, s, "")
				switch member {
				case "probe_opt_outs":
					v13Read(s)[member] = File{"unknown_flag": "arbitrary flags"}
				case "refusal":
					v13Command(s)[member] = v13Refusal()
				case "rows":
					v13Read(s)[member] = "none"
				}
				checkFixture(t, s, "QS1")
			})
		}
	}
}

func TestVersion13TypedDeclarations(t *testing.T) {
	s := version13Fixture(t)
	v13Read(s)["probe_opt_outs"] = File{"unknown_flag": "arbitrary flags"}
	v13Read(s)["rows"] = v13Rows()
	v13Command(s)["refusal"] = v13Refusal()
	c := v13Entry()
	c["must_not_run"] = "personal input"
	obj(s["live"])["commands"] = strictjson.Array{c}
	tool := v13Tool()
	tool["remote_effect"], tool["remote_safe"], tool["destructive"] = "writes", true, true
	tool["rows"] = "none"
	obj(s["live"])["mcp"] = v13MCP(tool)
	parsed, e := ParseSubject(strictjson.Write(s))
	if e != nil {
		t.Fatal(e)
	}
	read, remove := parsed.Commands[0], parsed.Commands[1]
	if read.ProbeOptOuts == nil || read.ProbeOptOuts.UnknownFlag != "arbitrary flags" || read.ProbeOptOuts.LongArgument != "" {
		t.Fatal(read)
	}
	if read.Rows == nil || read.Rows.None || read.Rows.Offline == nil || read.Rows.Offline.Format != "json" || read.Rows.Offline.Pointer != "/rows" || read.Rows.Live != nil || read.Rows.MayBeEmpty != nil {
		t.Fatal(read.Rows)
	}
	r := remove.Refusal
	if r == nil || len(r.Args) != 0 || len(r.Confirm.Args) != 1 || r.Confirm.Args[0] != "--yes" || r.Confirm.Position != "end" || r.Text != "confirm removal" || r.Env["SYNTHETIC_KEY"] != "pql-synthetic-dummy" || r.ReadBack == nil || len(r.ReadBack.Words) != 1 || r.ReadBack.Words[0] != "read" || len(r.ReadBack.Args) != 0 {
		t.Fatal(r)
	}
	if len(parsed.LiveCommands) != 1 || parsed.LiveCommands[0].MustNotRun == nil || *parsed.LiveCommands[0].MustNotRun != "personal input" {
		t.Fatal(parsed.LiveCommands)
	}
	if len(parsed.Tools) != 1 || parsed.Tools[0].Name != "read" || parsed.Tools[0].Destructive == nil || !*parsed.Tools[0].Destructive || parsed.Tools[0].Rows == nil || !parsed.Tools[0].Rows.None {
		t.Fatal(parsed.Tools)
	}
}

// QL19: create writes version 1.3 and omits author-only command declarations.
func TestVersion13CreateOmitsDeclarations(t *testing.T) {
	s := Create("bin/synthetic")
	checkFixture(t, s, "")
	if s["subject_file_version"] != "1.3" {
		t.Fatal(s["subject_file_version"])
	}
	for _, v := range arr(s["commands"]) {
		c := obj(v)
		for _, name := range []string{"probe_opt_outs", "refusal", "rows"} {
			if _, ok := c[name]; ok {
				t.Fatal(name)
			}
		}
	}
}

func TestVersion13SteeringDeclarations(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(File)
	}{
		{"LS2_excluded_live_safe", func(tool File) { tool["must_not_run"] = "personal input" }},
		{"LS2_destructive_disagrees", func(tool File) {
			tool["remote_effect"], tool["remote_safe"], tool["destructive"] = "writes", true, true
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := version13Fixture(t)
			tool := v13Tool()
			obj(s["live"])["mcp"] = v13MCP(tool)
			s["steering"] = File{"steering_version": "1.0", "model": "synthetic-model", "credential": File{"env": "SYNTHETIC_AGENT_KEY", "kind": "subscription"}, "estimate": "1", "live_safe": strictjson.Array{File{"tool": "read", "destructive": false}}, "prompts": strictjson.Array{File{"name": "read_data", "text": "Read the data.", "acceptable": strictjson.Array{"read"}, "forbidden": strictjson.Array{}}}}
			checkFixture(t, s, "")
			row.change(tool)
			checkFixture(t, s, "QS2")
		})
	}
}

// QS1: older versions reject the added declarations.
func TestVersion13LiveOlderUnknownMembers(t *testing.T) {
	for _, version := range []string{"1.0", "1.1", "1.2"} {
		for _, member := range []string{"must_not_run", "destructive", "rows"} {
			t.Run("version_"+strings.ReplaceAll(version, ".", "_")+"_"+member, func(t *testing.T) {
				s := version13Fixture(t)
				s["subject_file_version"] = version
				c := v13Tool()
				obj(s["live"])["mcp"] = v13MCP(c)
				live := s["live"]
				if version == "1.0" {
					delete(s, "live")
				}
				checkFixture(t, s, "")
				s["live"] = live
				switch member {
				case "must_not_run":
					c[member] = "personal input"
				case "destructive":
					c[member] = false
				case "rows":
					c[member] = "none"
				}
				checkFixture(t, s, "QS1")
			})
		}
	}
}

// QS6, QS13: new command declarations obey their shapes, bounds and command references.
func TestVersion13BoundsAndShapes(t *testing.T) {
	rows := []struct {
		name, rule string
		change     func(File)
	}{
		{"QS6_confirmation_empty", "QS6", func(s File) { obj(obj(v13Command(s)["refusal"])["confirm"])["args"] = strictjson.Array{} }},
		{"QS6_confirmation_position", "QS6", func(s File) { obj(obj(v13Command(s)["refusal"])["confirm"])["position"] = "before_words" }},
		{"QS6_refusal_text_short", "QS6", func(s File) { obj(v13Command(s)["refusal"])["text"] = "1234567" }},
		{"QS6_refusal_text_long", "QS6", func(s File) { obj(v13Command(s)["refusal"])["text"] = strings.Repeat("x", 1025) }},
		{"QS5_refusal_args_placeholder", "QS5", func(s File) { obj(v13Command(s)["refusal"])["args"] = File{"placeholder": "Supply arguments."} }},
		{"QS6_opt_out_reason_empty", "QS6", func(s File) { v13Read(s)["probe_opt_outs"] = File{"unknown_flag": ""} }},
		{"QS6_opt_out_reason_long", "QS6", func(s File) { v13Read(s)["probe_opt_outs"] = File{"long_argument": strings.Repeat("x", 513)} }},
		{"QS13_reason_long", "QS13", func(s File) { obj(v13Read(s)["rows"])["may_be_empty"] = strings.Repeat("x", 513) }},
		{"QS13_format", "QS13", func(s File) { obj(obj(v13Read(s)["rows"])["offline"])["format"] = "csv" }},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			s := version13Fixture(t)
			v13Command(s)["refusal"] = v13Refusal()
			v13Read(s)["rows"] = v13Rows()
			checkFixture(t, s, "")
			r.change(s)
			checkFixture(t, s, r.rule)
		})
	}
}

// QS6, QS13: new command declarations obey their shapes, bounds and command references.
func TestVersion13PositiveVariants(t *testing.T) {
	for _, r := range []struct {
		name   string
		change func(File)
	}{
		{"QS6_after_words", func(s File) { obj(obj(v13Command(s)["refusal"])["confirm"])["position"] = "after_words" }},
		{"QS6_optional_parts_absent", func(s File) { r := obj(v13Command(s)["refusal"]); delete(r, "env"); delete(r, "read_back") }},
		{"QS6_read_back_placeholder", func(s File) { v13Read(s)["class"] = File{"placeholder": "State the class."} }},
		{"QS13_none", func(s File) { v13Read(s)["rows"] = "none" }},
		{"QS13_live_only", func(s File) {
			v13Read(s)["rows"] = File{"live": File{"format": "ndjson", "pointer": ""}, "may_be_empty": nil}
		}},
		{"QS13_reason_limit", func(s File) {
			v13Read(s)["rows"] = v13Rows()
			obj(v13Read(s)["rows"])["may_be_empty"] = strings.Repeat("x", 512)
		}},
		{"QS6_opt_out_reason_limit", func(s File) { v13Read(s)["probe_opt_outs"] = File{"unknown_flag": strings.Repeat("x", 512)} }},
		{"QS6_refusal_text_limit", func(s File) { obj(v13Command(s)["refusal"])["text"] = strings.Repeat("x", 1024) }},
		{"QL12_destructive_false", func(s File) { c := v13Tool(); c["destructive"] = false; obj(s["live"])["mcp"] = v13MCP(c) }},
	} {
		t.Run(r.name, func(t *testing.T) {
			s := version13Fixture(t)
			v13Command(s)["refusal"] = v13Refusal()
			checkFixture(t, s, "")
			r.change(s)
			checkFixture(t, s, "")
		})
	}
}

// QS13: row declarations preserve their modes, locations, reasons and validation.
func TestVersion13ToolRowsRefusals(t *testing.T) {
	for _, r := range []struct {
		name, rule string
		change     func(File)
	}{
		{"QS13_offline_forbidden", "QS2", func(rows File) { rows["offline"] = File{"format": "json", "pointer": ""} }},
		{"QS13_live_required", "QS13", func(rows File) { delete(rows, "live") }},
		{"QS13_source_required", "QS13", func(rows File) { delete(obj(rows["live"]), "source") }},
		{"QS13_source_unknown", "QS13", func(rows File) { obj(rows["live"])["source"] = "stdout" }},
		{"QS5_source_placeholder", "QS5", func(rows File) { obj(rows["live"])["source"] = File{"placeholder": "Supply source."} }},
	} {
		t.Run(r.name, func(t *testing.T) {
			s := version13Fixture(t)
			c := v13Tool()
			rows := File{"live": File{"source": "structured", "format": "json", "pointer": ""}, "may_be_empty": nil}
			c["rows"] = rows
			obj(s["live"])["mcp"] = v13MCP(c)
			checkFixture(t, s, "")
			r.change(rows)
			checkFixture(t, s, r.rule)
		})
	}
}

// QS13: row declarations preserve their modes, locations, reasons and validation.
func TestVersion13TypedRowsAndReasons(t *testing.T) {
	s := version13Fixture(t)
	v13Read(s)["rows"] = File{"offline": File{"format": "json", "pointer": "/items"}, "live": File{"format": "ndjson", "pointer": ""}, "may_be_empty": "empty account"}
	r := v13Refusal()
	r["args"] = strictjson.Array{"--all"}
	obj(r["confirm"])["position"] = "after_words"
	obj(r["read_back"])["args"] = strictjson.Array{"--json"}
	v13Command(s)["refusal"] = r
	tool := v13Tool()
	tool["must_not_run"] = "personal input"
	tool["destructive"] = false
	tool["rows"] = File{"live": File{"source": "structured", "format": "json", "pointer": "/items"}, "may_be_empty": "empty workspace"}
	obj(s["live"])["mcp"] = v13MCP(tool)
	parsed, e := ParseSubject(strictjson.Write(s))
	if e != nil {
		t.Fatal(e)
	}
	rows := parsed.Commands[0].Rows
	if rows == nil || rows.MayBeEmpty == nil || *rows.MayBeEmpty != "empty account" || rows.Offline == nil || rows.Offline.Pointer != "/items" || rows.Live == nil || rows.Live.Format != "ndjson" || rows.Live.Pointer != "" {
		t.Fatal(rows)
	}
	refusal := parsed.Commands[1].Refusal
	if refusal == nil || len(refusal.Args) != 1 || refusal.Args[0] != "--all" || refusal.Confirm.Position != "after_words" || refusal.ReadBack == nil || len(refusal.ReadBack.Args) != 1 || refusal.ReadBack.Args[0] != "--json" {
		t.Fatal(refusal)
	}
	d := parsed.Tools[0]
	if d.Destructive == nil || *d.Destructive || d.MustNotRun == nil || *d.MustNotRun != "personal input" || d.Rows == nil || d.Rows.MayBeEmpty == nil || *d.Rows.MayBeEmpty != "empty workspace" || d.Rows.Offline != nil || d.Rows.Live == nil || d.Rows.Live.Source != "structured" || d.Rows.Live.Format != "json" || d.Rows.Live.Pointer != "/items" {
		t.Fatal(d)
	}
}

// QS6: new command declarations obey their shapes, bounds and command references.
func TestVersion13ReadBackBareDeclared(t *testing.T) {
	s := version13Fixture(t)
	v13Read(s)["words"] = strictjson.Array{}
	v13Command(s)["refusal"] = v13Refusal()
	obj(obj(v13Command(s)["refusal"])["read_back"])["words"] = strictjson.Array{}
	checkFixture(t, s, "")
	v13Read(s)["words"] = strictjson.Array{"read"}
	checkFixture(t, s, "QS6")
}

// QS6: new command declarations obey their shapes, bounds and command references.
func TestVersion13RefusalEnvironmentNames(t *testing.T) {
	for _, name := range []string{"bad-name", "1BAD", "HOME", "__CF_USER_TEXT_ENCODING", "HtTp_PrOxY", "SSL_CERT_FILE", "LD_PRELOAD", "DYLD_INSERT_LIBRARIES", "GODEBUG", "GOFLAGS", "PQL_TEST"} {
		t.Run(name, func(t *testing.T) {
			s := version13Fixture(t)
			v13Command(s)["refusal"] = v13Refusal()
			checkFixture(t, s, "")
			obj(v13Command(s)["refusal"])["env"] = File{name: "dummy"}
			checkFixture(t, s, "QS7")
		})
	}
}

func TestVersion13UnknownMemberStaysStrict(t *testing.T) {
	for _, version := range []string{"1.0", "1.1", "1.2", "1.3"} {
		t.Run(version, func(t *testing.T) {
			s := version13Fixture(t)
			s["subject_file_version"] = version
			if version == "1.0" {
				delete(s, "live")
			}
			checkFixture(t, s, "")
			v13Read(s)["unknown_member"] = true
			checkFixture(t, s, "QS2")
		})
	}
}

func TestVersion13OlderLiveCommandExclusion(t *testing.T) {
	for _, version := range []string{"1.0", "1.1", "1.2"} {
		t.Run(version, func(t *testing.T) {
			s := version13Fixture(t)
			s["subject_file_version"] = version
			live := obj(s["live"])
			if version == "1.0" {
				delete(s, "live")
			}
			checkFixture(t, s, "")
			entry := v13Entry()
			entry["must_not_run"] = "personal input"
			live["commands"] = strictjson.Array{entry}
			s["live"] = live
			checkFixture(t, s, "QS1")
		})
	}
}
