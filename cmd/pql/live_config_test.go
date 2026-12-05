package main

import (
	"encoding/base64"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"reflect"
)

func configCredential(env, kind, name string) strictjson.Object {
	loc := strictjson.Object{kind: name}
	if kind == "header" {
		loc["scheme"] = nil
	}
	return strictjson.Object{"env": env, "secret": true, "part_of": nil, "location": loc, "form": strictjson.Object{"prefix": "", "length": strictjson.Number("32"), "alphabet": "alnum"}}
}
func TestLiveProductionPolicies(t *testing.T) {
	for _, kind := range []string{"header", "query", "cookie"} {
		t.Run(kind, func(t *testing.T) {
			const key = "syntheti" + "cPlacedC" + "redentia" + "lValue12" + "3"
			t.Setenv("SYNTH_CONFIG_KEY", key)
			l := strictjson.Object{"credentials": strictjson.Array{configCredential("SYNTH_CONFIG_KEY", kind, "custom_key")}, "kept_headers": strictjson.Array{"x-response-only"}}
			_, policy, err := buildLiveConfig(commandOptions{}, grade.Planned{LiveBindings: map[string]string{"SYNTH_CONFIG_KEY": "syntheticPlacedCredentialValue123"}, Subject: subject.File{"live": l}}, record.NewMasker(nil, nil))
			if err != nil {
				t.Fatal(err)
			}
			if policy.LeakMasker == nil || policy.Locations == nil {
				t.Fatal("request scan unwired")
			}
			field, text := "header:custom_key", key
			switch kind {
			case "query":
				field, text = "target", "/?custom_key="+key
				if len(policy.QueryLocations) != 1 {
					t.Fatal("query location missing")
				}
			case "cookie":
				field, text = "header:cookie", "custom_key="+key+"; other=plain"
			}
			policy.PlaceCredentials("invocation", map[string]string{"SYNTH_CONFIG_KEY": key})
			spans := policy.Locations("invocation", field, text)
			if len(spans) == 0 || policy.LeakMasker.ScanValuesOutsideText(text, spans) {
				t.Fatal("declared value leaked")
			}
			if !policy.LeakMasker.ScanValuesOutsideText(key, policy.Locations("invocation", "body", key)) {
				t.Fatal("body leak missed")
			}
			if len(policy.Request.Kept) != 0 {
				t.Fatal("response kept headers copied into request")
			}
			policy.Masker.LearnHeader(livemask.Header{Name: "x-response-only", Value: "foreign-response-only-value"}, policy.Request)
			if got := policy.Masker.Live("foreign-response-only-value"); got != "foreign-response-only-value" {
				t.Fatal("response keep policy used for request")
			}
			if kind == "header" {
				policy.Masker.LearnHeader(livemask.Header{Name: "custom_key", Value: "foreign-secret-value"}, policy.Request)
			} else if kind == "query" {
				policy.Masker.Learn(livemask.Text{Raw: "/?custom_key=foreign-secret-value", Locations: livemask.QueryLocationSpans("/?custom_key=foreign-secret-value", policy.QueryLocations)})
			} else {
				policy.Masker.LearnHeader(livemask.Header{Name: "Cookie", Value: "custom_key=foreign-secret-value"}, policy.Request)
			}
			echo := "foreign-secret-value"
			if strings.Contains(policy.Masker.Live(echo), echo) {
				t.Fatal("foreign credential echo leaked")
			}
		})
	}
}
func TestLiveWireLocations(t *testing.T) {
	for _, kind := range []string{"header", "query", "cookie"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("SYNTH_CONFIG_KEY", "syntheticPlacedCredentialValue123")
			cfg, _, err := buildLiveConfig(commandOptions{}, grade.Planned{LiveBindings: map[string]string{"SYNTH_CONFIG_KEY": "syntheticPlacedCredentialValue123"}, Subject: subject.File{"live": strictjson.Object{"credentials": strictjson.Array{configCredential("SYNTH_CONFIG_KEY", kind, "custom_key")}}}}, record.NewMasker(nil, nil))
			if err != nil {
				t.Fatal(err)
			}
			if len(cfg.Credentials) != 1 || cfg.Credentials[0].Location != kind || cfg.Credentials[0].Name != "custom_key" {
				t.Fatalf("location dropped: %+v", cfg.Credentials)
			}
		})
	}
}

