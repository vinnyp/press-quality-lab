package kitpath

import (
	"os"
	"strings"
	"testing"
)

func TestCertifiedScriptKitPath(t *testing.T) {
	data, err := os.ReadFile("../../scripts/certified-kitpath.txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != Certified {
		t.Fatalf("script certified kit differs: %s", data)
	}
}
