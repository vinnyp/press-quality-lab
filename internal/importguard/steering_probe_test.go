package importguard

import (
	"go/build"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func probeSourceProblems(path, source string) []string {
	inside := strings.HasPrefix(path, "internal/steeringprobe/")
	tagged := false
	for _, line := range strings.Split(source, "\n") {
		if strings.HasPrefix(line, "//go:build ") && strings.Contains(line, "steering_probe") {
			tagged = true
		}
	}
	if inside && !(strings.HasPrefix(source, "//go:build steering_probe\n") || strings.HasPrefix(source, "//go:build steering_probe && !scripted\n")) {
		return []string{path + ": steering probe build constraint required"}
	}
	if tagged && !inside && path != "internal/unconfined/relay_probe.go" {
		return []string{path + ": steering probe tag outside allowed paths"}
	}
	return nil
}
func TestProbeSourceBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, path, source string
		want               []string
	}{
		{"Tagged", "internal/steeringprobe/probe.go", "//go:build steering_probe\n\npackage probe", nil},
		{"Missing", "internal/steeringprobe/probe.go", "package probe", []string{"internal/steeringprobe/probe.go: steering probe build constraint required"}},
		{"Outside", "internal/other/probe.go", "//go:build steering_probe\n\npackage probe", []string{"internal/other/probe.go: steering probe tag outside allowed paths"}},
		{"Relay", "internal/unconfined/relay_probe.go", "//go:build steering_probe && !scripted\n\npackage unconfined", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := probeSourceProblems(tc.path, tc.source); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
	root := t.TempDir()
	dir := filepath.Join(root, "cmd", "probe")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nimport _ \""+module+"/internal/steeringprobe\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := sourceProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"cmd/probe/main.go: forbidden steering probe import"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}
func TestProbeConstructorSelection(t *testing.T) {
	for _, target := range []string{"linux", "darwin"} {
		for _, tags := range [][]string{nil, {"scripted"}, {"steering_probe"}, {"steering_probe", "scripted"}} {
			c := build.Default
			c.GOOS = target
			c.GOARCH = "arm64"
			c.CgoEnabled = false
			c.BuildTags = tags
			selected, err := c.MatchFile("../unconfined", "relay_probe.go")
			if err != nil {
				t.Fatal(err)
			}
			want := reflect.DeepEqual(tags, []string{"steering_probe"})
			if selected != want {
				t.Fatalf("%s %v constructor selected=%v want %v", target, tags, selected, want)
			}
		}
	}
}

// The gate runs the probe's offline tests with every PQL_PROBE_ variable cleared,
// so no caller environment can switch on a paid trial through the gate.
func TestProbeGateRunsOfflineTests(t *testing.T) {
	data, err := os.ReadFile("../../gate.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"go vet -tags=steering_probe ./...", "staticcheck -tags=steering_probe ./...", "errcheck -tags steering_probe -blank -asserts ./...", "go test -count=1 -tags=steering_probe ./internal/steeringprobe/...", "done < <(compgen -e PQL_PROBE_)\n", "unset \"$name\"", "step test-steering-probe test_steering_probe"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("probe gate missing %s", want)
		}
	}
}

func TestProbeFilesystemException(t *testing.T) {
	for _, row := range []struct {
		name, path, call string
		allowed          bool
	}{
		{"Cleanup", "steeringprobe/launch.go", "RemoveAll", true},
		{"Ancestor", "steeringprobe/launch.go", "Lstat", true},
		{"OpenRefused", "steeringprobe/launch.go", "Open", false},
		{"OtherCleanupRefused", "steeringprobe/other.go", "RemoveAll", false},
		{"OtherAncestorRefused", "steeringprobe/other.go", "Lstat", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := filesystemProblems(row.path, "package probe\nimport \"os\"\nvar call=os."+row.call+"\n")
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			if !row.allowed {
				want = []string{row.path + ": forbidden os." + row.call}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v want %v", got, want)
			}
		})
	}
}
