package throwaway

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClaudePolicyLocations(t *testing.T) {
	for i, row := range []struct{ system, location string }{
		{"darwin", "/Library/Application Support/ClaudeCode/managed-settings.json"},
		{"darwin", "/Library/Application Support/ClaudeCode/managed-mcp.json"},
		{"darwin", "/Library/Application Support/ClaudeCode/managed-settings.d/a.json"},
		{"darwin", "/Library/Managed Preferences/com.anthropic.claudecode.plist"},
		{"darwin", "/Library/Managed Preferences/tester/com.anthropic.claudecode.plist"},
		{"linux", "/etc/claude-code/managed-settings.json"},
		{"linux", "/etc/claude-code/managed-mcp.json"},
		{"linux", "/etc/claude-code/managed-settings.d/a.json"},
	} {
		t.Run(fmt.Sprintf("%s_%d", row.system, i), func(t *testing.T) {
			root := t.TempDir()
			found, _, err := ClaudeManagedPolicy(row.system, root, "tester")
			if err != nil || found {
				t.Fatal(found, err)
			}
			claudeWrite(t, filepath.Join(root, row.location), "{}", 0600)
			found, where, err := ClaudeManagedPolicy(row.system, root, "tester")
			if err != nil || !found || where != row.location {
				t.Fatal(found, where, err)
			}
		})
	}
}
func TestClaudePolicyFilters(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "etc/claude-code/managed-settings.d")
	claudeWrite(t, filepath.Join(directory, ".hidden.json"), "{}", 0600)
	claudeWrite(t, filepath.Join(directory, "a.txt"), "{}", 0600)
	if err := os.Mkdir(filepath.Join(directory, "x.json"), 0700); err != nil {
		t.Fatal(err)
	}
	found, _, err := ClaudeManagedPolicy("linux", root, "")
	if err != nil || found {
		t.Fatal(found, err)
	}
	claudeLink(t, "a.txt", filepath.Join(directory, "linked.json"))
	found, where, err := ClaudeManagedPolicy("linux", root, "")
	if err != nil || !found || where != "/etc/claude-code/managed-settings.d/linked.json" {
		t.Fatal(found, where, err)
	}
	if _, _, err := ClaudeManagedPolicy("darwin", root, ""); err == nil {
		t.Fatal("missing user accepted")
	}
}
func TestClaudePolicyUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses permissions")
	}
	root := t.TempDir()
	directory := filepath.Join(root, "etc/claude-code")
	claudeWrite(t, filepath.Join(directory, "managed-settings.json"), "{}", 0600)
	if err := os.Chmod(directory, 0000); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chmod(directory, 0700); err != nil {
			t.Error(err)
		}
	}()
	if _, _, err := ClaudeManagedPolicy("linux", root, ""); !errors.Is(err, os.ErrPermission) {
		t.Fatal("unreadable policy accepted")
	}
}

func TestClaudePolicyFolderFile(t *testing.T) {
	for _, row := range []struct{ name, system, location string }{
		{"LinuxBase", "linux", "etc/claude-code"},
		{"LinuxDropins", "linux", "etc/claude-code/managed-settings.d"},
		{"DarwinBase", "darwin", "Library/Application Support/ClaudeCode"},
		{"DarwinDropins", "darwin", "Library/Application Support/ClaudeCode/managed-settings.d"},
		{"DarwinPreferences", "darwin", "Library/Managed Preferences"},
		{"DarwinUser", "darwin", "Library/Managed Preferences/tester"},
	} {
		t.Run(row.name, func(t *testing.T) {
			root := t.TempDir()
			claudeWrite(t, filepath.Join(root, row.location), "regular file", 0600)
			found, where, err := ClaudeManagedPolicy(row.system, root, "tester")
			if err != nil || found || where != "" {
				t.Fatal(found, where, err)
			}
		})
	}
}
func TestClaudePolicyUserSlash(t *testing.T) {
	for i, user := range []string{"", ".", "..", "../other", "a/b", "/"} {
		t.Run(fmt.Sprintf("User%d", i), func(t *testing.T) {
			if _, _, err := ClaudeManagedPolicy("darwin", t.TempDir(), user); err == nil || !strings.Contains(err.Error(), "user name") {
				t.Fatal(err)
			}
		})
	}
}

func TestClaudePolicyUnsupported(t *testing.T) {
	if _, _, err := ClaudeManagedPolicy("unsupported", t.TempDir(), "tester"); err == nil || !strings.Contains(err.Error(), "unsupported policy operating system") {
		t.Fatal(err)
	}
}
func TestClaudePolicyDarwinDropins(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "Library/Application Support/ClaudeCode/managed-settings.d")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	claudeLink(t, "missing", filepath.Join(directory, "dangling.json"))
	if found, where, err := ClaudeManagedPolicy("darwin", root, "tester"); err != nil || found || where != "" {
		t.Fatal(found, where, err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root bypasses permissions")
	}
	if err := os.Chmod(directory, 0000); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chmod(directory, 0700); err != nil {
			t.Error(err)
		}
	}()
	if _, _, err := ClaudeManagedPolicy("darwin", root, "tester"); !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
}
