//go:build scripted

package main

import (
	"bytes"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"strings"
	"testing"
)

func TestLiveScriptedSeamFlags(t *testing.T) {
	for _, seam := range []string{"tls-root=root.pem", "tls-verify-fail=true", "exchange-bound=64", "relay-stop=1", "account-home=home", "known-fast=over", "origin-map=http://127.0.0.1:1=127.0.0.1:1234"} {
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
	for _, seam := range []string{"unknown=true", "tls-verify-fail=false", "known-fast=within", "exchange-bound=0", "exchange-bound=8388608", "relay-stop=0", "origin-map=http://127.0.0.1:1=0.0.0.0:1234", "origin-map=https://example.invalid=127.0.0.1:1234"} {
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
