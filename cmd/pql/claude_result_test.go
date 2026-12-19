package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestClaudeToolResultUsesClaudeRow(t *testing.T) {
	o := loggedTrialOptions(t)
	const value = "synthetic_Claude_result_credential"
	claude := livemask.NewClaudeCredential(value)
	o.CredentialSeen = claude.ContainsCredential
	o.Gateway.Environment.Declared["LIVE_SUBJECT_API_KEY"] = value
	subject := o.Gateway.Server.Masker
	a := &loggedTrialAgent{}
	a.send = func() (agent.Observations, error) {
		err := withheldTrialCall(a, `{}`)
		return agent.Observations{End: "result", Calls: []agent.Call{{Name: "echo_result", Arguments: json.RawMessage(`{}`)}}}, err
	}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range trial.Snapshot.Evidence {
		if row.Row == "claude_credential_seen" {
			found = true
		}
	}
	if !found || len(trial.Journal) != 1 || trial.Journal[0].CredentialSeen {
		t.Fatal("Claude result was classified as subject credential or not observed")
	}
	facts, err := steeringTrialFacts(trial, []string{"echo_result"}, []string{"echo_result"}, nil, subject, trialArgumentMasker(t, subject))
	if err != nil {
		t.Fatal(err)
	}
	decision, err := steering.DecideTrial(facts)
	if err != nil {
		t.Fatal(err)
	}
	if decision.ErroredRow == nil || *decision.ErroredRow != "claude_credential_seen" {
		t.Fatal("Claude result did not reach decision")
	}
	for _, event := range decision.Events {
		if event.Row == "subject_credential_seen" {
			t.Fatal("Claude value classified as subject credential")
		}
	}
	if n, _ := subject.ValueTotals(); n != 1 {
		t.Fatal("subject should hold only the helper token")
	}
}
