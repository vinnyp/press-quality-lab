package subject

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func liveExample(t *testing.T, name string) File {
	t.Helper()
	path := filepath.Join("../..", kitpath.Current, name)
	if name == "u16a-mcp" {
		path = "testdata/u16a-mcp.json"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, refusal := Parse(data)
	if refusal != nil {
		t.Fatal(refusal)
	}
	return s
}

func requestBook(s File) (File, File) {
	r := File{"method": "GET", "path": "widgets", "query": strictjson.Array{}, "body": nil}
	c := File{"dimension": "flag-conformance", "predicate": "request_sequence", "path": nil, "expected": File{"literal": File{"requests": strictjson.Array{r}, "paging": nil}}, "precondition": nil, "exit_codes": nil, "expects_truncation": false, "compares": nil}
	st := File{"name": "read", "call": File{"words": strictjson.Array{"get"}}, "budget_seconds": strictjson.Number("30"), "checks": strictjson.Array{c}}
	obj(s["live"])["runbooks"] = strictjson.Array{File{"name": "requests", "modes": strictjson.Array{"live"}, "steps": strictjson.Array{st}}}
	return st, c
}

func TestLiveReviewRefusals(t *testing.T) {
	type A = strictjson.Array
	number := func(n string) any { return strictjson.Number(n) }
	rows := []struct {
		name, rule string
		setup      func(File)
		change     func(File)
	}{
		{"writerstoreargs", "QL12", func(s File) {
			c := obj(arr(obj(s["live"])["commands"])[0])
			c["remote_effect"] = "writes"
			c["remote_safe"] = true
			c["store_only_args"] = nil
		}, func(s File) { obj(arr(obj(s["live"])["commands"])[0])["store_only_args"] = A{} }},
		{"version10live", "QL9", nil, func(s File) { s["subject_file_version"] = "1.0" }},
		{"version11missinglive", "QL9", nil, func(s File) { delete(s, "live") }},
		{"personalwholeequals", "QL18", func(s File) { obj(s["live"])["personal_args"] = A{"--mine=x"} }, func(s File) { obj(arr(obj(s["live"])["commands"])[0])["live_args"] = A{"--mine=x"} }},
		{"keyshm", "QL47", func(s File) {
			s["store"] = "state"
			obj(s["live"])["key_file"] = File{"path": "other", "form": "plain"}
		}, func(s File) { obj(obj(s["live"])["key_file"])["path"] = "state-shm" }},
		{"absoluteconfig", "QL18", nil, func(s File) { obj(s["live"])["config_paths"] = A{"/state"} }},
		{"absolutekey", "QL18", nil, func(s File) { obj(s["live"])["key_file"] = File{"path": "/state", "form": "plain"} }},
		{"emptypattern", "QL20", nil, func(s File) {
			obj(obj(arr(obj(s["live"])["commands"])[0])["volatile"])["output"] = A{File{"pattern": ""}}
		}},
		{"reservedbase", "QL21", nil, func(s File) { obj(obj(s["live"])["base_url"])["env"] = "GODEBUG" }},
		{"reservedstore", "QL21", nil, func(s File) { obj(s["live"])["store_env"] = "GODEBUG" }},
		{"storebasecollision", "QL21", nil, func(s File) { l := obj(s["live"]); l["store_env"] = obj(l["base_url"])["env"] }},
		{"livebasecollision", "QL21", nil, func(s File) { l := obj(s["live"]); obj(l["env"])[text(obj(l["base_url"])["env"])] = "synthetic" }},
		{"storecredentialcollision", "QL21", nil, func(s File) { l := obj(s["live"]); l["store_env"] = obj(arr(l["credentials"])[0])["env"] }},
		{"credentialbasecollision", "QL21", nil, func(s File) { l := obj(s["live"]); obj(arr(l["credentials"])[0])["env"] = obj(l["base_url"])["env"] }},
		{"credentialreserved", "QL11", nil, func(s File) { obj(arr(obj(s["live"])["credentials"])[0])["env"] = "GODEBUG" }},
		{"offlinecredential", "QL11", nil, func(s File) {
			l := obj(s["live"])
			s["offline"] = A{File{"applies_to": A{A{"get"}}, "args": A{}, "env": File{text(obj(arr(l["credentials"])[0])["env"]): "synthetic"}}}
		}},
		{"offlinereserved", "QL21", nil, func(s File) {
			s["offline"] = A{File{"applies_to": A{A{"get"}}, "args": A{}, "env": File{"GODEBUG": "synthetic"}}}
		}},
		{"truncationdimension", "QL45", func(s File) { requestBook(s) }, func(s File) { _, c := requestBook(s); c["expects_truncation"] = true }},
		{"latercomparison", "QL39", func(s File) { requestBook(s) }, func(s File) { _, c := requestBook(s); c["compares"] = File{"steps": A{"read", "later"}} }},
		{"bareprefix", "QS6", func(s File) {
			s["commands"] = append(arr(s["commands"]), File{"words": A{}, "class": "safe", "writes": false, "exit_codes": nil, "byte_bound": nil, "budget_seconds": number("30")})
			requestBook(s)
		}, func(s File) { st, _ := requestBook(s); obj(st["call"])["words"] = A{"unknown"} }},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			s := liveFixture(t)
			if row.setup != nil {
				row.setup(s)
			}
			checkFixture(t, s, "")
			row.change(s)
			checkFixture(t, s, row.rule)
		})
	}
}

