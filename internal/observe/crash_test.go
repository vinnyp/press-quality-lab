package observe

import "testing"

// QP19: assertions below cover the rules named in the proof ledger.
func TestProbeCrashSignatures(t *testing.T) {
	rows := []struct{ name, stderr, why string }{
		{"go_panic", "panic: broken\ngap\ngoroutine 12 [running]:\n", "go"},
		{"go_fatal_reversed", "goroutine 1 [running]:\nfatal error: stack overflow", "go"},
		{"rust", "thread 'main' panicked at file:1", "rust"},
		{"rust_numbered", "thread 'main' (123) panicked at file:1", "rust"},
		{"python", "Traceback (most recent call last):\n  File \"fixture.py\", line 1", "python"},
		{"node_reversed", "    at fixture:1\ngap\nNode.js v22.1.0", "node"},
		{"quoted_go", "example panic: broken\ngoroutine 1 [running]:", ""},
		{"bad_goroutine", "panic: broken\ngoroutine x [running]:", ""},
		{"goroutine_suffix", "panic: broken\ngoroutine 1 [running]: quoted", ""},
		{"quoted_rust", "example thread 'main' panicked at file:1", ""},
		{"rust_bad_number", "thread 'main' (x) panicked at file:1", ""},
		{"quoted_python", "example Traceback (most recent call last):\n  File \"fixture.py\"", ""},
		{"python_separated", "Traceback (most recent call last):\ngap\n  File \"fixture.py\"", ""},
		{"node_suffix", "Node.js v22.1.0 quoted\n    at fixture:1", ""},
		{"node_bad_stack", "Node.js v22.1.0\n   at fixture:1", ""},
		{"go_missing_second", "panic: broken", ""},
		{"node_missing_second", "Node.js v22.1.0", ""},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			r := Run{Markers: Markers{Confinement: true}, End: End{Code: 2}, Stderr: []byte(row.stderr)}
			for _, cut := range []bool{false, true} {
				r.StderrCut = cut
				got, why, err := ProbeCrash(r)
				if err != nil || got != (row.why != "") || why != row.why {
					t.Fatalf("crash=%v why=%q err=%v", got, why, err)
				}
			}
			r.End.Code = 0
			if got, _, err := ProbeCrash(r); got || err != nil {
				t.Fatal("zero exit", got, err)
			}
			r.End.Code = 2
			r.Stdout, r.Stderr = r.Stderr, nil
			if got, _, err := ProbeCrash(r); got || err != nil {
				t.Fatal("stdout signature", got, err)
			}
		})
	}
}

// QP19: assertions below cover the rules named in the proof ledger.
func TestProbeCrashEnds(t *testing.T) {
	for _, row := range []struct {
		name string
		end  End
		want bool
	}{
		{"signal", End{Signal: 11}, true}, {"memory", End{Signal: 9, MemoryKilled: true}, true},
		{"signing", End{Signal: 9, CodeSigningKilled: true}, true}, {"external_kill", End{Signal: 9}, true},
		{"engine", End{Signal: 9, EngineKilled: true}, false}, {"budget", End{Signal: 9, EngineKilled: true, BudgetExpired: true, RunningAtBudget: true}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, why, err := ProbeCrash(Run{Markers: Markers{Confinement: true}, End: row.end})
			if err != nil || got != row.want || (got && why != "signal") {
				t.Fatalf("%v %q %v", got, why, err)
			}
		})
	}
	// Only a CR before LF is stripped. A final CR remains part of the line.
	for _, row := range []struct {
		text string
		want bool
	}{
		{"    at f\r\nNode.js v1.2.3\r\n", true}, {"    at f\nNode.js v1.2.3\r", false},
	} {
		got, _, err := ProbeCrash(Run{Markers: Markers{Confinement: true}, End: End{Code: 1}, Stderr: []byte(row.text)})
		if got != row.want || err != nil {
			t.Fatal(got, err)
		}
	}
}
