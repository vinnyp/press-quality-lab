//go:build scripted

package main_test

import (
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// Steering uses fresh homes, rather than reusing a prior trial's replaced home.
func TestSteeringGradeReplacedHome(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	var baseline map[string]any
	for _, replace := range []bool{false, true} {
		f := newSteeringRunFixture(t, engine, binary, []int{15}, 0, false)
		victim := t.TempDir()
		kept := filepath.Join(victim, "kept")
		if err := os.WriteFile(kept, []byte("synthetic victim"), 0751); err != nil {
			t.Fatal(err)
		}
		mark := filepath.Join(t.TempDir(), "replacements")
		if replace {
			quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
			script := "#!/bin/sh\nset -eu\ncd /\nmv \"$HOME\" \"$HOME-original\"\nln -s " + quote(victim) + " \"$HOME\"\nprintf 'swapped\\n' >> " + quote(mark) + "\nexec " + quote(binary) + " \"$@\"\n"
			if err := testexecfile.WriteFile(filepath.Join(filepath.Dir(f.path), "bin", "subject"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
		}
		code, out, _, _ := f.run(t, "5.78", true)
		if code != 0 {
			t.Fatalf("grade: %d %s", code, out)
		}
		launches, err := f.trials.Launches(f.path)
		if err != nil {
			t.Fatal(err)
		}
		if len(launches) != 16 || launches[15].Observation == nil || launches[15].Observation.Outcome != "held" {
			t.Fatalf("trial result: %+v", launches)
		}
		checks := map[string]any{}
		for _, v := range liveArray(steeringJSON(t, out)["checks"]) {
			row := liveObject(v)
			checks[liveString(row["id"])] = row
		}
		own, err := steeringPromptID("find-listing")
		if err != nil {
			t.Fatal(err)
		}
		if row := liveObject(checks[own]); row["result"] != "held_crediting" || row["reason"] != nil {
			t.Fatalf("check %s: %v", own, row)
		}
		if !replace {
			baseline = checks
			continue
		}
		if !reflect.DeepEqual(baseline, checks) {
			t.Fatalf("checks changed: %v -> %v", baseline, checks)
		}
		swaps, err := os.ReadFile(mark)
		if err != nil || strings.Count(string(swaps), "swapped") < 2 {
			t.Fatalf("discovery and trial homes not swapped: %q %v", swaps, err)
		}
		entries, err := os.ReadDir(victim)
		if err != nil || len(entries) != 1 || entries[0].Name() != "kept" {
			t.Fatalf("victim listing: %v %v", entries, err)
		}
		info, err := os.Stat(kept)
		if err != nil || info.Mode().Perm() != 0751 {
			t.Fatal("victim mode changed")
		}
		data, err := os.ReadFile(kept)
		if err != nil || string(data) != "synthetic victim" {
			t.Fatalf("victim bytes: %q %v", data, err)
		}
	}
}
