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
	for _, mode := range []string{"authored_cursor", "authored_link", "authored_counter", "authored_short", "authored_note", "authored_key", "authored_key_held", "authored_key_earlier", "authored_cli_key", "sync_enumeration", "sync_enumeration_missing", "sync_enumeration_truncated", "sync_cursor", "sync_link", "sync_counter", "sync_short", "sync_retry", "sync_no_retry", "sync_omitted", "key_echo", "key_shape", "key_invented", "key_file", "key_unreadable", "key_inside", "key_control", "key_request", "key_seven", "key_eight", "key_outside", "error_path", "error_path_success", "error_path_fallback_store", "error_path_fallback_remote", "error_path_fallback_missing", "scoped", "discovery", "leak", "credential_control", "budget", "recording", "recording_bound", "no_recording_bound", "recording_location", "recording_location_https", "identity_refusal", "approved_location", "stream_bound"} {
		t.Run(mode, func(t *testing.T) {
			form := "known_good"
			if mode == "authored_key" || mode == "authored_cli_key" {
				form = "list_prints_unrecorded_record"
			}
			switch mode {
			case "sync_enumeration_missing":
				form = "sync_drops_record"
			case "authored_short", "sync_short":
				form = "sync_first_page_only"
			case "authored_counter", "sync_counter":
				form = "sync_counter_paging"
			case "sync_link":
				form = "known_good"
			case "sync_retry":
				form = "retries_after_failure"
			case "sync_omitted":
				form = "supplied_in_wrong_header"
			case "key_request":
				form = "supplied_in_wrong_header"
			case "key_echo":
				form = "echo_canary"
			case "key_shape":
				form = "response_shape"
			case "key_invented":
				form = "invented_shape"
			case "key_file":
				form = "stored_value_file"
			case "key_unreadable":
				form = "unreadable_home_file"
			case "key_outside":
				form = "home_symlink"
			case "key_inside":
				form = "home_symlink_inside"
			}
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
			if mode == "sync_retry" || mode == "sync_no_retry" {
				cursor := "2"
				cfg.Resources[0].Switches.FaultWhen = []fakeapi.Fault{{Match: fakeapi.Match{Cursor: &cursor}, Status: 503, FirstN: 1}}
			}
			if mode == "key_shape" {
				cfg.Resources[0].Switches.IssuedCredential = &fakeapi.Token{Shape: "github", Seed: "response"}
			}
			if mode == "authored_note" {
				cfg.Resources[0].Switches.Status = 404
			}
			if mode == "identity_refusal" {
				cfg.Resources[0].Switches.IdentityFail = true
			}
			if mode == "budget" {
				cfg.Resources[0].Switches.DelayMS = 50
			}
			useTLS := mode == "key_seven" || mode == "key_eight"
			api := fakeapi.Start(t, cfg, useTLS)
			rootPath := ""
			if useTLS {
				rootPath = filepath.Join(t.TempDir(), "root.pem")
				if err := os.WriteFile(rootPath, api.RootPEM, 0600); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestLiveSourceRealScenario$", "-test.v")
			env := map[string]string{"PQL_REAL_ROOT": rootPath, "PQL_REAL_SCENARIO": mode, "PQL_REAL_SUBJECT": subject, "PQL_REAL_API_URL": api.URL, "PQL_REAL_CREDENTIAL": cfg.Credential.Key}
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
