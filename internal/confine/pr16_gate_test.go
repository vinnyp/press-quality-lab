package confine_test

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func gateSubject(t *testing.T) (string, string) {
	t.Helper()
	const kit = "../../" + kitpath.Collection10
	root := t.TempDir()
	for _, dir := range []string{"seed", "computations"} {
		if err := os.CopyFS(filepath.Join(root, dir), os.DirFS(filepath.Join(kit, "subjects/known-good", dir))); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(kit, "cases/case-069/subject.json"))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "subject.json")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "started")
	source := "#!/bin/sh\nprintf sentinel > '" + strings.ReplaceAll(marker, "'", "'\\''") + "'\n"
	if err := os.WriteFile(filepath.Join(root, "bin/subject"), []byte(source), 0700); err != nil {
		t.Fatal(err)
	}
	return file, marker
}

func TestPR16Gate(t *testing.T) {
	// QH2, QO1: host gate before building, and every required check reaches level 1.
	for _, row := range []struct {
		name, system, version string
		nilBuilder, accepted  bool
	}{
		{"Unnamed274", "darwin", "27.4", false, true},
		{"Named272", "darwin", "27.2", false, true},
		{"Named2701", "darwin", "27.0.1", false, true},
		{"AcceptedUnnamed271", "darwin", "27.1", false, true},
		{"AcceptedUnnamed2720", "darwin", "27.20", false, true},
		{"AcceptedUnnamed2721", "darwin", "27.2.1", false, true},
		{"AcceptedUnnamed270", "darwin", "27.0", false, true},
		{"Linux", "linux", "27.2", false, false},
		{"NilBuilder", "darwin", "27.2", true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			file, marker := gateSubject(t)
			// QH2's positive sentinel control proves that the subject could execute.
			binary := filepath.Join(filepath.Dir(file), "bin/subject")
			process, err := os.StartProcess(binary, []string{binary}, &os.ProcAttr{Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}})
			if err != nil {
				t.Fatal(err)
			}
			status, err := process.Wait()
			if err != nil || !status.Success() {
				t.Fatalf("sentinel control %v %v", status, err)
			}
			data, err := os.ReadFile(marker)
			if err != nil || string(data) != "sentinel" {
				t.Fatalf("sentinel %q %v", data, err)
			}
			if err := os.Remove(marker); err != nil {
				t.Fatal(err)
			}
			kind := "other"
			if row.system == "darwin" {
				kind = "macos"
			}
			host := grade.HostFromSystem(strictjson.Object{"kind": kind, "os_version": row.version, "os_build": "synthetic", "arch": "arm64", "binary_commit": "unknown"})
			called, hostReads := 0, 0
			built := errors.New("fake builder reached")
			var builder grade.Builder = func(p grade.Planned, h grade.Host, w *throwaway.Workspace, launcher string) (observe.Source, error) {
				called++
				if p.Binary.Path == "" || p.Binary.Digest == "" || p.SeedDirectory == "" || h != host || w == nil || launcher == "" {
					t.Fatal("builder lost planned inputs")
				}
				return nil, built
			}
			if row.nilBuilder {
				builder = nil
			}
			var saved store.Record
			d := grade.Dependencies{ReadStoreRoot: func() (string, error) { return t.TempDir() + "/absent", nil }, IDs: func() (int, int) { return 1000, 1000 }, Host: func() (grade.Host, error) { hostReads++; return host, nil }, Write: func(r store.Record) error { saved = r; return nil }}
			d.Source = func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
				s, err := confine.NewSource(p, p.Host, w, p.Launcher, builder)
				if err == nil {
					c, e := s.Controls()
					if e != nil {
						t.Fatal(e)
					}
					if c.ConfinementApplied {
						t.Fatalf("gate controls %+v", c)
					}
					_, e = s.Observe(nil, observe.Spec{})
					var fault *grade.Error
					if !errors.As(e, &fault) || fault.Code != 70 || fault.Rule != "QO1" || fault.Cause != "real source must never observe without verified confinement" {
						t.Fatalf("observe refusal %v", e)
					}
					before, ok := s.(interface{ BeforeHome() error })
					if !ok {
						t.Fatal("source lacks BeforeHome")
					}
					if e = before.BeforeHome(); !errors.As(e, &fault) || fault.Rule != "QO1" || fault.Cause != "real source must never observe without verified confinement" {
						t.Fatalf("home refusal %v", e)
					}
				}
				return s, func() error { return nil }, err
			}
			code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance"}}, d, io.Discard)
			if hostReads != 1 {
				t.Fatalf("host reads %d", hostReads)
			}
			if row.accepted {
				if called != 1 || code != 70 || err == nil || !strings.Contains(err.Error(), built.Error()) {
					t.Fatalf("builder calls %d code %d err %v", called, code, err)
				}
			} else {
				if called != 0 || code != 4 || err != nil {
					t.Fatalf("refused grade calls %d code %d err %v", called, code, err)
				}
				doc, ok := saved.JudgeInput.(strictjson.Object)
				if !ok {
					t.Fatal("missing input")
				}
				required, ok := doc["required"].(strictjson.Array)
				if !ok || len(required) == 0 {
					t.Fatal("no required checks")
				}
				evidence, ok := doc["evidence"].(strictjson.Array)
				if !ok || len(evidence) != len(required) {
					t.Fatalf("evidence count %d required %d", len(evidence), len(required))
				}
				for _, v := range evidence {
					e, ok := v.(strictjson.Object)
					if !ok || e["outcome"] != "not_observed" || e["reason"] != "network_unverifiable" {
						t.Fatalf("wrong refusal %v", v)
					}
				}
				if len(saved.Host) != 3 || saved.Host["os_version"] != row.version || saved.Host["os_build"] != "synthetic" || saved.Host["arch"] != "arm64" {
					t.Fatalf("record host %v", saved.Host)
				}
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("grade executed sentinel: %v", err)
			}
		})
	}
}
