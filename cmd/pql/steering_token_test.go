package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSteeringTrialTokenArguments(t *testing.T) {
	o := loggedTrialOptions(t)
	path := withheldSubjectLog(t, &o)
	a := &loggedTrialAgent{}
	var arguments string
	a.send = func() (agent.Observations, error) {
		arguments = `{"text":"` + a.options.Token + `"}`
		err := withheldTrialCall(a, arguments)
		return agent.Observations{End: "result", Calls: []agent.Call{{Name: "mcp__service__echo_result", Arguments: json.RawMessage(arguments)}}}, err
	}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(trial.Journal) != 1 || string(trial.Journal[0].Arguments) != arguments {
		t.Fatal("in_memory arguments changed")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var request struct {
		Params struct{ Arguments json.RawMessage }
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	if string(request.Params.Arguments) != arguments {
		t.Fatal("subject arguments changed")
	}
	facts, err := steeringTrialFacts(trial, []string{"echo_result"}, nil, nil, o.Gateway.Server.Masker, trialArgumentMasker(t, o.Gateway.Server.Masker))
	if err != nil {
		t.Fatal(err)
	}
	// LS23 masks the token in what is stored. Stored arguments replace a
	// masked value with equal-length asterisks, the same in both logs.
	want := strictjson.Object{"text": "********************************"}
	if len(facts.Calls) != 1 || len(facts.Journal) != 1 || !reflect.DeepEqual(facts.Calls[0].Arguments, want) || !reflect.DeepEqual(facts.Journal[0].Arguments, want) {
		t.Fatalf("facts: calls=%#v journal=%#v", facts.Calls, facts.Journal)
	}
	if strings.Contains(fmt.Sprintf("%#v", facts), a.options.Token) {
		t.Fatal("token left in facts")
	}
}
