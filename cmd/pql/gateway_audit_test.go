package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testGatewayEnvironmentAuditFlag(t *testing.T, enabled bool) {
	t.Helper()
	for _, name := range []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "names.json")
	err := gatewayHelper([]string{"--environment-names", path, "--socket", filepath.Join(t.TempDir(), "absent.sock"), "--token", "synthetic", "--build", "synthetic"}, strings.NewReader(""), &strings.Builder{})
	if enabled {
		raw, readErr := os.ReadFile(path)
		var names []string
		if readErr != nil || json.Unmarshal(raw, &names) != nil || len(names) == 0 || err == nil || strings.Contains(err.Error(), "flag provided but not defined") {
			t.Fatalf("audit flag: error %v read %v names %v", err, readErr, names)
		}
	} else {
		if err == nil || !strings.Contains(err.Error(), "flag provided but not defined: -environment-names") {
			t.Fatalf("released audit flag: %v", err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("audit file exists: %v", err)
		}
	}
}
