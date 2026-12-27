package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"unsafe"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestSteeringClaudeProcessFault(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "process")
	suitebuild.Build(t, "internal/unconfined/testdata/claude-process", "", binary)
	for _, mode := range []string{"Clean", "ReaderFault", "HeldPipe"} {
		t.Run(mode, func(t *testing.T) {
			childMode := "result"
			if mode == "HeldPipe" {
				childMode = "result_child"
			}
			p, err := unconfined.StartClaude(unconfined.ClaudeOptions{Path: binary, Directory: t.TempDir(), Args: []string{childMode}, ScanOverlap: 1, LineLimit: 1000})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { p.Stop(); p.Wait() })
			done := make(chan struct{})
			cleanup := &claudeCleanup{request: make(chan struct{}), done: make(chan struct{})}
			a := &steeringClaude{process: p, processDone: done, cleanup: cleanup, timeout: time.Second, stopBound: claudeStopBound}
			// Use the real waiter and cleanup path with a reader's closed-pipe error.
			cause := &os.PathError{Op: "read", Path: "synthetic stdout pipe", Err: os.ErrClosed}
			go a.waitProcess(p, func() unconfined.ClaudeResult {
				result := p.Wait()
				if mode == "ReaderFault" {
					result.Err = errors.Join(result.Err, cause)
				}
				return result
			}, done, cleanup)
			out, err := a.Send(context.Background(), "synthetic request")
			if mode == "ReaderFault" {
				if !isSteeringEngineFault(err) || !errors.Is(err, os.ErrClosed) {
					t.Fatalf("reader failure became observations: %+v %v", out, err)
				}
				if out.End != "" {
					t.Fatalf("fault returned trial evidence: %+v", out)
				}
				if err := a.Stop(); !isSteeringEngineFault(err) {
					t.Fatalf("repeat stop lost fault: %v", err)
				}
				if !isSteeringEngineFault(cleanup.err) {
					t.Fatalf("cleanup lost fault: %v", cleanup.err)
				}
			} else if err != nil || out.Text != "synthetic request" {
				t.Fatalf("clean observations %+v %v", out, err)
			}
			if a.process != nil {
				t.Fatal("cleanup retained ended process")
			}
			if mode == "HeldPipe" {
				time.Sleep(2100 * time.Millisecond)
			}
		})
	}
}

func TestSteeringClaudeInterruptWaitBound(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "stream"), filepath.Join(dir, "helper")
	suitebuild.Build(t, "cmd/pql/testdata/claude-stream", "", binary)
	suitebuild.Build(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage})
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(claudeResultLine), 0600)
	f.agent.stopBound = 200 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.options.End = func(string, *string) { cancel() }
	if _, err := f.launch(t); err != nil {
		t.Fatal(err)
	}
	// Hold the completion notification beyond the stop bound while real cleanup
	// still owns and stops the synthetic process.
	held := make(chan struct{})
	originalCleanup := f.agent.cleanup
	stalledCleanup := &claudeCleanup{request: make(chan struct{}), done: make(chan struct{})}
	f.agent.cleanup = stalledCleanup
	t.Cleanup(func() { f.agent.cleanup = originalCleanup })
	f.agent.processDone = held
	type answer struct {
		out agent.Observations
		err error
	}
	returned := make(chan answer, 1)
	go func() { out, err := f.agent.Send(ctx, "synthetic request"); returned <- answer{out, err} }()
	select {
	case got := <-returned:
		close(held)
		select {
		case <-stalledCleanup.request:
		default:
			t.Error("waiter cleanup was not requested")
		}
		f.agent.cleanup = originalCleanup
		f.agent.stopBound = 30 * time.Second
		if err := f.agent.Stop(); err != nil {
			t.Fatal(err)
		}
		if !isSteeringEngineFault(got.err) || !errors.Is(got.err, context.Canceled) {
			t.Fatalf("bound did not report engine fault: %v", got.err)
		}
		if got.out.Text != "synthetic request" || got.out.End != "result" || got.out.Cost == nil || *got.out.Cost != "0.125" {
			t.Fatalf("finished observations lost: %+v", got.out)
		}
	case <-time.After(5 * f.agent.stopBound):
		close(held)
		close(stalledCleanup.done)
		<-returned
		t.Fatal("interrupt wait exceeded stop bound")
	}
	f.cleaned(t)
}

