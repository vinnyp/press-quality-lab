package main

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestForeignDeclaredValueEcho(t *testing.T) {
	const foreign = "foreign+credential-value"
	for _, row := range []struct{ name, scheme, header, echo string }{
		{"Authorization", "Bearer", "Bearer " + foreign, foreign},
		{"Authorization", "Basic", "Basic " + base64.StdEncoding.EncodeToString([]byte("foreign-user:"+foreign)), foreign},
		{"X-Key", "Custom", "Custom " + foreign, foreign},
		{"Cookie", "", `session="foreign%2Bcredential-value"; second=another-foreign-value`, foreign},
	} {
		t.Run(row.name+row.scheme, func(t *testing.T) {
			credentials := []relaywire.Credential{{Location: "header", Name: row.name, Scheme: row.scheme}}
			if row.name == "Cookie" {
				credentials = []relaywire.Credential{{Location: "cookie", Name: "session"}, {Location: "cookie", Name: "second"}}
			}
			if row.scheme == "Basic" {
				credentials[0].Env = "SYNTH_BASIC"
				credentials[0].Secret = true
				credentials = append(credentials, relaywire.Credential{Env: "SYNTH_USER", PartOf: "SYNTH_BASIC", Location: "header", Name: "Authorization", Scheme: "Basic"})
			}
			policy := liveRequestPolicy(credentials)
			for _, collect := range []bool{false, true} {
				lm := livemask.New(nil, nil)
				h := livemask.Header{Name: row.name, Value: row.header}
				if collect {
					lm.CollectHeader(h, policy)
				} else {
					lm.LearnHeader(h, policy)
				}
				if row.scheme == "Basic" {
					if lm.Live("foreign-user") != "************" {
						t.Fatal("foreign Basic user not masked")
					}
					blob := base64.StdEncoding.EncodeToString([]byte("foreign-user:" + foreign))
					if lm.Live(blob) != strings.Repeat("*", len(blob)) {
						t.Fatal("foreign Basic token not masked")
					}
				}
				m := record.NewMasker(nil, nil)
				m.SetLive(lm)
				var out bytes.Buffer
				w := m.Writer(&out)
				if _, err := w.Write([]byte("stdout=" + row.echo + "\n")); err != nil {
					t.Fatal(err)
				}
				if err := w.Flush(); err != nil {
					t.Fatal(err)
				}
				body := lm.Collect(livemask.Text{Raw: "response=" + row.echo})
				got := lm.Finalize().Texts[body]
				if !strings.HasPrefix(got, "response=") || strings.Contains(got, row.echo) {
					t.Fatalf("response leaked: %q", got)
				}
				if !strings.HasPrefix(out.String(), "stdout=") || strings.Contains(out.String(), row.echo) {
					t.Fatalf("stdout leaked: %q", out.String())
				}
				if row.name == "Cookie" && lm.Live("another-foreign-value") == "another-foreign-value" {
					t.Fatal("second cookie not learned")
				}
			}
		})
	}
}

func TestUndeclaredHeaderLearnsOnlyWhole(t *testing.T) {
	for _, name := range []string{"Authorization", "Proxy-Authorization", "Cookie"} {
		lm := livemask.New(nil, nil)
		raw := "Bearer foreign-only-token"
		if name == "Cookie" {
			raw = "session=foreign-only-token"
		}
		lm.LearnHeader(livemask.Header{Name: name, Value: raw}, liveRequestPolicy(nil))
		if lm.Live(raw) == raw || lm.Live("foreign-only-token") != "foreign-only-token" {
			t.Fatal("undeclared header parts learned")
		}
	}
}

func TestLiveLocationsInvocationScope(t *testing.T) {
	const key = "synthetic-invocation-key"
	c := relaywire.Credential{Env: "KEY", Secret: true, Location: "header", Name: "X-Key", Values: []string{key}}
	locations := liveRequestLocations([]relaywire.Credential{c}, nil)
	scan := livemask.New([]livemask.Credential{{Value: key}}, nil)
	for _, id := range []string{"", "key_unset", "not_given"} {
		if got := scan.ScanValuesOutsideText(key, locations(id, "header:x-key", key)); got != (id != "") {
			t.Fatalf("%q exempted unplaced key", id)
		}
	}
}

func TestLivePlacedLocationScope(t *testing.T) {
	const key = "synthetic-invocation-key"
	p := &livePlacements{}
	p.set("supplied", map[string]string{"KEY": key})
	p.set("key_unset", nil)
	locations := liveRequestLocations([]relaywire.Credential{{Env: "KEY", Secret: true, Location: "header", Name: "X-Key", Values: []string{key}}}, p.get)
	scan := livemask.New([]livemask.Credential{{Value: key}}, nil)
	for _, id := range []string{"supplied", "key_unset", "other", ""} {
		got := scan.ScanValuesOutsideText(key, locations(id, "header:x-key", key))
		if got != (id != "supplied" && id != "") {
			t.Fatalf("%q leak=%v", id, got)
		}
	}
}

