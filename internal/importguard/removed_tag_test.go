package importguard

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var removedTag = regexp.MustCompile(`\bsteering_probe\b`)

// TestRemovedSteeringProbeTag fails if the removed steering_probe build tag
// returns in any Go file's build constraint, or the probe package directory
// reappears. The tag was retired with internal/steeringprobe.
func TestRemovedSteeringProbeTag(t *testing.T) {
	root := "../.."
	if _, err := os.Stat(filepath.Join(root, "internal", "steeringprobe")); err == nil {
		t.Errorf("internal/steeringprobe exists; the steering probe package was removed")
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "testdata" && strings.HasPrefix(path, filepath.Join(root, "docs")) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "package ") {
				break
			}
			if (strings.HasPrefix(line, "//go:build") || strings.HasPrefix(line, "// +build")) && removedTag.MatchString(line) {
				rel, relErr := filepath.Rel(root, path)
				if relErr != nil {
					rel = path
				}
				t.Errorf("%s: build constraint uses the removed steering_probe tag", filepath.ToSlash(rel))
				break
			}
		}
		scanErr := sc.Err()
		if closeErr := f.Close(); scanErr == nil {
			scanErr = closeErr
		}
		return scanErr
	})
	if err != nil {
		t.Fatal(err)
	}
}
