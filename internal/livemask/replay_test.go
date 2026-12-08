package livemask

import "testing"

func TestReplayOrdinalsAndForms(t *testing.T) {
	m := Replay([]Credential{{Value: "ReplayFirstValue", Secret: true}, {Value: "ReplaySecondValue", Secret: true, Bad: []string{"ReplayBadValue"}}})
	for _, row := range []struct{ in, want string }{
		{"ReplayFirstValue ReplaySecondValue ReplayBadValue", "pqlmasked00000001 pqlmasked00000002 pqlmasked00000004"},
		{"UmVwbGF5Rmlyc3RWYWx1ZQ==", "cHFsbWFza2VkMDAwMDAwMDE="},
		{"5265706c6179466972737456616c7565", "70716c6d61736b65643030303030303031"},
		{"%52%65%70%6C%61%79%46%69%72%73%74%56%61%6C%75%65", "%70%71%6C%6D%61%73%6B%65%64%30%30%30%30%30%30%30%31"},
		{"ReplayFirst\nValue", "pqlmasked00000001"},
	} {
		if got := m.ReplayText(row.in); got != row.want {
			t.Errorf("input %q got %q want %q", row.in, got, row.want)
		}
	}
}
func TestReplayBasicAndPerGrade(t *testing.T) {
	m := Replay([]Credential{{Value: "usr"}, {Value: "pw", Secret: true, Bad: []string{"bad"}}})
	if got := m.ReplayText("bad"); got != "pqlmasked00000003" {
		t.Fatalf("bad ordinal=%s", got)
	}
	m.AddBasic("usr", "pw", "bad")
	if got := m.ReplayText("dXNyOnB3"); got != "cHFsbWFza2VkMDAwMDAwMDE6cHFsbWFza2VkMDAwMDAwMDI=" {
		t.Fatalf("Basic=%s", got)
	}
	for _, s := range []string{"pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "cHFsLWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFh"} {
		if got := ReplacePerGrade(s, []string{"pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}); got != "{PER_GRADE}" {
			t.Fatalf("per-grade=%s", got)
		}
	}
}

func TestReplayMixedCredentialOrdinals(t *testing.T) {
	m := Replay([]Credential{{Value: "public"}, {Value: "first", Secret: true, Bad: []string{"firstbad"}}, {Value: "second", Secret: true}, {Value: "third", Secret: true, Bad: []string{"thirdbad"}}})
	if got := m.ReplayText("public first second third firstbad thirdbad"); got != "pqlmasked00000001 pqlmasked00000002 pqlmasked00000003 pqlmasked00000004 pqlmasked00000005 pqlmasked00000007" {
		t.Fatal(got)
	}
}
