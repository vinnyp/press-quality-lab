//go:build steering_probe

package steeringprobe

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
)

// LaunchConfig holds the caller's executable, credential, profile and trial bounds.
type LaunchConfig struct {
	Executable, APIKey, SubscriptionToken                  string
	MCPConfig, AllowedTools, MaxTurns, MaxBudgetUSD, Model string
	ExtraEnv                                               []string
	SessionRequest                                         string
	ParentDirectory                                        string
}

// Launch owns its disposable home, config and working directories.
type Launch struct {
	Cmd               *exec.Cmd
	root              string
	route             string
	instructionParent string
	masker            *livemask.Masker
}

func (l *Launch) Close() error { return os.RemoveAll(l.root) }
func (l *Launch) Stop() error {
	if l.Cmd.Process == nil {
		return nil
	}
	err := syscall.Kill(-l.Cmd.Process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stop group %d: %w", l.Cmd.Process.Pid, err)
	}
	return nil
}

func instructionFree(path string) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	for dir := resolved; ; dir = filepath.Dir(dir) {
		for _, name := range []string{"CLAUDE.md", "AGENTS.md", ".claude"} {
			if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
				return fmt.Errorf("instruction ancestor contains %s", name)
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		if filepath.Dir(dir) == dir {
			return nil
		}
	}
}

// Prepare creates a closed environment and a process group, without starting it.
func Prepare(c LaunchConfig) (_ *Launch, err error) {
	if c.ParentDirectory != "" && !filepath.IsAbs(c.ParentDirectory) {
		return nil, fmt.Errorf("absolute parent directory required")
	}
	if !filepath.IsAbs(c.Executable) {
		return nil, fmt.Errorf("absolute executable required")
	}
	if (c.APIKey == "") == (c.SubscriptionToken == "") {
		return nil, fmt.Errorf("exactly one credential required")
	}
	root, err := os.MkdirTemp(c.ParentDirectory, "pql-steering-probe-")
	if err != nil {
		return nil, err
	}
	l := &Launch{root: root, route: c.SessionRequest, instructionParent: c.ParentDirectory, masker: livemask.New(nil, nil)}
	l.masker.AddCredentials([]livemask.Credential{{Value: c.APIKey, Secret: true}, {Value: c.SubscriptionToken, Secret: true}})
	defer func() {
		if err != nil {
			err = errors.Join(err, l.Close())
		}
	}()
	for _, name := range []string{"home", "config", "work"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			return nil, err
		}
	}
	work := filepath.Join(root, "work")
	if err := instructionFree(work); err != nil {
		return nil, err
	}
	env := map[string]string{
		"HOME":                                     filepath.Join(root, "home"),
		"CLAUDE_CONFIG_DIR":                        filepath.Join(root, "config"),
		"PATH":                                     "/usr/bin:/bin:/usr/sbin:/sbin",
		"CLAUDE_CODE_SUBPROCESS_ENV_SCRUB":         "1",
		"CLAUDE_CODE_DISABLE_CLAUDE_MDS":           "1",
		"CLAUDE_CODE_DISABLE_AUTO_MEMORY":          "1",
		"MCP_PROTOCOL_NEGOTIATION":                 "legacy",
		"DISABLE_AUTOUPDATER":                      "1",
		"DISABLE_TELEMETRY":                        "1",
		"DISABLE_ERROR_REPORTING":                  "1",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
	}
	if c.APIKey != "" {
		env["ANTHROPIC_API_KEY"] = c.APIKey
	} else {
		env["CLAUDE_CODE_OAUTH_TOKEN"] = c.SubscriptionToken
	}
	for _, pair := range c.ExtraEnv {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || key == "" || strings.ContainsAny(pair, "\x00") {
			return nil, fmt.Errorf("invalid extra environment pair")
		}
		if _, reserved := env[key]; reserved || key == "ANTHROPIC_API_KEY" || key == "ANTHROPIC_AUTH_TOKEN" || key == "CLAUDE_CODE_OAUTH_TOKEN" {
			return nil, fmt.Errorf("reserved environment key %s", key)
		}
		env[key] = value
	}
	args := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--no-session-persistence", "--strict-mcp-config", "--mcp-config", c.MCPConfig, "--tools", "", "--permission-mode", "dontAsk", "--allowedTools", c.AllowedTools, "--setting-sources", "", "--max-turns", c.MaxTurns, "--max-budget-usd", c.MaxBudgetUSD, "--model", c.Model}
	l.Cmd = exec.Command(c.Executable, args...)
	l.Cmd.Dir = work
	for key, value := range env {
		l.Cmd.Env = append(l.Cmd.Env, key+"="+value)
	}
	sort.Strings(l.Cmd.Env)
	l.Cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return l, nil
}
