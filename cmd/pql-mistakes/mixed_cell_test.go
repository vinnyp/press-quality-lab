package main

import "testing"

func TestChangesMixedMistakeReason(t *testing.T) {
	for _, row := range []struct{ name, cell, want string }{
		{"id", "`synthetic-mistake`", ""},
		{"reason", "none: no engine decision", ""},
		{"upperReason", "NONE: no engine decision", ""},
		{"mixed", "`synthetic-mistake`; none: another rule is explanatory", "judge CHANGES.md:3: Seeded mistake cell mixes a mistake id and none: reason"},
		{"reasonFirst", "none: another rule is explanatory; `synthetic-mistake`", "judge CHANGES.md:3: Seeded mistake cell mixes a mistake id and none: reason"},
		{"emptyReason", "`synthetic-mistake`; none:", "judge CHANGES.md:3: Seeded mistake cell mixes a mistake id and none: reason"},
		{"upper", "`synthetic-mistake`; NONE: another rule is explanatory", "judge CHANGES.md:3: Seeded mistake cell mixes a mistake id and none: reason"},
	} {
		t.Run(row.name, func(t *testing.T) {
			root := scratch(t)
			for _, spec := range specifications {
				put(t, root, "docs/specs/"+spec+"/CHANGES.md", "| Rule | Seeded mistake |\n| --- | --- |\n| X1, X2 | "+row.cell+" |\n")
			}
			err := checkChanges(root, []mistake{{ID: "synthetic-mistake", Rules: []string{"X1"}}})
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != row.want {
				t.Fatalf("diagnostic=%q; expected %q", got, row.want)
			}
		})
	}
}
