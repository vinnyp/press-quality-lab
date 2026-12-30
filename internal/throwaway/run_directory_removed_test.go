package throwaway

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestGroupPublicationFailureKeepsMemoryAndRetries(t *testing.T) {
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	w, err := Create(parent)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	if err := w.RecordGroup(Process{42, "group"}); err == nil || err.Error() != "process identity required" {
		t.Fatalf("unpublished workspace error: %v", err)
	}
	if len(w.groups) != 0 {
		t.Fatal(w.groups)
	}
	if err := w.Publish(Process{41, "owner"}); err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(w.Path(), ".process-pending")
	if err := os.WriteFile(pending, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := w.RecordGroup(Process{42, "group"}); err != nil {
		t.Fatal(err)
	}
	if len(w.groups) != 1 || w.groups[0].PID != 42 {
		t.Fatal(w.groups)
	}
	var ended []int
	// Use the same in-memory list consumed by EndGroups, with deterministic process identities.
	if err := endRecorded(w.groups, func(int) (string, error) { return "group", nil }, SweepOptions{Report: &bytes.Buffer{}, End: func(pid int) error { ended = append(ended, pid); return nil }}); err != nil {
		t.Fatal(err)
	}
	if len(ended) != 1 || ended[0] != 42 {
		t.Fatal(ended)
	}
	if err := w.ForgetGroup(42); err != nil {
		t.Fatal(err)
	}
	if len(w.groups) != 0 {
		t.Fatal(w.groups)
	}
	if err := os.Remove(pending); err != nil {
		t.Fatal(err)
	}
	if err := w.RecordGroup(Process{43, "next"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(w.Path(), "process.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"groups":[{"pid":43,"start_time":"next"}],"pid":41,"start_time":"owner"}`+"\n" {
		t.Fatalf("retry publication %s", data)
	}
}

func TestMissingChildAndReplacedChildCleanup(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(map[bool]string{false: "Missing", true: "Replaced"}[replace], func(t *testing.T) {
			w, err := Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := w.Remove(); err != nil {
					t.Error(err)
				}
			})
			child, err := w.ClaudeTrial("trial", []byte("{}"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(child.Path()); err != nil {
				t.Fatal(err)
			}
			if replace {
				if err := os.Mkdir(child.Path(), 0500); err != nil {
					t.Fatal(err)
				}
			}
			err = child.Remove()
			if replace {
				if !errors.Is(err, errHomeUnreadable) {
					t.Fatalf("replacement: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestClaudeTrialWithoutIdentityRefuses(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	trial, err := w.ClaudeTrial("trial", []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	withoutIdentity := *trial
	withoutIdentity.workspace = nil
	if err := withoutIdentity.Remove(); err == nil || err.Error() != "trial workspace identity required" {
		t.Fatalf("identity refusal: %v", err)
	}
	if _, err := os.Stat(trial.Path()); err != nil {
		t.Fatal(err)
	}
	if err := trial.Remove(); err != nil {
		t.Fatal("healthy trial cleanup", err)
	}
	if _, err := os.Lstat(trial.Path()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("healthy trial remains: %v", err)
	}
}

func TestExpectedEntryOpenFailurePreservesReplacement(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(map[bool]string{false: "Control", true: "Replacement"}[replace], func(t *testing.T) {
			parent := t.TempDir()
			path := filepath.Join(parent, "run")
			if err := os.Mkdir(path, 0700); err != nil {
				t.Fatal(err)
			}
			expected, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if replace {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("replacement"), 0500); err != nil {
					t.Fatal(err)
				}
			}
			root, err := os.OpenRoot(parent)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := root.Close(); err != nil {
					t.Error(err)
				}
			}()
			err = removeEntry(root, "run", &budget{remaining: 100, deadline: time.Now().Add(time.Second), now: time.Now}, expected)
			if !replace {
				if err != nil {
					t.Fatal("healthy entry cleanup", err)
				}
				if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("healthy entry remains: %v", err)
				}
				return
			}
			if !errors.Is(err, syscall.ENOTDIR) {
				t.Fatalf("replacement open error: %v", err)
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "replacement" {
				t.Fatalf("replacement changed: %q %v", data, err)
			}
		})
	}
}

func TestRecordingCleanupRemovesHostilePublication(t *testing.T) {
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	w, err := Create(parent)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Publish(Process{41, "owner"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Path(), "started-sets.json"), []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	publication := filepath.Join(w.Path(), "process.json")
	if err := os.Remove(publication); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(publication, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(publication, "payload"), []byte("subject"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := w.Remove(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(w.Path())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "started-sets.json" {
		t.Fatalf("cleanup retained %v", entries)
	}
	data, err := os.ReadFile(filepath.Join(w.Path(), "started-sets.json"))
	if err != nil || string(data) != "[]" {
		t.Fatalf("durable registry %q: %v", data, err)
	}
}

func TestPublicationBeforeFirstStart(t *testing.T) {
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	w, err := Create(parent)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	if err := w.Publish(Process{41, "owner"}); err != nil {
		t.Fatal(err)
	}
	if err := w.PrepareStart(); err != nil {
		t.Fatal("healthy first start", err)
	}
	pending := filepath.Join(w.Path(), ".process-pending")
	if err := os.WriteFile(pending, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := w.PrepareStart(); !errors.Is(err, os.ErrExist) {
		t.Fatalf("first-start publication refusal: %v", err)
	}
	if err := os.Remove(pending); err != nil {
		t.Fatal(err)
	}
	if err := w.RecordGroup(Process{42, "group"}); err != nil {
		t.Fatal(err)
	}
	if err := w.ForgetGroup(42); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pending, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := w.PrepareStart(); err != nil {
		t.Fatal("later start required disk publication", err)
	}
	if err := w.RecordGroup(Process{43, "next"}); err != nil {
		t.Fatal(err)
	}
	if len(w.groups) != 1 || w.groups[0].PID != 43 {
		t.Fatal(w.groups)
	}
}
