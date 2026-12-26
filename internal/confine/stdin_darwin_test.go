package confine

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// These transport tests follow process_darwin_test.go: unconfined shell helpers
// only. They never run sandbox-exec or a real subject.
func TestDeclaredStdinProcess(t *testing.T) {
	for _, row := range []struct{ name, command, input, want string }{
		{"ExactEOF", `if test -p /dev/stdin; then cat; printf ':EOF'; else printf 'not_pipe'; fi`, "a\x00b\r\n\té", "a\x00b\r\n\té:EOF"},
		{"Null", `cat; printf ':EOF'`, "", ":EOF"},
		{"PrintWithoutLineEnd", `IFS= read -r line; printf '%s' "$line"`, "declared-input\n", "declared-input"},
		{"Store", `cat > stored; cat stored`, "stored\x00bytes\n", "stored\x00bytes\n"},
	} {
		t.Run(row.name, func(t *testing.T) {
			home := t.TempDir()
			p, err := spawnWithInput("/bin/sh", []string{"sh", "-c", row.command}, home, []string{"PATH=/usr/bin:/bin"}, "test", row.input)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := p.Kill(); err != nil {
					t.Error(err)
				}
				if _, err := p.Wait(); err != nil {
					t.Error(err)
				}
			})
			run, err := p.Wait()
			if err != nil || run.End.Code != 0 || run.End.Signal != 0 || string(run.Stdout) != row.want || len(run.Stderr) != 0 {
				t.Fatalf("run %+v error %v", run, err)
			}
			if row.name == "Store" {
				data, err := os.ReadFile(filepath.Join(home, "stored"))
				if err != nil || string(data) != "stored\x00bytes\n" {
					t.Fatalf("stored %q: %v", data, err)
				}
			}
			if row.input != "" {
				assertInputJoined(t, p)
			}
		})
	}
}

func assertInputJoined(t *testing.T, p Process) {
	t.Helper()
	real, ok := p.(*process)
	if !ok {
		t.Fatal("not a process")
	}
	if real.input == nil {
		t.Fatal("input writer was not created")
	}
	select {
	case <-real.input.done:
	default:
		t.Fatal("input writer survived Wait")
	}
}

func TestDeclaredStdinUncooperative(t *testing.T) {
	for _, name := range []string{"NeverReads", "Closes", "EarlyExit", "Killed", "Budget"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			command := "sleep 0.02"
			switch name {
			case "Closes":
				command = "exec 0<&-; sleep 0.02"
			case "EarlyExit":
				command = "head -c 1 >/dev/null; exit 0"
			case "Killed", "Budget":
				command = "printf ready; sleep 60"
			}
			// Exceed the pipe capacity to force a blocked writer. Real declarations are
			// bounded to 4096 bytes; transport shutdown must work independently of size.
			p, err := spawnWithInput("/bin/sh", []string{"sh", "-c", command}, home, []string{"PATH=/usr/bin:/bin"}, "test", strings.Repeat("x", 1<<20))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := p.Kill(); err != nil {
					t.Error(err)
				}
				if _, err := p.Wait(); err != nil {
					t.Error(err)
				}
			})
			real, ok := p.(*process)
			if !ok {
				t.Fatal("not a process")
			}
			switch name {
			case "Killed":
				if err := p.Kill(); err != nil {
					t.Fatal(err)
				}
			case "Budget":
				real.armBudget(scaled("raw_end_budget", 10*time.Millisecond))
			}
			run, err := p.Wait()
			if err != nil {
				t.Fatal(err)
			}
			if name == "Killed" || name == "Budget" {
				if run.End.Signal != int(syscall.SIGKILL) || !run.End.EngineKilled {
					t.Fatalf("end %+v", run.End)
				}
			} else if run.End.Code != 0 || run.End.Signal != 0 {
				t.Fatalf("end %+v", run.End)
			}
			if name == "Budget" && (!run.End.BudgetExpired || !run.End.RunningAtBudget) {
				t.Fatalf("budget %+v", run.End)
			}
			assertInputJoined(t, p)
		})
	}
}

func TestDeclaredStdinWriterStop(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}()
	input := startInput(writer, strings.Repeat("x", 1<<20))
	rescued := make(chan struct{})
	timer := time.AfterFunc(scaled("wait_5s", 5*time.Second), func() {
		close(rescued)
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	})
	defer timer.Stop()
	input.stop()
	select {
	case <-rescued:
		t.Fatal("writer needed its reader closed to stop")
	default:
	}
	select {
	case <-input.done:
	default:
		t.Fatal("writer survived stop")
	}
}
