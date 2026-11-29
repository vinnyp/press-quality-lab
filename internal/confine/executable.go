package confine

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"syscall"
)

// systemExecutable implements E-55's in-place computation exception.
func systemExecutable(name string) bool {
	return path.IsAbs(name) && path.Clean(name) == name && (strings.HasPrefix(name, "/bin/") || strings.HasPrefix(name, "/usr/bin/"))
}

func resolvedSystemExecutable(name string, resolve func(string) (string, error), stat func(string) (os.FileInfo, error)) (string, error) {
	if !systemExecutable(name) {
		return "", fmt.Errorf("system executable outside allowed directories")
	}
	resolved, err := resolve(name)
	if err != nil {
		if absentExecutable(err) {
			return name, nil
		}
		return "", err
	}
	if !systemExecutable(name) || !systemExecutable(resolved) {
		return "", fmt.Errorf("system executable outside allowed directories")
	}
	info, err := stat(resolved)
	if err != nil {
		if absentExecutable(err) {
			return name, nil
		}
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("system executable is not regular")
	}
	return resolved, nil
}

func absentExecutable(err error) bool {
	return errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ENOTDIR)
}
