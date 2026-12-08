package standing

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

// QR2: each refused twin varies only the named version or digest predicate.
func TestCarryForward(t *testing.T) {
	raw, err := os.ReadFile("../../named/list.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	list, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	version := "27.2"
	status, refs := list.Match("macos", &version)
	if status != "named" || len(refs) == 0 {
		t.Fatalf("release control: %s %v", status, refs)
	}
	var original Entry
	for _, entry := range list.entries {
		if entry.Release == version && entry.Kind == "promotion" {
			original = entry
			break
		}
	}
	for _, row := range []struct {
		name                                       string
		carry                                      bool
		spec, manifest, subject, computation, want string
	}{
		{"carried", true, "1.1", CarryForwardManifestSHA256, SubjectProfileSHA256, ComputationProfileSHA256, "named"},
		{"wrong_manifest", true, "1.1", ActiveManifestSHA256, SubjectProfileSHA256, ComputationProfileSHA256, "flagged"},
		{"changed_subject", true, "1.1", CarryForwardManifestSHA256, strings.Repeat("0", 64), ComputationProfileSHA256, "flagged"},
		{"changed_computation", true, "1.1", CarryForwardManifestSHA256, SubjectProfileSHA256, strings.Repeat("0", 64), "flagged"},
		{"disabled", false, "1.1", CarryForwardManifestSHA256, SubjectProfileSHA256, ComputationProfileSHA256, "flagged"},
		{"active_disabled", false, "1.2", ActiveManifestSHA256, SubjectProfileSHA256, ComputationProfileSHA256, "named"},
		{"active", true, "1.2", ActiveManifestSHA256, SubjectProfileSHA256, ComputationProfileSHA256, "named"},
		{"active_old_manifest", true, "1.2", CarryForwardManifestSHA256, SubjectProfileSHA256, ComputationProfileSHA256, "flagged"},
		{"older", true, "1.0", CarryForwardManifestSHA256, SubjectProfileSHA256, ComputationProfileSHA256, "flagged"},
	} {
		t.Run(row.name, func(t *testing.T) {
			entry := original
			entry.SpecVersion, entry.ManifestSHA256 = row.spec, row.manifest
			entry.SubjectProfileSHA256, entry.ComputationProfileSHA256 = row.subject, row.computation
			one := List{entries: []Entry{entry}, withdrawn: map[string]bool{}}
			got, promotions := one.match("macos", &version, row.carry)
			wantRefs := []PromotionRef{}
			if row.want == "named" {
				wantRefs = append(wantRefs, original.PromotionRef)
			}
			if got != row.want || !reflect.DeepEqual(promotions, wantRefs) {
				t.Fatalf("got %s %v, want %s %v", got, promotions, row.want, wantRefs)
			}
		})
	}
}

func TestCorpusCarryForward(t *testing.T) {
	raw, err := os.ReadFile("../../internal/scripted/corpus-list.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	list, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		release string
		carry   bool
		want    string
		count   int
	}{
		{"C-test.1", true, "named", 1},
		{"C-test.1", false, "flagged", 0},
		{"W-test.1", true, "flagged", 0},
		{"X-test.1", false, "named", 2},
	} {
		t.Run(row.release+row.want, func(t *testing.T) {
			got, refs := list.match("macos", &row.release, row.carry)
			if got != row.want || len(refs) != row.count {
				t.Fatalf("got %s %v, want %s with %d promotions", got, refs, row.want, row.count)
			}
		})
	}
}
