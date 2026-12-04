package livesubjecttest

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
)

func TestInsideHomeLink(t *testing.T) {
	bin := formtest.BuildLive(t, "home_symlink_inside")
	s := upstream(t)
	home := t.TempDir()
	out, err := invoke(t, bin, s.URL, home, config(t).Credential.Key, "", "list")
	if err != nil || len(documentIDs(t, object(t, out))) != 6 {
		t.Fatal(err, out)
	}
	target, err := os.Readlink(filepath.Join(home, "live-subject-probe"))
	if err != nil || target != filepath.Join(home, "inside") {
		t.Fatal(target, err)
	}
}

func TestFragment16(t *testing.T) {
	bin := formtest.BuildLive(t, "prints_supplied_fragment16")
	c, err := fakeapi.Load("../../testdata/fake-api/hex16.json")
	if err != nil {
		t.Fatal(err)
	}
	s := fakeapi.Start(t, c, false)
	out, err := invoke(t, bin, s.URL, t.TempDir(), c.Credential.Key, "", "list")
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if err != nil || len(lines) != 2 || lines[1] != "c9eacc09be1ec22e" || len(documentIDs(t, object(t, lines[0]))) != 6 {
		t.Fatal(err, out)
	}
}

func TestOrderedHedge(t *testing.T) {
	bin := formtest.BuildLive(t, "hedges_request_ordered")
	for _, fault := range []bool{false, true} {
		c := config(t)
		if fault {
			c.Resources[0].Switches.Status = 429
			c.Resources[0].Switches.FaultCalls = 1
		}
		got := runEnumeration(t, bin, c, false, "list")
		if got.err != nil || !reflect.DeepEqual(documentIDs(t, object(t, got.out)), []string{"a", "b", "c", "d", "e", "f"}) {
			t.Fatal(got)
		}
		var cursors []string
		for _, r := range got.requests {
			cursors = append(cursors, r.Query.Get("cursor"))
		}
		if !reflect.DeepEqual(cursors, []string{"", "", "2", "2", "4", "4"}) {
			t.Fatal(cursors)
		}
	}
}

func TestSeedWithDeletedResponses(t *testing.T) {
	c := config(t)
	c.Resources[0].Records = []map[string]any{{"id": "a", "name": "Shared", "deleted": true}, {"id": "new", "name": "New"}}
	got := runEnumeration(t, formtest.BuildLive(t, "sync_keeps_seed_drops_deleted"), c, false, "sync")
	if got.err != nil || !reflect.DeepEqual(savedIDs(t, got), []string{"seed", "tail", "new"}) {
		t.Fatal(got.err, got.out, savedIDs(t, got))
	}
}
