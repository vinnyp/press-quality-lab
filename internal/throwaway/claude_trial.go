package throwaway

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ClaudeTrial owns LS17's private launch directories and LS16's MCP file.
// End all trial processes before removal, and store the transcript first.
type ClaudeTrial struct {
	workspace *Workspace
	path      string
	Home      string
	Config    string
	Work      string
	MCPConfig string
}

func (t *ClaudeTrial) Path() string { return t.path }

// ClaudeTrial creates a randomly named trial inside the checked workspace.
// It validates the caller's label and removes partially created trials on failure.
// The caller checks ancestry before launch and removes the trial on every exit.
func (w *Workspace) ClaudeTrial(name string, configuration []byte) (trial *ClaudeTrial, err error) {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name || filepath.IsAbs(name) {
		return nil, fmt.Errorf("invalid trial directory name")
	}
	child, err := w.Child()
	if err != nil {
		return nil, err
	}
	path := child.Path()
	trial = &ClaudeTrial{workspace: child, path: path, Home: filepath.Join(path, "home"), Config: filepath.Join(path, "config"), Work: filepath.Join(path, "work"), MCPConfig: filepath.Join(path, "mcp.json")}
	defer func() {
		if err != nil {
			err = errors.Join(err, trial.Remove())
			trial = nil
		}
	}()
	root, err := w.OpenHome(path)
	if err != nil {
		return trial, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	for _, directory := range []string{"home", "config", "work"} {
		if err = root.Mkdir(directory, 0700); err != nil {
			return trial, err
		}
	}
	file, err := root.OpenFile("mcp.json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return trial, err
	}
	_, writeErr := file.Write(configuration)
	err = errors.Join(writeErr, file.Close())
	return trial, err
}

// CheckClaudeAncestors returns the full path of the first instruction entry,
// or empty if neither the lexical nor resolved ancestry contains one.
// Lstat detects every entry type, including dangling links, without following it.
func CheckClaudeAncestors(work string) (string, error) {
	absolute, err := filepath.Abs(work)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	for _, start := range []string{absolute, resolved} {
		for directory := start; ; directory = filepath.Dir(directory) {
			for _, name := range []string{"CLAUDE.md", "AGENTS.md", ".claude"} {
				entry := filepath.Join(directory, name)
				_, err := os.Lstat(entry)
				if err == nil {
					return entry, nil
				}
				if !errors.Is(err, os.ErrNotExist) {
					return "", err
				}
			}
			if filepath.Dir(directory) == directory {
				break
			}
		}
	}
	return "", nil
}

// Remove uses the workspace's bounded no-follow cleanup and is idempotent.
func (t *ClaudeTrial) Remove() error {
	if t.workspace != nil {
		return t.workspace.Remove()
	}
	return errors.New("trial workspace identity required")
}
