package confine

import (
	"fmt"
	"io"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// probeVariants starts QH2's marker-only launcher with no invocation grants.
func probeVariants(subject, computation Invocation, home, absent string, run func(Invocation) (observe.Run, error)) ([2]observe.Run, error) {
	var results [2]observe.Run
	for i, inv := range []Invocation{subject, computation} {
		inv.Paths.Values = clonePathValues(inv.Paths.Values)
		inv.Paths.Values["HOME"], inv.Paths.Values["PLANTED"] = home, absent
		inv.Paths.PlantedDirs, inv.Paths.Declared, inv.Paths.Seed = nil, nil, nil
		inv.Directory = home
		inv.Control, inv.Fast = false, true
		inv.Words, inv.Env = nil, nil
		inv.Budget = scaled("control_timeout", 10*time.Second)
		raw, err := run(inv)
		if err != nil {
			return results, err
		}
		results[i] = raw
	}
	return results, nil
}

func applyVariantProbes(c observe.Controls, runs [2]observe.Run) observe.Controls {
	for i, raw := range runs {
		probe := ControlsFromProbe(raw)
		result := observe.VariantResult{Applied: probe.ConfinementApplied, SandboxExecExit: probe.SandboxExecExit}
		if i == 0 {
			c.SubjectVariant = result
		} else {
			c.ComputationVariant = result
		}
		c.PrivateCopyUnchanged = c.PrivateCopyUnchanged && probe.PrivateCopyUnchanged
	}
	c.ConfinementApplied = c.SubjectVariant.Applied && c.ComputationVariant.Applied
	c.SandboxExecExit = nil
	for _, code := range []int{65, 71} {
		for _, result := range []observe.VariantResult{c.SubjectVariant, c.ComputationVariant} {
			if result.SandboxExecExit != nil && *result.SandboxExecExit == code {
				c.SandboxExecExit = result.SandboxExecExit
				return c
			}
		}
	}
	if !c.SubjectVariant.Applied {
		c.SandboxExecExit = c.SubjectVariant.SandboxExecExit
	} else if !c.ComputationVariant.Applied {
		c.SandboxExecExit = c.ComputationVariant.SandboxExecExit
	}
	return c
}

func clonePathValues(values map[string]string) map[string]string {
	out := make(map[string]string, len(values))
	for k, v := range values {
		out[k] = v
	}
	return out
}

// controlsFromVariants composes QH2's starts before QH9's control suite.
func controlsFromVariants(c observe.Controls, subject, computation Invocation, home, absent string, start func(Invocation) (observe.Run, error), suite func() (ControlFacts, error), diagnostic io.Writer) (observe.Controls, [2]observe.Run, ControlFacts, error) {
	runs, err := probeVariants(subject, computation, home, absent, start)
	var facts ControlFacts
	if err != nil {
		return c, runs, facts, err
	}
	c = applyVariantProbes(c, runs)
	if runs[0].CopyChanged || runs[1].CopyChanged {
		return c, runs, facts, fmt.Errorf("control private copy changed before probe")
	}
	if c.ConfinementApplied {
		facts, err = suite()
		if err != nil {
			c, err = ApplySelfTestError(c, err)
			return c, runs, facts, err
		}
		c = facts.Apply(c)
		if !c.SelfTestPassed && diagnostic != nil {
			if err := WriteSelfTestFailures(diagnostic, facts); err != nil {
				return observe.Controls{}, runs, facts, err
			}
		}
	}
	return c, runs, facts, nil
}
