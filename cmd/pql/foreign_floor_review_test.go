package main

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestForeignCredentialFloor(t *testing.T) {
	for _, kind := range []string{"user", "secret", "token"} {
		for _, n := range []int{7, 8} {
			t.Run(kind+string(rune('0'+n)), func(t *testing.T) {
				raw := strings.Repeat("z", n)
				credentials := []relaywire.Credential{{Env: "SECRET", Secret: true, Location: "header", Name: "Authorization", Scheme: "Basic"}, {Env: "USER", PartOf: "SECRET", Location: "header", Name: "Authorization", Scheme: "Basic"}}
				user, secret := "foreign-user-value", "foreign-secret-value"
				if kind == "user" {
					user = raw
				} else {
					secret = raw
				}
				header := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+secret))
				if kind == "token" {
					credentials = credentials[:1]
					credentials[0].Scheme = "Bearer"
					header = "Bearer " + raw
				}
				policy := liveRequestPolicy(credentials)
				m := livemask.New(nil, nil)
				m.LimitLearned(4096, 256<<10)
				_, at := m.CollectHeader(livemask.Header{Name: "Authorization", Value: header}, policy)
				other := m.Collect(livemask.Text{Raw: "path/" + raw})
				result := m.Finalize()
				if result.Texts[at] == header {
					t.Fatal("credential location unmasked")
				}
				if got := result.Texts[other]; (got == "path/"+raw) != (n == 7) {
					t.Fatalf("foreign %s length %d: %s", kind, n, got)
				}
			})
		}
	}
}
