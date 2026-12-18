//go:build scripted

package main

import (
	"bytes"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLiveScriptedSeamFlags(t *testing.T) {
	for _, seam := range []string{"tls-root=root.pem", "tls-verify-fail=true", "exchange-bound=64", "exchange-bound=8388608", "relay-stop=1", "account-home=home", "known-fast=over", "origin-map=http://127.0.0.1:1=127.0.0.1:1234"} {
		cmd := collectionCommand("grade", nil)
		if err := cmd.ParseFlags([]string{"--mode", "live", "--seam", seam}); err != nil {
			t.Fatal(err)
		}
		// Parsing every named flag reaches the live pipeline rather than the offline entry.
		saved := runGrade
		t.Cleanup(func() { runGrade = saved })
		reached := false
		runGrade = func(o commandOptions) error {
			reached = true
			if o.Mode != "live" || len(o.Seams) != 1 || o.Seams[0] != seam {
				t.Fatal(o)
			}
			return nil
		}
		var out, diagnostic bytes.Buffer
		if code := run([]string{"grade", "absent", "--mode", "live", "--seam", seam}, strings.NewReader(""), &out, &diagnostic); code != 0 || !reached {
			t.Fatalf("%s: %d %s", seam, code, diagnostic.String())
		}
		runGrade = saved
	}
	for _, seam := range []string{"unknown=true", "tls-verify-fail=false", "known-fast=within", "exchange-bound=0", "exchange-bound=8388609", "tls-root=", "origin-map=http://127.0.0.1:1/path=127.0.0.1:1234", "origin-map=http://localhost:1=127.0.0.1:1234", "origin-map=http://127.0.0.1:1=127.0.0.1:0", "relay-stop=0", "origin-map=http://127.0.0.1:1=0.0.0.0:1234", "origin-map=https://example.invalid=127.0.0.1:1234"} {
		if err := validateLiveSeams(commandOptions{Mode: "live", Seams: []string{seam}}); err == nil {
			t.Fatalf("accepted %s", seam)
		}
	}
	c := relaywire.Config{Mode: "live", Origin: "http://127.0.0.1:1", BasePath: "/api"}
	if err := configureLiveSeams(commandOptions{Mode: "live", Seams: []string{"origin-map=http://127.0.0.1:1=127.0.0.1:1234", "known-fast=over", "account-home=home"}}, &c); err != nil {
		t.Fatal(err)
	}
	if c.Origin != "http://127.0.0.1:1" || c.BasePath != "/api" {
		t.Fatal(c)
	}
	var seams map[string]string
	if err := json.Unmarshal(c.Seams, &seams); err != nil {
		t.Fatal(err)
	}
	if len(seams) != 1 || seams["origin-map"] != "http://127.0.0.1:1=127.0.0.1:1234" {
		t.Fatal(seams)
	}
}

func TestLiveGuardSnapshot(t *testing.T) {
	home, account := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	d := grade.Dependencies{}
	prepareLiveDependencies(commandOptions{Mode: "live", Seams: []string{"account-home=" + account}}, &d)
	guard, err := d.LiveGuard(subject.File{"store": nil, "live": strictjson.Object{"config_paths": strictjson.Array{"config"}}})
	if err != nil || guard == nil {
		t.Fatal(guard, err)
	}
	if changes, err := guard.Changes(); err != nil || len(changes) != 0 {
		t.Fatal(changes, err)
	}
	if err := os.WriteFile(filepath.Join(account, "config"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if changes, err := guard.Changes(); err != nil || !reflect.DeepEqual(changes, []string{"config"}) {
		t.Fatal(changes, err)
	}
}

func TestSteeringClockSeam(t *testing.T) {
	const fixed = "2026-12-13T00:00:00Z"
	o := commandOptions{Mode: "live", Seams: []string{"clock=" + fixed}}
	if err := validateLiveSeams(o); err != nil {
		t.Fatal(err)
	}
	if got := steeringNow(o).UTC().Format(time.RFC3339); got != fixed {
		t.Fatalf("steering clock = %s, want %s", got, fixed)
	}
	d := grade.Dependencies{}
	prepareLiveDependencies(o, &d)
	if d.SteeringNow == nil || d.SteeringNow().UTC().Format(time.RFC3339) != fixed {
		t.Fatal("recovery clock did not use seam")
	}
	c := relaywire.Config{}
	if err := configureLiveSeams(o, &c); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(c.Seams, []byte("clock")) {
		t.Fatal("clock forwarded to relay")
	}
	if d.Now != nil {
		t.Fatal("clock seam replaced grade clock")
	}
	for _, bad := range []string{"2026-12-13T00:00:00+00:00", "2026-12-13T00:00:00-00:00", "today", "2026-12-13T00:00:00.0Z", "2026-12-13T01:00:00+01:00", "2026-02-30T00:00:00Z"} {
		if err := validateLiveSeams(commandOptions{Mode: "live", Seams: []string{"clock=" + bad}}); err == nil || !strings.Contains(err.Error(), "invalid clock seam") {
			t.Fatalf("clock %q refusal = %v", bad, err)
		}
	}
}

func TestClockOffsetRefusedByCommand(t *testing.T) {
	for _, clock := range []string{"2026-12-13T00:00:00+00:00", "2026-12-13T00:00:00-00:00"} {
		var out, diagnostic bytes.Buffer
		code := run([]string{"grade", "absent", "--mode", "live", "--seam", "clock=" + clock, "--json"}, strings.NewReader(""), &out, &diagnostic)
		if code != 2 || !strings.Contains(diagnostic.String(), `"cause":"mode_usage"`) {
			t.Fatalf("offset %s: exit=%d diagnostic=%s", clock, code, diagnostic.String())
		}
	}
}

func TestTrialTimeoutSeamParsing(t *testing.T) {
	for _, value := range []string{"1", "1199"} {
		m, err := parseLiveSeams(commandOptions{Mode: "live", Seams: []string{"trial-timeout=" + value}})
		if err != nil || m["trial-timeout"] != value {
			t.Fatalf("value %q: seams=%v error=%v", value, m, err)
		}
	}
	for _, row := range []struct{ name, value, fault string }{
		{"Zero", "0", "invalid trial timeout seam"},
		{"ProfileLimit", "1200", "invalid trial timeout seam"},
		{"Negative", "-1", "invalid trial timeout seam"},
		{"Plus", "+5", "invalid trial timeout seam"},
		{"LeadingZero", "01", "invalid trial timeout seam"},
		{"NonNumber", "abc", "invalid trial timeout seam"},
		{"Empty", "", "invalid seam"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := parseLiveSeams(commandOptions{Mode: "live", Seams: []string{"trial-timeout=" + row.value}})
			if err == nil || err.Error() != row.fault {
				t.Fatalf("value %q: error=%v, want %s", row.value, err, row.fault)
			}
		})
	}
}

func TestTrialTimeoutRelaySeams(t *testing.T) {
	c := relaywire.Config{}
	o := commandOptions{Mode: "live", Seams: []string{"trial-timeout=1", "exchange-bound=64", "relay-stop=1", "tls-verify-fail=true"}}
	if err := configureLiveSeams(o, &c); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(c.Seams, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"exchange-bound": "64", "relay-stop": "1", "tls-verify-fail": "true"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("relay seams=%v, want %v", got, want)
	}
}

func TestSteeringTrialTimeout(t *testing.T) {
	for _, row := range []struct {
		name  string
		seams []string
		want  time.Duration
	}{
		{"Default", nil, 1200 * time.Second},
		{"OneSecond", []string{"trial-timeout=1"}, time.Second},
		{"UpperLimit", []string{"trial-timeout=1199"}, 1199 * time.Second},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := steeringTrialTimeout(commandOptions{Mode: "live", Seams: row.seams}); got != row.want {
				t.Fatalf("timeout=%s, want %s", got, row.want)
			}
		})
	}
}
