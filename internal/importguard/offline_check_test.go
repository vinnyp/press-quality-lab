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
	for i, line := range strings.Split(string(data), "\n") {
		if !strings.Contains(line, "uv run ") {
			continue
		}
		commands++
		if !strings.Contains(line, "uv run --offline ") {
			t.Errorf("check.sh:%d: uv command permits network access", i+1)
		}
	}
	if commands == 0 {
		t.Fatal("no Python commands checked")
	}
}