func TestLiveConfigUsesValidatedBindings(t *testing.T) {
	t.Setenv("SYNTH_CONFIG_KEY", "changed-after-validation")
	cfg, _, err := buildLiveConfig(commandOptions{}, grade.Planned{LiveBindings: map[string]string{"SYNTH_CONFIG_KEY": "validated-value"}, Subject: subject.File{"live": strictjson.Object{"credentials": strictjson.Array{configCredential("SYNTH_CONFIG_KEY", "header", "X-Key")}}}}, record.NewMasker(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Credentials[0].Values[0] != "validated-value" {
		t.Fatal("credential read again")
	}
}

func TestLiveProductionBasic(t *testing.T) {
	const key = "syntheti" + "cPlacedC" + "redentia" + "lValue12" + "3"
	const user = "syntheticUserValue"
	secret := configCredential("SYNTH_SECRET", "header", "Authorization")
	liveObject(secret["location"])["scheme"] = "Basic"
	part := configCredential("SYNTH_USER", "header", "Authorization")
	liveObject(part["location"])["scheme"] = "Basic"
	part["secret"], part["part_of"], part["form"] = false, "SYNTH_SECRET", nil
	m := record.NewMasker(nil, nil)
	initial := livemask.New(nil, nil)
	m.SetLive(initial)
	_, policy, err := buildLiveConfig(commandOptions{}, grade.Planned{LiveBindings: map[string]string{"SYNTH_SECRET": key, "SYNTH_USER": user}, Subject: subject.File{"live": strictjson.Object{"credentials": strictjson.Array{secret, part}}}}, m)
	if err != nil {
		t.Fatal(err)
	}
	if policy.Masker != initial || m.Live() != initial {
		t.Fatal("grade masker replaced")
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(user + ":" + key))
	if got := policy.Request.Supplied("Authorization", "Basic "+encoded); got != key {
		t.Fatalf("Basic secret ordinal not selected: %q", got)
	}
	if got := policy.Request.Supplied("Authorization", "Basic Zm9yZWlnbg=="); got != "" {
		t.Fatal("foreign header given a supplied ordinal")
	}

	if got := m.Mask("witness=" + encoded); got != "witness="+strings.Repeat("*", len(encoded)) {
		t.Fatalf("composite Basic leaked: %q", got)
	}
	if policy.LeakMasker.ScanValuesOutsideText(user, nil) {
		t.Fatal("not-secret user scanned")
	}
	policy.PlaceCredentials("invocation", map[string]string{"SYNTH_SECRET": key, "SYNTH_USER": user})
	spans := policy.Locations("invocation", "header:authorization", "Basic "+encoded)
	if policy.LeakMasker.ScanValuesOutsideText("Basic "+encoded, spans) {
		t.Fatal("Basic location not exempted")
	}
	if !policy.LeakMasker.ScanValuesOutsideText(encoded, nil) {
		t.Fatal("Basic leak missed")
	}
}

func TestLiveSummaryUnconfirmedCounts(t *testing.T) {
	summary := liveStoreSummary(livecapture.RelayStoreResult{MaskingUnconfirmed: true, ClassCounts: map[string]uint64{"answered": 2}, RuleCounts: map[string]uint64{"QL29": 3}, RefusalsNotKept: 1})
	want := strictjson.Object{"exchanges": strictjson.Array{strictjson.Object{"class": "answered", "count": strictjson.Number("2")}}, "refusals": strictjson.Array{strictjson.Object{"rule": "QL29", "count": strictjson.Number("3")}}, "complete": false, "recording_digest": nil, "refusals_not_kept": strictjson.Number("1")}
	if !reflect.DeepEqual(summary, want) {
		t.Fatalf("summary counts lost: %v", summary)
	}
}

func TestLiveCredentialLocationsBoundToValue(t *testing.T) {
	const first = "aB3dE5gH7jK9mN2pQ4sT6vW8xY0zC1fR"
	const second = "Z9yX8wV7uT6sR5qP4nM3kJ2hG1fE0dC"
	_, policy, err := buildLiveConfig(commandOptions{}, grade.Planned{LiveBindings: map[string]string{"SYNTH_FIRST": first, "SYNTH_SECOND": second}, Subject: subject.File{"live": strictjson.Object{"credentials": strictjson.Array{configCredential("SYNTH_FIRST", "header", "X-First"), configCredential("SYNTH_SECOND", "header", "X-Second")}}}}, record.NewMasker(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	policy.PlaceCredentials("invocation", map[string]string{"SYNTH_FIRST": first, "SYNTH_SECOND": second})
	if policy.LeakMasker.ScanValuesOutsideText(first, policy.Locations("invocation", "header:x-first", first)) {
		t.Fatal("own value not exempted")
	}
	if !policy.LeakMasker.ScanValuesOutsideText(second, policy.Locations("invocation", "header:x-first", second)) {
		t.Fatal("another credential exempted")
	}
}

func TestLiveHeaderSchemeLocations(t *testing.T) {
	const key = "01234567" + "89ABCDEF" + "GHIJKLMN" + "OPQRSTUV"
	for _, row := range []struct {
		name, declared, received string
		leak                     bool
	}{
		{"X-Key", "Token", "Token ", false},
		{"X-Key", "Token", "token ", true},
		{"Authorization", "Bearer", "bEaReR ", false},
		{"Authorization", "Basic", "Basic ", false},
	} {
		c := relaywire.Credential{Env: "SYNTH_SCHEME", Secret: true, Location: "header", Name: row.name, Scheme: row.declared, Values: []string{key}}
		scan := livemask.New([]livemask.Credential{{Value: key}}, nil)
		raw := row.received + key
		spans := liveRequestLocations([]relaywire.Credential{c}, func(string, string) string { return key })("invocation", "header:"+strings.ToLower(row.name), raw)
		want := key
		if row.leak {
			want = ""
		}
		if got := liveRequestPolicy([]relaywire.Credential{c}).Supplied(row.name, raw); got != want {
			t.Fatalf("%s supplied interpretation: %q want %q", row.name, got, want)
		}
		if got := scan.ScanValuesOutsideText(raw, spans); got != row.leak {
			t.Fatalf("%s %s leak %v want %v", row.name, row.received, got, row.leak)
		}
	}
}

func TestLiveBasicClosedCanary(t *testing.T) {
	const user = "syntheticUserValue"
	const key = "01234567" + "89ABCDEF" + "GHIJKLMN" + "OPQRSTUV"
	const closed = "ZYXWVUTSRQPONMLKJIHGFEDCBA9876543"
	credentials := []livemask.Credential{{Value: key, Secret: true, Alphabet: "alnum", Extra: []string{closed}}, {Value: user}}
	m := livemask.New(credentials, nil)
	registerLiveBasic(m, []relaywire.Credential{{Env: "SYNTH_SECRET", Secret: true, Values: []string{key}}, {Env: "SYNTH_USER", PartOf: "SYNTH_SECRET", Values: []string{user}}}, credentials)
	encoded := base64.StdEncoding.EncodeToString([]byte(user + ":" + closed))
	if got := m.Live("witness=" + encoded); got != "witness="+strings.Repeat("*", len(encoded)) {
		t.Fatalf("closed-port Basic canary leaked: %q", got)
	}
}

func TestLiveSummaryCompleteness(t *testing.T) {
	for _, row := range []struct {
		name                                  string
		complete, unusable, unconfirmed, want bool
	}{
		{"complete", true, false, false, true},
		{"missing complete", false, false, false, false},
		{"unusable", true, true, false, false},
		{"unconfirmed", true, false, true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			final := livecapture.RelayStoreResult{Unusable: row.unusable, MaskingUnconfirmed: row.unconfirmed}
			final.Inputs.Complete = row.complete
			if got := liveStoreSummary(final)["complete"]; got != row.want {
				t.Fatalf("complete = %v want %v", got, row.want)
			}
		})
	}
}

func TestLiveComputationScaffoldFault(t *testing.T) {
	// No relay or store is installed: the fault must precede either access.
	s := &liveCommandSource{}
	got, err := s.Invoke(observe.Key{"computation": plan.Array{"synthetic"}}, observe.Spec{}, observe.LiveInput{})
	var fault *plan.Fault
	if !errors.As(err, &fault) || fault.Rule != "QE16" || fault.Cause != "U16a decision unavailable: live computation" || !reflect.DeepEqual(got, observe.Run{}) {
		t.Fatalf("computation: %+v %v", got, err)
	}
}

func TestLiveLeakScannerSharesGradePatterns(t *testing.T) {
	const key = "synthetic-placed-value"
	_, policy, err := buildLiveConfig(commandOptions{}, grade.Planned{LiveBindings: map[string]string{"SYNTH_SHARE": key}, Subject: subject.File{"live": strictjson.Object{"credentials": strictjson.Array{configCredential("SYNTH_SHARE", "header", "X-Key")}}}}, record.NewMasker(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	if !policy.LeakMasker.ScanValuesOutsideText(key, nil) {
		t.Fatal("placed secret missed")
	}
	if n, _ := policy.LeakMasker.ValueTotals(); n != 0 {
		t.Fatal("leak scanner owns a duplicate pattern set")
	}
}
