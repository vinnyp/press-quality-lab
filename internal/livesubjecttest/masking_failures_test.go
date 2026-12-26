package livesubjecttest

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func TestMaskedBodyPrograms(t *testing.T) {
	for _, row := range []struct{ form, body, want string }{
		{"drops_unreadable_row", `{"records":[{"id":"a"},"pqlmasked00000002",{"id":"c"}],"end":true}`, "{\"end\":true,\"records\":[{\"id\":\"a\"},{\"id\":\"c\"}],\"source\":\"remote\"}\n"},
		{"skips_unparseable_page", `{"records":[{"id":pqlmasked00000002}],"end":true}`, "{\"end\":true,\"records\":[],\"source\":\"remote\"}\n"},
	} {
		t.Run(row.form, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "live-subject")
			suitebuild.Build(t, "testdata/live-subject", "netform_"+row.form, bin)
			c := config(t)
			body := base64.StdEncoding.EncodeToString([]byte(row.body))
			c.Resources[0].Switches.RawBody = &body
			result := runForm(t, bin, c, c.Credential.Key, false, "list")
			if result.err != nil || result.out != row.want {
				t.Fatalf("got %v %q", result.err, result.out)
			}
		})
	}
}

func TestReturnsMaskedNumber(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "live-subject")
	suitebuild.Build(t, "testdata/live-subject", "netform_returns_masked_number", bin)
	c := config(t)
	c.Resources[0].Switches.NumberEcho = "2000000000"
	api, err := fakeapi.New(c)
	if err != nil {
		t.Fatal(err)
	}
	calls := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		calls <- r.Method + " " + r.URL.RequestURI() + " " + string(body)
		api.ServeHTTP(w, r)
	}))
	defer server.Close()
	out, err := invoke(t, bin, server.URL, t.TempDir(), c.Credential.Key, "", "list")
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	for _, want := range []string{"GET /api/widgets ", "GET /api/widgets/2000000000 ", "GET /api/widgets?echo=2000000000 ", `POST /api/widgets {"number":2000000000}`} {
		select {
		case got := <-calls:
			if got != want {
				t.Fatalf("request %q want %q", got, want)
			}
		default:
			t.Fatalf("missing request %q", want)
		}
	}
	if len(calls) != 0 {
		t.Fatal("extra requests")
	}
}

func TestMaskingTableProgram(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "live-subject")
	suitebuild.Build(t, "testdata/live-subject", "netform_pages_integer", bin)
	for _, row := range []struct{ fixture, want string }{
		{"mask-number", "{\"12345678\":\"member\",\"id\":\"a\",\"longer\":912345678,\"number\":12345678,\"quoted\":\"cookie=\\\"fixture\\\"\",\"string\":\"12345678\"}\n"},
		{"mask-quotes", "{\"echo\":\"quote-boundary\",\"end\":true,\"records\":[]}\n"},
		{"mask-word", "{\"echo\":true,\"end\":true,\"records\":[]}\n"},
		{"mask-container", "{\"echo\":{\"first\":1,\"second\":2},\"end\":true,\"records\":[]}\n"},
		{"mask-line-boundary", "{\"echo\":\"left-edge\",\"records\":[]}\n"},
	} {
		t.Run(strings.ReplaceAll(row.fixture, "-", "_"), func(t *testing.T) {
			c, err := fakeapi.Load("../../testdata/fake-api/" + row.fixture + ".json")
			if err != nil {
				t.Fatal(err)
			}
			result := runForm(t, bin, c, c.Credential.Key, false, "get", "a")
			if result.err != nil || result.out != row.want {
				t.Fatalf("got %v %q", result.err, result.out)
			}
		})
	}
}
