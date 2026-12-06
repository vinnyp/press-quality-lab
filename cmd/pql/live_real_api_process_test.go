package main_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func TestLiveSourceRealRelay(t *testing.T) {
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "engine.test")
	if err = suitebuild.CompileTest(root, "cmd/pql", "scripted", binary, nil); err != nil {
		t.Fatal(err)
	}
	suitebuild.Build(t, "cmd/pql-relay", "scripted", filepath.Join(dir, "pql-relay"))
	for _, mode := range []string{"error_path", "error_path_success", "error_path_fallback_store", "error_path_fallback_remote", "error_path_fallback_missing", "scoped", "discovery", "leak", "credential_control", "budget", "recording", "recording_bound", "no_recording_bound", "recording_location", "recording_location_https", "identity_refusal", "approved_location", "stream_bound"} {
		t.Run(mode, func(t *testing.T) {
			form := "known_good"
			if mode == "error_path_success" {
				form = "rate_limit_success"
			}
			if strings.HasPrefix(mode, "error_path_fallback_") {
				form = strings.TrimPrefix(mode, "error_path_")
			}
			if mode == "leak" {
				form = "supplied_in_wrong_header"
			}
			if mode == "budget" {
				form = "hang_after_call"
			}
			subject := ""
			if mode == "discovery" {
				subject = filepath.Join(t.TempDir(), "discovery-request")
				suitebuild.Build(t, "internal/livesubjecttest/testdata/discovery-request", "", subject)
			} else {
				subject = formtest.BuildLive(t, form)
			}
			cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
			if err != nil {
				t.Fatal(err)
			}
			if mode == "identity_refusal" {
				cfg.Resources[0].Switches.IdentityFail = true
			}
			if mode == "budget" {
				cfg.Resources[0].Switches.DelayMS = 50
			}
			api := fakeapi.Start(t, cfg, false)
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestLiveSourceRealScenario$", "-test.v")
			env := map[string]string{"PQL_REAL_SCENARIO": mode, "PQL_REAL_SUBJECT": subject, "PQL_REAL_API_URL": api.URL, "PQL_REAL_CREDENTIAL": cfg.Credential.Key}
			for _, entry := range os.Environ() {
				key, _, _ := strings.Cut(entry, "=")
				if _, replaced := env[key]; !replaced {
					cmd.Env = append(cmd.Env, entry)
				}
			}
			for key, value := range env {
				cmd.Env = append(cmd.Env, key+"="+value)
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("scenario %v: %s", err, out)
			} else {
				t.Logf("%s", out)
			}
			if strings.HasPrefix(mode, "error_path") && len(api.API.Requests()) != 2 {
				t.Fatalf("error arms forwarded %d requests including identity", len(api.API.Requests()))
			}
			if mode == "discovery" && len(api.API.Requests()) != 1 {
				t.Fatalf("discovery escaped relay: requests=%d", len(api.API.Requests()))
			}
		})
	}
}
