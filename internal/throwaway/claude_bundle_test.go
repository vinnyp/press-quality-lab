package throwaway

import (
	"crypto/sha256"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func claudeFixture(t *testing.T) (string, string, *Workspace) {
	t.Helper()
	source := filepath.Join(t.TempDir(), "Native.app")
	executable := filepath.Join(source, "Contents/MacOS/claude")
	claudeWrite(t, executable, "native", 0751)
	claudeWrite(t, filepath.Join(source, "Contents/Info.plist"), "plist", 0640)
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	return source, executable, w
}
func TestClaudeBundleCopy(t *testing.T) {
	source, executable, w := claudeFixture(t)
	claudeWrite(t, filepath.Join(source, "Contents/Resources/data"), "resource", 0440)
	claudeLink(t, "../Resources/data", filepath.Join(source, "Contents/MacOS/inner"))
	locked := filepath.Join(source, "Contents/Resources")
	if err := os.Chmod(locked, 0550); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(locked, 0700); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Error(err)
		}
	})
	var recorded []string
	w.PathCreated = func(path string) { recorded = append(recorded, path) }
	c, bundle, err := w.StageClaude(executable)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(bundle) != "Native.app" || c.Path != filepath.Join(bundle, "Contents/MacOS/claude") {
		t.Fatal(c, bundle)
	}
	if len(recorded) < 2 || recorded[len(recorded)-1] != c.Path {
		t.Fatal(recorded)
	}
	data, err := os.ReadFile(c.Path)
	if err != nil || string(data) != "native" || c.Sum != sha256.Sum256([]byte("native")) {
		t.Fatal(string(data), c.Sum, err)
	}
	for _, row := range []struct {
		path string
		mode os.FileMode
	}{
		{"Contents/MacOS/claude", 0751}, {"Contents/Info.plist", 0640}, {"Contents/Resources", 0550}, {"Contents/Resources/data", 0440},
	} {
		info, err := os.Stat(filepath.Join(bundle, row.path))
		if err != nil || info.Mode().Perm() != row.mode {
			t.Fatal(row, info, err)
		}
	}
	target, err := os.Readlink(filepath.Join(bundle, "Contents/MacOS/inner"))
	if err != nil || target != "../Resources/data" {
		t.Fatal(target, err)
	}
	if err := os.Chmod(locked, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	changed, err := c.Changed()
	if err != nil || changed {
		t.Fatal(changed, err)
	}
	claudeWrite(t, c.Path, "Native", 0751)
	changed, err = c.Changed()
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	if err := w.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(w.Path()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
func TestClaudeBundleRejectsEntries(t *testing.T) {
	for _, kind := range []string{"RelativeEscape", "AbsoluteOut", "AbsoluteIn", "MissingOutside", "MissingThroughLink", "Pipe", "Socket"} {
		t.Run(kind, func(t *testing.T) {
			source, executable, w := claudeFixture(t)
			if _, _, err := w.StageClaude(executable); err != nil {
				t.Fatal("positive control", err)
			}
			entry := filepath.Join(source, "Contents/bad")
			outside := filepath.Join(t.TempDir(), "outside")
			claudeWrite(t, outside, "outside", 0600)
			reason := ""
			switch kind {
			case "RelativeEscape":
				claudeWrite(t, filepath.Join(filepath.Dir(source), "outside"), "outside", 0600)
				claudeLink(t, "../../outside", entry)
				reason = "escaping"
			case "AbsoluteOut":
				claudeLink(t, outside, entry)
				reason = "absolute"
			case "AbsoluteIn":
				claudeLink(t, executable, entry)
				reason = "absolute"
			case "MissingThroughLink":
				claudeLink(t, "..", filepath.Join(source, "Contents/up"))
				claudeLink(t, "up/../missing", entry)
				reason = "escaping"
			case "MissingOutside":
				claudeLink(t, "../../missing", entry)
				reason = "escaping"
			case "Pipe":
				if err := syscall.Mkfifo(entry, 0600); err != nil {
					t.Fatal(err)
				}
				reason = "unsupported"
			case "Socket":
				short, err := os.MkdirTemp("/tmp", "pql-sock-")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.RemoveAll(short); err != nil {
						t.Error(err)
					}
				})
				socket := filepath.Join(short, "s")
				listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
				if err != nil {
					t.Fatal(err)
				}
				listener.SetUnlinkOnClose(false)
				if err := os.Rename(socket, entry); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := listener.Close(); err != nil {
						t.Error(err)
					}
				}()
				reason = "unsupported"
			}
			_, _, err := w.StageClaude(executable)
			var rejected *ClaudeBundleEntryError
			if !errors.As(err, &rejected) || rejected.Entry != "Contents/bad" || !strings.Contains(rejected.Reason, reason) {
				t.Fatal(err)
			}
		})
	}
}
func TestClaudeStandalone(t *testing.T) {
	for _, layout := range []string{"Plain", "MissingPlist", "NoAppSuffix", "WrongContents"} {
		t.Run(layout, func(t *testing.T) {
			parent := t.TempDir()
			executable := filepath.Join(parent, "claude")
			if layout == "MissingPlist" {
				executable = filepath.Join(parent, "Native.app/Contents/MacOS/claude")
			}
			if layout == "NoAppSuffix" {
				executable = filepath.Join(parent, "Native/Contents/MacOS/claude")
				claudeWrite(t, filepath.Join(parent, "Native/Contents/Info.plist"), "plist", 0600)
			}
			if layout == "WrongContents" {
				executable = filepath.Join(parent, "Native.app/Other/MacOS/claude")
				claudeWrite(t, filepath.Join(parent, "Native.app/Other/Info.plist"), "plist", 0600)
			}
			claudeWrite(t, executable, "native", 0711)
			w, err := Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := w.Remove(); err != nil {
					t.Error(err)
				}
			}()
			c, bundle, err := w.StageClaude(executable)
			if err != nil || bundle != "" || filepath.Base(c.Path) != "claude" {
				t.Fatal(c, bundle, err)
			}
			entries, err := os.ReadDir(filepath.Dir(c.Path))
			if err != nil || len(entries) != 1 || entries[0].Name() != "claude" {
				t.Fatal(entries, err)
			}
			if c.Sum != sha256.Sum256([]byte("native")) {
				t.Fatal(c.Sum)
			}
		})
	}
}
func TestClaudeBundleFileSwap(t *testing.T) {
	source, executable, w := claudeFixture(t)
	if _, _, err := w.StageClaude(executable); err != nil {
		t.Fatal("positive control", err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	claudeWrite(t, outside, "foreign", 0600)
	swapped := false
	c, bundle, err := w.stageClaude(executable, func(relative string) {
		if relative != "Contents/MacOS/claude" {
			return
		}
		swapped = true
		if err := os.Rename(executable, executable+".old"); err != nil {
			t.Fatal(err)
		}
		claudeLink(t, outside, executable)
	})
	var rejected *ClaudeBundleEntryError
	if !swapped || !errors.As(err, &rejected) || rejected.Entry != "Contents/MacOS/claude" {
		t.Fatal(swapped, c, err)
	}
	if _, err := os.Stat(c.Path); c.Path != "" && !errors.Is(err, os.ErrNotExist) {
		t.Fatal("published raced copy", err)
	}
	if _, err := os.Lstat(filepath.Join(bundle, "Contents/MacOS/claude")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("published raced executable", err)
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "foreign" {
		t.Fatal(string(data), err)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeBundleSameFileLinkSwap(t *testing.T) {
	_, executable, w := claudeFixture(t)
	_, _, err := w.stageClaude(executable, func(relative string) {
		if relative != "Contents/MacOS/claude" {
			return
		}
		if err := os.Rename(executable, executable+".old"); err != nil {
			t.Fatal(err)
		}
		claudeLink(t, "claude.old", executable)
	})
	var rejected *ClaudeBundleEntryError
	if !errors.As(err, &rejected) || rejected.Entry != "Contents/MacOS/claude" {
		t.Fatal(err)
	}
}

func TestClaudeBundleLinkThroughLink(t *testing.T) {
	source, executable, w := claudeFixture(t)
	dir := filepath.Join(source, "Contents/a/b/c")
	claudeWrite(t, filepath.Join(dir, "file"), "inside", 0600)
	claudeWrite(t, filepath.Join(source, "Contents/a/b/out"), "text_target", 0600)
	claudeWrite(t, filepath.Join(filepath.Dir(source), "out"), "outside", 0600)
	claudeLink(t, "../../..", filepath.Join(dir, "up"))
	claudeLink(t, "up/a/b/c/file", filepath.Join(dir, "good"))
	_, bundle, err := w.StageClaude(executable)
	if err != nil {
		t.Fatal("positive control", err)
	}
	target, err := os.Readlink(filepath.Join(bundle, "Contents/a/b/c/good"))
	if err != nil || target != "up/a/b/c/file" {
		t.Fatal(target, err)
	}
	data, err := os.ReadFile(filepath.Join(bundle, "Contents/a/b/c/good"))
	if err != nil || string(data) != "inside" {
		t.Fatal(string(data), err)
	}
	claudeLink(t, "up/../../out", filepath.Join(dir, "bad"))
	_, bundle, err = w.StageClaude(executable)
	var rejected *ClaudeBundleEntryError
	if !errors.As(err, &rejected) || rejected.Entry != "Contents/a/b/c/bad" || !strings.Contains(rejected.Reason, "escaping") {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(bundle, "Contents/a/b/c/bad")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("escaping link copied", err)
	}
}

func TestClaudeBundleDanglingKept(t *testing.T) {
	source, executable, w := claudeFixture(t)
	claudeLink(t, "missing", filepath.Join(source, "Contents/inner"))
	_, bundle, err := w.StageClaude(executable)
	if err != nil {
		t.Fatal(err)
	}
	target, err := os.Readlink(filepath.Join(bundle, "Contents/inner"))
	if err != nil || target != "missing" {
		t.Fatal(target, err)
	}
}
func TestClaudeCopyRequiresDigest(t *testing.T) {
	for _, kind := range []string{"Missing", "BundleLink", "StandaloneLink", "Case"} {
		t.Run(kind, func(t *testing.T) {
			_, executable, w := claudeFixture(t)
			if _, _, err := w.StageClaude(executable); err != nil {
				t.Fatal("positive control", err)
			}
			switch kind {
			case "Missing":
				if err := os.Remove(executable); err != nil {
					t.Fatal(err)
				}
			case "BundleLink", "StandaloneLink":
				if kind == "StandaloneLink" {
					executable = filepath.Join(t.TempDir(), "claude")
					claudeWrite(t, executable, "native", 0700)
				}
				if err := os.Rename(executable, executable+".old"); err != nil {
					t.Fatal(err)
				}
				claudeLink(t, "claude.old", executable)
			case "Case":
				executable = filepath.Join(filepath.Dir(executable), "CLAUDE")
				if _, err := os.Stat(executable); errors.Is(err, os.ErrNotExist) {
					t.Skip("case sensitive filesystem")
				} else if err != nil {
					t.Fatal(err)
				}
			}
			c, _, err := w.StageClaude(executable)
			if kind == "Case" {
				if err != nil || c.Sum != sha256.Sum256([]byte("native")) {
					t.Fatal(c, err)
				}
				return
			}
			if err == nil {
				t.Fatal("accepted copy without regular executable digest", c)
			}
			if kind == "Missing" && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if kind != "Missing" && !strings.Contains(err.Error(), "symbolic link") && !strings.Contains(err.Error(), "too many levels") {
				t.Fatal(err)
			}
		})
	}
}

func TestClaudeBundleMovingLinks(t *testing.T) {
	source, executable, w := claudeFixture(t)
	claudeWrite(t, filepath.Join(source, "a/b/file"), "inside", 0600)
	claudeLink(t, "a/b", filepath.Join(source, "z_hop"))
	claudeLink(t, "z_hop/../../Contents/Info.plist", filepath.Join(source, "early"))
	claudeWrite(t, filepath.Join(source, "f_trigger"), "f_trigger", 0600)
	if _, _, err := w.StageClaude(executable); err != nil {
		t.Fatal("positive control", err)
	}
	changed := false
	_, _, err := w.stageClaude(executable, func(relative string) {
		if relative != "f_trigger" {
			return
		}
		changed = true
		if err := os.Remove(filepath.Join(source, "z_hop")); err != nil {
			t.Fatal(err)
		}
		claudeLink(t, ".", filepath.Join(source, "z_hop"))
	})
	var rejected *ClaudeBundleEntryError
	if !changed || !errors.As(err, &rejected) || rejected.Entry != "early" || !strings.Contains(rejected.Reason, "escaping") {
		t.Fatal(changed, err)
	}
}

func TestClaudeBundleRegularFileSwap(t *testing.T) {
	_, executable, w := claudeFixture(t)
	if _, _, err := w.StageClaude(executable); err != nil {
		t.Fatal("positive control", err)
	}
	_, bundle, err := w.stageClaude(executable, func(relative string) {
		if relative != "Contents/MacOS/claude" {
			return
		}
		if err := os.Rename(executable, executable+".old"); err != nil {
			t.Fatal(err)
		}
		claudeWrite(t, executable, "replacement", 0751)
	})
	var rejected *ClaudeBundleEntryError
	if !errors.As(err, &rejected) || rejected.Entry != "Contents/MacOS/claude" || rejected.Reason != "entry changed before open" {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(bundle, "Contents/MacOS/claude")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("published replacement", err)
	}
}

func TestClaudeBundleDirectorySwap(t *testing.T) {
	source, executable, w := claudeFixture(t)
	if _, _, err := w.StageClaude(executable); err != nil {
		t.Fatal("positive control", err)
	}
	_, bundle, err := w.stageClaudeWithDirectoryOpen(executable, nil, func(relative string) {
		if relative != "Contents/MacOS" {
			return
		}
		directory := filepath.Join(source, relative)
		if err := os.Rename(directory, directory+".old"); err != nil {
			t.Fatal(err)
		}
		claudeWrite(t, filepath.Join(directory, "claude"), "replacement", 0751)
	})
	var rejected *ClaudeBundleEntryError
	if !errors.As(err, &rejected) || rejected.Entry != "Contents/MacOS" || rejected.Reason != "directory changed before open" {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(bundle, "Contents/MacOS/claude")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("published replacement", err)
	}
}

func TestStageClaudeMissingExecutableIsDistinguishable(t *testing.T) {
	for _, kind := range []string{"bundle_executable_removed", "standalone_removed", "bundle_other_entry_unreadable"} {
		t.Run(kind, func(t *testing.T) {
			source, executable, w := claudeFixture(t)
			switch kind {
			case "bundle_executable_removed":
				if err := os.Remove(executable); err != nil {
					t.Fatal(err)
				}
			case "standalone_removed":
				executable = filepath.Join(t.TempDir(), "claude")
			default:
				claudeLink(t, "/outside", filepath.Join(source, "Contents/bad"))
			}
			_, _, err := w.StageClaude(executable)
			if err == nil {
				t.Fatal("copy of a broken source succeeded")
			}
			if missing := errors.Is(err, ErrClaudeExecutableMissing); missing != (kind != "bundle_other_entry_unreadable") {
				t.Fatalf("missing-executable classification = %v: %v", missing, err)
			}
		})
	}
}

// E-23: the executable removed while the copy runs is still the missing-executable refusal.
func TestStageClaudeExecutableRemovedDuringCopy(t *testing.T) {
	for _, kind := range []string{"bundle", "standalone"} {
		t.Run(kind, func(t *testing.T) {
			source, executable, w := claudeFixture(t)
			if kind == "standalone" {
				executable = filepath.Join(t.TempDir(), "claude")
				claudeWrite(t, executable, "binary", 0751)
				source = filepath.Dir(executable)
			}
			_ = source
			_, _, err := w.stageClaude(executable, func(string) {
				if err := os.Remove(executable); err != nil && !errors.Is(err, os.ErrNotExist) {
					t.Fatal(err)
				}
			})
			if err == nil || !errors.Is(err, ErrClaudeExecutableMissing) {
				t.Fatalf("removal during copy not classified as missing executable: %v", err)
			}
		})
	}
}