func TestSteeringClaudeClearCallbacks(t *testing.T) {
	a := &steeringClaude{fixedEnd: func() string { return "result" }, streamObserve: func(string, []byte) {}, credentialFound: func() {}, streamStop: func(string) {}}
	a.outputMu.Lock()
	entered, done := make(chan struct{}), make(chan struct{})
	go func() {
		close(entered)
		a.clearCallbacks(func() { a.fixedEnd = nil; a.streamObserve = nil; a.credentialFound = nil; a.streamStop = nil })
		close(done)
	}()
	<-entered
	select {
	case <-done:
		a.outputMu.Unlock()
		t.Fatal("callbacks cleared while reader held lock")
	case <-time.After(30 * time.Millisecond):
	}
	if a.fixedEnd == nil || a.streamObserve == nil || a.credentialFound == nil || a.streamStop == nil {
		a.outputMu.Unlock()
		t.Fatal("reader callbacks changed under lock")
	}
	a.outputMu.Unlock()
	<-done
	if a.fixedEnd != nil || a.streamObserve != nil || a.credentialFound != nil || a.streamStop != nil {
		t.Fatal("callbacks retained")
	}
}

func TestSteeringClaudeCleanupGroupFault(t *testing.T) {
	cause := errors.New("synthetic process query failure")
	a := &steeringClaude{}
	err := a.cleanupProcess(nil, unconfined.ClaudeResult{Err: cause, GroupMayBeRunning: true})
	var stop *agent.StopError
	if !isSteeringEngineFault(err) || !errors.Is(err, cause) || !errors.As(err, &stop) {
		t.Fatalf("uncertain group hid process fault: %v", err)
	}
}

// Closing the actual read end injects a pipe fault without replacing Launch's
// waiter. Reflection is confined to this test because the pipe is private to
// unconfined and production has no reader-fault injection interface.
func TestSteeringClaudeLaunchReaderFault(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "stream")
	suitebuild.Build(t, "cmd/pql/testdata/claude-stream", "", binary)
	f := newClaudeLaunchFixture(t, binary, binary, "serve", nil, 20*time.Second)
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"trial":true,"stream_end":"never"}`), 0600)
	o := loggedTrialOptions(t)
	o.BeforeSend = func(agent.SessionReport) error {
		f.agent.mu.Lock()
		p := f.agent.process
		f.agent.mu.Unlock()
		if p == nil {
			t.Fatal("process is nil")
		}
		stdout := reflect.ValueOf(p).Elem().FieldByName("stdout")
		if !stdout.IsValid() || stdout.Kind() != reflect.Pointer || stdout.IsNil() {
			t.Fatalf("stdout field missing, not a pointer, or nil")
		}
		if stdout.Elem().Kind() != reflect.Struct {
			t.Fatalf("stdout target is not a struct")
		}
		field := stdout.Elem().FieldByName("file")
		if !field.IsValid() || field.Kind() != reflect.Pointer || field.Type() != reflect.TypeFor[*os.File]() || field.IsNil() || !field.CanAddr() {
			t.Fatalf("file field missing, not an addressable *os.File, or nil")
		}
		file := *(**os.File)(unsafe.Pointer(field.UnsafeAddr()))
		if err := file.Close(); err != nil {
			return err
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := runSteeringTrial(ctx, trialClaude{f.agent, f.capture}, o)
	if !isSteeringEngineFault(err) || !errors.Is(err, os.ErrClosed) {
		t.Fatalf("Launch reader fault did not end trial as engine fault: %v", err)
	}
	if !isSteeringEngineFault(f.agent.cleanup.resultErr) {
		t.Error("Launch waiter lost reader fault")
	}
	f.cleaned(t)
	// The fault is intentionally retained for repeated Stop callers. The
	// fixture's cleanup has already been exercised and must not report it anew.
	f.agent.mu.Lock()
	f.agent.cleanup = nil
	f.agent.mu.Unlock()
}
