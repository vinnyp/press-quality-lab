package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLiveArtifactsSweep(t *testing.T) {
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	w, err := Create(parent)
	if err != nil {
		t.Fatal(err)
	}
	// A dead owner: no process is launched, looked up as alive, or signalled.
	if err := w.Publish(Process{PID: 99999999, StartTime: "gone"}); err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "synthetic")
	if err := os.WriteFile(source, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	staged, err := w.StageLive(source, false, filepath.Dir(source))
	if err != nil {
		t.Fatal(err)
	}
	partial, err := w.PartialLiveFile()
	if err != nil {
		t.Fatal(err)
	}
	partialName := partial.Name()
	if err := partial.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Sweep(parent, func(int) (string, error) { return "", os.ErrNotExist }); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{home, staged.Path, partialName, w.Path()} {
		if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("artifact remains: %s %v", p, err)
		}
	}
}
func TestLiveMetadataUnreadable(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "config")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	clean, err := RealHomeMetadata(home, "data", []string{"config"})
	if err != nil || clean["config"].Unreadable {
		t.Fatalf("positive control %v %v", clean, err)
	}
	if err := os.Chmod(dir, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Error(err)
		}
	})
	got, err := RealHomeMetadata(home, "data", []string{"config"})
	if err != nil || !got["config"].Unreadable {
		t.Fatalf("unreadable passed %v %v", got, err)
	}
}

func TestLiveMetadataValues(t *testing.T) {
	home := t.TempDir()
	name := filepath.Join(home, "data")
	if err := os.WriteFile(name, []byte("synthetic"), 0000); err != nil {
		t.Fatal(err)
	}
	got, err := RealHomeMetadata(home, "data", nil)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"data-wal", "data-journal"} {
		if !got[n].Absent || got[n].Unreadable {
			t.Fatalf("absence %+v", got[n])
		}
	}
	if got["data"].Absent || got["data"].Unreadable || got["data"].Size != 9 || !got["data"].Modified.Equal(info.ModTime()) || got["data"].Inode == 0 || got["data"].Changed.IsZero() {
		t.Fatalf("metadata %+v", got["data"])
	}
	// Ensure a filesystem clock tick before the metadata-only mode change.
	time.Sleep(10 * time.Millisecond)
	if err := os.Chmod(name, 0600); err != nil {
		t.Fatal(err)
	}
	next, err := RealHomeMetadata(home, "data", nil)
	if err != nil {
		t.Fatal(err)
	}
	if next["data"].Changed == got["data"].Changed {
		t.Fatal("ctime not read")
	}
	if err := os.Mkdir(filepath.Join(home, "config"), 0700); err != nil {
		t.Fatal(err)
	}
	dirs, err := RealHomeMetadata(home, "data", []string{"config"})
	if err != nil || dirs["config"].Type != os.ModeDir {
		t.Fatalf("type not read: %v %v", dirs, err)
	}
}

func TestStageLiveResolvedSource(t *testing.T) {
	parent := t.TempDir()
	w, err := BeginAt(filepath.Join(parent, "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	}()
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	want := []byte("synthetic source")
	if err := os.WriteFile(target, want, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	c, err := w.StageLive(link, false, dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(c.Path)
	if err != nil || string(got) != string(want) {
		t.Fatalf("resolved %q %v", got, err)
	}
	if _, err := w.StageLive(link, false, ""); err == nil || err.Error() != "declared directory required" {
		t.Fatalf("missing declared directory: %v", err)
	}
	outside := t.TempDir()
	if _, err := w.StageLive(link, false, outside); err == nil || err.Error() != "staging source outside declared directory" {
		t.Fatalf("escape %v", err)
	}
	if _, err := w.StageLive(dir, false, dir); err == nil {
		t.Fatal("directory staged")
	}
}

func TestLiveHomeDirectories(t *testing.T) {
	w, err := BeginAt(filepath.Join(t.TempDir(), "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	}()
	seed := t.TempDir()
	for _, input := range []string{"", seed} {
		home, err := w.LiveHome(input)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{".", "..", ".config", ".local", ".local/share", ".cache", ".local/state", ".pql-tmp"} {
			info, err := os.Stat(filepath.Join(home, name))
			if err != nil {
				t.Fatal(err)
			}
			if !info.IsDir() || info.Mode().Perm() != 0700 {
				t.Fatalf("%s: %v", name, info.Mode())
			}
		}
		entries, err := os.ReadDir(filepath.Join(home, ".pql-tmp"))
		if err != nil || len(entries) != 0 {
			t.Fatalf("temporary storage %v %v", entries, err)
		}
	}
	if err := os.Mkdir(filepath.Join(seed, ".pql-tmp"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(seed, ".pql-tmp/x"), []byte("seed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.LiveHome(seed); !errors.Is(err, os.ErrExist) {
		t.Fatalf("seed temporary storage: %v", err)
	}
}
