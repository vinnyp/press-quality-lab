package main

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestReplayPlaceholderConfig(t *testing.T) {
	sub := replayConfigSubject()
	cs := liveArray(liveObject(sub["live"])["credentials"])
	liveObject(cs[0])["env"] = strictjson.Object{"placeholder": "Supply environment name"}
	cfg, _, _, err := buildReplayConfig(commandOptions{Mode: "replay"}, grade.Planned{Subject: sub}, record.NewMasker(nil, nil), &recording.ReplaySet{})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Credentials) != 1 || cfg.Credentials[0].Env != "SYNTH_USER" {
		t.Fatalf("credentials %+v", cfg.Credentials)
	}
}
func TestLiveSmallCanary(t *testing.T) {
	sub := replayConfigSubject()
	cs := liveArray(liveObject(sub["live"])["credentials"])
	form := liveObject(liveObject(cs[0])["form"])
	form["prefix"] = "x"
	form["length"] = strictjson.Number("1")
	count := 0
	cfg, _, err := buildLiveConfigWithCanary(commandOptions{}, grade.Planned{Subject: sub, LiveBindings: map[string]string{"SYNTH_SECRET": "x", "SYNTH_USER": "supplied"}}, record.NewMasker(nil, nil), func(strictjson.Object, *record.Masker, ...string) (string, error) { count++; return "x", nil })
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 || len(cfg.Credentials[0].BadValues) != 0 {
		t.Fatalf("draws %d credentials %+v", count, cfg.Credentials)
	}
}

func TestLiveObservedQuery(t *testing.T) {
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.OpenInvocation("one", livecapture.RelayRefusalContext{Key: []byte(`{"kind":"probe","family":"bare","probe":null,"words":[],"occurrence":1}`)}); err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{store: store, exchanges: map[string][]observe.Exchange{}}
	f := &relaywire.Exchange{Invocation: "one", Position: 1, Class: "answered", Request: json.RawMessage(`{"method":"GET","target":"items?q=a+b&x=%20%zz","body":null}`), Response: json.RawMessage(`{"status":200}`), Timing: json.RawMessage(`{"start":0,"end":1}`), Attribution: json.RawMessage(`{}`)}
	if err = s.Observe(f); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.exchanges["one"][0].Query, [][2]string{{"q", "a+b"}, {"x", "%20%zz"}}) {
		t.Fatal(s.exchanges)
	}
}

func TestReplayAddedWriterPolicy(t *testing.T) {
	sub := replayConfigSubject()
	s := &liveCommandSource{p: grade.Planned{Subject: sub}, replaySet: &recording.ReplaySet{Facts: strictjson.Object{"per_grade": strictjson.Array{strictjson.Object{"value": "recorded"}}}}, replayValues: map[string]string{"newWriter": "fresh"}}
	policy := s.replayInvocationPolicy(strictjson.Object{"kind": "probe"}, nil)
	if !reflect.DeepEqual(policy.PerGrade, []string{"recorded"}) {
		t.Fatal(policy.PerGrade)
	}
}
func TestLiveCanaryDistinctnessThreshold(t *testing.T) {
	for _, row := range []struct {
		name   string
		length int
		draws  int
	}{
		{"sixty", 15, 1}, {"sixtyFour", 16, 2},
	} {
		t.Run(row.name, func(t *testing.T) {
			supplied := strings.Repeat("a", row.length)
			fresh := strings.Repeat("b", row.length)
			calls := 0
			form := strictjson.Object{"length": strictjson.Number(strconv.Itoa(row.length)), "alphabet": "hex-lower", "prefix": ""}
			got, err := drawLiveCanary(form, func() (string, error) {
				calls++
				if calls == 1 {
					return supplied, nil
				}
				return fresh, nil
			}, map[string]bool{supplied: true})
			want := supplied
			if row.draws == 2 {
				want = fresh
			}
			if err != nil || got != want || calls != row.draws {
				t.Fatalf("value %s draws %d error %v", got, calls, err)
			}
		})
	}
}
