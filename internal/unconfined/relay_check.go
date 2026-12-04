package unconfined

import (
	"debug/buildinfo"
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// RelayRefusal is a preflight or binding refusal, rather than a mid-grade fault.
type RelayRefusal struct {
	Cause string
	Err   error
}

func (e *RelayRefusal) Error() string { return e.Cause + ": " + e.Err.Error() }
func (e *RelayRefusal) Unwrap() error { return e.Err }

// CheckedRelay can only be constructed by the pre-approval copy/build check.
// Digest is the digest the stated plan must carry before consuming its nonce.
type CheckedRelay struct {
	copy      throwaway.LiveCopy
	workspace *throwaway.Workspace
}

func (r *CheckedRelay) Changed() (bool, error) { return r.copy.Changed() }

func (r *CheckedRelay) Digest() [32]byte { return r.copy.Sum }

// CheckRelay finds only the companion beside the resolved engine executable.
func CheckRelay(w *throwaway.Workspace) (*CheckedRelay, error) {
	path, err := os.Executable()
	if err != nil {
		return nil, &RelayRefusal{"relay_unusable", err}
	}
	own, ok := debug.ReadBuildInfo()
	if !ok {
		return nil, &RelayRefusal{"relay_unusable", fmt.Errorf("engine build information missing")}
	}
	return checkRelay(w, path, own)
}
func checkRelay(w *throwaway.Workspace, engine string, own *debug.BuildInfo) (*CheckedRelay, error) {
	fail := func(err error) (*CheckedRelay, error) { return nil, &RelayRefusal{"relay_unusable", err} }
	copy, err := w.StageRelay(engine)
	if err != nil {
		return fail(err)
	}
	other, err := buildinfo.ReadFile(copy.Path)
	if err != nil {
		return fail(err)
	}
	if err := sameRelayBuild(own, other); err != nil {
		return fail(err)
	}
	return &CheckedRelay{copy: copy, workspace: w}, nil
}
func sameRelayBuild(a, b *debug.BuildInfo) error {
	if a == nil || b == nil || a.Main.Path != b.Main.Path || a.Main.Version != b.Main.Version {
		return fmt.Errorf("relay module mismatch")
	}
	settings := func(i *debug.BuildInfo) map[string]string {
		m := map[string]string{}
		for _, s := range i.Settings {
			m[s.Key] = s.Value
		}
		return m
	}
	x, y := settings(a), settings(b)
	for _, k := range []string{"vcs.revision", "vcs.modified", "-tags", "CGO_ENABLED", "GOOS", "GOARCH"} {
		av, ap := x[k]
		bv, bp := y[k]
		if ap != bp || av != bv || (k == "vcs.revision" || k == "vcs.modified") && !ap {
			return fmt.Errorf("relay build setting mismatch: %s", k)
		}
	}
	scripted := false
	for _, tag := range strings.Split(x["-tags"], ",") {
		if tag == "scripted" {
			scripted = true
		}
	}
	if !scripted && x["vcs.modified"] != "false" {
		return fmt.Errorf("release build is modified")
	}
	return nil
}
