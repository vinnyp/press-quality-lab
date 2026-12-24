package store

import (
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QE1, QR5: assertions below cover the rules named in the proof ledger.
func TestBaselineFormatVersions(t *testing.T) {
	data, err := os.ReadFile("../../docs/specs/conformance-collection-1.3/examples/baseline-06.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"1.2", "1.3", "1.4"} {
		doc, rule := ParseBaseline(data)
		if rule != "" {
			t.Fatal(rule)
		}
		doc["baseline_version"], doc["spec_version"] = version, version
		if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "" {
			t.Errorf("%s: %s", version, rule)
		}
	}
}

func TestBaselineNewPreimages(t *testing.T) {
	data, err := os.ReadFile("../../docs/specs/conformance-collection-1.3/examples/baseline-06.json")
	if err != nil {
		t.Fatal(err)
	}
	rows := object{"location": object{"format": "json", "pointer": "/items"}, "may_be_empty": true}
	codes := array{strictjson.Number("0")}
	for _, row := range []struct {
		probe      string
		parameters object
	}{
		{"unknown_flag", object{"flag": "--pql-no-such-flag-7b3e", "exit_codes": nil}},
		{"flag_named", object{"flag": "--pql-no-such-flag-7b3e", "exit_codes": codes}},
		{"long_argument", object{"length": strictjson.Number("4096"), "exit_codes": nil}},
		{"refusal", object{"args": array{}, "confirm": object{"args": array{"--yes"}, "position": "end"}, "text": "refused deletion", "env": object{}, "read_back": object{"words": array{"list"}, "args": array{}, "budget_seconds": strictjson.Number("1"), "exit_codes": codes}, "exit_codes": nil}},
		{"store_unchanged", object{"rows": rows}}, {"exit_codes", object{"rows": rows, "exit_codes": codes}}, {"byte_bound", object{"rows": rows, "bound": strictjson.Number("1")}},
	} {
		t.Run(row.probe, func(t *testing.T) {
			doc, rule := ParseBaseline(data)
			if rule != "" {
				t.Fatal(rule)
			}
			var pre object
			for _, v := range obj(doc["preimages"]) {
				pre = obj(v)
				break
			}
			if pre == nil {
				t.Fatal("no preimage")
			}
			doc["baseline_version"], doc["spec_version"] = "1.4", "1.4"
			pre["probe"], pre["words"], pre["parameters"] = row.probe, array{"list"}, row.parameters
			doc["preimages"] = object{strings.Repeat("a", 64): pre}
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "" {
				t.Fatal(rule)
			}
			row.parameters["extra"] = true
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "QE2" {
				t.Fatalf("extra parameter: %s", rule)
			}
		})
	}
}

func TestBaselineLivePreimages(t *testing.T) {
	data, err := os.ReadFile("../../docs/specs/conformance-collection-1.4/examples/baseline-10.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ family, probe string }{{"mcp", "hints"}, {"exclusion", "gap"}} {
		t.Run(row.probe, func(t *testing.T) {
			doc, rule := ParseBaseline(data)
			if rule != "" {
				t.Fatal("control", rule)
			}
			doc["baseline_version"], doc["spec_version"] = "1.4", "1.4"
			for _, v := range obj(doc["live_preimages"]) {
				pre := obj(v)
				if pre["scheme"] == "pql-check-id-live-1" {
					pre["family"], pre["probe"], pre["invocation"], pre["budget_seconds"], pre["env"] = row.family, row.probe, nil, nil, object{}
				}
			}
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "" {
				t.Fatal(rule)
			}
		})
	}
}

func TestBaselineLaneCurrent(t *testing.T) {
	for _, lane := range []string{"offline", "live", "replay/" + strings.Repeat("a", 64)} {
		if got := BaselineLane(object{"baseline_version": "1.4", "lane": lane}); got != lane {
			t.Fatalf("got %s want %s", got, lane)
		}
	}
}

func TestBaselineNewParameterGuards(t *testing.T) {
	data, err := os.ReadFile("../../docs/specs/conformance-collection-1.3/examples/baseline-06.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, probe string
		parameters  object
		edit        func(object)
	}{
		{"flag", "unknown_flag", object{"flag": "--pql-no-such-flag-7b3e", "exit_codes": nil}, func(p object) { p["flag"] = "--other" }},
		{"length", "long_argument", object{"length": strictjson.Number("4096"), "exit_codes": nil}, func(p object) { p["length"] = strictjson.Number("4095") }},
		{"rows_boolean", "store_unchanged", object{"rows": object{"location": object{"format": "ndjson", "pointer": ""}, "may_be_empty": false}}, func(p object) { obj(p["rows"])["may_be_empty"] = "false" }},
		{"rows_pointer", "store_unchanged", object{"rows": object{"location": object{"format": "json", "pointer": "/items"}, "may_be_empty": true}}, func(p object) { obj(obj(p["rows"])["location"])["pointer"] = "/~2" }},
		{"refusal_confirm", "refusal", object{"args": array{}, "confirm": object{"args": array{"--yes"}, "position": "after_words"}, "text": "refused deletion", "env": object{}, "read_back": nil, "exit_codes": nil}, func(p object) { obj(p["confirm"])["args"] = array{} }},
		{"refusal_env", "refusal", object{"args": array{}, "confirm": object{"args": array{"--yes"}, "position": "end"}, "text": "refused deletion", "env": object{}, "read_back": nil, "exit_codes": nil}, func(p object) {
			e := obj(p["env"])
			for i := 0; i < 65; i++ {
				e[strings.Repeat("a", i+1)] = strings.Repeat("b", 64)
			}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			doc, rule := ParseBaseline(data)
			if rule != "" {
				t.Fatal(rule)
			}
			var pre object
			for _, v := range obj(doc["preimages"]) {
				pre = obj(v)
				break
			}
			if pre == nil {
				t.Fatal("no preimage")
			}
			doc["baseline_version"], doc["spec_version"] = "1.4", "1.4"
			pre["probe"], pre["words"], pre["parameters"] = row.probe, array{"list"}, row.parameters
			doc["preimages"] = object{strings.Repeat("a", 64): pre}
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "" {
				t.Fatal("control", rule)
			}
			row.edit(row.parameters)
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "QE2" {
				t.Fatal("invalid parameters", rule)
			}
		})
	}
}
