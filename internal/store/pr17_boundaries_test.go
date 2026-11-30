package store

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func boundaryDocument(t *testing.T) object {
	t.Helper()
	data, err := os.ReadFile("../../" + kitpath.Collection10 + "/examples/baseline-01.json")
	if err != nil {
		t.Fatal(err)
	}
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("fixture JSON")
	}
	return obj(v)
}

func boundaryPreimage(d object) object {
	for _, v := range obj(d["preimages"]) {
		return obj(v)
	}
	return nil
}

func TestPR17SchemaBoundaries(t *testing.T) {
	// KTD15, QE2, QE4, QS5: every schema limit has an accepted limit and a refused adjacent value, with Unicode character lengths.
	type row struct {
		name, good, bad, rule string
		set                   func(object, string)
	}
	rows := []row{
		{"VersionMax", strings.Repeat("é", 32), strings.Repeat("é", 33), "QE4", func(d object, v string) { d["rulebook_version"] = v }},
		{"PathMin", "é", "", "QE4", func(d object, v string) { d["subject_file_path"] = v }},
		{"PathMax", strings.Repeat("é", 4096), strings.Repeat("é", 4097), "QE4", func(d object, v string) { d["subject_file_path"] = v }},
	}
	for _, field := range []string{"k", "n"} {
		for _, limit := range []struct{ name, good, bad string }{{"Min", "0", "-1"}, {"Max", "9007199254740991", "9007199254740992"}} {
			rows = append(rows, row{field + limit.name, limit.good, limit.bad, "QE4", func(d object, v string) {
				entries, ok := obj(d["baseline"])["entries"].(array)
				if !ok || len(entries) == 0 {
					t.Fatal("fixture entries")
				}
				obj(entries[0])[field] = strictjson.Number(v)
			}})
		}
	}
	rows = append(rows,
		row{"IndexMin", "0", "-1", "QE2", func(d object, v string) { boundaryPreimage(d)["index"] = strictjson.Number(v) }},
		row{"DeclaredMin", "0", "-1", "QE2", func(d object, v string) {
			p := boundaryPreimage(d)
			p["probe"] = "discovery"
			p["parameters"] = object{"declared_count": strictjson.Number(v), "commands": array{}}
		}},
		row{"ExitMin", "0", "-1", "QE2", func(d object, v string) {
			p := boundaryPreimage(d)
			p["probe"] = "bare"
			p["parameters"] = object{"exit_codes": array{strictjson.Number(v)}}
		}},
		row{"ExitMax", "255", "256", "QE2", func(d object, v string) {
			p := boundaryPreimage(d)
			p["probe"] = "bare"
			p["parameters"] = object{"exit_codes": array{strictjson.Number(v)}}
		}},
		row{"BoundMin", "1", "0", "QE2", func(d object, v string) {
			p := boundaryPreimage(d)
			p["probe"] = "byte_bound"
			p["words"] = array{}
			p["parameters"] = object{"bound": strictjson.Number(v)}
		}},
		row{"CommandBudgetMin", "1", "0", "QE2", func(d object, v string) {
			p := boundaryPreimage(d)
			p["probe"] = "planted_secret"
			p["parameters"] = object{"path": "credential", "kind": "credential", "text_sha256": strings.Repeat("0", 64), "commands": array{object{"words": array{}, "offline_args": array{}, "env": object{}, "budget_seconds": strictjson.Number(v)}}}
		}},
	)
	computation := func(v string) object {
		return object{"argv": array{}, "captures": array{}, "files": object{}, "budget_seconds": strictjson.Number(v)}
	}
	rows = append(rows,
		row{"ExpectedBudgetMin", "1", "0", "QE2", func(d object, v string) {
			boundaryPreimage(d)["expected"] = object{"computation": computation(v), "precondition": nil}
		}},
		row{"SourceBudgetMin", "1", "0", "QE2", func(d object, v string) {
			boundaryPreimage(d)["expected"] = object{"literal": nil, "precondition": object{"computation": computation(v)}}
		}},
		row{"CapturesMax", "0", "1", "QE2", func(d object, v string) {
			c := computation("1")
			if v == "1" {
				c["captures"] = array{"capture"}
			}
			boundaryPreimage(d)["expected"] = object{"literal": nil, "precondition": object{"computation": c}}
		}},
	)
	for _, field := range []string{"seed", "store", "declared_count", "secret"} {
		for _, limit := range []struct{ name, good, bad string }{{"Min", "é", ""}, {"Max", strings.Repeat("é", 4096), strings.Repeat("é", 4097)}} {
			rows = append(rows, row{field + limit.name, limit.good, limit.bad, "QS5", func(d object, v string) {
				p := boundaryPreimage(d)
				h := object{"placeholder": v}
				switch field {
				case "seed", "store":
					p[field] = h
				case "declared_count":
					p["probe"] = "discovery"
					p["parameters"] = object{"declared_count": h, "commands": array{}}
				case "secret":
					p["probe"] = "planted_secret"
					p["parameters"] = object{"secret": h}
				}
			}})
		}
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			d := boundaryDocument(t)
			r.set(d, r.good)
			if _, rule := ParseBaseline(strictjson.Write(d)); rule != "" {
				t.Fatalf("limit refused: %s", rule)
			}
			r.set(d, r.bad)
			if _, rule := ParseBaseline(strictjson.Write(d)); rule != r.rule {
				t.Fatalf("adjacent: got %q want %q", rule, r.rule)
			}
		})
	}
}