func TestLiveMCPRefusals(t *testing.T) {
	type A = strictjson.Array
	for _, row := range []struct {
		name, rule string
		change     func(File)
	}{
		{"callsrange", "QL13", func(m File) {
			m["calls_per_start"] = File{"min": strictjson.Number("2"), "max": strictjson.Number("1")}
		}},
		{"executableabsolute", "QL13", func(m File) { m["executable"] = "/server" }},
		{"executableescape", "QL13", func(m File) { m["executable"] = "../server" }},
		{"budgettool", "QL48", func(m File) { obj(m["output_budget"])["tool"] = "unknown" }},
		{"budgetitems", "QL48", func(m File) { obj(m["output_budget"])["unit"] = "items"; obj(m["output_budget"])["items"] = nil }},
		{"budgetreserved", "QL21", func(m File) { obj(m["output_budget"])["setting"] = File{"env": "GODEBUG"} }},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := liveExample(t, "u16a-mcp")
			m := obj(obj(s["live"])["mcp"])
			checkFixture(t, s, "")
			row.change(m)
			checkFixture(t, s, row.rule)
		})
	}
	// A tool's own volatile request declaration constrains its paging parameter.
	s := liveExample(t, "u16a-mcp")
	st, c := requestBook(s)
	m := obj(obj(s["live"])["mcp"])
	tool := obj(arr(m["tools"])[0])
	st["call"] = File{"tool": tool["name"], "arguments": File{}}
	seq := obj(obj(c["expected"])["literal"])
	seq["paging"] = File{"kind": "cursor", "part": "/next", "param": "cursor", "step": nil, "limit": nil, "limit_arg": nil}
	checkFixture(t, s, "")
	obj(tool["volatile"])["request"] = A{File{"query": "cursor"}}
	checkFixture(t, s, "QL46")
	obj(tool["volatile"])["request"] = A{}
	g := obj(seq["paging"])
	g["limit"] = strictjson.Number("2")
	g["limit_arg"] = File{"flag": "--limit"}
	checkFixture(t, s, "QL46")
}

func TestLiveSyncRefusals(t *testing.T) {
	for _, field := range []string{"command", "list", "search", "count"} {
		t.Run(field, func(t *testing.T) {
			s := liveExample(t, "cases/case-190/subject.json")
			sync := obj(obj(s["live"])["sync"])
			checkFixture(t, s, "")
			if field == "command" {
				sync[field] = strictjson.Array{"unknown"}
			} else {
				obj(sync[field])["words"] = strictjson.Array{"unknown"}
			}
			checkFixture(t, s, "QL52")
		})
	}
	for _, row := range []struct {
		name   string
		change func(File)
	}{
		{"link", func(g File) { g["kind"] = "link" }},
		{"cursor", func(g File) { g["part"] = nil }},
		{"counter", func(g File) { g["kind"] = "counter" }},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := liveExample(t, "cases/case-190/subject.json")
			sync := obj(obj(s["live"])["sync"])
			checkFixture(t, s, "")
			row.change(obj(obj(sync["requests"])["paging"]))
			checkFixture(t, s, "QL52")
		})
	}
}

