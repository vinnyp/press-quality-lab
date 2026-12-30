package suitebuild

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// CheckScale validates the suite input for packages whose tests use no scaled
// engine accessors. Such packages still refuse an unlisted or malformed scale.
func CheckScale() error {
	raw, set := os.LookupEnv("PQL_SUITE_SCALE")
	if !set {
		return nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fmt.Errorf("suite budget: invalid scale")
	}
	root, err := repository()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(root, kitpath.Certified, "suite/manifest.json"))
	if err != nil {
		return err
	}
	var manifest struct{ Scales []int }
	if err := json.Unmarshal(data, &manifest); err != nil {
		return err
	}
	for _, allowed := range manifest.Scales {
		if value == allowed && value >= 1 && value <= 16 {
			return nil
		}
	}
	return fmt.Errorf("suite budget: invalid scale")
}
