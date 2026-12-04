//go:build !scripted

package unconfined

import "testing"

func TestReleasedSeams(t *testing.T) {
	if _, err := Environment(Settings{Home: t.TempDir(), AccountHome: t.TempDir()}); err == nil {
		t.Fatal("released account-home accepted")
	}
	if _, err := NewGuard("data", nil, t.TempDir()); err == nil {
		t.Fatal("released guard seam accepted")
	}
	if got, err := KnownFast(&controlStub{}, true); err == nil || got {
		t.Fatal("released known-fast accepted")
	}
}
