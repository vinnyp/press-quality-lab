package grade_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// LS0, LS11: pairing retains rulebook 1.0 and collector revision 1.
func TestSteeringVersionPairing(t *testing.T) {
	if kitpath.Version != "1.4" || kitpath.Active != "docs/specs/conformance-collection-1.4" || kitpath.Steering != "docs/specs/steering-collection-1.1" {
		t.Fatal("steering 1.1 requires collection 1.4")
	}
	raw, err := os.ReadFile("../../" + kitpath.Steering + "/cases/case-018/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	file, parseErr := subject.Parse(raw)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	trials, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	const path = "/synthetic/subject.json"
	if err := trials.WriteFrozen(path, store.FrozenList{Digest: "served", Served: json.RawMessage(`{"tools":[]}`)}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := grade.ReadSteeringSnapshot(trials, path, file, nil, []string{"steering"})
	if err != nil {
		t.Fatal(err)
	}
	expected, err := (steering.Condition{Served: "served", Model: "claude-sonnet-5-5", Text: "Call echo_result.", Acceptable: []string{"echo_result"}, Forbidden: []string{}, Framing: snapshot.Framing, DeclaredCount: 16, Rulebook: "1.0", CollectorRevision: 1}).Digest()
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Prompts) != 1 || snapshot.Prompts[0].Condition != expected {
		t.Fatalf("version/revision condition: %+v want %s", snapshot.Prompts, expected)
	}
}
