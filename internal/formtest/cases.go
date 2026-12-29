package formtest

import (
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
)

// CaseFiles lists the current cases. A missing collection cannot pass silently.
func CaseFiles(directory string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(kitpath.Resolve(directory, kitpath.Current), "cases/*/case.json"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("empty case collection: %s", kitpath.Current)
	}
	seen := map[string]bool{}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var c struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(data, &c); err != nil {
			return nil, err
		}
		if seen[c.ID] {
			return nil, fmt.Errorf("overlapping case id: %s", c.ID)
		}
		if c.ID != filepath.Base(filepath.Dir(path)) {
			return nil, fmt.Errorf("case id mismatch: %s", path)
		}
		seen[c.ID] = true
	}
	return files, nil
}
