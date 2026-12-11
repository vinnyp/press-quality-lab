//go:build steering_probe && !scripted

package steeringprobe

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestProbeRelayStaging(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "pql-relay")
	command := exec.Command("go", "build", "-tags=steering_probe", "-o", binary, "../../cmd/pql-relay")
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build synthetic relay: %v %s", err, out)
	}
	workspace, err := throwaway.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := workspace.Remove(); err != nil {
			t.Error(err)
		}
	}()
	relay, err := unconfined.CheckProbeRelay(workspace, binary)
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := relay.Changed(); err != nil || changed {
		t.Fatalf("staged copy changed: %v %v", changed, err)
	}
	if relay.Digest() == [32]byte{} {
		t.Fatal("empty digest")
	}
	other := filepath.Join(filepath.Dir(binary), "other-executable")
	if err := os.Link(binary, other); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "pql-relay")
	if err := os.Symlink(other, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := unconfined.CheckProbeRelay(workspace, alias); err == nil {
		t.Fatal("selected a sibling instead of the explicit relay")
	}
	if err := os.Chmod(binary, 0777); err != nil {
		t.Fatal(err)
	}
	if _, err := unconfined.CheckProbeRelay(workspace, binary); err == nil {
		t.Fatal("unsafe relay permissions accepted")
	}
}
