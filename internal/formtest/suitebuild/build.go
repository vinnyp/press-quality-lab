// Package suitebuild builds tracked package directories for test evidence.
package suitebuild

import (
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
	return "./" + filepath.ToSlash(rel), nil
}

// Build builds one repository package, inheriting the calling process's environment.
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
	return buildAt(root, pkgDir, tags, out, nil)
}

// OverlayName is the file name a runner-owned extra source takes in the package
// BuildWithFile builds. It sorts after the package's own files, so its init
// functions run after theirs.
const OverlayName = "zz_runner_overlay.go"

// BuildWithFile builds one repository package with one extra source file added
// through Go's build overlay. The file appears in the package directory under
// OverlayName; nothing on disk in the package changes, so the package's own
// sources are the ones any digest check read. A package that already has a file
// of that name is refused.
func BuildWithFile(t testing.TB, pkgDir, tags, out, extra string) {
	t.Helper()
	root, err := repository()
	if err != nil {
		t.Fatal(err)
	}
	if err := buildWithFile(root, pkgDir, tags, out, extra); err != nil {
		t.Fatal(err)
	}
}

func buildWithFile(root, pkgDir, tags, out, extra string) (resultErr error) {
	pkg, err := packagePath(root, pkgDir)
	if err != nil {
		return err
	}
	extra, err = filepath.Abs(extra)
	if err != nil {
		return err
	}
	if info, err := os.Stat(extra); err != nil {
		return err
	} else if !info.Mode().IsRegular() {
		return fmt.Errorf("overlay source is not a regular file")
	}
	virtual := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(pkg, "./")), OverlayName)
	if _, err := os.Lstat(virtual); err == nil {
		return fmt.Errorf("package already has %s", OverlayName)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "pql-suite-overlay-*")
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, os.RemoveAll(dir)) }()
	config, err := json.Marshal(map[string]map[string]string{"Replace": {virtual: extra}})
	if err != nil {
		return err
	}
	file := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(file, config, 0600); err != nil {
		return err
	}
	_, err = runGo(root, nil, "build", "-overlay", file, "-tags", tags, "-o", out, pkg)
	return err
}

// BuildAt builds from an explicitly prepared repository.
// Release tests use a clean, committed snapshot to exercise VCS release checks.
func BuildAt(t testing.TB, root, pkgDir, tags, out string, env []string) {
	t.Helper()
	if !filepath.IsAbs(root) {
		t.Fatal("build repository must be absolute")
	}
	if err := buildAt(root, pkgDir, tags, out, env); err != nil {
		t.Fatal(err)
	}
}

// Env reads a Go setting through the same command boundary as builds.
func Env(t testing.TB, name string) string {
	t.Helper()
	root, err := repository()
	if err != nil {
		t.Fatal(err)
	}
	data, err := runGo(root, nil, "env", name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

func buildAt(root, pkgDir, tags, out string, env []string) error {
	pkg, err := packagePath(root, pkgDir)
	if err != nil {
		return err
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return err
	}
	if _, err := runGo(root, env, "build", "-tags", tags, "-o", out, pkg); err != nil {
		return err
	}
	return nil
}

// RecordingEnv selects the sources of the build a behaviour recording was made
// from. Recordings are made on macOS, and a form may have a source file for it.
func RecordingEnv() []string {
	return append(os.Environ(), "GOOS=darwin", "GOARCH=arm64")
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

// A Go child started this way keeps the first copy of each environment key;
// resolve duplicates before checking flags, with the last copy winning.
func runGo(root string, env []string, args ...string) (data []byte, resultErr error) {
	if env == nil {
		env = os.Environ()
	}
	env = dedupEnv(env)
	return runProgram(root, env, "go", args...)
}

// runProgram resolves duplicate environment keys with the last copy winning,
// because a Go child started through os.StartProcess keeps the first copy.
func runProgram(root string, env []string, name string, args ...string) (data []byte, resultErr error) {
	if env == nil {
		env = os.Environ()
	}
	env = dedupEnv(env)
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

// dedupEnv keeps the last entry for each key in original relative order.
func dedupEnv(env []string) []string {
	result := make([]string, 0, len(env))
	seen := make(map[string]bool, len(env))
	for i := len(env) - 1; i >= 0; i-- {
		kv := env[i]
		if kv == "" {
			continue
		}
		equals := strings.Index(kv, "=")
		if equals == 0 {
			equals = strings.Index(kv[1:], "=") + 1
		}
		if equals >= 0 {
			key := kv[:equals]
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		result = append(result, kv)
	}
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result
}

// BuildSteeringCorpus builds the scripted corpus fixture without source overlays.
func BuildSteeringCorpus(t testing.TB, out string) {
	t.Helper()
	if err := buildSteeringCorpus(t.TempDir(), out); err != nil {
		t.Fatal(err)
	}
}

func buildSteeringCorpus(dir, out string) error {
	root, err := repository()
	if err != nil {
		return err
	}
	output, err := runGo(root, nil, "build", "-tags", "scripted", "-o", out, "./cmd/pql")
	if err != nil {
		return fmt.Errorf("build corpus clock: %w: %s", err, output)
	}
	return nil
}
