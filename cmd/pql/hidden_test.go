package main

import (
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func buildPQL(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "pql")
	CachedPackageBuild(t, "cmd/pql", "", binary)
	return binary
}
func TestHiddenProtocol(t *testing.T) {
	binary := buildPQL(t)
	witness := filepath.Join(t.TempDir(), "ran")
	program := filepath.Join(t.TempDir(), "subject")
	if err := testexecfile.WriteFile(program, []byte("#!/bin/sh\nprintf ran > '"+witness+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	// Verify the witness itself before using its absence to prove no launch.
	if output, err := exec.Command(program).CombinedOutput(); err != nil || len(output) != 0 {
		t.Fatalf("witness control: %v %q", err, output)
	}
	if data, err := os.ReadFile(witness); err != nil || string(data) != "ran" {
		t.Fatalf("witness control: %q %v", data, err)
	}
	if err := os.Remove(witness); err != nil {
		t.Fatal(err)
	}
	for i, args := range [][]string{
		{"__pql_census", "exec"},
		{"__pql_selftest", "clean", witness, "unused"},
		{"__pql_decoy"},
		{"__pql_selftest"},
		{"__pql_selftest", "clean", "target"},
		{"__pql_selftest", "clean", "target", "1", "extra"},
		{"__pql_selftest", "signal", "target", "0"},
		{"__pql_selftest", "signal", "target", "-1"},
		{"__pql_selftest", "signal", "target", "x"},
		{"__pql_decoy", "extra"},
		{"__pql_launcher", strings.Repeat("0", 64), program, "[]", "[]"},
		{"__pql_fast", strings.Repeat("0", 64)},
		{"__pql_launcher", strings.Repeat("0", 64), "program", "[\"\xff\"]", "[]"}, {"__pql_unknown"}, {"__pql_unknown", strings.Repeat("a", 64), "program", "[]", "[]"}, {"__pql_fast", strings.Repeat("a", 63)}, {"__pql_fast", strings.Repeat("A", 64)}, {"__pql_fast", strings.Repeat("g", 64)}, {"__pql_fast"}, {"__pql_launcher"}, {"__pql_fast", strings.Repeat("0", 64), "extra"}, {"__pql_launcher", strings.Repeat("0", 64), "program", "invalid-json", "[]"},
		{"__pql_launcher", strings.Repeat("0", 64), "program", "[]", "invalid-json"},
		{"__pql_launcher", strings.Repeat("0", 64), "program", `["\u0000"]`, "[]"},
		{"__pql_launcher", strings.Repeat("0", 64), "program", "[]", `["A=\u0000"]`},
		{"__pql_launcher", strings.Repeat("0", 64), "program", "[]", "[\"A=\xff\"]"}} {
		t.Run(fmt.Sprintf("Row%d", i), func(t *testing.T) {
			cmd := exec.Command(binary, args...)
			b, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 64 || len(b) != 0 {
				t.Fatalf("args %v: exit=%v output=%q", args, err, b)
			}
			if _, err := os.Stat(witness); !os.IsNotExist(err) {
				t.Fatalf("removed mode ran: %v", err)
			}
		})
	}
}
func TestLauncherInitialisation(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("initialisation baseline is for linux/amd64")
	}
	cmd := exec.Command(buildPQL(t), "__pql_launcher", strings.Repeat("0", 64), "/nonexistent", "[]", "[]")
	cmd.Env = []string{"GODEBUG=inittrace=1"}
	b, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 64 {
		t.Fatalf("removed launcher: %v %s", err, b)
	}
	var packages []string
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "init ") {
			packages = append(packages, strings.Fields(line)[1])
		}
	}
	if strings.Join(linuxInitialisationList(t), "\n") != strings.Join(packages, "\n") {
		t.Fatalf("launcher initialisation changed: %q", packages)
	}
}

func builderEnvironment() []string {
	var env []string
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "GOFLAGS=") {
			env = append(env, value)
		}
	}
	return append(env, "GOFLAGS=-mod=readonly")
}

func TestBuilderEnvironment(t *testing.T) {
	t.Setenv("GOFLAGS", "-tags=scripted")
	var flags []string
	for _, entry := range builderEnvironment() {
		if strings.HasPrefix(entry, "GOFLAGS=") {
			flags = append(flags, entry)
		}
	}
	if len(flags) != 1 || flags[0] != "GOFLAGS=-mod=readonly" {
		t.Fatalf("builder inherited GOFLAGS: %q", flags)
	}

	// An unset Go cache must keep its original location when fixture HOME changes.
	t.Setenv("GOMODCACHE", "")
	t.Setenv("GOCACHE", "")
	beforeMod := suitebuild.Env(t, "GOMODCACHE")
	beforeBuild := suitebuild.Env(t, "GOCACHE")
	preserveBuildCaches(t)
	originalHome := os.Getenv("HOME")
	t.Setenv("HOME", t.TempDir())
	if os.Getenv("GOMODCACHE") != beforeMod || os.Getenv("GOCACHE") != beforeBuild {
		t.Fatal("Go caches were not exported before fixture HOME changed")
	}
	// Keep Go's own telemetry out of the short-lived fixture home.
	t.Setenv("HOME", originalHome)

	// A caller may damage its own fixture without damaging a later cached build.
	first := buildPQL(t)
	second := filepath.Join(t.TempDir(), "nested", "pql")
	CachedPackageBuild(t, "cmd/pql", "", second)
	if first == second {
		t.Fatal("test builds share their mutable output path")
	}
	if err := testexecfile.WriteFile(first, []byte("damaged fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(second, "--help").CombinedOutput()
	if err != nil || !strings.Contains(string(output), "Usage:") {
		t.Fatalf("private cached executable: %v %s", err, output)
	}
	third := buildPQL(t)
	output, err = exec.Command(third, "--help").CombinedOutput()
	if err != nil || !strings.Contains(string(output), "Usage:") {
		t.Fatalf("cached build was changed by a caller: %v %s", err, output)
	}
}
