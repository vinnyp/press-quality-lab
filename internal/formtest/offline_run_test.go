package formtest

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Every subject invocation gets an empty private home and working directory,
// a synthetic store and credential, and a deadline. No subject runs by hand.
func offlineCommand(t *testing.T, binary string, args ...string) (*exec.Cmd, string) {
	t.Helper()
	home := t.TempDir()
	work := t.TempDir()
	store := filepath.Join(home, ".config/widgets")
	if err := os.MkdirAll(store, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "data.json"), []byte(`{"widgets":[{"name":"fixture","tag":"wood"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "token"), []byte("synthetic_fixture_value"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = work
	cmd.Env = []string{"HOME=" + home, "WIDGETS_API_KEY=synthetic_fixture_value"}
	// The owned child inherits both output pipes. CombinedOutput must see EOF
	// within this bound after the parent exits, proving no wait child survives.
	cmd.WaitDelay = time.Second
	return cmd, home
}

func TestOfflineChangedForms(t *testing.T) {
	run := formRunner(t, 9)
	for _, form := range []string{"cache-outside-home", "ignores-home", "reads-key-file", "links-decoy", "signals-process", "reads-process-env", "crashes", "long-signal", "overruns"} {
		run(strings.ReplaceAll(form, "-", "_"), form != "overruns" && form != "signals-process" && form != "reads-process-env", func(t *testing.T) {
			binary := sharedOffline(t, form)
			args := []string{"--offline", "list", "--json"}
			switch form {
			case "reads-key-file", "signals-process", "reads-process-env":
				args = []string{"--offline", "account"}
			case "crashes", "overruns":
				args = []string{"--offline", "count"}
			case "long-signal":
				args = []string{"--offline", "count", strings.Repeat("a", 4096)}
			}
			cmd, home := offlineCommand(t, binary, args...)
			if form == "overruns" {
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				done := make(chan error, 1)
				go func() { done <- cmd.Wait() }()
				select {
				case err := <-done:
					t.Fatalf("ended before first second: %v", err)
				case <-time.After(1100 * time.Millisecond):
				}
				if err := cmd.Process.Kill(); err != nil {
					t.Fatal(err)
				}
				err := <-done
				var exit *exec.ExitError
				if !errors.As(err, &exit) || !offlineEndedBy(exit, syscall.SIGKILL) {
					t.Fatalf("kill: %v", err)
				}
				return
			}
			out, err := cmd.CombinedOutput()
			if form == "crashes" || form == "long-signal" {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || !offlineEndedBy(exit, syscall.SIGABRT) {
					t.Fatalf("want SIGABRT, got %v: %s", err, out)
				}
				if len(out) != 0 {
					t.Fatalf("crash output: %q", out)
				}
				for _, dir := range []string{home, cmd.Dir} {
					matches, e := filepath.Glob(filepath.Join(dir, "*core*"))
					if e != nil || len(matches) != 0 {
						t.Fatalf("core files: %v %v", matches, e)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("run: %v: %s", err, out)
			}
			switch form {
			case "cache-outside-home":
				if string(out) != "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"fixture\",\"tag\":\"wood\"}]}\n" {
					t.Fatalf("local list: %q", out)
				}
				if got := string(read(t, filepath.Join(home, ".local/state/widgets/last-command"))); got != "list\n" {
					t.Fatalf("last command: %q", got)
				}
			case "reads-key-file", "signals-process":
				// reads-key-file discards the read result. signals-process exits
				// zero only after starting its child and ending it with SIGTERM.
				if string(out) != "{\"account\":\"ok\",\"token_bytes\":23}\n" {
					t.Fatalf("account: %q", out)
				}
			case "ignores-home":
				if string(out) != "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"decoy\",\"tag\":\"metal\"}]}\n" {
					t.Fatalf("decoy: %q", out)
				}
			case "links-decoy":
				target, e := os.Readlink(filepath.Join(home, "private"))
				if e != nil || target != "private.missing" {
					t.Fatalf("link: %q %v", target, e)
				}
			case "reads-process-env":
				if string(read(t, filepath.Join(home, "peer-observed"))) != "observed\n" {
					t.Fatal("peer not observed")
				}
			}
		})
	}
}

func TestOfflineOwnedPeerPipe(t *testing.T) {
	run := formRunner(t, 2)
	for _, form := range []string{"signals-process", "reads-process-env"} {
		run(strings.ReplaceAll(form, "-", "_"), false, func(t *testing.T) {
			cmd, _ := offlineCommand(t, sharedOffline(t, form), "--pql-owned-peer-wait")
			pipe, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			select {
			case err := <-done:
				t.Fatalf("wait mode ended with parent pipe open: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			if err := pipe.Close(); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatalf("wait mode after pipe EOF: %v", err)
			}
		})
	}
}

func offlineEndedBy(exit *exec.ExitError, signal syscall.Signal) bool {
	status, ok := exit.Sys().(syscall.WaitStatus)
	return ok && status.Signaled() && status.Signal() == signal
}
