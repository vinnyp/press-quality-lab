package importguard

import (
	"os"
	"strings"
	"testing"
)

func TestCheckPythonCommandsAreOffline(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	commands := 0
	networked := 0
	inDeps := false
	const dependencyCommand = "PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B -c 'import jsonschema, referencing'"
	for i, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "check_uv_deps() {" {
			inDeps = true
		} else if trimmed == "}" {
			inDeps = false
		}
		if !strings.Contains(line, "uv run ") {
			continue
		}
		commands++
		if inDeps {
			networked++
			if trimmed != dependencyCommand {
				t.Errorf("check.sh:%d: dependency command must fetch only pinned jsonschema==4.23.0", i+1)
			}
		} else if !strings.Contains(line, "uv run --offline ") {
			t.Errorf("check.sh:%d: uv command permits network access", i+1)
		}
	}
	if networked != 1 {
		t.Errorf("check_uv_deps: got %d uv commands, want exactly one pinned network fetch", networked)
	}
	if commands == 0 {
		t.Fatal("no Python commands checked")
	}
}
