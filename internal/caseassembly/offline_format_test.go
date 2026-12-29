//go:build scripted

package caseassembly

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// QE17/QE23/QE27/QE28 and QR5: a case without a semantic difference still
// compares every universal member, including absence versus JSON null.
func TestOfflineFormatExactComparison(t *testing.T) {
	for _, surface := range []string{"record", "report", "baseline"} {
		for _, mutation := range []string{"matching", "missing", "wrong", "standing"} {
			t.Run(surface+"_"+mutation, func(t *testing.T) {
				rules := map[string]any{"approved": nil, "commit": "unknown", "reason": "unknown_commit", "judge": map[string]any{"version": "1.1", "digest": "judge"}, "conformance": map[string]any{"version": "2.0", "digest": "conformance"}, "steering": map[string]any{"version": "1.3", "digest": "steering"}}
				left := map[string]any{"count": json.Number("0"), "checks": []any{}, "passed": []any{"execution"}, "not_checked": []any{}}
				offline := map[string]any{"statements": []any{"stated limit"}, "compared": []any{}, "foreign_baseline": nil, "left_out": left, "unstated": []any{}, "unstated_calls": []any{}}
				report := map[string]any{"report_version": "6", "rules": rules, "offline": offline}
				output := map[string]any{"anchor": map[string]any{"result": "anchored"}}
				c := Case{ID: "renamed_format_case", Kind: "judge-checked", Expect: map[string]any{"exit_code": json.Number("0"), "host": map[string]any{}, "judge_output": output, "report": report, "rules": rules, "offline_format": offline, "offline_collected": true}}
				c.Input.Mode, c.Input.Request = "offline", "anchor"
				record := map[string]any{"record_version": "2.0", "spec_version": "2.0", "rules": rules, "statements": []any{"stated limit"}, "left_out": left, "unstated": []any{}, "unstated_calls": []any{}, "judge_rejected": false, "judge_output": output, "host": map[string]any{}}
				baseline := map[string]any{"baseline_version": "2.0", "spec_version": "2.0", "rules": map[string]any{"judge": "judge", "conformance": "conformance", "approved": nil}}
				r := OfflineObservation{Record: record, Baseline: baseline, Report: copyExpectedOutput(report)}
				expected, actual := OfflineComparisonDocuments(c, nil, r)
				if changes := OfflineDocumentDifferences(expected, actual); len(changes) != 0 {
					t.Fatalf("matching control: %v", changes)
				}
				var target map[string]any
				fields := []string{}
				switch surface {
				case "record":
					target = record
					fields = []string{"record_version", "spec_version", "rules", "statements", "left_out", "unstated", "unstated_calls"}
				case "report":
					target = requireFixtureType[map[string]any](t, r.Report)
					fields = []string{"report_version", "rules", "offline"}
				case "baseline":
					target = baseline
					fields = []string{"baseline_version", "spec_version", "rules"}
				}
				if mutation == "matching" {
					return
				}
				if mutation == "standing" {
					field := "standing"
					if surface == "baseline" {
						field = "standings"
					}
					target[field] = nil
					expected, actual = OfflineComparisonDocuments(c, nil, r)
					if len(OfflineDocumentDifferences(expected, actual)) == 0 {
						t.Fatal("obsolete standing member accepted")
					}
					return
				}
				for _, field := range fields {
					prior := target[field]
					if mutation == "missing" {
						delete(target, field)
					} else {
						target[field] = "wrong"
					}
					expected, actual = OfflineComparisonDocuments(c, nil, r)
					if len(OfflineDocumentDifferences(expected, actual)) == 0 {
						t.Fatalf("%s %s accepted", mutation, field)
					}
					target[field] = prior
				}
			})
		}
	}
}

// QS15: failed help cannot authorize positional arguments, even when the file
// says takes_arguments. File declarations, listed names and a bare call retain
// their distinct first-match treatment.
func TestOfflineCallExpectation(t *testing.T) {
	subject := map[string]any{"commands": []any{map[string]any{"words": []any{"records"}, "changes_remote": false, "takes_arguments": true}, map[string]any{"words": []any{"records", "get"}, "changes_remote": false}}}
	for _, row := range []struct {
		name  string
		call  []any
		state string
		names []string
		want  map[string]any
	}{
		{"failed_argument", []any{"records", "42"}, "not_read", nil, map[string]any{"command": []any{"records"}, "matched": nil, "help": "not_read"}},
		{"read_argument", []any{"records", "42"}, "read", nil, nil},
		{"not_asked_argument", []any{"records", "42"}, "", nil, nil},
		{"declared_name", []any{"records", "--label", "get"}, "read", nil, map[string]any{"command": []any{"records"}, "matched": "get", "help": "read"}},
		{"help_alias", []any{"records", "--label", "rm"}, "read", []string{"delete", "rm"}, map[string]any{"command": []any{"records"}, "matched": "rm", "help": "read"}},
		{"probe_argument", []any{"records", "--pql-no-such-flag-7b3e"}, "not_read", nil, nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			help := map[string]oracleHelp{}
			if row.state != "" {
				help[`["records"]`] = oracleHelp{state: row.state, names: row.names}
			}
			if got := oracleUnstatedCall(subject, row.call, help); !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %v want %v", got, row.want)
			}
		})
	}
}

