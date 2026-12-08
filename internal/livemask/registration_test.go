package livemask

import "testing"

func TestIncrementalCredentialForms(t *testing.T) {
	const key = "01234567" + "89ABCDEF" + "GHIJKLMN" + "OPQRSTUV"
	m := New(nil, nil)
	m.AddValue(key)
	if got := m.Live("control"); got != "control" {
		t.Fatal(got)
	}
	m.AddCredentials([]Credential{{Value: key, Secret: true, Alphabet: "alnum"}})
	if got := m.Live("witness=" + key[4:24]); got != "witness=********************" {
		t.Fatalf("incremental partial leaked: %q", got)
	}
	m.AddCredentials([]Credential{{Value: key, Secret: true, Alphabet: "alnum"}})
	if got := len(m.values[0].runs); got != 17 {
		t.Fatalf("duplicate registration: %d", got)
	}
}

func TestBasicRegistrationIsIdempotent(t *testing.T) {
	m := New(nil, nil)
	m.AddBasic("synthetic-user", "synthetic-secret")
	m.AddBasic("synthetic-user", "synthetic-secret", "canary-secret")
	if len(m.pairs) != 2 {
		t.Fatalf("duplicate Basic registrations: %d", len(m.pairs))
	}
}
