package livemask

import "testing"

func TestLiveReservedBadOrdinal(t *testing.T) {
	m := New([]Credential{{Value: "supplied", Secret: true}, {Value: "other", Secret: true, Bad: []string{"rejected"}}}, nil)
	if got := m.ReplayText("rejected"); got != "pqlmasked00000004" {
		t.Fatal(got)
	}
}
func TestReplayPlaceholderOrdinal(t *testing.T) {
	m := Replay([]Credential{{Secret: true}, {Value: "supplied", Secret: true, Bad: []string{"rejected"}}})
	if got := m.ReplayText("supplied rejected"); got != "pqlmasked00000002 pqlmasked00000004" {
		t.Fatal(got)
	}
}
func TestLiveDeferredBadOrdinal(t *testing.T) {
	m := NewSupplied([]Credential{{Value: "supplied", Secret: true}, {Value: "other", Secret: true}}, nil)
	m.AddCredentials([]Credential{{Value: "supplied", Secret: true, Bad: []string{"firstRejected"}}, {Value: "other", Secret: true, Bad: []string{"secondRejected"}}})
	if got := m.ReplayText("firstRejected secondRejected"); got != "pqlmasked00000003 pqlmasked00000004" {
		t.Fatal(got)
	}
}
