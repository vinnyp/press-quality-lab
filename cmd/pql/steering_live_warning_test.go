package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
)

func TestLiveSteeringWarning(t *testing.T) {
	saved := collectionDependencies
	t.Cleanup(func() { collectionDependencies = saved })
	collectionDependencies = func(commandOptions) grade.Dependencies { return grade.Dependencies{} }
	for _, row := range []struct {
		name, agent string
		scope       []string
		want        string
	}{
		{"SteeringLive", "", []string{"steering"}, "Warning: in live, the subject and the computations run unconfined with the user's privileges and with the real key and Claude Code runs unconfined with your Claude credential, once for each trial."},
		{"MixedLive", "", []string{"conformance", "steering"}, "Warning: in live, the subject and the computations run unconfined with the user's privileges and with the real key and Claude Code runs unconfined with your Claude credential, once for each trial."},
		{"SteeringScripted", "scripted", []string{"steering"}, "Warning: in live, the subject and the computations run unconfined with the user's privileges and with the real key."},
		{"MixedScripted", "scripted", []string{"conformance", "steering"}, "Warning: in live, the subject and the computations run unconfined with the user's privileges and with the real key."},
		{"Conformance", "", []string{"conformance"}, "Warning: in live, the subject and the computations run unconfined with the user's privileges and with the real key."},
	} {
		t.Run(row.name, func(t *testing.T) {
			var diagnostic bytes.Buffer
			err := executeCollection(commandOptions{Mode: "live", Scope: row.scope, Agent: row.agent, SubjectFile: filepath.Join(t.TempDir(), "absent.json"), Output: io.Discard, Diagnostic: &diagnostic}, false)
			if err == nil {
				t.Fatal("missing subject unexpectedly collected")
			}
			lines := strings.Split(diagnostic.String(), "\n")
			if len(lines) < 2 || lines[1] != row.want {
				t.Fatalf("warning got %q want %q", lines, row.want)
			}
		})
	}
}
