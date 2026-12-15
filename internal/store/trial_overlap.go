package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// SteeringPathInside compares resolved paths and existing directory identities,
// so aliases on case-insensitive filesystems cannot bypass the live-store guard.
func SteeringPathInside(root, target string) (bool, error) {
	root, err := ResolveSteeringPath(root)
	if err != nil {
		return false, err
	}
	target, err = ResolveSteeringPath(target)
	if err != nil {
		return false, err
	}
	return steeringPathInside(root, target, os.SameFile)
}

func steeringPathInside(root, target string, same func(os.FileInfo, os.FileInfo) bool) (bool, error) {
	// Match existing ancestors by identity, carrying the missing suffix along.
	ancestor := root
	suffix := ""
	var info os.FileInfo
	for {
		var err error
		info, err = os.Stat(ancestor)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		suffix = filepath.Join(filepath.Base(ancestor), suffix)
		ancestor = filepath.Dir(ancestor)
	}
	for candidate := target; ; candidate = filepath.Dir(candidate) {
		other, err := os.Stat(candidate)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		if err == nil && same(info, other) {
			rel, err := filepath.Rel(candidate, target)
			if err != nil {
				return false, err
			}
			// Existing ancestor identity handles spelling differences. Missing
			// components use the volume's case semantics, probed without writing.
			folded := false
			for probe := ancestor; probe != filepath.Dir(probe); probe = filepath.Dir(probe) {
				base := filepath.Base(probe)
				alternate := strings.ToUpper(base)
				if alternate == base {
					alternate = strings.ToLower(base)
				}
				if alternate == base {
					continue
				}
				original, e := os.Stat(probe)
				if e != nil {
					return false, e
				}
				alias, e := os.Stat(filepath.Join(filepath.Dir(probe), alternate))
				folded = e == nil && same(original, alias)
				break
			}
			if folded {
				suffix, rel = strings.ToLower(suffix), strings.ToLower(rel)
			}
			remaining, err := filepath.Rel(suffix, rel)
			if err != nil {
				return false, err
			}
			return remaining == "." || (remaining != ".." && !strings.HasPrefix(remaining, ".."+string(filepath.Separator))), nil
		}
		if candidate == filepath.Dir(candidate) {
			return false, nil
		}
	}
}
