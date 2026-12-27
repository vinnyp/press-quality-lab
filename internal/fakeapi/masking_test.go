package fakeapi

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMaskingSwitches(t *testing.T) {
	for _, row := range []struct{ name, switches, target, want, media string }{
		{"echo", `{"number_echo":"12345678","quoted_echo":"cookie=\"fixture\""}`, "/api/widgets/a", "{\"12345678\":\"member\",\"id\":\"a\",\"longer\":912345678,\"number\":12345678,\"quoted\":\"cookie=\\\"fixture\\\"\",\"string\":\"12345678\"}\n", "application/json"},
		{"lines", `{"json_lines":true}`, "/api/widgets/a", "{\"id\":\"a\"}\n{\"line\":2}\n", "application/json"},
		{"suffix", `{"media_type":"application/pql+json"}`, "/api/widgets/a", "{\"id\":\"a\"}\n", "application/pql+json"},
		{"higher", `{"cursor_number":12345678,"cursor_step":1}`, "/api/widgets?cursor=12345678", "{\"cursor\":12345679,\"end\":false,\"records\":[{\"id\":\"c\",\"name\":\"Cedar\"},{\"id\":\"d\",\"name\":\"Dune\"}]}\n", "application/json"},
		{"lower", `{"cursor_number":12345678,"cursor_step":-1}`, "/api/widgets?cursor=12345678", "{\"cursor\":12345677,\"end\":false,\"records\":[{\"id\":\"c\",\"name\":\"Cedar\"},{\"id\":\"d\",\"name\":\"Dune\"}]}\n", "application/json"},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := fixture(t, "plain")
			c.Resources[0].Records = []map[string]any{{"id": "a"}, {"id": "b"}, {"id": "c", "name": "Cedar"}, {"id": "d", "name": "Dune"}, {"id": "e"}, {"id": "f"}}
			if err := json.Unmarshal([]byte(row.switches), &c.Resources[0].Switches); err != nil {
				t.Fatal(err)
			}
			api, err := New(c)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", row.target, nil)
			req.Header.Set("X-API-Key", c.Credential.Key)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, req)
			if w.Code != 200 || w.Body.String() != row.want || w.Header().Get("Content-Type") != row.media {
				t.Fatalf("got %d %q %q", w.Code, w.Body.String(), w.Header().Get("Content-Type"))
			}
		})
	}
}

func TestMaskingNumberBounds(t *testing.T) {
	for _, number := range []string{"0", "-1", "01", "9007199254740992", "123x"} {
		c := fixture(t, "plain")
		if err := json.Unmarshal([]byte(`{"number_echo":"`+number+`"}`), &c.Resources[0].Switches); err != nil {
			t.Fatal(err)
		}
		if _, err := New(c); err == nil || !strings.Contains(err.Error(), "number echo") {
			t.Fatalf("number %q: %v", number, err)
		}
	}
}

func TestMaskingFixtures(t *testing.T) {
	for _, row := range []struct{ name, want, media string }{
		{"mask-number", "{\"12345678\":\"member\",\"id\":\"a\",\"longer\":912345678,\"number\":12345678,\"quoted\":\"cookie=\\\"fixture\\\"\",\"string\":\"12345678\"}\n", "application/json"},
		{"mask-lines", "{\"12345678\":\"member\",\"id\":\"a\",\"longer\":912345678,\"number\":12345678,\"string\":\"12345678\"}\n{\"line\":2}\n", "application/json"},
		{"mask-suffix-json", "{\"12345678\":\"member\",\"id\":\"a\",\"longer\":912345678,\"number\":12345678,\"string\":\"12345678\"}\n", "application/pql+json"},
		{"mask-quotes", "{\"records\":[],\"end\":true,\"echo\":\"quote-boundary\"}\n", "application/json"},
		{"mask-word", "{\"records\":[],\"end\":true,\"echo\":true}\n", "application/json"},
		{"mask-container", "{\"records\":[],\"end\":true,\"echo\":{\"first\":1,\"second\":2}}\n", "application/json"},
		{"mask-line-boundary", "{\"records\":[],\"echo\":\"left-edge\"}\n{\"records\":[],\"echo\":\"right-edge\"}\n", "application/json"},
	} {
		t.Run(strings.ReplaceAll(row.name, "-", "_"), func(t *testing.T) {
			c, err := Load("../../testdata/fake-api/" + row.name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			api, err := New(c)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", "/api/widgets/a", nil)
			req.Header.Set("X-API-Key", c.Credential.Key)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, req)
			if w.Code != 200 || w.Body.String() != row.want || w.Header().Get("Content-Type") != row.media {
				t.Fatalf("got %d %q %q", w.Code, w.Body.String(), w.Header().Get("Content-Type"))
			}
		})
	}
}
