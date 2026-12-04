package fakeapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBasicEveryPartSynthetic(t *testing.T) {
	for _, row := range []struct {
		user, secret string
		valid        bool
	}{
		{"pql-synthetic-user", "pql-synthetic-value", true},
		{"ordinary", "pql-synthetic-value", false},
		{"pql-synthetic-user", "ordinary", false},
	} {
		c := fixture(t, "plain")
		c.Credential = Credential{Basic: &Basic{User: row.user, Secret: row.secret}}
		_, err := New(c)
		if row.valid && err != nil {
			t.Fatal(err)
		}
		if !row.valid && (err == nil || !strings.Contains(err.Error(), "synthetic key required")) {
			t.Fatalf("mixed pair: %v", err)
		}
	}
}

func TestRedirectOrigins(t *testing.T) {
	for _, target := range []string{"/widgets", "widgets", "{HOST}/widgets", "{SELF}/widgets", "https://foreign.invalid/widgets", "//foreign.invalid/widgets", "{SELF}.foreign.invalid/widgets", "{HOST}" + "\x40foreign.invalid/widgets"} {
		valid := target == "/widgets" || target == "widgets" || target == "{HOST}/widgets" || target == "{SELF}/widgets"
		for _, fault := range []bool{false, true} {
			c := fixture(t, "plain")
			if fault {
				c.Resources[0].Switches.FaultWhen = []Fault{{Redirect: target}}
			} else {
				c.Resources[0].Switches.Redirect = target
			}
			_, err := New(c)
			check := func(err error) {
				t.Helper()
				if valid && err != nil {
					t.Fatal(target, err)
				}
				if !valid && (err == nil || !strings.Contains(err.Error(), "redirect")) {
					t.Fatalf("%s: %v", target, err)
				}
			}
			check(err)
			data, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "fixture.json")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			_, err = Load(path)
			check(err)
		}
	}
}

func TestRootBasePath(t *testing.T) {
	c, err := Load("../../testdata/fake-api/slash-base.json")
	if err != nil {
		t.Fatal(err)
	}
	if c.BasePath != "/" {
		t.Fatal(c.BasePath)
	}
	s := Start(t, c, false)
	for _, row := range []struct {
		path   string
		status int
	}{{"/widgets", 200}, {"//widgets", 404}} {
		status, _, body := request(t, s.Client(), "GET", s.URL+row.path, "X-API-Key", c.Credential.Key)
		if status != row.status {
			t.Fatalf("%s: %d %s", row.path, status, body)
		}
		if status == 200 && !strings.Contains(string(body), `"id":"a"`) {
			t.Fatal(string(body))
		}
	}
}
