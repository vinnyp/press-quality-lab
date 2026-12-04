package subject

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestLiveKitSubjects(t *testing.T) {
	root := filepath.Join("../..", kitpath.Active)
	patterns := []string{"examples/subject-file*.json", "examples/invalid/subject-file-*.json", "cases/case-*/subject.json"}
	for _, pattern := range patterns {
		paths, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil || len(paths) == 0 {
			t.Fatalf("%s: %v", pattern, err)
		}
		for _, path := range paths {
			t.Run(strings.TrimPrefix(path, root+"/"), func(t *testing.T) {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
				if strings.HasPrefix(pattern, "cases/") && (!ok || obj(v)["subject_file_version"] != "1.1") {
					return
				}
				want := ""
				known := map[string]string{"subject-file-05.json": "QA9", "subject-file-06.json": "QA4", "subject-file-07.json": "QA9", "subject-file-08.json": "QA9", "subject-file-09.json": "QA9", "subject-file-10.json": "QA9", "subject-file-11.json": "QA9", "subject-file-12.json": "QA9", "subject-file-13.json": "QA9", "subject-file-14.json": "QA4"}
				if !strings.Contains(path, "/invalid/") && !strings.HasPrefix(pattern, "cases/") {
					want = known[filepath.Base(path)]
				}
				if strings.HasPrefix(pattern, "cases/") {
					// Inventory expectations include parse refusals and the six corpus files
					// that retain contradictory QA9 declarations (see U8's handoff).
					cases := map[string]string{"case-570": "QL20", "case-571": "QL18", "case-572": "QL18", "case-573": "QL18", "case-574": "QL46", "case-442": "QA9", "case-443": "QA9", "case-645": "QA9", "case-646": "QA9", "case-647": "QA9", "case-648": "QA9"}
					want = cases[filepath.Base(filepath.Dir(path))]
				}

				if strings.Contains(path, "/invalid/") {
					want = strings.Split(filepath.Base(path), "-")[2]
					// These examples also break the already enforced offline QA9/QA4 rules.
					if strings.HasPrefix(want, "QL") {
						want = "QA9"
						if !strings.Contains(filepath.Base(path), "QL9-") && !strings.Contains(filepath.Base(path), "QL10-") && filepath.Base(path) != "subject-file-QL12-01.json" && filepath.Base(path) != "subject-file-QL18-01.json" {
							want = "QA4"
						}
					}
				}
				_, refusal := Parse(data)
				assertRule(t, refusal, want)
			})
		}
	}
}
func liveFixture(t *testing.T) File {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../..", kitpath.Active, "cases/case-190/subject.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, e := Parse(data)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func TestLiveCreate(t *testing.T) {
	s := Create("bin/synthetic")
	checkFixture(t, s, "")
	if s["subject_file_version"] != "1.1" {
		t.Fatal(s["subject_file_version"])
	}
	live := obj(s["live"])
	for _, field := range []string{"base_url", "origin", "base_path", "cost_unit", "store_max_bytes", "config_paths", "key_file", "source_field", "personal_args", "mcp", "sync"} {
		if !placeholder(live[field]) {
			t.Fatalf("%s not a placeholder", field)
		}
	}
	for _, field := range []string{"credentials", "response_credentials", "kept_headers", "modes", "runbooks", "commands"} {
		a, ok := live[field].(strictjson.Array)
		if !ok || len(a) != 0 {
			t.Fatalf("%s not empty array", field)
		}
	}
	if len(live) != 20 || live["pacing_ms"] != nil || live["store_env"] != nil {
		t.Fatal(live)
	}
	env, ok := live["env"].(strictjson.Object)
	if !ok || len(env) != 0 {
		t.Fatal(live["env"])
	}
}

func TestLiveRefusals(t *testing.T) {
	type O = strictjson.Object
	type A = strictjson.Array
	n := func(s string) any { return strictjson.Number(s) }
	rows := []struct {
		name, rule string
		change     func(File)
	}{
		{"origin", "QL10", func(s File) { obj(s["live"])["origin"] = "http://remote.example" }},
		{"ipv4", "QL10", func(s File) { obj(s["live"])["origin"] = "https://127.00.0.1" }},
		{"base_path", "QL10", func(s File) { obj(s["live"])["base_path"] = "/v1/../other" }},
		{"env_collision", "QL11", func(s File) {
			l := obj(s["live"])
			c := obj(arr(l["credentials"])[0])
			obj(l["env"])[text(c["env"])] = "synthetic"
		}},
		{"reserved", "QL18", func(s File) { obj(obj(s["live"])["env"])["https_proxy"] = "synthetic" }},
		{"credential_form", "QL11", func(s File) { obj(arr(obj(s["live"])["credentials"])[0])["form"] = nil }},
		{"credential_repeat", "QL11", func(s File) {
			l := obj(s["live"])
			l["credentials"] = append(arr(l["credentials"]), arr(l["credentials"])[0])
		}},
		{"part_of", "QL11", func(s File) { obj(arr(obj(s["live"])["credentials"])[0])["part_of"] = "NO_SUCH_PART" }},
		{"form_length", "QL11", func(s File) { obj(obj(arr(obj(s["live"])["credentials"])[0])["form"])["length"] = n("1") }},
		{"command_unknown", "QL12", func(s File) { obj(arr(obj(s["live"])["commands"])[0])["words"] = A{"undeclared"} }},
		{"command_repeat", "QL12", func(s File) { l := obj(s["live"]); l["commands"] = append(arr(l["commands"]), arr(l["commands"])[0]) }},
		{"calls_range", "QL12", func(s File) { obj(arr(obj(s["live"])["commands"])[0])["calls"] = O{"min": n("4"), "max": n("3")} }},
		{"calls_bound", "QL20", func(s File) { obj(arr(obj(s["live"])["commands"])[0])["calls"] = O{"min": n("0"), "max": n("65537")} }},
		{"remote_safe", "QL12", func(s File) { obj(arr(obj(s["live"])["commands"])[0])["remote_safe"] = true }},
		{"per_grade", "QL12", func(s File) { obj(arr(obj(s["live"])["commands"])[0])["per_grade_arg"] = O{"flag": "--grade"} }},
		{"personal_token", "QL18", func(s File) {
			l := obj(s["live"])
			l["personal_args"] = A{"--mine"}
			obj(arr(l["commands"])[0])["live_args"] = A{"--mine"}
		}},
		{"personal_equals", "QL18", func(s File) {
			l := obj(s["live"])
			l["personal_args"] = A{"--mine"}
			obj(arr(l["commands"])[0])["live_args"] = A{"--mine=x"}
		}},
		{"kept_header", "QL18", func(s File) { obj(s["live"])["kept_headers"] = A{"x-session-id"} }},
		{"kept_standard", "QL18", func(s File) { obj(s["live"])["kept_headers"] = A{"content-type"} }},
		{"config_path", "QL18", func(s File) { obj(s["live"])["config_paths"] = A{"a/../b"} }},
		{"key_store", "QL47", func(s File) { s["store"] = "state"; obj(s["live"])["key_file"] = O{"path": "state", "form": "plain"} }},
		{"key_side", "QL47", func(s File) {
			s["store"] = "state"
			obj(s["live"])["key_file"] = O{"path": "state-wal", "form": "plain"}
		}},
		{"key_bookkeeping", "QL47", func(s File) {
			s["bookkeeping"] = A{"state"}
			obj(s["live"])["key_file"] = O{"path": "state/value", "form": "plain"}
		}},
		{"modes_unknown", "QL16", func(s File) { obj(s["live"])["modes"] = A{O{"runbook": "unknown", "modes": A{"live"}}} }},
		{"volatile_pattern", "QL14", func(s File) {
			c := obj(arr(obj(s["live"])["commands"])[0])
			obj(c["volatile"])["output"] = A{O{"pattern": "["}}
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			s := liveFixture(t)
			checkFixture(t, s, "")
			row.change(s)
			checkFixture(t, s, row.rule)
		})
	}
}
func TestLivePersonalTools(t *testing.T) {
	s := liveFixture(t)
	l := obj(s["live"])
	// Reuse a complete tool declaration from the specification, with only the
	// argument payload changed. The expected refusal is independent of its shape.
	data, err := os.ReadFile(filepath.Join("../..", kitpath.Active, "examples/subject-file-06.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("example")
	}
	l["mcp"] = obj(obj(v)["live"])["mcp"]
	l["personal_args"] = strictjson.Array{"--mine"}
	checkFixture(t, s, "")
	tool := obj(arr(obj(l["mcp"])["tools"])[0])
	tool["arguments"] = strictjson.Object{"nested": strictjson.Array{strictjson.Object{"mine": "x"}}}
	checkFixture(t, s, "QL18")
}
func TestLiveRequestExpected(t *testing.T) {
	for _, predicate := range []string{"request_equals", "request_sequence"} {
		t.Run(predicate, func(t *testing.T) {
			s := liveFixture(t)
			l := obj(s["live"])
			r := strictjson.Object{"method": "GET", "path": "widgets/a", "query": strictjson.Array{}, "body": nil}
			var expected any = r
			if predicate == "request_equals" {
				r["position"] = strictjson.Number("1")
			} else {
				expected = strictjson.Object{"requests": strictjson.Array{r}, "paging": nil}
			}
			check := strictjson.Object{"dimension": "flag-conformance", "predicate": predicate, "path": nil, "expected": strictjson.Object{"literal": expected}, "precondition": nil, "exit_codes": nil, "expects_truncation": false, "compares": nil}
			l["runbooks"] = strictjson.Array{strictjson.Object{"name": "requests", "modes": strictjson.Array{"live"}, "steps": strictjson.Array{strictjson.Object{"name": "read", "call": strictjson.Object{"words": strictjson.Array{"get", "a"}}, "budget_seconds": strictjson.Number("30"), "checks": strictjson.Array{check}}}}}
			checkFixture(t, s, "")
			r["path"] = "/widgets/a"
			checkFixture(t, s, "QL46")
		})
	}
}
