//go:build darwin

package confine

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/observe"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// RunCensus runs only in the published confinement suite. The caller supplies
// one reusable verified private image pair per profile and owns their workspace.
func RunCensus(catalogPath string, read func(string) ([]byte, error), workspace *throwaway.Workspace, copies [2]*Copies, subject, computation Invocation) (CensusSuiteResult, error) {
	return runCensusWithStart(catalogPath, read, workspace, copies, subject, computation, runControl)
}

func runCensusWithStart(catalogPath string, read func(string) ([]byte, error), workspace *throwaway.Workspace, copies [2]*Copies, subject, computation Invocation, start func(*Copies, Invocation) (observe.Run, error)) (CensusSuiteResult, error) {
	catalog, err := LoadCensusCatalog(catalogPath, read)
	if err != nil {
		return CensusSuiteResult{}, err
	}
	if workspace == nil || copies[0] == nil || copies[1] == nil || copies[0] == copies[1] || (copies[0].launcher.path == copies[1].launcher.path && copies[0].program.path == copies[1].program.path) || subject.Computation || !computation.Computation {
		return CensusSuiteResult{}, fmt.Errorf("census workspace, copies and both profiles required")
	}
	if !copies[0].Unchanged() || !copies[1].Unchanged() {
		return CensusSuiteResult{}, fmt.Errorf("census private copy changed")
	}
	var profileAnswers [2][]CensusAnswer
	for i, base := range []Invocation{subject, computation} {
		files, err := workspace.PrepareSelfTest()
		if err != nil {
			return CensusSuiteResult{}, err
		}
		inv := censusInvocation(base, files.Home, files.Absent, workspace)
		profileAnswers[i], err = runCensusProfile(catalog, inv, func(inv Invocation) (observe.Run, error) { return start(copies[i], inv) })
		if err != nil {
			return CensusSuiteResult{}, err
		}
	}
	answers := make([]CensusEntryAnswers, len(catalog.Entries))
	for i, entry := range catalog.Entries {
		answers[i] = CensusEntryAnswers{entry.Operation, profileAnswers[0][i], profileAnswers[1][i]}
	}
	return EvaluateCensus(catalog, answers)
}
