package ruleset

import (
	"github.com/vinnyp/press-quality-lab/docs/specs"
	"io/fs"
	"runtime/debug"
)

// Current describes this binary without consulting runtime files.
func Current() (Result, error) {
	info, _ := debug.ReadBuildInfo()
	if info == nil {
		info = &debug.BuildInfo{}
	}
	return Describe(*info)
}

// AcceptsBaseline applies QR22 to an offline baseline's two digests. Approval
// of the current build and the baseline's claimed approval name decide nothing.
func AcceptsBaseline(current Result, judge, conformance string) (bool, error) {
	data, err := fs.ReadFile(specs.Files(), "approved.json")
	if err != nil {
		return false, err
	}
	return acceptsBaseline(current, judge, conformance, data)
}
func acceptsBaseline(current Result, judge, conformance string, list []byte) (bool, error) {
	entries, err := readList(list)
	if err != nil {
		return false, err
	}
	if current.Judge.Digest == judge && current.Conformance.Digest == conformance {
		return true, nil
	}
	for _, e := range entries {
		if e.rules[0].Digest == judge && e.rules[1].Digest == conformance {
			return true, nil
		}
	}
	return false, nil
}
