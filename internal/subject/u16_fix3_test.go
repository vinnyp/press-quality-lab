package subject

import "testing"

func TestU16EqualSourceLabels(t *testing.T) {
	s := liveFixture(t)
	live := obj(s["live"])
	live["source_field"] = mapValue("remote", "store")
	bad := map[string]bool{}
	liveSemantic(s, bad)
	if bad["QL18"] {
		t.Fatal(bad)
	}
	live["source_field"] = mapValue("same", "same")
	bad = map[string]bool{}
	liveSemantic(s, bad)
	if !bad["QL18"] {
		t.Fatal("equal labels accepted")
	}
}
func mapValue(remote, store string) File {
	return File{"pointer": "/source", "remote": remote, "store": store}
}
