package fakeapi

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestIdentityFailureSwitch(t *testing.T) {
	for _, fail := range []bool{false, true} {
		c := fixture(t, "plain")
		if fail {
			c = fixture(t, "identity_fail")
		}
		s := Start(t, c, false)
		status, _, body := request(t, s.Client(), "GET", s.URL+"/.well-known/pql-fake-api-identity", "", "")
		if fail {
			if status != 404 || string(body) == "pql-fake-api-identity-1" {
				t.Fatal(status, string(body))
			}
		} else if status != 200 || string(body) != "pql-fake-api-identity-1" {
			t.Fatal(status, string(body))
		}
		status, _, body = request(t, s.Client(), "GET", s.URL+"/api/widgets", c.Credential.Header, c.Credential.Key)
		if status != 200 || !strings.Contains(string(body), `"records"`) {
			t.Fatal(status, string(body))
		}
	}
}

func TestFixtureNamesAndHex16(t *testing.T) {
	paths, err := filepath.Glob("../../testdata/fake-api/*.json")
	if err != nil || len(paths) == 0 {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	for _, path := range paths {
		if !pattern.MatchString(strings.TrimSuffix(filepath.Base(path), ".json")) {
			t.Fatal(path)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Load("../../testdata/fake-api/hex16.json")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^pql-synthetic-[0-9a-f]{16}$`).MatchString(c.Credential.Key) {
		t.Fatal("wrong hex16 shape")
	}
	standard, err := Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	c.Credential.Key = standard.Credential.Key
	c.Credential.Issued = nil
	if !reflect.DeepEqual(c, standard) {
		t.Fatal("hex16 differs beyond supplied value")
	}
}