func TestLiveWrongTypesRefuse(t *testing.T) {
	// Walk declaration fields, retaining literal payloads as opaque values. Each
	// row starts from the accepted kit subject and replaces exactly one member.
	for _, name := range []string{"examples/subject-file-05.json", "u16a-mcp", "cases/case-190/subject.json"} {
		s := liveExample(t, name)
		var walk func(File, string)
		walk = func(o File, prefix string) {
			for field, value := range o {
				if field == "body" || field == "literal" || field == "arguments" || field == "invalid_arguments" || field == "value" || field == "remote" || field == "store" {
					continue
				}
				t.Run(name+prefix+"/"+field, func(t *testing.T) {
					old := o[field]
					want := wrongLiveTypeRule(prefix, field, o)
					o[field] = strictjson.Array{File{}}
					defer func() { o[field] = old }()
					_, refusal := Parse(strictjson.Write(s))
					assertRule(t, refusal, want)
				})
				if child := obj(value); child != nil {
					walk(child, prefix+"/"+field)
				}
				for i, element := range arr(value) {
					if child := obj(element); child != nil {
						walk(child, prefix+"/"+field+strings.Repeat("/item", i+1))
					}
				}
			}
		}
		walk(obj(s["live"]), "")
	}
}

func TestLiveComputationRules(t *testing.T) {
	type A = strictjson.Array
	comp := func() File {
		return File{"argv": A{"/bin/echo", "synthetic"}, "budget_seconds": strictjson.Number("30"), "declared_files": A{}, "captures": A{}, "reads": A{}}
	}
	for _, row := range []struct {
		name, rule string
		change     func(File, File)
	}{
		{"seed", "QA4", func(s, c File) {
			s["seed"] = nil
			obj(obj(c["expected"])["computation"])["argv"] = A{"/bin/echo", "{SEED}"}
		}},
		{"duplicateargv", "QA4", func(s, c File) {
			other := comp()
			other["budget_seconds"] = strictjson.Number("31")
			c["precondition"] = File{"computation": other}
		}},
		{"captures", "QL45", func(s, c File) { obj(obj(c["expected"])["computation"])["captures"] = A{"read"} }},
		{"nonfinite", "QS11", func(s, c File) {
			c["expected"] = File{"literal": A{strictjson.Number("1e9999"), strictjson.Number("1e9999"), strictjson.Number("1e9999"), strictjson.Number("1e9999"), strictjson.Number("1e9999"), strictjson.Number("1e9999"), strictjson.Number("1e9999")}}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := liveFixture(t)
			_, c := requestBook(s)
			c["predicate"] = "stdout_json_equals"
			c["expected"] = File{"computation": comp()}
			checkFixture(t, s, "")
			row.change(s, c)
			checkFixture(t, s, row.rule)
		})
	}
	s := liveExample(t, "cases/case-190/subject.json")
	sync := obj(obj(s["live"])["sync"])
	seed := comp()
	delete(seed, "reads")
	sync["seed_records"] = seed
	checkFixture(t, s, "")
	s["seed"] = nil
	seed["argv"] = A{"/bin/echo", "{SEED}"}
	checkFixture(t, s, "QA4")
}

func TestLiveBoundsUseQL20(t *testing.T) {
	type A = strictjson.Array
	for _, row := range []struct {
		name   string
		setup  func(File)
		change func(File)
	}{
		{"originScalar", nil, func(l File) { l["origin"] = "https://" + strings.Repeat("a", 300) }},
		{"credentialScalar", nil, func(l File) { obj(obj(arr(l["credentials"])[0])["form"])["prefix"] = strings.Repeat("a", 33) }},
		{"credentialArray", nil, func(l File) {
			l["response_credentials"] = A{}
			for i := 0; i < 65; i++ {
				l["response_credentials"] = append(arr(l["response_credentials"]), "/part")
			}
		}},
		{"commandScalar", nil, func(l File) {
			obj(arr(l["commands"])[0])["calls"] = File{"min": strictjson.Number("0"), "max": strictjson.Number("65537")}
		}},
		{"commandArray", nil, func(l File) {
			obj(arr(l["commands"])[0])["live_args"] = A{}
			for i := 0; i < 65; i++ {
				c := obj(arr(l["commands"])[0])
				c["live_args"] = append(arr(c["live_args"]), "x")
			}
		}},
		{"volatileScalar", nil, func(l File) {
			obj(obj(arr(l["commands"])[0])["volatile"])["output"] = A{File{"pattern": strings.Repeat("a", 257)}}
		}},
		{"volatileArray", nil, func(l File) {
			v := obj(obj(arr(l["commands"])[0])["volatile"])
			v["output"] = A{}
			for i := 0; i < 65; i++ {
				v["output"] = append(arr(v["output"]), File{"pattern": "a"})
			}
		}},
		{"miscScalar", nil, func(l File) { l["store_max_bytes"] = strictjson.Number("1073741825") }},
		{"miscArray", nil, func(l File) {
			l["config_paths"] = A{}
			for i := 0; i < 65; i++ {
				l["config_paths"] = append(arr(l["config_paths"]), "state")
			}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := liveFixture(t)
			if row.setup != nil {
				row.setup(s)
			}
			checkFixture(t, s, "")
			row.change(obj(s["live"]))
			checkFixture(t, s, "QL20")
		})
	}
}

