package main

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QE26: all warning branches and the foreign-baseline edit message describe
// privileges and declarations without invoking a removed confinement.
func TestOfflineWarningSentences(t *testing.T) {
	for _, version := range []string{"1.0", "1.5"} {
		for _, named := range []bool{false, true} {
			for _, remote := range []any{nil, false, true} {
				sub := strictjson.Object{"subject_file_version": version, "commands": strictjson.Array{strictjson.Object{"words": strictjson.Array{"delete"}, "class": "destructive", "changes_remote": remote}}}
				p := grade.Planned{Subject: sub, Plan: plan.Plan{Checks: []plan.Check{{Keys: []plan.Object{{"words": strictjson.Array{"delete"}}}}}}}
				if named {
					p.Binary.Path = "/synthetic/binary"
				}
				text := offlineWarning(p, "/synthetic/store") + offlineEdits(p) + offlineForeignBaselineMessage(offlineEdits(p))
				for _, word := range []string{"confine", "sandbox", "named list", "promotion"} {
					if strings.Contains(strings.ToLower(text), word) {
						t.Fatalf("obsolete %s: %s", word, text)
					}
				}
			}
		}
	}
}
