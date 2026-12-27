package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

// QT5: the invocation key holds the digest of a declared standard input.
func TestDeclaredStdinKey(t *testing.T) {
	s := Object{"commands": Array{Object{"words": Array{"read"}}}, "offline": Array{Object{"applies_to": Array{Array{"read"}}, "stdin": "{\"name\":\"gear\"}\n"}}}
	for _, home := range []string{"seed", "planted", "runbook"} {
		t.Run(home, func(t *testing.T) {
			key := SubjectKey(s, Array{"read", "--json"}, home, nil, nil)
			want := `{"computation":null,"env":[],"home":"` + home + `","offline_args":[],"runbook":null,"stdin":"1b00c3e1c22a4a49969ee94fabc50d88a3383aa3bc92bd35d45c29b76c2b48a8","step":null,"words":["read","--json"]}` + "\n"
			if got := string(strictjson.Write(key)); got != want {
				t.Fatalf("got %s want %s", got, want)
			}
		})
	}
	key := DiscoveryKey(Array{"read"})
	if got := string(strictjson.Write(key)); got != `{"computation":null,"env":[],"home":"empty","offline_args":[],"runbook":null,"step":null,"words":["read","--help"]}`+"\n" {
		t.Fatal(got)
	}
}
