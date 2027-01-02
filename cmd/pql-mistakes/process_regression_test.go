package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Link tools individually: uv can share a directory with go or git.
func toolsWithoutUV(t *testing.T, root string) string {
	t.Helper()
	for _, name := range []string{"go", "git", "sh", "mktemp"} {
		var source string
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			candidate := filepath.Join(dir, name)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0111 != 0 {
				source = candidate
				break
			}
		}
		if source == "" {
			t.Fatalf("tool missing: %s", name)
		}
		if err := os.Symlink(source, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestExecutorWithoutUV(t *testing.T) {
	root := scratch(t)
	path := toolsWithoutUV(t, root)
	t.Setenv("PATH", path)
	original := []string{"PATH=" + path, "HOME=" + testHome(t, filepath.Join(root, "caller")), "GOENV=off"}
	for _, explicit := range []bool{false, true} {
		env := append([]string(nil), original...)
		if explicit {
			env = append(env, "UV_CACHE_DIR="+filepath.Join(root, "cache"), "UV_PYTHON_INSTALL_DIR="+filepath.Join(root, "python"))
		}
		x, err := executorFromEnvironment(10*time.Second, env)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"UV_CACHE_DIR=", "UV_PYTHON_INSTALL_DIR="} {
			found := false
			for _, entry := range x.Env {
				if strings.HasPrefix(entry, key) {
					found = true
				}
			}
			if found != explicit {
				t.Fatalf("%s present=%v, explicit=%v", key, found, explicit)
			}
		}
		err = probeJSONSchema(x, root)
		if err == nil || !strings.Contains(err.Error(), "fetch it with the network on using uv run --with jsonschema==4.23.0 python -c \"import jsonschema\"") {
			t.Fatalf("missing uv did not reach dependency refusal: %v", err)
		}
	}
}

func TestExecutorUVFailure(t *testing.T) {
	for _, probe := range []string{"cache", "python"} {
		t.Run(probe, func(t *testing.T) {
			root := scratch(t)
			fakeUV(t, root, "exit 1\n")
			env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + testHome(t, filepath.Join(root, "caller")), "GOENV=off"}
			want := "uv cache:"
			if probe == "python" {
				env = append(env, "UV_CACHE_DIR="+filepath.Join(root, "cache"))
				want = "uv Python directory:"
			}
			if _, err := executorFromEnvironment(10*time.Second, env); err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Fatalf("failed uv probe accepted: %v", err)
			}
		})
	}
}

func TestWorkTelemetryOff(t *testing.T) {
	root := scratch(t)
	x := executor{Env: []string{"PATH=" + os.Getenv("PATH"), "GOENV=off", "GOTOOLCHAIN=local"}, Limit: 10 * time.Second}
	child, err := x.withWork(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, config := range []string{".config", "Library/Application Support"} {
		data, err := os.ReadFile(filepath.Join(root, "home", config, "go/telemetry/mode"))
		if err != nil || string(data) != "off" {
			t.Fatalf("telemetry mode %s: %q %v", config, data, err)
		}
	}
	out, err := child.command(root, "go", "env", "GOTELEMETRY")
	if err != nil || string(out) != "off\n" {
		t.Fatalf("child telemetry: %q %v", out, err)
	}
}

func TestRunWithoutUV(t *testing.T) {
	e := commandFixture(t)
	path := toolsWithoutUV(t, scratch(t))
	t.Setenv("PATH", path)
	setEnvironment(&e.X, "PATH", path)
	filtered := e.X.Env[:0]
	for _, entry := range e.X.Env {
		if !strings.HasPrefix(entry, "UV_CACHE_DIR=") && !strings.HasPrefix(entry, "UV_PYTHON_INSTALL_DIR=") {
			filtered = append(filtered, entry)
		}
	}
	e.X.Env = filtered
	out, err := e.X.command(e.Root, os.Args[0], "-test.run=^TestRunnerCommandHelper$", "--", "--throwaway-environment")
	if err == nil || !strings.Contains(string(out), "Refused: offline jsonschema==4.23.0 is missing; fetch it with the network on using uv run --with jsonschema==4.23.0 python -c \"import jsonschema\".") {
		t.Fatalf("real run without uv: %s %v", out, err)
	}
}
