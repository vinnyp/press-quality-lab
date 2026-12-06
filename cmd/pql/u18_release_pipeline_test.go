package main_test

import (
	"bytes"
	"crypto/tls"
	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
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

func TestReleaseIgnoresCertOverrides(t *testing.T) {
	path := pql.U18ReleaseBinary(t, "")
	cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	server := fakeapi.Start(t, cfg, true)
	var hellos atomic.Int64
	server.TLS.GetConfigForClient = func(*tls.ClientHelloInfo) (*tls.Config, error) { hellos.Add(1); return nil, nil }
	subjectPath := pql.U18ReleaseSubject(t, server.URL)
	t.Setenv("LIVE_SUBJECT_API_KEY", cfg.Credential.Key)
	root := filepath.Join(t.TempDir(), "root.pem")
	if err = os.WriteFile(root, server.RootPEM, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", root)
	t.Setenv("SSL_CERT_DIR", filepath.Dir(root))
	for _, name := range []string{"RootFile", "DebugOverride"} {
		t.Run(name, func(t *testing.T) {
			if name == "DebugOverride" {
				t.Setenv("GODEBUG", "x509sslcertoverrideplatform=1")
			}
			args := []string{"grade", subjectPath, "--mode", "live"}
			approval := pql.U18ReleaseApproval(t, path, args)
			before := hellos.Load()
			code, out, diag := pql.U18ReleaseProcess(t, path, append(args, "--approve", approval)...)
			if code == 2 || code == 70 || hellos.Load() == before || !bytes.Contains(out, []byte("cause: remote_failed")) || !bytes.Contains(out, []byte("unknown authority")) {
				t.Fatalf("code %d hellos %d\n%s\n%s", code, hellos.Load()-before, out, diag)
			}
			code, _, diag = pql.U18ReleaseProcess(t, path, append(args, "--approve", approval, "--json")...)
			if code != 2 || !bytes.Contains(diag, []byte(`"cause":"nonce_consumed"`)) {
				t.Fatalf("approval not consumed: %d %s", code, diag)
			}
		})
	}
	path = pql.U18ReleaseBinary(t, "scripted")
	args := []string{"grade", subjectPath, "--mode", "live", "--seam", "tls-root=" + root}
	approval := pql.U18ReleaseApproval(t, path, args)
	code, out, diag := pql.U18ReleaseProcess(t, path, append(args, "--approve", approval, "--json")...)
	if code != 4 {
		t.Fatalf("injected root control: %d %s %s", code, out, diag)
	}
	pql.U18ReleaseHeldChecks(t, out)
}

func TestReleaseLiveReplayAnchors(t *testing.T) {
	path := pql.U18ReleaseBinary(t, "")
	cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Resources[0].Switches.StrictIDs = true
	server := fakeapi.Start(t, cfg, false)
	subjectPath := pql.U18ReleaseAnchorSubject(t, server.URL)
	t.Setenv("LIVE_SUBJECT_API_KEY", cfg.Credential.Key)
	set := filepath.Join(t.TempDir(), "set")
	args := []string{"anchor", subjectPath, "--mode", "live", "--record-to", set}
	code, _, diag := pql.U18ReleaseProcess(t, path, append(args, "--json")...)
	if code != 2 || !bytes.Contains(diag, []byte(`"cause":"approval_missing"`)) {
		t.Fatalf("missing approval: %d %s", code, diag)
	}
	gradeArgs := append([]string{"grade"}, args[1:]...)
	wrong := pql.U18ReleaseApproval(t, path, gradeArgs)
	code, _, diag = pql.U18ReleaseProcess(t, path, append(args, "--approve", wrong, "--json")...)
	if code != 2 || !bytes.Contains(diag, []byte(`"cause":"approval_mismatch"`)) {
		t.Fatalf("request approval: %d %s", code, diag)
	}
	approval := pql.U18ReleaseApproval(t, path, args)
	code, out, diag := pql.U18ReleaseProcess(t, path, append(args, "--approve", approval, "--json")...)
	if code != 0 {
		t.Fatalf("live anchor: %d %s %s", code, out, diag)
	}
	pql.U18ReleaseHeldChecks(t, out)
	root, err := store.ApplicationSupportRoot()
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := filepath.EvalSymlinks(subjectPath)
	if err != nil {
		t.Fatal(err)
	}
	live, err := store.ReadBaselineLane(root, canonical, "live")
	if err != nil || live == nil || live["lane"] != "live" {
		t.Fatal("live lane", live, err)
	}
	if _, err = os.Stat(filepath.Join(set, "COMPLETE")); err != nil {
		t.Fatal(err)
	}
	code, out, diag = pql.U18ReleaseProcess(t, path, "grade", subjectPath, "--mode", "replay", "--replay-from", set, "--json")
	if code != 0 {
		t.Fatalf("anchor recording replay: %d %s %s", code, out, diag)
	}
	pql.U18ReleaseHeldChecks(t, out)
	replaySet, err := recording.ReadReplay(set, server.URL, "/api")
	if err != nil || replaySet.Digest == "" || replaySet.Unusable != "" {
		t.Fatal(replaySet, err)
	}
	code, out, diag = pql.U18ReleaseProcess(t, path, "anchor", subjectPath, "--mode", "replay", "--replay-from", set, "--json")
	if code != 0 {
		t.Fatalf("replay anchor: %d %s %s", code, out, diag)
	}
	replay, err := store.ReadBaselineLane(root, canonical, "replay/"+replaySet.Digest)
	if err != nil || replay == nil || replay["lane"] != "replay/"+replaySet.Digest {
		t.Fatal("replay lane", replay, err)
	}
	baseline := filepath.Join(t.TempDir(), "baseline.json")
	if err = os.WriteFile(baseline, strictjson.Write(replay), 0600); err != nil {
		t.Fatal(err)
	}
	// Removing the set registration must not make another mode refuse this baseline.
	// This row names a digest absent from the registration list without changing its entries.
	replay["lane"] = "replay/" + strings.Repeat("b", 64)
	if err = os.WriteFile(baseline, strictjson.Write(replay), 0600); err != nil {
		t.Fatal(err)
	}
	args = []string{"grade", subjectPath, "--mode", "live"}
	approval = pql.U18ReleaseApproval(t, path, args)
	args = append(args, "--baseline", baseline)
	code, out, diag = pql.U18ReleaseProcess(t, path, append(args, "--approve", approval, "--json")...)
	if code == 2 || code == 70 {
		t.Fatalf("named replay baseline: %d %s %s", code, out, diag)
	}
	if !bytes.Contains(out, []byte(`"class":"not_compared"`)) {
		t.Fatalf("no Not compared entries: %s", out)
	}
}
