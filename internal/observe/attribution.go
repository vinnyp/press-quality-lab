package observe

import "fmt"

// Attribution describes an invocation's end, without deciding its check.
type Attribution uint8

const (
	CouldNotStart Attribution = iota
	Exited
	BudgetKill
	EngineKill
	Crashed
)

// OfflineAttribute reads QO2, QO4 and QO5 from process and engine facts.
func OfflineAttribute(r Run) (Attribution, error) {
	e := r.End
	signal := e.Signal != 0 || e.SignalName != ""
	kill := e.Signal == 9 || e.SignalName == "SIGKILL"
	if e.Signal != 0 && e.SignalName != "" && (e.Signal == 9) != (e.SignalName == "SIGKILL") || e.RunningAtBudget && !e.BudgetExpired {
		return 0, fmt.Errorf("QO5: inconsistent invocation end")
	}
	if r.Markers.CouldNotStart { // QO2: never infer this from the exit code.
		return CouldNotStart, nil
	}
	// Darwin can send a group kill after the leader exits between its state
	// lookup and the signal. Wait4's exit status is still the program's (QO5).
	if !signal {
		return Exited, nil
	}
	if !kill { // QO5.
		return Crashed, nil
	}
	if e.EngineKilled {
		if e.BudgetExpired { // QO4 also covers no longer running at the budget.
			return BudgetKill, nil
		}
		return EngineKill, nil // QO5.
	}
	return Crashed, nil // QO5: every signal the engine did not send is a crash.
}
