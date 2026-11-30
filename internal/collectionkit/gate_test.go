package collectionkit

import (
	"os"
	"os/exec"
	"testing"
)

func TestScriptedGateControls(t *testing.T) {
	cmd := exec.Command("python3", "-I", "-B", "../../scripts/test_collection_gate.py")
	cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", output, err)
	}
}
