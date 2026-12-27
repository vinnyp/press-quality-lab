package livesubjecttest

import (
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func TestMaskedNumberPrograms(t *testing.T) {
	for _, row := range []struct {
		form    string
		step    int
		changed bool
	}{
		{"pages_integer", 1, false}, {"pages_integer", -1, false}, {"changes_integer", 1, true},
	} {
		t.Run(row.form+map[int]string{1: "_higher", -1: "_lower"}[row.step], func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "live-subject")
			suitebuild.Build(t, "testdata/live-subject", "netform_"+row.form, bin)
			c := config(t)
			c.Resources[0].Switches.CursorNumber = 12345678
			c.Resources[0].Switches.CursorStep = int64(row.step)
			result := runForm(t, bin, c, c.Credential.Key, false, "list")
			if row.changed {
				if result.err != nil || len(result.requests) != 2 || result.requests[1].Query.Get("cursor") != "12345679" {
					t.Fatalf("changed cursor: %v %s %v", result.err, result.out, result.requests)
				}
				doc := result.document(t)
				records, ok := doc["records"].([]any)
				if !ok || len(records) != 4 {
					t.Fatalf("changed cursor did not skip a page: %s", result.out)
				}
				return
			}
			doc := result.document(t)
			records, ok := doc["records"].([]any)
			if !ok || len(records) != 6 || len(result.requests) != 3 {
				t.Fatalf("paging: %s requests %v", result.out, result.requests)
			}
			if result.requests[1].Query.Get("cursor") != "12345678" {
				t.Fatalf("cursor: %v", result.requests)
			}
		})
	}
}
