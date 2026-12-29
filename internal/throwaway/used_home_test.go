package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// QH25/QE20: substituting either the home or a workspace-relative ancestor
// must not make inspection or cleanup touch the target's bytes or metadata.
func TestUsedHomeReplacement(t *testing.T) {
	for _, kind := range []string{"home-link", "parent-link", "workspace-link", "workspace-directory", "missing", "file"} {
		t.Run(kind, func(t *testing.T) {
			w, err := Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			home, err := w.LiveHome("")
			if err != nil {
				t.Fatal(err)
			}
			victim := t.TempDir()
			if err := os.Mkdir(filepath.Join(victim, "home"), 0750); err != nil {
				t.Fatal(err)
			}
			for _, dir := range []string{victim, filepath.Join(victim, "home")} {
				if err := os.WriteFile(filepath.Join(dir, "kept"), []byte("synthetic-secret"), 0751); err != nil {
					t.Fatal(err)
				}
				stamp := time.Unix(100000, 0)
				if err := os.Chtimes(filepath.Join(dir, "kept"), stamp, stamp); err != nil {
					t.Fatal(err)
				}
			}
			before := victimFacts(t, victim)
			replaced := home
			switch kind {
			case "parent-link":
				replaced = filepath.Dir(home)
			case "workspace-link", "workspace-directory":
				replaced = w.Path()
			}
			moved := replaced + "-original"
			if err := os.Rename(replaced, moved); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "missing":
			case "file":
				if err := os.WriteFile(replaced, []byte("file"), 0600); err != nil {
					t.Fatal(err)
				}
			case "workspace-directory":
				if err := os.Mkdir(replaced, 0700); err != nil {
					t.Fatal(err)
				}
			default:
				if err := os.Symlink(victim, replaced); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "workspace-directory" {
				root, e := w.OpenHome(w.Path())
				if root != nil {
					if e := root.Close(); e != nil {
						t.Error(e)
					}
				}
				if e == nil {
					t.Fatal("opened a different workspace inode")
				}
			}
			snap, err := SnapshotHome(home, w)
			if err != nil || !snap.Unreadable || snap.Incomplete || len(snap.Entries) != 0 {
				t.Fatalf("snapshot: %+v %v", snap, err)
			}
			scan, err := ScanHome(home, "", []ScanForm{{"plain", "synthetic-secret"}}, nil, nil, false, w)
			if err != nil || !scan.Unreadable || len(scan.Leaks) != 0 {
				t.Fatalf("offline scan: %+v %v", scan, err)
			}
			// Live and replay both use this scan and SnapshotHome.
			live, err := ScanLiveHome(home, LiveScanOptions{Visit: func(string, []byte, uint32) { t.Error("read substituted home") }}, w)
			if err != nil || !live.Unreadable {
				t.Fatalf("live/replay scan: %+v %v", live, err)
			}
			if _, err := w.ResolveHome(home); err == nil {
				t.Error("resolved substituted home")
			}
			if _, err := InspectHomeFile(home, "kept", w); err == nil {
				t.Error("metadata read substituted home")
			}
			for name, run := range map[string]func() error{
				"append":   func() error { return AppendStoreControl(home, "kept", w) },
				"write":    func() error { return WriteHomeFiles(home, []NamedFile{{Name: "new", Data: []byte("new")}}, w) },
				"backdate": func() error { _, e := BackdatePlanted(home, "kept", w); return e },
				"plant":    func() error { _, e := PlantGivenCanary(home, "kept", "synthetic-secret", "replacement", w); return e },
			} {
				if err := run(); err == nil {
					t.Errorf("%s accepted substituted home", name)
				}
			}
			if err := w.Remove(); err != nil && kind != "workspace-directory" && kind != "workspace-link" {
				t.Fatal(err)
			}
			if kind == "workspace-directory" || kind == "workspace-link" {
				if err := w.Remove(); !errors.Is(err, errHomeUnreadable) {
					t.Fatalf("replacement identity: %v", err)
				}
			}
			after := victimFacts(t, victim)
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("victim metadata changed:\nbefore %+v\nafter %+v", before, after)
			}
			// Reading bytes comes after comparing access times.
			for _, dir := range []string{victim, filepath.Join(victim, "home")} {
				data, err := os.ReadFile(filepath.Join(dir, "kept"))
				if err != nil || string(data) != "synthetic-secret" {
					t.Fatalf("victim bytes: %q %v", data, err)
				}
			}
		})
	}
}

type victimFact struct {
	Mode     os.FileMode
	Modified time.Time
	Facts    FileFacts
	Metadata LiveMetadata
}

func victimFacts(t *testing.T, dir string) map[string]victimFact {
	t.Helper()
	out := map[string]victimFact{}
	for _, name := range []string{".", "home", "kept", "home/kept"} {
		name = filepath.Join(dir, name)
		info, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		facts, err := InspectFile(name)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = victimFact{info.Mode(), info.ModTime(), facts, liveMetadata(info)}
	}
	return out
}
