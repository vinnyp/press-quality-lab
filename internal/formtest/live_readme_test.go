package formtest

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"regexp"
	"slices"
	"testing"
)

// TestLiveFormsDocumented ties the README inventory to the sealed manifest.
func TestLiveFormsDocumented(t *testing.T) {
	var manifest map[string]string
	if err := json.Unmarshal(read(t, kitpath.Resolve(".", kitpath.Certified)+"/subjects/live-forms.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	documented := liveREADMEForms(string(read(t, "../../testdata/live-subject/README.md")))
	for form := range manifest {
		if !slices.Contains(documented, form) {
			t.Errorf("live form %s has no README line or row", form)
		}
	}
}

func liveREADMEForms(document string) []string {
	pattern := regexp.MustCompile(`(?m)^(?:- ([a-z][a-z0-9_]*)[ :][ \t]*\S.*|\| ([a-z][a-z0-9_]*) \|[ \t]*\S.*)$`)
	var forms []string
	for _, match := range pattern.FindAllStringSubmatch(document, -1) {
		form := match[1]
		if form == "" {
			form = match[2]
		}
		forms = append(forms, form)
	}
	return forms
}

func TestLiveREADMEForms(t *testing.T) {
	const bullet = "- bullet_form describes a behavior.\n"
	const row = "| row_form | Describes a behavior. |\n"
	const mentions = "- empty_before_row \nA mention of missing_form.\n- missing_form_suffix describes something else.\n- empty_form \n"
	for _, tc := range []struct {
		name     string
		document string
		want     []string
	}{
		{"both styles", bullet + row + mentions, []string{"bullet_form", "row_form", "missing_form_suffix"}},
		{"removed bullet", row + mentions, []string{"row_form", "missing_form_suffix"}},
		{"removed row", bullet + mentions, []string{"bullet_form", "missing_form_suffix"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := liveREADMEForms(tc.document); !slices.Equal(got, tc.want) {
				t.Fatalf("documented forms %v, want %v", got, tc.want)
			}
		})
	}
}
