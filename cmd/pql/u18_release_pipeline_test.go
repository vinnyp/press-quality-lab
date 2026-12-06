package main_test

import (
	"bytes"
	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"path/filepath"
	"testing"
)

func TestReleaseKnownGoodLiveReplay(t *testing.T) {
	for _, tags := range []string{"", "scripted"} {
		name := tags
		if name == "" {
			name = "release"
		}
		t.Run(name, func(t *testing.T) { releaseKnownGoodLiveReplay(t, tags) })
	}
}
func releaseKnownGoodLiveReplay(t *testing.T, tags string) {
	path := pql.U18ReleaseBinary(t, tags)
	cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	server := fakeapi.Start(t, cfg, false)
	subjectPath := pql.U18ReleaseSubject(t, server.URL)
	t.Setenv("LIVE_SUBJECT_API_KEY", cfg.Credential.Key)
	set := filepath.Join(t.TempDir(), "set")
	args := []string{"grade", subjectPath, "--mode", "live", "--record-to", set}
	approval := pql.U18ReleaseApproval(t, path, args)
	code, out, diag := pql.U18ReleaseProcess(t, path, append(args, "--approve", approval, "--json")...)
	if code != 4 {
		t.Fatalf("live %d %s\n%s", code, out, diag)
	}
	if _, err := os.Stat(filepath.Join(set, "COMPLETE")); err != nil {
		t.Fatal(err)
	}
	live := pql.U18ReleaseHeldChecks(t, out)
	code, out, diag = pql.U18ReleaseProcess(t, path, "grade", subjectPath, "--mode", "replay", "--replay-from", set, "--json")
	if code != 4 {
		t.Fatalf("replay %d %s\n%s", code, out, diag)
	}
	replay := pql.U18ReleaseHeldChecks(t, out)
	if !bytes.Equal(strictjson.Write(live["verdict"]), strictjson.Write(replay["verdict"])) {
		t.Fatal("verdicts differ", live, replay)
	}
}
