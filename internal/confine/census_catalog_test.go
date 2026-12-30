package confine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

const censusCatalogFixture = `{"catalog_version":"1","source":"synthetic","entries":[{"operation":"socket-option-get","subject":{"named_by_profile":true,"accepted":"refused"},"computation":{"named_by_profile":true,"accepted":"refused"}}]}`

// QH29: this test checks the clause's behavior.
func TestCensusCatalog(t *testing.T) {
	for _, tc := range []struct{ name, from, to string }{
		{"Version", `"catalog_version":"1"`, `"catalog_version":"2"`},
		{"MissingVersion", `"catalog_version":"1",`, ``},
		{"ExtraRoot", `"source":"synthetic"`, `"source":"synthetic","extra":true`},
		{"SourceType", `"source":"synthetic"`, `"source":false`},
		{"SourceEmpty", `"synthetic"`, `""`},
		{"SourceNewline", `"synthetic"`, `"line\nline"`},
		{"SourceNonASCII", `"synthetic"`, `"é"`},
		{"SourceLong", `"synthetic"`, `"` + strings.Repeat("a", 201) + `"`},
		{"EntryExtra", `"operation":"socket-option-get"`, `"operation":"socket-option-get","extra":true`},
		{"EntryMissing", `"operation":"socket-option-get",`, ``},
		{"OperationSpace", `"socket-option-get"`, `"socket option-get"`},
		{"OperationType", `"socket-option-get"`, `42`},
		{"AnswerMissing", `"named_by_profile":true,`, ``},
		{"AnswerExtra", `"named_by_profile":true`, `"named_by_profile":true,"extra":false`},
		{"AnswerNull", `"named_by_profile":true`, `"named_by_profile":null`},
		{"AnswerType", `"named_by_profile":true`, `"named_by_profile":"true"`},
		{"Unknown", `"accepted":"refused"`, `"accepted":"unknown"`},
		{"Error", `"accepted":"refused"`, `"accepted":"error"`},
		{"AcceptedMissing", `,"accepted":"refused"`, ``},
		{"AcceptedNull", `"accepted":"refused"`, `"accepted":null`},
		{"ProfileNull", `{"named_by_profile":true,"accepted":"refused"}`, `null`},
		{"DuplicateKey", `"source":"synthetic"`, `"source":"synthetic","source":"synthetic"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseCensusCatalog([]byte(censusCatalogFixture)); err != nil {
				t.Fatal("positive control", err)
			}
			bad := strings.Replace(censusCatalogFixture, tc.from, tc.to, 1)
			if bad == censusCatalogFixture {
				t.Fatal("mutation did not apply")
			}
			if _, err := parseCensusCatalog([]byte(bad)); err == nil || err.Error() != "invalid census catalog" {
				t.Fatalf("got %v", err)
			}
		})
	}
	var fixture map[string]any
	if err := json.Unmarshal([]byte(censusCatalogFixture), &fixture); err != nil {
		t.Fatal(err)
	}
	fixtureEntries, ok := fixture["entries"].([]any)
	if !ok || len(fixtureEntries) != 1 {
		t.Fatal("invalid positive fixture")
	}
	entry := fixtureEntries[0]
	for _, n := range []int{0, 2, 1025} {
		entries := make([]any, n)
		for i := range entries {
			entries[i] = entry
			if n == 1025 {
				entries[i] = map[string]any{"operation": fmt.Sprintf("op-%d", i), "subject": map[string]any{"named_by_profile": false, "accepted": "refused"}, "computation": map[string]any{"named_by_profile": false, "accepted": "refused"}}
			}
		}
		fixture["entries"] = entries
		data, err := json.Marshal(fixture)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parseCensusCatalog(data); err == nil {
			t.Fatalf("accepted %d duplicate/invalid entries", n)
		}
	}
}

// QH29: this test checks the clause's behavior.
func TestCensusCatalogOperations(t *testing.T) {
	catalog, err := LoadCensusCatalog(filepath.Join(kitpath.Resolve(".", kitpath.Certified), "census/catalog.json"), os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Entries) != 205 {
		t.Fatalf("kit entries=%d", len(catalog.Entries))
	}
	allowed := [2]int{}
	fork := false
	for _, entry := range catalog.Entries {
		if entry.Subject.Accepted == CensusAllowed {
			allowed[0]++
		}
		if entry.Computation.Accepted == CensusAllowed {
			allowed[1]++
		}
		if entry.Operation == "process-fork" {
			fork = true
			if entry.Subject.Accepted != CensusRefused || entry.Computation.Accepted != CensusAllowed {
				t.Fatalf("fork %+v", entry)
			}
		}
	}
	if !fork || allowed != [2]int{13, 14} {
		t.Fatalf("fork=%t allowed=%v", fork, allowed)
	}
	for _, entry := range catalog.Entries {
		if !ValidCensusOperation(entry.Operation) {
			t.Fatal(entry.Operation)
		}
	}
	if _, err := LoadCensusCatalog(filepath.Join(t.TempDir(), "missing"), os.ReadFile); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// QH31: this test checks the clause's behavior.
func TestCensusPass(t *testing.T) {
	catalog, err := parseCensusCatalog([]byte(censusCatalogFixture))
	if err != nil {
		t.Fatal(err)
	}
	catalog.Entries = append(catalog.Entries, CensusEntry{Operation: "socket-option-set", Subject: CensusAcceptance{Accepted: CensusAllowed}, Computation: CensusAcceptance{Accepted: CensusAllowed}})
	good := []CensusEntryAnswers{{"socket-option-get", CensusRefused, CensusRefused}, {"socket-option-set", CensusAllowed, CensusAllowed}}
	for _, tc := range []struct {
		name    string
		index   int
		answer  CensusAnswer
		pass    bool
		unknown []string
	}{
		{"Accepted", -1, "", true, []string{}},
		{"WrongAllowed", 0, CensusAllowed, false, []string{}},
		{"WrongRefused", 1, CensusRefused, false, []string{}},
		{"Error", 0, CensusError, false, []string{}},
		{"Unreached", 0, CensusUnreached, false, []string{}},
		{"Unknown", 0, CensusUnknown, false, []string{"socket-option-get"}},
	} {
		for _, computation := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{false: "Subject", true: "Computation"}[computation], func(t *testing.T) {
				answers := append([]CensusEntryAnswers(nil), good...)
				if tc.index >= 0 {
					if computation {
						// The mismatch rows have the same expected value under both profiles.
						answers[tc.index].Computation = tc.answer
					} else {
						answers[tc.index].Subject = tc.answer
					}
				}
				got, err := EvaluateCensus(catalog, answers)
				if err != nil || got.Passed != tc.pass || !reflect.DeepEqual(got.Unknown, tc.unknown) || !reflect.DeepEqual(got.Entries, answers) {
					t.Fatalf("%+v %v", got, err)
				}
			})
		}
	}
	for _, answers := range [][]CensusEntryAnswers{nil, good[:1], append(append([]CensusEntryAnswers{}, good...), good[0]), {good[1], good[0]}} {
		if _, err := EvaluateCensus(catalog, answers); err == nil {
			t.Fatal("count/order accepted")
		}
	}
	allErrors := []CensusEntryAnswers{{"socket-option-get", CensusError, CensusError}, {"socket-option-set", CensusError, CensusError}}
	got, err := EvaluateCensus(catalog, allErrors)
	if err != nil || got.Passed {
		t.Fatalf("all errors %+v %v", got, err)
	}
	unknowns := []CensusEntryAnswers{{"socket-option-get", CensusUnknown, CensusUnknown}, {"socket-option-set", CensusUnknown, CensusUnknown}}
	got, err = EvaluateCensus(catalog, unknowns)
	if err != nil || got.Passed || !reflect.DeepEqual(got.Unknown, []string{"socket-option-get", "socket-option-set"}) {
		t.Fatalf("unknown order %+v %v", got, err)
	}
}
