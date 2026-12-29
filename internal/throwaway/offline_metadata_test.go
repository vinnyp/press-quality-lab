package throwaway

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestOfflineMetadataPlaces(t *testing.T) {
	home := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(home, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(home, "config/deep"), 0700); err != nil {
		t.Fatal(err)
	}
	write("store", "one")
	write("store-wal", "one")
	write("store-journal", "one")
	read := func() LiveMetadataSet {
		t.Helper()
		m, err := OfflineHomeMetadata(home, "store", []string{"config", "absent", "missing/leaf", "store/leaf"})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	before := read()
	for _, name := range []string{"absent", "missing/leaf", "store/leaf"} {
		if !before[name].Absent {
			t.Fatalf("%s: %+v", name, before[name])
		}
	}
	write("config/deep/new", "new")
	after := read()
	if _, ok := after["config/deep/new"]; !ok {
		t.Fatal("deep addition not recorded")
	}
	if reflect.DeepEqual(before, after) {
		t.Fatal("addition invisible")
	}
	for _, name := range []string{"absent", "missing/leaf", "store/leaf"} {
		if before[name] != after[name] {
			t.Fatalf("absent path changed: %s", name)
		}
	}
	for _, name := range []string{"store", "store-wal", "store-journal"} {
		if !before[name].Modified.IsZero() && !before[name].Changed.IsZero() && before[name].Inode != 0 && before[name].Size == 3 {
			continue
		}
		t.Fatalf("missing metadata %s: %+v", name, before[name])
	}
}

func TestOfflineMetadataLinks(t *testing.T) {
	home, target := t.TempDir(), t.TempDir()
	targetFile := filepath.Join(target, "value")
	if err := os.WriteFile(targetFile, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(home, "parent")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetFile, filepath.Join(home, "leaf")); err != nil {
		t.Fatal(err)
	}
	read := func() LiveMetadataSet {
		t.Helper()
		m, err := OfflineHomeMetadata(home, "", []string{"parent/value", "leaf"})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	before := read()
	if before["leaf"].Type != os.ModeSymlink || before["parent/value"].Size != 3 {
		t.Fatalf("links: %+v", before)
	}
	if err := os.WriteFile(targetFile, []byte("longer"), 0600); err != nil {
		t.Fatal(err)
	}
	after := read()
	if before["leaf"] != after["leaf"] {
		t.Fatal("followed leaf link")
	}
	if before["parent/value"] == after["parent/value"] {
		t.Fatal("did not follow parent link")
	}
	if err := os.Remove(filepath.Join(home, "leaf")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("different", filepath.Join(home, "leaf")); err != nil {
		t.Fatal(err)
	}
	if read()["leaf"] == after["leaf"] {
		t.Fatal("link replacement invisible")
	}
}

func TestOfflineMetadataBounds(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.Mkdir(filepath.Join(home, name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, name, "child"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []struct {
		name       string
		entries    int
		expire     bool
		unreadable bool
	}{
		{"at entry limit", 2, false, false}, {"over entry limit", 1, false, true}, {"time limit", 2, true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			calls := 0
			now := func() time.Time {
				calls++
				if row.expire {
					return time.Unix(int64(calls)*31, 0)
				}
				return time.Unix(0, 0)
			}
			m, err := realHomeMetadata(home, "", []string{"a", "b"}, true, metadataHooks{now: now, entries: row.entries})
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"a", "b"} {
				if m[name].Unreadable != row.unreadable {
					t.Fatalf("%s: %+v", name, m)
				}
			}
		})
	}
}

func TestOfflineMetadataUnreadableDirectory(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "closed")
	if err := os.Mkdir(dir, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Error(err)
		}
	})
	if os.Geteuid() == 0 {
		t.Skip("root can list mode-000 directories")
	}
	m, err := OfflineHomeMetadata(home, "", []string{"closed"})
	if err != nil {
		t.Fatal(err)
	}
	if !m["closed"].Unreadable {
		t.Fatalf("unreadable directory: %+v", m)
	}
}

// A platform-independent fault wrapper models an actor restoring change time,
// which ordinary Chtimes cannot set. The real filesystem supplies every other
// field, and the file's contents really do change, at the same size and mtime.
func TestOfflineMetadataRestoredTimesCannotSeeContentChange(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "store")
	if err := os.WriteFile(path, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := OfflineHomeMetadata(home, "store", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("after!"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, before["store"].Modified, before["store"].Modified); err != nil {
		t.Fatal(err)
	}
	hooks := metadataHooks{now: time.Now, entries: MaxWalkEntries, metadata: func(info os.FileInfo) LiveMetadata {
		m := liveMetadata(info)
		m.Changed = before["store"].Changed
		return m
	}}
	after, err := realHomeMetadata(home, "store", nil, true, hooks)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("claimed to see a content change with restored metadata: before %+v after %+v", before, after)
	}
	contents, err := os.ReadFile(path)
	if err != nil || string(contents) != "after!" {
		t.Fatal("content mutation did not apply")
	}
}

func TestOfflineMetadataParentNeedsOnlySearchPermission(t *testing.T) {
	home := t.TempDir()
	parent := filepath.Join(home, "parent")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "value"), []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(parent, 0700); err != nil {
			t.Error(err)
		}
	})
	got, err := OfflineHomeMetadata(home, "", []string{"parent/value"})
	if err != nil || got["parent/value"].Unreadable || got["parent/value"].Absent || got["parent/value"].Size != 3 {
		t.Fatalf("readable metadata: %v %v", got, err)
	}
}
