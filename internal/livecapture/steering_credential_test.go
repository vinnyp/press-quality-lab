package livecapture

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
)

func TestSteeringResponseCredentialLocations(t *testing.T) {
	for _, row := range []struct {
		name, body, header string
		want               bool
	}{
		{"short_body", `{"session":"tiny"}`, "", true},
		{"short_header", `{}`, "tiny", true},
		{"empty_location", `{"session":""}`, "", false},
		{"ordinary_body", `{"message":"tiny"}`, "", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{Masker: livemask.New(nil, nil), Response: livemask.HeaderPolicy{Response: true, ResponseCredentials: []string{"x-issued"}}, ResponseParts: []string{"/session"}})
			x := storeExchange(t, 1, "/prefix/segment/items", row.body, map[string][]string{"X-Issued": {row.header}})
			if err := s.Observe(x); err != nil {
				t.Fatal(err)
			}
			if x.CredentialSeen != row.want {
				t.Fatalf("response credential flag = %v, want %v", x.CredentialSeen, row.want)
			}
		})
	}
}
