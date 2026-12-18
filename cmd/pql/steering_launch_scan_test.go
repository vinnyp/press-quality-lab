package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestClaudeLaunchScan(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "stream"), filepath.Join(dir, "helper")
	suitebuild.Build(t, "cmd/pql/testdata/claude-stream", "", binary)
	suitebuild.Build(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	controls := []string{launchInitialize, launchStatus, launchUsage}
	t.Run("TokenAndEnvironment", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		f.agent.arguments = []string{"__pql_gateway"}
		f.options.Token = strings.Repeat("0123456789abcdef", 2)
		writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"echo_launch"}`), 0600)
		subject := livemask.New([]livemask.Credential{{Value: f.options.Token, Secret: true}, {Value: "synthetic-live-env-value", Secret: true}}, nil)
		// The artifact matcher includes these values; the reader must not use it.
		if !subject.ContainsCredential(f.options.Token) {
			t.Fatal("fixture matcher missing token")
		}
		scoped := newSteeringClaude(f.agent.copy, f.agent.model, f.agent.command, f.agent.arguments, f.agent.credential, f.agent.credentialEnv, f.agent.workspace, f.agent.timeout)
		f.agent.scan = scoped.scan
		var echoed bool
		f.options.Observe = func(raw []byte) {
			if strings.Contains(string(raw), f.options.Token) && strings.Contains(string(raw), "synthetic-live-env-value") {
				echoed = true
			}
		}
		if _, err := f.launch(t); err != nil {
			t.Fatal(err)
		}
		if !echoed {
			t.Fatal("status did not echo the actual launch token and environment value")
		}
	})
	t.Run("UnterminatedCredential", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls, 10*time.Second)
		writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"never"}`), 0600)
		writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte("synthetic-claude-credential"), 0600)
		log := steering.NewTrialLog()
		f.agent.fixedEnd = func() string { return log.Snapshot().End }
		f.agent.credentialFound = func() {
			if err := log.ReportEvidence("claude_credential_seen"); err != nil {
				t.Error(err)
			}
			f.agent.mu.Lock()
			p := f.agent.process
			f.agent.mu.Unlock()
			p.Stop()
		}
		if _, err := f.launch(t); err != nil {
			t.Fatal(err)
		}
		if err := log.PromptSent(); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		out, err := f.agent.Send(context.Background(), "synthetic prompt")
		if err != nil || out.End != "harness_stop" || time.Since(start) > 3*time.Second {
			t.Fatalf("stop end=%s error=%v duration=%s", out.End, err, time.Since(start))
		}
		snap := log.Snapshot()
		if len(snap.Evidence) != 1 || snap.Evidence[0].Row != "claude_credential_seen" {
			t.Fatalf("evidence %+v", snap)
		}
	})
	t.Run("LaunchStderr", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"launch_stderr","stderr":"startup detail synthetic-claude-credential synthetic-subject-key\u001b"}`), 0600)
		f.options.Hello = make(chan struct{})
		_, err := f.launch(t)
		var failure *agent.LaunchFailure
		if !errors.As(err, &failure) || failure.Row != "launch_agent" {
			t.Fatalf("failure %v", err)
		}
		masker := record.NewMasker(nil, []string{"synthetic-subject-key"})
		masker.SetClaudeCredential(livemask.NewClaudeCredential("synthetic-claude-credential"))
		var diagnostic bytes.Buffer
		steeringTrialDiagnostic(&diagnostic, masker, f.agent.ContainsClaudeCredential, err)
		text := diagnostic.String()
		if !strings.Contains(text, "startup detail "+strings.Repeat("*", 27)) || strings.Contains(text, "synthetic-subject-key") || strings.Contains(text, "synthetic-claude-credential") || strings.ContainsRune(text, '\x1b') {
			t.Fatalf("launch stderr missing or unmasked")
		}
	})
	t.Run("BoundedStderrTail", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		meta, err := json.Marshal(map[string]string{"stream_end": "launch_stderr", "stderr": "discarded-prefix" + strings.Repeat("x", (1<<20)+5000) + "tail-detail"})
		if err != nil {
			t.Fatal(err)
		}
		writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), meta, 0600)
		f.options.Hello = make(chan struct{})
		_, err = f.launch(t)
		if err == nil {
			t.Fatal("launch unexpectedly passed")
		}
		_, tail, ok := strings.Cut(err.Error(), "claude code stderr: ")
		if !ok || len(tail) != 4096 || !strings.HasSuffix(tail, "tail-detail") || strings.Contains(tail, "discarded-prefix") {
			t.Fatal("stderr tail was not bounded or did not retain the ending")
		}
	})
	t.Run("CredentialAcrossTailCut", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		credential := "synthetic-claude-credential"
		// The last 4096 bytes begin five bytes into the credential.
		stderr := strings.Repeat("x", 5000) + credential + strings.Repeat("z", 4096-(len(credential)-5)-11) + "tail-detail"
		meta, err := json.Marshal(map[string]string{"stream_end": "launch_stderr", "stderr": stderr})
		if err != nil {
			t.Fatal(err)
		}
		writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), meta, 0600)
		f.options.Hello = make(chan struct{})
		_, err = f.launch(t)
		if err == nil {
			t.Fatal("launch unexpectedly passed")
		}
		_, tail, ok := strings.Cut(err.Error(), "claude code stderr: ")
		if !ok || len(tail) != 4096 || !strings.HasSuffix(tail, "tail-detail") {
			t.Fatal("bounded diagnostic tail missing")
		}
		for i := 0; i+8 <= len(credential); i++ {
			if strings.Contains(tail, credential[i:i+8]) {
				t.Fatal("diagnostic tail contains a credential fragment")
			}
		}
	})
	t.Run("ReaderBeforePromptMark", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"before_prompt"}`), 0600)
		o := loggedTrialOptions(t)
		var report func(string)
		o.WatchCauses = func(fn func(string)) func() { report = fn; return func() {} }
		found := make(chan struct{}, 1)
		f.agent.credentialFound = func() {
			report("claude_credential_seen")
			select {
			case found <- struct{}{}:
			default:
			}
		}
		marked, sent := false, false
		o.BeforeSend = func(agent.SessionReport) error {
			if err := os.WriteFile(f.log+".release", nil, 0600); err != nil {
				return err
			}
			select {
			case <-found:
				return nil
			case <-time.After(time.Second):
				return errors.New("reader did not report before mark")
			}
		}
		o.StorePromptSent = func() error { marked = true; return nil }
		a := &loggedTrialAgent{launch: func() error { _, err := f.launch(t); return err }, send: func() (agent.Observations, error) { sent = true; return agent.Observations{End: "result"}, nil }}
		_, err := runSteeringTrial(context.Background(), a, o)
		var failure *agent.LaunchFailure
		if !errors.As(err, &failure) || failure.Row != "launch_isolation" || marked || sent {
			t.Fatalf("reader window marked=%t sent=%t error=%v", marked, sent, err)
		}
	})
	t.Run("StartCause", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		if err := os.Chmod(f.agent.copy.Path, 0600); err != nil {
			t.Fatal(err)
		}
		_, err := f.launch(t)
		var failure *agent.LaunchFailure
		if !errors.Is(err, os.ErrPermission) || !errors.As(err, &failure) || failure.Row != "launch_agent" {
			t.Fatalf("start cause lost: %v", err)
		}
	})
	t.Run("DigestCause", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		if err := os.Remove(f.agent.copy.Path); err != nil {
			t.Fatal(err)
		}
		_, err := f.launch(t)
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("digest cause lost: %v", err)
		}
	})
}

func TestClaudeCredentialBeforePromptMark(t *testing.T) {
	o := loggedTrialOptions(t)
	var report func(string)
	o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
	marked, sent := false, false
	o.BeforeSend = func(agent.SessionReport) error { report("claude_credential_seen"); return nil }
	o.StorePromptSent = func() error { marked = true; return nil }
	a := &loggedTrialAgent{send: func() (agent.Observations, error) { sent = true; return agent.Observations{End: "result"}, nil }}
	_, err := runSteeringTrial(context.Background(), a, o)
	var failure *agent.LaunchFailure
	if !errors.As(err, &failure) || failure.Row != "launch_isolation" || marked || sent {
		t.Fatalf("pre mark credential: marked=%t sent=%t error=%v", marked, sent, err)
	}
}