func TestMalformedLiveSemanticValues(t *testing.T) {
	s := liveFixture(t)
	l := obj(s["live"])
	c := obj(arr(l["credentials"])[0])
	c["env"] = File{"placeholder": "Supply name."}
	c["part_of"] = File{"wrong": "type"}
	bad := map[string]bool{}
	liveSemantic(s, bad)
	if !bad["QL11"] {
		t.Fatal("malformed part_of accepted")
	}
	sequence := File{"paging": File{"kind": "cursor", "part": "/next", "param": File{"wrong": "type"}, "step": nil, "limit": nil, "limit_arg": nil}}
	command := File{"volatile": File{"request": strictjson.Array{File{"query": File{"wrong": "type"}}}}}
	bad = map[string]bool{}
	pagingRules(sequence, nil, command, nil, "QL46", bad)
	if !bad["QL46"] {
		t.Fatal("volatile paging collision accepted")
	}
}

func TestSyncEnumerationRequiresGET(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("../..", kitpath.Current, "examples/invalid/subject-file-QL52-01.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("fixture")
	}
	s := obj(v)
	request := obj(obj(obj(obj(s["live"])["sync"])["enumeration"])["request"])
	obj(s["live"])["modes"] = strictjson.Array{}
	request["method"] = "GET"
	checkFixture(t, s, "")
	request["method"] = "POST"
	checkFixture(t, s, "QL52")
}

func TestLiveRunbookAndMCPBounds(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(File)
	}{
		{"mcpScalar", func(s File) { obj(obj(s["live"])["mcp"])["start_budget_seconds"] = strictjson.Number("61") }},
		{"mcpArray", func(s File) { obj(obj(s["live"])["mcp"])["args"] = make(strictjson.Array, 65) }},
		{"runbookScalar", func(s File) { st, _ := requestBook(s); st["budget_seconds"] = strictjson.Number("3601") }},
		{"runbookArray", func(s File) { requestBook(s); obj(arr(obj(s["live"])["runbooks"])[0])["steps"] = strictjson.Array{} }},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := liveExample(t, "u16a-mcp")
			checkFixture(t, s, "")
			row.change(s)
			if row.name == "mcpArray" {
				m := obj(obj(s["live"])["mcp"])
				a := arr(m["args"])
				for i := range a {
					a[i] = "synthetic"
				}
			}
			want := "QL20"
			if row.name == "runbookScalar" {
				want = "QS6"
			}
			checkFixture(t, s, want)
		})
	}
}

// Each 1e20 occupies 21 canonical digits. Including commas and brackets,
// 2,978 entries occupy 65,517 bytes and 2,979 occupy 65,539 bytes.
func TestLiveLiteralCanonicalBound(t *testing.T) {
	s := liveFixture(t)
	_, c := requestBook(s)
	c["predicate"] = "stdout_json_equals"
	values := make(strictjson.Array, 2978)
	for i := range values {
		values[i] = strictjson.Number("1e20")
	}
	c["expected"] = File{"literal": values}
	checkFixture(t, s, "")
	c["expected"] = File{"literal": append(values, strictjson.Number("1e20"))}
	checkFixture(t, s, "QS11")
}

