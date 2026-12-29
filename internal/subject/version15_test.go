package subject

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func version15Fixture(t *testing.T) File {
	t.Helper()
	s := version14Fixture(t)
	s["subject_file_version"] = "1.5"
	return s
}

// QS1, QS5, QS6, QS15, QS16, QL9: new declarations have no placeholder
// positions, preserve character bounds, and remain unavailable in older files.
func TestVersion15Declarations(t *testing.T) {
	// QE1

	documents := strictjson.Array{}
	check := func(t *testing.T, s File, rule string, schema bool) {
		t.Helper()
		checkFixture(t, s, rule)
		if schema {
			document, ok := strictjson.Read(strictjson.Write(s), strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("snapshot failed")
			}
			documents = append(documents, File{"document": document, "valid": rule == ""})
		}
	}
	paths := func(n int) strictjson.Array {
		a := strictjson.Array{}
		for i := 0; i < n; i++ {
			a = append(a, fmt.Sprintf("config/%d", i))
		}
		return a
	}
	rows := []struct {
		name, rule string
		change     func(File)
		schema     bool
	}{
		{"no_live", "", func(s File) { delete(s, "live") }, true},
		{"empty_paths", "", func(s File) { s["config_paths"] = paths(0) }, true},
		{"paths64", "", func(s File) { s["config_paths"] = paths(64) }, true},
		{"paths65", "QS16", func(s File) { s["config_paths"] = paths(65) }, true},
		{"duplicate", "QS16", func(s File) { s["config_paths"] = strictjson.Array{"config/a", "config/a"} }, true},
		{"absolute", "QS16", func(s File) { s["config_paths"] = strictjson.Array{"/config"} }, true},
		{"parent", "QS16", func(s File) { s["config_paths"] = strictjson.Array{"config/../a"} }, false},
		{"dot", "QS16", func(s File) { s["config_paths"] = strictjson.Array{"./config"} }, false},
		{"empty_component", "QS16", func(s File) { s["config_paths"] = strictjson.Array{"config//a"} }, false},
		{"empty_comment", "", func(s File) { s["comment"] = "" }, true},
		{"comment8192", "", func(s File) { s["comment"] = strings.Repeat("界", 8192) }, true},
		{"comment8193", "QS16", func(s File) { s["comment"] = strings.Repeat("界", 8193) }, true},
		{"takes_true", "", func(s File) { v13Read(s)["takes_arguments"] = true }, true},
		{"takes_false", "QS15", func(s File) { v13Read(s)["takes_arguments"] = false }, true},
		{"remote_true", "", func(s File) { v13Read(s)["changes_remote"] = true }, true},
		{"remote_false", "", func(s File) { v13Read(s)["changes_remote"] = false }, true},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			s := version15Fixture(t)
			check(t, s, "", true)
			row.change(s)
			check(t, s, row.rule, row.schema)
		})
	}
	for _, field := range []string{"config_paths", "comment", "changes_remote", "takes_arguments"} {
		set := func(s File, value any) {
			if field == "config_paths" || field == "comment" {
				s[field] = value
			} else {
				v13Read(s)[field] = value
			}
		}
		value := any(true)
		if field == "config_paths" {
			value = strictjson.Array{"config/a"}
		}
		if field == "comment" {
			value = "Author note"
		}
		t.Run(field+"_placeholder", func(t *testing.T) {
			s := version15Fixture(t)
			set(s, value)
			check(t, s, "", true)
			set(s, File{"placeholder": "Supply the declaration."})
			check(t, s, "QS5", true)
		})
		for _, version := range []string{"1.0", "1.1", "1.2", "1.3", "1.4"} {
			t.Run(field+"_old_"+strings.ReplaceAll(version, ".", "_"), func(t *testing.T) {
				s := version15Fixture(t)
				s["subject_file_version"] = version
				if version == "1.0" {
					delete(s, "live")
				}
				check(t, s, "", true)
				set(s, value)
				check(t, s, "QS1", true)
			})
		}
	}
	validateVersion15Schema(t, documents)
}

