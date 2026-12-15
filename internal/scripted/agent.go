//go:build scripted || necessity_test

package scripted

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
)

// ScriptedAgent consumes entries only at Launch, after the caller starts the
// subject and freezes its list. A new instance owns a whole run's launch order.
type ScriptedAgent struct {
	script       AgentScript
	next         int
	current      *ScriptLaunch
	options      agent.LaunchOptions
	mu           sync.Mutex
	conn         net.Conn
	stopped      bool
	stopErr      error
	id           uint64
	sent         bool
	readDeadline time.Time
}

var _ agent.Agent = (*ScriptedAgent)(nil)

// NewAgent takes ownership of a script returned by ReadAgentScript. The caller
// must not modify it after this call. Validation and the file bound belong only
// to the reader; re-encoding a valid script can change its byte length.
func NewAgent(script *AgentScript) (*ScriptedAgent, error) {
	if script == nil {
		return nil, errors.New("agent_script_unreadable: no script")
	}
	return &ScriptedAgent{script: *script}, nil
}

func (s *ScriptedAgent) failure(row string, step int, cause error) error {
	launch, prompt := s.options.Launch, s.options.Prompt
	var cost *string
	if s.current != nil {
		cost = s.current.Cost
	}
	return &agent.LaunchFailure{Launch: &launch, Prompt: &prompt, Row: row, Step: step, Cause: cause, Cost: cost}
}
func (s *ScriptedAgent) dial(ctx context.Context) (net.Conn, error) {
	c, err := (&net.Dialer{}).DialContext(ctx, "unix", s.options.Socket)
	if err != nil {
		return nil, err
	}

	if err := gatewaywire.WriteHello(c, gatewaywire.Hello{Token: s.options.Token, BuildID: s.options.BuildID, Version: 1}, s.options.FrameBytes); err != nil {
		return nil, errors.Join(err, c.Close())
	}
	return c, nil
}

func (s *ScriptedAgent) Launch(ctx context.Context, options agent.LaunchOptions) (agent.SessionReport, error) {
	s.mu.Lock()
	active := s.conn != nil
	s.mu.Unlock()
	if active {
		return agent.SessionReport{}, errors.New("scripted agent still active")
	}
	s.options = options
	s.current = nil
	s.sent = false
	s.id = 0
	s.readDeadline = time.Now().Add(30 * time.Second)
	if s.next == len(s.script.Launches) {
		return agent.SessionReport{}, s.failure("launch_agent", 5, errors.New("script exhausted"))
	}
	entry := s.script.Launches[s.next]
	s.next++
	s.current = &entry
	if entry.Prompt != options.Prompt || entry.Launch == "exit" {
		return agent.SessionReport{}, s.failure("launch_agent", 5, errors.New("prompt mismatch or exit"))
	}
	if entry.Launch == "no_hello" {
		return agent.SessionReport{}, s.failure("launch_helper", 6, errors.New("no hello"))
	}
	c, err := s.dial(ctx)
	if err != nil {
		return agent.SessionReport{}, s.failure("launch_helper", 6, err)
	}
	s.mu.Lock()
	s.conn = c
	s.stopped = false
	s.mu.Unlock()
	// Context cancellation closes an in-flight frame read, including cancellation
	// without a deadline. Stop is safe to call from the collector's callback.
	cancel := context.AfterFunc(ctx, s.stop)
	defer cancel()
	failed := func(row string, step int, err error) (agent.SessionReport, error) {
		return agent.SessionReport{}, s.failure(row, step, errors.Join(err, s.Stop()))
	}
	if entry.Launch == "reconnect" {
		second, err := s.dial(ctx)
		if err != nil {
			return failed("launch_helper", 7, err)
		}
		stopRead := context.AfterFunc(ctx, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.stopErr = errors.Join(s.stopErr, second.SetReadDeadline(time.Now()))
		})
		if err = second.SetReadDeadline(s.readDeadline); err == nil {
			var b [1]byte
			_, err = second.Read(b[:])
		}
		stopRead()
		return failed("launch_helper", 7, errors.Join(err, second.Close()))
	}

	if _, err = s.rpc("initialize", json.RawMessage(`{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"scripted","version":"1.0"}}`)); err != nil {
		return failed("launch_helper", 7, err)
	}
	if err = s.notify("notifications/initialized"); err != nil {
		return failed("launch_helper", 7, err)
	}
	reply, err := s.rpc("tools/list", json.RawMessage(`{}`))
	if err != nil {
		return failed("launch_helper", 7, err)
	}
	var listing struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err = json.Unmarshal(reply, &listing); err != nil {
		return failed("launch_helper", 7, err)
	}
	names := make([]string, 0, len(listing.Tools))
	for _, t := range listing.Tools {
		names = append(names, t.Name)
	}
	report := agent.SessionReport{Models: slices.Clone(entry.ServedModels), Sampling: slices.Clone(s.script.Sampling), Servers: []agent.Server{{Name: "service", Status: "connected", Tools: slices.Clone(names)}}, Tools: slices.Clone(names), OutputStyle: "default", PermissionMode: "default", Cost: entry.Cost}
	if entry.Session != nil {
		switch *entry.Session {
		case "extra_server":
			report.Servers = append(report.Servers, agent.Server{Name: "other", Status: "connected"})
		case "not_connected":
			report.Servers[0].Status = "failed"
		case "tool_mismatch":
			report.Servers[0].Tools = append(report.Servers[0].Tools, "not_served")
		case "tool_search":
			report.ToolSearch = true
		case "deferred_tools":
			report.DeferredTools = true
		case "extension":
			report.Extensions = []string{"plugin"}
		}
		// A scripted session fault stands for the failed report bullet. Keep the
		// report available to the caller along with the step-eight failure.
		err := s.failure("launch_isolation", 8, fmt.Errorf("session reports %s", *entry.Session))
		return report, errors.Join(err, s.Stop())
	}
	return report, nil
}