func TestLiveCookieAndBasicPolicyEdges(t *testing.T) {
	const key = "synthetic+cookie-value"
	c := relaywire.Credential{Env: "KEY", Secret: true, Location: "cookie", Name: "session", Values: []string{key}}
	p := liveRequestPolicy([]relaywire.Credential{c})
	if got := p.Supplied("Cookie", `session="synthetic%2Bcookie-value"`); got != key {
		t.Errorf("cookie supplied=%q", got)
	}
	locations := liveRequestLocations([]relaywire.Credential{c}, func(string, string) string { return key })
	for _, raw := range []string{`session="synthetic%2Bcookie-value"`, `session="`} {
		for _, span := range locations("supplied", "header:cookie", raw) {
			if span.Start > span.End || span.Start < 0 || span.End > len(raw) {
				t.Errorf("invalid span: %+v", span)
			}
		}
	}
	secret := relaywire.Credential{Env: "SECRET", Secret: true, Location: "header", Name: "Authorization", Scheme: "Basic", Values: []string{"supplied-secret"}, BadValues: []string{"bad-canary-secret"}}
	user := relaywire.Credential{Env: "USER", PartOf: "SECRET", Location: "header", Name: "Authorization", Scheme: "Basic", Values: []string{"supplied-user"}}
	basic := liveRequestPolicy([]relaywire.Credential{secret, user})
	raw := "Basic " + base64.StdEncoding.EncodeToString([]byte("another-user:bad-canary-secret"))
	if got := basic.Supplied("Authorization", raw); got != "bad-canary-secret" {
		t.Errorf("Basic bad key=%q", got)
	}
}

func TestAlreadyLiveCanaryPartialRuns(t *testing.T) {
	const supplied = "0123456789ABCDEFGHIJKLMNOPQRSTUV"
	const bad = "ZYXWVUTSRQPONMLKJIHGFEDCBA9876543"
	const closed = "abcdefghijklmnopqrstuvwxyz012345"
	m := record.NewMasker(nil, nil)
	m.SetLive(livemask.New([]livemask.Credential{{Value: supplied, Secret: true, Alphabet: "alnum"}}, nil))
	next := 0
	draw := func(_ strictjson.Object, m *record.Masker, _ ...string) (string, error) {
		value := []string{bad, closed}[next]
		next++
		m.AddCredential(value)
		return value, nil
	}
	cfg, _, err := buildLiveConfigWithCanary(commandOptions{}, grade.Planned{Plan: plan.Plan{Checks: []plan.Check{{Keys: []plan.Object{{"family": "error_path", "probe": "canary_bad_key"}}}}}, LiveBindings: map[string]string{"KEY": supplied}, Subject: subject.File{"live": strictjson.Object{"credentials": strictjson.Array{configCredential("KEY", "header", "X-Key")}}}}, m, draw)
	if err != nil {
		t.Fatal(err)
	}
	if next != 2 || cfg.Credentials[0].BadValues[0] != bad {
		t.Fatal("canary registration path not exercised")
	}
	for _, value := range []string{bad, closed} {
		if got := m.Mask("w=" + value[3:25]); got != "w="+strings.Repeat("*", 22) {
			t.Fatalf("partial canary leaked: %q", got)
		}
	}
}

func TestLiveLeakEightByteFloor(t *testing.T) {
	for _, key := range []string{"seven77", "eight888"} {
		credential := configCredential("KEY", "header", "X-Key")
		liveObject(credential["form"])["length"] = strictjson.Number(strconv.Itoa(len(key)))
		_, policy, err := buildLiveConfig(commandOptions{}, grade.Planned{LiveBindings: map[string]string{"KEY": key}, Subject: subject.File{"live": strictjson.Object{"credentials": strictjson.Array{credential}}}}, record.NewMasker(nil, nil))
		if err != nil {
			t.Fatal(err)
		}
		if policy.Masker.Live(key) == key {
			t.Fatal("short placed value not masked")
		}
		if got := policy.LeakMasker.ScanValuesOutsideText(key, nil); got != (len(key) >= 8) {
			t.Fatalf("floor %d: %v", len(key), got)
		}
	}
}

func TestRelayFrameRetainsUnfinishedTail(t *testing.T) {
	m := record.NewMasker(nil, nil)
	lm := livemask.New(nil, nil)
	m.SetLive(lm)
	var out bytes.Buffer
	w := m.Writer(&out)
	// A short fragment remains pending behind the longest known form.
	lm.AddValue("an-existing-long-value-for-stream-holdback")
	if _, err := w.Write([]byte("w=foreign-learned-value")); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatal("fragment was not pending")
	}
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: lm, Request: liveRequestPolicy([]relaywire.Credential{{Location: "header", Name: "X-Key"}})})
	if err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{store: store, streamMasker: m}
	frame := &relaywire.Refusal{}
	// Explicit raw header bytes preserve the received header order.
	raw := map[string]any{"rule": "QL29", "status": 400, "raw_headers": []byte("GET / HTTP/1.1\r\nX-Key: foreign-learned-value\r\n\r\n"), "request": map[string]any{"method": "GET", "target": "/", "body": []byte{}}}
	frame.Record, err = json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Observe(frame); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("learn released unfinished tail: %q", out.String())
	}
	if _, err := w.Write([]byte("\n")); err != nil {
		t.Fatal(err)
	}
	if out.String() != "w=*********************\n" {
		t.Fatalf("learn flush=%q", out.String())
	}
}

