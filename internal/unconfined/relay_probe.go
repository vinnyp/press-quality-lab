//go:build steering_probe && !scripted

package unconfined

import (
	"debug/buildinfo"
	"fmt"
	"path/filepath"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// CheckProbeRelay stages an explicitly built probe companion without comparing build stamps.
func CheckProbeRelay(w *throwaway.Workspace, path string) (*CheckedRelay, error) {
	fail := func(err error) (*CheckedRelay, error) { return nil, &RelayRefusal{"relay_unusable", err} }
	if !filepath.IsAbs(path) || filepath.Base(path) != "pql-relay" {
		return fail(fmt.Errorf("absolute pql-relay path required"))
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fail(err)
	}
	if filepath.Base(resolved) != "pql-relay" {
		return fail(fmt.Errorf("resolved pql-relay path required"))
	}
	copy, err := w.StageRelay(resolved)
	if err != nil {
		return fail(err)
	}
	if _, err := buildinfo.ReadFile(copy.Path); err != nil {
		return fail(err)
	}
	return &CheckedRelay{copy: copy, workspace: w}, nil
}
