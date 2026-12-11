//go:build steering_probe

package steeringprobe

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Check is an exploratory observation, not an engine grading verdict.
type Check struct{ Name, Status, Evidence string }

// WriteReport refuses repository destinations, including symlinks into the repository.
// Both directories must already exist so containment can be checked before writing.
func WriteReport(dir, repository string, checks []Check, trial Trial) error {
	destination, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	root, err := filepath.EvalSymlinks(repository)
	if err != nil {
		return err
	}
	destination, err = filepath.Abs(destination)
	if err != nil {
		return err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(root, destination)
	if err != nil {
		return err
	}
	if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("report directory is inside repository")
	}
	normalized := append([]Check(nil), checks...)
	for i := range normalized {
		c := &normalized[i]
		if strings.TrimSpace(c.Evidence) == "" {
			c.Status = "unknown"
		}
		if c.Status != "passed" && c.Status != "failed" && c.Status != "unknown" {
			return fmt.Errorf("invalid check status")
		}
	}
	data, err := json.MarshalIndent(struct {
		Checks []Check
		Trial  Trial
	}{normalized, trial}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(destination, "stream.jsonl"), []byte(trial.RawStream), 0600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(destination, "report.json"), data, 0600)
}
