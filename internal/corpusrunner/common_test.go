//go:build scripted

package corpusrunner

import (
	"testing"
)

func TestU19DocumentedPending(t *testing.T) {
	for _, row := range []struct {
		name, data string
		want       bool
	}{
		{"reason", "case_1\n# Fixture question: field differs under QL33\n", true},
		{"missing", "case_1\n", false},
		{"empty", "case_1\n#  \n", false},
		{"later", "case_1\n\n# Question\n", false},
		{"different", "case_2\n# Question\n", false},
		{"duplicate", "case_1\ncase_1\n# Question\n", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := documentedPending(row.data, "case_1"); got != row.want {
				t.Fatal(got, row.want)
			}
		})
	}
}
