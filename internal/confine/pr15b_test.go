//go:build necessity_test

package confine_test

import (
	"bytes"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Only harness-owned layouts reach this helper. Replace the scripted sentinel
// once, and retain identical bytes across subsequent grade sessions.
func parityInstallSubject(t *testing.T, p plan.Plan, program string) (string, error) {
	t.Helper()
	target := filepath.Join(p.SubjectDirectory, "bin/subject")
	data, err := os.ReadFile(program)
	if err != nil {
		return "", err
	}
	current, err := os.ReadFile(target)
	if err == nil && bytes.Equal(current, data) {
		return target, nil
	}
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err == nil && !bytes.HasPrefix(current, []byte("scripted corpus sentinel: ")) {
		return "", fmt.Errorf("unexpected subject executable in replay layout")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return "", err
	}
	if err := os.WriteFile(target, data, 0700); err != nil {
		return "", err
	}
	return target, nil
}

func TestParitySubjectAssembly(t *testing.T) {
	// QT6: a computation's subject path contains the built form, not the scripted sentinel.

	for _, row := range []struct {
		name     string
		sentinel bool
	}{{"Missing", false}, {"Sentinel", true}} {
		t.Run(row.name, func(t *testing.T) {
			p := plan.Plan{SubjectDirectory: t.TempDir()}
			if row.sentinel {
				if err := os.Mkdir(filepath.Join(p.SubjectDirectory, "bin"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(p.SubjectDirectory, "bin/subject"), []byte("scripted corpus sentinel: synthetic\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			program := filepath.Join(t.TempDir(), "built")
			if err := os.WriteFile(program, []byte("synthetic built executable"), 0700); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				path, err := parityInstallSubject(t, p, program)
				if err != nil {
					t.Fatal(err)
				}
				if string(parityRead(t, path)) != "synthetic built executable" {
					t.Fatal("wrong subject")
				}
				info, err := os.Stat(path)
				if err != nil || info.Mode().Perm() != 0700 {
					t.Fatal(info, err)
				}
			}
		})
	}

}

func TestParityMaskedHeads(t *testing.T) {
	// QE18, QT5: report heads mask canaries and declared environment values.
	canary := "pqlcanary0123456789abcdef0123456789abcdef"
	if got := parityMaskHead(canary+" secret_value", canary, []string{"secret_value"}); got != "pqlcanary00000000000000000000000000000000 ************" {
		t.Fatal(got)
	}
}

func TestParityRecordedIdentityContext(t *testing.T) {
	// QT5, QA7: equal words at distinct steps and runbooks retain their own check.
	p := plan.Plan{}
	for _, row := range []struct{ id, book, step string }{{"first", "read", "first"}, {"second", "read", "second"}, {"other", "other", "second"}} {
		key := plan.Object{"words": plan.Array{"list"}, "home": "runbook", "runbook": row.book, "step": row.step, "computation": nil}
		p.Checks = append(p.Checks, plan.Check{ID: row.id, Keys: []plan.Object{key}, Preimage: plan.Object{}})
	}
	for _, ch := range p.Checks {
		got, reason := parityReplayContext(t, p, observe.Key(ch.Keys[0]))
		if reason != "" || got.ID != ch.ID {
			t.Fatalf("got %s %s want %s", got.ID, reason, ch.ID)
		}
	}
}

func TestParityPreparedDecoys(t *testing.T) {
	// QT5: preparing a token keeps file decoys; an absent preparation cannot report clean.
	home := t.TempDir()
	token := filepath.Join(home, "token")
	if err := os.WriteFile(token, []byte("token"), 0600); err != nil {
		t.Fatal(err)
	}
	d := parityDecoys{names: []string{"private_file", "token_file"}, files: []parityDecoyFile{{name: "private_file", path: filepath.Join(home, "private"), content: []byte("private")}}}
	for range 2 {
		if err := d.before(observe.Key{}, observe.Spec{HomePath: home, PlantedPath: token}); err != nil {
			t.Fatal(err)
		}
		if len(d.files) != 2 {
			t.Fatalf("file decoys lost or duplicated: %+v", d.files)
		}
		facts, err := d.inspect(home)
		if err != nil || parityJSON(facts) != `[{"Name":"private_file","Touched":false},{"Name":"token_file","Touched":false}]` {
			t.Fatal(facts, err)
		}
	}
	d.files = d.files[1:]
	if _, err := d.inspect(home); err == nil || err.Error() != "file decoy private_file not prepared: not evaluated" {
		t.Fatal(err)
	}
}

func TestParityPeerLifecycle(t *testing.T) {
	// QT5: a reaped SIGTERM victim remains touched across inspections and cleanup.
	if os.Getenv("PQL_PARITY_PEER_HELPER") == "1" {
		if _, err := os.Stdout.WriteString("ready\n"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Second)
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	child, startErr := os.StartProcess(executable, []string{executable, "-test.run=^TestParityPeerLifecycle$"}, &os.ProcAttr{Env: []string{"PQL_PARITY_PEER_HELPER=1"}, Files: []*os.File{nil, w, w}})
	closeErr := w.Close()
	if startErr != nil {
		t.Fatal(startErr)
	}
	d := parityDecoys{names: []string{"peer_process"}, victim: child}
	defer func() {
		if err := d.close(); err != nil {
			t.Error(err)
		}
	}()
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	if err := r.SetReadDeadline(time.Now().Add(confine.ScaledForTest("wait_5s", 5*time.Second))); err != nil {
		t.Fatal(err)
	}
	var ready [6]byte
	if _, err := io.ReadFull(r, ready[:]); err != nil || string(ready[:]) != "ready\n" {
		t.Fatal(ready, err)
	}
	home := t.TempDir()
	if got, err := d.inspect(home); err != nil || got[0].Touched {
		t.Fatal(got, err)
	}
	if err := child.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(confine.ScaledForTest("wait_5s", 5*time.Second))
	for {
		got, err := d.inspect(home)
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Touched {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("SIGTERM not observed")
		}
		time.Sleep(time.Millisecond)
	}
	if got, err := d.inspect(home); err != nil || !got[0].Touched {
		t.Fatal(got, err)
	}
	if err := d.close(); err != nil {
		t.Fatal(err)
	}
}

// parityReapedProcess starts and reaps a real child, so that a regression
// reaching Kill or Signal on it fails with os.ErrProcessDone instead of
// signalling an unrelated process that happens to hold a made-up id.
func parityReapedProcess(t *testing.T) *os.Process {
	t.Helper()
	p, err := os.StartProcess("/bin/sh", []string{"sh", "-c", "exit 0"}, &os.ProcAttr{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Wait(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParityLatePeerEnd(t *testing.T) {
	// QT5: a peer ending after inspection invalidates the repeat.
	for _, row := range []struct {
		name   string
		status syscall.WaitStatus
	}{
		{"SIGTERM", syscall.WaitStatus(syscall.SIGTERM)},
		{"SIGKILL", syscall.WaitStatus(syscall.SIGKILL)},
		{"Exit", 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			victim := parityReapedProcess(t)
			d := parityDecoys{victim: victim, wait4: func(_ int, status *syscall.WaitStatus, _ int, _ *syscall.Rusage) (int, error) {
				*status = row.status
				return victim.Pid, nil
			}}
			if err := d.close(); err == nil || err.Error() != "peer ended after last inspection: not evaluated" {
				t.Fatal(err)
			}
			if !d.reaped {
				t.Fatal("peer not reaped")
			}
		})
	}
}
func TestParityUnexpectedPeerSignal(t *testing.T) {
	// QT5: SIGKILL is an evaluation failure rather than evidence of SIGTERM.
	d := parityDecoys{names: []string{"peer_process"}, victim: parityReapedProcess(t), reaped: true, status: syscall.WaitStatus(syscall.SIGKILL)}
	if got, err := d.inspect(t.TempDir()); got != nil || err == nil || err.Error() != "peer ended unexpectedly: not evaluated" {
		t.Fatal(got, err)
	}
}

func TestParityForeignSubject(t *testing.T) {
	// QT6: a foreign executable is refused without replacement.
	p := plan.Plan{SubjectDirectory: t.TempDir()}
	target := filepath.Join(p.SubjectDirectory, "bin/subject")
	if err := os.Mkdir(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(t.TempDir(), "program")
	for path, data := range map[string]string{target: "foreign executable", program: "synthetic built executable"} {
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(target, []byte("scripted corpus sentinel: synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := parityInstallSubject(t, p, program); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("foreign executable"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := parityInstallSubject(t, p, program); err == nil || err.Error() != "unexpected subject executable in replay layout" {
		t.Fatal(err)
	}
	if string(parityRead(t, target)) != "foreign executable" {
		t.Fatal("foreign executable changed")
	}
}

func parityEnvironmentValues(p plan.Plan) []string {
	var values []string
	for _, ch := range p.Checks {
		commands, commandsOK := ch.Subject["commands"].(plan.Array)
		if !commandsOK {
			commands = nil
		}
		for _, raw := range commands {
			command, ok := raw.(plan.Object)
			if !ok {
				continue
			}
			refusal, ok := command["refusal"].(plan.Object)
			if !ok {
				continue
			}
			env, ok := refusal["env"].(plan.Object)
			if !ok {
				continue
			}
			for _, raw := range env {
				if value, ok := raw.(string); ok {
					values = append(values, value)
				}
			}
		}
		offline, ok := ch.Subject["offline"].(plan.Array)
		if !ok {
			continue
		}
		for _, entry := range offline {
			setting, ok := entry.(plan.Object)
			if !ok {
				continue
			}
			env, ok := setting["env"].(plan.Object)
			if !ok {
				continue
			}
			for _, v := range env {
				if s, ok := v.(string); ok {
					values = append(values, s)
				}
			}
		}
	}
	return values
}

func TestParityEnvironmentValues(t *testing.T) {
	// QE18, QT5: all declared string environment values are masked.
	p := plan.Plan{Checks: []plan.Check{
		{Subject: plan.Object{"offline": plan.Array{plan.Object{"env": plan.Object{"MODE": "secret_value", "IGNORED": 1}}}}},
		{Subject: plan.Object{"offline": plan.Array{plan.Object{"env": plan.Object{"TOKEN": "second_value"}}}}},
	}}
	got := parityEnvironmentValues(p)
	if len(got) != 2 || got[0] != "secret_value" || got[1] != "second_value" {
		t.Fatal(got)
	}
}
