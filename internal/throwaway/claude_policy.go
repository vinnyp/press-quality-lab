package throwaway

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ClaudeManagedPolicy checks LS15's machine and user policy locations.
// The returned location uses the operating system's absolute spelling.
func ClaudeManagedPolicy(system, root, user string) (bool, string, error) {
	var base string
	var locations []string
	switch system {
	case "darwin":
		if user == "" || strings.Contains(user, "/") || filepath.Base(user) != user || user == "." || user == ".." {
			return false, "", fmt.Errorf("macOS policy check requires a user name")
		}
		base = "/Library/Application Support/ClaudeCode"
		locations = []string{"/Library/Managed Preferences/com.anthropic.claudecode.plist", "/Library/Managed Preferences/" + user + "/com.anthropic.claudecode.plist"}
	case "linux":
		base = "/etc/claude-code"
	default:
		return false, "", fmt.Errorf("unsupported policy operating system %q", system)
	}
	locations = append([]string{base + "/managed-settings.json", base + "/managed-mcp.json"}, locations...)
	for _, location := range locations {
		_, err := os.Stat(filepath.Join(root, location))
		if err == nil {
			return true, location, nil
		}
		if !(errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)) {
			return false, "", err
		}
	}
	directory := base + "/managed-settings.d"
	entries, err := os.ReadDir(filepath.Join(root, directory))
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".json") {
			continue
		}
		location := directory + "/" + name
		info, err := os.Stat(filepath.Join(root, location))
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			continue
		}
		if err != nil {
			return false, "", err
		}
		if info.Mode().IsRegular() {
			return true, location, nil
		}
	}
	return false, "", nil
}
