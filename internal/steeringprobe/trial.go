//go:build steering_probe

package steeringprobe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"syscall"
	"time"
)

// Drive reads the optional control report before sending one task prompt, then drains output.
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
	controls := make(chan ControlResponse)
	routeDone := make(chan struct{})
	go func() { done <- readStream(stdout, initialized, controls, routeDone) }()
	wall := time.NewTimer(wallBound)
	defer wall.Stop()
	initTimer := time.NewTimer(initBound)
	defer initTimer.Stop()
	timeout := false
	var initAt, promptAt time.Time
	var early *Trial
	var writeErr error
	stopped := false
	routeStopped := false
	if l.route != "" {
		sequence := 0
		request := func(subtype string) (ControlResponse, bool) {
			sequence++
			id := fmt.Sprintf("pql-%s-%d", l.route, sequence)
			written := make(chan error, 1)
			go func() {
				written <- json.NewEncoder(stdin).Encode(map[string]any{"type": "control_request", "request_id": id, "request": map[string]string{"subtype": subtype}})
			}()
			select {
			case writeErr = <-written:
				if writeErr != nil {
					// A closed input pipe can precede the reader observing EOF.
					select {
					case t := <-done:
						early = &t
						writeErr = nil
					case <-initTimer.C:
					case <-wall.C:
						timeout = true
					}
					return ControlResponse{}, false
				}
			case t := <-done:
				early = &t
				return ControlResponse{}, false
			case <-initTimer.C:
				return ControlResponse{}, false
			case <-wall.C:
				timeout = true
				return ControlResponse{}, false
			}
			for {
				select {
				case response := <-controls:
					var envelope controlEnvelope
					if json.Unmarshal(response.Raw, &envelope) == nil && envelope.Response.RequestID == id {
						return response, true
					}
				case t := <-done:
					early = &t
					return ControlResponse{}, false
				case <-initTimer.C:
					return ControlResponse{}, false
				case <-wall.C:
					timeout = true
					return ControlResponse{}, false
				}
			}
		}
		_, ok := request("initialize")
		connected := false
		for ok && !connected {
			var response ControlResponse
			response, ok = request("mcp_status")
			connected = ok && connectedServer(response, probeServerName) != nil
			if ok && !connected {
				timer := time.NewTimer(250 * time.Millisecond)
				select {
				case <-timer.C:
				case t := <-done:
					early = &t
					ok = false
				case <-initTimer.C:
					ok = false
				case <-wall.C:
					timeout = true
					ok = false
				}
				timer.Stop()
			}
		}
		if connected {
			_, ok = request("get_context_usage")
		}
		close(routeDone)
		if !connected || !ok {
			routeStopped = true
			// Kill the group even after an early exit: the gateway helper may outlive Claude Code.
			// macOS reports EPERM, not ESRCH, for a group whose members have all exited.
			stopErr := l.Stop()
			if early != nil && errors.Is(stopErr, syscall.EPERM) {
				stopErr = nil
			}
			writeErr = errors.Join(writeErr, stopErr)
			stopped = true
			if early == nil {
				t := <-done
				early = &t
			}
		}
	} else {
		close(routeDone)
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
		written := sendUser(stdin, prompt)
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
	t.PromptAt, t.RouteMarker, t.RouteStopped = promptAt, l.route, routeStopped
	return t, errors.Join(writeErr, closeErr)
}

func sendUser(stdin io.Writer, content string) <-chan error {
	written := make(chan error, 1)
	go func() {
		written <- json.NewEncoder(stdin).Encode(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": profileFraming + "\n\n" + content}})
	}()
	return written
}