func (s *ScriptedAgent) stream() (net.Conn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped || s.conn == nil {
		return nil, errors.New("scripted agent stopped")
	}
	return s.conn, nil
}
func (s *ScriptedAgent) write(v any) error {
	c, err := s.stream()
	if err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return gatewaywire.WriteFrame(c, b, s.options.FrameBytes)
}
func (s *ScriptedAgent) notify(method string) error {
	return s.write(map[string]any{"jsonrpc": "2.0", "method": method})
}
func (s *ScriptedAgent) rpc(method string, params json.RawMessage) (json.RawMessage, error) {
	s.id++
	if err := s.write(map[string]any{"jsonrpc": "2.0", "id": s.id, "method": method, "params": params}); err != nil {
		return nil, err
	}
	c, err := s.stream()
	if err != nil {
		return nil, err
	}
	if err := c.SetReadDeadline(s.readDeadline); err != nil {
		return nil, err
	}
	b, err := gatewaywire.ReadFrame(c, s.options.FrameBytes)
	if s.options.Observe != nil && len(b) > 0 {
		s.options.Observe(b)
	}
	if err != nil {
		return nil, err
	}
	var reply struct {
		ID     uint64          `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err = json.Unmarshal(b, &reply); err != nil {
		return nil, err
	}
	if reply.ID != s.id {
		return nil, errors.New("gateway response id mismatch")
	}
	if reply.Error != nil {
		return nil, &scriptRPCError{Payload: reply.Error}
	}
	if reply.Result == nil {
		return nil, errors.New("gateway response lacks result")
	}
	return reply.Result, nil
}

// A JSON-RPC error is a completed request, not a broken gateway transport.
type scriptRPCError struct{ Payload json.RawMessage }

func (e *scriptRPCError) Error() string { return "gateway response: " + string(e.Payload) }

func (s *ScriptedAgent) Send(ctx context.Context, text string) (agent.Observations, error) {
	if s.current == nil || s.sent {
		return agent.Observations{}, errors.New("scripted agent not ready for prompt")
	}
	if _, err := s.stream(); err != nil {
		return agent.Observations{}, err
	}
	s.sent = true
	// The gateway owns the forwarded call bound, including its past-bound reply.
	// Reads wait within the whole trial bound so that reply can reach the agent.
	s.readDeadline = time.Now().Add(1200 * time.Second)
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(s.readDeadline) {
		s.readDeadline = deadline
	}
	cancel := context.AfterFunc(ctx, s.stop)
	defer cancel()
	observation := agent.Observations{Text: text, Sampling: slices.Clone(s.script.Sampling), Calls: []agent.Call{}, Messages: []agent.Message{}, Models: []string{}, End: *s.current.End, Cost: s.current.Cost}
	stopped := false
	var serveErr error
	for mi, message := range s.current.Messages {
		if stopped {
			break
		}
		model := s.script.Model
		if message.Model != nil {
			model = *message.Model
		}
		observation.Models = append(observation.Models, model)
		if message.Refuses != nil && *message.Refuses {
			observation.Refusals = append(observation.Refusals, mi)
		}
		reported := message
		reported.Calls = []ScriptCall{}
		for ci, call := range message.Calls {
			omitted := slices.Contains(message.Omitted, ci)
			rejected := slices.Contains(message.Rejected, ci)
			unsent := slices.Contains(message.Unsent, ci) || stopped
			fact := agent.Call{Message: mi, Name: call.Name, Arguments: slices.Clone(call.Arguments), Rejected: rejected, Unsent: unsent && !rejected}
			if !rejected && !unsent {
				params, err := json.Marshal(call)
				if err != nil {
					return observation, err
				}
				result, err := s.rpc("tools/call", params)
				var rpcError *scriptRPCError
				if errors.As(err, &rpcError) {
					fact.RPCError = slices.Clone(rpcError.Payload)
				} else if err != nil {
					stopped = true
					serveErr = err
					fact.Unsent = true
				} else {
					fact.Reply = result
				}
			}
			if omitted {
				continue
			}
			reported.Calls = append(reported.Calls, call)
			observation.Calls = append(observation.Calls, fact)
		}
		raw, err := json.Marshal(reported)
		if err != nil {
			return observation, err
		}
		if s.options.Observe != nil {
			s.options.Observe(raw)
		}
		observation.Messages = append(observation.Messages, agent.Message{Model: model, Value: raw})
	}
	if stopped {
		observation.End = "harness_stop"
		observation.Cost = nil
		return observation, serveErr
	}
	if s.current.Evidence != nil {
		observation.Evidence = append(observation.Evidence, *s.current.Evidence)
		if *s.current.Evidence == "transcript_unclassified" {
			observation.End = "harness_stop"
		}
	}
	if observation.End == "timeout" || observation.End == "no_result" {
		observation.Cost = nil
	}
	return observation, nil
}

// Stop closes only this agent's connection. Repeated calls have no effect.
func (s *ScriptedAgent) Stop() error {
	s.stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.stopErr
	s.stopErr = nil
	return err
}

// Cancellation retains close errors for the caller's eventual Stop.
func (s *ScriptedAgent) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true
	if s.conn != nil {
		s.stopErr = errors.Join(s.stopErr, s.conn.Close())
		s.conn = nil
	}
}
