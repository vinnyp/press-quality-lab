package store

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSealedExamples(t *testing.T) {
	// KTD15, QE2, QS5: the sealed examples are independent reader oracles.
	root := "../../" + kitpath.Current + "/examples"
	for _, name := range []string{"baseline-01.json", "baseline-02.json", "baseline-03.json", "baseline-04.json", "baseline-05.json", "baseline-06.json", "baseline-07.json", "baseline-09.json"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, rule := ParseBaseline(data); rule != "" {
			t.Fatalf("%s: %s", name, rule)
		}
	}
	for _, name := range []string{"baseline-QR5-01.json", "baseline-QE2-01.json", "baseline-QS5-01.json", "baseline-QS5-02.json", "baseline-QS5-03.json", "baseline-QS5-04.json", "baseline-QS5-05.json", "baseline-QS5-06.json"} {
		data, err := os.ReadFile(filepath.Join(root, "invalid", name))
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Split(name, "-")[1]
		if want == "QR5" {
			want = "QE4"
		}
		if _, rule := ParseBaseline(data); rule != want {
			t.Fatalf("%s: got %q want %s", name, rule, want)
		}
	}
}

func TestBaselineIntegerSpelling(t *testing.T) {
	// QE4, X12: entry counts use the judge contract's spelling, including accepted negative zero.
	data, err := os.ReadFile("../../" + kitpath.Collection10 + "/examples/baseline-01.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		number string
		valid  bool
	}{
		{"-0", true}, {"0", true}, {"9007199254740991", true}, {"-1", false}, {"9007199254740992", false}, {"1.0", false}, {"1e0", false},
	} {
		doc, rule := ParseBaseline(data)
		if rule != "" {
			t.Fatal("positive control", rule)
		}
		entries, ok := obj(doc["baseline"])["entries"].(array)
		if !ok {
			t.Fatal("fixture entries")
		}
		obj(entries[0])["k"] = strictjson.Number(row.number)
		_, rule = ParseBaseline(strictjson.Write(doc))
		if row.valid {
			if rule != "" {
				t.Fatal(row.number, rule)
			}
		} else if rule != "QE4" {
			t.Fatal(row.number, rule)
		}
	}
}

func TestBaselineStandingRefusals(t *testing.T) {
	// QR5: schema and key equality checks each have a held twin.
	data, err := os.ReadFile("../../" + kitpath.Current + "/examples/baseline-06.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"NamedEmpty", "FlaggedPromotions", "Extra", "VersionLong", "SwappedKey"} {
		t.Run(name, func(t *testing.T) {
			doc, rule := ParseBaseline(data)
			if rule != "" {
				t.Fatal("positive control", rule)
			}
			standings := obj(doc["standings"])
			var id string
			var entry object
			for key, value := range standings {
				if obj(value) != nil {
					id, entry = key, obj(value)
					break
				}
			}
			if entry == nil {
				t.Fatal("fixture needs measured entry")
			}
			switch name {
			case "NamedEmpty":
				entry["standing"], entry["promotions"] = "named", array{}
			case "FlaggedPromotions":
				entry["standing"] = "flagged"
				entry["promotions"] = array{object{"evidence_sha256": strings.Repeat("a", 64), "tested_commit": strings.Repeat("b", 40), "build": "TEST", "arch": "arm64"}}
			case "Extra":
				entry["extra"] = nil
			case "VersionLong":
				entry["os_version"] = strings.Repeat("a", 33)
			case "SwappedKey":
				delete(standings, id)
				standings[strings.Repeat("f", 64)] = entry
			}
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "QE4" {
				t.Fatal(name, rule)
			}
		})
	}
}

func TestBaselineVersionPairs(t *testing.T) {
	data, err := os.ReadFile("../../" + kitpath.Current + "/examples/baseline-01.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"1.2", "1.3"} {
		t.Run(strings.ReplaceAll(version, ".", "_"), func(t *testing.T) {
			doc, rule := ParseBaseline(data)
			if rule != "" {
				t.Fatal("positive control", rule)
			}
			doc["baseline_version"], doc["spec_version"] = version, version
			if _, rule = ParseBaseline(strictjson.Write(doc)); rule != "" {
				t.Fatal("equal versions", rule)
			}
			other := "1.2"
			if version == other {
				other = "1.3"
			}
			doc["spec_version"] = other
			if _, rule = ParseBaseline(strictjson.Write(doc)); rule != "QE4" {
				t.Fatalf("mismatched versions: got %q want QE4", rule)
			}
		})
	}
}
