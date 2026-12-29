package formtest

import (
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
)

// CaseFiles lists all current cases and the remaining offline cases.
// Neither collection may disappear silently during the transition.
func CaseFiles(directory string) ([]string, error) {
	var files []string
	seen := map[string]bool{}
	currentOffline := map[string]bool{}
	for _, setting := range []string{kitpath.Current, kitpath.Offline} {
		paths, err := filepath.Glob(filepath.Join(kitpath.Resolve(directory, setting), "cases/*/case.json"))
		if err != nil {
			return nil, err
		}
		count := 0
		for _, path := range paths {
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			var c struct {
				ID    string `json:"id"`
				Input struct {
					Mode string `json:"mode"`
				} `json:"input"`
			}
			if err := json.Unmarshal(data, &c); err != nil {
				return nil, err
			}
			live := c.Input.Mode == "live" || c.Input.Mode == "replay"
			if setting == kitpath.Offline && live {
				continue
			}
			count++
			if setting == kitpath.Offline && currentOffline[c.ID] {
				continue
			}
			if seen[c.ID] {
				return nil, fmt.Errorf("overlapping case id: %s", c.ID)
			}
			seen[c.ID] = true
			files = append(files, path)
			if setting == kitpath.Current {
				currentOffline[c.ID] = !live
			}
		}
		if count == 0 {
			return nil, fmt.Errorf("empty case collection: %s", setting)
		}
	}
	return files, nil
}