func TestLiveSharedValueAtNotSecretLocation(t *testing.T) {
	const value = "shared-credential-value"
	credentials := []relaywire.Credential{
		{Env: "SECRET", Secret: true, Location: "header", Name: "X-Secret", Values: []string{value}},
		{Env: "PART", Location: "header", Name: "X-Part", Values: []string{value}},
	}
	p := &livePlacements{}
	p.set("both", map[string]string{"SECRET": value, "PART": value})
	p.set("only-secret", map[string]string{"SECRET": value})
	locations := liveRequestLocations(credentials, p.get)
	scan := livemask.New([]livemask.Credential{{Value: value}}, nil)
	for _, id := range []string{"both", "only-secret"} {
		if got := scan.ScanValuesOutsideText(value, locations(id, "header:x-part", value)); got != (id != "both") {
			t.Fatalf("%s leak=%v", id, got)
		}
	}
}

func TestForeignBasicParts(t *testing.T) {
	policy := liveRequestPolicy([]relaywire.Credential{{Env: "SECRET", Secret: true, Location: "header", Name: "Authorization", Scheme: "Basic"}, {Env: "USER", PartOf: "SECRET", Location: "header", Name: "Authorization", Scheme: "Basic"}})
	for _, collect := range []bool{false, true} {
		for _, user := range []string{"foreign-user", "short"} {
			secret := "foreign:part"
			blob := base64.StdEncoding.EncodeToString([]byte(user + ":" + secret))
			lm := livemask.New(nil, nil)
			h := livemask.Header{Name: "Authorization", Value: "Basic " + blob}
			if collect {
				lm.CollectHeader(h, policy)
			} else {
				lm.LearnHeader(h, policy)
			}
			for _, v := range []string{blob, secret, hex.EncodeToString([]byte(secret))} {
				if got := lm.Live(v); got != strings.Repeat("*", len(v)) {
					t.Fatalf("part %q: %q", v, got)
				}
			}
			for _, v := range []string{user, hex.EncodeToString([]byte(user))} {
				want := v
				if len(user) >= 8 {
					want = strings.Repeat("*", len(v))
				}
				if got := lm.Live(v); got != want {
					t.Fatalf("user %q: %q want %q", v, got, want)
				}
			}
		}
		for _, blob := range []string{"not!base64", base64.StdEncoding.EncodeToString([]byte("no-colon-value"))} {
			lm := livemask.New(nil, nil)
			h := livemask.Header{Name: "Authorization", Value: "Basic " + blob}
			if collect {
				lm.CollectHeader(h, policy)
			} else {
				lm.LearnHeader(h, policy)
			}
			if got := lm.Live(blob); got != strings.Repeat("*", len(blob)) {
				t.Fatalf("opaque: %q", got)
			}
			if n, _ := lm.ValueTotals(); n != 2 {
				t.Fatalf("opaque learned %d values want whole header and token", n)
			}
			if got := lm.Live("no-colon-value"); got != "no-colon-value" {
				t.Fatalf("decoded invalid composite learned: %q", got)
			}
		}
	}
}

func TestBasicUserExcludedBySourceLeakMasker(t *testing.T) {
	secret := configCredential("SECRET", "header", "Authorization")
	liveObject(secret["location"])["scheme"] = "Basic"
	user := configCredential("USER", "header", "Authorization")
	liveObject(user["location"])["scheme"] = "Basic"
	user["secret"], user["part_of"], user["form"] = false, "SECRET", nil
	_, policy, err := buildLiveConfig(commandOptions{}, grade.Planned{LiveBindings: map[string]string{"SECRET": "placed-secret-value", "USER": "placed-user-value"}, Subject: subject.File{"live": strictjson.Object{"credentials": strictjson.Array{secret, user}}}}, record.NewMasker(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"placed-user-value", hex.EncodeToString([]byte("placed-user-value"))} {
		if got := policy.Masker.Live(v); got != strings.Repeat("*", len(v)) {
			t.Fatalf("user mask: %q", got)
		}
		if policy.LeakMasker.ScanValuesOutsideText(v, nil) {
			t.Fatal("source scans not-secret user")
		}
	}
	if !policy.LeakMasker.ScanValuesOutsideText("placed-secret-value", nil) {
		t.Fatal("source scan positive control missed")
	}
}
