package confine

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestLauncherStart(t *testing.T) {
	// QH6; QH4: both profiles launch the private launcher with the fixed protocol form.
	if SandboxExec != "/usr/bin/sandbox-exec" {
		t.Fatalf("sandbox executable %q", SandboxExec)
	}
	for _, computation := range []bool{false, true} {
		paths := testPaths(t)
		if !computation {
			for _, name := range computationNames {
				delete(paths.Values, name)
			}
		}
		hidden, err := LauncherArgs("literal_marker", "/synthetic/program", []string{"literal_word"}, []string{"ONLY=value"})
		if err != nil {
			t.Fatal(err)
		}
		args, err := Arguments(computation, false, paths, hidden)
		if err != nil {
			t.Fatal(err)
		}
		launcher, err := filepath.EvalSymlinks(paths.Values["LAUNCHER"])
		if err != nil {
			t.Fatal(err)
		}
		want := []string{launcher, "__pql_launcher", "literal_marker", "/synthetic/program", `["literal_word"]`, `["ONLY=value"]`}
		if !slices.Equal(args[len(args)-len(want):], want) {
			t.Fatalf("launcher suffix %q", args)
		}
	}
}
