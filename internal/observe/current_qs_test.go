package observe

import "testing"

// QS15: reading help in full requires success, at least one byte on either
// stream, and neither stream cut. An empty successful answer is still failed.
func TestCurrentHelpReadInFull(t *testing.T) {
	for _, row := range []struct {
		name string
		run  Run
		want string
	}{
		{"stdout", Run{Stdout: []byte("leaf"), StdoutSeen: 4}, "read"},
		{"stderr", Run{Stderr: []byte("leaf"), StderrSeen: 4}, "read"},
		{"empty", Run{}, "failed"},
		{"exit", Run{Stdout: []byte("leaf"), StdoutSeen: 4, End: End{Code: 2}}, "failed"},
		{"stdout_cut", Run{Stdout: []byte("leaf"), StdoutSeen: 4, StdoutCut: true}, "cut"},
		{"stderr_cut", Run{Stdout: []byte("leaf"), StdoutSeen: 4, StderrCut: true}, "cut"},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := StatementHelp(row.run); got.State != row.want {
				t.Fatalf("state %s want %s", got.State, row.want)
			}
		})
	}
}
