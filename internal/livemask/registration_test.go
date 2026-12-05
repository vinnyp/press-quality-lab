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
