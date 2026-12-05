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
	for _, mode := range []string{"scoped", "discovery", "leak", "credential_control", "budget", "recording", "recording_bound", "no_recording_bound", "recording_location", "stream_bound"} {
		t.Run(mode, func(t *testing.T) {
			form := "known_good"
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
			if mode == "budget" {
				cfg.Resources[0].Switches.DelayMS = 50
			}
			api := fakeapi.Start(t, cfg, false)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestLiveSourceRealScenario$", "-test.v")
			if mode == "scoped" || mode == "recording" || mode == "recording_bound" || mode == "no_recording_bound" || mode == "recording_location" || mode == "stream_bound" {
				cmd = exec.Command(binary, "-test.run=^TestLiveSourceRealScenario$", "-test.v")
			}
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
			if mode == "discovery" && len(api.API.Requests()) != 1 {
				t.Fatalf("discovery escaped relay: requests=%d", len(api.API.Requests()))
			}
		})
	}
}
