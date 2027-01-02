package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type executor struct {
	Context context.Context
	Env     []string
	Limit   time.Duration
}

func (x executor) command(dir string, args ...string) ([]byte, error) {
	parent := x.Context
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, x.Limit)
	defer cancel()
	command := exec.CommandContext(ctx, args[0], args[1:]...)
	command.Dir = dir
	command.Env = x.Env
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error {
		err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
	command.WaitDelay = time.Second
	out, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return out, fmt.Errorf("time limit: %w", ctx.Err())
	}
	return out, err
}
func (x executor) git(root string, args ...string) ([]byte, error) {
	if root == "" || !filepath.IsAbs(root) {
		return nil, fmt.Errorf("git root must be absolute and nonempty")
	}
	all := []string{"git", "-C", root, "-c", "user.name=Synthetic Builder", "-c", "user.email=builder@users.noreply.github.com"}
	return x.command(root, append(all, args...)...)
}
func (x executor) goCommand(root string, j job, args ...string) ([]byte, error) {
	child := x
	child.Env = append([]string(nil), x.Env...)
	for k, v := range j.Environment {
		child.Env = environmentWith(child.Env, k, v)
	}
	command := []string{"go"}
	if j.UV {
		command = []string{"uv", "run", "--offline", "--with", "jsonschema==4.23.0", "--", "go"}
	}
	return child.command(root, append(command, args...)...)
}
func (x executor) withWork(work string, processors int) (executor, error) {
	child := x
	child.Env = append([]string(nil), x.Env...)
	for _, dir := range []string{"home", "tmp", "baselines", "corpus/conformance", "corpus/steering"} {
		if err := os.MkdirAll(filepath.Join(work, dir), 0700); err != nil {
			return child, err
		}
	}
	for _, config := range []string{".config", "Library/Application Support"} {
		mode := filepath.Join(work, "home", config, "go/telemetry/mode")
		if err := os.MkdirAll(filepath.Dir(mode), 0700); err != nil {
			return child, err
		}
		if err := os.WriteFile(mode, []byte("off"), 0600); err != nil {
			return child, err
		}
	}
	child.Env = environmentWith(child.Env, "HOME", filepath.Join(work, "home"))
	child.Env = environmentWith(child.Env, "TMPDIR", filepath.Join(work, "tmp"))
	child.Env = environmentWith(child.Env, "GOMAXPROCS", strconv.Itoa(processors))
	return child, nil
}

