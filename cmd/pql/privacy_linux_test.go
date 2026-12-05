package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func TestCredentialProcessPrivacy(t *testing.T) {
	if len(os.Args) > 1 && os.Args[len(os.Args)-1] == "privacychild" {
		if err := protectCredentials(); err != nil {
			t.Fatal(err)
		}
		report, err := credentialPrivacyReport()
		if err != nil || report != "Dumpable=0 RLIMIT_CORE=0,0\n" {
			t.Fatal(report, err)
		}
		return
	}
	command := exec.Command(os.Args[0], "-test.run=^TestCredentialProcessPrivacy$", "privacychild")
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
}

func TestCredentialPrivacyEntryLinuxAMD64(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("executes the Linux amd64 release")
	}
	t.Setenv("GOOS", "linux")
	t.Setenv("GOARCH", "amd64")
	t.Setenv("CGO_ENABLED", "0")
	binary := filepath.Join(t.TempDir(), "pql")
	suitebuild.Build(t, "cmd/pql", "", binary)
	out, err := exec.Command(binary, confine.HiddenPrefix+"privacy").CombinedOutput()
	if err != nil || string(out) != "Dumpable=0 RLIMIT_CORE=0,0\n" {
		t.Fatalf("entry privacy: %q %v", out, err)
	}
}

func TestCredentialPrivacyFailure(t *testing.T) {
	if len(os.Args) > 1 && os.Args[len(os.Args)-1] == "privacyfailure" {
		os.Exit(entryWithPrivacy(func() error { return errors.New("synthetic refusal") }))
	}
	command := exec.Command(os.Args[0], "-test.run=^TestCredentialPrivacyFailure$", "privacyfailure")
	out, err := command.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 70 || string(out) != "pql: credential process privacy: synthetic refusal\n" {
		t.Fatalf("privacy failure: %q %v", out, err)
	}
}
