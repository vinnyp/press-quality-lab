package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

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
