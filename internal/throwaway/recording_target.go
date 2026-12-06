package throwaway

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ResolveRecordingTarget leaves link/.. intact until its existing parent
// reaches the filesystem. The final component need not exist yet.
func ResolveRecordingTarget(path string) (string, error) {
	if path != "" {
		path = strings.TrimRight(path, "/")
		if path == "" {
			path = "/"
		}
	}

	if !filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err == nil {
			cwd, err = filepath.EvalSymlinks(cwd)
		}
		if err != nil {
			return "", err
		}
		path = cwd + "/" + path
	}
	at := strings.LastIndexByte(path, '/')
	parent := path[:at+1]
	suffix := []string{path[at+1:]}
	links := 0
	for {
		resolved, err := filepath.EvalSymlinks(parent)
		if err == nil {
			for i, j := 0, len(suffix)-1; i < j; i, j = i+1, j-1 {
				suffix[i], suffix[j] = suffix[j], suffix[i]
			}
			return strings.TrimRight(resolved, "/") + "/" + strings.Join(suffix, "/"), nil
		}
		if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return "", err
		}
		candidate := strings.TrimRight(parent, "/")
		if target, linkErr := os.Readlink(candidate); linkErr == nil {
			links++
			if links > 255 {
				return "", fmt.Errorf("recording parent link cycle")
			}
			if filepath.IsAbs(target) {
				parent = target
			} else {
				parent = candidate[:strings.LastIndexByte(candidate, '/')+1] + target
			}
			continue
		}
		last := strings.LastIndexByte(candidate, '/')
		suffix = append(suffix, candidate[last+1:])
		parent = candidate[:last+1]
	}
}
