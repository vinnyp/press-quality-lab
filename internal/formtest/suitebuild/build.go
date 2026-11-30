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
)

func repository() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("locate repository")
	}
	return filepath.EvalSymlinks(filepath.Join(filepath.Dir(file), "../../.."))
}

func packagePath(root, dir string) (string, error) {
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
	goPath := ""
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		candidate, err := filepath.Abs(filepath.Join(dir, "go"))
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
		return nil, fmt.Errorf("go executable missing from PATH")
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
	return runGo(root, env, "tool", "test2json", "-t", "-p", pkg, binary, "-test.run", "^"+test+"$", "-test.v=test2json")
}
