package confine

import (
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func censusInvocation(base Invocation, home, absent string, workspace GroupWorkspace) Invocation {
	base.Paths.Values = clonePathValues(base.Paths.Values)
	base.Paths.Values["HOME"], base.Paths.Values["PLANTED"] = home, absent
	base.Paths.PlantedDirs, base.Paths.Declared, base.Paths.Seed = nil, nil, nil
	base.Workspace, base.Directory = workspace, home
	base.Control, base.Fast = false, false
	base.Env = nil
	base.Executable = ""
	base.Budget = scaled("census_timeout", 10*time.Second)
	return base
}

func runCensusProfile(catalog CensusCatalog, inv Invocation, start func(Invocation) (observe.Run, error)) ([]CensusAnswer, error) {
	answers := make([]CensusAnswer, 0, len(catalog.Entries))
	for _, entry := range catalog.Entries {
		inv.Words = []string{CensusMode, entry.Operation}
		inv.suiteMode = CensusMode
		run, err := start(inv)
		if err != nil {
			return nil, err
		}
		attribution, err := observe.Attribute(run)
		if err != nil {
			return nil, err
		}
		raw := ParseCensus(run.Stdout, run.Stderr, run.End, attribution)
		if run.CopyChanged || run.Markers.CouldNotStart || !run.Markers.Confinement || run.StdoutCut || run.StderrCut || run.OutputCutAfterExit || run.BytesDropped {
			raw.OutputValid = false
		}
		answers = append(answers, ClassifyCensus(raw))
	}
	return answers, nil
}