// QR19: literal digests of a small rule tree pin the path-sorted file array,
// its JSON encoding, and the exclusion of editorial files.
func TestOfflineRulesManifest(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"judge", "conformance", "steering"} {
		base := filepath.Join(root, "docs/specs", name)
		if err := os.MkdirAll(filepath.Join(base, "schema"), 0700); err != nil {
			t.Fatal(err)
		}
		for file, text := range map[string]string{"rules.md": name + "\n", "CHANGES.md": "editorial\n", "CASES.md": "cases\n"} {
			if err := os.WriteFile(filepath.Join(base, file), []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(root, "docs/specs/judge/schema/input.json"), []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := OfflineRulesExpectation(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"judge": "183379302d9eb47dbc92688f9fc069b2cb65a50c8b219c618820505e25e3cdf4", "conformance": "c028381549de2a185fd26944a07f73bee52bc89ac633e4e80b818b09baf6a15b", "steering": "2fa7c8c2eb2ae0b85a8b957ebcf01fed1731aa43bcfe79a048fd3a271c7112d4"} {
		if oracleObject(got[name])["digest"] != want {
			t.Fatalf("%s digest: %v", name, got[name])
		}
	}
}

func TestOfflineRetiredRefusalProjection(t *testing.T) {
	original := map[string]any{"listed": map[string]any{"refusals": map[string]any{"checks": []any{map[string]any{"check_id": "kept", "confirmed_killed": true, "remote_effect_not_seen": true, "confirmed_removed_file": false}}}}, "unchanged": "value"}
	want := map[string]any{"listed": map[string]any{"refusals": map[string]any{"checks": []any{map[string]any{"check_id": "kept", "confirmed_removed_file": false}}}}, "unchanged": "value"}
	if got := OfflineReportProjection(original); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if oracleObject(oracleArray(oracleObject(oracleObject(original["listed"])["refusals"])["checks"])[0])["confirmed_killed"] != true {
		t.Fatal("original changed")
	}
}

// QH34/QE27: declarations determine compared places; an early refusal has none.
func TestOfflineComparedPlaces(t *testing.T) {
	for _, row := range []struct {
		name     string
		store    any
		config   []any
		refused  bool
		want     []any
		sentence string
	}{
		{"store", "data.json", nil, false, []any{"data.json"}, "Compared in your real home: data.json."},
		{"none", nil, nil, false, []any{}, "Nothing in your real home was compared."},
		{"config", nil, []any{"z", "a"}, false, []any{"z", "a"}, "Compared in your real home: z, a."},
		{"both", "data.json", []any{"z", "a"}, false, []any{"data.json", "z", "a"}, "Compared in your real home: data.json, z, a."},
		{"placeholder", map[string]any{"placeholder": "Supply the store path."}, nil, false, []any{}, "Nothing in your real home was compared."},
		{"placeholder_config", map[string]any{"placeholder": "Supply the store path."}, []any{"z"}, false, []any{"z"}, "Compared in your real home: z."},
		{"refused", "data.json", []any{"z"}, true, []any{}, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			root := filepath.Join("..", "..", "docs", "specs", "conformance-collection-1.5", "cases", "case-001")
			var c Case
			var subject, preimages map[string]any
			for name, target := range map[string]any{"case.json": &c, "subject.json": &subject, "preimages.json": &preimages} {
				if err := Read(filepath.Join(root, name), target); err != nil {
					t.Fatal(err)
				}
			}
			c.ID = "renamed_compared_case"
			subject["store"] = row.store
			if row.config != nil {
				subject["config_paths"] = row.config
			}
			if row.refused {
				c.Kind = "derivation-only"
				c.Expect["rule"] = "QA1"
			}
			if err := CompleteOfflineFormat(&c, subject, preimages); err != nil {
				t.Fatal(err)
			}
			offline := oracleObject(c.Expect["offline_format"])
			if !reflect.DeepEqual(offline["compared"], row.want) {
				t.Fatalf("compared: got %v want %v", offline["compared"], row.want)
			}
			statements := offline["statements"]
			if row.refused {
				if len(oracleArray(statements)) != 0 {
					t.Fatalf("refused statements: %v", statements)
				}
			} else if got := oracleArray(statements)[3]; got != row.sentence {
				t.Fatalf("sentence: %q want %q", got, row.sentence)
			}
		})
	}
}
