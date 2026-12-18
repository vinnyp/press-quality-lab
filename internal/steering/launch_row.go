package steering

import (
	"fmt"
	"slices"
)

// DecideLaunch selects the first evidenced launch row in LS30 order. Only
// without a launch row is modelChanged called to check LS24's model_changed stop.
// Unknown rows return an error even when another row would take precedence.
func DecideLaunch(rows []string, modelChanged func() bool) (row, stop string, err error) {
	order := []string{"launch_interrupted", "launch_relay", "launch_subject", "launch_agent", "launch_helper", "launch_isolation"}
	first := len(order)
	for _, r := range rows {
		i := slices.Index(order, r)
		if i < 0 {
			return "", "", fmt.Errorf("unknown launch row %q", r)
		}
		first = min(first, i)
	}
	if first < len(order) {
		return order[first], "", nil
	}
	if modelChanged != nil && modelChanged() {
		return "", "model_changed", nil
	}
	return "", "", nil
}
