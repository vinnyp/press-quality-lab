package observe

import (
	"fmt"
	"testing"
)

func TestProjectDarwinSignals(t *testing.T) {
	// QT5: raw Darwin signal numbers project to their names; supplied names remain exact.
	names := []string{"SIGHUP", "SIGINT", "SIGQUIT", "SIGILL", "SIGTRAP", "SIGABRT", "SIGEMT", "SIGFPE", "SIGKILL", "SIGBUS", "SIGSEGV", "SIGSYS", "SIGPIPE", "SIGALRM", "SIGTERM", "SIGURG", "SIGSTOP", "SIGTSTP", "SIGCONT", "SIGCHLD", "SIGTTIN", "SIGTTOU", "SIGIO", "SIGXCPU", "SIGXFSZ", "SIGVTALRM", "SIGPROF", "SIGWINCH", "SIGINFO", "SIGUSR1", "SIGUSR2"}
	for i, name := range names {
		t.Run(name, func(t *testing.T) {
			got, err := ProjectEnd(End{Signal: i + 1}, Markers{Confinement: true})
			if err != nil || got["signal"] != name {
				t.Fatalf("got %v %v want %s", got, err, name)
			}
		})
	}
	for _, name := range []string{"SIGIOT", "SIGRT42"} {
		got, err := ProjectEnd(End{SignalName: name}, Markers{Confinement: true})
		if err != nil || got["signal"] != name {
			t.Fatal(got, err)
		}
	}
}

func TestProjectSignalBounds(t *testing.T) {
	// QT5: unknown numeric signals fail; a supplied name takes precedence.
	for _, row := range []struct {
		name   string
		signal int
	}{{"Above", 32}, {"Below", -1}} {
		t.Run(row.name, func(t *testing.T) {
			got, err := ProjectEnd(End{Signal: row.signal}, Markers{})
			if got != nil || err == nil || err.Error() != fmt.Sprintf("QT5: unknown Darwin signal %d", row.signal) {
				t.Fatal(got, err)
			}
		})
	}
	got, err := ProjectEnd(End{Signal: 32, SignalName: "SIGTERM"}, Markers{})
	if err != nil || got["signal"] != "SIGTERM" {
		t.Fatal(got, err)
	}
}
