package store

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"strings"
	"testing"
)

// QE1, QE2: current preimages accept only the declared additions.
func TestBaseline15Parameters(t *testing.T) {
	data, err := os.ReadFile("../../" + kitpath.Collection13Dir + "/examples/baseline-06.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, probe string
		params      object
	}{
		{"stdin_bound", "byte_bound", object{"bound": strictjson.Number("1"), "stdin": strings.Repeat("a", 64)}},
		{"stdin_store", "store_unchanged", object{"stdin": strings.Repeat("a", 64)}},
		{"rows_single", "byte_bound", object{"bound": strictjson.Number("1"), "rows": object{"location": object{"format": "json", "pointer": "", "single_record": true}, "may_be_empty": true}}},
		{"preview", "refusal", object{"args": array{}, "confirm": object{"args": array{"--yes"}, "position": "end"}, "preview": "would delete rows", "env": object{}, "read_back": nil, "exit_codes": nil}},
		{"stdin_secret", "planted_secret", object{"path": "token", "kind": "credential", "text_sha256": strings.Repeat("a", 64), "commands": array{object{"words": array{"list"}, "offline_args": array{}, "env": object{}, "budget_seconds": strictjson.Number("1"), "stdin": strings.Repeat("b", 64)}}}},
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
			pre["probe"], pre["words"], pre["parameters"] = row.probe, array{"list"}, row.params
			if row.probe == "planted_secret" {
				pre["words"] = nil
			}
			doc["baseline_version"], doc["spec_version"] = "1.5", "1.5"
			doc["preimages"] = object{strings.Repeat("a", 64): pre}
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "" {
				t.Fatal("current", rule)
			}
			doc["baseline_version"], doc["spec_version"] = "1.4", "1.4"
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "QE2" {
				t.Fatal("older accepted new parameter", rule)
			}
			doc["baseline_version"], doc["spec_version"] = "1.5", "1.5"
			row.params["extra"] = true
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "QE2" {
				t.Fatal("unknown parameter", rule)
			}
		})
	}
}
func TestBaseline15Lane(t *testing.T) {
	for _, lane := range []string{"offline", "live", "replay/" + strings.Repeat("a", 64)} {
		if got := BaselineLane(object{"baseline_version": "1.5", "lane": lane}); got != lane {
			t.Fatal(got, lane)
		}
	}
}
