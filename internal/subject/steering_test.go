package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSteeringExamples(t *testing.T) {
	root := "../../" + kitpath.Steering + "/examples"
	data, err := os.ReadFile(filepath.Join(root, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	index, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("index")
	}
	for path, entry := range obj(index) {
		e := obj(entry)
		kind := text(e["schema"])
		switch kind {
		case "subject-steering", "subject-prompt", "credential", "live-safe":
		default:
			continue
		}
		t.Run(strings.NewReplacer("-", "_", "/", "_", ".", "_").Replace(path), func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				t.Fatal(err)
			}
			value, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("example JSON")
			}
			problems := steeringProblems(kind, value, obj(e["context"]))
			reason := obj(e["reason"])
			if len(reason) == 0 {
				if len(problems) != 0 {
					t.Fatalf("valid example: %v", problems)
				}
				return
			}
			for _, p := range problems {
				if strictjson.EqualJSON(p, reason) {
					return
				}
			}
			t.Fatalf("missing stated reason %v; got %v", reason, problems)
		})
	}
}

func TestSteeringSubjectVersions(t *testing.T) {
	data, err := os.ReadFile("../../" + kitpath.Current + "/examples/subject-file-80.json")
	if err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		name, rule string
		change     func(File)
	}{
		{"valid", "", func(File) {}},
		{"older_version", "QS1", func(s File) { s["subject_file_version"] = "1.1" }},
		{"estimate_above_ceiling", "QS2", func(s File) { obj(s["steering"])["estimate"] = "101" }},
		{"without_steering", "", func(s File) { delete(s, "steering") }},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			s, failure := Parse(data)
			if failure != nil {
				t.Fatal(failure)
			}
			row.change(s)
			checkFixture(t, s, row.rule)
		})
	}
}

func TestSteeringSubjectRuleOrder(t *testing.T) {
	data, err := os.ReadFile("../../" + kitpath.Current + "/examples/subject-file-80.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, rule string
		change     func(File)
	}{
		{"offline_rule_first", "QS4", func(s File) { obj(s["facts"])["read_only"] = "invalid" }},
		{"live_rule_first", "QL12", func(s File) { obj(arr(obj(s["live"])["commands"])[0])["words"] = strictjson.Array{"undeclared"} }},
	} {
		t.Run(row.name, func(t *testing.T) {
			s, failure := Parse(data)
			if failure != nil {
				t.Fatal(failure)
			}
			obj(s["steering"])["estimate"] = "101"
			checkFixture(t, s, "QS2")
			row.change(s)
			checkFixture(t, s, row.rule)
		})
	}
}