func executorFromEnvironment(limit time.Duration, original []string) (executor, error) {
	return executorWithContext(context.Background(), limit, original)
}
func executorWithContext(ctx context.Context, limit time.Duration, original []string) (executor, error) {
	value := func(key string) string {
		result := ""
		for _, entry := range original {
			if k, v, ok := strings.Cut(entry, "="); ok && k == key {
				result = v
			}
		}
		return result
	}
	// Locate effective caches before dropping user Go configuration or replacing
	// HOME. Only these read-only probes receive the original environment.
	probe := executor{Context: ctx, Env: environmentWith(original, "GOTOOLCHAIN", "local"), Limit: limit}
	seed := executor{Context: ctx, Env: []string{"PATH=" + value("PATH"), "HOME=" + value("HOME"), "GOTOOLCHAIN=local", "GOENV=off", "GOWORK=off"}, Limit: limit}
	out, err := probe.command(".", "go", "env", "-json", "GOCACHE", "GOMODCACHE")
	if err != nil {
		return seed, fmt.Errorf("go caches: %s: %w", out, err)
	}
	var caches struct{ GOCACHE, GOMODCACHE string }
	if err := json.Unmarshal(out, &caches); err != nil {
		return seed, err
	}
	if caches.GOCACHE == "" || caches.GOMODCACHE == "" {
		return seed, fmt.Errorf("go cache paths missing")
	}
	uvCache := value("UV_CACHE_DIR")
	if uvCache == "" {
		out, err = probe.command(".", "uv", "cache", "dir")
		if err != nil && !errors.Is(err, exec.ErrNotFound) {
			return seed, fmt.Errorf("uv cache: %w", err)
		}
		uvCache = strings.TrimSpace(string(out))
	}
	if uvCache != "" {
		uvCache, err = filepath.Abs(uvCache)
		if err != nil {
			return seed, err
		}
		seed.Env = append(seed.Env, "UV_CACHE_DIR="+uvCache)
	}
	pythonDir := value("UV_PYTHON_INSTALL_DIR")
	if pythonDir == "" {
		out, err = probe.command(".", "uv", "python", "dir")
		if err != nil && !errors.Is(err, exec.ErrNotFound) {
			return seed, fmt.Errorf("uv Python directory: %w", err)
		}
		pythonDir = strings.TrimSpace(string(out))
	}
	if pythonDir != "" {
		pythonDir, err = filepath.Abs(pythonDir)
		if err != nil {
			return seed, err
		}
		seed.Env = append(seed.Env, "UV_PYTHON_INSTALL_DIR="+pythonDir)
	}
	if python := value("UV_PYTHON"); python != "" {
		seed.Env = append(seed.Env, "UV_PYTHON="+python)
	}
	seed.Env = append(seed.Env, "GOCACHE="+caches.GOCACHE, "GOMODCACHE="+caches.GOMODCACHE, "GOPROXY=off", "GOFLAGS=-mod=readonly", "CGO_ENABLED=0", "PYTHONDONTWRITEBYTECODE=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "LANG=C", "TZ=UTC")
	return seed, nil
}

func writeChanges(root string, files map[string][]byte) error {
	for file, data := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(file)), data, 0600); err != nil {
			return err
		}
	}
	return nil
}
func (x executor) cloneAt(root, destination, commit string) error {
	out, err := x.command(filepath.Dir(destination), "git", "clone", "--quiet", "--no-hardlinks", "--no-checkout", "--", root, destination)
	if err != nil {
		return fmt.Errorf("clone: %s: %w", out, err)
	}
	if out, err := x.git(destination, "checkout", "--quiet", "--detach", commit); err != nil {
		return fmt.Errorf("checkout pinned commit: %s: %w", out, err)
	}
	return nil
}
func (x executor) commit(root string) error {
	if out, err := x.git(root, "add", "--all"); err != nil {
		return fmt.Errorf("add: %s: %w", out, err)
	}
	if out, err := x.git(root, "commit", "--quiet", "-m", "test: seed mistake"); err != nil {
		return fmt.Errorf("commit: %s: %w", out, err)
	}
	return nil
}
func (x executor) builds(root, work string, j job, commands []string) error {
	for _, tag := range []string{"", "scripted"} {
		args := []string{"build", "-o", filepath.Join(work, "build_"+tag) + string(os.PathSeparator)}
		if tag != "" {
			args = append(args, "-tags", tag)
		}
		args = append(args, commands...)
		if out, err := x.goCommand(root, job{}, args...); err != nil {
			return fmt.Errorf("commands tag %q: %s: %w", tag, out, err)
		}
	}
	args := []string{"test", "-c", "-o", filepath.Join(work, "named.test")}
	if j.Tags != "" {
		args = append(args, "-tags", j.Tags)
	}
	args = append(args, j.Packages...)
	if out, err := x.goCommand(root, j, args...); err != nil {
		return fmt.Errorf("test compile: %s: %w", out, err)
	}
	return nil
}
func (x executor) test(root string, j job, ref testRef) (observation, error) {
	args := []string{"test", "-json", "-count=1", "-timeout=0", "-run", testPattern(ref.Name)}
	if j.Tags != "" {
		args = append(args, "-tags", j.Tags)
	}
	args = append(args, ref.Package)
	out, err := x.goCommand(root, j, args...)
	o, decodeErr := observe(bytes.NewReader(out), ref.Package, ref.Name)
	// go emits canonical import paths rather than ./relative paths. The caller
	// resolves the package once and passes it as ref.Package.
	if decodeErr != nil {
		return o, decodeErr
	}
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || !o.Started || !o.Ended) {
		return o, fmt.Errorf("test did not end: %w", err)
	}
	return o, nil
}

// A child receives each setting once: Go keeps the first duplicate supplied
// through ForkExec, so appending an override can silently retain the old home.
func environmentWith(env []string, key, value string) []string {
	result := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, key+"=") {
			result = append(result, entry)
		}
	}
	return append(result, key+"="+value)
}
