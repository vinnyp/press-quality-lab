package observe

import "testing"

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
