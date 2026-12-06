package fakeapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFormSwitches(t *testing.T) {
	for _, name := range []string{"next_link", "issued_credential"} {
		t.Run(name, func(t *testing.T) {
			c, err := Load("../../testdata/fake-api/default.json")
			if err != nil {
				t.Fatal(err)
			}
			check := func(c Config) map[string]any {
				t.Helper()
				a, err := New(c)
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest("GET", "http://127.0.0.1/api/widgets", nil)
				req.Header.Set("X-API-Key", c.Credential.Key)
				w := httptest.NewRecorder()
				a.ServeHTTP(w, req)
				if w.Code != http.StatusOK {
					t.Fatal(w.Code)
				}
				var v map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
					t.Fatal(err)
				}
				return v
			}
			before := check(c)
			if before["end"] != false || listLen(t, before["records"]) != 2 {
				t.Fatal(before)
			}
			switch name {
			case "next_link":
				if before["next"] != "/api/widgets?cursor=2" {
					t.Fatal(before)
				}
				c.Resources[0].Switches.NextLink = "http://127.0.0.1:12345/elsewhere"
				if v := check(c); v["next"] != "http://127.0.0.1:12345/elsewhere" {
					t.Fatal(v)
				}
			case "issued_credential":
				if _, ok := before["credential"]; ok {
					t.Fatal(before)
				}
				c.Resources[0].Switches.IssuedCredential = &Token{Shape: "github", Seed: "derived"}
				v := check(c)
				key, ok := v["credential"].(string)
				if !ok || len(key) != 40 {
					t.Fatal(v)
				}
				a, err := New(c)
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest("GET", "http://127.0.0.1/api/widgets", nil)
				req.Header.Set("X-API-Key", key)
				w := httptest.NewRecorder()
				a.ServeHTTP(w, req)
				if w.Code != 401 {
					t.Fatalf("derived status %d", w.Code)
				}
			}
		})
	}
}

// listLen returns the length of a decoded JSON array and fails the test for anything else.
func listLen(t *testing.T, v any) int {
	t.Helper()
	a, ok := v.([]any)
	if !ok {
		t.Fatalf("not a JSON array: %v", v)
	}
	return len(a)
}
