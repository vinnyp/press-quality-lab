package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestDeleteTranscriptsCommand(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, err := store.ApplicationSupportRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	subject := filepath.Join(t.TempDir(), "subject.json")
	if err := os.WriteFile(subject, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	invoke := func(args ...string) (int, string, string) {
		var out, diagnostic bytes.Buffer
		code := run(append([]string{"steering", "delete-transcripts"}, args...), strings.NewReader(""), &out, &diagnostic)
		return code, out.String(), diagnostic.String()
	}
	for _, path := range []string{subject, filepath.Join(t.TempDir(), "deleted.json")} {
		code, out, diagnostic := invoke(path, "--json")
		if code != 0 || out != "{\"dry_run\":false,\"transcripts\":[]}\n" || diagnostic != "" {
			t.Fatalf("empty deletion: code=%d out=%q diagnostic=%q", code, out, diagnostic)
		}
	}
	for _, args := range [][]string{nil, {subject, subject}, {""}, {"bad\x00path"}, {subject, "--before", ""}, {subject, "--before", "yesterday"}} {
		code, out, diagnostic := invoke(append(args, "--json")...)
		if code != 64 || out != "" || strings.Contains(diagnostic, "report_version") {
			t.Fatalf("usage: code=%d out=%q diagnostic=%q", code, out, diagnostic)
		}
	}
	engine, err := store.New(root)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := engine.LockSubject(subject)
	if err != nil {
		t.Fatal(err)
	}
	code, out, diagnostic := invoke(subject, "--json")
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if code != 70 || out != "" || !strings.Contains(diagnostic, "subject_locked") || strings.Contains(diagnostic, "report_version") {
		t.Fatalf("lock: code=%d out=%q diagnostic=%q", code, out, diagnostic)
	}
	resolved, err := filepath.EvalSymlinks(subject)
	if err != nil {
		t.Fatal(err)
	}
	live, err := engine.LiveTrials(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []uint64{1, 2} {
		if err := live.WriteLaunch(resolved, store.LaunchRecord{Launch: n, Status: "launched", SubjectFile: resolved}); err != nil {
			t.Fatal(err)
		}
		if _, err := live.WriteTranscript(resolved, n, []store.TranscriptLine{{Channel: "stdout", Value: json.RawMessage(`null`)}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := live.WriteObservation(resolved, store.ObservationRecord{Launch: 1, Ended: "2026-12-14T12:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias.json")
	if err := os.Symlink(subject, alias); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("{\"channel\":\"stdout\",\"seq\":0,\"value\":null}\n")))
	code, out, diagnostic = invoke(alias, "--dry-run", "--json")
	want := fmt.Sprintf("{\"dry_run\":true,\"transcripts\":[{\"launch\":1,\"sha256\":%q}]}\n", digest)
	if code != 0 || out != want || diagnostic != "" {
		t.Fatalf("dry JSON list: code=%d out=%q want=%q diagnostic=%q", code, out, want, diagnostic)
	}
	if _, err := live.ReadTranscript(resolved, 1); err != nil {
		t.Fatal(err)
	}
	code, out, diagnostic = invoke(alias, "--before", "2026-12-14T12:00:00.000000000000Z", "--dry-run", "--json")
	if code != 0 || out != "{\"dry_run\":true,\"transcripts\":[]}\n" || diagnostic != "" {
		t.Fatalf("zero fractional boundary: code=%d out=%q diagnostic=%q", code, out, diagnostic)
	}
	if err := os.Remove(subject); err != nil {
		t.Fatal(err)
	}
	code, out, diagnostic = invoke(resolved, "--before", "2026-12-14T07:00:00.000000000001-05:00", "--json")
	if code != 0 || out != strings.Replace(want, "true", "false", 1) || diagnostic != "" {
		t.Fatalf("delete JSON list: code=%d out=%q diagnostic=%q", code, out, diagnostic)
	}
	if _, err := live.ReadTranscript(resolved, 1); !os.IsNotExist(err) {
		t.Fatalf("transcript survived: %v", err)
	}
	if _, err := live.ReadTranscript(resolved, 2); err != nil {
		t.Fatal("uncommitted transcript changed", err)
	}
	if _, err := live.ReadObservation(resolved, 2); !os.IsNotExist(err) {
		t.Fatalf("command ran recovery: %v", err)
	}
	pendingLaunch, err := live.ReadLaunch(resolved, 2)
	if err != nil || pendingLaunch.Status != "launched" {
		t.Fatalf("command changed pending launch: %+v %v", pendingLaunch, err)
	}
	badSubject := filepath.Join(t.TempDir(), "unreadable.json")
	badDirectory := filepath.Join(root, "steering", fmt.Sprintf("%x", sha256.Sum256([]byte(badSubject))))
	if err := os.WriteFile(badDirectory, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	code, out, diagnostic = invoke(badSubject, "--json")
	if code != 70 || out != "" || diagnostic == "" || strings.Contains(diagnostic, "report_version") {
		t.Fatalf("unreadable store: code=%d out=%q diagnostic=%q", code, out, diagnostic)
	}
	trials := filepath.Join(t.TempDir(), "trials")
	code, out, diagnostic = invoke(subject, "--trial-store", trials, "--dry-run", "--json")
	if scriptedSteeringFlags() {
		if code != 0 || out != "{\"dry_run\":true,\"transcripts\":[]}\n" || diagnostic != "" {
			t.Fatalf("scripted: code=%d out=%q diagnostic=%q", code, out, diagnostic)
		}
		code, out, diagnostic = invoke(subject, "--trial-store", filepath.Join(root, "steering", "child"), "--json")
	}
	if code != 2 || out != "" || !strings.Contains(diagnostic, "QL58") || strings.Contains(diagnostic, "report_version") {
		t.Fatalf("store refusal: code=%d out=%q diagnostic=%q", code, out, diagnostic)
	}
	if _, err := os.Stat(filepath.Join(root, "steering", "child")); !os.IsNotExist(err) {
		t.Fatalf("refused store created: %v", err)
	}
}

func TestDeleteTranscriptSeams(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, err := store.ApplicationSupportRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, seam string
		code       int
	}{
		{"clock", "clock=2026-12-13T00:00:00Z", 0},
		{"other", "live-agent=none", 2},
	} {
		t.Run(row.name, func(t *testing.T) {
			want := row.code
			if !scriptedSteeringFlags() {
				want = 2
			}
			var out, diagnostic bytes.Buffer
			code := run([]string{"steering", "delete-transcripts", filepath.Join(t.TempDir(), "subject.json"), "--json", "--seam", row.seam}, strings.NewReader(""), &out, &diagnostic)
			if code != want {
				t.Fatalf("seam %s: exit=%d want=%d output=%s diagnostic=%s", row.seam, code, want, out.String(), diagnostic.String())
			}
			if want == 2 && out.Len() != 0 {
				t.Fatalf("refused seam wrote stdout: %s", out.String())
			}
			if want == 0 && out.String() != `{"dry_run":false,"transcripts":[]}`+"\n" {
				t.Fatalf("clock deletion list = %s", out.String())
			}
		})
	}
}
