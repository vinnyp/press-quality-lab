package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func replayConfigSubject() subject.File {
	return subject.File{"live": strictjson.Object{"origin": "http://127.0.0.1:1", "base_path": "/api", "env": strictjson.Object{}, "credentials": strictjson.Array{
		strictjson.Object{"env": "SYNTH_SECRET", "secret": true, "location": strictjson.Object{"header": "Authorization", "scheme": "Basic"}, "form": strictjson.Object{"prefix": "", "length": strictjson.Number("20"), "alphabet": "hex-lower"}},
		strictjson.Object{"env": "SYNTH_USER", "secret": false, "part_of": "SYNTH_SECRET", "location": strictjson.Object{"header": "Authorization", "scheme": "Basic"}, "form": nil},
	}}}
}
func TestReplayConfigCanariesAndIdentity(t *testing.T) {
	for _, origin := range []string{"http://127.0.0.1:1", "https://upstream.invalid"} {
		for _, confirmed := range []bool{false, true} {
			t.Run(origin+"/"+map[bool]string{false: "unconfirmed", true: "confirmed"}[confirmed], func(t *testing.T) {
				sub := replayConfigSubject()
				liveObject(sub["live"])["origin"] = origin
				set := &recording.ReplaySet{Facts: strictjson.Object{"synthetic": strictjson.Object{"loopback_identity": confirmed, "synthetic_credentials": confirmed}}}
				stream := record.NewMasker(nil, nil)
				cfg, store, replay, err := buildReplayConfig(commandOptions{Mode: "replay"}, grade.Planned{Subject: sub, Plan: plan.Plan{Checks: []plan.Check{{Keys: []plan.Object{{"family": "error_path", "probe": "canary_bad_key"}}}}}, LiveBindings: map[string]string{"SYNTH_SECRET": "caller-value", "SYNTH_USER": "caller-user"}}, stream, set)
				if !confirmed && strings.HasPrefix(origin, "http:") {
					var refusal *grade.Error
					if !errors.As(err, &refusal) || refusal.Code != 2 || refusal.Rule != "QL10" || refusal.Cause != "identity_check" {
						t.Fatalf("identity error=%v", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if cfg.Mode != "replay" || replay == nil || store.Playback == nil || !store.DisableSetBound {
					t.Fatal("replay configuration")
				}
				secret, user := cfg.Credentials[0], cfg.Credentials[1]
				if len(secret.Values) != 1 || len(secret.Values[0]) != 20 || strings.Trim(secret.Values[0], "0123456789abcdef") != "" || len(secret.BadValues) != 1 || secret.Values[0] == secret.BadValues[0] || secret.BadValues[0] == user.Values[0] {
					t.Fatalf("canary forms=%+v", cfg.Credentials)
				}
				if user.Values[0] != "pql-synthetic-synth_user" {
					t.Fatalf("user canary=%s", user.Values[0])
				}
				if stream.Mask(secret.Values[0]) == secret.Values[0] || stream.Mask(secret.BadValues[0]) == secret.BadValues[0] {
					t.Fatal("canary not masked")
				}
			})
		}
	}
}
func TestReplayShortFormReservesBadOrdinal(t *testing.T) {
	sub := replayConfigSubject()
	form := liveObject(liveObject(liveArray(liveObject(sub["live"])["credentials"])[0])["form"])
	form["length"] = strictjson.Number("1")
	cfg, _, _, err := buildReplayConfig(commandOptions{Mode: "replay"}, grade.Planned{Subject: sub}, record.NewMasker(nil, nil), &recording.ReplaySet{Facts: strictjson.Object{"synthetic": strictjson.Object{"loopback_identity": true, "synthetic_credentials": true}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Credentials[0].BadValues) != 0 {
		t.Fatal("short form drew bad key")
	}
}
func TestReplayPolicy(t *testing.T) {
	sub := replayConfigSubject()
	l := liveObject(sub["live"])
	l["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{"list"}, "volatile": strictjson.Object{"request": strictjson.Array{strictjson.Object{"query": "clock"}}}}}
	l["mcp"] = strictjson.Object{"tools": strictjson.Array{strictjson.Object{"name": "lookup", "volatile": strictjson.Object{"request": strictjson.Array{strictjson.Object{"body": "/time"}}}}}}
	set := &recording.ReplaySet{Facts: strictjson.Object{"per_grade": strictjson.Array{strictjson.Object{"value": "pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}}}
	for _, row := range []struct {
		key, spec strictjson.Object
		want      string
	}{
		{strictjson.Object{"kind": "probe"}, strictjson.Object{"invocation": strictjson.Object{"words": strictjson.Array{"list"}}}, `[{"query":"clock"}]`},
		{strictjson.Object{"kind": "tool_call", "tool": "lookup"}, nil, `[{"body":"/time"}]`},
		{strictjson.Object{"kind": "server_start"}, nil, `[]`},
	} {
		policy := replayPolicy(row.key, row.spec, strictjson.Object(sub), set)
		if strings.TrimSpace(string(strictjson.Write(policy.Volatile))) != row.want {
			t.Fatalf("policy=%+v", policy)
		}
		if row.key["kind"] != "server_start" && (len(policy.PerGrade) != 1 || policy.PerGrade[0] != "pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") {
			t.Fatal("per-grade values missing")
		}
	}
}
func TestReplaySealedSetPlayback(t *testing.T) {
	set, err := recording.ReadReplay("../../docs/specs/conformance-collection-1.2/recordings/known-good-get", "http://127.0.0.1:1", "/api")
	if err != nil || set.Unusable != "" {
		t.Fatalf("sealed set=%+v %v", set, err)
	}
	sub := subject.File{"live": strictjson.Object{"origin": "http://127.0.0.1:1", "base_path": "/api", "env": strictjson.Object{}, "credentials": strictjson.Array{strictjson.Object{"env": "LIVE_SUBJECT_API_KEY", "secret": true, "location": strictjson.Object{"header": "X-API-Key"}, "form": strictjson.Object{"prefix": "", "length": strictjson.Number("20"), "alphabet": "hex-lower"}}}}}
	_, store, replay, err := buildReplayConfig(commandOptions{Mode: "replay"}, grade.Planned{Subject: sub}, record.NewMasker(nil, nil), set)
	if err != nil {
		t.Fatal(err)
	}
	var key strictjson.Object
	for _, rows := range set.Exchanges {
		key = liveObject(rows[0]["key"])
	}
	if err = replay.Open("one", recording.ReplayInvocation{Key: key}); err != nil {
		t.Fatal(err)
	}
	// Literal wire input and expected body come from the sealed synthetic set.
	frame, err := store.Playback(&relaywire.Match{ID: "m", Invocation: "one", Request: json.RawMessage(`{"request":{"method":"GET","target":"widgets/a","body":null},"credentials":[{"env":"LIVE_SUBJECT_API_KEY","state":"supplied"}]}`)})
	if err != nil || frame.Unmatched {
		t.Fatalf("playback=%+v %v", frame, err)
	}
	var response struct {
		Status int
		Body   []byte
	}
	if err = json.Unmarshal(frame.Response, &response); err != nil {
		t.Fatal(err)
	}
	if response.Status != 200 || string(response.Body) != "{\"id\":\"a\"}\n" {
		t.Fatalf("response=%+v", response)
	}
}

func TestReplayCredentialPlacement(t *testing.T) {
	config := relaywire.Config{Mode: "replay", Credentials: []relaywire.Credential{{Env: "SYNTH", Values: []string{"canary"}, BadValues: []string{"bad-canary"}}, {Env: "USER", Values: []string{"user-canary"}}}}
	for _, row := range []struct{ stimulus, want string }{{"", "canary"}, {"canary_bad_key", "bad-canary"}, {"injected_429", "canary"}} {
		in := observe.LiveInput{Credentials: "supplied", Stimulus: row.stimulus}
		values := liveCredentialValues(config, in)
		placed := livePlaced(config, observe.Key{}, observe.Spec{NeedsCredential: true}, in)
		if values["SYNTH"] != row.want || placed["SYNTH"] != row.want || values["USER"] != "user-canary" || placed["USER"] != "user-canary" {
			t.Fatalf("values=%v placed=%v", values, placed)
		}
	}
	if len(livePlaced(config, observe.Key{}, observe.Spec{NeedsCredential: true}, observe.LiveInput{Credentials: "unset", Stimulus: "key_unset"})) != 0 {
		t.Fatal("key-unset placed credential")
	}
}

func TestReplayWriterArguments(t *testing.T) {
	sub := replayConfigSubject()
	l := liveObject(sub["live"])
	l["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{"write"}, "per_grade_arg": strictjson.Object{"flag": "--grade"}, "volatile": strictjson.Object{"request": strictjson.Array{strictjson.Object{"query": "clock"}}}}}
	l["mcp"] = strictjson.Object{"tools": strictjson.Array{strictjson.Object{"name": "write", "per_grade_arg": strictjson.Object{"argument": "grade"}}}}
	set := &recording.ReplaySet{Facts: strictjson.Object{"per_grade": strictjson.Array{strictjson.Object{"invocation": strictjson.Object{"words": strictjson.Array{"write"}}, "value": "pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}, strictjson.Object{"invocation": strictjson.Object{"tool": "write"}, "value": "pql-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}}}
	values := map[string]string{}
	key := strictjson.Object{"kind": "step", "words": strictjson.Array{"write", "argument", "--grade={PER_GRADE}"}}
	spec := strictjson.Object{"invocation": strictjson.Object{"words": strictjson.Array{"write", "argument"}}}
	words, _, err := replayArguments(key, spec, strictjson.Object(sub), set, values)
	if err != nil {
		t.Fatal(err)
	}
	if len(words) != 3 || words[2] != "--grade=pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("words=%v", words)
	}
	policy := replayPolicy(key, spec, strictjson.Object(sub), set)
	if len(policy.Volatile) != 1 {
		t.Fatal("authored arguments lost declaration policy")
	}
	_, arguments, err := replayArguments(strictjson.Object{"kind": "tool_call", "tool": "write", "arguments": strictjson.Object{"grade": "{PER_GRADE}"}}, nil, strictjson.Object(sub), set, values)
	if err != nil {
		t.Fatal(err)
	}
	if arguments["grade"] != "pql-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("arguments=%v", arguments)
	}
	fresh := &recording.ReplaySet{Facts: strictjson.Object{}}
	values = map[string]string{}
	first, _, err := replayArguments(key, spec, strictjson.Object(sub), fresh, values)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := replayArguments(key, spec, strictjson.Object(sub), fresh, values)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 3 || first[2] != second[2] || !strings.HasPrefix(liveString(first[2]), "--grade=pql-") || len(liveString(first[2])) != 44 {
		t.Fatalf("new writer=%v %v", first, second)
	}
	if liveArray(key["words"])[2] != "--grade={PER_GRADE}" {
		t.Fatal("changed invocation key")
	}
}
func TestReplayConstructorMissingSet(t *testing.T) {
	source, close, err := newReplayCommandSource(commandOptions{}, grade.Planned{}, nil, nil, nil, nil)
	if err == nil || source != nil || close != nil {
		t.Fatal("missing set accepted")
	}
}

func TestReplayBoundFacts(t *testing.T) {
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Observe(&relaywire.Fault{Invocation: "one", Cause: "exchange_bound"}); err != nil {
		t.Fatal(err)
	}
	source := liveCommandSource{store: store}
	var facts observe.LiveFacts
	source.applyRelayInputs(&facts, "one")
	if !facts.ExchangeBound || facts.RelayFault || facts.RecordingBound {
		t.Fatalf("facts=%+v", facts)
	}
	var other observe.LiveFacts
	source.applyRelayInputs(&other, "other")
	if other.ExchangeBound {
		t.Fatal("bound escaped invocation")
	}
}

func TestReplayIdentityFacts(t *testing.T) {
	for _, facts := range []strictjson.Object{
		{"loopback_identity": true, "synthetic_credentials": false},
		{"loopback_identity": false, "synthetic_credentials": true},
	} {
		_, _, _, err := buildReplayConfig(commandOptions{Mode: "replay"}, grade.Planned{Subject: replayConfigSubject()}, record.NewMasker(nil, nil), &recording.ReplaySet{Facts: strictjson.Object{"synthetic": facts}})
		var refusal *grade.Error
		if !errors.As(err, &refusal) || refusal.Code != 2 || refusal.Rule != "QL10" || refusal.Cause != "identity_check" {
			t.Fatalf("identity facts=%v error=%v", facts, err)
		}
	}
}
