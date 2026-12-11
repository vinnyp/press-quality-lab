//go:build steering_probe

package steeringprobe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Drive sends the optional session-report request, waits for initialization or
// its bound, sends one task prompt, then drains output.
// Launch ownership remains with the caller, which must Close it after Drive returns.
func Drive(l *Launch, prompt string, initBound, wallBound time.Duration) (Trial, error) {
	if initBound <= 0 || wallBound <= 0 {
		return Trial{}, fmt.Errorf("positive trial bounds required")
	}
	stdin, err := l.Cmd.StdinPipe()
	if err != nil {
		return Trial{}, err
	}
	stdout, err := l.Cmd.StdoutPipe()
	if err != nil {
		return Trial{}, errors.Join(err, stdin.Close())
	}
	var stderr bytes.Buffer
	l.Cmd.Stderr = &stderr
	if err := l.Cmd.Start(); err != nil {
		return Trial{}, errors.Join(err, stdin.Close(), stdout.Close())
	}
	initialized := make(chan time.Time, 1)
	done := make(chan Trial, 1)
	go func() { done <- readStream(stdout, initialized) }()
	wall := time.NewTimer(wallBound)
	defer wall.Stop()
	initTimer := time.NewTimer(initBound)
	defer initTimer.Stop()
	timeout := false
	var initAt, promptAt time.Time
	var early *Trial
	var writeErr error
	stopped := false
	if l.route != "" {
		written := make(chan error, 1)
		go func() {
			written <- json.NewEncoder(stdin).Encode(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": l.route}})
		}()
		select {
		case writeErr = <-written:
			if writeErr != nil {
				writeErr = errors.Join(writeErr, l.Stop())
				stopped = true
				t := <-done
				early = &t
			}
		case <-wall.C:
			timeout = true
			writeErr = errors.Join(l.Stop(), <-written)
			stopped = true
		}
	}
	if !timeout && early == nil {
		select {
		case initAt = <-initialized:
		case <-initTimer.C:
		case t := <-done:
			early = &t
		case <-wall.C:
			timeout = true
		}
	}
	if !timeout && early == nil {
		promptAt = time.Now()
		written := make(chan error, 1)
		go func() {
			written <- json.NewEncoder(stdin).Encode(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": prompt}})
		}()
		select {
		case writeErr = <-written:
		case <-wall.C:
			timeout = true
			writeErr = l.Stop()
			stopped = true
			writeErr = errors.Join(writeErr, <-written)
		}
	}
	closeErr := stdin.Close()
	var t Trial
	if early != nil {
		t = *early
	} else if timeout {
		if !stopped {
			writeErr = errors.Join(writeErr, l.Stop())
		}
		t = <-done
	} else {
		select {
		case t = <-done:
		case <-wall.C:
			timeout = true
			writeErr = errors.Join(writeErr, l.Stop())
			t = <-done
		}
	}
	waited := make(chan error, 1)
	go func() { waited <- l.Cmd.Wait() }()
	var waitErr error
	if timeout {
		waitErr = <-waited
	} else {
		select {
		case waitErr = <-waited:
		case <-wall.C:
			timeout = true
			writeErr = errors.Join(writeErr, l.Stop())
			waitErr = <-waited
		}
	}
	if waitErr != nil {
		t.ProcessError = waitErr.Error()
	}
	if initAt.IsZero() {
		select {
		case initAt = <-initialized:
		default:
		}
	}
	before := !initAt.IsZero() && (promptAt.IsZero() || initAt.Before(promptAt))
	t.Stderr, t.InitBeforePrompt, t.TimedOut = stderr.String(), before, timeout
	return t, errors.Join(writeErr, closeErr)
}
