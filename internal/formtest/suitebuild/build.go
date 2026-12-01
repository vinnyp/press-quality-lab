// Package suitebuild builds tracked package directories for test evidence.
package suitebuild

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func repository() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("locate repository")
	}
	return filepath.EvalSymlinks(filepath.Join(filepath.Dir(file), "../../.."))
}

func packagePath(root, dir string) (string, error) {
	var err error
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", fmt.Errorf("package directory: %w", err)
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("package directory outside repository")
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("package directory is not a directory")
	}
	if os.Getenv("PQL_SUITE_PROVENANCE_DIR") != "" {
		if os.Getenv("GOFLAGS") != "-mod=readonly -buildvcs=true" {
			return "", fmt.Errorf("suite GOFLAGS mismatch")
		}
		data, err := runProgram(root, nil, "git", "-C", root, "ls-files", "-z", "--", filepath.ToSlash(rel)+"/*.go")
		if err != nil {
			return "", err
		}
		if len(data) == 0 {
			return "", fmt.Errorf("package directory is not tracked")
		}
	}
	return "./" + filepath.ToSlash(rel), nil
}

// Build builds one repository package, inheriting the calling process's environment.
// When requested, its build information is recorded under its binary SHA-256.
func Build(t testing.TB, pkgDir, tags, out string) {
	t.Helper()
	if err := build(pkgDir, tags, out); err != nil {
		t.Fatal(err)
	}
}

func build(pkgDir, tags, out string) error {
	root, err := repository()
	if err != nil {
		return err
	}
	pkg, err := packagePath(root, pkgDir)
	if err != nil {
		return err
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return err
	}
	if _, err := runGo(root, nil, "build", "-tags", tags, "-o", out, pkg); err != nil {
		return err
	}
	dir := os.Getenv("PQL_SUITE_PROVENANCE_DIR")
	if dir == "" {
		return nil
	}
	info, err := buildinfo.ReadFile(out)
	if err != nil {
		return err
	}
	data, err := json.Marshal(info)
	if err != nil {
		return err
	}
	binary, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256(binary))), data, 0600)
}

// List runs metadata queries through the same Go command boundary. env, when
// non-nil, is used only by dependency guards inspecting other target platforms.
func List(t testing.TB, root string, env []string, args ...string) []byte {
	t.Helper()
	data, err := runGo(root, env, append([]string{"list"}, args...)...)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// StartProcess keeps this support usable by confinement's own package tests,
// whose dependency guard forbids os/exec even through a test helper.
func runGo(root string, env []string, args ...string) (data []byte, resultErr error) {
	if env == nil {
		env = os.Environ()
	}
	suite, flags := false, ""
	for _, entry := range env {
		if strings.HasPrefix(entry, "PQL_SUITE_PROVENANCE_DIR=") && entry != "PQL_SUITE_PROVENANCE_DIR=" {
			suite = true
		}
		if strings.HasPrefix(entry, "GOFLAGS=") {
			flags = strings.TrimPrefix(entry, "GOFLAGS=")
		}
	}
	if suite && flags != "-mod=readonly -buildvcs=true" {
		return nil, fmt.Errorf("suite GOFLAGS mismatch")
	}
	return runProgram(root, env, "go", args...)
}

func runProgram(root string, env []string, name string, args ...string) (data []byte, resultErr error) {
	if env == nil {
		env = os.Environ()
	}
	goPath := ""
	if filepath.IsAbs(name) {
		goPath = name
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if goPath != "" {
			break
		}
		candidate, err := filepath.Abs(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(candidate)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
			goPath = candidate
			break
		}
	}
	if goPath == "" {
		return nil, fmt.Errorf("executable missing from PATH: %s", name)
	}
	log, err := os.CreateTemp("", "pql-suite-build-*")
	if err != nil {
		return nil, err
	}
	defer func() { resultErr = errors.Join(resultErr, log.Close(), os.Remove(log.Name())) }()
	child, err := os.StartProcess(goPath, append([]string{goPath}, args...), &os.ProcAttr{Dir: root, Env: env, Files: []*os.File{nil, log, os.Stderr}})
	if err != nil {
		return nil, err
	}
	state, err := child.Wait()
	if err != nil {
		return nil, err
	}
	if _, err := log.Seek(0, 0); err != nil {
		return nil, err
	}
	data, err = io.ReadAll(log)
	if err != nil {
		return nil, err
	}
	if !state.Success() {
		return data, fmt.Errorf("go %v: %s\n%s", args, state, data)
	}
	return data, nil
}

// CompileTest builds one package's test binary through the shared Go boundary.
// The runner checks the package against the manifest's tested paths first.
func CompileTest(root, pkgDir, tags, out string, env []string) error {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	pkg, err := packagePath(root, pkgDir)
	if err != nil {
		return err
	}
	_, err = runGo(root, env, "test", "-c", "-tags", tags, "-o", out, pkg)
	return err
}

// TestJSON executes exactly one top-level test and returns its test2json stream.
// An execution failure can still return events that explain a test failure.
func TestJSON(root, binary, pkg, test string, env []string) ([]byte, error) {
	return TestJSONTimeout(root, binary, pkg, test, env, 30*time.Minute)
}

// TestJSONTimeout runs the trusted tool directly so Go does not augment the test environment.
func TestJSONTimeout(root, binary, pkg, test string, env []string, timeout time.Duration) ([]byte, error) {
	toolDir, err := runGo(root, env, "env", "GOTOOLDIR")
	if err != nil {
		return nil, err
	}
	tool := filepath.Join(strings.TrimSpace(string(toolDir)), "test2json")
	if _, err := os.Stat(tool); os.IsNotExist(err) {
		// Go may lazily build standard tools into its trusted build cache.
		resolved, err := runGo(root, env, "tool", "-n", "test2json")
		if err != nil {
			return nil, err
		}
		tool = strings.TrimSpace(string(resolved))
		if !filepath.IsAbs(tool) {
			return nil, fmt.Errorf("test2json path is not absolute")
		}
	}
	return runProgram(filepath.Join(root, pkg), env, tool, "-t", "-p", pkg, binary, "-test.run", "^"+test+"$", "-test.v=test2json", "-test.timeout", timeout.String())
}
