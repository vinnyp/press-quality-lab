package throwaway

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func trialWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeTrialLayout(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var first string
	for _, name := range []string{"first", "second", "first"} {
		trial, err := w.ClaudeTrial(name, []byte("configuration\n"))
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Dir(trial.Path()) != w.Path() || !strings.HasPrefix(filepath.Base(trial.Path()), "pql-") || len(filepath.Base(trial.Path())) != 14 || trial.Path() == first {
			t.Fatalf("unexpected trial path %q", trial.Path())
		}
		if first == "" {
			first = trial.Path()
		}
		for _, relative := range []string{".", "home", "config", "work", "mcp.json"} {
			info, err := os.Stat(filepath.Join(trial.Path(), relative))
			if err != nil {
				t.Fatal(err)
			}
			want := os.FileMode(0700)
			if relative == "mcp.json" {
				want = 0600
			} else if !info.IsDir() {
				t.Fatalf("%s is not a directory", relative)
			}
			if info.Mode().Perm() != want {
				t.Fatalf("%s mode %o want %o", relative, info.Mode().Perm(), want)
			}
		}
		data, err := os.ReadFile(trial.MCPConfig)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "configuration\n" {
			t.Fatalf("wrong configuration %q", data)
		}
		if trial.Home != filepath.Join(trial.Path(), "home") || trial.Config != filepath.Join(trial.Path(), "config") || trial.Work != filepath.Join(trial.Path(), "work") {
			t.Fatal("incorrect launch paths")
		}
	}
	data, err := os.ReadFile(filepath.Join(first, "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "configuration\n" {
		t.Fatal("existing trial changed")
	}
}

func TestClaudeTrialAncestors(t *testing.T) {
	for depth := 0; depth <= 2; depth++ {
		for _, name := range []string{"CLAUDE.md", "AGENTS.md", ".claude"} {
			for _, kind := range []string{"file", "directory", "link"} {
				t.Run(fmt.Sprintf("depth%d_%s_%s", depth, map[string]string{"CLAUDE.md": "Claude", "AGENTS.md": "Agents", ".claude": "Config"}[name], kind), func(t *testing.T) {
					base := t.TempDir()
					work := filepath.Join(base, "parent", "work")
					if err := os.MkdirAll(work, 0700); err != nil {
						t.Fatal(err)
					}
					found, err := CheckClaudeAncestors(work)
					if err != nil || found != "" {
						t.Fatalf("clean ancestry: %q %v", found, err)
					}
					parent := work
					for i := 0; i < depth; i++ {
						parent = filepath.Dir(parent)
					}
					entry := filepath.Join(parent, name)
					switch kind {
					case "file":
						trialWrite(t, entry, []byte("instruction"))
					case "directory":
						if err := os.Mkdir(entry, 0700); err != nil {
							t.Fatal(err)
						}
					case "link":
						if err := os.Symlink(filepath.Join(base, "missing"), entry); err != nil {
							t.Fatal(err)
						}
					}
					found, err = CheckClaudeAncestors(work)
					if err != nil || found != entry {
						t.Fatalf("found %q error %v want %q", found, err, entry)
					}
				})
			}
		}
	}
}

func TestClaudeTrialRemoval(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	trial, err := w.ClaudeTrial("trial", nil)
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	target := filepath.Join(outside, "keep")
	trialWrite(t, target, []byte("unchanged"))
	if err := os.Symlink(outside, filepath.Join(trial.Work, "outside")); err != nil {
		t.Fatal(err)
	}
	trialWrite(t, filepath.Join(trial.Home, "data"), []byte("temporary"))
	for i := 0; i < 2; i++ {
		if err := trial.Remove(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Lstat(trial.Path()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trial remains: %v", err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "unchanged" {
		t.Fatal("outside target changed")
	}
}

func TestClaudeTrialName(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", ".", "..", "../escape", "nested/trial", "/absolute"} {
		if _, err := w.ClaudeTrial(name, nil); err == nil {
			t.Fatalf("accepted invalid name %q", name)
		}
	}
}

func TestClaudeTrialExistingEntry(t *testing.T) {
	for _, kind := range []string{"file", "directory", "link"} {
		t.Run(kind, func(t *testing.T) {
			w, err := Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(w.Path(), "occupied")
			switch kind {
			case "file":
				trialWrite(t, path, []byte("keep"))
			case "directory":
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			case "link":
				if err := os.Symlink("missing", path); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := w.ClaudeTrial("fresh", nil); err != nil {
				t.Fatal(err)
			}
			if _, err := w.ClaudeTrial("occupied", nil); err != nil {
				t.Fatalf("existing entry: %v", err)
			}
			if _, err := os.Lstat(path); err != nil {
				t.Fatal(err)
			}
		})
	}
}
