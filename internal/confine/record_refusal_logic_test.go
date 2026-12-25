package confine_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func TestBehaviourRefusalRequest(t *testing.T) {
	roles := []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"}
	keys := make([]observe.Key, 0, len(roles))
	for _, role := range roles {
		keys = append(keys, observe.Key{"refusal": map[string]any{"command": []any{"remove"}, "role": role, "env": map[string]any{}}})
	}
	if err := behaviourRefusalRequest(keys); err != nil {
		t.Fatal(err)
	}
	for i := range keys {
		partial := append(append([]observe.Key(nil), keys[:i]...), keys[i+1:]...)
		if err := behaviourRefusalRequest(partial); err == nil {
			t.Fatalf("accepted missing %s", roles[i])
		}
	}
	if err := behaviourRefusalRequest([]observe.Key{keys[1], keys[3], keys[4]}); err != nil {
		t.Fatal(err)
	}
	// QT5: violating refusal runs have no positive control, other keys keep theirs.
	if behaviourFirstRepeat(true, keys[1]) != 0 || behaviourFirstRepeat(true, observe.Key{}) != -1 || behaviourFirstRepeat(false, observe.Key{}) != 0 {
		t.Fatal("unsafe repeat schedule")
	}
}

func TestBehaviourRecordingVersion(t *testing.T) {
	for _, row := range []struct {
		name    string
		key     observe.Key
		cut     bool
		version string
		kept    any
	}{
		{"legacy", observe.Key{"words": []any{"list"}}, false, "1.0", "YQ=="},
		{"legacy_cut", observe.Key{"words": []any{"list"}}, true, "1.0", nil},
		{"flag_uncut", observe.Key{"words": []any{"list", "--pql-no-such-flag-7b3e"}}, false, "1.0", "YQ=="},
		{"refusal_uncut", observe.Key{"refusal": map[string]any{}}, false, "1.1", "YQ=="},
		{"flag_cut", observe.Key{"words": []any{"list", "--pql-no-such-flag-7b3e"}}, true, "1.1", "YQ=="},
		{"long_cut", observe.Key{"words": []any{"list", strings.Repeat("a", 4096)}}, true, "1.1", "YQ=="},
		{"refusal_cut", observe.Key{"refusal": map[string]any{}}, true, "1.1", "YQ=="},
	} {
		t.Run(row.name, func(t *testing.T) {
			for _, name := range []string{"stdout", "stderr"} {
				run := observe.Run{}
				if name == "stdout" {
					run.Stdout = []byte("a")
					run.StdoutCut = row.cut
				} else {
					run.Stderr = []byte("a")
					run.StderrCut = row.cut
				}
				run.Details.Stdout.Kept = true
				run.Details.Stderr.Kept = true
				projected := behaviourProjectRun(row.key, run)
				invocations := []any{map[string]any{"key": row.key, "unconfined": nil, "confined": []map[string]any{projected}}}
				if got := behaviourVersion(invocations); got != row.version {
					t.Fatal(got)
				}
				stream := behaviourAs[map[string]any](projected[name])
				if stream["kept"] != row.kept {
					t.Fatal(stream)
				}
				if row.kept != nil {
					if _, err := base64.StdEncoding.DecodeString(behaviourAs[string](stream["kept"])); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func TestBehaviourLegacyProjection(t *testing.T) {
	projected := behaviourProjectRun(observe.Key{"words": []any{"list"}}, parityRun())
	if parityJSON(projected) != parityJSON(parityRecording(t, parityFixture)) {
		t.Fatal("legacy projection changed")
	}
}

func TestBehaviourRefusalComparison(t *testing.T) {
	fixture := `{"invocations":[{"key":{"words":["list"],"refusal":{"command":["remove"],"role":"read_first","env":{}}},"unconfined":null,"confined":[` + strings.TrimSuffix(strings.Repeat(parityFixture+",", 5), ",") + `]}]}`
	a, b := parityRecording(t, fixture), parityRecording(t, fixture)
	if differences, _ := behaviourCompare(a, b); len(differences) != 0 {
		t.Fatal(differences)
	}
	inv := behaviourAs[map[string]any](behaviourAs[[]any](b["invocations"])[0])
	key := behaviourAs[map[string]any](inv["key"])
	behaviourAs[map[string]any](key["refusal"])["role"] = "read_last"
	if differences, _ := behaviourCompare(a, b); len(differences) != 2 {
		t.Fatal("refusal roles collapsed", differences)
	}
}
