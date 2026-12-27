//go:build darwin && necessity_test && macos_evidence

package confine

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// PositiveRunForTest starts the same private launcher without sandbox-exec.
// startWith retains copy checks, bounded capture, the process group and budget.
func PositiveRunForTest(s *Source, inv Invocation) (observe.Run, error) {
	p, err := s.copies.startWith(inv, func(_ string, args []string, directory string, env []string, marker string) (Process, error) {
		for i, arg := range args {
			if arg == s.copies.launcher.path {
				input := inv.Stdin
				if inv.Computation {
					input = ""
				}
				return spawnWithInput(arg, args[i:], directory, env, marker, input)
			}
		}
		return nil, fmt.Errorf("positive launcher absent")
	})
	if err != nil {
		return observe.Run{}, err
	}
	return p.Wait()
}
