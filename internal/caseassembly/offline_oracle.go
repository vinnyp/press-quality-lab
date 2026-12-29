//go:build scripted || necessity_test || (darwin && macos_evidence)

package caseassembly

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"path/filepath"
)

// OfflineOracle reads the current case's independently authored expectation.
// The caller may still assemble a sealed subject fixture for legacy code tests.
func OfflineOracle(root, _ string, c Case) (Case, map[string]any, error) {
	if c.Input.Mode != "offline" {
		return c, nil, nil
	}
	source := filepath.Join(root, kitpath.Current, "cases", c.ID)
	c = Case{}
	if err := Read(filepath.Join(source, "case.json"), &c); err != nil {
		return c, nil, err
	}
	var input map[string]any
	if c.Kind == "judge-checked" {
		if err := Read(filepath.Join(source, "input.json"), &input); err != nil {
			return c, nil, err
		}
	}
	rules, err := OfflineRulesExpectation(root)
	if err != nil {
		return c, nil, err
	}
	SubstituteOfflineRules(&c, rules)
	return c, input, nil
}
