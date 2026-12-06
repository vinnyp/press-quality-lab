package unconfined

import (
	"testing"
	"time"
)

func TestU16aFix4SystemPath(t *testing.T) {
	w := workspace(t)
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	source := Source{Workspace: w}
	for _, row := range []struct{ name, path string }{{"Canonical", "/usr/bin/printf"}, {"DotSegment", "/usr/bin/../bin/printf"}} {
		t.Run(row.name, func(t *testing.T) {
			got, err := source.Observe(Invocation{SystemExecutable: row.path, Args: []string{"guarded"}, Settings: Settings{Home: home}, Budget: Budget{Duration: 30 * time.Second}})
			if row.name == "Canonical" {
				if err != nil || got.ExitCode != 0 || string(got.Stdout) != "guarded" {
					t.Fatalf("%+v %v", got, err)
				}
			} else if err == nil || err.Error() != "system executable outside allowed directories" || got.PID != 0 {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
}