func validateVersion15Schema(t *testing.T, documents strictjson.Array) {
	t.Helper()
	command := []string{"python3", "-I", "-B"}
	if exec.Command(command[0], append(command[1:], "-c", "import jsonschema")...).Run() != nil {
		command = []string{"uv", "run", "--offline", "--with", "jsonschema==4.23.0", "python", "-I", "-B"}
		if out, err := exec.Command(command[0], append(command[1:], "-c", "import jsonschema")...).CombinedOutput(); err != nil {
			if os.Getenv("PQL_REQUIRE_RECORDING_SCHEMA") == "1" {
				t.Fatalf("schema validator unavailable: %v %s", err, out)
			}
			t.Skip("schema agreement skipped: no Python with jsonschema; check.sh requires it")
		}
	}
	const program = `import json, sys
from jsonschema import Draft202012Validator
with open('../../docs/specs/conformance/schema/subject-file.schema.json') as f:
    validator = Draft202012Validator(json.load(f))
for i, row in enumerate(json.load(sys.stdin)):
    errors = list(validator.iter_errors(row['document']))
    assert (not errors) == row['valid'], (i, [e.message for e in errors])
`
	cmd := exec.Command(command[0], append(command[1:], "-c", program)...)
	cmd.Stdin = bytes.NewReader(strictjson.Write(documents))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("schema agreement: %v %s", err, out)
	}
}

// QS14: only an explicit local statement paired with a live writer rejects.
// QL6 QL9: contradictory offline/live declarations reject a 1.5 file in the shared parser.
func TestVersion15LivePairs(t *testing.T) {
	for _, offline := range []any{nil, false, true} {
		for _, live := range []any{"none", "writes", File{"placeholder": "State the remote effect."}} {
			name := fmt.Sprintf("%v_%v", offline, live)
			if obj(live) != nil {
				name = fmt.Sprintf("%v_placeholder", offline)
			}
			name = strings.ReplaceAll(name, "<nil>", "absent")
			t.Run(name, func(t *testing.T) {
				s := version15Fixture(t)
				entry := v13Entry()

				obj(s["live"])["commands"] = strictjson.Array{entry}
				checkFixture(t, s, "")
				entry["remote_effect"] = live
				if live == "writes" {
					entry["remote_safe"] = false
				}
				if offline != nil {
					v13Read(s)["changes_remote"] = offline
				}
				rule := ""
				if offline == false && live == "writes" {
					rule = "QS14"
				}
				checkFixture(t, s, rule)
			})
		}
	}
}

// QS7: concatenate settings in file order and use the longest declared prefix.
// Include the bare binary even when implicit, and preserve older file behaviour.
func TestVersion15OfflineCommandSwitch(t *testing.T) {
	for _, row := range []struct {
		name                           string
		bare, declared, split, reverse bool
		rule                           string
	}{
		{name: "subcommand", declared: true, rule: "QS7"},
		{name: "argument"},
		{name: "bare_declared", bare: true, declared: true, rule: "QS7"},
		{name: "bare_implicit", bare: true, rule: "QS7"},
		{name: "split", declared: true, split: true, rule: "QS7"},
		{name: "reverse", declared: true, split: true, reverse: true},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := version15Fixture(t)
			live := s["live"]
			delete(s, "live")
			words := strictjson.Array{"records"}
			if row.bare {
				words = strictjson.Array{}
			}
			c := v13Read(s)
			c["words"] = words
			s["commands"] = strictjson.Array{c}
			longer := append(append(strictjson.Array{}, words...), "purge")
			if row.split {
				longer = append(longer, "all")
			}
			if row.declared || row.bare {
				other := File{}
				for k, v := range c {
					other[k] = v
				}
				other["words"] = longer
				s["commands"] = append(arr(s["commands"]), other)
			}
			if row.bare && !row.declared {
				s["commands"] = arr(s["commands"])[1:]
			}
			checkFixture(t, s, "")
			setting := func(args strictjson.Array) File {
				return File{"applies_to": strictjson.Array{words, words}, "args": args, "env": File{}}
			}
			s["offline"] = strictjson.Array{setting(strictjson.Array{"purge"})}
			if row.split {
				extra := setting(strictjson.Array{"all"})
				if row.reverse {
					s["offline"] = append(strictjson.Array{extra}, arr(s["offline"])...)
				} else {
					s["offline"] = append(arr(s["offline"]), extra)
				}
			}
			checkFixture(t, s, row.rule)
			s["subject_file_version"] = "1.4"
			s["live"] = live
			checkFixture(t, s, "")
		})
	}
}

