package standing_test

import (
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QR17: code-checkable part of the rule.
func TestKitDigests(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(kitpath.Resolve(".", kitpath.Certified), "suite/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != standing.ActiveManifestSHA256 {
		t.Fatalf("manifest %s", got)
	}
	// Render exactly one instance of each variable grant, then restore QR18's placeholders.
	for _, r := range []struct {
		name        string
		computation bool
		want        string
	}{{"Subject", false, standing.SubjectProfileSHA256}, {"Computation", true, standing.ComputationProfileSHA256}} {
		t.Run(r.name, func(t *testing.T) {
			paths := confine.Paths{Values: map[string]string{}}
			dir := t.TempDir()
			for _, name := range strings.Fields("ROOT RUNTIME VOLUME HOME LAUNCHER BIN LAUNCHER_PARENT BIN_PARENT TRACE_DEVICE NULL_DEVICE RANDOM_DEVICE ZERO_DEVICE STDOUT_DEVICE STDERR_DEVICE ZONEFILE ZONE_RULES SERVICES PROTOCOLS PLANTED") {
				paths.Values[name] = dir
			}
			if r.computation {
				for _, name := range strings.Fields("BIN_DIR USR_BIN_DIR TTY_DEVICE SUBJECT SUBJECT_COPY") {
					paths.Values[name] = dir
				}
				paths.Declared = []string{dir}
				paths.Seed = []string{dir}
			} else {
				paths.PlantedDirs = []string{dir}
			}
			args, err := confine.Arguments(r.computation, false, paths, nil)
			if err != nil {
				t.Fatal(err)
			}
			profile := args[1]
			// QR18 removes the empty process slot rather than retaining its blank line.
			if !r.computation {
				profile = strings.Replace(profile, "\n\n; A user lookup:", "\n; A user lookup:", 1)
			}
			profile = strings.NewReplacer("PLANTED_DIR_1", "PLANTED_DIR_n", "DECLARED_1", "DECLARED_n", "SEED_1", "SEED_n").Replace(profile)
			if got := fmt.Sprintf("%x", sha256.Sum256([]byte(profile))); got != r.want {
				t.Fatalf("profile digest %s want %s", got, r.want)
			}
		})
	}
}
