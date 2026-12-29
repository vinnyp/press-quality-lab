package collectionkit

import (
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// QE12 has separate gate and invocation causes; a repeated cause is valid
// across tables, while a missing row in either table loses its action.
func causeTableProblems(contract string) []string {
	section := corpusSection(contract, "- **QE12.")
	tables := strings.Split(section, "| Cause | When | Next action |")
	if len(tables) != 3 {
		return []string{"QE12 requires two cause tables"}
	}
	expected := [][]string{
		{"nested_sandbox", "not_applied", "not_macos", "profile_rejected", "self_test_architecture", "self_test_failed"},
		{"confined_kill", "invocation_rejected", "nested_sandbox", "not_applied"},
	}
	var ps []string
	for i, text := range tables[1:] {
		var names []string
		for _, row := range corpusRows(text) {
			if len(row) != 3 {
				continue
			}
			names = append(names, strings.Trim(row[0], "`"))
			if row[2] == "" {
				ps = append(ps, fmt.Sprintf("cause table %d: empty action", i))
			}
		}
		sort.Strings(names)
		if !reflect.DeepEqual(names, expected[i]) {
			ps = append(ps, fmt.Sprintf("cause table %d: causes differ", i))
		}
	}
	return ps
}

func TestQE12CauseTables(t *testing.T) {
	contract := string(read(t, filepath.Join(offlineKit, "collection-contract.md")))
	if ps := causeTableProblems(contract); len(ps) != 0 {
		t.Fatal(ps)
	}
	for i, row := range []string{"  | `not_macos` |", "  | `invocation_rejected` |"} {
		lines := strings.Split(contract, "\n")
		for index, line := range lines {
			if strings.HasPrefix(line, row) {
				lines[index] = ""
			}
		}
		got := causeTableProblems(strings.Join(lines, "\n"))
		want := []string{fmt.Sprintf("cause table %d: causes differ", i)}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("planted missing cause: got %v want %v", got, want)
		}
	}
}
