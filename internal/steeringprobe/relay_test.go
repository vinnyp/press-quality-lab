//go:build steering_probe && !scripted

package steeringprobe

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(cwd, binary)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ name, path, detail string }{
		{"Symlink", alias, "resolved pql-relay path required"},
		{"Relative", relative, "absolute pql-relay path required"},
		{"WrongName", other, "absolute pql-relay path required"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := unconfined.CheckProbeRelay(workspace, row.path)
			assertRelayRefusal(t, err, row.detail)
		})
	}
	t.Run("Permissions", func(t *testing.T) {
		if err := os.Chmod(binary, 0777); err != nil {
			t.Fatal(err)
		}
		_, err = unconfined.CheckProbeRelay(workspace, binary)
		assertRelayRefusal(t, err, "relay permissions")
	})
}
func assertRelayRefusal(t *testing.T, err error, detail string) {
	t.Helper()
	var refusal *unconfined.RelayRefusal
	if !errors.As(err, &refusal) || refusal.Cause != "relay_unusable" || !strings.Contains(refusal.Err.Error(), detail) {
		t.Fatalf("relay refusal = %v; want relay_unusable %q", err, detail)
	}
}