// QS7: resolve settings from each step's own longest command prefix, then
// append them to all of its own words before resolving the resulting command.
func TestVersion15OfflineStepCommandSwitch(t *testing.T) {
	for _, row := range []struct {
		name                 string
		words, applies, args strictjson.Array
		rule                 string
	}{
		{"extended_prefix", strictjson.Array{"read", "purge"}, strictjson.Array{"read"}, strictjson.Array{"all"}, "QS7"},
		{"no_command", strictjson.Array{"read", "purge"}, strictjson.Array{"read"}, strictjson.Array{"nothing"}, ""},
		{"own_longer_command", strictjson.Array{"read", "purge", "all"}, strictjson.Array{"read"}, strictjson.Array{"all"}, ""},
		{"other_setting", strictjson.Array{"read", "purge"}, strictjson.Array{"remove"}, strictjson.Array{"all"}, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := version15Fixture(t)
			longer := File{}
			for k, v := range v13Read(s) {
				longer[k] = v
			}
			longer["words"] = strictjson.Array{"read", "purge", "all"}
			s["commands"] = append(arr(s["commands"]), longer)
			step := File{"name": "read", "words": row.words, "budget_seconds": strictjson.Number("10"), "checks": strictjson.Array{File{"dimension": "response-correctness", "predicate": "stdout_equals", "path": nil, "expected": File{"literal": "synthetic"}, "precondition": nil, "exit_codes": nil}}}
			s["runbooks"] = strictjson.Array{File{"name": "offline", "steps": strictjson.Array{step}}}
			checkFixture(t, s, "")
			s["offline"] = strictjson.Array{File{"applies_to": strictjson.Array{row.applies}, "args": row.args, "env": File{}}}
			checkFixture(t, s, row.rule)
			s["subject_file_version"] = "1.4"
			checkFixture(t, s, "")
			s["subject_file_version"] = "1.5"
			delete(step, "words")
			checkFixture(t, s, "QS2")
		})
	}
}

// QS1, QS6, QS7, QL12: 1.5 retains the full 1.4 shape and semantics.
func TestVersion15InheritsVersion14(t *testing.T) {
	s := version15Fixture(t)
	s["offline"] = strictjson.Array{stdinSetting("synthetic input")}
	r := v13Refusal()
	delete(r, "text")
	r["preview"] = "would remove rows"
	v13Command(s)["refusal"] = r
	v13Read(s)["probe_opt_outs"] = File{"unknown_flag": "accepts arbitrary flags"}
	v13Read(s)["rows"] = File{"store": File{"format": "json", "pointer": "", "single_record": true, "may_be_empty": "empty store"}, "may_be_empty": nil}
	setToolItem(s, "text", strictjson.Number("0"))
	checkFixture(t, s, "")
	validateVersion15Schema(t, strictjson.Array{File{"document": s, "valid": true}})
	s["offline"] = append(arr(s["offline"]), stdinSetting("second input"))
	checkFixture(t, s, "QS7")
	s["offline"] = arr(s["offline"])[:1]
	r["text"] = "confirm removal"
	checkFixture(t, s, "QS6")
}

// QS1: only the six supported version strings acquire versioned behaviour.
func TestSubjectVersionAtLeast(t *testing.T) {
	for _, value := range []any{nil, true, strictjson.Number("1.5"), "1.01", "1.50", "1.6", "2.0", "0.9", "1.a"} {
		if VersionAtLeast(value, "1.0") {
			t.Fatalf("accepted %v", value)
		}
	}
	for i, version := range []string{"1.0", "1.1", "1.2", "1.3", "1.4", "1.5"} {
		for j, minimum := range []string{"1.0", "1.1", "1.2", "1.3", "1.4", "1.5"} {
			if VersionAtLeast(version, minimum) != (i >= j) {
				t.Fatalf("%s >= %s", version, minimum)
			}
		}
	}
}
