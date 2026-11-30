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
	root := "../../" + kitpath.Collection10 + "/examples"
	for _, name := range []string{"baseline-01.json", "baseline-02.json", "baseline-03.json", "baseline-04.json", "baseline-05.json"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, rule := ParseBaseline(data); rule != "" {
			t.Fatalf("%s: %s", name, rule)
		}
	}
	for _, name := range []string{"baseline-QE2-01.json", "baseline-QS5-01.json", "baseline-QS5-02.json", "baseline-QS5-03.json", "baseline-QS5-04.json", "baseline-QS5-05.json", "baseline-QS5-06.json"} {
		data, err := os.ReadFile(filepath.Join(root, "invalid", name))
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Split(name, "-")[1]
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
