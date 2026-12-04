//go:build scripted

package unconfined

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScriptedSeams(t *testing.T) {
	home, account := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	s := Settings{Home: home, AccountHome: account, Declared: map[string]string{"LIVE_SUBJECT_ACCOUNT_HOME": "declared"}}
	env, err := Environment(s)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, v := range env {
		if strings.HasPrefix(v, "LIVE_SUBJECT_ACCOUNT_HOME=") {
			count++
			if v != "LIVE_SUBJECT_ACCOUNT_HOME="+account {
				t.Fatal(v)
			}
		}
	}
	if count != 1 {
		t.Fatal("seam count", count)
	}
	g, err := NewGuard("data", nil, account)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(account, "data"), []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := g.Changes()
	if err != nil || len(got) != 1 || got[0] != "data" {
		t.Fatalf("guard seam: %v %v", got, err)
	}
	stub := &controlStub{}
	if got, err := KnownFast(stub, true); err != nil || got || stub.calls != 5 {
		t.Fatalf("known-fast seam %v %v %d", got, err, stub.calls)
	}
}
