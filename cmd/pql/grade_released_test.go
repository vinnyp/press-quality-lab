//go:build !scripted

package main

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"path/filepath"
	"testing"
)

func TestReleasedTestFlags(t *testing.T) {
	// Released commands expose no confinement or scripted entry flags.
	stubCollection(t)
	// Unknown flags are usage errors before the pipeline.
	for _, command := range []string{"grade", "anchor"} {
		for i, tail := range [][]string{
			{"--verifier", "scripted"},
			{"--verifier", "real"},
			{"--named-list", "list"},
			{"--host", "host"},
			{"--host="},
			{"--behaviour", "recording"},
			{"--behaviour="},
		} {
			t.Run(fmt.Sprintf("%s_Row%d", command, i), func(t *testing.T) {
				checkCLI(t, append([]string{command, "subject"}, tail...), 64, "")
			})
		}
		for _, flag := range []string{"verifier", "host", "behaviour", "named-list"} {
			if newCollectionCommand(command).Flags().Lookup(flag) != nil {
				t.Fatalf("released flag %s is registered", flag)
			}
		}
		checkCLI(t, []string{command, "subject", "--verifier", "unknown"}, 64, "")
		checkCLI(t, []string{command, "subject", "--approve-unconfined"}, 70, "pql: rejected: QE16: injected pipeline fault\n")
	}
}

func TestReleasedOfflineDependencies(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, mode := range []string{"", "offline"} {
		var diagnostic bytes.Buffer
		d := collectionDependencies(commandOptions{Mode: mode, Diagnostic: &diagnostic})
		if d.OfflineApproval == nil || d.Standing != nil || d.WithdrawalNote != nil {
			t.Fatal("offline approval or named-list wiring")
		}
		var refusal *grade.Error
		if err := d.OfflineApproval(grade.Planned{}); !errors.As(err, &refusal) || refusal.Rule != "QE26" || refusal.Code != 2 {
			t.Fatalf("approval: %v", err)
		}
		d = collectionDependencies(commandOptions{Mode: mode, ApproveUnconfined: true, Diagnostic: &diagnostic})
		if err := d.OfflineApproval(grade.Planned{}); err != nil {
			t.Fatal(err)
		}
		w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
		if err != nil {
			t.Fatal(err)
		}
		source, closeSource, err := d.Source(grade.Planned{}, w)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := source.(*offlineSource); !ok {
			t.Fatalf("released offline source: %T", source)
		}
		if err := closeSource(); err != nil {
			t.Fatal(err)
		}
		if err := w.Remove(); err != nil {
			t.Fatal(err)
		}
	}
}
