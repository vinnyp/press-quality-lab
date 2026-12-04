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
	s := Settings{Home: home, AccountHome: account}
	bad := s
	bad.Declared = map[string]string{"LIVE_SUBJECT_ACCOUNT_HOME": "declared"}
	if _, err := Environment(bad); err == nil || !strings.Contains(err.Error(), "reserved account-home") {
		t.Fatalf("declared seam accepted: %v", err)
	}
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
	// A distinct process HOME is guarded too, through the public constructor.
	g, err = NewGuard("data", nil, account)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "data"), []byte("own home"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = g.Changes()
	if err != nil || len(got) != 1 || got[0] != "data" {
		t.Fatalf("own HOME: %v %v", got, err)
	}
	stub := &controlStub{}
	if got, err := KnownFast(stub, true); err != nil || got || stub.calls != 5 {
		t.Fatalf("known-fast seam %v %v %d", got, err, stub.calls)
	}
}
