// Package agent defines observations from an agent under test. It makes no
// decisions about trial outcomes, errored rows, pools, or verdicts.
package agent

import (
	"context"
	"encoding/json"
)

// Agent is launched once per trial. Send receives the complete user text;
// its caller owns framing, durable marks, masking, and journal comparison.
// Stop may be called more than once, concurrently with Send, and must unblock it.
// It returns a StopError when the agent may still be running.
type Agent interface {
	Launch(context.Context, LaunchOptions) (SessionReport, error)
	Send(context.Context, string) (Observations, error)
	Stop() error
}

// LaunchOptions identifies the already-started trial gateway.
type LaunchOptions struct {
	Launch                         uint64
	Prompt, Socket, Token, BuildID string
	FrameBytes                     uint32
	// Started records the live process identity before launch checks continue.
	// Scripted agents do not call it. An error aborts the launch.
	Started func(pgid int, start string) error
	// Hello closes only after the trial helper hello is accepted at LS24 step 6.
	Hello <-chan struct{}
	// Served holds the served tool names in order.
	Served []string
	// Instructions is the served initialize instructions, decoded as string or nil.
	Instructions any
	// End fixes the trial end and cost once, before stopping the process or
	// closing its connection. Report evidence found earlier through Observe
	// first. It is valid only after the prompt has been sent; calling it during
	// Launch is an engine fault. Send must still return the complete observations.
	End func(end string, cost *string)
	// Observe receives each raw stream or standard-error chunk as it arrives.
	Observe func([]byte)
}

// LaunchFailure names the failed launch step, before any prompt is sent.
type LaunchFailure struct {
	Launch *uint64 `json:"launch"`
	Prompt *string `json:"prompt"`
	Row    string  `json:"row"`
	Cost   *string `json:"-"` // reported launch cost, kept in the launch record
	Step   int     `json:"-"`
	Cause  error   `json:"-"`
}

func (f *LaunchFailure) Error() string {
	if f.Cause != nil {
		return f.Row + ": " + f.Cause.Error()
	}
	return f.Row
}
func (f *LaunchFailure) Unwrap() error { return f.Cause }

// SessionReport describes the isolation report before the prompt. Models are
// availability observations, not a decision about the planned model.
type SessionReport struct {
	Models                      []string
	Sampling                    json.RawMessage
	Servers                     []Server
	Tools                       []string
	ToolSearch, DeferredTools   bool
	Extensions                  []string
	OutputStyle, PermissionMode string
	Cost                        *string
}
type Server struct {
	Name, Status string
	Tools        []string
}

// Call is a transcript emission. Rejected and Unsent carry the stream's
// client-side evidence. Reply is the gateway reply, when one was received.
// Arguments retain every JSON value, including scalars and null.
type Call struct {
	Message          int
	Name             string
	Arguments        json.RawMessage
	Rejected, Unsent bool
	Reply            json.RawMessage
	RPCError         json.RawMessage // a completed JSON-RPC error; pairing determines its fate
}

// Message is the script's reported stdout message, after omitted calls have
// been removed. Value preserves the script's exact JSON values.
type Message struct {
	Model string
	Value json.RawMessage
}

// Observations holds only facts from the agent. The engine combines these with
// gateway and relay observations before making a trial record.
type Observations struct {
	Text     string
	Calls    []Call
	Messages []Message
	Models   []string
	Sampling json.RawMessage
	End      string
	Cost     *string
	Evidence []string
	Refusals []int // message ordinals that declined the task
}

// CredentialScanner lets a live agent's private credential binding answer
// containment queries without giving that value to the subject or relay.
// The scripted agent has no Claude credential and does not implement it.
type CredentialScanner interface {
	ContainsClaudeCredential(string) bool
}

// PromptWriteError reports a user prompt that could not be written to the agent.
// No result or reported trial cost can be attributed to that prompt.
type PromptWriteError struct{ Cause error }

func (e *PromptWriteError) Error() string { return "write agent prompt: " + e.Cause.Error() }
func (e *PromptWriteError) Unwrap() error { return e.Cause }

// StopError reports a stop that could not confirm the agent has stopped.
// The agent may still be running and spending money.
type StopError struct{ Cause error }

func (e *StopError) Error() string { return "stop agent: " + e.Cause.Error() }
func (e *StopError) Unwrap() error { return e.Cause }

// OutputDrainer lets a gateway consume waiting agent output before deciding
// whether to forward a call. Drain is bounded and must precede the trial lock.
type OutputDrainer interface {
	Drain() error
}