// These clause assignments come from QL10–QL18 and the section 5 fields
// reused by QL16, independently of the parser's shapes.
func wrongLiveTypeRule(prefix, field string, parent File) string {
	parts := strings.Split(strings.TrimPrefix(prefix, "/"), "/")
	top := field
	if prefix != "" {
		top = parts[0]
	}
	if prefix == "" {
		return map[string]string{"base_url": "QL10", "origin": "QL10", "base_path": "QL10", "credentials": "QL11", "response_credentials": "QL11", "cost_unit": "QL18", "pacing_ms": "QL14", "store_env": "QL18", "store_max_bytes": "QL18", "config_paths": "QL18", "key_file": "QL18", "source_field": "QL18", "env": "QL18", "personal_args": "QL18", "kept_headers": "QL18", "commands": "QL12", "mcp": "QL13", "sync": "QL17", "modes": "QL16", "runbooks": "QL16"}[field]
	}
	switch top {
	case "base_url":
		return "QL10"
	case "credentials", "response_credentials":
		return "QL11"
	case "key_file", "source_field", "env":
		return "QL18"
	case "modes":
		return "QL16"
	case "commands", "mcp":
		if field == "output_budget" {
			return "QL48"
		}
		if field == "tools" && prefix == "/mcp" {
			return "QL12"
		}
		if strings.Contains(prefix, "/output_budget") {
			if field == "budget_part" || strings.Contains(prefix, "/budget_part") {
				return "QL14"
			}
			if field == "signal" || strings.Contains(prefix, "/signal") {
				return "QL52"
			}
			return "QL48"
		}
		if field == "volatile" || field == "end_marker" || strings.Contains(prefix, "/volatile") || strings.Contains(prefix, "/end_marker") {
			return "QL14"
		}
		if top == "mcp" && !strings.Contains(prefix, "/tools/") {
			return "QL13"
		}
		if field == "words" || field == "live_args" || field == "store_only_args" || strings.Contains(prefix, "/words") || strings.Contains(prefix, "/live_args") || strings.Contains(prefix, "/store_only_args") {
			return "QL12"
		}
		return "QL12"
	case "sync":
		if field == "seed_records" || strings.Contains(prefix, "/seed_records") {
			return "QA4"
		}
		if field == "end_marker" || strings.Contains(prefix, "/end_marker") {
			return "QL14"
		}
		if field == "words" || field == "command" || field == "store_only_args" {
			return "QL52"
		}
		return "QL52"
	case "runbooks":
		if field == "captures" {
			if strings.Contains(prefix, "/precondition/") {
				return "QA9"
			}
			return "QL45"
		}
		if field == "computation" || strings.Contains(prefix, "/computation") || field == "precondition" {
			return "QA4"
		}
		if field == "words" {
			return "QS6"
		}
		if field == "path" || field == "exit_codes" && parent["predicate"] == "exit_code" || field == "predicate" && parent["precondition"] != nil || field == "expected" && (parent["predicate"] == "stdout_empty" || parent["precondition"] != nil) {
			return "QA9"
		}
		if field == "compares" || strings.Contains(prefix, "/compares") {
			return "QL39"
		}
		return "QL16"
	}
	return "QL18"
}

func TestPagingParameterMultiplicity(t *testing.T) {
	for _, row := range []struct {
		name, kind string
		count      int
		refuse     bool
	}{
		{"CursorAbsent", "cursor", 0, false},
		{"CursorOnce", "cursor", 1, false},
		{"CursorRepeated", "cursor", 2, true},
		{"CounterAbsent", "counter", 0, true},
		{"CounterOnce", "counter", 1, false},
		{"CounterRepeated", "counter", 2, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			query := strictjson.Array{}
			for range row.count {
				query = append(query, strictjson.Array{"page", "0"})
			}
			g := File{"kind": row.kind, "part": "/next", "param": "page", "step": nil, "limit": nil, "limit_arg": nil}
			if row.kind == "counter" {
				g["part"], g["step"] = nil, strictjson.Number("1")
			}
			sequence := File{"requests": strictjson.Array{File{"query": query}}, "paging": g}
			bad := map[string]bool{}
			pagingRules(sequence, nil, nil, File{"pointer": "/done", "value": true}, "QL46", bad)
			if bad["QL46"] != row.refuse {
				t.Fatalf("refused = %v, want %v", bad["QL46"], row.refuse)
			}
		})
	}
}
