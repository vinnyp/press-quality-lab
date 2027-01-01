package observe

import (
	"fmt"
	"testing"
)

func TestSignalNames(t *testing.T) {
	// QO5: either source's signal representation identifies SIGKILL; conflicting facts are a fault.
	for _, row := range []struct {
		name  string
		end   End
		want  Attribution
		fault bool
	}{
		{"NamedKill", End{SignalName: "SIGKILL"}, Crashed, false},
		{"NumberedKill", End{Signal: 9}, Crashed, false},
		{"BothKill", End{Signal: 9, SignalName: "SIGKILL"}, Crashed, false},
		{"OtherNamed", End{SignalName: "SIG999"}, Crashed, false},
		{"OtherBoth", End{Signal: -1, SignalName: "SIG999"}, Crashed, false},
		{"ContradictoryNumber", End{Signal: 11, SignalName: "SIGKILL"}, 0, true},
		{"ContradictoryName", End{Signal: 9, SignalName: "SIGTERM"}, 0, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := OfflineAttribute(Run{End: row.end})
			if (err != nil) != row.fault || !row.fault && got != row.want {
				t.Fatalf("got %v error %v", got, err)
			}
		})
	}
}

func TestExit71Attribution(t *testing.T) {
	// QO2: identical exit codes are distinguished only by markers.
	for _, row := range []struct {
		name    string
		markers Markers
		want    Attribution
	}{
		{"CouldNotStart", Markers{CouldNotStart: true}, CouldNotStart},
		{"ProgramExitTwin", Markers{}, Exited},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := OfflineAttribute(Run{Markers: row.markers, End: End{Code: 71}})
			if err != nil || got != row.want {
				t.Fatalf("got %v error %v want %v", got, err, row.want)
			}
		})
	}
}

// QO2, QO4, QO5: every raw end combination uses the current invocation rules.
func TestAttributionRawTable(t *testing.T) {
	for _, start := range []bool{false, true} {
		for _, signal := range []int{0, 9, 11} {
			for _, engine := range []bool{false, true} {
				for _, budget := range []bool{false, true} {
					for _, running := range []bool{false, true} {
						want, fault := Exited, false
						switch {
						case running && !budget:
							fault = true
						case start:
							want = CouldNotStart
						case signal == 0:
							want = Exited
						case signal != 9:
							want = Crashed
						case engine && budget:
							want = BudgetKill
						case engine:
							want = EngineKill
						default:
							want = Crashed
						}
						t.Run(fmt.Sprintf("Start%t_Signal%d_Engine%t_Budget%t_Running%t", start, signal, engine, budget, running), func(t *testing.T) {
							for _, code := range []int{0, 2} {
								run := Run{Markers: Markers{CouldNotStart: start}, End: End{Code: code, Signal: signal, EngineKilled: engine, BudgetExpired: budget, RunningAtBudget: running}}
								got, err := OfflineAttribute(run)
								if (err != nil) != fault || !fault && got != want {
									t.Fatalf("got %v error %v want %v fault %t", got, err, want, fault)
								}
							}
						})
					}
				}
			}
		}
	}
}
