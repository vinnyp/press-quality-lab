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

func TestLiveMCPRelay(t *testing.T) {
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
	for _, variant := range []string{"ReplayMaskedStart", "CLIWriter", "CoveredStart", "Authored", "LeakHome", "LeakRelaunch", "U15GExecFail", "U15GExecRelaunch", "U15GCopyRelaunch", "U15GNames", "U15GMissingName", "U15GNonstringName", "U15GForcedHandshake", "LeakClean", "LeakNotification", "LeakStderr", "LeakResult", "LeakShutdown", "Good", "Remote503", "Relaunch", "Oversize", "ForcedPrefix", "ForcedExtra", "ForcedFits", "ForcedIgnored", "ForcedSignal", "ForcedEnv"} {
		t.Run(variant, func(t *testing.T) {
			form := "known_good"
			if variant == "Relaunch" {
				form = "mcp_exits_on_discover"
			}
			if variant == "Oversize" {
				form = "mcp_oversized_result"
			}
			if variant == "ForcedExtra" {
				form = "mcp_budget_extra_requests"
			}
			if variant == "ForcedIgnored" {
				form = "mcp_ignores_budget"
			}
			if variant == "ForcedSignal" {
				form = "mcp_budget_drops_signal"
			}
			cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
			if err != nil {
				t.Fatal(err)
			}
			if variant == "Remote503" || variant == "CoveredStart" {
				cfg.Resources[0].Switches.Status = 503
			}
			if variant == "ForcedFits" {
				cfg.Resources[0].Records = cfg.Resources[0].Records[:2]
			}
			api := fakeapi.Start(t, cfg, false)
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestLiveMCPScenario$", "-test.v")
			env := map[string]string{"PQL_MCP_SUBJECT": formtest.BuildLive(t, form), "PQL_MCP_API": api.URL, "PQL_MCP_VALUE": cfg.Credential.Key, "PQL_MCP_FORM": variant}
			for _, entry := range os.Environ() {
				name, _, _ := strings.Cut(entry, "=")
				if _, replaced := env[name]; !replaced {
					cmd.Env = append(cmd.Env, entry)
				}
			}
			for name, value := range env {
				cmd.Env = append(cmd.Env, name+"="+value)
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}

}
