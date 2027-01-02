package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// QH8 runs absolute system computations in place. Inspect copies as well as
// output: macOS can kill a copied system executable before it prints anything.
func TestSeededSystemComputationInPlace(t *testing.T) {
	for _, row := range []struct {
		name, executable string
		args             plan.Array
		output           string
	}{
		{"Bin", "/bin/sh", plan.Array{"-c", `printf '%s' "$0"`}, ""},
		{"UsrBin", "/usr/bin/printf", plan.Array{"17"}, "17"},
	} {
		t.Run(row.name, func(t *testing.T) {
			s, _, spec := offlineTestSource(t, "exit 0", "")
			argv := append(plan.Array{row.executable}, row.args...)
			spec.CheckID = "system_compute"
			s.resolver.Planned.Plan.Checks = []plan.Check{{ID: spec.CheckID, Preimage: plan.Object{"expected": plan.Object{"computation": plan.Object{"argv": argv, "files": plan.Object{}}}}}}
			offlineTestControls(t, s)
			original, err := os.ReadFile(row.executable)
			if err != nil {
				t.Fatal(err)
			}
			copies := 0
			s.workspace.PathCreated = func(path string) {
				if filepath.Base(path) != "copy" {
					return
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Equal(data, original) {
					copies++
				}
			}
			got, err := s.Observe(observe.Key{"computation": argv}, spec)
			if copies != 0 {
				t.Fatalf("QH8 system computation copied: source=%s copies=%d", row.executable, copies)
			}
			if err != nil {
				t.Fatal(err)
			}
			want := row.output
			if want == "" {
				want, err = filepath.EvalSymlinks(row.executable)
				if err != nil {
					t.Fatal(err)
				}
			}
			if got.End.Code != 0 || got.End.Signal != 0 || got.Markers.CouldNotStart || string(got.Stdout) != want {
				t.Fatalf("system computation output=%q expected=%q run=%+v", got.Stdout, want, got)
			}
		})
	}
}
