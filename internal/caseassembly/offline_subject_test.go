//go:build scripted

package caseassembly

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

func TestCompleteOfflineSubject(t *testing.T) {
	c := Case{ID: "renamed_case", Invocations: []any{
		map[string]any{"words": []any{"records", "get", "42"}},
		map[string]any{"words": []any{"missing", "value"}},
		map[string]any{"words": []any{"flags", "--json"}},
	}}
	c.Input.Mode = "offline"
	data := []byte(`{"subject_file_version":"1.3","commands":[{"words":["records"]},{"words":["records","get"]},{"words":["flags"]},{"words":["remote"],"changes_remote":true}],"live":{"commands":[{"words":["flags","not_an_offline_argument"]}]},"runbooks":[],"unchanged":1234567890123456789}`)
	got, err := CompleteOfflineSubject(c, data)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte(`{"subject_file_version":"1.5","commands":[{"words":["records"],"changes_remote":false},{"words":["records","get"],"changes_remote":false,"takes_arguments":true},{"words":["flags"],"changes_remote":false},{"words":["remote"],"changes_remote":true}],"live":{"commands":[{"words":["flags","not_an_offline_argument"]}]},"runbooks":[],"unchanged":1234567890123456789}`)
	decode := func(b []byte) any {
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		var v any
		if err := d.Decode(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if !reflect.DeepEqual(decode(got), decode(want)) {
		t.Fatalf("completed subject %s; want %s", got, want)
	}
	// Completion is independent of a case's id and does not accumulate edits.
	c.ID = "another_case"
	again, err := CompleteOfflineSubject(c, got)
	if err != nil || !bytes.Equal(again, got) {
		t.Fatalf("completion is not idempotent: %s, %v", again, err)
	}
}

func TestCompleteOfflineSubjectCalls(t *testing.T) {
	for _, row := range []struct {
		name  string
		words []any
		want  bool
	}{
		{"ordinary_argument", []any{"records", "42"}, true},
		{"probe_long_argument", []any{"records", strings.Repeat("a", 4096)}, false},
		{"probe_flag", []any{"records", "--pql-no-such-flag-7b3e"}, false},
		{"authored_short_argument", []any{"records", strings.Repeat("a", 4095)}, true},
		{"argument_after_probe", []any{"records", "--pql-no-such-flag-7b3e", "42"}, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := Case{Invocations: []any{map[string]any{"words": row.words}}}
			c.Input.Mode = "offline"
			got, err := CompleteOfflineSubject(c, []byte(`{"subject_file_version":"1.0","commands":[{"words":["records"]}]}`))
			if err != nil {
				t.Fatal(err)
			}
			var s struct {
				Commands []struct {
					TakesArguments bool `json:"takes_arguments"`
				}
			}
			if err := json.Unmarshal(got, &s); err != nil {
				t.Fatal(err)
			}
			if s.Commands[0].TakesArguments != row.want {
				t.Fatalf("takes_arguments=%v want %v", s.Commands[0].TakesArguments, row.want)
			}
		})
	}
}

func TestCompleteOfflineSubjectPreservesInputs(t *testing.T) {
	for _, mode := range []string{"live", "replay", "offline"} {
		c := Case{Expect: map[string]any{"exit_code": json.Number("2"), "rule": "QS2"}}
		c.Input.Mode = mode
		data := []byte(`{"intentionally_invalid":`)
		got, err := CompleteOfflineSubject(c, data)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("%s input changed: %s, %v", mode, got, err)
		}
	}
	for _, mode := range []string{"live", "replay"} {
		c := Case{}
		c.Input.Mode = mode
		data := []byte(`{"subject_file_version":"1.0"}`)
		got, err := CompleteOfflineSubject(c, data)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("%s input changed", mode)
		}
	}
}

func TestOfflineSubjectPreservationInventory(t *testing.T) {
	var inventory map[string]string
	if err := Read("../../testdata/offline-subject-preserved.json", &inventory); err != nil {
		t.Fatal(err)
	}
	kit := "../../" + kitpath.Certified
	entries, err := os.ReadDir(filepath.Join(kit, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, entry := range entries {
		source := filepath.Join(kit, "cases", entry.Name())
		var c Case
		if err := Read(filepath.Join(source, "case.json"), &c); err != nil {
			t.Fatal(err)
		}
		if c.Input.Mode != "offline" {
			continue
		}
		original, err := os.ReadFile(filepath.Join(source, c.Input.SubjectFile))
		if err != nil {
			t.Fatal(err)
		}
		if PreserveOfflineSubject(c) {
			reason := inventory[c.ID]
			if reason == "" {
				t.Fatalf("preserved case %s has no reason", c.ID)
			}
			found[c.ID] = reason
			c.ID = "renamed_case"
			if !PreserveOfflineSubject(c) {
				t.Fatal("preservation depends on case id")
			}
			got, err := CompleteOfflineSubject(c, original)
			if err != nil || !bytes.Equal(got, original) {
				t.Fatalf("preserved input changed: %v", err)
			}
			continue
		}
		layout := Assemble(t, kit, source, c)
		var completed map[string]any
		if err := Read(filepath.Join(layout.Subject, c.Input.SubjectFile), &completed); err != nil {
			t.Fatal(err)
		}
		if completed["subject_file_version"] != "1.5" {
			t.Fatalf("%s not completed", c.ID)
		}
		after, err := os.ReadFile(filepath.Join(source, c.Input.SubjectFile))
		if err != nil || !bytes.Equal(after, original) {
			t.Fatalf("sealed source changed: %s", c.ID)
		}
	}
	if !reflect.DeepEqual(found, inventory) {
		t.Fatalf("preservation inventory differs: got %v want %v", found, inventory)
	}
}
