package confine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBehaviourOutput(t *testing.T) {
	// QT5: publishing needs five applied and agreeing runs, outside the repository, without replacement.
	root := t.TempDir()
	outside := t.TempDir()
	good := parityRecording(t, parityFixture)
	runs := []map[string]any{good, good, good, good, good}
	unapplied := parityRecording(t, strings.Replace(parityFixture, `"confinement":true`, `"confinement":false`, 1))
	path := filepath.Join(outside, "record.json")
	if err := behaviourWrite(root, path, []byte("record"), runs); err != nil {
		t.Fatal(err)
	}
	if err := behaviourWrite(root, path, []byte("replacement"), runs); err == nil {
		t.Fatal("overwrote output")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "record" {
		t.Fatal(string(b), err)
	}
	for _, row := range []struct {
		name   string
		runs   []map[string]any
		inside bool
		reason string
	}{
		{"inside", runs, true, "outside"},
		{"count", runs[:4], false, "five"},
		{"unapplied", []map[string]any{unapplied, unapplied, unapplied, unapplied, unapplied}, false, "confinement"},
		{"disagree", []map[string]any{parityRecording(t, strings.Replace(parityFixture, `"code":0`, `"code":1`, 1)), good, good, good, good}, false, "disagree"},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := outside
			if row.inside {
				dir = root
			}
			target := filepath.Join(dir, row.name+".json")
			err := behaviourWrite(root, target, []byte("bad"), row.runs)
			if err == nil || !strings.Contains(err.Error(), row.reason) {
				t.Error(err)
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Fatal("published refused recording", err)
			}
		})
	}
}

func TestBehaviourComparison(t *testing.T) {
	// QT5: a byte digest difference names its invocation; build facts are separate.
	a := parityRecording(t, `{"commit":"old","invocations":[{"key":{"words":["list"]},"unconfined":null,"confined":[`+parityFixture+`]}]}`)
	b := parityRecording(t, parityJSON(a))
	b["commit"] = "new"
	differences, metadata := behaviourCompare(a, b)
	if len(differences) != 0 || parityJSON(metadata) != `["commit"]` {
		t.Fatal(differences, metadata)
	}
	for _, field := range []string{"launcher_sha256", "subject_profile_sha256", "computation_profile_sha256", "system", "form_sha256"} {
		twin := parityRecording(t, parityJSON(a))
		twin[field] = "changed"
		differences, metadata := behaviourCompare(a, twin)
		if len(differences) != 0 || len(metadata) != 1 || metadata[0] != field {
			t.Fatal(field, differences, metadata)
		}
	}
	b = parityRecording(t, strings.Replace(parityJSON(b), `"sha256":"out"`, `"sha256":"changed"`, 1))
	differences, _ = behaviourCompare(a, b)
	if len(differences) != 1 || !strings.Contains(differences[0], `{"words":["list"]}`) {
		t.Fatal(differences)
	}
	b["invocations"] = []any{}
	differences, _ = behaviourCompare(a, b)
	if len(differences) != 1 || !strings.Contains(differences[0], "missing") {
		t.Fatal(differences)
	}

	base := `{"invocations":[{"key":{"words":["list"]},"unconfined":null,"confined":[` + parityFixture + `]}]}`
	for _, row := range []struct {
		name   string
		change func(map[string]any)
		want   string
	}{
		{"extra", func(r map[string]any) {
			r["invocations"] = append(behaviourAs[[]any](r["invocations"]), map[string]any{"key": map[string]any{"words": []any{"count"}}})
		}, `{"words":["count"]}: extra invocation`},
		{"unconfined", func(r map[string]any) {
			behaviourAs[map[string]any](behaviourAs[[]any](r["invocations"])[0])["unconfined"] = parityRecording(t, parityFixture)
		}, `{"words":["list"]}: behaviour differs`},
		{"confined_count", func(r map[string]any) {
			behaviourAs[map[string]any](behaviourAs[[]any](r["invocations"])[0])["confined"] = []any{}
		}, `{"words":["list"]}: behaviour differs`},
		{"store_control", func(r map[string]any) {
			behaviourAs[map[string]any](behaviourAs[map[string]any](behaviourAs[[]any](behaviourAs[map[string]any](behaviourAs[[]any](r["invocations"])[0])["confined"])[0])["home_changes"])["control_detected"] = true
		}, `{"words":["list"]}: behaviour differs`},
	} {
		t.Run(row.name, func(t *testing.T) {
			a, b := parityRecording(t, base), parityRecording(t, base)
			row.change(b)
			diff, _ := behaviourCompare(a, b)
			if parityJSON(diff) != parityJSON([]string{row.want}) {
				t.Fatal(diff)
			}
		})
	}
}
